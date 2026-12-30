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

// Package reportpath checks destinations shared by the report writers.
package reportpath

import (
	"os"
	"path/filepath"
)

// Same reports whether two enabled output flags name the same file, so
// that the second report would replace the first. Two reports sent to one
// device, such as /dev/null, replace nothing: that is not the same file.
func Same(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	left, lerr := os.Stat(a)
	right, rerr := os.Stat(b)
	if lerr == nil && rerr == nil {
		return os.SameFile(left, right) && left.Mode().IsRegular()
	}
	if a == b {
		return true
	}
	if !os.IsNotExist(lerr) || !os.IsNotExist(rerr) {
		return false
	}
	// A new file has no inode yet. Its name and containing directory
	// identify it, including when a link points to a file yet to be made.
	ad, an := destination(a)
	bd, bn := destination(b)
	return an == bn && ad != nil && bd != nil && os.SameFile(ad, bd)
}

func destination(path string) (os.FileInfo, string) {
	for i := 0; i < 40; i++ {
		dir, name := filepath.Split(path)
		if dir == "" {
			dir = "."
		}
		target, err := os.Readlink(path)
		if err != nil {
			parent, _ := os.Stat(dir)
			return parent, name
		}
		path = target
		if !filepath.IsAbs(target) {
			path = dir + string(os.PathSeparator) + target
		}
	}
	return nil, ""
}
