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

package modellicense

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// TestRootOpenPipe checks that a named pipe is refused, and that one put in
// a file's place after the check does not make the open wait for a writer.
func TestRootOpenPipe(t *testing.T) {
	r, dir, _ := testRoot(t, map[string][]byte{"LICENSE": []byte("inside")})
	pipe := filepath.Join(dir, "NOTICE")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skipf("cannot create a named pipe here: %v", err)
	}
	if _, _, err := r.readFile(pipe, 1<<10); !errors.Is(err, errNotRegular) {
		t.Errorf("a named pipe: %v, want %v", err, errNotRegular)
	}

	p := filepath.Join(dir, "LICENSE")
	r.beforeOpen = func() {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(p, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := r.readFile(p, 1<<10)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errNotRegular) {
			t.Errorf("a pipe put in the file's place: %v, want %v", err, errNotRegular)
		}
	case <-time.After(10 * time.Second):
		// Open the other end, so that the reader can end.
		if w, err := os.OpenFile(p, os.O_WRONLY, 0); err == nil {
			w.Close()
		}
		t.Fatal("the open waits for a writer of the pipe")
	}
}

// TestScanPipeLicense checks that a named pipe in the place of a license
// file is reported as a file that was not read, and not taken for a model
// without a license file.
func TestScanPipeLicense(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model")
	fx.WriteFiles(t, dir, map[string][]byte{
		"README.md": []byte("---\nlicense: mit\n---\n"),
		"m.gguf":    fx.GGUF(),
	})
	if err := syscall.Mkfifo(filepath.Join(dir, "LICENSE"), 0o644); err != nil {
		t.Skipf("cannot create a named pipe here: %v", err)
	}
	r := newTestScanner(t).Scan(dir)
	if len(r.Models) != 1 {
		t.Fatalf("%d models, want 1", len(r.Models))
	}
	m := r.Models[0]
	if len(m.Texts) != 1 || m.Texts[0].Result != ResultNotRead || !strings.Contains(m.Texts[0].Error, "not a regular file") {
		t.Errorf("texts: %+v", m.Texts)
	}
	notRead := false
	for _, f := range m.Findings {
		notRead = notRead || (f.Code == CodeFileNotRead && f.Review)
	}
	if !notRead || !m.NeedsReview {
		t.Errorf("findings: %+v", m.Findings)
	}
}
