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

package results

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

// TestOrder checks the order of the output: confidence first, then file name
// and end line, and a fixed order for matches equal on all three, whatever
// order the scanner added them in.
func TestOrder(t *testing.T) {
	want := Matches{
		{Filename: "b", Name: "MIT", MatchType: "License", Confidence: 1, StartLine: 1, EndLine: 20},
		{Filename: "a", Name: "MIT", MatchType: "License", Confidence: .99, StartLine: 3, EndLine: 5},
		{Filename: "a", Name: "Copyright", MatchType: "Copyright", Confidence: .99, StartLine: 9, EndLine: 9},
		{Filename: "a", Name: "Apache-2.0", MatchType: "Header", Variant: "header.txt", Confidence: .99, StartLine: 1, EndLine: 12},
		{Filename: "a", Name: "Apache-2.0", MatchType: "Header", Variant: "header_a.txt", Confidence: .99, StartLine: 1, EndLine: 12},
		{Filename: "a", Name: "BSD-3-Clause", MatchType: "License", Confidence: .99, StartLine: 1, EndLine: 12},
		{Filename: "a", Name: "MIT", MatchType: "License", Confidence: .99, StartLine: 1, EndLine: 12},
		{Filename: "a", Name: "MIT", MatchType: "Tag", Confidence: .99, StartLine: 1, EndLine: 12},
		{Filename: "a", Name: "MIT", MatchType: "License", Confidence: .99, StartLine: 2, EndLine: 12},
		{Filename: "b", Name: "MIT", MatchType: "License", Confidence: .99, StartLine: 1, EndLine: 1},
		{Filename: "a", Name: "MIT", MatchType: "License", Confidence: .8, StartLine: 1, EndLine: 1},
	}
	describe := func(m Matches) string {
		var lines []string
		for _, x := range m {
			lines = append(lines, fmt.Sprintf("%+v", *x))
		}
		return strings.Join(lines, "\n")
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 50; i++ {
		got := append(Matches(nil), want...)
		r.Shuffle(len(got), got.Swap)
		sort.Sort(got)
		if describe(got) != describe(want) {
			t.Fatalf("sorted order is\n%s\nwant\n%s", describe(got), describe(want))
		}
	}
}

// TestJSONResult checks the form of the -json output: the key names, one
// entry for each file sorted by path, the classifications of a file in the
// order given, and no key for a value that is not set.
func TestJSONResult(t *testing.T) {
	got, err := json.Marshal(NewJSONResult(Matches{
		{Filename: "src/b.c", Name: "GPL-2.0+", MatchType: "Tag", Variant: "SPDX-License-Identifier", Confidence: 1, StartLine: 1, EndLine: 1,
			Type: "strong-copyleft", Licenses: []string{"GPL-2.0+"}, Problems: []string{"GPL-2.0+ is deprecated; use GPL-2.0-or-later"}},
		{Filename: "LICENSE", Name: "EUPL-1.2", MatchType: "License", Variant: "license.txt", Confidence: .98, StartLine: 2, EndLine: 3,
			Type: "weak-copyleft", Network: true, Text: "line 2\nline 3\n"},
		{Filename: "src/b.c", Name: "Copyright", MatchType: "Copyright", Confidence: 1, StartLine: 2, EndLine: 2},
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := `[` +
		`{"Filepath":"LICENSE","Classifications":[` +
		`{"Name":"EUPL-1.2","MatchType":"License","Variant":"license.txt","Type":"weak-copyleft","Network":true,"Confidence":0.98,"StartLine":2,"EndLine":3,"Text":"line 2\nline 3\n"}]},` +
		`{"Filepath":"src/b.c","Classifications":[` +
		`{"Name":"GPL-2.0+","MatchType":"Tag","Variant":"SPDX-License-Identifier","Type":"strong-copyleft","Licenses":["GPL-2.0+"],"Problems":["GPL-2.0+ is deprecated; use GPL-2.0-or-later"],"Confidence":1,"StartLine":1,"EndLine":1},` +
		`{"Name":"Copyright","MatchType":"Copyright","Confidence":1,"StartLine":2,"EndLine":2}]}]`
	if string(got) != want {
		t.Errorf("JSON is\n%s\nwant\n%s", got, want)
	}
}

// TestJSONResultEmpty checks that a run with no match is written as an empty
// list, not as "null".
func TestJSONResultEmpty(t *testing.T) {
	for _, m := range []Matches{nil, {}} {
		got, err := json.Marshal(NewJSONResult(m))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "[]" {
			t.Errorf("JSON for no match is %s, want []", got)
		}
	}
}
