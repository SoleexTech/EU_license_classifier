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

import "strings"

// This file finds the clause of a condition in a license file, by the
// condition's anchor, and quotes it.

// maxClause is the longest clause quote, in bytes.
const maxClause = 400

// clause is the sentence of a license file that sets a condition.
type clause struct {
	quote string
	// changed is true when the file is only similar to the entry and the
	// sentence is not one of the entry's: the clause may say something
	// else, such as another threshold.
	changed bool
}

// findClauses finds, in a text, the sentence that holds the anchor of each
// condition of an entry, and quotes it. A condition whose anchor is not in
// the text has no clause. For a text that is only similar to the entry,
// each sentence is checked against the entry's sentences.
func findClauses(e *Entry, s string, ws []word, similar bool) map[int]clause {
	if e == nil || len(e.Conditions) == 0 || len(ws) == 0 {
		return nil
	}
	var known map[string]bool
	if similar {
		known = map[string]bool{}
		for _, h := range e.Sentences {
			known[h] = true
		}
		for _, h := range e.SharedSentences {
			known[h] = true
		}
	}
	spans := sentences(s, ws)
	out := map[int]clause{}
	for i, c := range e.Conditions {
		at, n := findAnchor(ws, c.Anchor)
		if at < 0 {
			continue
		}
		for _, sp := range spans {
			if sp.first <= at && at < sp.last {
				out[i] = clause{
					quote:   clauseQuote(s, ws, sp, at, n),
					changed: similar && !known[sentenceHash(ws, sp)],
				}
				break
			}
		}
	}
	return out
}

// anchorAt returns the first place, at or after from, where the words of
// an anchor are in ws; -1 if there is none.
func anchorAt(ws []word, anchor []string, from int) int {
	for i := from; len(anchor) > 0 && i+len(anchor) <= len(ws); i++ {
		match := true
		for j, w := range anchor {
			if ws[i+j].text != w {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// findAnchor returns where the anchor's words first are in ws, and how
// many words it has; -1 if they are not there.
func findAnchor(ws []word, anchor string) (int, int) {
	aw := strings.Fields(anchor)
	if at := anchorAt(ws, aw, 0); at >= 0 {
		return at, len(aw)
	}
	return -1, 0
}

// CountAnchor says how many times the anchor's words are in a text, and
// whether the first stays inside one sentence. The generator uses it to
// check each anchor against each published copy.
func CountAnchor(text []byte, anchor string) (n int, inSentence bool) {
	s := string(text)
	ws := splitWords(s)
	aw := strings.Fields(anchor)
	first := -1
	for at := anchorAt(ws, aw, 0); at >= 0; at = anchorAt(ws, aw, at+1) {
		n++
		if first < 0 {
			first = at
		}
	}
	if first < 0 {
		return 0, false
	}
	for _, sp := range sentences(s, ws) {
		if sp.first <= first && first < sp.last {
			return n, first+len(aw) <= sp.last
		}
	}
	return n, false
}

// clauseQuote quotes a sentence as written, with blank space collapsed.
// A sentence longer than maxClause is cut around the anchor, with "…" where
// words are left out.
func clauseQuote(s string, ws []word, sp span, at, n int) string {
	text := func(i, j int) string {
		return strings.Join(strings.Fields(s[ws[i].start:ws[j-1].end]), " ")
	}
	if q := text(sp.first, sp.last); len(q) <= maxClause {
		return q
	}
	first, last := at, min(at+n, sp.last)
	for {
		grown := false
		if first > sp.first && len(text(first-1, last)) <= maxClause {
			first--
			grown = true
		}
		if last < sp.last && len(text(first, last+1)) <= maxClause {
			last++
			grown = true
		}
		if !grown {
			break
		}
	}
	q := text(first, last)
	if first > sp.first {
		q = "…" + q
	}
	if last < sp.last {
		q += "…"
	}
	return q
}
