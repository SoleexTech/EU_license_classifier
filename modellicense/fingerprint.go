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
// A word is a run of letters and digits; each Chinese or Japanese
// character is a word on its own. Punctuation, markup and blank space are
// dropped, so line ends, wrapping, Markdown and curly quotes do not change
// the words.

import (
	"errors"
	"fmt"
	"sort"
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

func isWordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r))
}

// splitWords cuts s into lower-case words.
func splitWords(s string) []word {
	var ws []word
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case isIdeograph(r):
			ws = append(ws, word{string(unicode.ToLower(r)), i, i + n})
			i += n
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
// collapsed, cut to max bytes.
func quote(s string, ws []word, sp span, max int) string {
	if sp.first >= sp.last {
		return ""
	}
	q := strings.Join(strings.Fields(s[ws[sp.first].start:ws[sp.last-1].end]), " ")
	if len(q) > max {
		q = cutUTF8(q, max) + "…"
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

// Print is the fingerprint of one copy of a text.
type Print struct {
	SHA256           string
	NormalizedSHA256 string
	// Template is set when the copy has slot values.
	Template *Template
	// Sentences are the hashes of the copy's sentences, without those that
	// hold a slot, in order.
	Sentences []string
}

// Fingerprint computes the fingerprint of a copy of a text. Every place
// where a slot's value occurs becomes that slot.
func Fingerprint(text []byte, slots []SlotValue) (*Print, error) {
	if !utf8.Valid(text) {
		return nil, errors.New("the text is not valid UTF-8")
	}
	s := string(text)
	ws := splitWords(s)
	if len(ws) == 0 {
		return nil, errors.New("the text has no words")
	}
	p := &Print{SHA256: sha256Hex(text), NormalizedSHA256: hashWords(ws, 0, len(ws))}

	type place struct {
		span
		slot Slot
	}
	// Longer values first: a value inside a longer one's place (a model
	// name inside a link) is part of that place.
	order := make([]SlotValue, len(slots))
	copy(order, slots)
	sort.SliceStable(order, func(i, j int) bool {
		return len(splitWords(order[i].Value)) > len(splitWords(order[j].Value))
	})
	var places []place
	taken := func(first, last int) bool {
		for _, pl := range places {
			if pl.first < last && first < pl.last {
				return true
			}
		}
		return false
	}
	for _, sv := range order {
		vw := splitWords(sv.Value)
		if len(vw) == 0 {
			return nil, fmt.Errorf("slot %s: the value has no words", sv.Name)
		}
		max := sv.MaxWords
		if max == 0 {
			max = defaultSlotWords
		}
		if max < len(vw) || max > maxSlotWords {
			return nil, fmt.Errorf("slot %s: max_words %d does not fit the value (%d words, at most %d)", sv.Name, max, len(vw), maxSlotWords)
		}
		want := joinWords(vw, 0, len(vw))
		n := 0
		for i := 0; i+len(vw) <= len(ws); i++ {
			if joinWords(ws, i, i+len(vw)) == want && !taken(i, i+len(vw)) {
				places = append(places, place{span{i, i + len(vw)}, Slot{sv.Name, max}})
				i += len(vw) - 1
				n++
			}
		}
		if n == 0 {
			return nil, fmt.Errorf("slot %s: %q is not in the text, outside the other slots", sv.Name, sv.Value)
		}
	}
	sort.Slice(places, func(i, j int) bool { return places[i].first < places[j].first })
	if len(places) > 0 {
		t := &Template{}
		pos := 0
		for i, pl := range places {
			if i > 0 && pl.first == pos {
				return nil, fmt.Errorf("slots %s and %s have no words between them", places[i-1].slot.Name, pl.slot.Name)
			}
			t.Segments = append(t.Segments, Segment{pl.first - pos, hashWords(ws, pos, pl.first)})
			t.Slots = append(t.Slots, pl.slot)
			pos = pl.last
		}
		t.Segments = append(t.Segments, Segment{len(ws) - pos, hashWords(ws, pos, len(ws))})
		p.Template = t
	}

	for _, sp := range sentences(s, ws) {
		holdsSlot := false
		for _, pl := range places {
			holdsSlot = holdsSlot || (pl.first < sp.last && sp.first < pl.last)
		}
		if !holdsSlot {
			p.Sentences = append(p.Sentences, sentenceHash(ws, sp))
		}
	}
	return p, nil
}

// SentenceHashes returns the sentence hashes of a text, as Fingerprint
// computes them; the generator uses it to find the sentences a custom
// license shares with the SPDX texts.
func SentenceHashes(text []byte) []string {
	s := string(text)
	ws := splitWords(s)
	var out []string
	for _, sp := range sentences(s, ws) {
		out = append(out, sentenceHash(ws, sp))
	}
	return out
}

// BuildEntry computes the fingerprint of an entry from the texts of its
// copies, given in the order of e.Copies (whose URL and Slots are set). A
// sentence whose hash is in shared, the sentences of the SPDX texts, goes
// to SharedSentences. Copies of a text without slots must have the same
// words; copies of a template must have the same fixed parts.
func BuildEntry(e *Entry, texts [][]byte, shared map[string]bool) error {
	if len(texts) == 0 || len(texts) != len(e.Copies) {
		return fmt.Errorf("entry %s: %d texts for %d copies", e.Key, len(texts), len(e.Copies))
	}
	var first *Print
	for i, text := range texts {
		p, err := Fingerprint(text, e.Copies[i].Slots)
		if err != nil {
			return fmt.Errorf("entry %s, %s: %v", e.Key, e.Copies[i].URL, err)
		}
		e.Copies[i].SHA256, e.Copies[i].NormalizedSHA256 = p.SHA256, p.NormalizedSHA256
		if i == 0 {
			first = p
			continue
		}
		switch {
		case (p.Template == nil) != (first.Template == nil):
			return fmt.Errorf("entry %s: every copy or none must have slots", e.Key)
		case p.Template == nil && p.NormalizedSHA256 != first.NormalizedSHA256:
			return fmt.Errorf("entry %s: %s has other words than %s; make it an entry of its own, or give the slots", e.Key, e.Copies[i].URL, e.Copies[0].URL)
		case p.Template != nil && !sameTemplate(p.Template, first.Template):
			return fmt.Errorf("entry %s: %s and %s differ outside their slots (%s)", e.Key, e.Copies[i].URL, e.Copies[0].URL, templateDiff(first.Template, p.Template))
		}
	}
	e.Template = first.Template
	e.Sentences, e.SharedSentences = nil, nil
	seen := map[string]bool{}
	for _, h := range first.Sentences {
		if seen[h] {
			continue
		}
		seen[h] = true
		if shared[h] {
			e.SharedSentences = append(e.SharedSentences, h)
		} else {
			e.Sentences = append(e.Sentences, h)
		}
	}
	sort.Strings(e.Sentences)
	sort.Strings(e.SharedSentences)
	if e.Sentences == nil {
		e.Sentences = []string{}
	}
	if e.Embed == "" {
		e.Embed = "fingerprint"
	}
	return nil
}

// templateDiff says where two templates first differ.
func templateDiff(a, b *Template) string {
	names := func(t *Template) string {
		var n []string
		for _, s := range t.Slots {
			n = append(n, s.Name)
		}
		return strings.Join(n, ", ")
	}
	if len(a.Slots) != len(b.Slots) {
		return fmt.Sprintf("slots %s and %s", names(a), names(b))
	}
	words := 0
	for i := range a.Segments {
		if a.Segments[i] != b.Segments[i] {
			where := "before the first slot"
			if i > 0 {
				where = "after slot " + a.Slots[i-1].Name
			}
			return fmt.Sprintf("the fixed words %s, from word %d, differ: %d and %d words", where, words, a.Segments[i].Words, b.Segments[i].Words)
		}
		words += a.Segments[i].Words
		if i < len(a.Slots) && a.Slots[i] != b.Slots[i] {
			return fmt.Sprintf("slot %d is %+v and %+v", i+1, a.Slots[i], b.Slots[i])
		}
	}
	return "no difference"
}

func sameTemplate(a, b *Template) bool {
	if len(a.Segments) != len(b.Segments) || len(a.Slots) != len(b.Slots) {
		return false
	}
	for i := range a.Segments {
		if a.Segments[i] != b.Segments[i] {
			return false
		}
	}
	for i := range a.Slots {
		if a.Slots[i] != b.Slots[i] {
			return false
		}
	}
	return true
}
