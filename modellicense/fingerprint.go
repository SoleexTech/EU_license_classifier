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

// A fingerprint identifies a custom model license without holding its text.
// The custom licenses do not allow copying their text on its own, so the
// catalogue keeps only hashes:
//
//   - the SHA-256 of each published copy (an exact copy);
//   - the SHA-256 of its words (the same text in another layout): the text
//     cut into words, lower-cased, joined by single spaces;
//   - for a template, the SHA-256 of the fixed parts between the slots
//     that change from model to model, such as the model name;
//   - a short hash of each sentence, to find near copies.
//
// A word is a run of letters, decimal digits and combining marks, in lower
// case. Each Chinese or Japanese character is a word on its own, and so is
// each sign that can change what a clause says: a currency sign, a
// mathematical sign, another symbol, a number that is not a decimal digit
// (isSign). Punctuation and blank space are dropped, so line ends,
// wrapping, quotes and most Markdown do not change the words.
//
// ATTENTION: the signs are words so that "$50 million", "€50 million" and
// "<50 million" are three texts, and so that a clause written in circled
// letters is seen. The price: Markdown that is made of signs (a ">" quote,
// a "|" table, a "+" bullet) changes the words too. Such a copy is
// reported as similar to its entry, not as the same text.
//
// ATTENTION: Unicode counts "%", "§", "#" and "*" as punctuation, so they
// are dropped: "5%" and "5" are the same word.
//
// This file holds what a scan needs. fingerprint_build.go computes the
// fingerprints, for the catalogue generator.

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// sentenceHashLen is how many hex digits of a sentence's SHA-256 the
	// catalogue keeps (64 bits).
	sentenceHashLen = 16
	// minSentenceWords: a shorter piece ("1.", "(a)", a heading) is joined
	// to the sentence after it.
	minSentenceWords = 4
	// defaultSlotWords is the longest a slot value may be, in words, unless
	// the source says otherwise.
	defaultSlotWords = 8
	// maxSlotWords caps any slot; a list of download links can be long.
	maxSlotWords = 64
)

// word is a word of a text and where it is in the text.
type word struct {
	text       string
	start, end int // byte offsets
}

// isIdeograph reports whether r is a character that is a word on its own.
func isIdeograph(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

// isSign reports whether r is a sign that is a word on its own: a currency
// sign ($, €), a mathematical sign (<, =, +), another symbol (©, ®, a
// circled letter, an emoji) or a number that is not a decimal digit (½, ²,
// Ⅳ). The replacement character U+FFFD is such a symbol, so a byte that is
// not valid UTF-8 is a word too.
func isSign(r rune) bool {
	return unicode.In(r, unicode.Sc, unicode.Sm, unicode.So, unicode.No, unicode.Nl)
}

// isWordRune reports whether r is part of a run that makes a word: a
// letter, a decimal digit or a combining mark.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// splitWords cuts s into lower-case words.
//
// ATTENTION: every hash in catalog.json depends on splitWords,
// breaksSentence and sentences. Change them only together with a
// regenerated catalogue (go -C scripts/modellicense run .).
func splitWords(s string) []word {
	var ws []word
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case isIdeograph(r):
			ws = append(ws, word{string(unicode.ToLower(r)), i, i + n})
			i += n
		case isSign(r):
			// A run of one sign is one word, so a ruled line ("=====") is
			// the same word at any length.
			start := i
			for i < len(s) {
				next, n := utf8.DecodeRuneInString(s[i:])
				if next != r {
					break
				}
				i += n
			}
			ws = append(ws, word{string(unicode.ToLower(r)), start, i})
		case isWordRune(r):
			start := i
			b.Reset()
			for i < len(s) {
				r, n = utf8.DecodeRuneInString(s[i:])
				if !isWordRune(r) || isIdeograph(r) {
					break
				}
				b.WriteRune(unicode.ToLower(r))
				i += n
			}
			ws = append(ws, word{b.String(), start, i})
		default:
			i += n
		}
	}
	return ws
}

// joinWords joins ws[i:j] with single spaces.
func joinWords(ws []word, i, j int) string {
	var b strings.Builder
	for k := i; k < j; k++ {
		if k > i {
			b.WriteByte(' ')
		}
		b.WriteString(ws[k].text)
	}
	return b.String()
}

func hashWords(ws []word, i, j int) string {
	return sha256Hex([]byte(joinWords(ws, i, j)))
}

// span is a run of words, ws[first:last].
type span struct{ first, last int }

func isStop(r rune) bool {
	switch r {
	case '.', '!', '?', ';', ':':
		return true
	}
	return false
}

func isWideStop(r rune) bool {
	switch r {
	case '。', '！', '？', '；', '：':
		return true
	}
	return false
}

// breaksSentence reports whether the gap between two words ends a
// sentence: a stop followed by a space (closing quotes and markup may
// come between), a Chinese or Japanese stop, or a blank line.
func breaksSentence(gap string) bool {
	stop, newlines := false, 0
	for _, r := range gap {
		switch {
		case isWideStop(r):
			return true
		case r == '\n':
			newlines++
			if newlines >= 2 || stop {
				return true
			}
		case unicode.IsSpace(r):
			if stop {
				return true
			}
		case isStop(r):
			stop = true
			newlines = 0
		default:
			newlines = 0
		}
	}
	return false
}

// sentences cuts the words of s into sentences. A piece shorter than
// minSentenceWords is joined to the next one.
func sentences(s string, ws []word) []span {
	var out []span
	first := 0
	for i := range ws {
		end := i == len(ws)-1
		if !end && !breaksSentence(s[ws[i].end:ws[i+1].start]) {
			continue
		}
		if i+1-first >= minSentenceWords || end {
			out = append(out, span{first, i + 1})
			first = i + 1
		}
	}
	// A short last piece joins the sentence before it.
	if n := len(out); n >= 2 && out[n-1].last-out[n-1].first < minSentenceWords {
		out[n-2].last = out[n-1].last
		out = out[:n-1]
	}
	return out
}

func sentenceHash(ws []word, sp span) string {
	return hashWords(ws, sp.first, sp.last)[:sentenceHashLen]
}

// quote returns the text of a span as written in s, with blank space
// collapsed, cut to limit bytes.
func quote(s string, ws []word, sp span, limit int) string {
	if sp.first >= sp.last {
		return ""
	}
	q := strings.Join(strings.Fields(s[ws[sp.first].start:ws[sp.last-1].end]), " ")
	if len(q) > limit {
		q = cutUTF8(q, limit) + "…"
	}
	return q
}

// Template is a text with slots: parts that change from one model to the
// next by design, such as the model name a product must display. The
// fixed parts are kept as hashes of their words.
type Template struct {
	// Segments are the fixed parts, one more than the slots: the words
	// before the first slot, between slots, and after the last.
	Segments []Segment `json:"segments"`
	Slots    []Slot    `json:"slots"`
}

// Segment is a fixed part of a template.
type Segment struct {
	Words  int    `json:"words"`
	SHA256 string `json:"sha256"`
}

// Slot is a part of a template that may hold any words, up to MaxWords.
type Slot struct {
	Name     string `json:"name"`
	MaxWords int    `json:"max_words"`
}

// SlotValue is the value a slot has in one published copy of a template,
// as the source list gives it.
type SlotValue struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	MaxWords int    `json:"max_words,omitempty"`
}

// match matches the words against the template and returns the span of
// each slot.
//
// The first fixed part must start the text and the last must end it. Each
// slot ends at the first place, 0 to MaxWords words on, where the next
// fixed part fits; there is no going back. A slot may be empty. Every
// fixed word is under a SHA-256, so a wrong choice can only miss a match
// (the text is then "similar"), never make one.
//
// ATTENTION: a slot may hold any words, up to its MaxWords (at most
// maxSlotWords). A match proves the fixed words only. The report quotes
// the slot values, cut at maxQuote bytes; a person must read them.
func (t *Template) match(ws []word) ([]span, bool) {
	if len(t.Segments) != len(t.Slots)+1 {
		return nil, false
	}
	seg := t.Segments[0]
	if seg.Words > len(ws) || hashWords(ws, 0, seg.Words) != seg.SHA256 {
		return nil, false
	}
	pos := seg.Words
	slots := make([]span, len(t.Slots))
	for i, slot := range t.Slots {
		next := t.Segments[i+1]
		last := i == len(t.Slots)-1
		found := false
		for n := 0; n <= slot.MaxWords && pos+n+next.Words <= len(ws); n++ {
			if last && pos+n+next.Words != len(ws) {
				continue
			}
			if hashWords(ws, pos+n, pos+n+next.Words) == next.SHA256 {
				slots[i] = span{pos, pos + n}
				pos += n + next.Words
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	return slots, pos == len(ws)
}
