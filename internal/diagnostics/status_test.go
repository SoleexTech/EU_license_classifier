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

package diagnostics

import "testing"

func TestExitPrecedence(t *testing.T) {
	for _, c := range []struct {
		analyzed           int
		review, incomplete bool
		code               int
		status             string
	}{{0, false, false, 1, "failed"}, {0, true, true, 1, "failed"}, {1, true, true, 5, "partial"}, {1, false, true, 5, "partial"}, {1, true, false, 3, "complete"}, {1, false, false, 0, "complete"}} {
		s := Summary{NeedsReview: c.review}
		s.Finish(c.analyzed, c.incomplete)
		if s.Exit() != c.code || s.Status != c.status || s.NeedsReview != (c.code != 0) {
			t.Errorf("%+v => %+v", c, s)
		}
	}
}
func TestDiagnosticOrder(t *testing.T) {
	var s Summary
	s.Add("INPUT_UNREADABLE", "b", 0, "")
	s.Add("SPDX_REVIEW", "a", 9, "")
	s.Add("SPDX_REVIEW", "a", 3, "")
	s.Finish(1, true)
	if s.Issues[0].Line != 3 || s.Issues[1].Line != 9 || s.Issues[2].Path != "b" {
		t.Fatalf("order: %+v", s)
	}
}
