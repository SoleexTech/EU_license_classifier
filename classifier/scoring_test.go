// Copyright 2020 Google Inc.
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

package classifier

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sergi/go-diff/diffmatchpatch"
)

func TestLevenshteinDiff(t *testing.T) {
	tests := []struct {
		name     string
		diffs    []diffmatchpatch.Diff
		expected int
	}{
		{
			name: "identical text",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "equivalent text",
				},
			},
			expected: 0,
		},
		{
			name: "changed text",
			// Adjacent inverse changes get scored with the maximum of the 2 change scores
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffDelete,
					Text: "removed words",
				},
				{
					Type: diffmatchpatch.DiffInsert,
					Text: "inserted text here",
				},
			},
			expected: 3,
		},
		{
			name: "inserted text",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "identical words",
				},
				{
					Type: diffmatchpatch.DiffInsert,
					Text: "inserted",
				},
			},
			expected: 1,
		},
		{
			name: "deleted text",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffDelete,
					Text: "many extraneous deleted words",
				},
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "before the equivalent text",
				},
			},
			expected: 4,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := diffLevenshteinWord(test.diffs); got != test.expected {
				t.Errorf("got %d wanted %d", got, test.expected)
			}
		})
	}
}

func TestScoreDiffs(t *testing.T) {
	tests := []struct {
		name     string
		license  string
		diffs    []diffmatchpatch.Diff
		expected int
	}{
		{
			name:     "identical text",
			license:  "License/MIT/license.txt",
			diffs:    nil,
			expected: 0,
		},
		{
			name:    "acceptable change",
			license: "License/MIT/license.txt",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "license",
				},
				{
					Type: diffmatchpatch.DiffInsert,
					Text: "as needed",
				},
				{
					Type: diffmatchpatch.DiffDelete,
					Text: "when necessary",
				},
			},
			expected: 2,
		},
		{
			name:    "version change",
			license: "License/MIT/license.txt",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "version",
				},
				{
					Type: diffmatchpatch.DiffInsert,
					Text: "2",
				},
			},
			expected: versionChange,
		},
		{
			name:    "license name change by deletion",
			license: "License/MIT/license.txt",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "gnu",
				},
				{
					Type: diffmatchpatch.DiffDelete,
					Text: "lesser",
				},
			},
			expected: lesserGPLChange,
		},
		{
			name:    "license name change by insertion",
			license: "License/MIT/license.txt",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "gnu",
				},
				{
					Type: diffmatchpatch.DiffInsert,
					Text: "lesser",
				},
			},
			expected: lesserGPLChange,
		},
		{
			name:    "license name change by name insertion",
			license: "License/ImageMagick/license.txt",
			diffs: []diffmatchpatch.Diff{
				{
					Type: diffmatchpatch.DiffEqual,
					Text: "license",
				},
				{
					Type: diffmatchpatch.DiffInsert,
					Text: "imagemagick",
				},
			},
			expected: introducedPhraseChange,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := scoreDiffs(test.license, test.diffs); got != test.expected {
				t.Errorf("got %d, want %d", got, test.expected)
			}
		})
	}
}

// TestNamesOtherVersion checks the diffs that name another version of the
// license than the known text. Delete holds words only in the unknown text,
// Insert words only in the known text.
func TestNamesOtherVersion(t *testing.T) {
	eq := func(s string) diffmatchpatch.Diff {
		return diffmatchpatch.Diff{Type: diffmatchpatch.DiffEqual, Text: s}
	}
	unknown := func(s string) diffmatchpatch.Diff {
		return diffmatchpatch.Diff{Type: diffmatchpatch.DiffDelete, Text: s}
	}
	known := func(s string) diffmatchpatch.Diff {
		return diffmatchpatch.Diff{Type: diffmatchpatch.DiffInsert, Text: s}
	}
	for _, tc := range []struct {
		name    string
		license string
		diffs   []diffmatchpatch.Diff
		other   bool
	}{
		{"notice without a version, input names 3", "Header/GPL-2.0/k.txt",
			[]diffmatchpatch.Diff{eq("as published by the free software foundation"), unknown("version 3 of the license"), eq("this program is distributed")}, true},
		{"notice without a version, input names 2", "Header/GPL-2.0/k.txt",
			[]diffmatchpatch.Diff{eq("as published by the free software foundation"), unknown("version 2 of the license"), eq("this program is distributed")}, false},
		{"version 1 or later against version 3 only", "Header/GPL-1.0/b.txt",
			[]diffmatchpatch.Diff{eq("gnu general public license"), unknown("version 3"), eq("as published by the free software foundation"), known("either version 1 or at your option any later version")}, true},
		{"version 1 or any later version fits GPL-2.0", "Header/GPL-2.0/k.txt",
			[]diffmatchpatch.Diff{eq("as published by the free software foundation"), unknown("either version 1 of the license or at your option any later version")}, false},
		{"Lesser version 2 fits LGPL-2.1", "Header/LGPL-2.1/d.txt",
			[]diffmatchpatch.Diff{known("version 2.1 of the"), eq("gnu lesser general public license as published by the free software foundation"), unknown("either version 2 of the license")}, false},
		{"version 2.1 or any newer version against LGPL-3.0", "Header/LGPL-3.0/a.txt",
			[]diffmatchpatch.Diff{eq("gnu lesser general public license"), unknown("version 2.1"), eq("as published by the free software foundation"), known("either version 3 of the license or at your option any later version")}, true},
		{"two versions, one shared", "Header/GPL-2.0/header.txt",
			[]diffmatchpatch.Diff{eq("either version 2 of the license"), unknown("or at your option version 3")}, false},
		{"no version in a license that is not GNU", "License/MIT/license.txt",
			[]diffmatchpatch.Diff{eq("permission is hereby granted"), unknown("version 3")}, false},
		{"no version named", "Header/GPL-2.0/k.txt",
			[]diffmatchpatch.Diff{eq("as published by the free software foundation"), unknown("and its contributors")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := namesOtherVersion(tc.license, tc.diffs); got != tc.other {
				t.Errorf("namesOtherVersion = %v, want %v", got, tc.other)
			}
			if tc.other {
				if got := scoreDiffs(tc.license, tc.diffs); got != versionChange {
					t.Errorf("scoreDiffs = %d, want versionChange", got)
				}
			}
		})
	}
}

// TestMatchVersionOnly checks, through Match, that a "version 3" notice is
// not reported as a GNU notice that names no version and is filed under
// GPL-2.0, as Header/GPL-2.0/k.txt is: it was reported at 0.94.
func TestMatchVersionOnly(t *testing.T) {
	const versionless = `This program is free software; you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program; if not, see <http://www.gnu.org/licenses/>.
`
	c := NewClassifier(defaultThreshold)
	c.AddContent("Header", "GPL-2.0", "k.txt", []byte(versionless))
	// The words of the other corpus texts: a word that no corpus text has
	// reaches the diff as UNKNOWN, and the number would not be seen.
	for _, w := range []string{"version", "1", "2", "3", "either", "any", "later", "at", "your", "option"} {
		c.dict.add(w)
	}
	for _, tc := range []struct {
		version string
		want    bool
	}{
		{", version 3 of the License.", false},
		{", version 2 of the License.", true},
		{"; either version 1 of the License, or (at your option) any later version.", true},
	} {
		in := strings.Replace(versionless, "the Free Software Foundation.", "the Free Software Foundation"+tc.version, 1)
		got := c.Match([]byte(in)).Matches
		if found := len(got) == 1 && got[0].Name == "GPL-2.0"; found != tc.want {
			for _, m := range got {
				t.Logf("%+v", *m)
			}
			t.Errorf("%q: %d matches, want GPL-2.0 found %v", tc.version, len(got), tc.want)
		}
	}
}

func TestConfidencePercentage(t *testing.T) {
	tests := []struct {
		name           string
		klen, distance int
		expected       float64
	}{
		{
			name:     "empty text",
			klen:     0,
			distance: 0,
			expected: 1.0,
		},
		{
			name:     "99% match",
			klen:     100,
			distance: 1,
			expected: 0.99,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := confidencePercentage(test.klen, test.distance); got != test.expected {
				t.Errorf("got %v want %v", got, test.expected)
			}
		})
	}
}

func TestScore(t *testing.T) {
	tests := []struct {
		name                       string
		known, unknown             string
		expectedConf               float64
		expectedStart, expectedEnd int
	}{
		{
			name:          "identical text",
			known:         "here is some sample text",
			unknown:       "here is some sample text",
			expectedConf:  1.00,
			expectedStart: 0,
			expectedEnd:   0,
		},
		{
			name:          "close match with matching sizes",
			known:         "here is some sample text",
			unknown:       "here is different sample text",
			expectedConf:  .8,
			expectedStart: 0,
			expectedEnd:   0,
		},
		{
			name:          "close match with different sizes",
			known:         "here is some sample text",
			unknown:       "padding before here is different sample text",
			expectedConf:  .8,
			expectedStart: 2,
			expectedEnd:   0,
		},
		{
			name:          "no match due to unacceptable diff",
			known:         "here is some sample text for version 2 of the license",
			unknown:       "padding before here is different sample text for version 3 of the licenses",
			expectedConf:  0.0,
			expectedStart: 0,
			expectedEnd:   0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var trace strings.Builder
			c := NewClassifier(.8)
			c.SetTraceConfiguration(&TraceConfiguration{
				TraceLicenses: "*",
				TracePhases:   "*",
				Tracer: func(f string, args ...interface{}) {
					trace.WriteString(fmt.Sprintf(f, args...))
				},
			})
			c.AddContent("", "known", "", []byte(test.known))
			kd := c.getIndexedDocument("", "known", "")
			ud := c.createTargetIndexedDocument([]byte(test.unknown))
			// The name for the test needs to look like an asset path so we prepend
			// the directory.
			conf, so, eo := c.score("License/"+test.name, ud, kd, 0, ud.size())

			success := true
			if conf != test.expectedConf {
				t.Errorf("conf: got %v want %v", conf, test.expectedConf)
				success = false
			}
			if so != test.expectedStart {
				t.Errorf("start offset: got %v want %v", so, test.expectedStart)
				success = false
			}
			if eo != test.expectedEnd {
				t.Errorf("end offset: got %v want %v", so, test.expectedEnd)
				success = false
			}

			if !success {
				t.Errorf("Trace:\n%s", trace.String())
			}
		})
	}
}
