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

// This file computes fingerprints. Only the catalogue generator
// (scripts/modellicense) and the tests use it: a scan reads the
// fingerprints from catalog.json.

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// copyPrint is the fingerprint of one copy of a text.
type copyPrint struct {
	sha256           string
	normalizedSHA256 string
	// template is set when the copy has slot values.
	template *Template
	// sentences are the hashes of the copy's sentences, without those that
	// hold a slot, in order.
	sentences []string
}

// fingerprint computes the fingerprint of a copy of a text. Every place
// where a slot's value occurs becomes that slot.
func fingerprint(text []byte, slots []SlotValue) (*copyPrint, error) {
	if !utf8.Valid(text) {
		return nil, errors.New("the text is not valid UTF-8")
	}
	s := string(text)
	ws := splitWords(s)
	if len(ws) == 0 {
		return nil, errors.New("the text has no words")
	}
	p := &copyPrint{sha256: sha256Hex(text), normalizedSHA256: hashWords(ws, 0, len(ws))}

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
		limit := sv.MaxWords
		if limit == 0 {
			limit = defaultSlotWords
		}
		if limit < len(vw) || limit > maxSlotWords {
			return nil, fmt.Errorf("slot %s: max_words %d does not fit the value (%d words, at most %d)", sv.Name, limit, len(vw), maxSlotWords)
		}
		want := joinWords(vw, 0, len(vw))
		n := 0
		for i := 0; i+len(vw) <= len(ws); i++ {
			if joinWords(ws, i, i+len(vw)) == want && !taken(i, i+len(vw)) {
				places = append(places, place{span{i, i + len(vw)}, Slot{sv.Name, limit}})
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
		p.template = t
	}

	for _, sp := range sentences(s, ws) {
		holdsSlot := false
		for _, pl := range places {
			holdsSlot = holdsSlot || (pl.first < sp.last && sp.first < pl.last)
		}
		if !holdsSlot {
			p.sentences = append(p.sentences, sentenceHash(ws, sp))
		}
	}
	return p, nil
}

// SentenceHashes returns the sentence hashes of a text, as BuildEntry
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
	var first *copyPrint
	for i, text := range texts {
		p, err := fingerprint(text, e.Copies[i].Slots)
		if err != nil {
			return fmt.Errorf("entry %s, %s: %v", e.Key, e.Copies[i].URL, err)
		}
		e.Copies[i].SHA256, e.Copies[i].NormalizedSHA256 = p.sha256, p.normalizedSHA256
		if i == 0 {
			first = p
			continue
		}
		switch {
		case (p.template == nil) != (first.template == nil):
			return fmt.Errorf("entry %s: every copy or none must have slots", e.Key)
		case p.template == nil && p.normalizedSHA256 != first.normalizedSHA256:
			return fmt.Errorf("entry %s: %s has other words than %s; make it an entry of its own, or give the slots", e.Key, e.Copies[i].URL, e.Copies[0].URL)
		case p.template != nil:
			if diff := templateDiff(first.template, p.template); diff != "" {
				return fmt.Errorf("entry %s: %s and %s differ outside their slots (%s)", e.Key, e.Copies[i].URL, e.Copies[0].URL, diff)
			}
		}
	}
	e.Template = first.template
	e.Sentences, e.SharedSentences = nil, nil
	seen := map[string]bool{}
	for _, h := range first.sentences {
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

// templateDiff says where two templates first differ, or "" when they are
// the same.
func templateDiff(a, b *Template) string {
	names := func(t *Template) string {
		var n []string
		for _, s := range t.Slots {
			n = append(n, s.Name)
		}
		return strings.Join(n, ", ")
	}
	if len(a.Slots) != len(b.Slots) || len(a.Segments) != len(b.Segments) {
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
	return ""
}
