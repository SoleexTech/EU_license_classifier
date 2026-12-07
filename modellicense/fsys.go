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

// Why a file or a folder is not read. fileError puts the name in front:
// "LICENSE is not a regular file".
var (
	errOutside    = errors.New("is a link to a place outside the scanned folder; not followed")
	errNotRegular = errors.New("is not a regular file")
	errNotFolder  = errors.New("is not a folder")
	errChanged    = errors.New("changed while it was being opened; not read")
	errDigest     = errors.New("does not match its digest; not read")
	// errEntryLimit: the scan of a path stopped at maxEntries files and
	// folders. Every folder after that gets it.
	errEntryLimit = errors.New("was not listed: the scan had reached its limit of files and folders")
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
	// beforeOpen is called between the check of a path and its opening.
	// Only tests set it, to change the file at that moment.
	beforeOpen func()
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

// within reports whether p is dir or inside it. It compares names only:
// both paths must be absolute, clean and with their links resolved.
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
	// EvalSymlinks resolves every link in the path. A snapshot's link to
	// ../../blobs/<hash> passes only when the root is the repository or
	// the cache, not the snapshot.
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", nil, err
	}
	if !within(r.dir, real) {
		return "", nil, errOutside
	}
	// The resolved path has no link left, so Lstat: a link here was put in
	// place after the path was resolved.
	fi, err := os.Lstat(real)
	if err != nil {
		return "", nil, err
	}
	return real, fi, nil
}

// open opens the regular file p for reading. A link out of the root, a
// pipe or a device is refused.
func (r *root) open(p string) (*os.File, os.FileInfo, error) {
	return r.openChecked(p, false)
}

// openDir opens the folder p for listing. A link out of the root is
// refused: os.ReadDir would follow it.
func (r *root) openDir(p string) (*os.File, error) {
	f, _, err := r.openChecked(p, true)
	return f, err
}

// openChecked opens p, a folder if dir is true and a regular file
// otherwise, and checks it before and after.
//
// The check and the open are two steps, and another process can change the
// file in between: put a link to a file outside the root in its place, or
// a pipe that never answers. So:
//
//   - the open does not wait for a pipe and does not follow a link in the
//     last part of the path (openFlags);
//   - what was opened must be of the right kind;
//   - the path is resolved once more, and must still lead to the opened
//     file, inside the root.
//
// ATTENTION: this narrows the gap, it does not close it. A process that
// swaps a folder of the path for a link, and back, in step with both
// checks can still make the scanner read a file outside the root. os.Root
// closes it, from Go 1.24. Until then, scan only folders that no untrusted
// process is writing to.
func (r *root) openChecked(p string, dir bool) (*os.File, os.FileInfo, error) {
	kind := func(fi os.FileInfo) error {
		switch {
		case dir && !fi.IsDir():
			return errNotFolder
		case !dir && !fi.Mode().IsRegular():
			return errNotRegular
		}
		return nil
	}
	real, fi, err := r.stat(p)
	if err == nil {
		err = kind(fi)
	}
	if err != nil {
		return nil, nil, err
	}
	if r.beforeOpen != nil {
		r.beforeOpen()
	}
	f, err := os.OpenFile(real, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	got, err := f.Stat()
	if err == nil {
		err = kind(got)
	}
	if err == nil {
		var again os.FileInfo
		if _, again, err = r.stat(p); err == nil && !os.SameFile(again, got) {
			err = errChanged
		}
	}
	if err != nil {
		f.Close()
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
	for _, own := range []error{errOutside, errNotRegular, errNotFolder, errChanged, errDigest, errEntryLimit} {
		if errors.Is(err, own) {
			return name + " " + err.Error()
		}
	}
	if errors.As(err, &tooLarge) {
		return name + " " + err.Error()
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return name + ": " + err.Error()
}
