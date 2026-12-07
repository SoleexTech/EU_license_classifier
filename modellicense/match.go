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

import "sort"

// How a text matched a catalogue entry.
const (
	// HowExact: the file is a published copy, byte for byte.
	HowExact = "exact"
	// HowSameText: the file has the same words as a published copy, in
	// another layout (line ends, wrapping, Markdown, quotes).
	HowSameText = "same-text"
	// HowTemplate: the file has the fixed words of a template, and only
	// the slots (such as a model name) differ.
	HowTemplate = "template"
)

const (
	// minSimilar is the share of an entry's own sentences (those in no
	// SPDX text) a file must hold to be reported as similar to it.
	//
	// 0.5 is a choice, not a measured value. The catalogue generator
	// (scripts/modellicense) tests it on every run: a copy of each entry
	// with one word changed, one sentence left out or one sentence added
	// must come out as similar to the entry, when the entry has four own
	// sentences or more. A lower value only adds "similar" results, which
	// need review anyway.
	minSimilar = 0.5
	// maxSimilar is how many similar entries a text lists.
	maxSimilar = 3
	// maxDiffQuotes is how many differing sentences the report quotes.
	maxDiffQuotes = 3
	// maxQuote is the longest quote, in bytes.
	maxQuote = 200
)

// CatalogueMatch says which catalogue entry a text is.
type CatalogueMatch struct {
	Key     string `json:"key"`
	License string `json:"license"`
	Title   string `json:"title"`
	Version string `json:"version,omitempty"`
	Role    string `json:"role"`
	// How is HowExact, HowSameText or HowTemplate.
	How string `json:"how"`
	// Slots are the slot values found in the file, for a template.
	Slots []SlotValue `json:"slots,omitempty"`
}

// SimilarMatch is a catalogue entry a text resembles but is not.
type SimilarMatch struct {
	Key     string `json:"key"`
	License string `json:"license"`
	Title   string `json:"title"`
	Version string `json:"version,omitempty"`
	// Sentences is the number of sentences of the entry, Matched how many
	// of them the file holds.
	Sentences int `json:"sentences"`
	Matched   int `json:"matched"`
}

// lookup finds the entry a text is: an exact copy, the same words, or a
// template with its slots filled in.
func (c *Catalog) lookup(sum, s string, ws []word) *CatalogueMatch {
	found := func(e *Entry, how string) *CatalogueMatch {
		return &CatalogueMatch{Key: e.Key, License: e.License, Title: e.Title, Version: e.Version, Role: e.Role, How: how}
	}
	if e := c.bySHA256[sum]; e != nil {
		return found(e, HowExact)
	}
	if len(ws) == 0 {
		return nil
	}
	if e := c.byNormalized[hashWords(ws, 0, len(ws))]; e != nil {
		return found(e, HowSameText)
	}
	for _, e := range c.templates {
		spans, ok := e.Template.match(ws)
		if !ok {
			continue
		}
		m := found(e, HowTemplate)
		seen := map[SlotValue]bool{}
		for i, sp := range spans {
			v := SlotValue{Name: e.Template.Slots[i].Name, Value: quote(s, ws, sp, maxQuote)}
			if !seen[v] {
				seen[v] = true
				m.Slots = append(m.Slots, v)
			}
		}
		return m
	}
	return nil
}

// similar lists the entries whose own sentences the text mostly holds,
// best first, and quotes the sentences of the text that none of them has.
func (c *Catalog) similar(s string, ws []word) ([]SimilarMatch, int, []string) {
	spans := sentences(s, ws)
	hashes := make([]string, len(spans))
	in := make(map[string]bool, len(spans))
	for i, sp := range spans {
		hashes[i] = sentenceHash(ws, sp)
		in[hashes[i]] = true
	}
	type candidate struct {
		e     *Entry
		share float64
		match SimilarMatch
	}
	var cands []candidate
	for i := range c.Entries {
		e := &c.Entries[i]
		if len(e.Sentences) == 0 {
			continue
		}
		own := 0
		for _, h := range e.Sentences {
			if in[h] {
				own++
			}
		}
		share := float64(own) / float64(len(e.Sentences))
		if share < minSimilar {
			continue
		}
		shared := 0
		for _, h := range e.SharedSentences {
			if in[h] {
				shared++
			}
		}
		cands = append(cands, candidate{e: e, share: share, match: SimilarMatch{
			Key: e.Key, License: e.License, Title: e.Title, Version: e.Version,
			Sentences: len(e.Sentences) + len(e.SharedSentences), Matched: own + shared,
		}})
	}
	if len(cands) == 0 {
		return nil, 0, nil
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].share != cands[j].share {
			return cands[i].share > cands[j].share
		}
		if cands[i].match.Matched != cands[j].match.Matched {
			return cands[i].match.Matched > cands[j].match.Matched
		}
		return cands[i].e.Key < cands[j].e.Key
	})
	if len(cands) > maxSimilar {
		cands = cands[:maxSimilar]
	}
	known := map[string]bool{}
	var out []SimilarMatch
	for _, cd := range cands {
		out = append(out, cd.match)
		for _, h := range cd.e.Sentences {
			known[h] = true
		}
		for _, h := range cd.e.SharedSentences {
			known[h] = true
		}
	}
	differ := 0
	var quotes []string
	seen := map[string]bool{}
	for i, sp := range spans {
		if known[hashes[i]] || seen[hashes[i]] {
			continue
		}
		seen[hashes[i]] = true
		differ++
		if len(quotes) < maxDiffQuotes {
			quotes = append(quotes, quote(s, ws, sp, maxQuote))
		}
	}
	return out, differ, quotes
}
