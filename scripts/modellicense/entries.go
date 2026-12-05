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

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

// defaultBasis is why the catalogue holds only a fingerprint of a custom
// license.
const defaultBasis = "the publisher grants no right to copy this text on its own, so the catalogue holds hashes, not the text"

// minScanCodeShare is how much of its words, in runs of shingleWords, a
// text must share with the ScanCode LicenseDB text of its key, both ways.
const (
	minScanCodeShare = 0.95
	shingleWords     = 5
)

// sourceEntry is an entry of sources.json.
type sourceEntry struct {
	Key string `json:"key"`
	// ScanCode is the ScanCode LicenseDB key of the same terms; the
	// license is then LicenseRef-scancode-<key>. Otherwise License names
	// it.
	ScanCode  string   `json:"scancode,omitempty"`
	License   string   `json:"license,omitempty"`
	Title     string   `json:"title"`
	Version   string   `json:"version,omitempty"`
	Publisher string   `json:"publisher"`
	Role      string   `json:"role"`
	HubLabels []string `json:"hub_labels,omitempty"`
	// LicenseNames are the license_name values published model cards use
	// for this text.
	LicenseNames []string     `json:"license_names,omitempty"`
	Models       []string     `json:"models,omitempty"`
	Companions   []string     `json:"companions,omitempty"`
	Basis        string       `json:"basis,omitempty"`
	Copies       []sourceCopy `json:"copies"`
}

type sourceCopy struct {
	URL    string                   `json:"url"`
	SHA256 string                   `json:"sha256"`
	Slots  []modellicense.SlotValue `json:"slots,omitempty"`
}

type scanCodeSource struct {
	Title string `json:"title"`
	// URL has {key} where the key goes, and is pinned to a commit.
	URL     string `json:"url"`
	License string `json:"license"`
}

var licenseRefRE = regexp.MustCompile(`^LicenseRef-[A-Za-z0-9.-]+$`)

// buildEntries downloads every copy and computes the entries.
func buildEntries(src []sourceEntry, sc scanCodeSource, corpusDir string) ([]modellicense.Entry, map[string][][]byte, error) {
	shared, err := spdxSentences(corpusDir)
	if err != nil {
		return nil, nil, err
	}
	allTexts := map[string][][]byte{}
	var entries []modellicense.Entry
	keys := map[string]bool{}
	for _, s := range src {
		if s.Key == "" || keys[s.Key] {
			return nil, nil, fmt.Errorf("entry %q: no key, or listed twice", s.Key)
		}
		keys[s.Key] = true
		e := modellicense.Entry{
			Key: s.Key, Title: s.Title, Version: s.Version, Publisher: s.Publisher, Role: s.Role,
			HubLabels: s.HubLabels, LicenseNames: s.LicenseNames, Models: s.Models, Companions: s.Companions,
			Embed: "fingerprint", Basis: s.Basis,
		}
		if e.Basis == "" {
			e.Basis = defaultBasis
		}
		switch {
		case s.ScanCode != "" && s.License != "":
			return nil, nil, fmt.Errorf("entry %s: give scancode or license, not both", s.Key)
		case s.ScanCode != "":
			e.License = "LicenseRef-scancode-" + s.ScanCode
		case licenseRefRE.MatchString(s.License):
			e.License = s.License
		default:
			return nil, nil, fmt.Errorf("entry %s: license %q is not a LicenseRef- name", s.Key, s.License)
		}
		var texts [][]byte
		for _, c := range s.Copies {
			b, err := download(c.URL, c.SHA256)
			if err != nil {
				return nil, nil, fmt.Errorf("entry %s: %v", s.Key, err)
			}
			texts = append(texts, b)
			e.Copies = append(e.Copies, modellicense.Copy{URL: c.URL, Slots: c.Slots})
		}
		if err := modellicense.BuildEntry(&e, texts, shared); err != nil {
			return nil, nil, err
		}
		if s.ScanCode != "" {
			ref, err := compareScanCode(sc, s.ScanCode, texts[0])
			if err != nil {
				return nil, nil, fmt.Errorf("entry %s: %v", s.Key, err)
			}
			e.ScanCode = ref
		}
		allTexts[e.Key] = texts
		entries = append(entries, e)
	}
	return entries, allTexts, nil
}

// spdxSentences returns the sentence hashes of every full license text of
// the corpus.
func spdxSentences(corpusDir string) (map[string]bool, error) {
	shared := map[string]bool{}
	root := filepath.Join(corpusDir, "License")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, h := range modellicense.SentenceHashes(b) {
			shared[h] = true
		}
		return nil
	})
	if err == nil && len(shared) < 1000 {
		err = fmt.Errorf("%s: only %d sentences; is -corpus right?", root, len(shared))
	}
	return shared, err
}

// compareScanCode downloads the ScanCode LicenseDB text of key and checks
// that it shares most of its words with text, both ways.
func compareScanCode(sc scanCodeSource, key string, text []byte) (*modellicense.ScanCodeRef, error) {
	url := strings.ReplaceAll(sc.URL, "{key}", key)
	b, err := fetch(url)
	if err != nil {
		return nil, err
	}
	front, body, err := splitFrontMatter(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", url, err)
	}
	if !bytes.Contains(front, []byte("key: "+key+"\n")) {
		return nil, fmt.Errorf("%s: the front matter does not name the key %s", url, key)
	}
	a, c := shingles(text), shingles(body)
	ref := &modellicense.ScanCodeRef{
		Key: key, URL: url, SHA256: sha256Hex(b), Category: frontField(front, "category"),
		Shared: round3(overlap(a, c)), SharedReverse: round3(overlap(c, a)),
	}
	if ref.Shared < minScanCodeShare || ref.SharedReverse < minScanCodeShare {
		return nil, fmt.Errorf("ScanCode's %s shares %.3f of this text and this text %.3f of it; below %.2f, so it may be other terms", key, ref.Shared, ref.SharedReverse, minScanCodeShare)
	}
	return ref, nil
}

func splitFrontMatter(b []byte) (front, body []byte, err error) {
	const sep = "---\n"
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(b, []byte(sep)) {
		return nil, nil, errors.New("no front matter")
	}
	end := bytes.Index(b[len(sep):], []byte("\n"+sep))
	if end < 0 {
		return nil, nil, errors.New("the front matter does not end")
	}
	return b[len(sep) : len(sep)+end+1], b[len(sep)+end+1+len(sep):], nil
}

func frontField(front []byte, name string) string {
	for _, line := range strings.Split(string(front), "\n") {
		if v, ok := strings.CutPrefix(line, name+": "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// listMarkerRE matches a word that may be a list marker ("1.", "a)",
// "iv."); two copies of a text often number their lists differently.
var listMarkerRE = regexp.MustCompile(`^([0-9]{1,2}|[a-z]|[ivx]{1,5})$`)

// shingles returns the runs of shingleWords lower-case words of b, without
// the words that may be list markers.
func shingles(b []byte) map[string]bool {
	var ws []string
	s := string(bytes.ToValidUTF8(b, nil))
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r)) || r == utf8.RuneError
	}) {
		if f = strings.ToLower(f); !listMarkerRE.MatchString(f) {
			ws = append(ws, f)
		}
	}
	out := map[string]bool{}
	for i := 0; i+shingleWords <= len(ws); i++ {
		out[strings.Join(ws[i:i+shingleWords], " ")] = true
	}
	return out
}

// overlap is the share of a's shingles that are in b.
func overlap(a, b map[string]bool) float64 {
	if len(a) == 0 {
		return 0
	}
	n := 0
	for s := range a {
		if b[s] {
			n++
		}
	}
	return float64(n) / float64(len(a))
}

func round3(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}

// linkLabels maps each Hub label an entry lists to the entry's license.
func linkLabels(labels []modellicense.HubLabel, entries []modellicense.Entry) error {
	byLabel := map[string]*modellicense.HubLabel{}
	for i := range labels {
		byLabel[labels[i].Label] = &labels[i]
	}
	for _, e := range entries {
		if e.Role != modellicense.RoleLicense && len(e.HubLabels) > 0 {
			return fmt.Errorf("entry %s: only a license has Hub labels", e.Key)
		}
		for _, l := range e.HubLabels {
			h := byLabel[l]
			switch {
			case h == nil:
				return fmt.Errorf("entry %s: %s is not a Hub label", e.Key, l)
			case h.Kind != modellicense.LabelLicense:
				return fmt.Errorf("entry %s: the Hub label %s is a %s, not one license", e.Key, l, h.Kind)
			case h.License == e.License:
				continue
			case h.License != "":
				return fmt.Errorf("entry %s: the Hub label %s already stands for %s (%s)", e.Key, l, h.License, h.Basis)
			}
			h.License, h.Basis = e.License, "catalogue"
		}
	}
	return nil
}

// selfCheck checks that the catalogue identifies each copy as its own
// entry, an exact copy, and that no copy fits another entry's template.
func selfCheck(cat *modellicense.Catalog, texts map[string][][]byte) error {
	s, err := modellicense.New(modellicense.Options{Catalog: cat})
	if err != nil {
		return err
	}
	for _, e := range cat.Entries {
		for i, b := range texts[e.Key] {
			got := s.IdentifyText(b)
			if got.Result != modellicense.ResultCatalogue || got.Catalogue.Key != e.Key || got.Catalogue.How != modellicense.HowExact {
				return fmt.Errorf("entry %s: %s is identified as %s %+v", e.Key, e.Copies[i].URL, got.Result, got.Catalogue)
			}
		}
	}
	return nil
}

// minSimilarSentences is how many own sentences an entry needs for a near
// copy of it to be listed as similar. An entry with fewer, such as a
// modified MIT, is reported by the classifier as a changed standard text.
const minSimilarSentences = 4

// nearCopyCheck changes the first copy of each entry in three ways (a word
// changed, a sentence left out, a sentence added) and checks that each
// change needs review: the scanner must not report it as the entry, and
// lists the entry as similar when the entry has enough sentences of its
// own. The changed texts exist only in memory. It returns how many changes
// got each result.
func nearCopyCheck(cat *modellicense.Catalog, texts map[string][][]byte) (map[string]int, error) {
	s, err := modellicense.New(modellicense.Options{Catalog: cat})
	if err != nil {
		return nil, err
	}
	n := map[string]int{}
	for _, e := range cat.Entries {
		b := texts[e.Key][0]
		for _, change := range []string{"word", "sentence left out", "sentence added"} {
			got, ok := modellicense.Text{}, false
			// A change inside a slot is no change to a template; move on.
			for at := 0; at < 40 && !ok; at++ {
				got = s.IdentifyText(nearCopy(b, change, at))
				ok = got.Result != modellicense.ResultCatalogue
			}
			if !ok {
				return n, fmt.Errorf("entry %s: every %q change is still identified as %+v", e.Key, change, got.Catalogue)
			}
			n[got.Result]++
			switch got.Result {
			case modellicense.ResultSimilar:
				if !listsEntry(got.Similar, e.Key) && len(e.Sentences) >= minSimilarSentences {
					return n, fmt.Errorf("entry %s: a copy with a %s is similar to %v, not to the entry", e.Key, change, got.Similar)
				}
			case modellicense.ResultChanged, modellicense.ResultUnidentified:
				if len(e.Sentences) >= minSimilarSentences {
					return n, fmt.Errorf("entry %s: a copy with a %s is %s, not similar", e.Key, change, got.Result)
				}
			default:
				return n, fmt.Errorf("entry %s: a copy with a %s is %s; it should need review", e.Key, change, got.Result)
			}
		}
	}
	return n, nil
}

func listsEntry(sim []modellicense.SimilarMatch, key string) bool {
	for _, m := range sim {
		if m.Key == key {
			return true
		}
	}
	return false
}

// nearCopy changes b: the at-th long word after the middle becomes
// another word, or the at-th sentence after the first third is left out,
// or a sentence is added at the end.
func nearCopy(b []byte, change string, at int) []byte {
	s := string(b)
	switch change {
	case "word":
		locs := longWordRE.FindAllStringIndex(s[len(s)/2:], -1)
		if at >= len(locs) {
			return b
		}
		i, j := len(s)/2+locs[at][0], len(s)/2+locs[at][1]
		return []byte(s[:i] + "Zyxwvut" + s[j:])
	case "sentence left out":
		ends := sentenceEndRE.FindAllStringIndex(s[len(s)/3:], -1)
		if at+1 >= len(ends) {
			return b
		}
		i, j := len(s)/3+ends[at][1], len(s)/3+ends[at+1][1]
		return []byte(s[:i] + s[j:])
	default:
		return []byte(s + "\nThe Licensee shall also pay the Licensor one euro for each copy it makes.\n")
	}
}

var (
	longWordRE    = regexp.MustCompile(`[A-Za-z]{6,}`)
	sentenceEndRE = regexp.MustCompile(`[.;:]\s+`)
)

// summary lists the entries for the person running the generator.
func summary(entries []modellicense.Entry) string {
	var b strings.Builder
	for _, e := range entries {
		sc := "-"
		if e.ScanCode != nil {
			sc = fmt.Sprintf("%.2f/%.2f", e.ScanCode.Shared, e.ScanCode.SharedReverse)
		}
		tmpl := ""
		if e.Template != nil {
			tmpl = fmt.Sprintf(", %d slot(s)", len(e.Template.Slots))
		}
		fmt.Fprintf(&b, "  %-28s %d cop%s, %3d own and %3d shared sentences%s, ScanCode %s\n",
			e.Key, len(e.Copies), map[bool]string{true: "y", false: "ies"}[len(e.Copies) == 1],
			len(e.Sentences), len(e.SharedSentences), tmpl, sc)
	}
	return b.String()
}
