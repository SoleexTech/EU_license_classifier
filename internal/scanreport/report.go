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

// Package scanreport shares strict evidence handling across the commands.
package scanreport

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
	"github.com/SoleexTech/EU_license_classifier/licensetype"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

// Licenses adds the diagnostics of a license scan to scan and returns the
// matches that are findings.
//
// A tag whose expression cannot be read names no license: it is a
// diagnostic (SPDX_INVALID_EXPRESSION), not a finding. A tag that can be
// read stays a finding, with its licenses and its type, also when something
// is wrong with it: a deprecated identifier (GPL-2.0+), or one that is not
// on the SPDX list. A diagnostic (SPDX_REVIEW) then asks for a review.
func Licenses(scan *diagnostics.Summary, matches results.Matches, analyzed int, large []string, failed bool) results.Matches {
	for _, path := range large {
		scan.Add("INPUT_TOO_LARGE", path, 0, "")
	}
	findings := matches[:0]
	for _, m := range matches {
		if (m.MatchType == "License" || m.MatchType == "Header") && m.Type == string(licensetype.Unknown) {
			scan.Add("LICENSE_TYPE_UNKNOWN", m.Filename, m.StartLine, m.Name+": the type of this license is not known")
		}
		if m.MatchType == "Tag" {
			detail := tagReview(m)
			if len(m.Licenses) == 0 {
				scan.Add("SPDX_INVALID_EXPRESSION", m.Filename, m.StartLine, detail)
				continue
			}
			if detail != "" {
				scan.Add("SPDX_REVIEW", m.Filename, m.StartLine, detail)
			}
		}
		findings = append(findings, m)
	}
	scan.Finish(analyzed, failed || len(large) > 0)
	return findings
}

func tagReview(m *results.Match) string {
	if detail := strings.Join(m.Problems, "; "); detail != "" {
		if !strings.Contains(detail, m.Name) {
			return m.Name + ": " + detail
		}
		return detail
	}
	if m.Type == string(licensetype.Unknown) {
		return m.Name + ": the type of this license is not known"
	}
	return ""
}

// Models retains model-specific findings while summarizing missing evidence.
func Models(scan *diagnostics.Summary, report *modellicense.Report) {
	for _, msg := range report.Errors {
		scan.Add("MODEL_SCAN_ERROR", "", 0, msg)
	}
	incomplete := len(report.Errors) > 0
	for _, m := range report.Models {
		scan.NeedsReview = scan.NeedsReview || m.NeedsReview
		for _, file := range m.Files {
			if file.Error != "" {
				scan.Add("MODEL_FILE_ERROR", file.File, 0, file.Error)
				incomplete = true
			}
		}
		for _, text := range m.Texts {
			if text.Error != "" {
				scan.Add("MODEL_TEXT_ERROR", text.File, 0, text.Error)
				incomplete = true
			}
		}
	}
	scan.Finish(len(report.Models), incomplete)
}

var ErrLimit = errors.New("the file is larger than")

// ReadSource reads a file of at most limit bytes; 0 means no limit. The
// size is checked while reading, not before: a file can grow after it was
// listed, and the limit must hold for what is in memory.
func ReadSource(path string, limit int64) ([]byte, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return os.ReadFile(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(src)) > limit {
		return nil, fmt.Errorf("%w %d bytes (-max_size)", ErrLimit, limit)
	}
	return src, nil
}

// Reason returns an error without the path it names. The path in the error
// of a system call is absolute. A report names the file itself, as it shows
// it, and does not record where the scan ran.
func Reason(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// SkipSource applies the resolved language's rules to both names. A
// symlink must not turn a test into production evidence. For an external
// target only its basename is meaningful within the scan.
func SkipSource(lang cryptography.Language, root, path, real string, tests bool) bool {
	skip := func(file string) bool {
		rel, err := filepath.Rel(root, file)
		var dirs []string
		if err == nil && filepath.IsLocal(rel) {
			parts := strings.Split(rel, string(filepath.Separator))
			dirs = parts[:len(parts)-1]
			for _, dir := range dirs {
				if lang.SkipsDir(dir) || strings.HasPrefix(dir, ".") {
					return true
				}
			}
		}
		return !tests && lang.IsTest(filepath.Base(file), dirs)
	}
	return skip(path) || (path != real && skip(real))
}

// PreferTarget lets a directory walk select the parser from the actual
// source file when an earlier symlink gives it another language's suffix.
// A target outside the walk cannot be picked up later.
func PreferTarget(root, target string, alias cryptography.Language) bool {
	lang, ok := cryptography.LanguageOf(target)
	if !ok || lang.ID == alias.ID {
		return false
	}
	rel, err := filepath.Rel(root, target)
	return err == nil && filepath.IsLocal(rel)
}

// interpreter captures the program that runs a script, without its version,
// from the first line: "#!/usr/bin/env -S python3.12 -u". The "t" of
// python3.14t names a free-threaded build.
var interpreter = regexp.MustCompile(`^#![ \t]*(?:\S*/env[ \t]+(?:-\S+[ \t]+|\w+=\S*[ \t]+)*)?(?:\S*/)?([a-z]+)[0-9.]*t?(?:\s|$)`)

// scriptExtensions gives the extension of the scripts an interpreter runs,
// for the languages of LanguageOf and OtherSource.
var scriptExtensions = map[string]string{
	"python": ".py", "pypy": ".py", "uv": ".py", "pipx": ".py",
	"node": ".js", "nodejs": ".js", "ruby": ".rb", "php": ".php",
}

// ScriptName returns the name of a file that LanguageOf and OtherSource can
// judge. A script without an extension ("bin/deploy") gets the one of its
// language, which its first line names; any other name stays as it is. The
// error is the reason why the file could not be read: it may be a script.
//
// Call it for a regular file only: opening a named pipe would block the scan.
// Reading some files of the kernel, such as /proc/kmsg, does too. Their size
// is 0, and an empty file is no script, so such a file is not opened.
func ScriptName(name, path string) (string, error) {
	if filepath.Ext(name) != "" {
		return name, nil
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
		return name, err
	}
	f, err := os.Open(path)
	if err != nil {
		return name, err
	}
	defer f.Close()
	start := make([]byte, 256)
	n, err := f.Read(start)
	if err != nil && err != io.EOF {
		return name, err
	}
	if m := interpreter.FindSubmatch(start[:n]); m != nil {
		name += scriptExtensions[string(m[1])]
	}
	return name, nil
}

// OtherSource identifies common unsupported source files, excluding ordinary
// data. A Python stub (.pyi) is not one: it declares types and holds no code
// that runs. A file whose extension is that of a language the scanner reads
// in other letters (APP.PY, MAIN.GO) is one: the scanner goes by the
// extension as written and does not read it.
func OtherSource(name string) bool {
	ext := filepath.Ext(name)
	lower := strings.ToLower(ext)
	switch lower {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".java", ".kt", ".cs", ".rs", ".php", ".c", ".h", ".cc", ".cpp", ".hpp", ".rb", ".swift", ".scala",
		".ipynb", ".pyx":
		return true
	}
	if lower != ext {
		_, ok := cryptography.LanguageOf("x" + lower)
		return ok
	}
	return false
}
