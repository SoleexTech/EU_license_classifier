// Copyright 2026 Soleex BV
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cryptography

import (
	"path/filepath"
	"strings"
)

// Language is a programming language the scanner reads.
type Language struct {
	// ID is the value of Occurrence.Language and the key of the language's
	// catalogue: "go", "python".
	ID string
	// Name is the name for a report: "Go", "Python".
	Name string
	// Extensions are the file name extensions of its source files, with the
	// dot, in lower case.
	Extensions []string

	read func(cat *Catalog, path string, src []byte) ([]Finding, error)
	// test reports whether a file is a test by the language's conventions.
	// name is the base name and dirs the directories that lead to it, below
	// the directory that is scanned.
	test func(name string, dirs []string) bool
	// skips reports whether the language's own tools pass over a directory
	// of this name.
	skips func(dir string) bool
}

// languages lists the languages in the order of Languages. Go is first:
// ScanSource reads a file of an unknown kind as Go.
var languages = []Language{
	{
		ID: goLanguage, Name: "Go", Extensions: []string{".go"},
		read: scanGo,
		test: func(name string, _ []string) bool { return strings.HasSuffix(name, "_test.go") },
		// The go command ignores directories named testdata and those whose
		// name starts with "_" or ".".
		skips: func(dir string) bool { return dir == "testdata" || strings.HasPrefix(dir, "_") },
	},
	pythonLanguage,
}

// Languages returns the languages the scanner reads, Go first.
func Languages() []Language {
	out := append([]Language(nil), languages...)
	for i := range out {
		out[i].Extensions = append([]string(nil), out[i].Extensions...)
	}
	return out
}

// LanguageOf returns the language of a file, by the extension of its name.
// The extension is compared as written: "main.GO" is not a Go file.
func LanguageOf(path string) (Language, bool) {
	ext := filepath.Ext(path)
	if ext == "" {
		return Language{}, false
	}
	for _, l := range languages {
		for _, e := range l.Extensions {
			if e == ext {
				l.Extensions = append([]string(nil), l.Extensions...)
				return l, true
			}
		}
	}
	return Language{}, false
}

// IsTest reports whether a file is a test file by the conventions of the
// language: for Go a name that ends in _test.go. name is the base name of
// the file and dirs are the directories that lead to it, below the directory
// that is scanned.
func (l Language) IsTest(name string, dirs []string) bool {
	return l.test != nil && l.test(name, dirs)
}

// SkipsDir reports whether the tools of the language pass over a directory
// of this name, so that its files of that language are no part of the
// program: for Go a directory named testdata or one whose name starts with
// an underscore.
func (l Language) SkipsDir(dir string) bool {
	return l.skips != nil && l.skips(dir)
}
