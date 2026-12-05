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
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	errOutside    = errors.New("is a link to a place outside the scanned folder; not followed")
	errNotRegular = errors.New("is not a regular file")
)

// errTooLarge says that a file is larger than the scanner reads.
type errTooLarge struct{ size, limit int64 }

func (e errTooLarge) Error() string {
	return fmt.Sprintf("is %d bytes, more than the %d bytes read for this kind of file", e.size, e.limit)
}

// root confines reads to one folder: a link is followed only when it
// resolves to a place inside the folder. A Hugging Face cache is made of
// links from snapshots/ to blobs/, so links are needed; a link that leaves
// the folder is reported, not read.
type root struct {
	dir string // absolute, with links resolved
}

func newRoot(dir string) (*root, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	return &root{dir: real}, nil
}

// within reports whether p, a path with links resolved, is dir or inside it.
func within(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// stat resolves p and returns the real path and what it is, or errOutside.
func (r *root) stat(p string) (string, os.FileInfo, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", nil, err
	}
	if !within(r.dir, real) {
		return "", nil, errOutside
	}
	fi, err := os.Stat(real)
	if err != nil {
		return "", nil, err
	}
	return real, fi, nil
}

// open opens the regular file p for reading. It checks the file before
// opening it, so a pipe or a device is never opened, and checks after
// opening that it is the same file.
func (r *root) open(p string) (*os.File, os.FileInfo, error) {
	real, fi, err := r.stat(p)
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, errNotRegular
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, nil, err
	}
	got, err := f.Stat()
	if err != nil || !os.SameFile(fi, got) {
		f.Close()
		if err == nil {
			err = errors.New("changed while it was being read")
		}
		return nil, nil, err
	}
	return f, got, nil
}

// readFile reads the regular file p if it is at most limit bytes long.
func (r *root) readFile(p string, limit int64) ([]byte, os.FileInfo, error) {
	f, fi, err := r.open(p)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	if fi.Size() > limit {
		return nil, fi, errTooLarge{fi.Size(), limit}
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fi, err
	}
	if int64(len(b)) > limit {
		return nil, fi, errTooLarge{int64(len(b)), limit}
	}
	return b, fi, nil
}

// fileError describes err for the report: "LICENSE is a link to a place
// outside the scanned folder; not followed", "LICENSE: permission denied".
func fileError(name string, err error) string {
	var tooLarge errTooLarge
	if errors.Is(err, errOutside) || errors.Is(err, errNotRegular) || errors.As(err, &tooLarge) {
		return name + " " + err.Error()
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return name + ": " + err.Error()
}
