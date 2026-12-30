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

// Package diagnostics defines the opt-in CLI scan contract.
package diagnostics

import (
	"flag"
	"fmt"
	"os"
	"sort"
)

func StrictFlag() *bool {
	return flag.Bool("strict", false, "structured JSON and exit codes: 0 complete, 1 failed, 2 usage, 3 review, 5 partial")
}

type Issue struct {
	Code   string `json:"code"`
	Path   string `json:"path,omitempty"`
	Line   int    `json:"line,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type Summary struct {
	Status      string  `json:"scan_status"`
	Analyzed    int     `json:"analyzed"`
	NeedsReview bool    `json:"needs_review"`
	Issues      []Issue `json:"diagnostics"`
}

func (s *Summary) Add(code, path string, line int, detail string) {
	s.Issues = append(s.Issues, Issue{code, path, line, detail})
}

// Finish distinguishes a verified empty scan from a failure. Analysis
// units are files for source scans and discovered models for model scans.
func (s *Summary) Finish(analyzed int, incomplete bool) {
	s.Analyzed = analyzed
	s.Status = "complete"
	if incomplete {
		s.Status = "partial"
	}
	if analyzed == 0 {
		s.Status = "failed"
		if len(s.Issues) == 0 {
			s.Add("NO_INPUT", "", 0, "no eligible input")
		}
	}
	s.NeedsReview = s.NeedsReview || len(s.Issues) > 0 || s.Status != "complete"
	if s.Issues == nil {
		s.Issues = []Issue{}
	}
	sort.Slice(s.Issues, func(i, j int) bool {
		a, b := s.Issues[i], s.Issues[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Detail < b.Detail
	})
}

func (s Summary) Exit() int {
	switch s.Status {
	case "partial":
		return 5
	case "complete":
		if s.NeedsReview {
			return 3
		}
		return 0
	default:
		return 1
	}
}

func (s Summary) Print() {
	fmt.Fprintf(os.Stderr, "scan_status=%s analyzed=%d needs_review=%t\n", s.Status, s.Analyzed, s.NeedsReview)
	for _, i := range s.Issues {
		fmt.Fprintf(os.Stderr, "%s path=%q line=%d detail=%q\n", i.Code, i.Path, i.Line, i.Detail)
	}
}

// Coverage leaves legacy BOM metadata unchanged.
func (s *Summary) Coverage() string {
	if s == nil {
		return ""
	}
	return s.Status
}
