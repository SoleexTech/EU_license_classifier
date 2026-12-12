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

package cryptography

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLanguages checks the list of languages, and that each one has what a
// language needs: a catalogue with its sources, and fixtures. TestFixtures
// checks the fixtures themselves.
func TestLanguages(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	all := Languages()
	if len(all) == 0 || all[0].ID != "go" {
		t.Fatalf("the first language is not Go: %+v", all)
	}
	ids := map[string]bool{}
	extensions := map[string]string{}
	sha256 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, l := range all {
		if l.ID == "" || l.ID != strings.ToLower(l.ID) || l.Name == "" || ids[l.ID] {
			t.Errorf("language %+v: the ID is empty, not in lower case or used twice, or the name is empty", l)
		}
		ids[l.ID] = true
		if len(l.Extensions) == 0 {
			t.Errorf("%s: no file name extension", l.ID)
		}
		for _, e := range l.Extensions {
			if !strings.HasPrefix(e, ".") || e != strings.ToLower(e) {
				t.Errorf("%s: extension %q is not a dot and lower case letters", l.ID, e)
			}
			if other, taken := extensions[e]; taken {
				t.Errorf("extension %s is of %s and of %s", e, other, l.ID)
			}
			extensions[e] = l.ID
			if got, ok := LanguageOf(filepath.Join("dir", "file"+e)); !ok || got.ID != l.ID {
				t.Errorf("LanguageOf(file%s) = %q, %v", e, got.ID, ok)
			}
		}
		if l.read == nil {
			t.Errorf("%s: no reader", l.ID)
		}

		// The catalogue and where it comes from.
		sources := c.SourcesOf(l.ID)
		if sources["cyclonedx"] == "" || len(sources) < 2 {
			t.Errorf("%s: sources %v: want the documentation it was generated from and the CycloneDX versions", l.ID, sources)
		}
		if l.ID == "go" {
			if len(c.Packages) == 0 {
				t.Errorf("go: the catalogue has no package")
			}
			continue
		}
		lc := c.Languages[l.ID]
		if lc == nil || lc.Language != l.ID || len(lc.Modules) == 0 {
			t.Errorf("%s: no catalogue", l.ID)
			continue
		}
		t.Logf("%s: %d modules from %v, %d documents", l.ID, len(lc.Modules), lc.Sources, len(lc.Documents))
		if len(lc.Documents) == 0 {
			t.Errorf("%s: the catalogue names no document", l.ID)
		}
		for _, d := range lc.Documents {
			version := lc.Sources[d.Source]
			if version == "" || !strings.HasPrefix(d.URL, "https://") || !strings.Contains(d.URL, version) || !sha256.MatchString(d.SHA256) {
				t.Errorf("%s: document %+v: want a source of the catalogue, an https URL with its version and a SHA-256", l.ID, d)
			}
		}
	}
	for id := range c.Languages {
		if !ids[id] {
			t.Errorf("the catalogue of %s is of no language in the list", id)
		}
	}
	if len(c.SourcesOf()) < len(c.Sources) {
		t.Errorf("SourcesOf() = %v: want the sources of every language", c.SourcesOf())
	}

	for _, name := range []string{"README", "notes.txt", "main.GO", "script.Py", "archive.py.bak", ".py"} {
		if l, ok := LanguageOf(name); ok && name != ".py" {
			t.Errorf("LanguageOf(%q) = %s; want none", name, l.ID)
		}
	}
}

// TestTestFiles covers which files and directories each language takes for
// tests or passes over.
func TestTestFiles(t *testing.T) {
	languageOf := func(name string) Language {
		l, ok := LanguageOf(name)
		if !ok {
			t.Fatalf("%s: no language", name)
		}
		return l
	}
	for _, c := range []struct {
		name string
		dirs []string
		want bool
	}{
		{"main.go", nil, false},
		{"main_test.go", nil, true},
		{"test_main.go", nil, false},
		{"main.go", []string{"tests"}, false},
		{"app.py", nil, false},
		{"test_app.py", nil, true},
		{"app_test.py", nil, true},
		{"conftest.py", nil, true},
		{"testing.py", nil, false},
		{"contest.py", nil, false},
		{"app.py", []string{"tests"}, true},
		{"app.py", []string{"pkg", "test", "data"}, true},
		{"app.py", []string{"testing"}, false},
		{"app.pyw", []string{"src"}, false},
	} {
		if got := languageOf(c.name).IsTest(c.name, c.dirs); got != c.want {
			t.Errorf("IsTest(%q, %v) = %v, want %v", c.name, c.dirs, got, c.want)
		}
	}
	for _, c := range []struct {
		file, dir string
		want      bool
	}{
		{"x.go", "testdata", true},
		{"x.go", "_old", true},
		{"x.go", "vendor", false},
		{"x.py", "testdata", false},
		{"x.py", "_private", false},
	} {
		if got := languageOf(c.file).SkipsDir(c.dir); got != c.want {
			t.Errorf("%s: SkipsDir(%q) = %v, want %v", c.file, c.dir, got, c.want)
		}
	}
}

// TestLexer checks the tokens of the reader for the languages other than
// Go, in Python's syntax.
func TestLexer(t *testing.T) {
	show := func(toks []sourceToken) string {
		var out []string
		for _, tok := range toks {
			switch tok.kind {
			case tokNewline:
				out = append(out, "NL")
			case tokString:
				mark := "S"
				if !tok.constant {
					mark = "F"
				}
				out = append(out, mark+"("+tok.text+")")
			default:
				out = append(out, tok.text)
			}
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct{ name, src, want string }{
		{"statement", "a = b.c(1, 2)\n", "a = b . c ( 1 , 2 ) NL"},
		{"comment", "a = 1  # b = 2\n# c\nd", "a = 1 NL d NL"},
		{"line inside brackets", "f(a,\n  b)\ng", "f ( a , b ) NL g NL"},
		{"backslash", "a = \\\n  b\nc", "a = b NL c NL"},
		{"semicolon", "a; b", "a NL b NL"},
		{"blank lines", "\n\na\n\n\nb\n", "a NL b NL"},
		{"strings", `a = 'x' "y"`, "a = S(x) S(y) NL"},
		{"escapes", `'a\'b\n\x41\\'`, "S(a'b\nA\\) NL"},
		{"raw string", `r'a\nb'`, `S(a\nb) NL`},
		{"bytes", `b'\x00\x01' B"ab"`, "S(\x00\x01) S(ab) NL"},
		{"escapes of bytes", `b'\x41\102\0\u0041\q'`, "S(AB\x00\\u0041\\q) NL"},
		{"escapes of text", `'\u00e9\U0001F600\101\q'`, "S(é😀A\\q) NL"},
		{"escape without a known value", `'\N{BULLET}' '\xZ'`, "F() F(Z) NL"},
		{"triple quotes", "'''a\n'b'\n''' x", "S(a\n'b'\n) x NL"},
		{"f-string", `f'a{b}' f'a{{b}}' F"c"`, "F(a) { b } S(a{b}) S(c) NL"},
		{"prefix that is a name", "rb = 1; f = 2; bytes('x')", "rb = 1 NL f = 2 NL bytes ( S(x) ) NL"},
		{"numbers", "1_000 0x1F 1.5e3 .5 1j", "1_000 0x1F 1.5e3 .5 1j NL"},
		{"operators", "a **= b // c << 2 != d -> e := f", "a **= b // c << 2 != d -> e := f NL"},
		{"names that are not ASCII", "größe = übung.wert", "größe = übung . wert NL"},
		{"string not closed", "a = 'b\nc", "a = S(b) NL c NL"},
	} {
		if got := show(lex([]byte(c.src), pythonDialect.syntax)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	toks := lex([]byte("a = 1\n  bb(\n   c)\n"), pythonDialect.syntax)
	var at []string
	for _, tok := range toks {
		if tok.kind == tokIdent {
			at = append(at, tok.text+"@"+strings.Join([]string{itoa(tok.line), itoa(tok.column)}, ":"))
		}
	}
	if got, want := strings.Join(at, " "), "a@1:1 bb@2:3 c@3:4"; got != want {
		t.Errorf("positions: got %s, want %s", got, want)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for ; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}
	return string(digits)
}

func TestPublicExtensionsAreCopies(t *testing.T) {
	a := Languages()
	b, ok := LanguageOf("x.go")
	if !ok {
		t.Fatal("missing Go")
	}
	a[0].Extensions[0] = ".xyz"
	b.Extensions[0] = ".xyz"
	if _, ok := LanguageOf("x.go"); !ok {
		t.Fatal("caller mutated the registry")
	}
}
