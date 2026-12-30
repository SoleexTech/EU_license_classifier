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
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
)

// Each positive source includes an alias, a shadowed name and decoy text.
// Only the exact locations below may produce findings.
type languageExample struct {
	file, source string
	symbol       string
	line, column int
}

type languageCase struct {
	positive, test           languageExample
	brokenFile, brokenSource string
	errorLine                int
}

var languageCases = map[string]languageCase{
	"go": {
		positive: languageExample{"main.go", `// SPDX-License-Identifier: MIT
package p
import digest "crypto/sha256"
var sum = digest.Sum256
type helper struct{ Sum256 func() }
func local(digest helper) { digest.Sum256() }
// digest.Sum256
`, "crypto/sha256.Sum256", 4, 11},
		test:       languageExample{"check_test.go", "package p\nimport \"crypto/sha256\"\nvar testSum = sha256.Sum256\n", "crypto/sha256.Sum256", 3, 15},
		brokenFile: "broken.go", brokenSource: "package p\nfunc (\n", errorLine: 2,
	},
	"python": {
		positive: languageExample{"main.py", `# SPDX-License-Identifier: MIT
import hashlib as digest
digest.sha256()
# digest.sha256()
def local(digest): digest.sha256()
`, "hashlib.sha256", 3, 1},
		test:       languageExample{"test_check.py", "import hashlib\nhashlib.sha256()\n", "hashlib.sha256", 2, 1},
		brokenFile: "broken.py", brokenSource: "import hashlib\nhashlib.sha256(\n", errorLine: 2,
	},
}

func languageCLI(t *testing.T) string {
	t.Helper()
	exe := os.Getenv("EU_CLASSIFIER_E2E_BINARY")
	if exe != "" {
		if !filepath.IsAbs(exe) {
			t.Fatal("EU_CLASSIFIER_E2E_BINARY must be absolute")
		}
		return exe
	}
	exe = filepath.Join(t.TempDir(), "eu-classifier")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return exe
}

// Run outside the repository. No language runtime or package manager is required.
func runLanguageCLI(t *testing.T, exe, dir string, args ...string) (report, int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append([]string{"scan", dir, "--strict"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(dir, "no-tools"))
	out, err := cmd.Output()
	rc := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		rc = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	var r report
	if err := json.Unmarshal(out, &r); err != nil || r.Schema != 2 {
		t.Fatalf("exit %d, schema %d, JSON error %v, output %s", rc, r.Schema, err, out)
	}
	return r, rc, out
}

func TestLanguageE2E(t *testing.T) {
	exe := languageCLI(t)
	var ids []string
	for _, lang := range cryptography.Languages() {
		if _, ok := languageCases[lang.ID]; !ok {
			t.Fatalf("missing language case for %s (docs/language-testing.md)", lang.ID)
		}
		ids = append(ids, lang.ID)
	}
	if len(ids) == 0 || len(ids) != len(languageCases) {
		t.Fatalf("registered languages %v do not match test cases", ids)
	}
	sort.Strings(ids)
	for _, id := range ids {
		t.Run(id, func(t *testing.T) { checkLanguages(t, exe, []string{id}, false, false) })
	}
	t.Run("mixed", func(t *testing.T) { checkLanguages(t, exe, ids, false, false) })
	t.Run("include_tests", func(t *testing.T) { checkLanguages(t, exe, ids, true, false) })
	t.Run("partial", func(t *testing.T) { checkLanguages(t, exe, ids, false, true) })
	t.Run("python_context", func(t *testing.T) {
		checkPythonEvidence(t, exe, "import hashlib as h\nfrom contextlib import nullcontext\nwith nullcontext(h) as h:\n    h.md5(b'x')\nh.sha256(b'x')\n",
			[]expectedUse{{"MD5", "hashlib.md5", 4, 5}, {"SHA-256", "hashlib.sha256", 5, 1}})
	})
}

type expectedUse struct {
	asset, symbol string
	line, column  int
}

func checkPythonEvidence(t *testing.T, exe, source string, want []expectedUse) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{"app.py": source})
	r, rc, _ := runLanguageCLI(t, exe, dir)
	c := r.Cryptography
	var got []expectedUse
	for _, a := range c.Assets {
		for _, o := range a.Occurrences {
			if o.Path != "app.py" || o.Language != "python" {
				t.Errorf("unexpected attribution %+v", o)
			}
			got = append(got, expectedUse{a.Name, o.Symbol, o.Line, o.Column})
		}
	}
	if rc != 0 || r.Status != "complete" || r.Review || c.Scan.Status != "complete" || len(c.Scan.Issues) != 0 || c.Languages["python"] != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("want complete exit 0 with %+v, got exit %d, scan %+v and %+v\n%s", want, rc, c.Scan, got, source)
	}
}

func checkLanguages(t *testing.T, exe string, ids []string, tests, broken bool) {
	dir := t.TempDir()
	counts := map[string]int{}
	var want []cryptography.Occurrence
	for _, id := range ids {
		c := languageCases[id]
		for i, f := range []languageExample{c.positive, c.test} {
			name := id + "/" + f.file
			write(t, dir, map[string]string{name: f.source})
			if i == 1 && !tests {
				continue
			}
			counts[id]++
			want = append(want, cryptography.Occurrence{Path: name, Language: id, Line: f.line, Column: f.column, Symbol: f.symbol})
		}
		if broken {
			write(t, dir, map[string]string{id + "/" + c.brokenFile: c.brokenSource})
		}
	}
	sort.Slice(want, func(i, j int) bool { return want[i].Before(want[j]) })
	var args []string
	if tests {
		args = append(args, "--tests")
	}
	r, rc, out := runLanguageCLI(t, exe, dir, args...)
	if len(ids) > 1 && !tests && !broken {
		_, again, second := runLanguageCLI(t, exe, dir, args...)
		if again != rc || !bytes.Equal(out, second) {
			t.Fatal("mixed scan changed on repeat")
		}
	}
	status, code, n := "complete", 0, 0
	if broken {
		status, code, n = "partial", 5, len(ids)
	}
	crypto := r.Cryptography
	if rc != code || r.Status != status || r.Review != broken || crypto.Scan.Status != status || crypto.Scan.NeedsReview != broken ||
		len(crypto.Scan.Issues) != n || !reflect.DeepEqual(counts, crypto.Languages) || r.Models.Scan.Status != "no_input" {
		t.Fatalf("exit %d, status %s review %t, languages %v, scan %+v, models %s", rc, r.Status, r.Review, crypto.Languages, crypto.Scan, r.Models.Scan.Status)
	}
	for i, issue := range crypto.Scan.Issues {
		id := ids[i]
		c := languageCases[id]
		if issue.Code != "SOURCE_PARSE_ERROR" || issue.Path != id+"/"+c.brokenFile || issue.Line != c.errorLine {
			t.Errorf("%s unexpected diagnostic %+v", id, issue)
		}
	}
	if len(crypto.Assets) != 1 || crypto.Assets[0].Name != "SHA-256" || !reflect.DeepEqual(crypto.Assets[0].Occurrences, want) {
		t.Errorf("want SHA-256 at %+v, got %+v", want, crypto.Assets)
	}
	if len(r.Licenses.Findings) != len(ids) {
		t.Fatalf("unexpected licenses: %+v", r.Licenses.Findings)
	}
	for i, f := range r.Licenses.Findings {
		id := ids[i]
		if f.Filepath != id+"/"+languageCases[id].positive.file || len(f.Classifications) != 1 || f.Classifications[0].Name != "MIT" || f.Classifications[0].Type != "permissive" {
			t.Errorf("%s unexpected license %+v", id, f)
		}
	}
}
