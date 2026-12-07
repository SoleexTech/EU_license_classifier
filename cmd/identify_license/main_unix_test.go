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

//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestLinksAndPipes checks what is scanned in a directory that holds more
// than regular files. One link that leads nowhere used to stop the run with
// no output, and a named pipe used to make it wait for the time limit.
//
//	LICENSE            MIT
//	COPYING            link to LICENSE: read
//	nowhere            link to a missing file: skipped
//	packages           link to the directory real: skipped
//	real/LICENSE       Apache-2.0, reported once
//	real/up            link to the directory above: skipped
//	pipe               named pipe: skipped
func TestLinksAndPipes(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"LICENSE":      corpusText(t, "License/MIT/pristine.txt"),
		"real/LICENSE": corpusText(t, "License/Apache-2.0/pristine.txt"),
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		"COPYING":  "LICENSE",
		"nowhere":  "missing",
		"packages": "real",
		"real/up":  "..",
	} {
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o644); err != nil {
		t.Skipf("cannot make a named pipe: %v", err)
	}

	stdout, stderr, status := identifyLicense(t, "-timeout", "2m", root)
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	wantLines(t, stdout, root,
		"ROOT/LICENSE MIT (type: permissive, variant: pristine.txt, confidence: 1,",
		"ROOT/COPYING MIT (type: permissive, variant: pristine.txt, confidence: 1,",
		"ROOT/real/LICENSE Apache-2.0 (type: permissive, variant: pristine.txt, confidence: 1,",
	)
	if n := strings.Count(stdout, "\n"); n != 3 {
		t.Errorf("%d lines of output, want 3:\n%s", n, stdout)
	}
	for _, line := range []string{
		"Skipping link that cannot be followed: " + filepath.Join(root, "nowhere"),
		"Skipping link to a directory: " + filepath.Join(root, "packages"),
		"Skipping link to a directory: " + filepath.Join(root, "real", "up"),
		"Skipping file that is not a regular file: " + filepath.Join(root, "pipe"),
	} {
		if !strings.Contains(stderr, line+"\n") {
			t.Errorf("no line %q on standard error:\n%s", line, stderr)
		}
	}

	// A link given on the command line is followed, to a directory too.
	stdout, stderr, status = identifyLicense(t, filepath.Join(root, "packages"), filepath.Join(root, "COPYING"))
	if status != 0 {
		t.Fatalf("links on the command line: exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	wantLines(t, stdout, root, "ROOT/packages/LICENSE Apache-2.0 ", "ROOT/COPYING MIT ")

	// A path on the command line that cannot be scanned is an error, and
	// the other paths are still scanned.
	stdout, stderr, status = identifyLicense(t, "-timeout", "2m",
		filepath.Join(root, "nowhere"), filepath.Join(root, "pipe"), filepath.Join(root, "LICENSE"))
	if status != 1 {
		t.Errorf("a link that leads nowhere and a named pipe on the command line: exit status %d, want 1", status)
	}
	wantLines(t, stdout, root, "ROOT/LICENSE MIT ")
	for _, line := range []string{
		"cannot read input: stat " + filepath.Join(root, "nowhere") + ": no such file or directory",
		"cannot read input: " + filepath.Join(root, "pipe") + " is not a regular file or a directory",
	} {
		if !strings.Contains(stderr, line+"\n") {
			t.Errorf("no line %q on standard error:\n%s", line, stderr)
		}
	}
}

// TestUnreadableDirectory checks that a directory that cannot be listed and
// a file that cannot be opened are reported, and that the rest of the tree
// is scanned and printed.
func TestUnreadableDirectory(t *testing.T) {
	root := project(t)
	locked := filepath.Join(root, "locked")
	secret := filepath.Join(root, "secret.txt")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if err := os.WriteFile(secret, []byte("secret"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("this user can read a directory without permission to")
	}
	stdout, stderr, status := identifyLicense(t, root)
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	wantLines(t, stdout, root, "ROOT/LICENSE EUPL-1.2 ", "ROOT/vendor/left-pad/LICENSE MIT ")
	for _, path := range []string{locked, secret} {
		if !strings.Contains(stderr, path+": permission denied") {
			t.Errorf("%s is not reported; stderr:\n%s", path, stderr)
		}
	}
}
