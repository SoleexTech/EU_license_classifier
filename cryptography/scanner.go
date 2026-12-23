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

// Package cryptography finds the cryptography a program uses: which
// algorithms and protocols, with which parameters, and what the official
// documentation of the library says about their security.
//
// It reads source files and looks for the identifiers of the cryptography
// libraries it has a catalogue for (see Languages): for Go the standard
// library's crypto/... and golang.org/x/crypto/..., for Python the standard
// library and the cryptography package. A catalogue generated from the
// documentation of those libraries (see Catalog) says what each identifier
// names. Where the arguments of a call are written in the same file, the
// scanner fills in the parameters: the key size of rsa.GenerateKey(r, 2048),
// the curve of ecdsa.GenerateKey(elliptic.P256(), r), the hash of
// hmac.New(sha256.New, key), and the block cipher and key size behind
// cipher.NewGCM(block). So
//
//	key := make([]byte, 32)
//	block, _ := aes.NewCipher(key)
//	aead, _ := cipher.NewGCM(block)
//
// is reported as one use of AES-256-GCM.
//
// The scanner reads syntax only, one file at a time, and has no type
// information. It follows a value to its declaration in the same file. It
// does not follow a value through a function call, a parameter or a struct
// field, and it gives up on a variable that is assigned again. It sees only
// the catalogued libraries, not other libraries or hand-written
// cryptography. Group turns findings into assets and CBOM writes them as a
// CycloneDX cryptography bill of materials.
//
// The package is laid out by task. What every language shares: model.go
// holds what is reported, catalog.go the catalogue, resolve.go names a
// finding from the values a reader found, asset.go groups findings into
// assets and cbom.go writes the bill of materials. language.go lists the
// languages. Each language has a reader: go_scan.go and go_values.go read
// Go with the Go parser; source_lexer.go and source_reader.go read the
// other languages, and one small file per language (source_python.go) says
// how that language imports and how its test files are named.
package cryptography

import (
	"errors"
	goscanner "go/scanner"
	"os"
)

// Scanner finds cryptography in source files.
type Scanner struct {
	cat *Catalog
}

// New returns a Scanner that uses the embedded catalogue.
func New() (*Scanner, error) {
	c, err := LoadCatalog()
	if err != nil {
		return nil, err
	}
	return &Scanner{cat: c}, nil
}

// Catalog returns the catalogue the scanner uses.
func (s *Scanner) Catalog() *Catalog { return s.cat }

// ScanFile reads and scans one source file.
func (s *Scanner) ScanFile(path string) ([]Finding, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.ScanSource(path, src)
}

// ScanSource scans the source of one file; path is used in the findings and
// in the error, and its extension says which language the file is in (see
// LanguageOf). A path with an extension that no language has is read as Go.
//
// For a Go file it returns an error when the source is not valid Go for the
// Go release this package was built with; nothing of the file is reported
// then. The readers of the other languages do not check the syntax: they
// report what they recognise.
func (s *Scanner) ScanSource(path string, src []byte) ([]Finding, error) {
	lang, _ := LanguageOf(path)
	return s.ScanSourceAs(lang, path, src)
}

// ScanSourceAs is ScanSource for a file whose name does not show its
// language: a link named app.py that leads to a Go file. lang comes from
// LanguageOf or Languages, and path is only the name in the findings.
func (s *Scanner) ScanSourceAs(lang Language, path string, src []byte) ([]Finding, error) {
	if lang.read == nil {
		lang = languages[0] // Go
	}
	return lang.read(s.cat, path, src)
}

// SourceIssue describes missing or uncertain evidence in a source file.
type SourceIssue struct {
	Code   string
	Line   int
	Detail string
}

// InspectSource rejects unsupported extensions and reports known gaps in
// coverage. The Python reader checks delimiters, not the full grammar.
func (s *Scanner) InspectSource(path string, src []byte) ([]Finding, []SourceIssue) {
	lang, _ := LanguageOf(path)
	return s.InspectSourceAs(lang, path, src)
}

// InspectSourceAs is InspectSource for a file whose name does not show its
// language (see ScanSourceAs).
func (s *Scanner) InspectSourceAs(lang Language, path string, src []byte) ([]Finding, []SourceIssue) {
	if lang.read == nil {
		return nil, []SourceIssue{{"UNSUPPORTED_LANGUAGE", 0, "unsupported extension"}}
	}
	if lang.ID == pythonLanguage.ID {
		return pythonDialect.inspect(s.cat, path, src, true)
	}
	found, err := lang.read(s.cat, path, src)
	if err != nil {
		// The first error of the Go parser, with its line. The caller names
		// the file.
		line, detail := 0, err.Error()
		var list goscanner.ErrorList
		if errors.As(err, &list) && len(list) > 0 {
			line, detail = list[0].Pos.Line, list[0].Msg
		}
		return nil, []SourceIssue{{"SOURCE_PARSE_ERROR", line, detail + "; file excluded"}}
	}
	return found, nil
}
