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
	"strings"
	"testing"
)

func TestLocateError(t *testing.T) {
	shown := func(p string) string { return "<" + p + ">" }
	for _, tc := range []struct{ in, want string }{
		// The shapes of the errors of a report.
		{"/srv/models/x: permission denied", "</srv/models/x>: permission denied"},
		{"/srv/models/x is not a folder", "</srv/models/x> is not a folder"},
		{"/srv/hub/datasets--org--name is a dataset or a Space of a Hugging Face cache, not a model",
			"</srv/hub/datasets--org--name> is a dataset or a Space of a Hugging Face cache, not a model"},
		{"/srv/models/manifests/x: not an Ollama manifest: unexpected end of input", "</srv/models/manifests/x>: not an Ollama manifest: unexpected end of input"},
		{"/srv/models/x changed while it was being opened; not read", "</srv/models/x> changed while it was being opened; not read"},
		{"/srv/models/blobs/x does not match its digest; not read", "</srv/models/blobs/x> does not match its digest; not read"},
		{`C:\models\x: access is denied`, `<C:\models\x>: access is denied`},
		// A path that holds the words: its first part is rewritten, and the
		// message is whole.
		{"/srv/this is mine/x: permission denied", "</srv/this> is mine/x: permission denied"},
		// Nothing to tell the path by.
		{"no model was found", "no model was found"},
		{"", ""},
	} {
		if got := LocateError(tc.in, shown); got != tc.want {
			t.Errorf("LocateError(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := LocateError(tc.in, nil); got != tc.in {
			t.Errorf("LocateError(%q) without a location = %q", tc.in, got)
		}
	}
}

func TestDescribeBase(t *testing.T) {
	for _, tc := range []struct {
		b    BaseLicense
		want string
	}{
		// A base model the scanner knows nothing of.
		{BaseLicense{Model: "org/x"}, "org/x: license not known"},
		{BaseLicense{Model: "org/x", Source: BaseFromScan, Licenses: []string{"MIT"}}, "org/x: MIT (found in this scan)"},
		{BaseLicense{Model: "org/x", Source: BaseFromScan, Licenses: []string{"MIT", "Apache-2.0"}}, "org/x: MIT, Apache-2.0 (found in this scan)"},
		{BaseLicense{Model: "org/x", Source: BaseFromCatalogue, Licenses: []string{"LicenseRef-A"}}, "org/x: LicenseRef-A (its published license file)"},
		{BaseLicense{Model: "org/x", Source: BaseFromCatalogue, Licenses: []string{"LicenseRef-A", "LicenseRef-B"}, Alternatives: true},
			"org/x: one of LicenseRef-A, LicenseRef-B (its published license file)"},
		{BaseLicense{Model: "org/x", Source: BaseFromScan, Licenses: []string{"MIT"}, Via: []string{"org/y"}},
			"org/x: MIT (the license of its own base model org/y; found in this scan)"},
		{BaseLicense{Model: "org/x", Source: BaseFromScan, Unknown: "one of its license texts is not identified in full"},
			"org/x: license not known (found in this scan; one of its license texts is not identified in full)"},
	} {
		if got := tc.b.Describe(); got != tc.want {
			t.Errorf("Describe(%+v) = %q, want %q", tc.b, got, tc.want)
		}
	}
}

// TestDescribeHandBuilt: a text or a condition that no scan made is
// described without stopping the program.
func TestDescribeHandBuilt(t *testing.T) {
	for _, tc := range []struct {
		t    Text
		want string
	}{
		{Text{File: "LICENSE", Role: "license", Result: ResultCatalogue}, "LICENSE: catalogue"},
		{Text{File: "LICENSE", Role: "license", Result: ResultSimilar}, "LICENSE: similar"},
		{Text{File: "USE_POLICY.md", Role: "use-policy", Result: ResultCatalogue}, "USE_POLICY.md [use-policy]: catalogue"},
	} {
		if got := tc.t.Describe(); got != tc.want {
			t.Errorf("Describe(%+v) = %q, want %q", tc.t, got, tc.want)
		}
	}
	if got := (ModelCondition{From: "somewhere"}).DescribeSource(); got != "somewhere" {
		t.Errorf("a condition with no source: %q", got)
	}
	if got := (ModelCondition{Source: SourceInherited, From: "base model org/x"}).DescribeSource(); !strings.HasSuffix(got, "inherited, unconfirmed") {
		t.Errorf("an inherited condition: %q", got)
	}
}
