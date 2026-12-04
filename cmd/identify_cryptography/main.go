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

// The identify_cryptography program reports the cryptography a Go program
// uses: each use of an algorithm or protocol of the standard library's
// crypto/... packages or of golang.org/x/crypto, with what it is (primitive,
// mode, padding, curve), whether a quantum computer could break it, and
// what the Go documentation says about its security. Files and directories
// are given on the command line; directories are scanned recursively for
// .go files, with or without a trailing "/..." as in the go command.
//
//	$ identify_cryptography ./...
//	seal.go:19:15 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)
//	keys.go:21:13 RSA-2048 (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)
//	legacy.go:17:9 MD5 (hash, status: broken, symbol: crypto/md5.Sum)
//	tls.go:14:15 TLS 1.0 (protocol: tls 1.0, symbol: crypto/tls.VersionTLS10)
//
// After the uses it prints the notices quoted from the Go documentation and
// a summary. -cbom writes a CycloneDX cryptography bill of materials (CBOM)
// and -json the assets with every place each is used.
//
// Test files (_test.go) are skipped unless -tests is given, and so are
// directories named testdata or starting with "." or "_", as the go command
// skips them. Vendored code is scanned: it is part of the program.
//
// The exit status is 0 when cryptography was found, 1 when nothing was
// found or a file could not be read or parsed, and 2 for a usage error.
package main

import (
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
)

var (
	jsonFname   = flag.String("json", "", "write the assets, with every place each is used, as JSON to this file")
	cbomFname   = flag.String("cbom", "", "write a CycloneDX cryptography bill of materials to this file")
	cbomSpec    = flag.String("cbom_spec", "1.7", "CycloneDX version of the -cbom file: 1.7, or 1.6 for tools that do not read 1.7")
	name        = flag.String("name", "", "name of the scanned software in the -cbom file (default: the name of the first directory given)")
	tests       = flag.Bool("tests", false, "also scan _test.go files")
	quiet       = flag.Bool("quiet", false, "print only the summary, not every use")
	ignorePaths = flag.String("ignore_paths_re", "", "comma-separated regular expressions of paths to skip: a directory is skipped when one matches its whole name (vendor), a file when one matches its whole absolute path (.*_gen\\.go)")
)

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: %s [flags] <file or directory> ...

Reports the cryptographic algorithms and protocols that Go source files use
through the standard library's crypto packages and golang.org/x/crypto.
Directories are scanned recursively.

Exit status: 0 when cryptography was found, 1 when nothing was found or a
file could not be read or parsed, 2 for a usage error.

Flags:
`, filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("identify_cryptography: ")
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *cbomSpec != "1.6" && *cbomSpec != "1.7" {
		fmt.Fprintf(os.Stderr, "-cbom_spec must be 1.6 or 1.7, not %q\n", *cbomSpec)
		os.Exit(2)
	}
	ignore, err := parseIgnorePaths(*ignorePaths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid -ignore_paths_re: %v\n", err)
		os.Exit(2)
	}

	files, err := goFiles(flag.Args(), ignore, *tests)
	if err != nil {
		log.Fatalf("cannot read input: %v", err)
	}
	scanner, err := cryptography.New()
	if err != nil {
		log.Fatal(err)
	}
	cwd, _ := os.Getwd()
	var findings []cryptography.Finding
	failed := 0
	for _, f := range files {
		fs, err := scanner.ScanFile(f)
		if err != nil {
			log.Printf("cannot scan %s: %v", display(cwd, f), err)
			failed++
			continue
		}
		for i := range fs {
			fs[i].Path = display(cwd, fs[i].Path)
		}
		findings = append(findings, fs...)
	}
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	assets := cryptography.Group(findings)

	if !*quiet {
		for _, f := range findings {
			fmt.Printf("%s:%d:%d %s (%s)\n", f.Path, f.Line, f.Column, f.Name, details(f))
		}
		printNotices(assets)
	}
	printSummary(assets, findings, len(files))

	catalog := scanner.Catalog().Sources
	if *jsonFname != "" {
		out, err := json.MarshalIndent(struct {
			Catalog map[string]string    `json:"catalog"`
			Assets  []cryptography.Asset `json:"assets"`
		}{catalog, nonNil(assets)}, "", "  ")
		if err == nil {
			err = os.WriteFile(*jsonFname, append(out, '\n'), 0o644)
		}
		if err != nil {
			log.Fatalf("cannot write %s: %v", *jsonFname, err)
		}
	}
	if *cbomFname != "" {
		component := *name
		if component == "" {
			component = defaultName(flag.Arg(0))
		}
		out, err := cryptography.CBOM(assets, cryptography.CBOMOptions{
			SpecVersion:  *cbomSpec,
			SerialNumber: serialNumber(),
			Timestamp:    time.Now(),
			ToolName:     "identify_cryptography",
			ToolVersion:  toolVersion(),
			Component:    component,
			Catalog:      catalog,
		})
		if err == nil {
			err = os.WriteFile(*cbomFname, out, 0o644)
		}
		if err != nil {
			log.Fatalf("cannot write %s: %v", *cbomFname, err)
		}
	}

	if failed > 0 || len(findings) == 0 {
		os.Exit(1)
	}
}

func nonNil(a []cryptography.Asset) []cryptography.Asset {
	if a == nil {
		return []cryptography.Asset{}
	}
	return a
}

// details describes a finding in the text output.
func details(f cryptography.Finding) string {
	var parts []string
	if f.AssetType == "protocol" && f.Protocol != nil {
		p := "protocol: " + f.Protocol.Type
		if f.Protocol.Version != "" {
			p += " " + f.Protocol.Version
		}
		parts = append(parts, p)
	} else if f.Primitive != "" {
		parts = append(parts, f.Primitive)
	}
	if f.Mode != "" {
		parts = append(parts, "mode: "+f.Mode)
	}
	if f.Padding != "" {
		parts = append(parts, "padding: "+f.Padding)
	}
	if f.Curve != "" {
		parts = append(parts, "curve: "+f.Curve)
	}
	if f.Identifier != "" {
		parts = append(parts, "identifier: "+f.Identifier)
	}
	if f.Quantum != "" {
		parts = append(parts, "quantum: "+f.Quantum)
	}
	if f.Status != "" {
		parts = append(parts, "status: "+f.Status)
	}
	parts = append(parts, "symbol: "+f.Symbol)
	return strings.Join(parts, ", ")
}

// printNotices prints each notice once, with the assets it applies to.
func printNotices(assets []cryptography.Asset) {
	type entry struct {
		n     cryptography.Notice
		names []string
	}
	var order []cryptography.Notice
	byNotice := map[cryptography.Notice]*entry{}
	for _, a := range assets {
		for _, n := range a.Notices {
			e := byNotice[n]
			if e == nil {
				e = &entry{n: n}
				byNotice[n] = e
				order = append(order, n)
			}
			if len(e.names) == 0 || e.names[len(e.names)-1] != a.Name {
				e.names = append(e.names, a.Name)
			}
		}
	}
	if len(order) == 0 {
		return
	}
	rank := map[string]int{"broken": 0, "insecure": 1, "deprecated": 2}
	sort.SliceStable(order, func(i, j int) bool {
		if rank[order[i].Status] != rank[order[j].Status] {
			return rank[order[i].Status] < rank[order[j].Status]
		}
		return order[i].Source < order[j].Source
	})
	fmt.Println("\nNotices from the Go documentation:")
	for _, n := range order {
		fmt.Printf("  %s: %s\n    %s (%s)\n", n.Status, strings.Join(byNotice[n].names, ", "), n.Text, n.Source)
	}
}

func printSummary(assets []cryptography.Asset, findings []cryptography.Finding, files int) {
	algorithms, protocols := 0, 0
	status := map[string]int{}
	quantum := map[string]int{}
	for _, a := range assets {
		if a.AssetType == "protocol" {
			protocols++
		} else {
			algorithms++
		}
		if a.Status != "" {
			status[a.Status]++
		}
		if a.Quantum != "" {
			quantum[a.Quantum]++
		}
	}
	if !*quiet && len(findings) > 0 {
		fmt.Println()
	}
	fmt.Printf("%s of %s and %s in %s.\n", count(len(findings), "use"), count(algorithms, "algorithm"), count(protocols, "protocol"), count(files, "Go file"))
	var parts []string
	for _, s := range []string{"broken", "insecure", "deprecated"} {
		if status[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", status[s], s))
		}
	}
	for _, q := range []string{"vulnerable", "hybrid", "resistant"} {
		if quantum[q] > 0 {
			parts = append(parts, fmt.Sprintf("%d quantum-%s", quantum[q], q))
		}
	}
	if len(parts) > 0 {
		fmt.Printf("Assets: %s.\n", strings.Join(parts, ", "))
	}
}

// count returns "1 thing" or "n things".
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// display returns a path relative to the current directory when it is
// inside it, so that reports do not record where the scan ran.
func display(cwd, path string) string {
	if cwd != "" {
		if rel, err := filepath.Rel(cwd, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(path)
}

func defaultName(arg string) string {
	abs, err := filepath.Abs(arg)
	if err != nil {
		return arg
	}
	if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
		abs = filepath.Dir(abs)
	}
	return filepath.Base(abs)
}

// serialNumber returns a random (version 4) UUID URN.
func serialNumber() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func toolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "devel"
}

func parseIgnorePaths(s string) ([]*regexp.Regexp, error) {
	if s == "" {
		return nil, nil
	}
	var out []*regexp.Regexp
	for _, p := range strings.Split(s, ",") {
		r, err := regexp.Compile("^(?:" + p + ")$")
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func matchesAny(rs []*regexp.Regexp, s string) bool {
	for _, r := range rs {
		if r.MatchString(s) {
			return true
		}
	}
	return false
}

// goFiles returns the Go files to scan under the given paths. A path may
// end in "/...", as in the go command; directories are scanned recursively
// either way. A Go file named on the command line is scanned even when it is
// a test file or in a directory that would be skipped.
func goFiles(paths []string, ignore []*regexp.Regexp, tests bool) ([]string, error) {
	var out []string
	for _, p := range paths {
		if p == "..." {
			p = "."
		} else if trimmed, ok := strings.CutSuffix(filepath.ToSlash(p), "/..."); ok {
			p = trimmed
			if p == "" {
				p = "/"
			}
		}
		root, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == root && !d.IsDir() {
				if strings.HasSuffix(path, ".go") {
					out = append(out, path)
				}
				return nil
			}
			if d.IsDir() {
				if path != root {
					n := d.Name()
					if n == "testdata" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") || matchesAny(ignore, n) {
						return fs.SkipDir
					}
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || (!tests && strings.HasSuffix(path, "_test.go")) || matchesAny(ignore, path) {
				return nil
			}
			out = append(out, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
