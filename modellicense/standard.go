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

// This file compares a file with a standard license text, word for word.

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/corpus"
	"github.com/SoleexTech/EU_license_classifier/licensetype"
)

const (
	// maxTitleWords is how many words a title before a license text may
	// have.
	maxTitleWords = 10
	// maxHolderWords is how many words a copyright line may hold after
	// "Copyright", "(c)" and the years, and how many words may stand where
	// the standard text has a placeholder. A holder's name is short.
	maxHolderWords = 10
	// maxDiffEdits is how many words may differ between a file and a
	// standard text before the comparison stops. Such a text is changed,
	// whatever its words are. It bounds the time and the memory of
	// alignWords.
	maxDiffEdits = 1000
)

// page is a text with its words and its lines. Lines are counted as the
// classifier counts them: from 1, ended by "\n".
type page struct {
	text  string
	words []word
	// lineByte[l-1] is where line l starts in text, and lineWord[l-1] the
	// index of the first word on line l or after it. Both have one more
	// entry, for the end of the text.
	lineByte []int
	lineWord []int
}

func newPage(text string, ws []word) *page {
	p := &page{text: text, words: ws}
	i := 0
	for pos := 0; ; {
		p.lineByte = append(p.lineByte, pos)
		p.lineWord = append(p.lineWord, i)
		nl := strings.IndexByte(text[pos:], '\n')
		if nl < 0 {
			break
		}
		pos += nl + 1
		for i < len(ws) && ws[i].start < pos {
			i++
		}
	}
	p.lineByte = append(p.lineByte, len(text))
	p.lineWord = append(p.lineWord, len(ws))
	return p
}

func (p *page) lines() int { return len(p.lineWord) - 1 }

// lineText returns line l, without its line end.
func (p *page) lineText(l int) string {
	return strings.TrimRight(p.text[p.lineByte[l-1]:p.lineByte[l]], "\r\n")
}

// freeWords marks the words that say nothing about the terms of a license.
// In a file they never count as additional text; in a standard text they
// may be missing from a file.
//
//   - Every word of a copyright line (copyrightLine).
//   - "All rights reserved" on a line of its own.
//   - A ruled line: one sign repeated, such as "=====".
//   - The number of a list item (listMarker).
func (p *page) freeWords() []bool {
	free := make([]bool, len(p.words))
	for l := 1; l <= p.lines(); l++ {
		sp := span{p.lineWord[l-1], p.lineWord[l]}
		if sp.first == sp.last {
			continue
		}
		w := p.words[sp.first]
		ruled := sp.last-sp.first == 1 && isSignWord(w) && utf8.RuneCountInString(p.text[w.start:w.end]) >= 3
		if ruled || p.copyrightLine(l, sp) || joinWords(p.words, sp.first, sp.last) == allRightsReserved {
			for i := sp.first; i < sp.last; i++ {
				free[i] = true
			}
			continue
		}
		free[sp.first] = p.listMarker(sp.first)
	}
	return free
}

const allRightsReserved = "all rights reserved"

func isSignWord(w word) bool {
	r, _ := utf8.DecodeRuneInString(w.text)
	return isSign(r)
}

// copyrightStart matches the start of a line that states a copyright:
// "Copyright (c)", "Copyright ©", "Copyright" and a year or a placeholder
// for one, "©", or "(c) Copyright" with a year. A few characters of markup
// may come first.
//
// ATTENTION: "Copyright" alone is not enough, and neither is "(c)". Lines
// of license text start that way too: "Copyright Holder means ...", "(c)
// You may not ...".
var copyrightStart = regexp.MustCompile(`(?i)^\s*[^\pL\pN\s©(]{0,5}\s*(copyright\s*(\(c\)|©)|copyright\s+[\[<]?(\d{4}|years?\b|yyyy\b|xxxx\b)|©|\(c\)\s*copyright\s.*\d{4})`)

// termWords are words that state terms of use. The name of a copyright
// holder has none of them.
var termWords = map[string]bool{
	"use": true, "used": true, "uses": true, "using": true, "only": true,
	"commercial": true, "commercially": true, "noncommercial": true,
	"purpose": true, "purposes": true, "license": true, "licence": true,
	"licensed": true, "licenced": true, "under": true, "terms": true,
	"conditions": true, "subject": true, "provided": true, "permission": true,
	"permitted": true, "prohibited": true, "allowed": true, "restricted": true,
	"not": true, "no": true, "without": true, "except": true, "unless": true,
	"must": true, "shall": true,
	// Words of the usual restrictions of a model license, so that
	// "Copyright 2026 Example Lab, academic research exclusively" is
	// additional text. A holder's name with one of them, such as a
	// "Research Institute", then needs review too: that errs the safe way.
	"research": true, "academic": true, "exclusively": true, "solely": true,
	"evaluation": true, "personal": true, "internal": true,
	"educational": true, "you": true, "consent": true, "agreement": true,
	"restriction": true, "restrictions": true,
}

// holderName reports whether the words sp of ws may be the name of a
// copyright holder: at most maxHolderWords words, none of them a word of
// termWords.
//
// ATTENTION: this is a guess. A name cannot be checked, and a restriction
// in words that termWords does not hold passes for one. It keeps out the
// usual ones: "Copyright 2026 Example Lab. For research use only." is
// additional text.
func holderName(ws []word, sp span) bool {
	if sp.last-sp.first > maxHolderWords {
		return false
	}
	for _, w := range ws[sp.first:sp.last] {
		if termWords[w.text] {
			return false
		}
	}
	return true
}

// copyrightLine reports whether line l, whose words are sp, only states a
// copyright: "Copyright", "(c)" or "©", the years and the holder's name
// (holderName), with or without "All rights reserved". A line may state
// more than one ("Copyright (C) 2000-2008 Example Org Copyright (C) 2004
// Example Person", as SPDX writes MIT-advertising): each statement starts
// with "Copyright" and "(c)", "©" or a year, and each one is checked.
func (p *page) copyrightLine(l int, sp span) bool {
	if !copyrightStart.MatchString(p.lineText(l)) {
		return false
	}
	first := sp.first
	for i := sp.first + 1; i+1 < sp.last; i++ {
		if p.words[i].text == "copyright" && p.copyrightMark(i+1) {
			if !p.copyrightStatement(span{first, i}) {
				return false
			}
			first = i
		}
	}
	return p.copyrightStatement(span{first, sp.last})
}

// copyrightMark reports whether word i is "(c)", "©" or a year.
func (p *page) copyrightMark(i int) bool {
	w := p.words[i]
	bracketed := w.start > 0 && p.text[w.start-1] == '(' && w.end < len(p.text) && p.text[w.end] == ')'
	return w.text == "©" || w.text == "c" && bracketed || strings.Trim(w.text, "0123456789") == ""
}

// copyrightStatement reports whether the words sp state one copyright:
// "Copyright", "(c)" or "©" and the years, then the holder's name.
func (p *page) copyrightStatement(sp span) bool {
	ws := p.words
	i := sp.first
	for ; i < sp.last; i++ {
		if ws[i].text != "copyright" && !p.copyrightMark(i) {
			break
		}
	}
	last := sp.last
	if last-i >= 3 && joinWords(ws, last-3, last) == allRightsReserved {
		last -= 3
	}
	return holderName(ws, span{i, last})
}

// listMarker reports whether word i numbers a list item: the first word of
// its line, a number, a letter or a roman numeral, closed by "." or ")" and
// followed by blank space. The classifier drops these too, so "1." and
// "a)" do not count as a difference. "1.5 million" does not start with a
// list number.
func (p *page) listMarker(i int) bool {
	w := p.words[i]
	rest := p.text[w.end:]
	if len(rest) == 0 || (rest[0] != '.' && rest[0] != ')') {
		return false
	}
	if len(rest) > 1 && !strings.ContainsRune(" \t\r\n", rune(rest[1])) {
		return false
	}
	switch {
	case len(w.text) > 4:
		return false
	case strings.Trim(w.text, "0123456789") == "":
		return true
	case strings.Trim(w.text, "ivx") == "":
		return true
	}
	return len(w.text) == 1 && w.text[0] >= 'a' && w.text[0] <= 'z'
}

// placeholderRE matches a placeholder of a license text, with the article
// before it: "[yyyy]", "<year>", "the <ORGANIZATION>", "[name of copyright
// owner]". placeholders checks the words inside.
var placeholderRE = regexp.MustCompile(`(?i)(?:\b(?:the|an?)\s+)?[\[<]([a-z ]{1,40})[\]>]`)

// placeholderWords are the words a placeholder for a year or a name is
// made of. Other bracketed words are part of the text: "<program>", "[These
// files]".
var placeholderWords = map[string]bool{
	"year": true, "years": true, "yyyy": true, "xxxx": true,
	"name": true, "fullname": true, "of": true, "the": true, "copyright": true,
	"owner": true, "owners": true, "holder": true, "holders": true,
	"author": true, "authors": true, "licensor": true,
	"organization": true, "organisation": true, "institution": true,
}

// placeholders marks the words of the placeholders of a standard text,
// where a file has a year or a name.
func (p *page) placeholders() []bool {
	slot := make([]bool, len(p.words))
	i := 0
	for _, m := range placeholderRE.FindAllStringSubmatchIndex(p.text, -1) {
		inside := strings.Fields(strings.ToLower(p.text[m[2]:m[3]]))
		ok := len(inside) > 0
		for _, w := range inside {
			ok = ok && placeholderWords[w]
		}
		for ; i < len(p.words) && p.words[i].start < m[1]; i++ {
			slot[i] = ok && p.words[i].start >= m[0]
		}
	}
	return slot
}

// titleWords marks the words of a title: the words before the first
// license text, when every one of them is a word of the name or the
// identifier of a license found ("The MIT License", "BSD 3-Clause
// License") and they are at most maxTitleWords. Any other word there makes
// all of them additional text: "Modified MIT License" is not a title.
func titleWords(p *page, firstLicenseWord int, licenses map[string]bool, explained, free []bool) []bool {
	title := make([]bool, len(p.words))
	if firstLicenseWord >= len(p.words) {
		return title
	}
	known := map[string]bool{"the": true, "license": true, "licence": true}
	for id := range licenses {
		name := id
		if l, ok := licensetype.Lookup(id); ok {
			name += " " + l.Name
		}
		for _, w := range splitWords(name) {
			known[w.text] = true
		}
	}
	n := 0
	for i := 0; i < firstLicenseWord; i++ {
		if explained[i] || free[i] {
			continue
		}
		if n++; n > maxTitleWords || !known[p.words[i].text] {
			return make([]bool, len(p.words))
		}
		title[i] = true
	}
	return title
}

// compareStandard compares the lines of the file that the match m covers
// with the corpus text m names, word for word. It marks in explained the
// words of the file that the corpus text accounts for, and returns the
// first of them and whether the whole corpus text is there.
//
// Words are those of splitWords, which keeps what the classifier drops:
// digits inside words, signs such as $ and <, circled letters. These are
// the only differences that are forgiven, because none of them can hold a
// term of use:
//
//   - a placeholder of the corpus text ("[yyyy]", "<copyright holder>")
//     replaced by a year or a name (holderName);
//   - on either side, the words that free marks for the file and
//     page.freeWords for the corpus text: a copyright line, "All rights
//     reserved", a ruled line, the number of a list item.
//
// Every other word of the corpus text must be in the file, in order. Every
// other word of the file stays unexplained and counts as additional text.
//
// The classifier may name a second text for lines that a better match
// already explains in full, such as 0BSD for the ISC license. When m is
// not wholly there and has no word of the file left to explain, first is
// -1: the file does not hold that text.
func compareStandard(p *page, m *classifier.Match, explained, free []bool) (first int, whole bool) {
	b, err := corpus.ReadLicenseFile(path.Join(m.MatchType, m.Name, m.Variant))
	firstLine, lastLine := max(m.StartLine, 1), min(m.EndLine, p.lines())
	if err != nil || firstLine > lastLine {
		return len(p.words), false
	}
	text := strings.ToValidUTF8(string(b), string(utf8.RuneError))
	known := newPage(text, splitWords(text))
	optional, slot := known.freeWords(), known.placeholders()

	from := p.lineWord[firstLine-1]
	got := p.words[from:p.lineWord[lastLine]]
	unexplained := false
	for j := range got {
		unexplained = unexplained || !(explained[from+j] || free[from+j])
	}
	pair, ok := alignWords(known.words, got, maxDiffEdits)
	if !ok {
		// Too different to compare. The text is changed; its words are not
		// counted one by one.
		for j := range got {
			explained[from+j] = true
		}
	}
	first, whole = len(p.words), ok
	for i, j := 0, 0; ok && (i < len(pair) || j < len(got)); {
		if i < len(pair) && pair[i] == j {
			explained[from+j] = true
			first = min(first, from+j)
			i, j = i+1, j+1
			continue
		}
		// A difference: the corpus words [i, i1) stand where the file has
		// the words [j, j1).
		i1, j1 := i, len(got)
		for i1 < len(pair) && pair[i1] < 0 {
			i1++
		}
		if i1 < len(pair) {
			j1 = pair[i1]
		}
		missing, filled := false, false
		for k := i; k < i1; k++ {
			missing = missing || !(optional[k] || slot[k])
			filled = filled || slot[k]
		}
		whole = whole && !missing
		if filled && !missing && holderName(got, span{j, j1}) {
			for k := j; k < j1; k++ {
				explained[from+k] = true
			}
		}
		i, j = i1, j1
	}
	if !whole && !unexplained {
		return -1, false
	}
	return first, whole
}

// alignWords finds a longest common subsequence of a and b. For each word
// of a it returns the index of the word of b it is paired with, or -1. It
// gives up when more than maxEdits words would be left unpaired.
//
// This is Myers' algorithm ("An O(ND) Difference Algorithm and Its
// Variations", 1986). It takes time and memory in proportion to the
// number of differences, which is small for a copy of a standard text.
func alignWords(a, b []word, maxEdits int) ([]int, bool) {
	pair := make([]int, len(a))
	for i := range pair {
		pair[i] = -1
	}
	// The common start and end need no search.
	lo := 0
	for lo < len(a) && lo < len(b) && a[lo].text == b[lo].text {
		pair[lo] = lo
		lo++
	}
	endA, endB := len(a), len(b)
	for endA > lo && endB > lo && a[endA-1].text == b[endB-1].text {
		endA, endB = endA-1, endB-1
		pair[endA] = endB
	}
	a, b = a[lo:endA], b[lo:endB]
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return pair, n+m <= maxEdits
	}

	// v[limit+k] is the furthest x reached on diagonal k (x - y = k) with
	// the edits made so far. before[d] is v as it was before round d.
	limit := min(n+m, maxEdits)
	v := make([]int, 2*limit+2)
	var before [][]int
	for d := 0; d <= limit; d++ {
		before = append(before, append([]int(nil), v[limit-d:limit+d+2]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[limit+k-1] < v[limit+k+1]) {
				x = v[limit+k+1] // a word of b is left unpaired
			} else {
				x = v[limit+k-1] + 1 // a word of a is left unpaired
			}
			y := x - k
			for x < n && y < m && a[x].text == b[y].text {
				x, y = x+1, y+1
			}
			v[limit+k] = x
			if x < n || y < m {
				continue
			}
			// The end is reached: walk back through the rounds.
			for ; d > 0; d-- {
				// prev[d+j] is the x reached on diagonal j before round d.
				prev := before[d]
				k := x - y
				if k == -d || (k != d && prev[d+k-1] < prev[d+k+1]) {
					k++
				} else {
					k--
				}
				px := prev[d+k]
				py := px - k
				for x > px && y > py {
					x, y = x-1, y-1
					pair[lo+x] = lo + y
				}
				x, y = px, py
			}
			for x > 0 && y > 0 {
				x, y = x-1, y-1
				pair[lo+x] = lo + y
			}
			return pair, true
		}
	}
	return pair, false
}
