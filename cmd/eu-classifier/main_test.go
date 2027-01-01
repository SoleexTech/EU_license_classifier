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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
)

// TestMain keeps the log of the license reader out of the test output, as
// main does.
func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// write makes the files of a test, by their path below dir.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for path, body := range files {
		path = filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// scanned runs "eu-classifier scan" on dir and returns the report, its
// text and the exit status.
func scanned(t *testing.T, dir string) (report, string, int) {
	t.Helper()
	var out, stderr bytes.Buffer
	rc := run([]string{"scan", dir}, &out, &stderr)
	var r report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("exit %d, %v: %s %s", rc, err, stderr.String(), out.String())
	}
	return r, out.String(), rc
}

// issues lists the diagnostics of a scan as "CODE path:line detail".
func issues(s diagnostics.Summary) string {
	var out []string
	for _, i := range s.Issues {
		out = append(out, fmt.Sprintf("%s %s:%d %s", i.Code, i.Path, i.Line, i.Detail))
	}
	return strings.Join(out, "\n")
}

func TestUnsupportedPythonCallKeepsEvidence(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"app.py":  "import hashlib\nfrom Crypto.Cipher import AES as cipher\ncipher.new(key, cipher.MODE_GCM)\nhashlib.sha256(data)",
		"main.go": "package p\nimport \"crypto/sha256\"\nvar sum = sha256.Sum256",
	})
	var out, stderr bytes.Buffer
	rc := run([]string{"scan", dir, "--strict"}, &out, &stderr)
	var r report
	if rc != 5 || json.Unmarshal(out.Bytes(), &r) != nil || r.Status != "partial" || !r.Review {
		t.Fatalf("exit %d %s %s", rc, stderr.String(), out.String())
	}
	c := r.Cryptography
	want := "CRYPTOGRAPHY_UNSUPPORTED_LIBRARY app.py:2 Crypto (PyCryptodome or PyCrypto) is outside the Python catalogue\n" +
		"CRYPTOGRAPHY_UNSUPPORTED_CALL app.py:3 Crypto.Cipher.AES.new is outside the Python catalogue"
	if issues(c.Scan) != want ||
		len(c.Assets) != 1 || c.Assets[0].Name != "SHA-256" || len(c.Assets[0].Occurrences) != 2 || c.Assets[0].Occurrences[0].Line != 4 || c.Assets[0].Occurrences[1].Path != "main.go" {
		t.Fatal(out.String())
	}
}

func TestMixedReport(t *testing.T) {
	dir := t.TempDir()
	for path, body := range map[string]string{
		"app.py":      "# SPDX-License-Identifier: MIT\nimport hashlib\nhashlib.sha256()",
		"main.go":     "package p\nimport \"crypto/sha256\"\nvar sum = sha256.Sum256",
		"test_app.py": "import hashlib\nhashlib.md5()",
		"app.js":      "// SPDX-License-Identifier: Apache-2.0\nrequire('node:crypto').createHash('md5')",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out, stderr bytes.Buffer
	rc := run([]string{"scan", dir, "--strict"}, &out, &stderr)
	var r report
	if rc != 5 || json.Unmarshal(out.Bytes(), &r) != nil || r.Status != "partial" || !r.Review || r.Models.Scan.Status != "no_input" {
		t.Fatalf("exit %d %s %s", rc, stderr.String(), out.String())
	}
	c := r.Cryptography
	if len(c.Assets) != 1 || c.Assets[0].Name != "SHA-256" || len(c.Assets[0].Occurrences) != 2 ||
		c.Assets[0].Occurrences[0].Path != "app.py" || c.Assets[0].Occurrences[1].Path != "main.go" ||
		c.Languages["python"] != 1 || c.Languages["go"] != 1 || len(c.Scan.Issues) != 1 || c.Scan.Issues[0].Code != "UNSUPPORTED_LANGUAGE" || c.Scan.Issues[0].Path != "app.js" {
		t.Fatal(out.String())
	}
	if len(r.Licenses.Findings) != 2 || r.Licenses.Findings[0].Filepath != "app.js" || r.Licenses.Findings[0].Classifications[0].Name != "Apache-2.0" {
		t.Fatal(out.String())
	}
}

// TestScripts checks that a script without an extension is read by its
// first line, as identify_cryptography reads it, and that a script or a
// source file of another kind is named.
func TestScripts(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"bin/sign":    "#!/usr/bin/env python3\nimport hashlib\nhashlib.sha256()",
		"bin/serve":   "#!/usr/bin/env node\nrequire('node:crypto').createHash('md5')",
		"bin/build":   "#!/bin/sh\nopenssl dgst -md5 build",
		"bin/LICENSE": "no script",
		"study.ipynb": "{}",
		"fast.pyx":    "import hashlib",
	})
	// A link to a script is not read: the script is, where it is.
	if err := os.Symlink("sign", filepath.Join(dir, "bin", "alias")); err != nil {
		t.Logf("cannot make a symbolic link: %v", err)
	}
	r, text, rc := scanned(t, dir)
	c := r.Cryptography
	want := "UNSUPPORTED_LANGUAGE bin/serve:0 .js\nUNSUPPORTED_LANGUAGE fast.pyx:0 .pyx\nUNSUPPORTED_LANGUAGE study.ipynb:0 .ipynb"
	if got := issues(c.Scan); rc != 5 || got != want || c.Languages["python"] != 1 ||
		len(c.Assets) != 1 || c.Assets[0].Name != "SHA-256" || c.Assets[0].Occurrences[0].Path != "bin/sign" {
		t.Errorf("exit %d, issues %q: %s", rc, got, text)
	}
}

// TestReportDestination checks that a report file that exists, or whose
// directory does not, is refused, and that the file is left as it was. A
// source file whose extension differs from a language's only by case is
// not read: the report says so.
func TestReportDestination(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"OLD.PY": "import hashlib\nhashlib.md5()", "app.py": "import hashlib\nhashlib.sha256()"})
	dest := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(dest, []byte("kept"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{dest, filepath.Join(filepath.Dir(dest), "none", "report.json")} {
		var out, stderr bytes.Buffer
		noScan := func(string, bool) (*report, error) {
			t.Fatal("started scanning before rejecting the output path")
			return nil, nil
		}
		if rc := runWithScanner([]string{"scan", dir, "--json", to}, &out, &stderr, noScan); rc != 1 || !strings.HasPrefix(stderr.String(), "cannot create report: ") || out.Len() != 0 {
			t.Errorf("%s: exit %d, %q %q", to, rc, stderr.String(), out.String())
		}
	}
	if body, err := os.ReadFile(dest); err != nil || string(body) != "kept" {
		t.Errorf("the report that was there: %q, %v", body, err)
	}
	r, text, rc := scanned(t, dir)
	if got := issues(r.Cryptography.Scan); rc != 5 || got != "UNSUPPORTED_LANGUAGE OLD.PY:0 .PY" || len(r.Cryptography.Assets) != 1 {
		t.Errorf("exit %d, issues %q: %s", rc, got, text)
	}
}

func TestSchemaAndUsage(t *testing.T) {
	var out, stderr bytes.Buffer
	if run([]string{"schema"}, &out, &stderr) != 0 || !json.Valid(out.Bytes()) {
		t.Fatal(stderr.String())
	}
	if run([]string{"scan", "--strict=false", "."}, &out, &stderr) != 2 {
		t.Fatal("disabled strict checks")
	}
}

// TestRepositoryIsNoModel checks that a repository with a README and a
// license file is not reported as a model, and that the report names every
// file by its path below the scanned directory.
func TestRepositoryIsNoModel(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"LICENSE":   "// SPDX-License-Identifier: MIT\n",
		"README.md": "# Demo\n\nA program.\n",
		"main.go":   "package p\nimport \"crypto/sha256\"\nvar sum = sha256.Sum256\n",
		"bad.go":    "package p\nfunc (\n",
		"old.sh":    "# SPDX-License-Identifier: GPL-2.0+\n",
		"big.go":    strings.Repeat("// padding\n", 2<<20),
	})
	r, text, rc := scanned(t, dir)
	if rc != 5 || r.Models.Scan.Status != "no_input" || len(r.Models.Report.Models) != 0 {
		t.Errorf("exit %d, models %+v", rc, r.Models.Scan)
	}
	if strings.Contains(text, dir) {
		t.Errorf("the report names the scanned directory:\n%s", text)
	}
	if got := issues(r.Licenses.Scan); got != "INPUT_TOO_LARGE big.go:0 \nSPDX_REVIEW old.sh:1 GPL-2.0+ is deprecated; use GPL-2.0-or-later" {
		t.Errorf("license diagnostics:\n%s", got)
	}
	if got := issues(r.Cryptography.Scan); got != "SOURCE_PARSE_ERROR bad.go:2 expected ')', found 'EOF'; file excluded\n"+
		"INPUT_TOO_LARGE big.go:0 the file is larger than 16777216 bytes (-max_size)" {
		t.Errorf("cryptography diagnostics:\n%s", got)
	}
	var kept bool
	for _, f := range r.Licenses.Findings {
		kept = kept || f.Filepath == "old.sh" && f.Classifications[0].Type == "strong-copyleft"
	}
	if !kept {
		t.Errorf("the deprecated tag is no finding: %s", text)
	}
}

// TestDoubledOperators checks that a tag with the "or" or the "and" of
// another language is no finding for its first license: the combined report
// asks for a review.
func TestDoubledOperators(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"a.sh": "# SPDX-License-Identifier: MIT || GPL-2.0-only\n",
		"b.sh": "# SPDX-License-Identifier: MIT && Apache-2.0\n",
		"c.sh": "# SPDX-License-Identifier: MIT OR Apache-2.0\n",
	})
	r, text, rc := scanned(t, dir)
	if got := issues(r.Licenses.Scan); rc != 3 || got != `SPDX_INVALID_EXPRESSION a.sh:1 MIT || GPL-2.0-only: unexpected "||" after "MIT"`+"\n"+
		`SPDX_INVALID_EXPRESSION b.sh:1 MIT && Apache-2.0: unexpected "&&" after "MIT"` {
		t.Errorf("exit %d, license diagnostics:\n%s", rc, got)
	}
	if f := r.Licenses.Findings; len(f) != 1 || f[0].Filepath != "c.sh" || f[0].Classifications[0].Name != "MIT OR Apache-2.0" {
		t.Errorf("findings: %s", text)
	}
}

// TestModelInRepository checks that a model folder inside the scanned
// directory is reported, by its path below that directory.
func TestModelInRepository(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "modellicense", "testdata", "models"))
	if err != nil {
		t.Fatal(err)
	}
	r, text, rc := scanned(t, dir)
	if rc != 3 || len(r.Models.Report.Models) != 3 || strings.Contains(text, dir) {
		t.Fatalf("exit %d: %s", rc, text)
	}
	for _, m := range r.Models.Report.Models {
		if filepath.IsAbs(m.Path) || m.Path != m.Name {
			t.Errorf("model %q has the path %q", m.Name, m.Path)
		}
	}
}

// TestLinks checks what the scan does with symbolic links. A link to a
// file of the scanned directory is read, once as source. A link that leads
// out of the directory, or nowhere, is not followed and is a diagnostic.
func TestLinks(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "repository")
	write(t, top, map[string]string{
		"repository/LICENSE":          "// SPDX-License-Identifier: MIT\n",
		"repository/app.py":           "import hashlib\nhashlib.sha256()\n",
		"repository/tests/example.py": "import hashlib\nhashlib.md5()\n",
		"repository/sub/x.md":         "text\n",
		"outside/NOTICE":              "// SPDX-License-Identifier: GPL-3.0-only\n",
		"outside/secret.py":           "import hashlib\nhashlib.md5()\n",
	})
	for name, target := range map[string]string{
		"sub/COPYING":           "../LICENSE",
		"alias.go":              "app.py", // sorted before app.py, but must not choose the parser
		"hidden_test_source.py": "tests/example.py",
		"linked.py":             "app.py",
		"NOTICE":                "../outside/NOTICE",
		"secret.py":             "../outside/secret.py",
		"dangling.py":           "nowhere.py",
		"inside":                "sub",
		"vendor":                "../outside",
	} {
		if err := os.Symlink(filepath.FromSlash(target), filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Skipf("cannot make a symbolic link: %v", err)
		}
	}
	r, text, rc := scanned(t, dir)
	if rc != 5 || strings.Contains(text, top) {
		t.Errorf("exit %d: %s", rc, text)
	}
	var files []string
	for _, f := range r.Licenses.Findings {
		files = append(files, f.Filepath+"="+f.Classifications[0].Name)
	}
	if got := strings.Join(files, " "); got != "LICENSE=MIT sub/COPYING=MIT" {
		t.Errorf("license findings: %s", got)
	}
	const outside, nowhere = "a link to a place outside the scanned directory; not followed", "a link that cannot be followed"
	if got := issues(r.Licenses.Scan); got != "INPUT_UNREADABLE NOTICE:0 "+outside+"\nINPUT_UNREADABLE dangling.py:0 "+nowhere+
		"\nINPUT_UNREADABLE secret.py:0 "+outside+"\nINPUT_UNREADABLE vendor:0 "+outside {
		t.Errorf("license diagnostics:\n%s", got)
	}
	if got := issues(r.Cryptography.Scan); got != "INPUT_UNREADABLE dangling.py:0 "+nowhere+"\nINPUT_UNREADABLE secret.py:0 "+outside {
		t.Errorf("cryptography diagnostics:\n%s", got)
	}
	c := r.Cryptography
	if len(c.Assets) != 1 || c.Assets[0].Name != "SHA-256" || len(c.Assets[0].Occurrences) != 1 || c.Assets[0].Occurrences[0].Path != "app.py" || c.Languages["python"] != 1 {
		t.Errorf("cryptography: %s", text)
	}
}
