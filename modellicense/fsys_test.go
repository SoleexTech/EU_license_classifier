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

package modellicense

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// testRoot writes files under a new folder and returns it as a root, with a
// second folder that is outside the root.
func testRoot(t *testing.T, files map[string][]byte) (r *root, dir, outside string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "model")
	fx.WriteFiles(t, dir, files)
	outside = filepath.Join(t.TempDir(), "outside")
	fx.WriteFiles(t, outside, map[string][]byte{"LICENSE": []byte("a file outside the scanned folder")})
	r, err := newRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, dir, outside
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create links here: %v", err)
	}
}

func TestRootOpen(t *testing.T) {
	r, dir, outside := testRoot(t, map[string][]byte{"LICENSE": []byte("inside"), "sub/NOTICE": []byte("inside too")})
	symlink(t, filepath.Join(dir, "LICENSE"), filepath.Join(dir, "LICENSE-inside"))
	symlink(t, filepath.Join(outside, "LICENSE"), filepath.Join(dir, "LICENSE-outside"))
	symlink(t, outside, filepath.Join(dir, "linked"))
	symlink(t, filepath.Join(dir, "sub"), filepath.Join(dir, "sub-inside"))

	for _, tc := range []struct {
		name string
		want error
	}{
		{"LICENSE", nil},
		{"LICENSE-inside", nil},
		{"sub-inside/NOTICE", nil},
		{"LICENSE-outside", errOutside},
		{"linked/LICENSE", errOutside},
		{"sub", errNotRegular},
		{"missing", os.ErrNotExist},
	} {
		b, _, err := r.readFile(filepath.Join(dir, filepath.FromSlash(tc.name)), 1<<10)
		if !errors.Is(err, tc.want) || (tc.want == nil && !strings.HasPrefix(string(b), "inside")) {
			t.Errorf("readFile(%s) = %q, %v; want %v", tc.name, b, err, tc.want)
		}
	}
	if _, _, err := r.readFile(filepath.Join(dir, "LICENSE"), 3); !errors.As(err, new(errTooLarge)) {
		t.Errorf("a file over the limit: %v", err)
	}

	for _, tc := range []struct {
		name string
		want error
	}{
		{".", nil},
		{"sub", nil},
		{"sub-inside", nil},
		{"linked", errOutside},
		{"LICENSE", errNotFolder},
		{"missing", os.ErrNotExist},
	} {
		f, err := r.openDir(filepath.Join(dir, tc.name))
		if !errors.Is(err, tc.want) {
			t.Errorf("openDir(%s): %v, want %v", tc.name, err, tc.want)
		}
		if err == nil {
			f.Close()
		}
	}
}

// TestRootOpenWhileChanged checks the second look of root.open: a file that
// is swapped for a link to a file outside the root, after the path was
// checked and before it is opened, is not read.
func TestRootOpenWhileChanged(t *testing.T) {
	t.Run("the file becomes a link", func(t *testing.T) {
		r, dir, outside := testRoot(t, map[string][]byte{"LICENSE": []byte("inside")})
		p := filepath.Join(dir, "LICENSE")
		r.beforeOpen = func() {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			symlink(t, filepath.Join(outside, "LICENSE"), p)
		}
		if b, _, err := r.readFile(p, 1<<10); err == nil {
			t.Errorf("read %q through a link that was put in the file's place", b)
		}
	})
	t.Run("a folder of the path becomes a link", func(t *testing.T) {
		r, dir, outside := testRoot(t, map[string][]byte{"sub/LICENSE": []byte("inside")})
		p := filepath.Join(dir, "sub", "LICENSE")
		r.beforeOpen = func() {
			if err := os.Rename(filepath.Join(dir, "sub"), filepath.Join(dir, "moved")); err != nil {
				t.Fatal(err)
			}
			symlink(t, outside, filepath.Join(dir, "sub"))
		}
		if b, _, err := r.readFile(p, 1<<10); !errors.Is(err, errOutside) {
			t.Errorf("read %q, error %v; want %v", b, err, errOutside)
		}
	})
	t.Run("the folder to list becomes a link", func(t *testing.T) {
		r, dir, outside := testRoot(t, map[string][]byte{"sub/LICENSE": []byte("inside")})
		p := filepath.Join(dir, "sub")
		r.beforeOpen = func() {
			if err := os.Rename(p, filepath.Join(dir, "moved")); err != nil {
				t.Fatal(err)
			}
			symlink(t, outside, p)
		}
		if f, err := r.openDir(p); err == nil {
			f.Close()
			t.Error("listed a folder outside the root through a link that was put in its place")
		}
	})
	t.Run("another file of the root", func(t *testing.T) {
		r, dir, _ := testRoot(t, map[string][]byte{"LICENSE": []byte("inside"), "NOTICE": []byte("inside, another file")})
		p := filepath.Join(dir, "LICENSE")
		r.beforeOpen = func() {
			if err := os.Rename(filepath.Join(dir, "NOTICE"), p); err != nil {
				t.Fatal(err)
			}
		}
		// The file that is there now is inside the root: it is read.
		if b, _, err := r.readFile(p, 1<<10); err != nil || string(b) != "inside, another file" {
			t.Errorf("read %q, %v", b, err)
		}
	})
}
