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
	"sort"
	"strings"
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
	// ResultStandard: the text is one or more license texts the classifier
	// holds (an SPDX license or OpenMDW), word for word. The only
	// differences are those compareStandard forgives: a year or a name
	// filled in, copyright lines, a title that names the license, list
	// numbers and ruled lines.
	ResultStandard = "standard"
	// ResultChanged: a standard text matches, but some of its words are
	// missing or changed, or the file holds words that no matched text
	// explains. A custom license built on a standard one (a "modified
	// MIT") looks like this. Needs review.
	ResultChanged = "standard-with-changes"
	// ResultNoticeOnly: the text is a short license notice ("Licensed under
	// the Apache License, Version 2.0 ...") or a fragment that goes with a
	// license (a title, a preface), without the license itself.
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

// RoleNotice is the role of a NOTICE file. A license file has RoleLicense
// and a use policy RoleUsePolicy, the roles of a catalogue entry.
const RoleNotice = "notice"

// What part of a repository a text is for, when its file name says so.
const (
	CoversModel = "model"
	CoversCode  = "code"
)

// The kinds of a TextMatch.
const (
	// MatchLicense: a full license text.
	MatchLicense = "license"
	// MatchNotice: a short notice that names a license.
	MatchNotice = "notice"
	// MatchSupplement: a fragment that goes with a license, such as a
	// preface.
	MatchSupplement = "supplement"
	// MatchCopyright: a copyright line.
	MatchCopyright = "copyright"
)

// matchKinds maps the classifier's match types, which are the folders of
// the corpus, to the kinds of a TextMatch.
var matchKinds = map[string]string{
	"License":    MatchLicense,
	"Header":     MatchNotice,
	"Supplement": MatchSupplement,
	"Copyright":  MatchCopyright,
}

// maxExtraQuotes is how many lines of additional text the report quotes.
const maxExtraQuotes = 3

// Text is a license, notice or policy text of a model and what it was
// identified as.
type Text struct {
	// File is the path of the file in the model folder, or the Ollama layer
	// ("blobs/sha256-...").
	File string `json:"file"`
	// Role is RoleLicense, RoleNotice or RoleUsePolicy, from the file name
	// or the Ollama layer type.
	Role string `json:"role"`
	// Covers is CoversModel or CoversCode when the file name says which
	// part of the repository the text is for (LICENSE-MODEL, LICENSE-CODE).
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
	// Matches are the texts the classifier found, best first. Of two
	// overlapping matches of one license, only the better is listed.
	Matches []TextMatch `json:"matches,omitempty"`
	// ExtraWords counts the words of the file that no matched text
	// explains, whether they stand outside the matches or inside them.
	// Extra quotes the first lines that hold such words.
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
	// Kind is one of the Match* constants.
	Kind    string `json:"kind"`
	Variant string `json:"variant,omitempty"`
	// Confidence is the classifier's: 1 minus the share of the words of
	// the corpus text that differ. It does not decide the result; the
	// word for word comparison of compareStandard does.
	Confidence float64 `json:"confidence"`
	StartLine  int     `json:"start_line"`
	EndLine    int     `json:"end_line"`
}

// identify identifies the text b and fills in the result. The steps, in
// order:
//
//  1. The catalogue. It comes first: a custom license built on Apache-2.0
//     or MIT would otherwise be reported as the standard license.
//  2. The classifier, for the standard texts. ResultStandard ends the
//     search.
//  3. A near copy of a catalogue entry. It replaces ResultChanged,
//     ResultNoticeOnly and ResultUnidentified; t.Matches keeps what the
//     classifier found.
func (s *Scanner) identify(t *Text, b []byte) {
	t.SHA256 = sha256Hex(b)
	if !utf8.Valid(b) {
		b = bytes.ToValidUTF8(b, []byte(string(utf8.RuneError)))
	}
	text := string(b)
	ws := splitWords(text)
	if len(ws) == 0 {
		t.Result = ResultEmpty
		return
	}
	if m := s.catalog.lookup(t.SHA256, text, ws); m != nil {
		t.Result, t.Catalogue = ResultCatalogue, m
		t.clauses = findClauses(s.catalog.Entry(m.Key), text, ws, false)
		return
	}
	s.classify(t, newPage(text, ws))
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
	t := Text{File: "-", Role: RoleLicense, Size: int64(len(b))}
	s.identify(&t, b)
	return t
}

// classify finds the standard texts in p and sets t.Result, t.Matches and
// the additional words.
//
// The classifier only names the candidates: which corpus texts the file
// resembles, and on which lines. Its confidence allows changed words (0.99
// is one word of MIT, 15 of Apache-2.0) and it does not see every
// character, so it does not decide. compareStandard does, word for word.
func (s *Scanner) classify(t *Text, p *page) {
	matches := s.classifier.Match([]byte(p.text)).Matches
	sortMatches(matches)

	// free marks the words that say nothing about the terms, explained
	// those that a standard text accounts for.
	free := p.freeWords()
	explained := make([]bool, len(p.words))
	firstLicenseWord := len(p.words)
	names := map[string]bool{}
	var kept []*classifier.Match
	licenses, others, whole := 0, 0, true
	for _, m := range matches {
		kind := matchKinds[m.MatchType]
		if kind == "" {
			kind = strings.ToLower(m.MatchType)
		}
		tm := TextMatch{License: m.Name, Kind: kind, Variant: m.Variant, Confidence: m.Confidence, StartLine: m.StartLine, EndLine: m.EndLine}
		if kind == MatchCopyright {
			t.Matches = append(t.Matches, tm)
			continue
		}
		if repeats(kept, m) {
			continue
		}
		first, ok := compareStandard(p, m, explained, free)
		if first < 0 {
			continue // a better match explains these lines in full
		}
		kept = append(kept, m)
		tm.Type = licensetype.Of(m.Name)
		t.Matches = append(t.Matches, tm)
		whole = whole && ok
		if kind == MatchLicense {
			licenses++
			names[m.Name] = true
			firstLicenseWord = min(firstLicenseWord, first)
		} else {
			others++
		}
	}
	if licenses+others == 0 {
		t.Result = ResultUnidentified
		return
	}

	for i, ok := range titleWords(p, firstLicenseWord, names, explained, free) {
		free[i] = free[i] || ok
	}
	for l := 1; l <= p.lines(); l++ {
		n := 0
		for i := p.lineWord[l-1]; i < p.lineWord[l]; i++ {
			if !explained[i] && !free[i] {
				n++
			}
		}
		if n == 0 {
			continue
		}
		t.ExtraWords += n
		if len(t.Extra) < maxExtraQuotes {
			t.Extra = append(t.Extra, cutUTF8(strings.TrimSpace(p.lineText(l)), maxQuote))
		}
	}

	switch {
	case !whole || t.ExtraWords > 0:
		t.Result = ResultChanged
	case licenses == 0:
		// A notice or a supplement names a license; it is not its text.
		t.Result = ResultNoticeOnly
	default:
		t.Result = ResultStandard
	}
}

// sortMatches orders the classifier's matches: best first, then in order
// of appearance. The classifier fills them from a map, so every field
// takes part: equal matches must not change places from run to run.
func sortMatches(ms []*classifier.Match) {
	sort.Slice(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		switch {
		case a.Confidence != b.Confidence:
			return a.Confidence > b.Confidence
		case a.StartTokenIndex != b.StartTokenIndex:
			return a.StartTokenIndex < b.StartTokenIndex
		case a.EndTokenIndex != b.EndTokenIndex:
			return a.EndTokenIndex > b.EndTokenIndex
		case a.StartLine != b.StartLine:
			return a.StartLine < b.StartLine
		case a.MatchType != b.MatchType:
			return a.MatchType < b.MatchType
		case a.Name != b.Name:
			return a.Name < b.Name
		}
		return a.Variant < b.Variant
	})
}

// repeats reports whether m is another variant of a text already kept, on
// the same lines. The corpus holds several variants of some licenses, and
// the classifier may report two of them for one text.
func repeats(kept []*classifier.Match, m *classifier.Match) bool {
	for _, k := range kept {
		if k.MatchType == m.MatchType && k.Name == m.Name && k.StartLine <= m.EndLine && m.StartLine <= k.EndLine {
			return true
		}
	}
	return false
}
