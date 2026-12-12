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

package reportpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSameAliases(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "report")
	link := filepath.Join(dir, "link")
	if err := os.Symlink("report", link); err != nil {
		t.Skip(err)
	}
	if !Same(target, link) {
		t.Fatal("dangling link to future report")
	}
	if Same(target, filepath.Join(dir, "other")) {
		t.Fatal("different new files")
	}
	if err := os.WriteFile(target, nil, 0644); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(dir, "hard")
	if err := os.Link(target, hard); err != nil {
		t.Skip(err)
	}
	if !Same(link, hard) {
		t.Fatal("aliases to existing report")
	}
}

// TestSameNames checks two flags with one name: a file would be written
// twice, a device takes both reports.
func TestSameNames(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	if !Same(report, report) {
		t.Error("one new file named twice is not the same file")
	}
	if err := os.WriteFile(report, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if !Same(report, report) {
		t.Error("one file named twice is not the same file")
	}
	if Same(report, "") || Same("", "") {
		t.Error("a flag that is not set names a file")
	}
	if fi, err := os.Stat(os.DevNull); err == nil && !fi.Mode().IsRegular() && Same(os.DevNull, os.DevNull) {
		t.Errorf("%s named twice is refused: nothing is replaced there", os.DevNull)
	}
}
