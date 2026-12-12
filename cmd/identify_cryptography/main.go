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

// The identify_cryptography program reports the cryptography a program
// uses: each use of an algorithm or protocol of the cryptography libraries
// it has a catalogue for, with what it is (primitive, mode, padding, curve),
// whether a quantum computer could break it, and what the documentation of
// the library says about its security. For Go these libraries are the
// standard library's crypto/... packages and golang.org/x/crypto, and for
// Python the standard library and the cryptography package. Files and
// directories are given on the command line; directories are scanned
// recursively for the source files of these languages, with or without a
// trailing "/..." as in the go command.
//
//	$ identify_cryptography ./...
//	seal.go:19:15 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)
//	keys.go:21:13 RSA-2048 (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)
//	legacy.go:17:9 MD5 (hash, status: broken, symbol: crypto/md5.Sum)
//	tls.go:14:15 TLS 1.0 (protocol: tls 1.0, symbol: crypto/tls.VersionTLS10)
//
// After the uses it prints the notices quoted from the documentation and a
// summary. -cbom writes a CycloneDX cryptography bill of materials (CBOM)
// and -json the assets with every place each is used.
//
// Test files are skipped unless -tests is given: _test.go files for Go, and
// for Python test_*.py, *_test.py, conftest.py and the directories named
// tests or test. Directories starting with "." are skipped. Go files are
// also skipped in directories named testdata or starting with "_", as the
// go command skips them. A file or directory named on the command line is
// always scanned. Vendored code is scanned: it is part of the program. A symbolic
// link given on the command line is followed. Inside a directory, a link to
// a directory is not followed and a link to a file is read. Only regular
// files are read, never a pipe or a device. A file that is reached twice is
// scanned once. A file larger than -max_size (16 MiB) is not scanned: it is
// named on standard error and the exit status is 1.
//
// The output never names a file by its absolute path. A file in the current
// directory or below it is named relative to it. Any other file is named
// from the directory given on the command line: app/main.go for
// /somewhere/app.
//
// The exit status is 0 when cryptography was found. It is 1 when nothing
// was found, or when a path could not be read or a file could not be
// parsed: the other paths are still scanned and reported. It is also 1
// when the report could not be written to standard output. It is 2 for a
// usage error.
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
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
	"github.com/SoleexTech/EU_license_classifier/internal/cyclonedx"
	"github.com/SoleexTech/EU_license_classifier/internal/printable"
	"github.com/SoleexTech/EU_license_classifier/internal/reportpath"
	"github.com/SoleexTech/EU_license_classifier/internal/scanpaths"
)

var (
	strict      = diagnostics.StrictFlag()
	jsonFname   = flag.String("json", "", "write the assets, with every place each is used, as JSON to this file")
	cbomFname   = flag.String("cbom", "", "write a CycloneDX cryptography bill of materials to this file")
	cbomSpec    = flag.String("cbom_spec", cyclonedx.DefaultSpecVersion, "CycloneDX version of the -cbom file: 1.7, or 1.6 for tools that do not read 1.7")
	name        = flag.String("name", "", "name of the scanned software in the -cbom file (default: the name of the first directory given)")
	tests       = flag.Bool("tests", false, "also scan test files: _test.go for Go; test_*.py, *_test.py, conftest.py and the directories tests and test for Python")
	quiet       = flag.Bool("quiet", false, "print only the summary, not every use")
	maxSize     = flag.Int64("max_size", defaultMaxSize, "do not scan files larger than this number of bytes, and name them on standard error; 0 for no limit")
	ignorePaths = flag.String("ignore_paths_re", "", "comma-separated regular expressions of paths to skip: a directory is skipped when one matches its whole name (vendor), a file when one matches its whole absolute path (.*_gen\\.go). An expression cannot contain a comma")
)

// defaultMaxSize is the default of -max_size: 16 MiB, the limit
// identify_license has too. Source files are far smaller. The limit keeps
// one huge file with the name of a source file from using up the memory of
// the scan.
const defaultMaxSize = 16 << 20

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: %s [flags] <file or directory> ...

Reports the cryptographic algorithms and protocols that source files use.
Go: the standard library's crypto packages and golang.org/x/crypto.
Python: the standard library and the cryptography package.
Directories are scanned recursively.

Exit status: 0 when cryptography was found, 1 when nothing was found or a
path or file could not be read or parsed or is larger than -max_size, or the
report could not be written to standard output, 2 for a usage error.

Flags:
`, filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
}

// stdout is where the report goes. A write that fails fails the run.
var stdout = &printable.Checked{W: os.Stdout}

func main() {
	log.SetFlags(0)
	log.SetPrefix("identify_cryptography: ")
	// File names come from the files scanned: a newline or an escape
	// sequence in one must not add or hide a line (package printable).
	log.SetOutput(printable.Writer{W: os.Stderr})
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	if reportpath.Same(*jsonFname, *cbomFname) {
		log.Print("-json and -cbom must name different files")
		os.Exit(2)
	}
	if !cyclonedx.Supported(*cbomSpec) {
		fmt.Fprintf(os.Stderr, "-cbom_spec must be 1.6 or 1.7, not %q\n", *cbomSpec)
		os.Exit(2)
	}
	if *maxSize < 0 {
		fmt.Fprintf(os.Stderr, "-max_size must be 0 (no limit) or more, not %d\n", *maxSize)
		os.Exit(2)
	}
	ignore, err := scanpaths.Parse(*ignorePaths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid -ignore_paths_re: %v\n", err)
		os.Exit(2)
	}
	scanner, err := cryptography.New()
	if err != nil {
		log.Fatal(err)
	}

	cwd, _ := os.Getwd() // without it, every file is named from its argument
	var scan *diagnostics.Summary
	if *strict {
		scan = &diagnostics.Summary{}
	}
	files, unread := sourceFiles(flag.Args(), cwd, ignore, *tests, scan)
	findings, failed, analyzed := scanFiles(scanner, files, *maxSize, scan)
	if scan != nil {
		if unread > 0 {
			scan.Add("INPUT_UNREADABLE", "", 0, fmt.Sprintf("%d input paths failed discovery", unread))
		}
		files = analyzed
		scan.Finish(len(files), len(scan.Issues) > 0)
		scan.Print()
	}
	assets := cryptography.Group(findings)
	scanned := languagesOf(files)

	if !*quiet {
		for _, f := range findings {
			fmt.Fprintln(stdout, printable.String(fmt.Sprintf("%s:%d:%d %s (%s)", f.Path, f.Line, f.Column, f.Name, details(f))))
		}
		printNotices(assets, scanned)
	}
	printSummary(assets, findings, files, scanned, *quiet)

	// The files are written even when a path or a file failed: they hold
	// what could be scanned, and the exit status says that something is
	// missing.
	// The report cites the documentation of the languages it scanned.
	ids := make([]string, len(scanned))
	for i, l := range scanned {
		ids[i] = l.ID
	}
	sources := scanner.Catalog().SourcesOf(ids...)
	if *jsonFname != "" {
		if err := writeJSON(*jsonFname, assets, sources, scan); err != nil {
			log.Fatalf("cannot write %s: %v", *jsonFname, reason(err))
		}
	}
	if *cbomFname != "" {
		component := *name
		if component == "" {
			component = defaultName(flag.Arg(0))
		}
		if err := writeCBOM(*cbomFname, *cbomSpec, component, assets, sources, scan); err != nil {
			log.Fatalf("cannot write %s: %v", *cbomFname, reason(err))
		}
	}

	if err := stdout.Err(); err != nil {
		log.Fatalf("cannot write the report to standard output: %v", err)
	}
	if scan != nil {
		os.Exit(scan.Exit())
	}
	if unread > 0 || failed > 0 || len(findings) == 0 {
		os.Exit(1)
	}
}

// A sourceFile is a file to scan.
type sourceFile struct {
	path string // where to read it
	name string // what the output calls it: never an absolute path
	lang cryptography.Language
}

// languagesOf returns the languages of the files, in the order of
// cryptography.Languages.
func languagesOf(files []sourceFile) []cryptography.Language {
	has := map[string]bool{}
	for _, f := range files {
		has[f.lang.ID] = true
	}
	var out []cryptography.Language
	for _, l := range cryptography.Languages() {
		if has[l.ID] {
			out = append(out, l)
		}
	}
	return out
}

// scanFiles scans the files and returns the findings in the order of the
// report, and the number of files that could not be read or parsed, or are
// larger than maxSize bytes (0: no limit). It says on standard error which
// ones.
func scanFiles(scanner *cryptography.Scanner, files []sourceFile, maxSize int64, scan *diagnostics.Summary) (findings []cryptography.Finding, failed int, analyzed []sourceFile) {
	for _, f := range files {
		src, err := readSource(f.path, maxSize)
		if err != nil {
			if scan != nil {
				code := "INPUT_UNREADABLE"
				if errors.Is(err, errLimit) {
					code = "INPUT_TOO_LARGE"
				}
				scan.Add(code, f.name, 0, err.Error())
			}
			log.Printf("cannot scan %s: %v", f.name, reason(err))
			failed++
			continue
		}
		if scan != nil {
			found, issues := scanner.InspectSource(f.name, src)
			excluded := false
			for _, issue := range issues {
				scan.Add(issue.Code, f.name, issue.Line, issue.Detail)
				if issue.Code == "SOURCE_PARSE_ERROR" {
					excluded = true
				}
			}
			if excluded {
				failed++
				continue
			}
			analyzed = append(analyzed, f)
			findings = append(findings, found...)
			continue
		}
		// The scanner is given the name the output shows, so the findings
		// and the errors of the parser carry it, not the absolute path.
		found, err := scanner.ScanSource(f.name, src)
		if err != nil {
			log.Printf("cannot scan %v", err) // the error starts with the name and the position
			failed++
			continue
		}
		findings = append(findings, found...)
	}
	sort.SliceStable(findings, func(i, j int) bool {
		return findings[i].Occurrence.Before(findings[j].Occurrence)
	})
	return findings, failed, analyzed
}

var errLimit = errors.New("the file is larger than")

// readSource reads a file of at most limit bytes; 0 means no limit. The
// size is checked while reading, not before: a file can grow after it was
// listed, and the limit must hold for what is in memory.
func readSource(path string, limit int64) ([]byte, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return os.ReadFile(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(src)) > limit {
		return nil, fmt.Errorf("%w %d bytes (-max_size)", errLimit, limit)
	}
	return src, nil
}

// writeJSON writes the assets and the catalogue's sources as JSON.
func writeJSON(fname string, assets []cryptography.Asset, sources map[string]string, scan *diagnostics.Summary) error {
	if assets == nil {
		assets = []cryptography.Asset{} // "assets": [], not null
	}
	out, err := json.MarshalIndent(struct {
		Scan    *diagnostics.Summary `json:"scan,omitempty"`
		Catalog map[string]string    `json:"catalog"`
		Assets  []cryptography.Asset `json:"assets"`
	}{scan, sources, assets}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fname, append(out, '\n'), 0o644)
}

// writeCBOM writes the assets as a CycloneDX cryptography bill of
// materials. The serial number and the timestamp are new on every run.
func writeCBOM(fname, specVersion, component string, assets []cryptography.Asset, sources map[string]string, scan *diagnostics.Summary) error {
	out, err := cryptography.CBOM(assets, cryptography.CBOMOptions{
		ScanStatus: scan.Coverage(), SpecVersion: specVersion,
		SerialNumber: cyclonedx.SerialNumber(),
		Timestamp:    time.Now(),
		ToolName:     "identify_cryptography",
		ToolVersion:  cyclonedx.ToolVersion(),
		Component:    component,
		Catalog:      sources,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(fname, out, 0o644)
}

// details describes a finding in the text output.
func details(f cryptography.Finding) string {
	var parts []string
	if f.AssetType == cryptography.AssetProtocol && f.Protocol != nil {
		p := "protocol: " + f.Protocol.Type
		// The version is left out when it is the name of the asset. SSL 3.0
		// has the CycloneDX protocol type "tls" and the version "SSL 3.0":
		// the line must not read "tls 3.0", nor say "SSL 3.0" twice.
		if v := f.Protocol.Version; v != "" && v != f.Name {
			p += " " + v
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

// printNotices prints each notice once, the most severe first, with the
// assets it applies to.
func printNotices(assets []cryptography.Asset, scanned []cryptography.Language) {
	var order []cryptography.Notice
	names := map[cryptography.Notice][]string{}
	for _, a := range assets {
		for _, n := range a.Notices {
			if _, ok := names[n]; !ok {
				order = append(order, n)
			}
			// The assets are sorted by name, so equal names follow each
			// other.
			if l := names[n]; len(l) == 0 || l[len(l)-1] != a.Name {
				names[n] = append(names[n], a.Name)
			}
		}
	}
	if len(order) == 0 {
		return
	}
	sort.SliceStable(order, func(i, j int) bool {
		if si, sj := cryptography.Severity(order[i].Status), cryptography.Severity(order[j].Status); si != sj {
			return si > sj
		}
		return order[i].Source < order[j].Source
	})
	// Each notice names the package, module or identifier whose
	// documentation it quotes. The heading names the language when the scan
	// read one language only.
	heading := "Notices from the documentation:"
	if len(scanned) == 1 {
		heading = "Notices from the " + scanned[0].Name + " documentation:"
	}
	fmt.Fprintln(stdout, "\n"+heading)
	for _, n := range order {
		fmt.Fprintf(stdout, "  %s: %s\n    %s (%s)\n", n.Status, strings.Join(names[n], ", "), n.Text, n.Source)
	}
}

// printSummary prints the counts: uses, assets and files, then the assets
// with a status or a quantum value. The files are counted for each
// language, and every file that was to be scanned counts, the ones that
// failed included.
func printSummary(assets []cryptography.Asset, findings []cryptography.Finding, files []sourceFile, scanned []cryptography.Language, quiet bool) {
	algorithms, protocols := 0, 0
	status := map[string]int{}
	quantum := map[string]int{}
	for _, a := range assets {
		if a.AssetType == cryptography.AssetProtocol {
			protocols++
		} else {
			algorithms++
		}
		status[a.Status]++
		quantum[a.Quantum]++
	}
	if !quiet && len(findings) > 0 {
		fmt.Fprintln(stdout)
	}
	perLanguage := map[string]int{}
	for _, f := range files {
		perLanguage[f.lang.ID]++
	}
	var in []string
	for _, l := range scanned {
		in = append(in, count(perLanguage[l.ID], l.Name+" file"))
	}
	if len(in) == 0 {
		in = []string{"0 files"}
	}
	fmt.Fprintf(stdout, "%s of %s and %s in %s.\n", count(len(findings), "use"), count(algorithms, "algorithm"), count(protocols, "protocol"), list(in))
	var parts []string
	for _, s := range cryptography.Statuses {
		if status[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", status[s], s))
		}
	}
	for _, q := range cryptography.QuantumValues {
		if quantum[q] > 0 {
			parts = append(parts, fmt.Sprintf("%d quantum-%s", quantum[q], q))
		}
	}
	if len(parts) > 0 {
		fmt.Fprintf(stdout, "Assets: %s.\n", strings.Join(parts, ", "))
	}
}

// list joins the parts of a sentence: "a", "a and b", "a, b and c".
func list(parts []string) string {
	if n := len(parts); n > 1 {
		return strings.Join(parts[:n-1], ", ") + " and " + parts[n-1]
	}
	return strings.Join(parts, "")
}

// count returns "1 thing" or "n things".
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// reason returns an error without the path it names. The messages name the
// path themselves, as the output shows it: the path in the error of a system
// call is absolute, and reports must not record where the scan ran.
func reason(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// trimPattern removes the "/..." a path may end in, as in the go command.
// Directories are scanned recursively with or without it.
func trimPattern(arg string) string {
	if arg == "..." {
		return "."
	}
	if trimmed, ok := strings.CutSuffix(filepath.ToSlash(arg), "/..."); ok {
		if trimmed == "" {
			return "/"
		}
		return filepath.FromSlash(trimmed)
	}
	return arg
}

// defaultName returns the name of the scanned software when -name is not
// given: the name of the directory given first on the command line, or of
// the directory of the file given first.
func defaultName(arg string) string {
	abs, err := filepath.Abs(trimPattern(arg))
	if err != nil {
		return arg
	}
	if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
		abs = filepath.Dir(abs)
	}
	return filepath.Base(abs)
}

// inside returns path relative to dir, with slashes, when path is dir or is
// below it.
func inside(dir, path string) (string, bool) {
	if dir == "" {
		return "", false
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// shownName returns what the output calls a file found under root, a path
// given on the command line. A file in the current directory or below it is
// named relative to it. Any other file is named relative to the parent of
// root, so the name starts with the last element of root (app/main.go); a
// file given by itself is named by its base name. The result is never an
// absolute path: reports must not record where the scan ran.
func shownName(cwd, root, path string) string {
	if rel, ok := inside(cwd, path); ok {
		return rel
	}
	if rel, ok := inside(filepath.Dir(root), path); ok {
		return rel
	}
	return filepath.Base(path)
}

// sourceFiles returns the files to scan under the paths given on the
// command line: those whose name has the extension of a language the
// scanner reads (cryptography.LanguageOf). It also returns the number of
// paths and directories that could not be read. It says on standard error
// which ones, and goes on with the rest.
//
// A path may end in "/...", as in the go command; directories are scanned
// recursively either way. A file or directory named on the command line is
// scanned even when its name would be skipped inside a directory (a test
// file, testdata). A symbolic link named on the command line is followed.
// Inside a directory, a link to a directory is not followed and a link to a
// file is read. Only regular files are returned: a pipe or a device with
// the name of a source file is passed over. A file reached twice, because
// two paths overlap or a link leads to it, is returned once.
//
// Which files are tests, and which directories a language's own tools pass
// over, is for each language to say (Language.IsTest, Language.SkipsDir).
// So a directory named testdata or _tools hides its Go files, as the go
// command does, and not its Python files.
func sourceFiles(args []string, cwd string, ignore scanpaths.Patterns, tests bool, scan *diagnostics.Summary) (files []sourceFile, unread int) {
	seen := map[string]bool{} // by the path without symbolic links
	for _, arg := range args {
		// root is the path as the user gave it and target the directory or
		// file it leads to. The walk runs on target, because WalkDir does
		// not follow a link, not even at the top. The names shown and the
		// paths matched against -ignore_paths_re are those under root.
		root, err := filepath.Abs(trimPattern(arg))
		var target string
		if err == nil {
			target, err = filepath.EvalSymlinks(root)
		}
		if err != nil {
			log.Printf("cannot read input: %s: %v", arg, reason(err))
			unread++
			continue
		}
		underRoot := func(path string) string {
			rel, err := filepath.Rel(target, path)
			if err != nil {
				return path
			}
			return filepath.Join(root, rel)
		}
		found, problems := 0, 0
		add := func(path, real string, lang cryptography.Language) {
			found++
			if !seen[real] {
				seen[real] = true
				files = append(files, sourceFile{path: path, name: shownName(cwd, root, underRoot(path)), lang: lang})
			}
		}
		filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				log.Printf("cannot read input: %s: %v", shownName(cwd, root, underRoot(path)), reason(err))
				problems++
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if path != target {
					n := d.Name()
					if strings.HasPrefix(n, ".") || ignore.Matches(n) {
						return fs.SkipDir
					}
				}
				return nil
			}
			name := underRoot(path)
			lang, ok := cryptography.LanguageOf(name)
			if !ok {
				if scan != nil && (path == target || !ignore.Matches(name) && otherSource(name)) {
					scan.Add("UNSUPPORTED_LANGUAGE", shownName(cwd, root, name), 0, filepath.Ext(name))
				}
				return nil
			}
			// A file named on the command line is scanned whatever its name.
			if path != target {
				if ignore.Matches(name) {
					return nil
				}
				dirs := dirsBelow(target, path)
				for _, dir := range dirs {
					if lang.SkipsDir(dir) {
						return nil
					}
				}
				if !tests && lang.IsTest(filepath.Base(path), dirs) {
					return nil
				}
			}
			// Only regular files are read. Reading a named pipe would block
			// the scan, and a device such as /dev/zero never ends: a source
			// tree from someone else can hold either under a .go name. A
			// link is judged by what it leads to.
			real, mode := path, d.Type()
			if mode&fs.ModeSymlink != 0 {
				fi, err := os.Stat(path)
				resolved, err2 := filepath.EvalSymlinks(path)
				if err != nil || err2 != nil {
					add(path, path, lang) // a link that leads nowhere: scanFiles reports it
					return nil
				}
				real, mode = resolved, fi.Mode().Type()
			}
			if !mode.IsRegular() {
				return nil // a pipe, a device, a socket, or a link to a directory
			}
			add(path, real, lang)
			return nil
		})
		unread += problems
		if found == 0 && problems == 0 {
			log.Printf("no source file to scan in %s", arg)
		}
	}
	return files, unread
}

// dirsBelow returns the names of the directories that lead from dir to the
// file at path, which is inside dir.
func dirsBelow(dir, path string) []string {
	rel, err := filepath.Rel(dir, filepath.Dir(path))
	if err != nil || rel == "." {
		return nil
	}
	return strings.Split(rel, string(filepath.Separator))
}

// otherSource identifies common unsupported source files, excluding ordinary data.
func otherSource(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".java", ".kt", ".cs", ".rs", ".php", ".c", ".h", ".cc", ".cpp", ".hpp", ".rb", ".swift", ".scala", ".pyi":
		return true
	}
	return false
}
