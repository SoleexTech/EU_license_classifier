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

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
)

// This file writes the catalogue of every language other than Go. Such a
// language has no tool like go/doc, so its catalogue is generated from the
// pages of the official documentation, pinned by version and by SHA-256.
//
// languages/<id>.json says by hand which algorithm each identifier names,
// by the key of the algorithm in algorithms.json, where every algorithm is
// described once for all these languages. The generator checks that
//
//   - every page has the SHA-256 the mapping records;
//   - every page that the documentation's tables of contents lead to is
//     read, or left out with a reason;
//   - every module a page documents is mapped or excluded with a reason,
//     and every name of a mapped module is mapped or skipped, unless the
//     mapping says why the rest of the module is left out;
//   - every mapped identifier is declared on a page, and every parameter
//     the mapping names is in the signature declared there;
//   - every notice quotes whole sentences of the documentation;
//   - every value is one of CycloneDX, as for Go;
//   - an algorithm of algorithms.json that the Go catalogue has too is
//     described there in the same way.
//
// A notice is never found by the generator itself here: the mapping states
// each one, with its status and the sentences it quotes.

// documentedMapping is languages/<id>.json.
type documentedMapping struct {
	// Language is the Language.ID of the cryptography package and the name
	// of the file.
	Language string `json:"language"`
	// Sources are the documentations, by a short name such as "cpython".
	Sources map[string]*documentedSource `json:"sources"`
	// Documents lists the pages of each source: their path under the URL of
	// the source, and their SHA-256.
	Documents map[string]map[string]string `json:"documents"`
	// Omitted gives the reason for each page that the tables of contents of
	// a source lead to and that is not read. The pages below it are left
	// out with it.
	Omitted map[string]map[string]string `json:"omitted,omitempty"`
	// Excluded gives the reason for each module that the pages document and
	// the catalogue leaves out.
	Excluded map[string]string `json:"excluded"`
	// Unread names other libraries for cryptography: the name a program
	// imports and the project it belongs to. See LanguageCatalog.Unread.
	Unread map[string]string `json:"unread,omitempty"`
	// Names are the tables of algorithm names that a program gives as a
	// string.
	Names   map[string]*documentedNames  `json:"names"`
	Modules map[string]*documentedModule `json:"modules"`
}

// documentedSource is one documentation at one version.
type documentedSource struct {
	Version string `json:"version"`
	// URL is where the pages are. It holds the version, so that a page
	// cannot change.
	URL string `json:"url"`
	// Contents is the page whose table of contents leads to every other
	// page, or to those of the chapter on cryptography.
	Contents string `json:"contents"`
}

// documentedNames is a table of names: each name stands for the identifier
// of that name in Module ("sha256" for hashlib.sha256).
type documentedNames struct {
	Module string   `json:"module"`
	Names  []string `json:"names"`
}

type documentedModule struct {
	Source string `json:"source"`
	// Rest says why the names that Symbols does not list are left out. When
	// it is empty, every name the pages declare for the module must be in
	// Symbols or in Skipped, so that a new name in a later version stops
	// the generator until someone decides what it is.
	Rest    string   `json:"rest,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
	// Notices apply to every identifier of the module.
	Notices []statedNotice              `json:"notices,omitempty"`
	Symbols map[string]*documentedEntry `json:"symbols"`
}

// documentedEntry says what one identifier names.
type documentedEntry struct {
	// Is is the key of the algorithm in algorithms.json.
	Is        string   `json:"is"`
	Functions []string `json:"functions,omitempty"`
	// Params names, by argument kind (see cryptography.Spec.Args), the
	// parameter of the documented signature that holds the argument. The
	// generator works out its position and its keyword.
	Params  map[string]string `json:"params,omitempty"`
	Tables  map[string]string `json:"tables,omitempty"`
	Bits    []int             `json:"bits,omitempty"`
	Inherit []string          `json:"inherit,omitempty"`
	Notices []statedNotice    `json:"notices,omitempty"`
	// DoubleKey quotes the sentences of the identifier's documentation that
	// say that the key of this mode is two keys of its block cipher (see
	// cryptography.Spec.DoubleKey). They must be whole sentences, as for a
	// notice.
	DoubleKey string `json:"doubleKey,omitempty"`
}

// statedNotice is a notice the mapping states. Quote must be one or more
// whole sentences of the documentation: of the identifier, or else of its
// module. From names another module, or an identifier with its module, when
// the sentences are there.
type statedNotice struct {
	Status string `json:"status"`
	Quote  string `json:"quote"`
	From   string `json:"from,omitempty"`
}

// loadAlgorithms reads algorithms.json. The key of an entry is its name
// unless the entry gives one.
func (g *generator) loadAlgorithms(file string, goCatalog *cryptography.Catalog) (map[string]*cryptography.Spec, error) {
	var algorithms map[string]*cryptography.Spec
	if err := readJSON(file, &algorithms); err != nil {
		return nil, err
	}
	var goSpecs []*cryptography.Spec
	for _, p := range goCatalog.Packages {
		goSpecs = append(goSpecs, p.Default)
		for _, s := range p.Symbols {
			goSpecs = append(goSpecs, s)
		}
		for _, s := range p.Fields {
			goSpecs = append(goSpecs, s)
		}
	}
	for key, s := range algorithms {
		if s == nil {
			g.fail("%s: %s has no description", file, key)
			delete(algorithms, key)
			continue
		}
		if s.Name == "" {
			s.Name = key
		}
		if len(s.Args)+len(s.Keywords)+len(s.Tables)+len(s.Functions)+len(s.Bits)+len(s.Inherit)+len(s.Notices) > 0 || s.When != "" {
			g.fail("%s: %s: arguments, functions, key sizes and notices belong to the identifier of a language, not to the algorithm", file, key)
		}
		if s.Quantum == cryptography.QuantumVulnerable && s.NISTQuantumLevel == nil {
			zero := 0
			s.NISTQuantumLevel = &zero
		}
		// The same algorithm must be the same asset whatever the language.
		for _, other := range goSpecs {
			if other != nil && other.Name == s.Name && other.Primitive == s.Primitive && assetType(other) == assetType(s) && !sameAlgorithm(s, other) {
				g.fail("%s: %s is not described as in the Go catalogue", file, key)
				break
			}
		}
	}
	return algorithms, nil
}

func assetType(s *cryptography.Spec) string {
	if s.AssetType == "" {
		return cryptography.AssetAlgorithm
	}
	return s.AssetType
}

// sameAlgorithm reports whether two Specs give the same asset: the fields
// that the scanner's asset key is made of.
func sameAlgorithm(a, b *cryptography.Spec) bool {
	level := func(s *cryptography.Spec) int {
		if s.NISTQuantumLevel == nil {
			return -1
		}
		return *s.NISTQuantumLevel
	}
	protocol := func(s *cryptography.Spec) string {
		if s.Protocol == nil {
			return ""
		}
		return s.Protocol.Type + "|" + s.Protocol.Version
	}
	return a.Family == b.Family && a.Mode == b.Mode && a.Padding == b.Padding && a.Curve == b.Curve &&
		a.Param == b.Param && a.Quantum == b.Quantum && level(a) == level(b) && protocol(a) == protocol(b)
}

// documented writes the catalogue of every language that has a mapping in
// dir. used records the algorithms of algorithms.json that a mapping names.
func (g *generator) documented(dir, cache string, algorithms map[string]*cryptography.Spec) (map[string]*cryptography.LanguageCatalog, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	out := map[string]*cryptography.LanguageCatalog{}
	used := map[string]bool{}
	for _, file := range files {
		var m documentedMapping
		if err := readJSON(file, &m); err != nil {
			return nil, err
		}
		if id := strings.TrimSuffix(filepath.Base(file), ".json"); m.Language != id {
			return nil, fmt.Errorf("%s: the language is %q; the file name says %q", file, m.Language, id)
		}
		b := &languageBuilder{g: g, m: &m, algorithms: algorithms, used: used, file: file}
		lc, err := b.build(cache)
		if err != nil {
			return nil, err
		}
		out[m.Language] = lc
	}
	for key := range algorithms {
		if !used[key] {
			g.fail("algorithms.json: no language uses %s", key)
		}
	}
	return out, nil
}

// languageBuilder builds the catalogue of one language.
type languageBuilder struct {
	g          *generator
	m          *documentedMapping
	algorithms map[string]*cryptography.Spec
	used       map[string]bool
	file       string
	// modules is what the pages say about each module, and declared names
	// the source whose pages document it.
	modules  map[string]*rstModule
	declared map[string]string
}

func (b *languageBuilder) fail(format string, args ...any) {
	b.g.fail("%s: %s", b.file, fmt.Sprintf(format, args...))
}

func (b *languageBuilder) build(cache string) (*cryptography.LanguageCatalog, error) {
	m := b.m
	lc := &cryptography.LanguageCatalog{
		Language: m.Language,
		Sources:  map[string]string{"cyclonedx": "1.6, 1.7"},
		Modules:  map[string]*cryptography.Module{},
	}
	b.modules = map[string]*rstModule{}
	b.declared = map[string]string{}
	for _, source := range sortedKeys(m.Sources) {
		src := m.Sources[source]
		if src.Version == "" || !strings.HasPrefix(src.URL, "https://") || !strings.HasSuffix(src.URL, "/") || !strings.Contains(src.URL, src.Version) {
			return nil, fmt.Errorf("%s: source %s needs a version and an https URL that holds the version and ends with a slash", b.file, source)
		}
		lc.Sources[source] = src.Version
		// Read every page first: a link to a page shows its title.
		pages := map[string]*rstPage{}
		titles := map[string]string{}
		for _, name := range sortedKeys(m.Documents[source]) {
			text, err := fetchDocument(cache, source, src, name, m.Documents[source][name])
			if err != nil {
				return nil, err
			}
			pages[name] = newRSTPage(string(text))
			titles["/"+strings.TrimSuffix(name, path.Ext(name))] = pages[name].title
			lc.Documents = append(lc.Documents, cryptography.Document{Source: source, URL: src.URL + name, SHA256: m.Documents[source][name]})
		}
		b.contents(source, src.Contents, pages)
		modules := map[string]*rstModule{}
		for _, name := range sortedKeys(pages) {
			pages[name].modules(modules, titles)
		}
		for name, mod := range modules {
			if other, dup := b.declared[name]; dup {
				b.fail("module %s is documented by %s and by %s", name, other, source)
				continue
			}
			b.declared[name] = source
			b.modules[name] = mod
		}
	}
	for source := range m.Documents {
		if m.Sources[source] == nil {
			b.fail("documents of %s: no such source", source)
		}
	}
	// Every module the pages document is mapped or excluded.
	for name := range b.declared {
		_, mapped := m.Modules[name]
		_, excluded := m.Excluded[name]
		switch {
		case mapped && excluded:
			b.fail("module %s is both mapped and excluded", name)
		case !mapped && !excluded:
			b.fail("module %s is neither mapped nor excluded", name)
		}
	}
	for name := range m.Excluded {
		if b.declared[name] == "" {
			b.fail("excluded module %s is not documented by any page", name)
		}
	}
	for _, name := range sortedKeys(m.Modules) {
		mm := m.Modules[name]
		switch {
		case b.declared[name] == "":
			b.fail("mapped module %s is not documented by any page", name)
			continue
		case b.declared[name] != mm.Source:
			b.fail("module %s: the source is %q; its page is of %q", name, mm.Source, b.declared[name])
			continue
		}
		lc.Modules[name] = b.module(name, mm)
	}
	lc.Unread = m.Unread
	covered := map[string]bool{}
	for name := range b.declared {
		first, _, _ := strings.Cut(name, ".")
		covered[first] = true
	}
	for name, project := range m.Unread {
		if project == "" || strings.Contains(name, ".") || covered[name] {
			b.fail("unread library %s needs the name of its project, and must be the start of an import that no page documents", name)
		}
	}
	// The tables of names, and the tables the identifiers refer to.
	for table, t := range m.Names {
		mod := lc.Modules[t.Module]
		if mod == nil {
			b.fail("names %s: module %s is not mapped", table, t.Module)
			continue
		}
		if lc.Names == nil {
			lc.Names = map[string]map[string]*cryptography.Spec{}
		}
		lc.Names[table] = map[string]*cryptography.Spec{}
		for _, n := range t.Names {
			spec := mod.Symbols[n]
			if spec == nil || n != strings.ToLower(n) {
				b.fail("names %s: %q must be a mapped identifier of %s, in lower case", table, n, t.Module)
				continue
			}
			// The name stands for the algorithm, not for a call: what the
			// Spec says about arguments does not apply.
			s := *spec
			s.Args, s.Keywords, s.Tables, s.Bits, s.Inherit = nil, nil, nil, nil, nil
			lc.Names[table][n] = &s
		}
	}
	for name, mod := range lc.Modules {
		for symbol, s := range mod.Symbols {
			for _, table := range s.Tables {
				if lc.Names[table] == nil {
					b.fail("%s.%s: no table of names %q", name, symbol, table)
				}
			}
		}
	}
	return lc, nil
}

// contents follows the tables of contents of a documentation, from the page
// start. Each page they list must be read, or left out with a reason: a page
// that a later release adds must not go unnoticed.
func (b *languageBuilder) contents(source, start string, pages map[string]*rstPage) {
	if pages[start] == nil {
		b.fail("source %s: the page with the table of contents, %q, is not one of its documents", source, start)
		return
	}
	omitted := b.m.Omitted[source]
	listed := map[string]bool{start: true}
	for queue := []string{start}; len(queue) > 0; queue = queue[1:] {
		for _, name := range pages[queue[0]].contents(queue[0]) {
			if listed[name] {
				continue
			}
			listed[name] = true
			switch {
			case pages[name] != nil:
				queue = append(queue, name)
			case omitted[name] == "":
				b.fail("source %s: the page %s is neither read nor left out with a reason", source, name)
			}
		}
	}
	for _, name := range sortedKeys(omitted) {
		if !listed[name] || pages[name] != nil {
			b.fail("source %s: the page %s is left out, but it is read or no table of contents lists it", source, name)
		}
	}
}

// module builds one module of the catalogue.
func (b *languageBuilder) module(name string, mm *documentedModule) *cryptography.Module {
	doc := b.modules[name]
	out := &cryptography.Module{Source: mm.Source, Symbols: map[string]*cryptography.Spec{}}
	// A class of which an attribute is mapped is a list of algorithms
	// (KEM.X25519): each of its attributes is then a name to decide on.
	lists := map[string]bool{}
	for n := range mm.Symbols {
		if d := doc.decls[n]; d != nil && !d.top && d.kind == "attribute" {
			lists[n[:strings.LastIndex(n, ".")]] = true
		}
	}
	toDecide := func(n string) bool {
		d := doc.decls[n]
		return d != nil && (d.top || d.kind == "attribute" && lists[n[:strings.LastIndex(n, ".")]])
	}
	skipped := map[string]bool{}
	for _, n := range mm.Skipped {
		skipped[n] = true
		if !toDecide(n) {
			b.fail("%s: skipped name %s is not declared by the documentation", name, n)
		}
		if mm.Symbols[n] != nil {
			b.fail("%s: %s is both mapped and skipped", name, n)
		}
	}
	if mm.Rest == "" {
		for n := range doc.decls {
			if toDecide(n) && mm.Symbols[n] == nil && !skipped[n] {
				b.fail("%s: %s is neither mapped nor skipped", name, n)
			}
		}
	} else if len(mm.Skipped) > 0 {
		b.fail("%s: a module with a reason for the rest needs no skipped names", name)
	}
	var shared []cryptography.Notice
	for _, n := range mm.Notices {
		notice, err := b.notice(n, name, "")
		if err != nil {
			b.fail("%s: %v", name, err)
			continue
		}
		shared = append(shared, notice)
	}
	for _, symbol := range sortedKeys(mm.Symbols) {
		if s := b.spec(name, symbol, mm.Symbols[symbol], shared); s != nil {
			out.Symbols[symbol] = s
		}
	}
	return out
}

// spec builds the Spec of one identifier.
func (b *languageBuilder) spec(module, symbol string, e *documentedEntry, shared []cryptography.Notice) *cryptography.Spec {
	where := module + "." + symbol
	if e == nil {
		b.fail("%s: no description", where)
		return nil
	}
	decl := b.modules[module].decls[symbol]
	if decl == nil {
		b.fail("%s is not declared by the documentation", where)
		return nil
	}
	algorithm := b.algorithms[e.Is]
	if algorithm == nil {
		b.fail("%s: algorithms.json has no %q", where, e.Is)
		return nil
	}
	b.used[e.Is] = true
	s := *algorithm
	s.Functions, s.Bits, s.Inherit = e.Functions, e.Bits, e.Inherit
	if len(e.Tables) > 0 {
		s.Tables = e.Tables
	}
	for _, kind := range sortedKeys(e.Params) {
		var param *rstParam
		for i := range decl.params {
			if decl.params[i].name == e.Params[kind] {
				param = &decl.params[i]
			}
		}
		if param == nil {
			b.fail("%s: the documented signature has no parameter %q", where, e.Params[kind])
			continue
		}
		if param.index >= 0 {
			if s.Args == nil {
				s.Args = map[string]int{}
			}
			s.Args[kind] = param.index
		}
		if param.keyword {
			if s.Keywords == nil {
				s.Keywords = map[string]string{}
			}
			s.Keywords[kind] = param.name
		}
	}
	notices := append([]cryptography.Notice(nil), shared...)
	for _, n := range e.Notices {
		notice, err := b.notice(n, module, symbol)
		if err != nil {
			b.fail("%s: %v", where, err)
			continue
		}
		notices = append(notices, notice)
	}
	s.Notices = dedupe(notices)
	if e.DoubleKey != "" {
		switch quote := strings.Join(strings.Fields(e.DoubleKey), " "); {
		case s.Mode == "" || !strings.Contains(s.Name, "{block}"):
			b.fail("%s: doubleKey is for a mode of operation that is named after its block cipher", where)
		case !wholeSentencesOf(decl.paragraphs, quote):
			b.fail("%s: doubleKey %q is not one or more whole sentences of the documentation of the identifier", where, e.DoubleKey)
		default:
			s.DoubleKey = true
		}
	}
	for _, p := range validate(&s, b.g.enums, true) {
		b.fail("%s: %s", where, p)
	}
	return &s
}

// notice checks a stated notice and returns it. The notice cites the
// identifier when the sentences are in its own text, and its module
// otherwise.
func (b *languageBuilder) notice(n statedNotice, module, symbol string) (cryptography.Notice, error) {
	if n.Status == "" || n.Quote == "" {
		return cryptography.Notice{}, errors.New("a notice needs both a status and a quote")
	}
	if cryptography.Severity(n.Status) == 0 {
		return cryptography.Notice{}, fmt.Errorf("status %q is not one of %s", n.Status, strings.Join(cryptography.Statuses, ", "))
	}
	type text struct {
		source     string
		paragraphs []string
	}
	var texts []text
	switch {
	case n.From == "":
		if symbol != "" {
			texts = append(texts, text{module + "." + symbol, b.modules[module].decls[symbol].paragraphs})
		}
		texts = append(texts, text{module, b.modules[module].paragraphs})
	case b.modules[n.From] != nil:
		texts = append(texts, text{n.From, b.modules[n.From].paragraphs})
	default:
		// An identifier with its module: the module is the longest one.
		for i := len(n.From) - 1; i > 0 && texts == nil; i-- {
			if n.From[i] != '.' {
				continue
			}
			if mod := b.modules[n.From[:i]]; mod != nil && mod.decls[n.From[i+1:]] != nil {
				texts = append(texts, text{n.From, mod.decls[n.From[i+1:]].paragraphs})
			}
		}
		if texts == nil {
			return cryptography.Notice{}, fmt.Errorf("from %q: the documentation has no such module or identifier", n.From)
		}
	}
	q := strings.Join(strings.Fields(n.Quote), " ")
	for _, t := range texts {
		if wholeSentencesOf(t.paragraphs, q) {
			return cryptography.Notice{Status: n.Status, Text: q, Source: t.source}, nil
		}
	}
	return cryptography.Notice{}, fmt.Errorf("quote %q is not one or more whole sentences of the documentation", n.Quote)
}

// fetchDocument returns a page of documentation, from the cache directory
// when it is there and from its URL otherwise. Either way the page must
// have the SHA-256 the mapping records: a page that changed stops the
// generator.
func fetchDocument(cache, source string, src *documentedSource, name, sum string) ([]byte, error) {
	if name == "" || path.Clean("/"+name) != "/"+name {
		return nil, fmt.Errorf("document %q of %s: not a plain path", name, source)
	}
	file := filepath.Join(cache, strings.ReplaceAll(source, "/", "_")+"@"+src.Version, filepath.FromSlash(name))
	if text, err := os.ReadFile(file); err == nil && digest(text) == sum {
		return text, nil
	}
	url := src.URL + name
	client := &http.Client{Timeout: time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("cannot download %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cannot download %s: %s", url, resp.Status)
	}
	const limit = 16 << 20
	text, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("cannot download %s: %v", url, err)
	}
	if len(text) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", url, limit)
	}
	if got := digest(text); got != sum {
		return nil, fmt.Errorf("%s has the SHA-256 %s; the mapping records %s", url, got, sum)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, text, 0o644); err != nil {
		return nil, err
	}
	return text, nil
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
