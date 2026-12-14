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
	"strings"

	"github.com/SoleexTech/EU_license_classifier/cryptography"
	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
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
		if m.MatchType == "Tag" && (len(m.Problems) > 0 || m.Type == "unknown") {
			detail := strings.Join(m.Problems, "; ")
			switch {
			case detail == "":
				detail = m.Name + ": the type of this license is not known"
			case !strings.Contains(detail, m.Name):
				detail = m.Name + ": " + detail
			}
			if len(m.Licenses) == 0 {
				scan.Add("SPDX_INVALID_EXPRESSION", m.Filename, m.StartLine, detail)
				continue
			}
			scan.Add("SPDX_REVIEW", m.Filename, m.StartLine, detail)
		}
		findings = append(findings, m)
	}
	scan.Finish(analyzed, failed || len(large) > 0)
	return findings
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

// OtherSource identifies common unsupported source files, excluding ordinary
// data. A Python stub (.pyi) is not one: it declares types and holds no code
// that runs. A file whose extension is that of a language the scanner reads
// in other letters (APP.PY, MAIN.GO) is one: the scanner goes by the
// extension as written and does not read it.
func OtherSource(name string) bool {
	ext := filepath.Ext(name)
	lower := strings.ToLower(ext)
	switch lower {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".java", ".kt", ".cs", ".rs", ".php", ".c", ".h", ".cc", ".cpp", ".hpp", ".rb", ".swift", ".scala":
		return true
	}
	if lower != ext {
		_, ok := cryptography.LanguageOf("x" + lower)
		return ok
	}
	return false
}
