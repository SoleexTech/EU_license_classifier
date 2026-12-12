// Copyright 2026 Soleex BV
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Command eu-classifier scans one repository offline with all three readers.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
	"github.com/SoleexTech/EU_license_classifier/internal/backend"
	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
	"github.com/SoleexTech/EU_license_classifier/internal/scanreport"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

//go:embed report.schema.json
var schema []byte

type report struct {
	Schema   int    `json:"schema_version"`
	Status   string `json:"scan_status"`
	Review   bool   `json:"needs_review"`
	Licenses struct {
		Scan     diagnostics.Summary `json:"scan"`
		Findings results.JSONResult  `json:"findings"`
	} `json:"licenses"`
	Crypto struct {
		Scan      diagnostics.Summary  `json:"scan"`
		Languages map[string]int       `json:"analyzed_by_language"`
		Assets    []cryptography.Asset `json:"assets"`
		Catalog   map[string]string    `json:"catalog"`
	} `json:"cryptography"`
	Models struct {
		Scan   diagnostics.Summary  `json:"scan"`
		Report *modellicense.Report `json:"report"`
		Notice string               `json:"notice"`
	} `json:"models"`
}

// Missing optional inputs are neutral. A failed reader cannot be masked
// by another reader's success. Never sum counts across overlapping scopes.
func (r *report) finish() int {
	active, gaps := false, false
	for _, s := range []*diagnostics.Summary{&r.Licenses.Scan, &r.Crypto.Scan, &r.Models.Scan} {
		if s.Status == "failed" && len(s.Issues) == 1 && s.Issues[0].Code == "NO_INPUT" {
			s.Status = "no_input"
			s.NeedsReview = false
			continue
		}
		active = active || s.Analyzed > 0
		gaps = gaps || s.Status != "complete"
		r.Review = r.Review || s.NeedsReview
	}
	switch {
	case !active:
		r.Status = "failed"
		r.Review = true
		return 1
	case gaps:
		r.Status = "partial"
		r.Review = true
		return 5
	case r.Review:
		r.Status = "complete"
		return 3
	default:
		r.Status = "complete"
		return 0
	}
}

func scan(root string, tests bool) (*report, error) {
	be, err := backend.New()
	if err != nil {
		return nil, err
	}
	reader, err := cryptography.New()
	if err != nil {
		return nil, err
	}
	models, err := modellicense.New(modellicense.Options{})
	if err != nil {
		return nil, err
	}
	r := &report{Schema: 1}
	l, c := &r.Licenses, &r.Crypto
	c.Languages = map[string]int{}
	var files []string
	var findings []cryptography.Finding
	// Share discovery across text and source analysis. The model reader owns
	// its specialized traversal of model stores and snapshot links.
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if walkErr != nil {
			l.Scan.Add("INPUT_UNREADABLE", rel, 0, walkErr.Error())
			c.Scan.Add("INPUT_UNREADABLE", rel, 0, walkErr.Error())
			return nil
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files = append(files, path)
		lang, ok := cryptography.LanguageOf(rel)
		if !ok {
			if scanreport.OtherSource(rel) {
				c.Scan.Add("UNSUPPORTED_LANGUAGE", rel, 0, filepath.Ext(rel))
			}
			return nil
		}
		parts := strings.Split(rel, "/")
		dirs := parts[:len(parts)-1]
		for _, dir := range dirs {
			if lang.SkipsDir(dir) {
				return nil
			}
		}
		if !tests && lang.IsTest(d.Name(), dirs) {
			return nil
		}
		src, e := scanreport.ReadSource(path, backend.DefaultMaxSize)
		if e != nil {
			code := "INPUT_UNREADABLE"
			if errors.Is(e, scanreport.ErrLimit) {
				code = "INPUT_TOO_LARGE"
			}
			c.Scan.Add(code, rel, 0, e.Error())
			return nil
		}
		found, issues := reader.InspectSource(rel, src)
		for _, issue := range issues {
			c.Scan.Add(issue.Code, rel, issue.Line, issue.Detail)
			if issue.Code == "SOURCE_PARSE_ERROR" {
				return nil
			}
		}
		c.Languages[lang.ID]++
		findings = append(findings, found...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	var ids []string
	count := 0
	for id, n := range c.Languages {
		ids = append(ids, id)
		count += n
	}
	sort.Strings(ids)
	c.Catalog = map[string]string{}
	if count > 0 {
		c.Catalog = reader.Catalog().SourcesOf(ids...)
	}
	c.Assets = cryptography.Group(findings)
	if c.Assets == nil {
		c.Assets = []cryptography.Asset{}
	}
	c.Scan.Finish(count, len(c.Scan.Issues) > 0)
	for _, e := range be.ClassifyLicenses(min(runtime.GOMAXPROCS(0), 8), files, true) {
		l.Scan.Add("INPUT_UNREADABLE", "", 0, e.Error())
	}
	matches, n, large := be.Snapshot()
	matches = scanreport.Licenses(&l.Scan, matches, n, large, len(l.Scan.Issues) > 0)
	for _, m := range matches {
		if rel, e := filepath.Rel(root, m.Filename); e == nil {
			m.Filename = filepath.ToSlash(rel)
		}
	}
	sort.Sort(matches)
	l.Findings = results.NewJSONResult(matches)
	r.Models.Report = models.Scan(root)
	r.Models.Notice = modellicense.Notice
	scanreport.Models(&r.Models.Scan, r.Models.Report)
	return r, nil
}

func main() { log.SetOutput(io.Discard); os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "schema" {
		if _, err := out.Write(schema); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: eu-classifier schema\n       eu-classifier scan DIRECTORY [--strict] [--tests] [--json NEW-FILE]")
		flags.PrintDefaults()
	}
	dest := flags.String("json", "-", "write JSON to a new file, or - for stdout")
	strict := flags.Bool("strict", true, "apply strict evidence checks (required)")
	tests := flags.Bool("tests", false, "include test files in cryptography analysis")
	if len(args) == 0 || args[0] != "scan" {
		flags.Usage()
		if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
			return 0
		}
		return 2
	}
	args = args[1:]
	// Accept the directory either before or after the options.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		args = append(args[1:], args[0])
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 || !*strict || *dest == "" {
		flags.Usage()
		return 2
	}
	root, err := filepath.Abs(flags.Arg(0))
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err == nil {
		var fi os.FileInfo
		fi, err = os.Stat(root)
		if err == nil && !fi.IsDir() {
			err = errors.New("scan requires a directory")
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cannot open input: %q\n", err.Error())
		return 1
	}
	r, err := scan(root, *tests)
	if err != nil {
		fmt.Fprintf(stderr, "cannot scan: %q\n", err.Error())
		return 1
	}
	code := r.finish()
	var f *os.File
	if *dest != "-" {
		f, err = os.OpenFile(*dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			fmt.Fprintf(stderr, "cannot create report: %q\n", err.Error())
			return 1
		}
		out = f
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	err = enc.Encode(r)
	if f != nil {
		err = errors.Join(err, f.Close())
		if err != nil {
			os.Remove(*dest)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cannot write report: %q\n", err.Error())
		return 1
	}
	fmt.Fprintf(stderr, "scan_status=%s needs_review=%t license_files=%d source_files=%d models=%d\n", r.Status, r.Review, r.Licenses.Scan.Analyzed, r.Crypto.Scan.Analyzed, r.Models.Scan.Analyzed)
	return code
}
