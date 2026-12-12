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
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

// Licenses filters a private snapshot in place, retaining invalid tags as diagnostics.
func Licenses(scan *diagnostics.Summary, matches results.Matches, analyzed int, large []string, failed bool) results.Matches {
	for _, path := range large {
		scan.Add("INPUT_TOO_LARGE", path, 0, "")
	}
	verified := matches[:0]
	for _, m := range matches {
		if m.MatchType == "Tag" && (len(m.Problems) > 0 || m.Type == "unknown") {
			code := "SPDX_REVIEW"
			if len(m.Licenses) == 0 && len(m.Problems) > 0 {
				code = "SPDX_INVALID_EXPRESSION"
			}
			scan.Add(code, m.Filename, m.StartLine, m.Name+" "+strings.Join(m.Problems, "; "))
			continue
		}
		verified = append(verified, m)
	}
	matches = verified
	scan.Finish(analyzed, failed || len(large) > 0)
	return matches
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

// OtherSource identifies common unsupported source files, excluding ordinary data.
func OtherSource(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".java", ".kt", ".cs", ".rs", ".php", ".c", ".h", ".cc", ".cpp", ".hpp", ".rb", ".swift", ".scala", ".pyi":
		return true
	}
	return false
}
