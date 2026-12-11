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

// This program writes the catalogues in cryptography/catalog: one file for
// each language the cryptography package reads, which says which algorithm
// each identifier of the official cryptography libraries of that language
// names.
//
// go.json is built from the Go documentation itself. The program reads the
// documentation of the Go standard library (the release in pinnedGo) and of
// golang.org/x/crypto (the version in go.mod), and combines it with
// mapping.json, which says by hand which algorithm each identifier names.
// It checks that
//
//   - every public package of crypto/... and golang.org/x/crypto/... is
//     mapped or excluded with a reason, and every mapped identifier exists;
//   - every value is one of the CycloneDX 1.6 and 1.7 schemas (primitive,
//     mode, padding, function, protocol type) or of the CycloneDX 1.7
//     cryptography registry (algorithm family, elliptic curve);
//   - every notice stated in mapping.json quotes whole sentences of the
//     documentation.
//
// Notices come from the documentation only. The generator finds four kinds
// by itself: a "Deprecated:" paragraph, a sentence saying the algorithm "is
// cryptographically broken", the cipher suites
// crypto/tls.InsecureCipherSuites lists, and the algorithms
// golang.org/x/crypto/ssh.InsecureAlgorithms lists. When the documentation
// warns in other words, mapping.json states the notice: a status and the
// sentences it quotes. The generator refuses a quote it does not find.
//
// The catalogue of every other language (python.json) is built from the
// pages of its official documentation, which languages/<language>.json
// pins by URL and SHA-256 (documented.go, rst.go). That file says which
// algorithm of algorithms.json each documented identifier names, and
// states every notice with the sentences it quotes. The same checks apply:
// every documented module and name is mapped or left out with a reason,
// every mapped name and parameter is in the documentation, and every quote
// is one or more whole sentences of it.
//
// Run it from the repository root:
//
//	go -C scripts/cryptography run .          # rewrite the catalogues
//	go -C scripts/cryptography run . -check   # compare instead
package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
)

// pinnedGo is the Go release whose documentation the catalogue quotes. When
// the generator runs on another release, it runs itself again on this one
// (the go command downloads it if needed), because it also calls
// crypto/tls of the release it runs on.
const pinnedGo = "go1.27.4"

var (
	mappingPath = flag.String("mapping", "mapping.json", "hand-written mapping of identifiers to algorithms")
	schemaDir   = flag.String("schemas", "../../internal/cyclonedx/schemas", "directory with the CycloneDX 1.6 and 1.7 schemas")
	outPath     = flag.String("out", "../../cryptography/catalog/go.json", "Go catalogue to write; the catalogue of each other language goes next to it")
	algorithms  = flag.String("algorithms", "algorithms.json", "the algorithms that the mappings of the other languages name")
	languages   = flag.String("languages", "languages", "directory with the mapping of each language other than Go")
	documents   = flag.String("documents", "", "directory that keeps the downloaded documentation pages (default: the user cache directory)")
	check       = flag.Bool("check", false, "compare the catalogues with the files instead of writing them")
)

// entry is a Spec of mapping.json with the fields that only the generator
// reads.
type entry struct {
	cryptography.Spec
	// Status and Quote state a notice the documentation makes in words
	// the generator does not detect by itself. Both are needed. Quote must
	// be one or more whole sentences of the documentation: of the
	// identifier or its package, or of the field for a field.
	Status string `json:"status,omitempty"`
	Quote  string `json:"quote,omitempty"`
	// StatusFrom names packages ("crypto/sha1") or identifiers
	// ("crypto/x509.EncryptPEMBlock") whose notices apply too.
	StatusFrom []string `json:"statusFrom,omitempty"`
}

type mappedPackage struct {
	Default *entry            `json:"default"`
	Symbols map[string]*entry `json:"symbols"`
	Fields  map[string]*entry `json:"fields"`
}

type mapping struct {
	Excluded map[string]string         `json:"excluded"`
	Packages map[string]*mappedPackage `json:"packages"`
}

// pkgDoc is what the generator reads from a package.
type pkgDoc struct {
	path, name, module, synopsis string
	doc                          string            // package documentation
	symbols                      map[string]string // exported identifier -> its documentation, with that of its declaration
	fields                       map[string]string // "Type.Field" -> documentation
	values                       map[string]string // exported string constant -> value
	aliases                      map[string]string // exported constant -> the constant it equals
	notices                      []cryptography.Notice
}

func main() {
	flag.Parse()
	// GOTOOLCHAIN is checked so that the generator runs itself again once
	// only: when the pinned release cannot be used, run reports it.
	if runtime.Version() != pinnedGo && os.Getenv("GOTOOLCHAIN") != pinnedGo {
		os.Exit(rerun())
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "cryptography:", err)
		os.Exit(1)
	}
}

// rerun runs the generator again, with the same arguments, on pinnedGo and
// returns its exit status.
func rerun() int {
	fmt.Fprintf(os.Stderr, "cryptography: running on %s; running again on %s\n", runtime.Version(), pinnedGo)
	cmd := exec.Command("go", append([]string{"run", "."}, os.Args[1:]...)...)
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN="+pinnedGo)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		return exitErr.ExitCode()
	case err != nil:
		fmt.Fprintln(os.Stderr, "cryptography:", err)
		return 1
	}
	return 0
}

func run() error {
	if runtime.Version() != pinnedGo {
		return fmt.Errorf("running on %s; the catalogue quotes the documentation of %s: run with GOTOOLCHAIN=%s", runtime.Version(), pinnedGo, pinnedGo)
	}
	xcrypto, err := moduleVersion("golang.org/x/crypto")
	if err != nil {
		return err
	}
	var m mapping
	if err := readJSON(*mappingPath, &m); err != nil {
		return err
	}
	enums, err := loadEnums(*schemaDir)
	if err != nil {
		return err
	}
	docs, err := readPackages()
	if err != nil {
		return err
	}

	g := &generator{docs: docs, enums: enums}
	g.checkCoverage(&m)

	cat := &cryptography.Catalog{
		Sources: map[string]string{
			"go":                  pinnedGo,
			"golang.org/x/crypto": xcrypto,
			"cyclonedx":           "1.6, 1.7",
		},
		Packages: map[string]*cryptography.Package{},
	}
	for path, mp := range m.Packages {
		if docs[path] != nil { // checkCoverage reports a package that does not exist
			cat.Packages[path] = g.buildPackage(path, mp)
		}
	}
	if err := addTLSSuites(cat, docs["crypto/tls"], m.Packages["crypto/tls"], g.fail); err != nil {
		return err
	}
	if err := markSSHAlgorithms(cat, docs["golang.org/x/crypto/ssh"], m.Packages["golang.org/x/crypto/ssh"], g.fail); err != nil {
		return err
	}

	shared, err := g.loadAlgorithms(*algorithms, cat)
	if err != nil {
		return err
	}
	cache := *documents
	if cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return fmt.Errorf("no cache directory for the documentation pages (%v): name one with -documents", err)
		}
		cache = filepath.Join(dir, "eu_license_classifier", "documentation")
	}
	others, err := g.documented(*languages, cache, shared)
	if err != nil {
		return err
	}

	problems := g.problems
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New("the mapping does not match the documentation:\n  " + strings.Join(problems, "\n  "))
	}

	if err := emit(*outPath, cat, fmt.Sprintf("%d packages, Go %s, golang.org/x/crypto %s", len(cat.Packages), pinnedGo, xcrypto)); err != nil {
		return err
	}
	for _, id := range sortedKeys(others) {
		lc := others[id]
		var sources []string
		for _, name := range sortedKeys(lc.Sources) {
			if name != "cyclonedx" {
				sources = append(sources, name+" "+lc.Sources[name])
			}
		}
		file := filepath.Join(filepath.Dir(*outPath), id+".json")
		if err := emit(file, lc, fmt.Sprintf("%d modules, %s", len(lc.Modules), strings.Join(sources, ", "))); err != nil {
			return err
		}
	}
	return nil
}

// emit writes a catalogue, or with -check compares it with the file.
func emit(file string, catalogue any, summary string) error {
	out, err := json.MarshalIndent(catalogue, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	if *check {
		old, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, out) {
			return fmt.Errorf("%s is out of date: run go -C scripts/cryptography run . and commit the result", file)
		}
		fmt.Printf("%s is up to date (%s)\n", file, summary)
		return nil
	}
	if err := os.WriteFile(file, out, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%s)\n", file, summary)
	return nil
}

// generator holds what the steps of a run share: the documentation, the
// values the schemas allow, and the problems found so far. A problem does
// not stop the run, so one run lists them all.
type generator struct {
	docs     map[string]*pkgDoc
	enums    *enums
	problems []string
}

func (g *generator) fail(format string, args ...any) {
	g.problems = append(g.problems, fmt.Sprintf(format, args...))
}

// checkCoverage checks that every package is either mapped or excluded with
// a reason, and that mapping.json names no package that does not exist. A
// new package in a later release therefore stops the generator until someone
// decides what it is.
func (g *generator) checkCoverage(m *mapping) {
	for path := range g.docs {
		_, mapped := m.Packages[path]
		_, excluded := m.Excluded[path]
		switch {
		case mapped && excluded:
			g.fail("%s is both mapped and excluded", path)
		case !mapped && !excluded:
			g.fail("%s is neither mapped nor excluded", path)
		}
	}
	for path := range m.Packages {
		if g.docs[path] == nil {
			g.fail("mapped package %s does not exist", path)
		}
	}
	for path, reason := range m.Excluded {
		if g.docs[path] == nil {
			g.fail("excluded package %s does not exist", path)
		}
		if strings.TrimSpace(reason) == "" {
			g.fail("excluded package %s has no reason", path)
		}
	}
}

// buildPackage returns the catalogue's entry for a mapped package: its
// default, its identifiers and its struct fields.
func (g *generator) buildPackage(path string, mp *mappedPackage) *cryptography.Package {
	d := g.docs[path]
	p := &cryptography.Package{Name: d.name, Module: d.module, Synopsis: d.synopsis, Symbols: map[string]*cryptography.Spec{}}
	p.Default = g.spec(path, "", mp.Default, path+" default")
	for name, e := range mp.Symbols {
		if _, ok := d.symbols[name]; !ok {
			g.fail("%s.%s does not exist", path, name)
			continue
		}
		p.Symbols[name] = g.spec(path, name, e, path+"."+name)
	}
	// Identifiers left to the default keep their own notices.
	if p.Default != nil {
		for name, text := range d.symbols {
			if _, ok := mp.Symbols[name]; ok {
				continue
			}
			if ns := symbolNotices(path, name, text); len(ns) > 0 {
				s := *p.Default
				s.Notices = dedupe(append(append([]cryptography.Notice(nil), p.Default.Notices...), ns...))
				p.Symbols[name] = &s
			}
		}
	}
	for name, e := range mp.Fields {
		text, ok := d.fields[name]
		if !ok {
			g.fail("%s field %s does not exist", path, name)
			continue
		}
		where := path + " field " + name
		// A notice stated for a field quotes the field's own documentation,
		// not the package's: spec is given the entry without it.
		field := *e
		field.Status, field.Quote = "", ""
		s := g.spec(path, "", &field, where)
		if e.Status != "" || e.Quote != "" {
			n, err := quoted(e.Status, e.Quote, sourceText{path + "." + name, text})
			if err != nil {
				g.fail("%s: %v", where, err)
			} else {
				s.Notices = dedupe(append(s.Notices, n))
			}
		}
		if p.Fields == nil {
			p.Fields = map[string]*cryptography.Spec{}
		}
		p.Fields[name] = s
	}
	if len(p.Symbols) == 0 {
		p.Symbols = nil
	}
	return p
}

// spec turns an entry of mapping.json into a Spec of the catalogue. It adds
// the notices: those of the package, those of the identifier (name is empty
// for a package default or a field), the one the entry states, and those of
// the packages and identifiers the entry names in statusFrom. where names
// the entry in the problems.
func (g *generator) spec(path, name string, e *entry, where string) *cryptography.Spec {
	if e == nil {
		return nil
	}
	d := g.docs[path]
	s := e.Spec
	notices := append([]cryptography.Notice(nil), d.notices...)
	var texts []sourceText
	if name != "" {
		notices = append(notices, symbolNotices(path, name, d.symbols[name])...)
		texts = append(texts, sourceText{path + "." + name, d.symbols[name]})
	}
	texts = append(texts, sourceText{path, d.doc})
	if e.Quote != "" || e.Status != "" {
		n, err := quoted(e.Status, e.Quote, texts...)
		if err != nil {
			g.fail("%s: %v", where, err)
		} else {
			notices = append(notices, n)
		}
	}
	for _, from := range e.StatusFrom {
		ns, err := noticesOf(g.docs, from)
		if err != nil {
			g.fail("%s: %v", where, err)
		}
		notices = append(notices, ns...)
	}
	s.Notices = dedupe(notices)
	if s.Quantum == cryptography.QuantumVulnerable && s.NISTQuantumLevel == nil {
		zero := 0
		s.NISTQuantumLevel = &zero
	}
	for _, p := range validate(&s, g.enums, false) {
		g.fail("%s: %s", where, p)
	}
	return &s
}

// moduleVersion returns the version of a dependency of this program.
func moduleVersion(path string) (string, error) {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "", errors.New("no build information")
	}
	for _, d := range bi.Deps {
		if d.Path == path {
			if d.Replace != nil {
				return "", fmt.Errorf("%s is replaced; the catalogue must quote a released version", path)
			}
			return d.Version, nil
		}
	}
	return "", fmt.Errorf("%s is not a dependency", path)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	return nil
}

// readPackages reads the documentation of every public package of the
// standard library's crypto tree and of golang.org/x/crypto. GOOS, GOARCH
// and CGO_ENABLED are fixed, so the files that go list names, and with them
// the catalogue, do not depend on the machine the generator runs on.
// Identifiers and documentation in files for other platforms are not read.
func readPackages() (map[string]*pkgDoc, error) {
	cmd := exec.Command("go", "list", "-e", "-json=ImportPath,Name,Dir,GoFiles,CgoFiles,Standard", "std", "golang.org/x/crypto/...")
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN="+pinnedGo, "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v", err)
	}
	type listed struct {
		ImportPath string
		Name       string
		Dir        string
		GoFiles    []string
		CgoFiles   []string
		Standard   bool
	}
	docs := map[string]*pkgDoc{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var l listed
		if err := dec.Decode(&l); err != nil {
			return nil, err
		}
		inStd := l.Standard && (l.ImportPath == "crypto" || strings.HasPrefix(l.ImportPath, "crypto/"))
		inX := strings.HasPrefix(l.ImportPath, "golang.org/x/crypto/")
		if !(inStd || inX) || l.Name == "main" || isInternal(l.ImportPath) {
			continue
		}
		d, err := readPackage(l.ImportPath, l.Dir, append(l.GoFiles, l.CgoFiles...))
		if err != nil {
			return nil, err
		}
		d.module = "golang.org/x/crypto"
		if inStd {
			d.module = "std"
		}
		docs[l.ImportPath] = d
	}
	return docs, nil
}

func isInternal(path string) bool {
	for _, part := range strings.Split(path, "/") {
		if part == "internal" {
			return true
		}
	}
	return false
}

func readPackage(path, dir string, names []string) (*pkgDoc, error) {
	fset := token.NewFileSet()
	var files []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	// Collect string constants before go/doc trims the files.
	values := map[string]string{}
	aliases := map[string]string{}
	for _, f := range files {
		for _, decl := range f.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, spec := range g.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, n := range vs.Names {
					if !n.IsExported() || i >= len(vs.Values) {
						continue
					}
					switch v := vs.Values[i].(type) {
					case *ast.BasicLit:
						if v.Kind == token.STRING {
							s, err := strconv.Unquote(v.Value)
							if err == nil {
								values[n.Name] = s
							}
						}
					case *ast.Ident:
						aliases[n.Name] = v.Name
					}
				}
			}
		}
	}
	for name, target := range aliases {
		if v, ok := values[target]; ok {
			values[name] = v
		}
	}

	dp, err := doc.NewFromFiles(fset, files, path)
	if err != nil {
		return nil, err
	}
	d := &pkgDoc{
		path:     path,
		name:     dp.Name,
		synopsis: normalize(dp.Synopsis(dp.Doc)),
		doc:      dp.Doc,
		symbols:  map[string]string{},
		fields:   map[string]string{},
		values:   values,
		aliases:  aliases,
	}
	// The documentation of a constant or variable is the comment of its
	// declaration (v.Doc: the only one when the declaration has no
	// parentheses, and the one of the whole group when it has), the comment
	// above its own line, and the comment at the end of that line. Each is
	// a paragraph of its own.
	addValues := func(vals []*doc.Value) {
		for _, v := range vals {
			for _, spec := range v.Decl.Specs {
				vs := spec.(*ast.ValueSpec)
				text := v.Doc + "\n\n" + vs.Doc.Text() + "\n\n" + vs.Comment.Text()
				for _, n := range vs.Names {
					if n.IsExported() {
						d.symbols[n.Name] = text
					}
				}
			}
		}
	}
	for _, f := range dp.Funcs {
		d.symbols[f.Name] = f.Doc
	}
	addValues(dp.Consts)
	addValues(dp.Vars)
	for _, t := range dp.Types {
		d.symbols[t.Name] = t.Doc
		for _, f := range t.Funcs {
			d.symbols[f.Name] = f.Doc
		}
		addValues(t.Consts)
		addValues(t.Vars)
		for _, spec := range t.Decl.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range st.Fields.List {
				for _, n := range field.Names {
					if n.IsExported() {
						d.fields[t.Name+"."+n.Name] = field.Doc.Text() + " " + field.Comment.Text()
					}
				}
			}
		}
	}
	d.notices = packageNotices(path, dp.Doc)
	return d, nil
}

var docLink = regexp.MustCompile(`\[([^\[\]]+)\]`)

// normalize joins the lines of a documentation text and turns doc links
// ("[AEAD]") into plain text.
func normalize(s string) string {
	s = docLink.ReplaceAllString(s, "$1")
	return strings.Join(strings.Fields(s), " ")
}

// paragraphs splits documentation into normalized paragraphs.
func paragraphs(text string) []string {
	var out []string
	for _, p := range strings.Split(text, "\n\n") {
		if p = normalize(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// firstSentence returns the first sentence of a normalized paragraph. A
// sentence ends at the first period that a space follows, so an abbreviation
// ("e.g. this") would cut it short. No notice has one today: read the
// notices that change in the catalogue when the pinned releases change.
func firstSentence(p string) string {
	if i := strings.Index(p, ". "); i >= 0 {
		return p[:i+1]
	}
	return p
}

// deprecatedPrefix starts the paragraph that deprecates an identifier or a
// package in Go documentation.
const deprecatedPrefix = "Deprecated:"

// brokenWords is how the Go documentation says an algorithm is broken.
const brokenWords = "is cryptographically broken"

// deprecation returns the first sentence of the "Deprecated:" paragraph.
func deprecation(text string) (string, bool) {
	for _, p := range paragraphs(text) {
		if strings.HasPrefix(p, deprecatedPrefix) {
			return firstSentence(strings.TrimSpace(strings.TrimPrefix(p, deprecatedPrefix))), true
		}
	}
	return "", false
}

// packageNotices reads the notices of a package's documentation: the
// sentence that says the algorithm is broken, and the first sentence of the
// "Deprecated:" paragraph unless it is that same sentence.
func packageNotices(path, text string) []cryptography.Notice {
	var out []cryptography.Notice
	broken := ""
	for _, p := range paragraphs(text) {
		p = strings.TrimSpace(strings.TrimPrefix(p, deprecatedPrefix))
		i := strings.Index(p, brokenWords)
		if i < 0 {
			continue
		}
		start := strings.LastIndex(p[:i], ". ") + 1
		broken = firstSentence(strings.TrimSpace(p[start:]))
		out = append(out, cryptography.Notice{Status: cryptography.StatusBroken, Text: broken, Source: path})
		break
	}
	if dep, ok := deprecation(text); ok && dep != broken {
		out = append(out, cryptography.Notice{Status: cryptography.StatusDeprecated, Text: dep, Source: path})
	}
	return out
}

// symbolNotices reads the notice of an identifier's documentation: the first
// sentence of its "Deprecated:" paragraph. The status is broken when that
// sentence says so, and deprecated otherwise.
func symbolNotices(path, name, text string) []cryptography.Notice {
	if dep, ok := deprecation(text); ok {
		status := cryptography.StatusDeprecated
		if strings.Contains(dep, brokenWords) {
			status = cryptography.StatusBroken
		}
		return []cryptography.Notice{{Status: status, Text: dep, Source: path + "." + name}}
	}
	return nil
}

// sourceText is a documentation text and the name a notice cites it by: an
// import path, or an import path with an identifier or a field.
type sourceText struct {
	source, text string
}

// quoted checks a notice stated in mapping.json and returns it. The notice
// needs a status the scanner knows and a quote. The quote must be one or
// more whole sentences of one of the texts, which are tried in order: the
// notice cites the first that has it. A notice in the catalogue is therefore
// always the documentation's own words, never a fragment that could change
// their meaning.
func quoted(status, quote string, texts ...sourceText) (cryptography.Notice, error) {
	if status == "" || quote == "" {
		return cryptography.Notice{}, errors.New("a stated notice needs both a status and a quote")
	}
	if cryptography.Severity(status) == 0 {
		return cryptography.Notice{}, fmt.Errorf("status %q is not one of %s", status, strings.Join(cryptography.Statuses, ", "))
	}
	q := normalize(quote)
	for _, t := range texts {
		if wholeSentences(t.text, q) {
			return cryptography.Notice{Status: status, Text: q, Source: t.source}, nil
		}
	}
	return cryptography.Notice{}, fmt.Errorf("quote %q is not one or more whole sentences of the documentation", quote)
}

// wholeSentences reports whether q is one or more whole sentences of a
// paragraph of text. q must start where the paragraph starts, after
// "Deprecated:" or after the period and space that end a sentence. It must
// end where the paragraph ends, or with a period that a space follows.
func wholeSentences(text, q string) bool {
	if q == "" {
		return false
	}
	for _, p := range paragraphs(text) {
		for from := 0; from < len(p); {
			i := strings.Index(p[from:], q)
			if i < 0 {
				break
			}
			start := from + i
			end := start + len(q)
			before := p[:start]
			starts := start == 0 || strings.HasSuffix(before, ". ") || before == deprecatedPrefix+" "
			ends := end == len(p) || (strings.HasSuffix(q, ".") && p[end] == ' ')
			if starts && ends {
				return true
			}
			from = start + 1
		}
	}
	return false
}

// noticesOf returns the notices of a package or of an identifier.
func noticesOf(docs map[string]*pkgDoc, ref string) ([]cryptography.Notice, error) {
	if d := docs[ref]; d != nil {
		if len(d.notices) == 0 {
			return nil, fmt.Errorf("statusFrom %s: the package has no notice", ref)
		}
		return d.notices, nil
	}
	i := strings.LastIndex(ref, ".")
	if i < 0 || docs[ref[:i]] == nil {
		return nil, fmt.Errorf("statusFrom %s: unknown package or identifier", ref)
	}
	d, name := docs[ref[:i]], ref[i+1:]
	text, ok := d.symbols[name]
	if !ok {
		return nil, fmt.Errorf("statusFrom %s: unknown identifier", ref)
	}
	ns := symbolNotices(d.path, name, text)
	if len(ns) == 0 {
		return nil, fmt.Errorf("statusFrom %s: the identifier has no notice", ref)
	}
	return ns, nil
}

func dedupe(ns []cryptography.Notice) []cryptography.Notice {
	seen := map[cryptography.Notice]bool{}
	var out []cryptography.Notice
	for _, n := range ns {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// enums holds the allowed values, read from the CycloneDX schemas.
type enums struct {
	primitive, mode, padding, function, protocol, family, curve map[string]bool
}

func loadEnums(dir string) (*enums, error) {
	var schemas []map[string]any
	for _, f := range []string{"1.6/bom-1.6.schema.json", "1.7/bom-1.7.schema.json"} {
		var s map[string]any
		if err := readJSONLoose(filepath.Join(dir, f), &s); err != nil {
			return nil, err
		}
		schemas = append(schemas, s)
	}
	// Values allowed by both versions, so either output is valid.
	both := func(path ...string) (map[string]bool, error) {
		var sets []map[string]bool
		for _, s := range schemas {
			e, err := enumAt(s, path...)
			if err != nil {
				return nil, err
			}
			sets = append(sets, e)
		}
		out := map[string]bool{}
		for v := range sets[0] {
			if sets[1][v] {
				out[v] = true
			}
		}
		return out, nil
	}
	alg := []string{"definitions", "cryptoProperties", "properties", "algorithmProperties", "properties"}
	e := &enums{}
	var err error
	if e.primitive, err = both(append(alg, "primitive")...); err != nil {
		return nil, err
	}
	if e.mode, err = both(append(alg, "mode")...); err != nil {
		return nil, err
	}
	if e.padding, err = both(append(alg, "padding")...); err != nil {
		return nil, err
	}
	if e.function, err = both(append(alg, "cryptoFunctions", "items")...); err != nil {
		return nil, err
	}
	if e.protocol, err = both("definitions", "cryptoProperties", "properties", "protocolProperties", "properties", "type"); err != nil {
		return nil, err
	}
	var defs map[string]any
	if err := readJSONLoose(filepath.Join(dir, "1.7/cryptography-defs.schema.json"), &defs); err != nil {
		return nil, err
	}
	if e.family, err = enumAt(defs, "definitions", "algorithmFamiliesEnum"); err != nil {
		return nil, err
	}
	if e.curve, err = enumAt(defs, "definitions", "ellipticCurvesEnum"); err != nil {
		return nil, err
	}
	return e, nil
}

func readJSONLoose(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func enumAt(s map[string]any, path ...string) (map[string]bool, error) {
	var cur any = s
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("schema has no %s", strings.Join(path, "."))
		}
		cur = m[p]
	}
	m, ok := cur.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema has no %s", strings.Join(path, "."))
	}
	list, ok := m["enum"].([]any)
	if !ok {
		return nil, fmt.Errorf("schema %s has no enum", strings.Join(path, "."))
	}
	out := map[string]bool{}
	for _, v := range list {
		out[fmt.Sprint(v)] = true
	}
	return out, nil
}

var placeholder = regexp.MustCompile(`\{[a-z]+\}`)

// validate checks a Spec against the schemas and its own placeholders.
// documented is set for a language other than Go: only such a Spec can have
// keywords, tables of names and the argument kinds "mode" and "length".
func validate(s *cryptography.Spec, e *enums, documented bool) []string {
	var out []string
	bad := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if s.Name == "" {
		bad("no name")
	}
	switch s.AssetType {
	case "", cryptography.AssetAlgorithm:
		if s.Protocol != nil {
			bad("an algorithm has no protocol")
		}
		if !e.primitive[s.Primitive] {
			bad("primitive %q is not a CycloneDX primitive", s.Primitive)
		}
	case cryptography.AssetProtocol:
		if s.Protocol == nil || !e.protocol[s.Protocol.Type] {
			bad("a protocol needs a CycloneDX protocol type")
		}
		if s.Primitive != "" {
			bad("a protocol has no primitive")
		}
	default:
		bad("asset type %q is not supported", s.AssetType)
	}
	if s.Mode != "" && !e.mode[s.Mode] {
		bad("mode %q is not a CycloneDX mode", s.Mode)
	}
	if s.Padding != "" && !e.padding[s.Padding] {
		bad("padding %q is not a CycloneDX padding", s.Padding)
	}
	for _, f := range s.Functions {
		if !e.function[f] {
			bad("function %q is not a CycloneDX function", f)
		}
	}
	if s.Family != "" && s.Family != "{block}" && !e.family[s.Family] {
		bad("family %q is not in the CycloneDX registry", s.Family)
	}
	if s.Curve != "" && s.Curve != "{curve}" && !e.curve[s.Curve] {
		bad("curve %q is not in the CycloneDX registry", s.Curve)
	}
	if s.Quantum != "" && !slices.Contains(cryptography.QuantumValues, s.Quantum) {
		bad("quantum %q is not one of %s", s.Quantum, strings.Join(cryptography.QuantumValues, ", "))
	}
	if l := s.NISTQuantumLevel; l != nil && (*l < 0 || *l > 6) {
		bad("NIST quantum security level %d is out of range", *l)
	}
	kinds := map[string]bool{"bits": true, "keyBytes": true, "hash": true, "curve": true, "block": true, "variant": true}
	if documented {
		kinds["mode"], kinds["length"] = true, true
	} else if len(s.Keywords)+len(s.Tables) > 0 {
		bad("only a language other than Go has keywords and tables of names")
	}
	for k := range s.Args {
		if !kinds[k] {
			bad("unknown argument kind %q", k)
		}
	}
	for k := range s.Keywords {
		if !kinds[k] {
			bad("unknown argument kind %q", k)
		}
	}
	has := func(kinds ...string) bool {
		for _, k := range kinds {
			if _, ok := s.Args[k]; ok {
				return true
			}
			if _, ok := s.Keywords[k]; ok {
				return true
			}
		}
		return false
	}
	for k := range s.Tables {
		// A name is looked up only where the scanner looks for an algorithm.
		if k != "hash" && k != "curve" && k != "block" && k != "variant" {
			bad("argument kind %q cannot be given as a name", k)
		} else if !has(k) {
			bad("a table of names for %q without such an argument", k)
		}
	}
	if has("mode") && !has("block") {
		bad("a mode argument needs a block argument in the same call: the mode is filled with that block cipher")
	}
	// A mode of operation is written as an argument of the call that has
	// the block cipher, as in Cipher(algorithms.AES(key), modes.CBC(iv)).
	// The scanner fills such a Spec with the block cipher of that call, so
	// the Spec has no argument for it.
	filledByCall := documented && s.Mode != "" && strings.Contains(s.Name, "{block}") && !has("block")
	for _, k := range s.Inherit {
		// The scanner inherits notices only from a hash, from a block
		// cipher and from a curve: the other kinds are values, not
		// algorithms.
		if k != "hash" && k != "block" && k != "curve" {
			bad("cannot inherit %q: only a hash, a block or a curve argument has notices to inherit", k)
			continue
		}
		if !has(k) && !(k == "block" && filledByCall) {
			bad("inherits %q without such an argument", k)
		}
	}
	for _, field := range []string{s.Name, s.Family, s.Param, s.Curve} {
		for _, p := range placeholder.FindAllString(field, -1) {
			ok := false
			switch p {
			case "{bits}":
				ok = has("bits", "keyBytes", "block") || filledByCall
			case "{hash}":
				ok = has("hash")
			case "{curve}":
				ok = has("curve")
			case "{block}":
				ok = has("block") || filledByCall
			}
			if !ok {
				bad("placeholder %s has no argument to fill it", p)
			}
		}
	}
	return out
}

// addTLSSuites adds a Spec for every cipher suite constant of crypto/tls,
// from the lists crypto/tls itself returns: the name, the identifier, the
// TLS versions, and whether the suite is insecure. mapping.json must not map
// them.
func addTLSSuites(cat *cryptography.Catalog, d *pkgDoc, mp *mappedPackage, fail func(string, ...any)) error {
	if d == nil || mp == nil {
		return errors.New("crypto/tls is not mapped")
	}
	insecureDoc := firstSentence(normalize(d.symbols["InsecureCipherSuites"]))
	if insecureDoc == "" {
		return errors.New("crypto/tls.InsecureCipherSuites has no documentation")
	}
	type suite struct {
		s        *tls.CipherSuite
		insecure bool
	}
	suites := map[string]suite{}
	for _, s := range tls.CipherSuites() {
		suites[s.Name] = suite{s, false}
	}
	for _, s := range tls.InsecureCipherSuites() {
		suites[s.Name] = suite{s, true}
	}
	p := cat.Packages["crypto/tls"]
	for name := range d.symbols {
		if !strings.HasPrefix(name, "TLS_") {
			continue
		}
		// Legacy names are constants equal to another suite's constant.
		canonical := name
		if target, ok := d.aliases[name]; ok {
			canonical = target
		}
		su, ok := suites[canonical]
		if !ok {
			if name == "TLS_FALLBACK_SCSV" {
				continue // a signalling value, not a cipher suite
			}
			fail("crypto/tls.%s is not in CipherSuites or InsecureCipherSuites", name)
			continue
		}
		if _, ok := mp.Symbols[name]; ok {
			fail("crypto/tls.%s: cipher suites are generated, do not map them", name)
			continue
		}
		var versions []string
		for _, v := range su.s.SupportedVersions {
			versions = append(versions, strings.TrimPrefix(tls.VersionName(v), "TLS "))
		}
		proto := &cryptography.Protocol{
			Type:     "tls",
			Versions: versions,
			CipherSuite: &cryptography.CipherSuite{
				Name:        su.s.Name,
				Identifiers: []string{fmt.Sprintf("0x%02X", su.s.ID>>8), fmt.Sprintf("0x%02X", su.s.ID&0xff)},
			},
		}
		if len(versions) == 1 {
			proto.Version = versions[0]
		}
		spec := &cryptography.Spec{Name: su.s.Name, AssetType: cryptography.AssetProtocol, Protocol: proto}
		// A suite keeps the notices of the package and of its own
		// documentation, as every other identifier does.
		notices := append([]cryptography.Notice(nil), d.notices...)
		notices = append(notices, symbolNotices(d.path, name, d.symbols[name])...)
		if su.insecure {
			notices = append(notices, cryptography.Notice{Status: cryptography.StatusInsecure, Text: insecureDoc, Source: "crypto/tls.InsecureCipherSuites"})
		}
		spec.Notices = dedupe(notices)
		if p.Symbols == nil {
			p.Symbols = map[string]*cryptography.Spec{}
		}
		p.Symbols[name] = spec
	}
	return nil
}

// markSSHAlgorithms adds the "insecure" notice to the SSH algorithms that
// golang.org/x/crypto/ssh.InsecureAlgorithms lists. It also checks that
// every SSH algorithm constant is mapped and that its identifier is the
// constant's value.
func markSSHAlgorithms(cat *cryptography.Catalog, d *pkgDoc, mp *mappedPackage, fail func(string, ...any)) error {
	if d == nil || mp == nil {
		return errors.New("golang.org/x/crypto/ssh is not mapped")
	}
	insecureDoc := firstSentence(normalize(d.symbols["InsecureAlgorithms"]))
	if insecureDoc == "" {
		return errors.New("golang.org/x/crypto/ssh.InsecureAlgorithms has no documentation")
	}
	set := func(a ssh.Algorithms) map[string]bool {
		out := map[string]bool{}
		for _, list := range [][]string{a.KeyExchanges, a.Ciphers, a.MACs, a.HostKeys, a.PublicKeyAuths} {
			for _, v := range list {
				out[v] = true
			}
		}
		return out
	}
	supported, insecure := set(ssh.SupportedAlgorithms()), set(ssh.InsecureAlgorithms())
	p := cat.Packages["golang.org/x/crypto/ssh"]
	for name, value := range d.values {
		e := mp.Symbols[name]
		if !(supported[value] || insecure[value]) {
			if e != nil && e.Identifier != "" && e.Identifier != value {
				fail("golang.org/x/crypto/ssh.%s: identifier %q is not its value %q", name, e.Identifier, value)
			}
			continue
		}
		if e == nil {
			fail("golang.org/x/crypto/ssh.%s (%s) is an algorithm but is not mapped", name, value)
			continue
		}
		if e.Identifier != value {
			fail("golang.org/x/crypto/ssh.%s: identifier %q is not its value %q", name, e.Identifier, value)
		}
		if insecure[value] {
			s := p.Symbols[name]
			s.Notices = dedupe(append(s.Notices, cryptography.Notice{Status: cryptography.StatusInsecure, Text: insecureDoc, Source: "golang.org/x/crypto/ssh.InsecureAlgorithms"}))
		}
	}
	return nil
}
