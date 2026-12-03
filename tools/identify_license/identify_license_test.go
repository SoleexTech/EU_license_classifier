// Copyright 2026 SoleexTech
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
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SoleexTech/license_classifier/tools/identify_license/results"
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
	return out.String(), errOut.String(), status
}

// corpusText returns a text from the module's corpus.
func corpusText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "assets", filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// project writes a small project and returns its root:
//
//	LICENSE                     EUPL-1.2, German text
//	src/Main.java               copyright notice and Apache-2.0 header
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
		"vendor/left-pad/LICENSE": "Copyright (c) 2026 Example Contributors\n\n" + corpusText(t, "License/MIT/pristine.txt"),
		"assets/logo.png":         "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01",
		"empty.txt":               "",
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
	)
	if n := strings.Count(stdout, "\n"); n != 5 {
		t.Errorf("%d lines of output, want 5:\n%s", n, stdout)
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
	if strings.Contains(stdout, "Apache-2.0") {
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

	if _, stderr, status := identifyLicense(t, "-ignore_paths_re", "(", root); status != 1 || !strings.Contains(stderr, "could not parse ignore paths") {
		t.Errorf("bad expression: exit status %d, stderr %q; want 1 and a parse error", status, stderr)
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
	if len(byFile) != 3 {
		t.Errorf("results for %d files, want 3 (LICENSE, src/Main.java, vendor/left-pad/LICENSE): %v", len(byFile), byFile)
	}
	for _, tc := range []struct {
		file, name, typ string
		network         bool
		text            string
	}{
		{"LICENSE", "EUPL-1.2", "weak-copyleft", true, "Europäische Union"},
		{"src/Main.java", "Apache-2.0", "permissive", false, "Licensed under the Apache License"},
		{"src/Main.java", "Copyright", "", false, "Copyright 2026 Example Org"},
		{"vendor/left-pad/LICENSE", "MIT", "permissive", false, "Permission is hereby granted"},
	} {
		c := byFile[tc.file][tc.name]
		if c == nil {
			t.Errorf("%s: no %s classification in %s", tc.file, tc.name, b)
			continue
		}
		if c.Type != tc.typ || c.Network != tc.network {
			t.Errorf("%s %s: type %q, network %v; want %q, %v", tc.file, tc.name, c.Type, c.Network, tc.typ, tc.network)
		}
		if !strings.Contains(c.Text, tc.text) {
			t.Errorf("%s %s: text does not contain %q:\n%s", tc.file, tc.name, tc.text, c.Text)
		}
	}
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
		{"missing path", []string{root, filepath.Join(root, "missing")}, 1, "cannot read input"},
		{"nothing found", []string{filepath.Join(root, "assets"), filepath.Join(root, "empty.txt")}, 1,
			"no license, header or copyright notice found in 2 file(s)"},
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
