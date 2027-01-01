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

// End-to-end tests of every language the scanner reads. They run the
// command on the fixtures of the cryptography package, so a new language is
// tested here as soon as it is in cryptography.Languages: it needs fixtures
// in cryptography/testdata/<language> and the findings expected from them
// in cryptography/testdata/<language>.expected.txt.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
)

// fixtures is the directory with the fixtures of every language.
const fixtures = "../../cryptography/testdata"

// report is the JSON report of the command.
type report struct {
	Catalog map[string]string `json:"catalog"`
	Assets  []struct {
		Name        string `json:"name"`
		Status      string `json:"status"`
		Occurrences []struct {
			Path     string `json:"path"`
			Line     int    `json:"line"`
			Column   int    `json:"column"`
			Symbol   string `json:"symbol"`
			Language string `json:"language"`
		} `json:"occurrences"`
	} `json:"assets"`
}

// uses returns every use in the report as "language file:line:column name",
// sorted. The file is named without its directories.
func (r *report) uses() []string {
	var out []string
	for _, a := range r.Assets {
		for _, o := range a.Occurrences {
			out = append(out, fmt.Sprintf("%s %s:%d:%d %s", o.Language, filepath.Base(filepath.FromSlash(o.Path)), o.Line, o.Column, a.Name))
		}
	}
	sort.Strings(out)
	return out
}

// expected returns the uses that the fixtures of a language must give, from
// cryptography/testdata/<language>.expected.txt, in the form of uses, and
// the number of fixture files.
func expected(t *testing.T, lang cryptography.Language) (uses []string, files int) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(fixtures, lang.ID+".expected.txt"))
	if err != nil {
		t.Fatalf("language %s has no expected findings: %v", lang.ID, err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		// file:line:column name [properties] symbol
		position, rest, _ := strings.Cut(line, " ")
		name, _, ok := strings.Cut(rest, " [")
		if !ok {
			t.Fatalf("%s.expected.txt: cannot read %q", lang.ID, line)
		}
		uses = append(uses, lang.ID+" "+position+" "+name)
	}
	sort.Strings(uses)
	entries, err := os.ReadDir(filepath.Join(fixtures, lang.ID))
	if err != nil {
		t.Fatalf("language %s has no fixtures: %v", lang.ID, err)
	}
	return uses, len(entries)
}

// components returns the cryptographic assets of a CBOM file.
func components(t *testing.T, file string) int {
	t.Helper()
	var bom struct {
		BOMFormat   string `json:"bomFormat"`
		SpecVersion string `json:"specVersion"`
		Components  []struct {
			Type             string         `json:"type"`
			Name             string         `json:"name"`
			CryptoProperties map[string]any `json:"cryptoProperties"`
			Evidence         struct {
				Occurrences []struct {
					Location string `json:"location"`
				} `json:"occurrences"`
			} `json:"evidence"`
		} `json:"components"`
	}
	readJSON(t, file, &bom)
	if bom.BOMFormat != "CycloneDX" {
		t.Errorf("%s: bomFormat %q", filepath.Base(file), bom.BOMFormat)
	}
	for _, c := range bom.Components {
		if c.Type != "cryptographic-asset" || c.Name == "" || c.CryptoProperties == nil || len(c.Evidence.Occurrences) == 0 {
			t.Errorf("%s: component %q is not a cryptographic asset with occurrences", filepath.Base(file), c.Name)
		}
	}
	return len(bom.Components)
}

func diff(t *testing.T, got, want []string) {
	t.Helper()
	in := func(list []string) map[string]int {
		m := map[string]int{}
		for _, x := range list {
			m[x]++
		}
		return m
	}
	g, w := in(got), in(want)
	for x, n := range w {
		if g[x] != n {
			t.Errorf("want %d of %q, got %d", n, x, g[x])
		}
	}
	for x, n := range g {
		if w[x] == 0 {
			t.Errorf("got %d of %q, want none", n, x)
		}
	}
}

// TestEachLanguage scans the fixtures of each language on its own.
func TestEachLanguage(t *testing.T) {
	for _, lang := range cryptography.Languages() {
		t.Run(lang.ID, func(t *testing.T) {
			want, files := expected(t, lang)
			out := t.TempDir()
			jsonFile, cbom17, cbom16 := filepath.Join(out, "assets.json"), filepath.Join(out, "cbom-1.7.json"), filepath.Join(out, "cbom-1.6.json")
			dir := filepath.Join(fixtures, lang.ID)
			stdout, stderr, status := identifyCryptography(t, ".", "-json", jsonFile, "-cbom", cbom17, dir)
			if status != 0 || stderr != "" {
				t.Fatalf("exit status %d and stderr %q, want 0 and nothing", status, stderr)
			}
			if _, _, status := identifyCryptography(t, ".", "-quiet", "-cbom", cbom16, "-cbom_spec", "1.6", dir); status != 0 {
				t.Fatalf("CycloneDX 1.6: exit status %d, want 0", status)
			}

			// The text report: the summary counts this language only, and
			// the notices are those of its documentation.
			summary := fmt.Sprintf("%d uses of ", len(want))
			tail := fmt.Sprintf(" in %d %s files.\n", files, lang.Name)
			if !strings.Contains(stdout, "\n"+summary) || !strings.Contains(stdout, tail) {
				t.Errorf("the report has no summary %q ... %q", summary, tail)
			}
			if !strings.Contains(stdout, "\nNotices from the "+lang.Name+" documentation:\n") {
				t.Errorf("the report has no notices from the %s documentation", lang.Name)
			}

			// The JSON report: every expected use, and no other.
			var r report
			readJSON(t, jsonFile, &r)
			diff(t, r.uses(), want)
			sources := scannerSources(t, lang.ID)
			if len(r.Catalog) != len(sources) {
				t.Errorf("catalog %v, want the sources of %s only: %v", r.Catalog, lang.Name, sources)
			}
			for k, v := range sources {
				if r.Catalog[k] != v {
					t.Errorf("catalog[%q] = %q, want %q", k, r.Catalog[k], v)
				}
			}

			// The CBOMs: one component for each asset.
			for _, file := range []string{cbom17, cbom16} {
				if n := components(t, file); n != len(r.Assets) {
					t.Errorf("%s has %d components, want %d", filepath.Base(file), n, len(r.Assets))
				}
			}
		})
	}
}

func scannerSources(t *testing.T, ids ...string) map[string]string {
	t.Helper()
	c, err := cryptography.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return c.SourcesOf(ids...)
}

// TestAllLanguages scans the fixtures of every language in one run: a
// project written in several languages gives one report.
func TestAllLanguages(t *testing.T) {
	var want, counts, ids []string
	for _, lang := range cryptography.Languages() {
		uses, files := expected(t, lang)
		want = append(want, uses...)
		counts = append(counts, fmt.Sprintf("%d %s files", files, lang.Name))
		ids = append(ids, lang.ID)
	}
	jsonFile, cbomFile := filepath.Join(t.TempDir(), "assets.json"), filepath.Join(t.TempDir(), "cbom.json")
	stdout, stderr, status := identifyCryptography(t, ".", "-json", jsonFile, "-cbom", cbomFile, fixtures)
	if status != 0 || stderr != "" {
		t.Fatalf("exit status %d and stderr %q, want 0 and nothing", status, stderr)
	}
	var r report
	readJSON(t, jsonFile, &r)
	diff(t, r.uses(), want)

	// The summary names every language, in the order of Languages.
	tail := " in " + strings.Join(counts[:len(counts)-1], ", ") + " and " + counts[len(counts)-1] + ".\n"
	if !strings.Contains(stdout, fmt.Sprintf("\n%d uses of ", len(want))) || !strings.Contains(stdout, tail) {
		t.Errorf("the report has no summary of %d uses that ends with %q", len(want), tail)
	}
	if !strings.Contains(stdout, "\nNotices from the documentation:\n") {
		t.Errorf("the report has no notices")
	}
	sources := scannerSources(t, ids...)
	if len(r.Catalog) != len(sources) {
		t.Errorf("catalog %v, want the sources of every language: %v", r.Catalog, sources)
	}
	if n := components(t, cbomFile); n != len(r.Assets) {
		t.Errorf("the CBOM has %d components, want %d", n, len(r.Assets))
	}

	// An algorithm that two languages use, with no notice on either side,
	// is one asset with the places of both.
	shared := false
	for _, a := range r.Assets {
		seen := map[string]bool{}
		for _, o := range a.Occurrences {
			seen[o.Language] = true
		}
		if len(seen) > 1 {
			shared = true
			t.Logf("%s is used in %d languages", a.Name, len(seen))
		}
	}
	if len(ids) > 1 && !shared {
		t.Errorf("no asset has occurrences in more than one language")
	}
}

// TestMixedProject scans a project with Go and Python files, and checks
// which files each language's conventions leave out.
func TestMixedProject(t *testing.T) {
	files := map[string]string{
		"main.go":                   "package main\n\nimport \"crypto/md5\"\n\nvar _ = md5.New\n",
		"main_test.go":              "package main\n\nimport \"crypto/sha1\"\n\nvar _ = sha1.New\n",
		"testdata/t.go":             "package t\n\nimport \"crypto/des\"\n\nvar _ = des.NewCipher\n",
		"tool/app.py":               "import hashlib\n\nhashlib.sha256(b'x')\n",
		"tool/app.pyw":              "import ssl\n\nssl.create_default_context()\n",
		"tool/test_app.py":          "import hashlib\n\nhashlib.sha1(b'x')\n",
		"tool/app_test.py":          "import hashlib\n\nhashlib.sha1(b'x')\n",
		"tool/conftest.py":          "import hashlib\n\nhashlib.sha1(b'x')\n",
		"tool/tests/helpers.py":     "import hashlib\n\nhashlib.sha1(b'x')\n",
		"tests/data.go":             "package tests\n\nimport \"crypto/rc4\"\n\nvar _ = rc4.NewCipher\n",
		"testdata/sample.py":        "import hashlib\n\nhashlib.sha512(b'x')\n",
		"_old/legacy.py":            "import hashlib\n\nhashlib.sha384(b'x')\n",
		".venv/lib/site.py":         "import hashlib\n\nhashlib.md5(b'x')\n",
		"tool/__pycache__/app.pyc":  "import hashlib\n\nhashlib.md5(b'x')\n",
		"tool/notes.txt":            "import hashlib\n\nhashlib.md5(b'x')\n",
		"tool/stubs.pyi":            "import hashlib\n\nhashlib.md5(b'x')\n",
		"tool/broken.py":            "import hashlib\n\nhashlib.blake2b(b'x'\n",
		"tool/run_test":             "#!/usr/bin/env python3\nimport hashlib\n\nhashlib.sha3_256(b'x')\n",
		"tool/tests/run":            "#!/usr/bin/env python3\nimport hashlib\n\nhashlib.sha1(b'x')\n",
		"tool/build":                "#!/bin/sh\npython3 -c 'import hashlib; hashlib.md5()'\n",
		"third_party/lib/crypto.py": "from cryptography.hazmat.primitives.asymmetric import rsa\n\nrsa.generate_private_key(65537, 1024)\n",
	}
	dir := filepath.Join(t.TempDir(), "app")
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) []string {
		t.Helper()
		jsonFile := filepath.Join(t.TempDir(), "assets.json")
		_, stderr, status := identifyCryptography(t, dir, append(append([]string{"-quiet", "-json", jsonFile}, args...), ".")...)
		if status != 0 || stderr != "" {
			t.Fatalf("exit status %d and stderr %q, want 0 and nothing", status, stderr)
		}
		var r report
		readJSON(t, jsonFile, &r)
		var out []string
		for _, a := range r.Assets {
			for _, o := range a.Occurrences {
				out = append(out, o.Language+" "+o.Path+" "+a.Name)
			}
		}
		sort.Strings(out)
		return out
	}
	// Without flags: no test files, and not what a language's own tools
	// pass over. A Go file in a directory named tests is no test for Go,
	// and a Python file in testdata or in _old is a file like any other.
	base := []string{
		"go main.go MD5",
		"go tests/data.go RC4",
		"python _old/legacy.py SHA-384",
		"python testdata/sample.py SHA-512",
		"python third_party/lib/crypto.py RSA-1024",
		"python tool/app.py SHA-256",
		"python tool/app.pyw TLS",
		"python tool/broken.py BLAKE2b",
		"python tool/run_test SHA-3-256",
	}
	diff(t, run(), base)
	// With -tests: the test files of each language as well.
	diff(t, run("-tests"), append([]string{
		"go main_test.go SHA-1",
		"python tool/app_test.py SHA-1",
		"python tool/conftest.py SHA-1",
		"python tool/test_app.py SHA-1",
		"python tool/tests/helpers.py SHA-1",
		"python tool/tests/run SHA-1",
	}, base...))
	// -ignore_paths_re leaves out directories by name and files by path,
	// whatever the language.
	diff(t, run("-ignore_paths_re", `third_party,testdata,_old,tests,.*\.pyw`), []string{
		"go main.go MD5",
		"python tool/app.py SHA-256",
		"python tool/broken.py BLAKE2b",
		"python tool/run_test SHA-3-256",
	})

	// The text report of a mixed project.
	stdout, _, _ := identifyCryptography(t, dir, ".")
	for _, want := range []string{
		"main.go:5:9 MD5 (hash, status: broken, symbol: crypto/md5.New)\n",
		"tool/app.py:3:1 SHA-256 (hash, symbol: hashlib.sha256)\n",
		"third_party/lib/crypto.py:3:1 RSA-1024 (pke, quantum: vulnerable, symbol: cryptography.hazmat.primitives.asymmetric.rsa.generate_private_key)\n",
		"\nNotices from the documentation:\n",
		"\n9 uses of 8 algorithms and 1 protocol in 2 Go files and 7 Python files.\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output has no %q", want)
		}
	}
}
