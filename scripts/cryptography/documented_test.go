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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
)

// problemsOf builds the catalogue of the test pages (see rst_test.go) with a
// mapping that the generator accepts, after change has altered it, and
// returns what the generator refuses. The pages come from a cache folder
// made for the test: nothing is downloaded.
func problemsOf(t *testing.T, change func(m *documentedMapping)) []string {
	t.Helper()
	enums, err := loadEnums(filepath.Join("..", "..", "internal", "cyclonedx", "schemas"))
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	documents := map[string]string{}
	for name, text := range map[string]string{"ciphers.rst": page, "index.rst": contentsPage} {
		file := filepath.Join(cache, "example@1.0", name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		documents[name] = digest([]byte(text))
	}
	m := &documentedMapping{
		Language:  "example",
		Sources:   map[string]*documentedSource{"example": {Version: "1.0", URL: "https://example.invalid/1.0/", Contents: "index.rst"}},
		Documents: map[string]map[string]string{"example": documents},
		Omitted:   map[string]map[string]string{"example": {"about/index.rst": "about the project", "about/license.rst": "the license"}},
		Excluded:  map[string]string{"example.other": "not cryptography"},
		Modules: map[string]*documentedModule{"example.ciphers": {
			Source:  "example",
			Skipped: []string{"LIMIT", "second"},
			Symbols: map[string]*documentedEntry{
				"first": {Is: "AES-{bits}", Params: map[string]string{"keyBytes": "data"}, Bits: []int{128, 192, 256}},
				"derive": {Is: "PBKDF2", Notices: []statedNotice{
					{Status: "deprecated", Quote: "Use first instead."},
					{Status: "insecure", Quote: "Do not use them."}, // of the module
				}},
				"Box": {Is: "{block}-XTS", Inherit: []string{"block"}, Bits: []int{128, 256}, DoubleKey: "A box."},
			},
		}},
	}
	change(m)
	algorithms := map[string]*cryptography.Spec{
		"AES-{bits}":  {Name: "AES-{bits}", Family: "AES", Primitive: "block-cipher", Param: "{bits}"},
		"PBKDF2":      {Name: "PBKDF2", Family: "PBKDF2", Primitive: "kdf"},
		"{block}-XTS": {Name: "{block}-XTS", Family: "{block}", Primitive: "block-cipher", Mode: "other"},
	}
	g := &generator{enums: enums}
	b := &languageBuilder{g: g, m: m, algorithms: algorithms, used: map[string]bool{}, file: "example.json"}
	lc, err := b.build(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.problems) == 0 {
		box := lc.Modules["example.ciphers"].Symbols["Box"]
		if box == nil || !box.DoubleKey {
			t.Errorf("the catalogue does not say that the key of Box is two keys: %+v", box)
		}
	}
	return g.problems
}

// TestDocumentedRefusals checks what stops the generator for a language
// whose catalogue comes from documentation pages. A fact in the catalogue
// must be on the pages, said about the name it is given to.
func TestDocumentedRefusals(t *testing.T) {
	symbols := func(m *documentedMapping) map[string]*documentedEntry {
		return m.Modules["example.ciphers"].Symbols
	}
	for _, tc := range []struct {
		name   string
		change func(m *documentedMapping)
		want   string // a part of a problem; empty for no problem
	}{
		{"the mapping as it is", func(m *documentedMapping) {}, ""},
		{"a notice that quotes the text of another name", func(m *documentedMapping) {
			symbols(m)["first"].Notices = []statedNotice{{Status: "deprecated", Quote: "Use first instead."}}
		}, `first: quote "Use first instead." is not one or more whole sentences of the documentation`},
		{"a notice that names where its quote is", func(m *documentedMapping) {
			symbols(m)["first"].Notices = []statedNotice{{Status: "deprecated", Quote: "Use first instead.", From: "example.ciphers.derive"}}
		}, ""},
		{"a notice that quotes half a sentence", func(m *documentedMapping) {
			symbols(m)["derive"].Notices[0].Quote = "Use first"
		}, "is not one or more whole sentences of the documentation"},
		{"a notice without a status", func(m *documentedMapping) {
			symbols(m)["derive"].Notices[0].Status = ""
		}, "a notice needs both a status and a quote"},
		{"a notice with a status of its own", func(m *documentedMapping) {
			symbols(m)["derive"].Notices[0].Status = "weak"
		}, `status "weak" is not one of`},
		{"a double key that the text of the name does not state", func(m *documentedMapping) {
			symbols(m)["Box"].DoubleKey = "Derives a key."
		}, `Box: doubleKey "Derives a key." is not one or more whole sentences of the documentation of the identifier`},
		{"a double key for a name that is no mode", func(m *documentedMapping) {
			symbols(m)["first"].DoubleKey = "Both constructors share this text."
		}, "first: doubleKey is for a mode of operation that is named after its block cipher"},
		{"a name that is not on the page", func(m *documentedMapping) {
			symbols(m)["third"] = &documentedEntry{Is: "PBKDF2"}
		}, "example.ciphers.third is not declared by the documentation"},
		{"a name of the page that is not mapped", func(m *documentedMapping) {
			delete(symbols(m), "derive")
		}, "derive is neither mapped nor skipped"},
		{"a name that is mapped and skipped", func(m *documentedMapping) {
			m.Modules["example.ciphers"].Skipped = []string{"LIMIT", "second", "derive"}
		}, "derive is both mapped and skipped"},
		{"a parameter that the signature does not have", func(m *documentedMapping) {
			symbols(m)["first"].Params = map[string]string{"keyBytes": "key"}
		}, `first: the documented signature has no parameter "key"`},
		{"an algorithm that is not described", func(m *documentedMapping) {
			symbols(m)["derive"].Is = "scrypt"
		}, `derive: algorithms.json has no "scrypt"`},
		{"a page that the table of contents lists and nobody decided on", func(m *documentedMapping) {
			delete(m.Omitted["example"], "about/index.rst")
		}, "the page about/index.rst is neither read nor left out with a reason"},
		{"a page left out without a reason", func(m *documentedMapping) {
			m.Omitted["example"]["about/index.rst"] = ""
		}, "the page about/index.rst is neither read nor left out with a reason"},
		{"a page left out that is read", func(m *documentedMapping) {
			m.Omitted["example"]["ciphers.rst"] = "about ciphers"
		}, "the page ciphers.rst is left out, but it is read or no table of contents lists it"},
		{"a page left out that no table of contents lists", func(m *documentedMapping) {
			m.Omitted["example"]["about/gone.rst"] = "removed"
		}, "the page about/gone.rst is left out, but it is read or no table of contents lists it"},
		{"a source without a page with its table of contents", func(m *documentedMapping) {
			m.Sources["example"].Contents = ""
		}, `the page with the table of contents, "", is not one of its documents`},
		{"one attribute of a class that is mapped and one that is not", func(m *documentedMapping) {
			symbols(m)["Box.size"] = &documentedEntry{Is: "PBKDF2"}
		}, "Box.mode is neither mapped nor skipped"},
		{"one attribute of a class that is mapped and one that is skipped", func(m *documentedMapping) {
			symbols(m)["Box.size"] = &documentedEntry{Is: "PBKDF2"}
			m.Modules["example.ciphers"].Skipped = []string{"LIMIT", "second", "Box.mode"}
		}, ""},
		{"a module of the page that is not mapped", func(m *documentedMapping) {
			delete(m.Excluded, "example.other")
		}, "module example.other is neither mapped nor excluded"},
		{"a module that no page documents", func(m *documentedMapping) {
			m.Excluded["example.gone"] = "removed"
		}, "excluded module example.gone is not documented by any page"},
		{"another library", func(m *documentedMapping) {
			m.Unread = map[string]string{"other": "Other"}
		}, ""},
		{"another library without its project", func(m *documentedMapping) {
			m.Unread = map[string]string{"other": ""}
		}, "unread library other needs the name of its project"},
		{"another library by the name of a module inside it", func(m *documentedMapping) {
			m.Unread = map[string]string{"other.ciphers": "Other"}
		}, "unread library other.ciphers needs"},
		{"another library that the pages document", func(m *documentedMapping) {
			m.Unread = map[string]string{"example": "Example"}
		}, "unread library example needs"},
	} {
		problems := problemsOf(t, tc.change)
		switch {
		case tc.want == "" && len(problems) != 0:
			t.Errorf("%s: refused: %q", tc.name, problems)
		case tc.want != "" && !strings.Contains(strings.Join(problems, "\n"), tc.want):
			t.Errorf("%s: problems %q, want one with %q", tc.name, problems, tc.want)
		}
	}
}

// TestDocumentPaths checks that a pinned page is read from the cache
// folder, and that the name of a page cannot lead out of that folder.
func TestDocumentPaths(t *testing.T) {
	cache := t.TempDir()
	file := filepath.Join(cache, "example@1.0", "ciphers.rst")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(page), 0600); err != nil {
		t.Fatal(err)
	}
	src := &documentedSource{Version: "1.0", URL: "https://example.invalid/1.0/"}
	if text, err := fetchDocument(cache, "example", src, "ciphers.rst", digest([]byte(page))); err != nil || string(text) != page {
		t.Errorf("the pinned page: %v", err)
	}
	for _, name := range []string{"", "../ciphers.rst", "/ciphers.rst", "a/../ciphers.rst"} {
		if _, err := fetchDocument(cache, "example", src, name, digest([]byte(page))); err == nil || !strings.Contains(err.Error(), "not a plain path") {
			t.Errorf("document %q: %v, want a refusal of the path", name, err)
		}
	}
}

// TestLoadAlgorithms checks that an algorithm must be the same asset as each
// entry of the Go catalogue with its name.
func TestLoadAlgorithms(t *testing.T) {
	file := filepath.Join(t.TempDir(), "algorithms.json")
	if err := os.WriteFile(file, []byte(`{"SHAKE128": {"primitive": "xof", "param": "128"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		param string
		want  int
	}{{"128", 0}, {"", 1}} {
		g := &generator{}
		_, err := g.loadAlgorithms(file, &cryptography.Catalog{Packages: map[string]*cryptography.Package{"crypto/sha3": {Symbols: map[string]*cryptography.Spec{
			"NewSHAKE128": {Name: "SHAKE128", Primitive: "xof", Param: "128"},
			"SHAKE128":    {Name: "SHAKE128", Primitive: "xof", Param: c.param},
		}}}})
		if err != nil || len(g.problems) != c.want {
			t.Errorf("a Go entry with the parameter %q: %v, problems %q", c.param, err, g.problems)
		}
	}
}
