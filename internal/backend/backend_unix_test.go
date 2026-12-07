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

package backend

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestNotRegularFiles checks that a named pipe and a directory are skipped
// and named in the log, and that a link that leads nowhere is an error for
// that path only. Reading the pipe used to wait for a writer until the time
// limit, and one failed file used to end the scan with no result.
func TestNotRegularFiles(t *testing.T) {
	dir := t.TempDir()
	license := filepath.Join(dir, "LICENSE")
	if err := os.WriteFile(license, []byte(mitText(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skipf("cannot make a named pipe: %v", err)
	}
	folder := filepath.Join(dir, "folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	nowhere := filepath.Join(dir, "nowhere")
	if err := os.Symlink(filepath.Join(dir, "missing"), nowhere); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "COPYING")
	if err := os.Symlink("LICENSE", link); err != nil {
		t.Fatal(err)
	}

	logged := captureLog(t)
	b := newBackend(t)
	done := make(chan []error, 1)
	go func() { done <- b.ClassifyLicenses(2, []string{pipe, folder, nowhere, link, license}, false) }()
	var errs []error
	select {
	case errs = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("no answer after 30 seconds: the scan waits for the named pipe")
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), nowhere) {
		t.Errorf("errors %v; want one, for the link that leads nowhere", errs)
	}
	for _, skipped := range []string{pipe, folder} {
		if !strings.Contains(logged.String(), "Skipping file that is not a regular file: "+skipped+"\n") {
			t.Errorf("no log line for the skipped %s; log:\n%s", filepath.Base(skipped), logged)
		}
	}
	got := describe(b.GetResults())
	if len(got) != 2 || !strings.HasPrefix(got[0], "COPYING License:MIT ") || !strings.HasPrefix(got[1], "LICENSE License:MIT ") {
		t.Errorf("matches:\n%s\nwant MIT for LICENSE and for the link to it", strings.Join(got, "\n"))
	}
}
