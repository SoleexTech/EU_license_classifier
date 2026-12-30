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

// End-to-end tests of the command: each test runs main() in a child process
// on a small project tree, and checks what it prints and its exit status.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/internal/results"
)

// runMainEnv makes the test binary run main() instead of the tests, so the
// tests exercise the real flag parsing, output and exit status.
const runMainEnv = "IDENTIFY_LICENSE_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// identifyLicense runs the command with args and returns its output and
// exit status.
func identifyLicense(t *testing.T, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		status = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("running identify_license %v: %v", args, err)
	}
	// Log what ran and what it said, leaving out the per-file progress
	// lines, so that "go test -v" shows each run.
	var msgs []string
	for _, l := range strings.Split(strings.TrimSpace(errOut.String()), "\n") {
		if l != "" && !strings.Contains(l, "Classifying") && !strings.Contains(l, "Finished Classifying") {
			msgs = append(msgs, l)
		}
	}
	t.Logf("identify_license %s\nexit status %d\nstdout:\n%sstderr (without progress lines):\n%s",
		strings.Join(args, " "), status, out.String(), strings.Join(msgs, "\n"))
	return out.String(), errOut.String(), status
}

// tagKey is the name of an SPDX license tag. It is built here so that
// scanning this repository does not report this file as tagged.
const tagKey = "SPDX-License-" + "Identifier"

// corpusText returns a text from the module's corpus.
func corpusText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "corpus", filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// project writes a small project and returns its root:
//
//	LICENSE                     EUPL-1.2, German text
//	src/Main.java               copyright notice and Apache-2.0 header
//	src/util.c                  tag with a deprecated identifier, REUSE copyright
//	src/lib.rs                  tag with a dual license, nothing else
//	vendor/left-pad/LICENSE     MIT
//	assets/logo.png             binary, no license
//	empty.txt                   empty
func project(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	var header strings.Builder
	header.WriteString("/*\n * Copyright 2026 Example Org\n *\n")
	for _, line := range strings.Split(strings.TrimSpace(corpusText(t, "Header/Apache-2.0/header.txt")), "\n") {
		header.WriteString(strings.TrimRight(" * "+line, " ") + "\n")
	}
	header.WriteString(" */\npackage example;\n\npublic class Main {}\n")
	for name, content := range map[string]string{
		"LICENSE":                 corpusText(t, "License/EUPL-1.2/license.de.txt"),
		"src/Main.java":           header.String(),
		"src/util.c":              "// " + tagKey + ": GPL-2.0+\n// SPDX-FileCopyrightText: 2026 Example Org\n\nint util(void) { return 0; }\n",
		"src/lib.rs":              "// " + tagKey + ": MIT OR Apache-2.0\n\npub fn lib() {}\n",
		"vendor/left-pad/LICENSE": "Copyright (c) 2026 Example Contributors\n\n" + corpusText(t, "License/MIT/pristine.txt"),
		"assets/logo.png":         "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01",
		// Compressed bytes that read as a copyright notice: 0xA9 is © in
		// Windows-1252.
		"assets/data.zip": "PK\x03\x04\x14\x00\x00\x00\x08\x00\n\xa92019 \x8f\x1b\n",
		"empty.txt":       "",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// wantLines checks that every line of want starts a line of got. Each want
// starts with a path under the project, as "ROOT/dir/file".
func wantLines(t *testing.T, got, root string, want ...string) {
	t.Helper()
	lines := strings.Split(got, "\n")
	for _, w := range want {
		path, rest, _ := strings.Cut(w, " ")
		w = filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(path, "ROOT/"))) + " " + rest
		found := false
		for _, l := range lines {
			if strings.HasPrefix(l, w) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no output line starts with\n\t%s\noutput:\n%s", w, got)
		}
	}
}

func TestScanProject(t *testing.T) {
	root := project(t)
	stdout, stderr, status := identifyLicense(t, "-headers", root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	wantLines(t, stdout, root,
		"ROOT/LICENSE EUPL-1.2 (type: weak-copyleft, network: true, variant: license.de.txt, confidence: 1, start: 1,",
		"ROOT/src/Main.java Copyright:Copyright (variant: , confidence: 1, start: 2, end: 2)",
		"ROOT/src/Main.java Apache-2.0 (type: permissive, variant: header.txt, confidence: 1, start: 4,",
		"ROOT/vendor/left-pad/LICENSE Copyright:Copyright (variant: , confidence: 1, start: 1, end: 1)",
		"ROOT/vendor/left-pad/LICENSE MIT (type: permissive, variant: pristine.txt, confidence: 1,",
		"ROOT/src/util.c Tag:GPL-2.0+ (type: strong-copyleft, variant: SPDX-License-Identifier, problem: GPL-2.0+ is deprecated; use GPL-2.0-or-later, confidence: 1, start: 1, end: 1)",
		"ROOT/src/util.c Copyright:Copyright (variant: , confidence: 1, start: 2, end: 2)",
		"ROOT/src/lib.rs Tag:MIT OR Apache-2.0 (type: permissive, variant: SPDX-License-Identifier, confidence: 1, start: 1, end: 1)",
	)
	if n := strings.Count(stdout, "\n"); n != 8 {
		t.Errorf("%d lines of output, want 8:\n%s", n, stdout)
	}
	for _, f := range []string{"logo.png", "empty.txt"} {
		if strings.Contains(stdout, f) {
			t.Errorf("%s has no license, but is in the output:\n%s", f, stdout)
		}
	}
}

func TestHeadersNeedFlag(t *testing.T) {
	root := project(t)
	stdout, stderr, status := identifyLicense(t, filepath.Join(root, "src"))
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	if strings.Contains(stdout, "variant: header.txt") {
		t.Errorf("license header reported without -headers:\n%s", stdout)
	}
	wantLines(t, stdout, root, "ROOT/src/Main.java Copyright:Copyright")
}

func TestIgnorePaths(t *testing.T) {
	root := project(t)
	// A directory is skipped when an expression matches its whole name; a
	// file when one matches its whole absolute path.
	stdout, stderr, status := identifyLicense(t, "-headers", "-ignore_paths_re", `vendor,.*\.java`, root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	for _, skipped := range []string{"vendor", "Main.java"} {
		if strings.Contains(stdout, skipped) {
			t.Errorf("%s should be skipped:\n%s", skipped, stdout)
		}
	}
	wantLines(t, stdout, root, "ROOT/LICENSE EUPL-1.2 ")

	// Part of a name is not enough.
	stdout, _, _ = identifyLicense(t, "-ignore_paths_re", "vend", root)
	wantLines(t, stdout, root, "ROOT/vendor/left-pad/LICENSE MIT ")

	// An expression matches the whole name or nothing, also when it lists
	// choices: "vendor|vendor_old" used to match only the "vendor" at the
	// start of "vendor_old", and so did not skip that directory.
	old := filepath.Join(root, "vendor_old", "LICENSE")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(corpusText(t, "License/MIT/pristine.txt")), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, _ = identifyLicense(t, root)
	wantLines(t, stdout, root, "ROOT/vendor_old/LICENSE MIT ", "ROOT/vendor/left-pad/LICENSE MIT ")
	// An empty expression, as after the last comma here, skips nothing.
	stdout, stderr, status = identifyLicense(t, "-ignore_paths_re", `vendor|vendor_old,.*/src/[^/]*\.(c|rs),`, root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	for _, skipped := range []string{"vendor", "util.c", "lib.rs"} {
		if strings.Contains(stdout, skipped) {
			t.Errorf("%s should be skipped:\n%s", skipped, stdout)
		}
	}
	wantLines(t, stdout, root, "ROOT/LICENSE EUPL-1.2 ", "ROOT/src/Main.java Copyright:Copyright ")

	// A bad expression is a usage error, and nothing is scanned. "a)|(b" is
	// bad too, although it would compile between "^(?:" and ")$".
	for _, bad := range []string{"(", "vendor,a)|(b"} {
		stdout, stderr, status := identifyLicense(t, "-ignore_paths_re", bad, root)
		if status != 2 || !strings.Contains(stderr, "could not parse ignore paths") || stdout != "" {
			t.Errorf("-ignore_paths_re %q: exit status %d, stdout %q, stderr %q; want 2, no output and a parse error", bad, status, stdout, stderr)
		}
	}
}

func TestJSON(t *testing.T) {
	root := project(t)
	out := filepath.Join(t.TempDir(), "out.json")
	if _, stderr, status := identifyLicense(t, "-headers", "-include_text", "-json", out, root); status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var res results.JSONResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, b)
	}
	byFile := map[string]map[string]*results.Classification{}
	for _, f := range res {
		rel, err := filepath.Rel(root, f.Filepath)
		if err != nil {
			t.Fatal(err)
		}
		byFile[filepath.ToSlash(rel)] = map[string]*results.Classification{}
		for _, c := range f.Classifications {
			byFile[filepath.ToSlash(rel)][c.Name] = c
		}
	}
	if len(byFile) != 5 {
		t.Errorf("results for %d files, want 5 (LICENSE, src/Main.java, src/util.c, src/lib.rs, vendor/left-pad/LICENSE): %v", len(byFile), byFile)
	}
	for _, tc := range []struct {
		file, name, matchType, variant, typ string
		network                             bool
		text                                string
		licenses, problems                  []string
	}{
		{"LICENSE", "EUPL-1.2", "License", "license.de.txt", "weak-copyleft", true, "Europäische Union", nil, nil},
		{"src/Main.java", "Apache-2.0", "Header", "header.txt", "permissive", false, "Licensed under the Apache License", nil, nil},
		{"src/Main.java", "Copyright", "Copyright", "", "", false, "Copyright 2026 Example Org", nil, nil},
		{"vendor/left-pad/LICENSE", "MIT", "License", "pristine.txt", "permissive", false, "Permission is hereby granted", nil, nil},
		{"src/util.c", "GPL-2.0+", "Tag", "SPDX-License-Identifier", "strong-copyleft", false, ": GPL-2.0+",
			[]string{"GPL-2.0+"}, []string{"GPL-2.0+ is deprecated; use GPL-2.0-or-later"}},
		{"src/lib.rs", "MIT OR Apache-2.0", "Tag", "SPDX-License-Identifier", "permissive", false, ": MIT OR Apache-2.0",
			[]string{"MIT", "Apache-2.0"}, nil},
	} {
		c := byFile[tc.file][tc.name]
		if c == nil {
			t.Errorf("%s: no %s classification in %s", tc.file, tc.name, b)
			continue
		}
		if c.MatchType != tc.matchType || c.Variant != tc.variant {
			t.Errorf("%s %s: match type %q, variant %q; want %q, %q", tc.file, tc.name, c.MatchType, c.Variant, tc.matchType, tc.variant)
		}
		if c.Type != tc.typ || c.Network != tc.network {
			t.Errorf("%s %s: type %q, network %v; want %q, %v", tc.file, tc.name, c.Type, c.Network, tc.typ, tc.network)
		}
		if !strings.Contains(c.Text, tc.text) {
			t.Errorf("%s %s: text does not contain %q:\n%s", tc.file, tc.name, tc.text, c.Text)
		}
		if strings.Join(c.Licenses, " ") != strings.Join(tc.licenses, " ") || strings.Join(c.Problems, "|") != strings.Join(tc.problems, "|") {
			t.Errorf("%s %s: licenses %q, problems %q; want %q, %q", tc.file, tc.name, c.Licenses, c.Problems, tc.licenses, tc.problems)
		}
	}
}

func TestSPDXTagsFlag(t *testing.T) {
	root := project(t)
	stdout, stderr, status := identifyLicense(t, "-spdx_tags=false", filepath.Join(root, "src"))
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	if strings.Contains(stdout, "Tag:") {
		t.Errorf("tags reported with -spdx_tags=false:\n%s", stdout)
	}
	wantLines(t, stdout, root, "ROOT/src/util.c Copyright:Copyright")

	// A file with only a tag has nothing else to report.
	_, stderr, status = identifyLicense(t, "-spdx_tags=false", filepath.Join(root, "src", "lib.rs"))
	if status != 1 || !strings.Contains(stderr, "found in 1 file(s)") {
		t.Errorf("tag-only file with -spdx_tags=false: exit status %d, stderr:\n%s\nwant 1 and nothing found", status, stderr)
	}
}

func TestBinaryFiles(t *testing.T) {
	root := project(t)
	assets := filepath.Join(root, "assets")
	_, stderr, status := identifyLicense(t, assets)
	if status != 1 {
		t.Errorf("binary files scanned by default: exit status %d, want 1 (nothing found); stderr:\n%s", status, stderr)
	}
	if !strings.Contains(stderr, "Skipping binary file: "+filepath.Join(assets, "data.zip")) {
		t.Errorf("no log line for the skipped archive; stderr:\n%s", stderr)
	}

	// With -binary the archive is read as text, and its bytes give the
	// accidental match that skipping avoids.
	stdout, stderr, status := identifyLicense(t, "-binary", assets)
	if status != 0 {
		t.Fatalf("-binary: exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	wantLines(t, stdout, root, "ROOT/assets/data.zip Copyright:Copyright")
}

func TestExitStatus(t *testing.T) {
	root := project(t)
	for _, tc := range []struct {
		name   string
		args   []string
		status int
		stderr string
	}{
		{"no arguments", nil, 2, "Usage: "},
		{"unknown flag", []string{"-no_such_flag", root}, 2, "flag provided but not defined"},
		{"nothing found", []string{filepath.Join(root, "assets"), filepath.Join(root, "empty.txt")}, 1,
			"no license, header, copyright notice or SPDX tag found in 3 file(s)"},
		{"no task", []string{"-tasks", "0", root}, 2, "-tasks must be at least 1, not 0"},
		{"negative tasks", []string{"-tasks", "-1", root}, 2, "-tasks must be at least 1, not -1"},
		{"negative size", []string{"-max_size", "-1", root}, 2, "-max_size must be 0 (no limit) or more, not -1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, status := identifyLicense(t, tc.args...)
			if status != tc.status || !strings.Contains(stderr, tc.stderr) {
				t.Errorf("exit status %d, stderr:\n%s\nwant status %d and %q", status, stderr, tc.status, tc.stderr)
			}
			if stdout != "" {
				t.Errorf("unexpected output:\n%s", stdout)
			}
		})
	}
}

// TestUnreadablePath checks that a path that cannot be read is reported and
// gives exit status 1, and that the other paths are scanned, printed and
// written all the same. The run used to stop with no output.
func TestUnreadablePath(t *testing.T) {
	root := project(t)
	want, _, status := identifyLicense(t, "-headers", root)
	if status != 0 || want == "" {
		t.Fatalf("scan of the project alone: exit status %d, output %q", status, want)
	}
	missing := filepath.Join(root, "missing")
	out := filepath.Join(t.TempDir(), "out.json")
	stdout, stderr, status := identifyLicense(t, "-headers", "-json", out, missing, root)
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	if !strings.Contains(stderr, "cannot read input: ") || !strings.Contains(stderr, missing) {
		t.Errorf("the missing path is not reported; stderr:\n%s", stderr)
	}
	if !strings.Contains(stderr, "the results are not complete") {
		t.Errorf("no line that says the results are not complete; stderr:\n%s", stderr)
	}
	if stdout != want {
		t.Errorf("output with a missing path:\n%s\nwant the output for the project:\n%s", stdout, want)
	}
	if got := readJSON(t, out); len(got) != 5 {
		t.Errorf("JSON has %d files, want the 5 of the project", len(got))
	}
}

// readJSON reads a file written with -json.
func readJSON(t *testing.T, path string) results.JSONResult {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var res results.JSONResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatalf("%s is not JSON: %v\n%s", path, err, b)
	}
	if res == nil {
		t.Fatalf("%s holds %q, want a list", path, b)
	}
	return res
}

// TestJSONWhenNothingFound checks that -json is written as an empty list
// when nothing is found. It used not to be written, so the file of an
// earlier run stayed and looked like the result of this one.
func TestJSONWhenNothingFound(t *testing.T) {
	root := project(t)
	out := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(out, []byte(`[{"Filepath":"from an earlier run"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, status := identifyLicense(t, "-json", out, filepath.Join(root, "empty.txt"))
	if status != 1 || !strings.Contains(stderr, "found in 1 file(s)") {
		t.Errorf("exit status %d, stderr:\n%s\nwant 1 and nothing found", status, stderr)
	}
	if got := readJSON(t, out); len(got) != 0 {
		t.Errorf("JSON has %d files, want an empty list", len(got))
	}
}

// TestSameFileOnce checks that a file is scanned and reported once when
// several of the given paths lead to it, and that two runs print the same
// lines in the same order.
func TestSameFileOnce(t *testing.T) {
	root := project(t)
	want, _, status := identifyLicense(t, "-headers", root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0", status)
	}
	stdout, stderr, status := identifyLicense(t, "-headers",
		filepath.Join(root, "LICENSE"), root, filepath.Join(root, "src"), root+string(filepath.Separator), filepath.Join(root, "src", "..", "LICENSE"))
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	if stdout != want {
		t.Errorf("output for paths that overlap:\n%s\nwant the output for the project given once:\n%s", stdout, want)
	}
	if n := strings.Count(stderr, "Classifying license(s): "+filepath.Join(root, "LICENSE")+"\n"); n != 1 {
		t.Errorf("LICENSE was scanned %d times, want once", n)
	}
}

// TestMaxSize checks that a file over -max_size is skipped and named on
// standard error, and that 0 means no limit.
func TestMaxSize(t *testing.T) {
	root := project(t)
	stdout, stderr, status := identifyLicense(t, "-max_size", "2000", root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	if strings.Contains(stdout, "EUPL-1.2") {
		t.Errorf("the EUPL text is larger than 2000 bytes, but is in the output:\n%s", stdout)
	}
	if !strings.Contains(stderr, "Skipping file larger than 2000 bytes: "+filepath.Join(root, "LICENSE")+"\n") {
		t.Errorf("the skipped file is not named; stderr:\n%s", stderr)
	}
	wantLines(t, stdout, root, "ROOT/vendor/left-pad/LICENSE MIT ")

	for _, limit := range []string{"0", "16777216"} {
		stdout, _, _ = identifyLicense(t, "-max_size", limit, root)
		wantLines(t, stdout, root, "ROOT/LICENSE EUPL-1.2 ")
	}
	// A file over the default limit of 16 MiB.
	large := filepath.Join(root, "large.txt")
	if err := os.WriteFile(large, bytes.Repeat([]byte("Nothing to see on this line.\n"), 16<<20/29+1), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, _ = identifyLicense(t, root)
	if !strings.Contains(stderr, "Skipping file larger than 16777216 bytes: "+large+"\n") {
		t.Errorf("a file over 16 MiB is not skipped by default; stderr without progress lines is in the log above")
	}
}

// TestTimeout checks that a run that passes its time limit says so, exits
// with status 1 and still writes the JSON file.
func TestTimeout(t *testing.T) {
	root := project(t)
	out := filepath.Join(t.TempDir(), "out.json")
	_, stderr, status := identifyLicense(t, "-timeout", "1ns", "-json", out, root)
	if status != 1 || !strings.Contains(stderr, "the time limit of 1ns (-timeout) has passed") {
		t.Errorf("exit status %d, stderr:\n%s\nwant 1 and a line about the time limit", status, stderr)
	}
	readJSON(t, out)

	// The limit is for the scan, not for loading the license texts, which
	// takes longer than the scan of one small file.
	file := filepath.Join(t.TempDir(), "x.c")
	if err := os.WriteFile(file, []byte("// "+tagKey+": MIT\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, status := identifyLicense(t, "-timeout", "300ms", file); status != 0 {
		t.Errorf("-timeout 300ms on one small file: exit status %d, stderr:\n%s", status, stderr)
	}
}

// TestTrace checks that the trace flags print the classifier's steps on
// standard error and leave the output as it is.
func TestTrace(t *testing.T) {
	root := project(t)
	vendor := filepath.Join(root, "vendor")
	want, stderr, _ := identifyLicense(t, vendor)
	if strings.Contains(stderr, "Scoring ") {
		t.Errorf("trace lines without the trace flags:\n%s", stderr)
	}
	stdout, stderr, status := identifyLicense(t, "-trace_phases", "score", "-trace_licenses", "License/MIT/*", vendor)
	if status != 0 || stdout != want {
		t.Errorf("exit status %d, output:\n%s\nwant 0 and the output without tracing:\n%s", status, stdout, want)
	}
	if !strings.Contains(stderr, "Scoring License/MIT/pristine.txt: ") || !strings.Contains(stderr, "Score result: 1 ") {
		t.Errorf("no trace of the scoring of License/MIT/pristine.txt; stderr:\n%s", stderr)
	}
}

// TestHardFiles checks files that used to be skipped or to stop the run: a
// license in UTF-16, and a file with one very long line, with its text in
// the JSON output.
func TestHardFiles(t *testing.T) {
	root := t.TempDir()
	mit := corpusText(t, "License/MIT/pristine.txt")
	utf16LE := []byte{0xFF, 0xFE}
	for _, r := range strings.ReplaceAll(mit, "\n", "\r\n") {
		utf16LE = append(utf16LE, byte(r), byte(r>>8)) // the text has no character over U+FFFF
	}
	minified := "// " + tagKey + ": BSD-3-Clause\n" + strings.Repeat("var a=1;", 5<<20/8) + "\n/*\n" + mit + "*/\n"
	for name, content := range map[string][]byte{
		"LICENSE.txt":   utf16LE,
		"bundle.min.js": []byte(minified),
	} {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "out.json")
	stdout, stderr, status := identifyLicense(t, "-json", out, "-include_text", root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	wantLines(t, stdout, root,
		"ROOT/LICENSE.txt MIT (type: permissive, variant: pristine.txt, confidence: 1, start: 1,",
		"ROOT/bundle.min.js Tag:BSD-3-Clause (type: permissive, variant: SPDX-License-Identifier, confidence: 1, start: 1, end: 1)",
		"ROOT/bundle.min.js MIT (type: permissive, variant: pristine.txt, confidence: 1, start: 4,",
	)
	texts := 0
	for _, f := range readJSON(t, out) {
		for _, c := range f.Classifications {
			if c.Name == "MIT" {
				texts++
				if !strings.HasPrefix(c.Text, "Permission is hereby granted, free of charge") || !strings.HasSuffix(c.Text, "\nSOFTWARE.\n") {
					t.Errorf("%s: text of the MIT match is %q", f.Filepath, c.Text)
				}
			}
		}
	}
	if texts != 2 {
		t.Errorf("%d MIT matches in the JSON output, want 2", texts)
	}
}

// TestControlCharactersInNames checks that a file name cannot add a line
// to the output or hide one: a newline and a terminal escape sequence are
// printed as escapes. The name of the GPL-3.0 file below would otherwise
// print a line that says MIT.
func TestControlCharactersInNames(t *testing.T) {
	root := t.TempDir()
	forged := "COPYING MIT (type: permissive, variant: pristine.txt, confidence: 1, start: 1, end: 17)\nx"
	for name, text := range map[string]string{
		forged:               corpusText(t, "License/GPL-3.0/license.txt"),
		"esc\x1b[2K\x1b[1Ax": corpusText(t, "License/MIT/pristine.txt"),
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Skipf("this system does not allow the name %q: %v", name, err)
		}
	}
	stdout, stderr, status := identifyLicense(t, root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	for _, line := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
		if !strings.HasPrefix(line, root) {
			t.Errorf("a line that does not name a file: %q", line)
		}
	}
	for _, want := range []string{`/COPYING MIT (type: permissive, variant: pristine.txt, confidence: 1, start: 1, end: 17)\nx GPL-3.0 (`, `/esc\x1b[2K\x1b[1Ax MIT (`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(stdout+stderr, "\x1b") {
		t.Errorf("an escape character reaches the terminal")
	}
	if strings.Contains(stderr, "\nx") {
		t.Errorf("a file name breaks a line of standard error:\n%s", stderr)
	}
}

// TestReportNotWritten checks that a report that cannot be written to
// standard output (here a full disk, /dev/full) fails the run.
func TestReportNotWritten(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("no /dev/full here: %v", err)
	}
	defer full.Close()
	cmd := exec.Command(os.Args[0], []string{"../../corpus/License/MIT/pristine.txt"}...)
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = full, &errOut
	err = cmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("identify_license with a full standard output: %v, want exit status 1 (a complete report exits with 0)", err)
	}
	if want := "cannot write the report to standard output: "; !strings.Contains(errOut.String(), want) {
		t.Errorf("stderr %q lacks %q", errOut.String(), want)
	}
}

func TestMalformedTagPreservesDeclaration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notice.c")
	const declaration = "MIT / GPL-2.0-only"
	if err := os.WriteFile(path, []byte("// "+tagKey+": "+declaration+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, _, status := identifyLicense(t, path)
	if status != 0 || !strings.Contains(out, "Tag:"+declaration+" (type: unknown") || !strings.Contains(out, "problem:") {
		t.Fatalf("malformed declaration: status %d, output %q", status, out)
	}
}

func TestExpiredDiscoverySkipsInputs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	files, unread := expandFiles(ctx, []string{project(t), filepath.Join(t.TempDir(), "missing")}, nil)
	if len(files) != 0 || unread != 0 {
		t.Errorf("expired walk returned %d files and %d read errors", len(files), unread)
	}
}

// TestStrictDeclarations checks what -strict does with an SPDX tag. A tag
// that cannot be read is a diagnostic and no finding. A tag that can be read
// stays a finding, with its type, also when it needs a review: a strict
// report must not lose a GPL declaration because its identifier is an old
// one.
func TestStrictDeclarations(t *testing.T) {
	for _, tc := range []struct {
		value, code, detail, kind string
		exit                      int
	}{
		{"MIT", "", "", "permissive", 0},
		{"MIT OR Apache-2.0", "", "", "permissive", 0},
		{"MIT OR", "SPDX_INVALID_EXPRESSION", "MIT OR: expression ends where a license was expected", "", 3},
		{"MIT / GPL-2.0-only", "SPDX_INVALID_EXPRESSION", `MIT / GPL-2.0-only: unexpected "/" after "MIT"`, "", 3},
		{"MIT || GPL-2.0-only", "SPDX_INVALID_EXPRESSION", `MIT || GPL-2.0-only: unexpected "||" after "MIT"`, "", 3},
		{"MIT && Apache-2.0", "SPDX_INVALID_EXPRESSION", `MIT && Apache-2.0: unexpected "&&" after "MIT"`, "", 3},
		{"MIT | | GPL-2.0-only", "SPDX_INVALID_EXPRESSION", `MIT | | GPL-2.0-only: unexpected "|" after "MIT"`, "", 3},
		{"MIT ||", "SPDX_INVALID_EXPRESSION", `MIT ||: unexpected "||" after "MIT"`, "", 3},
		{"MIT OR LicenseRef-Own", "SPDX_REVIEW", "MIT OR LicenseRef-Own: unknown license type for LicenseRef-Own", "permissive", 3},
		{"Unlisted-Example-9.0", "SPDX_REVIEW", "Unlisted-Example-9.0 is not an SPDX license identifier", "unknown", 3},
		{"GPL-2.0+", "SPDX_REVIEW", "GPL-2.0+ is deprecated; use GPL-2.0-or-later", "strong-copyleft", 3},
		{"MIT AND Unlisted-Example-9.0", "SPDX_REVIEW", "MIT AND Unlisted-Example-9.0: Unlisted-Example-9.0 is not an SPDX license identifier", "unknown", 3},
		{"LicenseRef-Example", "SPDX_REVIEW", "LicenseRef-Example: the type of this license is not known", "unknown", 3},
	} {
		dir := t.TempDir()
		input := filepath.Join(dir, "x.c")
		out := filepath.Join(dir, "report.json")
		if err := os.WriteFile(input, []byte("// "+tagKey+": "+tc.value+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		_, _, rc := identifyLicense(t, "-strict", "-json", out, input)
		data, err := os.ReadFile(out)
		var r struct {
			Scan struct {
				Review      bool `json:"needs_review"`
				Diagnostics []struct {
					Code, Detail string
					Line         int
				}
			}
			Findings []struct {
				Classifications []struct {
					Name, Type string
					Problems   []string
				}
			}
		}
		if err != nil || json.Unmarshal(data, &r) != nil || rc != tc.exit || r.Scan.Review != (tc.exit == 3) {
			t.Errorf("%s: exit %d, %v, %s", tc.value, rc, err, data)
			continue
		}
		var diagnostic string
		for _, d := range r.Scan.Diagnostics {
			diagnostic += fmt.Sprintf("%s:%d:%s ", d.Code, d.Line, d.Detail)
		}
		want := ""
		if tc.code != "" {
			want = tc.code + ":1:" + tc.detail + " "
		}
		if diagnostic != want {
			t.Errorf("%s: diagnostics %q, want %q", tc.value, diagnostic, want)
		}
		if tc.kind == "" {
			if len(r.Findings) != 0 {
				t.Errorf("%s: a tag that cannot be read is a finding: %s", tc.value, data)
			}
			continue
		}
		if len(r.Findings) != 1 || len(r.Findings[0].Classifications) != 1 {
			t.Errorf("%s: want one finding, got %s", tc.value, data)
			continue
		}
		c := r.Findings[0].Classifications[0]
		if c.Name != tc.value || c.Type != tc.kind || (len(c.Problems) > 0) != (tc.code != "" && tc.value != "LicenseRef-Example") {
			t.Errorf("%s: finding %+v", tc.value, c)
		}
	}
}
