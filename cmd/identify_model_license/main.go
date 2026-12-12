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

// The identify_model_license program finds open-weight AI models on disk
// and reports the evidence of their license: the license values that model
// cards and GGUF headers declare, and the license texts next to the
// weights, each identified when it is an SPDX license or OpenMDW. It reads
// Hugging Face caches and model folders, GGUF and safetensors files, and
// the Ollama model store. It never loads weights and never uses the
// network.
//
//	$ identify_model_license models
//	tiny-model
//	  path       models/tiny-model (folder)
//	  declared   license: apache-2.0 → Apache-2.0, permissive (README.md)
//	  text       LICENSE: Apache-2.0, permissive, standard text
//	  files      model.safetensors
//	  AI Act     license condition likely met
//	             likely met: Apache-2.0, a permissive license; Art. 53(2); recital 102; Guidelines paras 78, 80 and 82
//	  result     identified
//
// For a custom model license of its catalogue it lists the conditions,
// each with the clause quoted from the model's own file. Given a company
// profile (-profile), it says for each condition whether it applies, does
// not apply or needs review. Each model also gets a flag for the license
// condition of the EU AI Act's open-source exemption.
//
// -bom writes a CycloneDX bill of materials (1.7, or 1.6 with -bom_spec
// 1.6) with one machine-learning-model component per model.
//
// A model needs review when no license of the model is known, a label has
// no text, a label and a text disagree, a text is a custom license, is
// not identified or is a standard text with changes, its base model is
// under other terms or under terms that are not fully known, a condition
// that limits the license applies or needs review, or a file could not be
// read. "Identified" means that none of these was found. It does not mean
// that the model may be used. The result is input for a human review, not
// legal advice.
//
// The exit status is 0 when models were found and none needs review, 3
// when at least one needs review, 1 when no model was found, a path could
// not be read or the report could not be written to standard output, and
// 2 for a usage error, which includes a profile that cannot be read.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/internal/cyclonedx"
	"github.com/SoleexTech/EU_license_classifier/internal/printable"
	"github.com/SoleexTech/EU_license_classifier/internal/reportpath"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

var (
	strict      = diagnostics.StrictFlag()
	jsonFname   = flag.String("json", "", "write the report as JSON to this file")
	huggingface = flag.Bool("huggingface", false, "also scan the Hugging Face cache ($HF_HUB_CACHE, $HF_HOME/hub or ~/.cache/huggingface/hub)")
	ollama      = flag.Bool("ollama", false, "also scan the Ollama model store ($OLLAMA_MODELS or the default for this system)")
	verifyBlobs = flag.Bool("verify_blobs", false, "check the SHA-256 of every Ollama model layer read (slow: layers are gigabytes); license layers are always checked")
	quiet       = flag.Bool("quiet", false, "print only models that need review, and the summary")
	profileFile = flag.String("profile", "", "read the company profile from this JSON file, and say which conditions apply")
	bomFname    = flag.String("bom", "", "write a CycloneDX bill of materials of the models to this file")
	bomSpec     = flag.String("bom_spec", cyclonedx.DefaultSpecVersion, "CycloneDX version of the -bom file: 1.7, or 1.6 for tools that do not read 1.7")
)

// Exit statuses.
const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
	exitReview = 3
)

const disclaimer = modellicense.Notice

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: %s [flags] [path ...]

Finds open-weight AI models and reports the evidence of their license: the
values that model cards and GGUF headers declare, and the license texts next
to the weights. A path may be a Hugging Face cache, repository or snapshot,
an Ollama model store, a model folder or a folder of them, or a GGUF or
safetensors file. Weights are never loaded and nothing is fetched.

%s

Exit status: 0 when models were found and none needs review, 3 when at least
one needs review, 1 when no model was found, a path could not be read or the
report could not be written to standard output, 2 for a usage error (a
profile that cannot be read is one).

Flags:
`, filepath.Base(os.Args[0]), disclaimer)
		flag.PrintDefaults()
	}
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("identify_model_license: ")
	// Folder names, file names and the values of model cards and headers
	// come from the files scanned: a newline or an escape sequence in one
	// must not add or hide a line (package printable).
	log.SetOutput(printable.Writer{W: os.Stderr})
	flag.Parse()
	paths := flag.Args()
	// -huggingface and -ollama add the stores that exist. A store that is
	// not there is not an error: "-huggingface -ollama" must work on a
	// machine that has only one of them.
	var absent []string
	if *huggingface {
		if d := modellicense.DefaultHuggingFaceCache(); isDir(d) {
			paths = append(paths, d)
		} else {
			absent = append(absent, "no Hugging Face cache found")
			log.Print("no Hugging Face cache found")
		}
	}
	if *ollama {
		stores := modellicense.DefaultOllamaStores()
		if len(stores) == 0 {
			absent = append(absent, "no Ollama model store found")
			log.Print("no Ollama model store found")
		}
		paths = append(paths, stores...)
	}
	if len(paths) == 0 && !(*strict && len(absent) > 0) {
		if *huggingface || *ollama {
			// The command was right; there is nothing to scan.
			os.Exit(exitFailed)
		}
		flag.Usage()
		os.Exit(exitUsage)
	}
	if reportpath.Same(*jsonFname, *bomFname) {
		log.Print("-json and -bom must name different files")
		os.Exit(2)
	}
	if !cyclonedx.Supported(*bomSpec) {
		log.Printf("-bom_spec must be 1.6 or 1.7, not %q", *bomSpec)
		os.Exit(exitUsage)
	}

	var profile *modellicense.Profile
	if *profileFile != "" {
		b, err := os.ReadFile(*profileFile)
		if err == nil {
			profile, err = modellicense.ParseProfile(b)
		}
		if err != nil {
			log.Printf("%s: %v", *profileFile, err)
			os.Exit(exitUsage)
		}
	}

	s, err := modellicense.New(modellicense.Options{VerifyAllBlobs: *verifyBlobs, Profile: profile})
	if err != nil {
		log.Fatal(err)
	}
	report := s.Scan(paths...)
	var scan *diagnostics.Summary
	if *strict {
		scan = &diagnostics.Summary{}
		report.Errors = append(report.Errors, absent...)
		for _, msg := range report.Errors {
			scan.Add("MODEL_SCAN_ERROR", "", 0, msg)
		}
		incomplete := len(report.Errors) > 0
		for _, m := range report.Models {
			scan.NeedsReview = scan.NeedsReview || m.NeedsReview
			for _, file := range m.Files {
				if file.Error != "" {
					scan.Add("MODEL_FILE_ERROR", file.File, 0, file.Error)
					incomplete = true
				}
			}
			for _, text := range m.Texts {
				if text.Error != "" {
					scan.Add("MODEL_TEXT_ERROR", text.File, 0, text.Error)
					incomplete = true
				}
			}
		}
		scan.Finish(len(report.Models), incomplete)
		scan.Print()
	}
	// A report that could not be written fails the run; the files are
	// still written.
	stdout := &printable.Checked{W: os.Stdout}
	writeText(stdout, report, *quiet)

	if *jsonFname != "" {
		out, err := json.MarshalIndent(struct {
			Scan    *diagnostics.Summary  `json:"scan,omitempty"`
			Notice  string                `json:"notice"`
			Catalog []modellicense.Source `json:"catalog_sources"`
			Report  *modellicense.Report  `json:"report"`
		}{scan, disclaimer, catalogSources(), report}, "", "  ")
		if err == nil {
			err = os.WriteFile(*jsonFname, append(out, '\n'), 0o644)
		}
		if err != nil {
			log.Fatalf("cannot write %s: %v", *jsonFname, withoutPath(err))
		}
	}
	if *bomFname != "" {
		out, err := modellicense.BOM(report, modellicense.BOMOptions{
			ScanStatus: scan.Coverage(), SpecVersion: *bomSpec,
			SerialNumber: cyclonedx.SerialNumber(),
			Timestamp:    time.Now(),
			ToolName:     "identify_model_license",
			ToolVersion:  cyclonedx.ToolVersion(),
			Location:     display,
		})
		if err == nil {
			err = os.WriteFile(*bomFname, out, 0o644)
		}
		if err != nil {
			log.Fatalf("cannot write %s: %v", *bomFname, withoutPath(err))
		}
	}
	if err := stdout.Err(); err != nil {
		log.Printf("cannot write the report to standard output: %v", err)
		os.Exit(exitFailed)
	}
	if *strict {
		os.Exit(scan.Exit())
	}
	os.Exit(exitStatus(report))
}

// isDir reports whether p is a folder, or a link to one.
func isDir(p string) bool {
	fi, err := os.Stat(p)
	return p != "" && err == nil && fi.IsDir()
}

// exitStatus returns the exit status of a scan. An error wins over "needs
// review": the scan is then incomplete, and a model that could not be read
// may be missing from the report. Status 1 says so; the models that need
// review are still listed.
func exitStatus(r *modellicense.Report) int {
	if len(r.Errors) > 0 || len(r.Models) == 0 {
		return exitFailed
	}
	for _, m := range r.Models {
		if m.NeedsReview {
			return exitReview
		}
	}
	return exitOK
}

func catalogSources() []modellicense.Source {
	c, err := modellicense.LoadCatalog()
	if err != nil {
		return nil
	}
	return c.Sources
}

// display shortens a path for the text report and the BOM: relative to
// the current folder when it is inside it, else with the home folder as
// "~". Both also show the path of an error this way.
func display(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

// writeText writes the report for a person.
func writeText(w io.Writer, r *modellicense.Report, quiet bool) {
	review := 0
	for _, m := range r.Models {
		if m.NeedsReview {
			review++
		}
		if quiet && !m.NeedsReview {
			continue
		}
		writeModel(w, m)
		fmt.Fprintln(w)
	}
	for _, e := range r.Errors {
		put(w, "error: %s", modellicense.LocateError(e, display))
	}
	fmt.Fprintf(w, "%d model(s): %d identified, %d need review. %s\n", len(r.Models), len(r.Models)-review, review, disclaimer)
	if len(r.Models) == 0 {
		return
	}
	if r.Profile == nil {
		fmt.Fprintln(w, "No company profile: conditions are listed, not evaluated (-profile FILE).")
	}
	fmt.Fprintln(w, "The AI Act flag reads the license only:")
	for _, s := range r.AIActReminders {
		put(w, "- %s", s)
	}
}

func writeModel(w io.Writer, m *modellicense.Model) {
	head := m.Name
	if m.Revision != "" {
		rev := m.Revision
		if len(rev) > 12 {
			rev = rev[:12]
		}
		head += " @ " + rev
		if len(m.Refs) > 0 {
			head += " (" + strings.Join(m.Refs, ", ") + ")"
		}
	}
	put(w, "%s", head)
	line := func(label, format string, args ...any) {
		put(w, "  %-10s %s", label, fmt.Sprintf(format, args...))
	}
	line("path", "%s (%s)", display(m.Path), m.Store)
	for _, d := range modellicense.DescribeDeclared(m.Declared) {
		line("declared", "%s", d)
	}
	for _, t := range m.Texts {
		line("text", "%s", t.Describe())
	}
	if len(m.Files) > 0 {
		line("files", "%s", describeFiles(m.Files))
	}
	for _, b := range m.Lineage {
		if b.Source != "" {
			line("base", "%s", b.Describe())
		}
	}
	writeConditions(w, m.Conditions)
	if f := m.AIAct; f != nil {
		line("AI Act", "license condition %s", strings.ReplaceAll(f.Flag, "-", " "))
		for _, r := range f.Reasons {
			more(w, "%s: %s; %s", strings.ReplaceAll(r.Flag, "-", " "), r.Reason, r.Basis)
		}
	}
	for _, f := range m.Findings {
		label := "note"
		if f.Review {
			label = "review"
		}
		line(label, "%s: %s", f.Code, f.Message)
	}
	if m.NeedsReview {
		line("result", "needs review")
	} else {
		line("result", "identified")
	}
}

// put writes one line of the report. Every line goes through
// printable.String: what the scanned files say must not add or hide a
// line.
func put(w io.Writer, format string, args ...any) {
	fmt.Fprintln(w, printable.String(fmt.Sprintf(format, args...)))
}

// more continues the previous line of a model.
func more(w io.Writer, format string, args ...any) {
	put(w, "  %-10s %s", "", fmt.Sprintf(format, args...))
}

// writeConditions lists the conditions, with a heading line for each
// license that sets them.
func writeConditions(w io.Writer, cs []modellicense.ModelCondition) {
	entry := ""
	for _, c := range cs {
		if c.Entry != entry {
			entry = c.Entry
			put(w, "  %-10s %s [%s], %s", "terms", c.Title, c.License, c.DescribeSource())
		}
		s := c.Type
		if c.Result != "" {
			s += ", " + strings.ReplaceAll(c.Result, "-", " ")
		}
		put(w, "  %-10s %s: %s", "condition", s, c.Summary)
		if c.Reason != "" {
			more(w, "why: %s", c.Reason)
		}
		if c.Quote != "" {
			more(w, "quote: \u201c%s\u201d", c.Quote)
		}
	}
}

// describeFiles lists the weight files, grouped by format when there are
// many.
func describeFiles(fs []modellicense.ModelFile) string {
	if len(fs) <= 4 {
		var names []string
		for _, f := range fs {
			names = append(names, f.File)
		}
		return strings.Join(names, ", ")
	}
	count := map[string]int{}
	for _, f := range fs {
		count[f.Format]++
	}
	var formats []string
	for f := range count {
		formats = append(formats, f)
	}
	sort.Strings(formats)
	var parts []string
	for _, f := range formats {
		parts = append(parts, fmt.Sprintf("%d %s", count[f], f))
	}
	return strings.Join(parts, ", ")
}

// withoutPath returns an error without the path it names: the message
// names the path already, as it was given.
func withoutPath(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}
