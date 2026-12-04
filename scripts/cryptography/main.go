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

// This program writes cryptography/catalog.json, the catalogue that the
// cryptography package uses to say which algorithm each identifier of the
// official Go cryptography packages names.
//
// It reads the documentation of the Go standard library (the release in
// pinnedGo) and of golang.org/x/crypto (the version in go.mod), and
// combines it with mapping.json, which says by hand which algorithm each
// identifier names. It checks that
//
//   - every public package of crypto/... and golang.org/x/crypto/... is
//     mapped or excluded with a reason, and every mapped identifier exists;
//   - every value is one of the CycloneDX 1.6 and 1.7 schemas (primitive,
//     mode, padding, function, protocol type) or of the CycloneDX 1.7
//     cryptography registry (algorithm family, elliptic curve);
//   - every quoted status is in the documentation.
//
// Notices come from the documentation only: a "Deprecated:" paragraph, a
// sentence saying the algorithm "is cryptographically broken", the cipher
// suites crypto/tls.InsecureCipherSuites lists, and the algorithms
// golang.org/x/crypto/ssh.InsecureAlgorithms lists.
//
// Run it from the repository root:
//
//	go -C scripts/cryptography run .          # rewrite the catalogue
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
	schemaDir   = flag.String("schemas", "../../cryptography/testdata/cyclonedx", "directory with the CycloneDX 1.6 and 1.7 schemas")
	outPath     = flag.String("out", "../../cryptography/catalog.json", "catalogue to write")
	check       = flag.Bool("check", false, "compare the catalogue with -out instead of writing it")
)

// entry is a Spec of mapping.json with the fields that only the generator
// reads.
type entry struct {
	cryptography.Spec
	// Status and Quote state a notice the documentation makes in words
	// the generator does not detect by itself; Quote must be in the
	// documentation of the identifier, of its package or of the field.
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
	symbols                      map[string]string // exported identifier -> its documentation
	fields                       map[string]string // "Type.Field" -> documentation
	values                       map[string]string // exported string constant -> value
	aliases                      map[string]string // exported constant -> the constant it equals
	notices                      []cryptography.Notice
}

func main() {
	flag.Parse()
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

	var problems []string
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	// Every package is mapped or excluded, and nothing else is named.
	for path := range docs {
		_, mapped := m.Packages[path]
		_, excluded := m.Excluded[path]
		switch {
		case mapped && excluded:
			fail("%s is both mapped and excluded", path)
		case !mapped && !excluded:
			fail("%s is neither mapped nor excluded", path)
		}
	}
	for path := range m.Packages {
		if docs[path] == nil {
			fail("mapped package %s does not exist", path)
		}
	}
	for path, reason := range m.Excluded {
		if docs[path] == nil {
			fail("excluded package %s does not exist", path)
		}
		if strings.TrimSpace(reason) == "" {
			fail("excluded package %s has no reason", path)
		}
	}

	cat := &cryptography.Catalog{
		Sources: map[string]string{
			"go":                  pinnedGo,
			"golang.org/x/crypto": xcrypto,
			"cyclonedx":           "1.6, 1.7",
		},
		Packages: map[string]*cryptography.Package{},
	}
	resolve := func(path, name string, e *entry, where string) *cryptography.Spec {
		if e == nil {
			return nil
		}
		d := docs[path]
		s := e.Spec
		notices := append([]cryptography.Notice(nil), d.notices...)
		if name != "" {
			notices = append(notices, symbolNotices(path, name, d.symbols[name])...)
		}
		if e.Quote != "" || e.Status != "" {
			n, err := quoted(d, name, e.Status, e.Quote)
			if err != nil {
				fail("%s: %v", where, err)
			} else {
				notices = append(notices, n)
			}
		}
		for _, from := range e.StatusFrom {
			ns, err := noticesOf(docs, from)
			if err != nil {
				fail("%s: %v", where, err)
			}
			notices = append(notices, ns...)
		}
		s.Notices = dedupe(notices)
		if s.Quantum == "vulnerable" && s.NISTQuantumLevel == nil {
			zero := 0
			s.NISTQuantumLevel = &zero
		}
		for _, p := range validate(&s, enums) {
			fail("%s: %s", where, p)
		}
		return &s
	}

	for path, mp := range m.Packages {
		d := docs[path]
		if d == nil {
			continue
		}
		p := &cryptography.Package{Name: d.name, Module: d.module, Synopsis: d.synopsis, Symbols: map[string]*cryptography.Spec{}}
		p.Default = resolve(path, "", mp.Default, path+" default")
		for name, e := range mp.Symbols {
			if _, ok := d.symbols[name]; !ok {
				fail("%s.%s does not exist", path, name)
				continue
			}
			p.Symbols[name] = resolve(path, name, e, path+"."+name)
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
				fail("%s field %s does not exist", path, name)
				continue
			}
			if e.Quote != "" && !strings.Contains(normalize(text), normalize(e.Quote)) {
				fail("%s field %s: quote is not in its documentation", path, name)
				continue
			}
			field := *e
			field.Quote = "" // checked against the field's own documentation
			field.Status = ""
			s := resolve(path, "", &field, path+" field "+name)
			if e.Status != "" {
				s.Notices = dedupe(append(s.Notices, cryptography.Notice{Status: e.Status, Text: e.Quote, Source: path + "." + name}))
			}
			if p.Fields == nil {
				p.Fields = map[string]*cryptography.Spec{}
			}
			p.Fields[name] = s
		}
		if len(p.Symbols) == 0 {
			p.Symbols = nil
		}
		cat.Packages[path] = p
	}

	if err := addTLSSuites(cat, docs["crypto/tls"], m.Packages["crypto/tls"], fail); err != nil {
		return err
	}
	if err := checkSSH(cat, docs["golang.org/x/crypto/ssh"], m.Packages["golang.org/x/crypto/ssh"], fail); err != nil {
		return err
	}

	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New("the mapping does not match the documentation:\n  " + strings.Join(problems, "\n  "))
	}

	out, err := json.MarshalIndent(cat, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	if *check {
		old, err := os.ReadFile(*outPath)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, out) {
			return fmt.Errorf("%s is out of date: run go -C scripts/cryptography run . and commit the result", *outPath)
		}
		fmt.Printf("%s is up to date (%d packages, Go %s, golang.org/x/crypto %s)\n", *outPath, len(cat.Packages), pinnedGo, xcrypto)
		return nil
	}
	if err := os.WriteFile(*outPath, out, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d packages, Go %s, golang.org/x/crypto %s)\n", *outPath, len(cat.Packages), pinnedGo, xcrypto)
	return nil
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
// standard library's crypto tree and of golang.org/x/crypto.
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
	addValues := func(vals []*doc.Value) {
		for _, v := range vals {
			for _, spec := range v.Decl.Specs {
				vs := spec.(*ast.ValueSpec)
				text := vs.Doc.Text() + " " + vs.Comment.Text()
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

// firstSentence returns the first sentence of a normalized paragraph.
func firstSentence(p string) string {
	if i := strings.Index(p, ". "); i >= 0 {
		return p[:i+1]
	}
	return p
}

// deprecation returns the first sentence of the "Deprecated:" paragraph.
func deprecation(text string) (string, bool) {
	for _, p := range paragraphs(text) {
		if strings.HasPrefix(p, "Deprecated:") {
			return firstSentence(strings.TrimSpace(strings.TrimPrefix(p, "Deprecated:"))), true
		}
	}
	return "", false
}

// packageNotices reads the notices of a package's documentation.
func packageNotices(path, text string) []cryptography.Notice {
	var out []cryptography.Notice
	broken := ""
	for _, p := range paragraphs(text) {
		p = strings.TrimSpace(strings.TrimPrefix(p, "Deprecated:"))
		i := strings.Index(p, "is cryptographically broken")
		if i < 0 {
			continue
		}
		start := strings.LastIndex(p[:i], ". ") + 1
		broken = firstSentence(strings.TrimSpace(p[start:]))
		out = append(out, cryptography.Notice{Status: "broken", Text: broken, Source: path})
		break
	}
	if dep, ok := deprecation(text); ok && dep != broken {
		out = append(out, cryptography.Notice{Status: "deprecated", Text: dep, Source: path})
	}
	return out
}

// symbolNotices reads the notices of an identifier's documentation.
func symbolNotices(path, name, text string) []cryptography.Notice {
	if dep, ok := deprecation(text); ok {
		status := "deprecated"
		if strings.Contains(dep, "is cryptographically broken") {
			status = "broken"
		}
		return []cryptography.Notice{{Status: status, Text: dep, Source: path + "." + name}}
	}
	return nil
}

// quoted checks a hand-stated notice against the documentation.
func quoted(d *pkgDoc, name, status, quote string) (cryptography.Notice, error) {
	if status == "" || quote == "" {
		return cryptography.Notice{}, errors.New("a stated status needs both status and quote")
	}
	q := normalize(quote)
	if name != "" && strings.Contains(normalize(d.symbols[name]), q) {
		return cryptography.Notice{Status: status, Text: q, Source: d.path + "." + name}, nil
	}
	if strings.Contains(normalize(d.doc), q) {
		return cryptography.Notice{Status: status, Text: q, Source: d.path}, nil
	}
	return cryptography.Notice{}, fmt.Errorf("quote %q is not in the documentation", quote)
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
func validate(s *cryptography.Spec, e *enums) []string {
	var out []string
	bad := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if s.Name == "" {
		bad("no name")
	}
	switch s.AssetType {
	case "", "algorithm":
		if s.Protocol != nil {
			bad("an algorithm has no protocol")
		}
		if !e.primitive[s.Primitive] {
			bad("primitive %q is not a CycloneDX primitive", s.Primitive)
		}
	case "protocol":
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
	switch s.Quantum {
	case "", "vulnerable", "resistant", "hybrid":
	default:
		bad("quantum %q is not vulnerable, resistant or hybrid", s.Quantum)
	}
	if l := s.NISTQuantumLevel; l != nil && (*l < 0 || *l > 6) {
		bad("NIST quantum security level %d is out of range", *l)
	}
	for k := range s.Args {
		switch k {
		case "bits", "keyBytes", "hash", "curve", "block", "variant":
		default:
			bad("unknown argument kind %q", k)
		}
	}
	for _, k := range s.Inherit {
		if _, ok := s.Args[k]; !ok {
			bad("inherits %q without such an argument", k)
		}
	}
	has := func(kinds ...string) bool {
		for _, k := range kinds {
			if _, ok := s.Args[k]; ok {
				return true
			}
		}
		return false
	}
	for _, field := range []string{s.Name, s.Family, s.Param, s.Curve} {
		for _, p := range placeholder.FindAllString(field, -1) {
			ok := false
			switch p {
			case "{bits}":
				ok = has("bits", "keyBytes", "block")
			case "{hash}":
				ok = has("hash")
			case "{curve}":
				ok = has("curve")
			case "{block}":
				ok = has("block")
			}
			if !ok {
				bad("placeholder %s has no argument to fill it", p)
			}
		}
	}
	return out
}

// addTLSSuites adds a Spec for every cipher suite constant of crypto/tls,
// from the lists crypto/tls itself returns.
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
		spec := &cryptography.Spec{Name: su.s.Name, AssetType: "protocol", Protocol: proto}
		if su.insecure {
			spec.Notices = []cryptography.Notice{{Status: "insecure", Text: insecureDoc, Source: "crypto/tls.InsecureCipherSuites"}}
		}
		if p.Symbols == nil {
			p.Symbols = map[string]*cryptography.Spec{}
		}
		p.Symbols[name] = spec
	}
	return nil
}

// checkSSH checks that every SSH algorithm constant is mapped, that its
// identifier is the constant's value, and marks those
// golang.org/x/crypto/ssh.InsecureAlgorithms lists.
func checkSSH(cat *cryptography.Catalog, d *pkgDoc, mp *mappedPackage, fail func(string, ...any)) error {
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
			s.Notices = dedupe(append(s.Notices, cryptography.Notice{Status: "insecure", Text: insecureDoc, Source: "golang.org/x/crypto/ssh.InsecureAlgorithms"}))
		}
	}
	return nil
}
