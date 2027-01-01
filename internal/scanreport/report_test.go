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

package scanreport

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

// list writes diagnostics as "CODE path:line detail", one on a line.
func list(s diagnostics.Summary) string {
	var out []string
	for _, i := range s.Issues {
		out = append(out, fmt.Sprintf("%s %s:%d %s", i.Code, i.Path, i.Line, i.Detail))
	}
	return strings.Join(out, "\n")
}

// TestLicenses checks which matches stay findings and what the scan says
// about the others.
func TestLicenses(t *testing.T) {
	tag := func(name, kind string, licenses []string, problems ...string) *results.Match {
		return &results.Match{Filename: "a.c", Name: name, MatchType: "Tag", Type: kind, StartLine: 3, Licenses: licenses, Problems: problems}
	}
	for _, tc := range []struct {
		name     string
		matches  results.Matches
		analyzed int
		large    []string
		failed   bool
		findings int
		status   string
		review   bool
		issues   string
	}{
		{"a clean tag", results.Matches{tag("MIT", "permissive", []string{"MIT"})}, 1, nil, false, 1, "complete", false, ""},
		{"a text match", results.Matches{{Filename: "LICENSE", Name: "MIT", MatchType: "License", Type: "permissive"}}, 1, nil, false, 1, "complete", false, ""},
		{"a text of an unknown type is no tag", results.Matches{{Filename: "NOTICE", Name: "Copyright", MatchType: "Copyright"}}, 1, nil, false, 1, "complete", false, ""},
		{"unknown text type", results.Matches{{Filename: "LICENSE", Name: "LicenseRef-Xcode", MatchType: "License", Type: "unknown", StartLine: 1}}, 1, nil, false, 1, "complete", true,
			"LICENSE_TYPE_UNKNOWN LICENSE:1 LicenseRef-Xcode: the type of this license is not known"},
		{"unknown header type", results.Matches{{Filename: "a.c", Name: "Own", MatchType: "Header", Type: "unknown", StartLine: 2}}, 1, nil, false, 1, "complete", true,
			"LICENSE_TYPE_UNKNOWN a.c:2 Own: the type of this license is not known"},
		{"unknown alternative", results.Matches{tag("MIT OR LicenseRef-Own", "permissive", []string{"MIT", "LicenseRef-Own"}, "unknown license type for LicenseRef-Own")}, 1, nil, false, 1, "complete", true,
			"SPDX_REVIEW a.c:3 MIT OR LicenseRef-Own: unknown license type for LicenseRef-Own"},
		{"a tag that cannot be read", results.Matches{tag("MIT OR", "unknown", nil, "expression ends where a license was expected")}, 1, nil, false, 0, "complete", true,
			"SPDX_INVALID_EXPRESSION a.c:3 MIT OR: expression ends where a license was expected"},
		{"a deprecated identifier", results.Matches{tag("GPL-2.0+", "strong-copyleft", []string{"GPL-2.0+"}, "GPL-2.0+ is deprecated; use GPL-2.0-or-later")}, 1, nil, false, 1, "complete", true,
			"SPDX_REVIEW a.c:3 GPL-2.0+ is deprecated; use GPL-2.0-or-later"},
		{"two problems in an expression", results.Matches{tag("A OR B", "unknown", []string{"A", "B"}, "A is not an SPDX license identifier", "B is not an SPDX license identifier")}, 1, nil, false, 1, "complete", true,
			"SPDX_REVIEW a.c:3 A OR B: A is not an SPDX license identifier; B is not an SPDX license identifier"},
		{"a license of the file's own", results.Matches{tag("LicenseRef-Own", "unknown", []string{"LicenseRef-Own"})}, 1, nil, false, 1, "complete", true,
			"SPDX_REVIEW a.c:3 LicenseRef-Own: the type of this license is not known"},
		{"a file that is too large", nil, 1, []string{"big.txt"}, false, 0, "partial", true, "INPUT_TOO_LARGE big.txt:0 "},
		{"a file that failed", results.Matches{tag("MIT", "permissive", []string{"MIT"})}, 1, nil, true, 1, "partial", true, ""},
		{"nothing to read", nil, 0, nil, false, 0, "failed", true, "NO_INPUT :0 no eligible input"},
	} {
		var scan diagnostics.Summary
		got := Licenses(&scan, tc.matches, tc.analyzed, tc.large, tc.failed)
		if len(got) != tc.findings || scan.Status != tc.status || scan.NeedsReview != tc.review || list(scan) != tc.issues {
			t.Errorf("%s: %d findings, status %s, review %t, diagnostics %q", tc.name, len(got), scan.Status, scan.NeedsReview, list(scan))
		}
	}
}

// TestModels checks that the errors of a model scan become diagnostics and
// that a model that needs a review makes the scan need one.
func TestModels(t *testing.T) {
	var scan diagnostics.Summary
	Models(&scan, &modellicense.Report{Models: []*modellicense.Model{{Name: "clean"}}})
	if scan.Status != "complete" || scan.NeedsReview || scan.Analyzed != 1 || len(scan.Issues) != 0 {
		t.Errorf("a clean model: %+v", scan)
	}
	scan = diagnostics.Summary{}
	Models(&scan, &modellicense.Report{Models: []*modellicense.Model{{Name: "review", NeedsReview: true}}})
	if scan.Status != "complete" || !scan.NeedsReview || len(scan.Issues) != 0 {
		t.Errorf("a model that needs a review: %+v", scan)
	}
	scan = diagnostics.Summary{}
	Models(&scan, &modellicense.Report{
		Errors: []string{"store: permission denied"},
		Models: []*modellicense.Model{{
			Files: []modellicense.ModelFile{{File: "model.gguf", Error: "not a GGUF file"}, {File: "ok.safetensors"}},
			Texts: []modellicense.Text{{File: "LICENSE", Error: "is too large"}, {File: "NOTICE"}},
		}},
	})
	const want = "MODEL_SCAN_ERROR :0 store: permission denied\nMODEL_TEXT_ERROR LICENSE:0 is too large\nMODEL_FILE_ERROR model.gguf:0 not a GGUF file"
	if scan.Status != "partial" || !scan.NeedsReview || list(scan) != want {
		t.Errorf("a scan with errors: status %s, diagnostics:\n%s", scan.Status, list(scan))
	}
	scan = diagnostics.Summary{}
	Models(&scan, &modellicense.Report{})
	if scan.Status != "failed" || list(scan) != "NO_INPUT :0 no eligible input" {
		t.Errorf("no model: %+v", scan)
	}
}

// TestReadSource checks the size limit: it holds for what is read, and 0
// means no limit.
func TestReadSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.py")
	if err := os.WriteFile(path, []byte("12345"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		limit int64
		ok    bool
	}{{0, true}, {5, true}, {6, true}, {4, false}, {1, false}} {
		src, err := ReadSource(path, tc.limit)
		if (err == nil) != tc.ok || tc.ok && string(src) != "12345" || !tc.ok && !errors.Is(err, ErrLimit) {
			t.Errorf("limit %d: %q, %v", tc.limit, src, err)
		}
	}
	_, err := ReadSource(filepath.Join(t.TempDir(), "missing.py"), 5)
	if !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrLimit) {
		t.Errorf("a missing file: %v", err)
	}
	// Reason leaves the path out: a report does not record where the scan ran.
	if got := Reason(err).Error(); strings.Contains(got, "missing.py") {
		t.Errorf("Reason kept the path: %q", got)
	}
	if plain := errors.New("plain"); Reason(plain) != plain {
		t.Error("Reason changed an error that names no path")
	}
}

// TestOtherSource checks which names are source code of a language the
// scanner does not read.
func TestOtherSource(t *testing.T) {
	for name, want := range map[string]bool{
		"app.js": true, "lib/Main.java": true, "x.RS": true, "a.b.cpp": true, "native.h": true,
		"APP.PY": true, "MAIN.GO": true, "app.Py": true, "TYPES.PYI": false, "DATA.JSON": false,
		"study.ipynb": true, "fast.pyx": true, "fast.pxd": false,
		"main.go": false, "app.py": false, "types.pyi": false, "data.json": false, "README.md": false, "Makefile": false, "js": false,
	} {
		if got := OtherSource(name); got != want {
			t.Errorf("OtherSource(%q) = %t, want %t", name, got, want)
		}
	}
}

// TestScriptName checks that the first line of a script without an
// extension gives the extension of its language.
func TestScriptName(t *testing.T) {
	dir := t.TempDir()
	for first, want := range map[string]string{
		"#!/usr/bin/python3\nimport os":             ".py",
		"#!/usr/bin/env python3.12\r\n":             ".py",
		"#! /usr/bin/env -S python3 -u\n":           ".py",
		"#!/usr/bin/env -S PYTHONPATH=lib python\n": ".py",
		"#!/usr/bin/env -S uv run --script\n":       ".py",
		"#!/usr/bin/env -S pipx run\n":              ".py",
		"#!/usr/bin/env python3.14t\n":              ".py",
		"#!/opt/pypy/bin/pypy3":                     ".py",
		"#!/usr/bin/env node\n":                     ".js",
		"#!/usr/bin/ruby -w\n":                      ".rb",
		"#!/usr/bin/env php\n":                      ".php",
		"#!/bin/sh\npython3 app":                    "",
		"#!/bin/sh python3\n":                       "",
		"#!/opt/python3/bin/tool\n":                 "",
		"#!/usr/bin/pythonic\n":                     "",
		"\n#!/usr/bin/python3\n":                    "",
		"# a comment\n":                             "",
		"#!":                                        "",
		"":                                          "",
		"#!/" + strings.Repeat("a/", 300) + "python3\nimport": "",
	} {
		path := filepath.Join(dir, "tool")
		if err := os.WriteFile(path, []byte(first), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := ScriptName("bin/tool", path); got != "bin/tool"+want || err != nil {
			t.Errorf("%.60q: %q, %v, want the extension %q", first, got, err, want)
		}
		if got, err := ScriptName("tool.txt", path); got != "tool.txt" || err != nil {
			t.Errorf("%.60q: a name with an extension became %q, %v", first, got, err)
		}
	}
	if got, err := ScriptName("gone", filepath.Join(dir, "gone")); got != "gone" || err == nil {
		t.Errorf("a file that is not there: %q, %v", got, err)
	}
}
