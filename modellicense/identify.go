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
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/licensetype"
)

// The results of identifying a text.
const (
	// ResultCatalogue: the text is a custom model license or use policy of
	// the catalogue: a published copy, the same words in another layout,
	// or a template with only its slots changed. Its conditions need
	// review.
	ResultCatalogue = "catalogue"
	// ResultSimilar: the text holds most of the sentences of a catalogue
	// entry but is not one: a custom license changed, or one the catalogue
	// does not hold in this version. Needs review.
	ResultSimilar = "similar"
	// ResultStandard: the text is one or more texts the classifier holds in
	// full (an SPDX license or OpenMDW), at a confidence of at least
	// minStandardConfidence, with nothing else than a title and copyright
	// lines.
	ResultStandard = "standard"
	// ResultChanged: a standard text matches, but with differences or with
	// words the match does not explain. A custom license built on a
	// standard one (a "modified MIT") looks like this. Needs review.
	ResultChanged = "standard-with-changes"
	// ResultNoticeOnly: the text is a short license notice ("Licensed under
	// the Apache License, Version 2.0 ...") without the license itself.
	ResultNoticeOnly = "notice-only"
	// ResultUnidentified: neither the catalogue nor the classifier knows
	// the text. Needs review.
	ResultUnidentified = "unidentified"
	// ResultEmpty: the file has no words.
	ResultEmpty = "empty"
	// ResultNotRead: the file was not read (too large, a link outside the
	// folder, an error).
	ResultNotRead = "not-read"
)

// minStandardConfidence is the confidence below which a match is reported
// as a changed text. The classifier reports matches from 0.8.
const minStandardConfidence = 0.99

// maxTitleWords is how many words may stand before the first match without
// counting as additional text ("MIT License", "Modified MIT License").
const maxTitleWords = 10

// maxExtraQuotes is how many lines of additional text the report quotes.
const maxExtraQuotes = 3

// Text is a license, notice or policy text of a model and what it was
// identified as.
type Text struct {
	// File is the path of the file in the model folder, or the Ollama layer
	// ("blobs/sha256-...").
	File string `json:"file"`
	// Role is "license", "notice" or "use-policy", from the file name or the
	// Ollama layer type.
	Role string `json:"role"`
	// Covers is "model" or "code" when the file name says which part of the
	// repository the text is for (LICENSE-MODEL, LICENSE-CODE).
	Covers string `json:"covers,omitempty"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"`
	Result string `json:"result"`
	// Catalogue is the catalogue entry the text is (ResultCatalogue).
	Catalogue *CatalogueMatch `json:"catalogue,omitempty"`
	// Similar are the catalogue entries the text resembles
	// (ResultSimilar), best first. DifferentSentences counts the sentences
	// of the text that none of them holds; Differs quotes the first.
	Similar            []SimilarMatch `json:"similar,omitempty"`
	DifferentSentences int            `json:"different_sentences,omitempty"`
	Differs            []string       `json:"differs,omitempty"`
	// Matches are the texts the classifier found, best first.
	Matches []TextMatch `json:"matches,omitempty"`
	// ExtraWords counts the words outside the matches, a title and
	// copyright lines; Extra quotes the first lines that hold them.
	ExtraWords int      `json:"extra_words,omitempty"`
	Extra      []string `json:"extra,omitempty"`
	// Error says why the file was not read.
	Error string `json:"error,omitempty"`

	// clauses quotes, by condition index, the clauses of the catalogue
	// entry the text is or resembles most, found in the text.
	clauses map[int]clause
}

// TextMatch is one region of a text that the classifier matched.
type TextMatch struct {
	License string           `json:"license"`
	Type    licensetype.Type `json:"type,omitempty"`
	// Kind is "license" for a full text, "notice" for a short notice,
	// "supplement" for a fragment that goes with a license, "copyright"
	// for a copyright line.
	Kind       string  `json:"kind"`
	Variant    string  `json:"variant,omitempty"`
	Confidence float64 `json:"confidence"`
	StartLine  int     `json:"start_line"`
	EndLine    int     `json:"end_line"`
}

var matchKinds = map[string]string{
	"License":    "license",
	"Header":     "notice",
	"Supplement": "supplement",
	"Copyright":  "copyright",
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// copyrightLine is a line that states a copyright; the classifier ignores
// these too.
var copyrightLine = regexp.MustCompile(`(?i)^\W*(copyright\b|\(c\)|©)`)

// words counts the words in s: runs of letters and digits that contain a
// letter.
func words(s string) int {
	n, inWord, hasLetter := 0, false, false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r):
			inWord, hasLetter = true, true
		case unicode.IsDigit(r):
			inWord = true
		default:
			if inWord && hasLetter {
				n++
			}
			inWord, hasLetter = false, false
		}
	}
	if inWord && hasLetter {
		n++
	}
	return n
}

// identify identifies the text b and fills in the result. The catalogue
// comes first: a custom license built on Apache-2.0 or MIT would otherwise
// be reported as the standard license. A near copy of a catalogue entry is
// looked for last, when the classifier finds no standard text.
func (s *Scanner) identify(t *Text, b []byte) {
	t.SHA256 = sha256Hex(b)
	if !utf8.Valid(b) {
		b = bytes.ToValidUTF8(b, []byte("�"))
	}
	text := string(b)
	ws := splitWords(text)
	if words(text) == 0 {
		t.Result = ResultEmpty
		return
	}
	if m := s.catalog.lookup(t.SHA256, text, ws); m != nil {
		t.Result, t.Catalogue = ResultCatalogue, m
		t.clauses = findClauses(s.catalog.Entry(m.Key), text, ws, false)
		return
	}
	classify(s.classifier, t, b)
	if t.Result == ResultStandard {
		return
	}
	if sim, n, quotes := s.catalog.similar(text, ws); len(sim) > 0 {
		t.Result, t.Similar, t.DifferentSentences, t.Differs = ResultSimilar, sim, n, quotes
		t.clauses = findClauses(s.catalog.Entry(sim[0].Key), text, ws, true)
	}
}

// IdentifyText identifies one license text, as the scanner identifies a
// license file.
func (s *Scanner) IdentifyText(b []byte) Text {
	t := Text{File: "-", Role: "license", Size: int64(len(b))}
	s.identify(&t, b)
	return t
}

// classify matches b against the texts the classifier holds.
func classify(c *classifier.Classifier, t *Text, b []byte) {
	res := c.Match(b)
	sort.Sort(res.Matches)
	var licenses, notices, covered []*classifier.Match
	for _, m := range res.Matches {
		kind := matchKinds[m.MatchType]
		if kind == "" {
			kind = strings.ToLower(m.MatchType)
		}
		tm := TextMatch{License: m.Name, Kind: kind, Variant: m.Variant, Confidence: m.Confidence, StartLine: m.StartLine, EndLine: m.EndLine}
		if kind != "copyright" {
			tm.Type = licensetype.Of(m.Name)
		}
		t.Matches = append(t.Matches, tm)
		covered = append(covered, m)
		switch kind {
		case "license", "supplement":
			licenses = append(licenses, m)
		case "notice":
			notices = append(notices, m)
		}
	}

	switch {
	case len(licenses) == 0 && len(notices) == 0:
		t.Result = ResultUnidentified
		return
	case len(licenses) == 0:
		t.Result = ResultNoticeOnly
	default:
		t.Result = ResultStandard
	}
	t.ExtraWords, t.Extra = extraText(string(b), covered)
	for _, m := range append(licenses, notices...) {
		if m.Confidence < minStandardConfidence {
			t.Result = ResultChanged
		}
	}
	if t.ExtraWords > 0 {
		t.Result = ResultChanged
	}
}

// extraText counts the words of the lines that no match covers, other than
// copyright lines and a short title before the first match, and quotes the
// first such lines.
func extraText(text string, matches []*classifier.Match) (int, []string) {
	lines := strings.Split(text, "\n")
	covered := make([]bool, len(lines)+2)
	first := len(lines) + 1
	for _, m := range matches {
		for l := m.StartLine; l <= m.EndLine && l <= len(lines); l++ {
			if l >= 1 {
				covered[l] = true
			}
		}
		if m.MatchType != "Copyright" && m.StartLine < first {
			first = m.StartLine
		}
	}
	title := 0
	for l := 1; l < first && l <= len(lines); l++ {
		if !copyrightLine.MatchString(lines[l-1]) {
			title += words(lines[l-1])
		}
	}
	total := 0
	var quotes []string
	for l := 1; l <= len(lines); l++ {
		line := strings.TrimSpace(lines[l-1])
		if covered[l] || copyrightLine.MatchString(line) || (l < first && title <= maxTitleWords) {
			continue
		}
		n := words(line)
		if n == 0 {
			continue
		}
		total += n
		if len(quotes) < maxExtraQuotes {
			quotes = append(quotes, cutUTF8(line, 200))
		}
	}
	return total, quotes
}
