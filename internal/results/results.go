// Copyright 2017 Google Inc.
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

// Package results holds the matches the backend reports and their JSON form,
// which is what identify_license -json writes.
package results

import "sort"

// Match is one match in a file: a license text, a license header, a
// copyright notice, a supplement or an SPDX tag.
type Match struct {
	Filename   string
	Name       string
	MatchType  string
	Variant    string
	Confidence float64
	StartLine  int
	EndLine    int
	// Type is the kind of license Name is (see package licensetype), and
	// Network whether its obligations also apply to use over a network.
	// Both are empty for matches that are not licenses, such as copyright
	// notices. For an SPDX tag, they summarise the expression (see
	// spdx.Expression.Type).
	Type    string
	Network bool
	// Licenses are the license identifiers in an SPDX tag's expression, and
	// Problems what is wrong with it (unknown or deprecated identifiers, a
	// syntax error). Both are empty for text matches.
	Licenses []string
	Problems []string
	// Text is the lines StartLine to EndLine of the file, each ending in a
	// line feed. It is empty unless the backend was asked to keep the text.
	Text string
}

// Matches is a list of matches.
type Matches []*Match

func (m Matches) Len() int      { return len(m) }
func (m Matches) Swap(i, j int) { m[i], m[j] = m[j], m[i] }

// Less puts the highest confidence first, then orders by file name and end
// line. This is the order of the command's output: the matches of one file
// are not kept together. The scanner adds matches from several goroutines,
// so the other fields break a tie: two runs on the same files print the same
// lines in the same order.
func (m Matches) Less(i, j int) bool {
	a, b := m[i], m[j]
	switch {
	case a.Confidence != b.Confidence:
		return a.Confidence > b.Confidence
	case a.Filename != b.Filename:
		return a.Filename < b.Filename
	case a.EndLine != b.EndLine:
		return a.EndLine < b.EndLine
	case a.StartLine != b.StartLine:
		return a.StartLine < b.StartLine
	case a.MatchType != b.MatchType:
		return a.MatchType < b.MatchType
	case a.Name != b.Name:
		return a.Name < b.Name
	}
	return a.Variant < b.Variant
}

// Classification is the license classification for a segment of a file.
type Classification struct {
	Name string
	// MatchType is "License", "Header", "Copyright", "Supplement" for text
	// matches and "Tag" for SPDX-License-Identifier tags.
	MatchType string
	// Variant is the corpus file that matched ("license.de.txt" for the
	// German EUPL-1.2), or "SPDX-License-Identifier" for a tag.
	Variant    string   `json:",omitempty"`
	Type       string   `json:",omitempty"`
	Network    bool     `json:",omitempty"`
	Licenses   []string `json:",omitempty"`
	Problems   []string `json:",omitempty"`
	Confidence float64
	StartLine  int
	EndLine    int
	Text       string `json:",omitempty"`
}

// Classifications contains all license classifications for a file
type Classifications []*Classification

// FileClassifications contains the license classifications for a particular file.
type FileClassifications struct {
	Filepath        string
	Classifications Classifications
}

// JSONResult is the -json output: one entry for each file with a match,
// sorted by path.
type JSONResult []*FileClassifications

func (jr JSONResult) Len() int           { return len(jr) }
func (jr JSONResult) Swap(i, j int)      { jr[i], jr[j] = jr[j], jr[i] }
func (jr JSONResult) Less(i, j int) bool { return jr[i].Filepath < jr[j].Filepath }

// NewJSONResult groups matches by file. The classifications of a file keep
// the order of matches. The result is never nil: with no match it is written
// as an empty JSON list.
func NewJSONResult(matches Matches) JSONResult {
	jr := JSONResult{}
	byFile := map[string]*FileClassifications{}
	for _, m := range matches {
		f, ok := byFile[m.Filename]
		if !ok {
			f = &FileClassifications{Filepath: m.Filename}
			byFile[m.Filename] = f
			jr = append(jr, f)
		}
		f.Classifications = append(f.Classifications, &Classification{
			Name:       m.Name,
			MatchType:  m.MatchType,
			Variant:    m.Variant,
			Type:       m.Type,
			Network:    m.Network,
			Licenses:   m.Licenses,
			Problems:   m.Problems,
			Confidence: m.Confidence,
			StartLine:  m.StartLine,
			EndLine:    m.EndLine,
			Text:       m.Text,
		})
	}
	sort.Sort(jr)
	return jr
}
