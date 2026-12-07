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
	"path/filepath"
	"strings"
	"sync"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// More texts written for the tests. They are not real licenses, and they
// grant nothing.
const (
	exampleLicense = `EXAMPLE OPEN MODEL LICENSE
Version 1.0, written for tests

This license was written for the tests of this repository. It is not a real
license and grants nothing.

1. Definitions. "Model" means the weights, code and documentation that
Example Org publishes under this license. "You" means the person or company
that uses the Model.

2. Grant. Example Org grants you a worldwide, royalty-free license to use,
copy, modify and distribute the Model, subject to the conditions below.

3. Users. If the products or services you offer had more than 50 million
monthly active users in the month before the Model was released, you must
ask Example Org for a separate license.

4. Outputs. You may not use the Model or its outputs to train a model that
competes with the Model.

5. Policy. Your use of the Model must follow the Example Acceptable Use
Policy, which is part of this license.

6. Attribution. Products built with the Model must display the words "Built
with Example" in their documentation.

7. Territory. This license does not apply in the Republic of Exampleland.

8. No warranty. The Model is provided as is, without any warranty of any
kind.

9. Law. This license is governed by the laws of Exampleland.
`
	examplePolicy = `Example Acceptable Use Policy (written for tests)

You may not use the Example models to write spam, to break the law, to
deceive people about whether a text was written by a model, or to make
decisions about people without a human review.

With respect to the multimodal Example models, no rights are granted to a
company with its principal place of business in the European Union.
`
	// exampleTerm is added to MIT to make a template whose slot is the
	// model name.
	exampleTerm = "\nAdded term (written for tests): when a product that uses the Software has\n" +
		"more than 100 million monthly active users, it must show \"%s\" in its\nuser interface.\n"
	exampleDerivedHead = "EXAMPLE DERIVED LICENSE (written for tests)\n\n" +
		"This License is not the Apache License, Version 2.0, although it reuses\nmost of its text.\n\n"
)

// exampleConditions are the conditions of exampleLicense.
var exampleConditions = []Condition{
	{Type: CondUserThreshold, Anchor: "monthly active users in the month before the model was released", When: WhenAlways,
		Summary: "Above 50 million monthly active users, ask Example Org for a license.", Users: 50_000_000},
	{Type: CondOutputUse, Anchor: "outputs to train a model that competes with the model", When: WhenTrainingOnOutputs,
		Summary: "Outputs may not train a competing model."},
	{Type: CondUsePolicy, Anchor: "must follow the example acceptable use policy", When: WhenAlways,
		Summary: "Use must follow the Example Acceptable Use Policy.", Policy: "example-aup"},
	{Type: CondAttribution, Anchor: "must display the words built with example", When: WhenRedistOrAccess,
		Summary: `Products built with the model must show "Built with Example".`, Notice: "Built with Example"},
	{Type: CondGoverningLaw, Anchor: "this license is governed by the laws of exampleland", When: WhenAlways,
		Summary: "The laws of Exampleland govern the license.", Law: "Exampleland"},
}

func withTerm(t *testing.T, name string) []byte {
	return append(fx.Text(t, "License/MIT/pristine.txt"), strings.ReplaceAll(exampleTerm, "%s", name)...)
}

// testCatalog builds a catalogue of the example texts, as the generator
// builds the real one.
func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	shared := map[string]bool{}
	for _, name := range []string{"License/MIT/pristine.txt", "License/Apache-2.0/pristine.txt"} {
		for _, h := range SentenceHashes(fx.Text(t, name)) {
			shared[h] = true
		}
	}
	derived := append([]byte(exampleDerivedHead), fx.Text(t, "License/Apache-2.0/pristine.txt")...)
	c := &Catalog{
		HubLabels: []HubLabel{
			{Label: "example-open", Name: "Example Open Model License", Kind: LabelLicense, License: "LicenseRef-Example-Open-1.0", Basis: "catalogue"},
			{Label: "mit", Name: "MIT", Kind: LabelLicense, License: "MIT", Basis: "spdx-id"},
		},
	}
	for _, tc := range []struct {
		e     Entry
		texts [][]byte
	}{
		{Entry{Key: "example-open-1.0", License: "LicenseRef-Example-Open-1.0", Title: "Example Open Model License", Version: "Version 1.0",
			Publisher: "Example Org", Role: RoleLicense, HubLabels: []string{"example-open"}, Companions: []string{"example-aup"},
			Copies:     []Copy{{URL: "https://huggingface.co/example-org/base/resolve/0123456789abcdef0123456789abcdef01234567/LICENSE"}},
			Conditions: exampleConditions}, [][]byte{[]byte(exampleLicense)}},
		{Entry{Key: "example-aup", License: "LicenseRef-Example-AUP", Title: "Example Acceptable Use Policy",
			Publisher: "Example Org", Role: RoleUsePolicy, Copies: []Copy{{URL: "https://example.org/policy"}},
			Conditions: []Condition{{Type: CondTerritory, Anchor: "principal place of business in the european union", When: WhenAlways,
				Summary: "No rights to the multimodal models for a company based in the EU.", Regions: []string{"EU"}, Test: TestPlaceOfBusiness, Scope: "multimodal"}}},
			[][]byte{[]byte(examplePolicy)}},
		{Entry{Key: "example-modified-mit", License: "LicenseRef-Example-Modified-MIT", Title: "Example Modified MIT License",
			Publisher: "Example Org", Role: RoleLicense, LicenseNames: []string{"modified-mit"}, Copies: []Copy{
				{URL: "https://example.org/model-1/LICENSE", Slots: []SlotValue{{Name: "model", Value: "Example Model 1"}}},
				{URL: "https://example.org/model-2/LICENSE", Slots: []SlotValue{{Name: "model", Value: "Example Model 2"}}},
			}}, [][]byte{withTerm(t, "Example Model 1"), withTerm(t, "Example Model 2")}},
		{Entry{Key: "example-derived", License: "LicenseRef-Example-Derived", Title: "Example Derived License",
			Publisher: "Example Org", Role: RoleLicense, Copies: []Copy{{URL: "https://example.org/derived"}}}, [][]byte{derived}},
	} {
		e := tc.e
		if err := BuildEntry(&e, tc.texts, shared); err != nil {
			t.Fatal(err)
		}
		c.Entries = append(c.Entries, e)
	}
	if err := c.prepare(); err != nil {
		t.Fatal(err)
	}
	return c
}

var (
	catalogScannerOnce sync.Once
	catalogScanner     *Scanner
	catalogScannerErr  error
)

// newCatalogScanner returns a scanner that uses testCatalog. The tests
// share one, because loading the corpus takes about a second.
func newCatalogScanner(t *testing.T) *Scanner {
	t.Helper()
	catalogScannerOnce.Do(func() { catalogScanner, catalogScannerErr = New(Options{Catalog: testCatalog(t)}) })
	if catalogScannerErr != nil {
		t.Fatal(catalogScannerErr)
	}
	return catalogScanner
}

func TestSplitWords(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"The “Model” means: weights,\r\ncode & docs.", "the model means weights code docs"},
		// A sign is a word on its own, with or without a space around it.
		{"US$1,000,000 or 1.5%", "us $ 1 000 000 or 1 5"},
		{"US $ 50 and <50 or ≥ 50, x²+½", "us $ 50 and < 50 or ≥ 50 x ² + ½"},
		{"© 2026 Example™ Ⓝⓞ 🤗 Ⅳ", "© 2026 example ™ ⓝ ⓞ 🤗 ⅳ"},
		// A run of one sign is one word, whatever its length.
		{"Title\n=====\n\n==========", "title = ="},
		{"a ++ b $$ c", "a + b $ c"},
		{"**Llama 3.1** _Version_", "llama 3 1 version"},
		{"Ärger über Éléments", "ärger über éléments"},
		{"本许可协议Tencent混元", "本 许 可 协 议 tencent 混 元"},
		// Combining marks stay in their word, spacing ones too.
		{"e\u0301te\u0301 की", "e\u0301te\u0301 की"},
		// Bytes that are not valid UTF-8 are a word: they may hide a sign.
		{"\xff\xfeok", "\ufffd ok"},
		{"more than \xa350 million", "more than \ufffd 50 million"},
	} {
		ws := splitWords(tc.in)
		if got := joinWords(ws, 0, len(ws)); got != tc.want {
			t.Errorf("splitWords(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSentences(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		// Short pieces ("1.", headings) join the next sentence.
		{"1. Definitions. The Model means the weights. You means you, the user of it.",
			[]string{"1 definitions the model means the weights", "you means you the user of it"}},
		// No break inside "U.S." or "1.5"; a break after a closing quote.
		// A stop before a space always breaks ("U.S. by"), the same way in
		// every copy.
		{"Made in the U.S.A, by Example Org. It has 1.5 parts \"in all.\" Then the end comes now.",
			[]string{"made in the u s a by example org", "it has 1 5 parts in all", "then the end comes now"}},
		// A blank line ends a sentence; one line end does not.
		{"A heading without a stop\n\nthe body goes on\nacross lines until here.",
			[]string{"a heading without a stop", "the body goes on across lines until here"}},
		// Markdown around a numbered heading, and Chinese stops.
		{"**1.** Grant of rights to you. 本协议适用于模型。本协议不适用于欧盟。",
			[]string{"1 grant of rights to you", "本 协 议 适 用 于 模 型", "本 协 议 不 适 用 于 欧 盟"}},
		// A short last piece joins the sentence before it.
		{"This is the only sentence here. Bye.", []string{"this is the only sentence here bye"}},
	} {
		ws := splitWords(tc.in)
		var got []string
		for _, sp := range sentences(tc.in, ws) {
			got = append(got, joinWords(ws, sp.first, sp.last))
		}
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("sentences(%q)\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestFingerprint(t *testing.T) {
	text := []byte("Show \"Example Model\" on the screen of any Example Model product.")
	p, err := fingerprint(text, []SlotValue{{Name: "model", Value: "Example Model"}})
	if err != nil {
		t.Fatal(err)
	}
	if p.template == nil || len(p.template.Slots) != 2 || len(p.template.Segments) != 3 {
		t.Fatalf("template %+v", p.template)
	}
	if len(p.sentences) != 0 {
		t.Errorf("the only sentence holds a slot, but sentences are %v", p.sentences)
	}
	ws := splitWords("show other model 2 on the screen of any other model 2 product")
	if spans, ok := p.template.match(ws); !ok || len(spans) != 2 || joinWords(ws, spans[0].first, spans[0].last) != "other model 2" {
		t.Errorf("template does not match a copy with another name: %v %v", spans, ok)
	}
	for _, words := range []string{
		"show on the screen of any product",                     // empty slots are allowed
		"show a b c d e f g h i on the screen of any x product", // a slot of 9 words is too long
		"show x on the screen of every x product",               // a fixed word changed
		"show x on the screen of any x product today",           // a word added at the end
	} {
		_, ok := p.template.match(splitWords(words))
		if want := strings.HasPrefix(words, "show on"); ok != want {
			t.Errorf("match(%q) = %v, want %v", words, ok, want)
		}
	}

	// A model name inside a link is part of the link's slot.
	link := "Model Hunyuan 7B, from https://example.com/Hunyuan-7B and nowhere else."
	p, err = fingerprint([]byte(link), []SlotValue{{Name: "model", Value: "Hunyuan 7B"}, {Name: "links", Value: "https://example.com/Hunyuan-7B", MaxWords: 40}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(p.template.Slots); got != 2 || p.template.Slots[0].Name != "model" || p.template.Slots[1].MaxWords != 40 {
		t.Errorf("nested slots: %+v", p.template.Slots)
	}
	if spans, ok := p.template.match(splitWords("Model HY 3, from https://example.com/HY-3 https://example.org/HY-3 and nowhere else.")); !ok || len(spans) != 2 {
		t.Errorf("nested slots do not match another model: %v %v", spans, ok)
	}

	for _, tc := range []struct {
		text  string
		slots []SlotValue
		want  string
	}{
		{"", nil, "no words"},
		{"\xff license", nil, "UTF-8"},
		{"A text", []SlotValue{{Name: "model", Value: "Other"}}, "not in the text"},
		{"A text", []SlotValue{{Name: "model", Value: "..."}}, "no words"},
		{"A text here", []SlotValue{{Name: "a", Value: "a text"}, {Name: "b", Value: "text here"}}, "outside the other slots"},
		{"A text here", []SlotValue{{Name: "a", Value: "a"}, {Name: "b", Value: "text"}}, "no words between"},
		{"A long text", []SlotValue{{Name: "a", Value: "long", MaxWords: 99}}, "max_words"},
	} {
		if _, err := fingerprint([]byte(tc.text), tc.slots); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("fingerprint(%q, %v) error %v, want %q", tc.text, tc.slots, err, tc.want)
		}
	}
}

func TestBuildEntry(t *testing.T) {
	c := testCatalog(t)
	mit := c.Entry("example-modified-mit")
	if mit.Template == nil || len(mit.Sentences) != 1 || len(mit.SharedSentences) < 3 {
		t.Errorf("modified MIT: template %v, %d own and %d shared sentences", mit.Template != nil, len(mit.Sentences), len(mit.SharedSentences))
	}
	if e := c.Entry("example-open-1.0"); len(e.SharedSentences) != 0 || len(e.Sentences) < 10 || e.Embed != "fingerprint" {
		t.Errorf("open license: %d own and %d shared sentences, embed %q", len(e.Sentences), len(e.SharedSentences), e.Embed)
	}

	for _, tc := range []struct {
		name   string
		copies []Copy
		texts  [][]byte
		want   string
	}{
		{"two texts", []Copy{{URL: "a"}, {URL: "b"}}, [][]byte{[]byte("One text."), []byte("Another text.")}, "other words"},
		{"slots in one copy", []Copy{{URL: "a", Slots: []SlotValue{{Name: "m", Value: "One"}}}, {URL: "b"}},
			[][]byte{[]byte("One text."), []byte("Two text.")}, "every copy or none"},
		{"templates differ", []Copy{{URL: "a", Slots: []SlotValue{{Name: "m", Value: "One"}}}, {URL: "b", Slots: []SlotValue{{Name: "m", Value: "Two"}}}},
			[][]byte{[]byte("One text."), []byte("Two texts.")}, "differ outside"},
		{"no text", []Copy{{URL: "a"}}, nil, "0 texts"},
	} {
		e := Entry{Key: tc.name, Copies: tc.copies}
		if err := BuildEntry(&e, tc.texts, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.want)
		}
	}

	// A catalogue whose entries share a text is refused.
	dup := testCatalog(t)
	dup.Entries[1].Copies[0].NormalizedSHA256 = dup.Entries[0].Copies[0].NormalizedSHA256
	if err := dup.prepare(); err == nil || !strings.Contains(err.Error(), "share the hash") {
		t.Errorf("duplicate text: %v", err)
	}
}

// TestIdentifyCatalogue checks each way a text matches the catalogue, and
// that the catalogue comes before the classifier.
func TestIdentifyCatalogue(t *testing.T) {
	s := newCatalogScanner(t)
	license := []byte(exampleLicense)
	derived := append([]byte(exampleDerivedHead), fx.Text(t, "License/Apache-2.0/pristine.txt")...)
	rewrapped := strings.Join(strings.Fields(exampleLicense), " ")
	markdown := strings.Replace(strings.Replace(exampleLicense, "EXAMPLE OPEN MODEL LICENSE", "# **EXAMPLE OPEN MODEL LICENSE**", 1), "\"", "“", 2)
	nearCopy := strings.Replace(exampleLicense, "more than 50 million", "more than 5 million", 1)
	lessThanHalf := strings.Join(strings.SplitAfterN(exampleLicense, "\n\n", 5)[:4], "")
	threshold := strings.Replace(string(withTerm(t, "Example Model 7")), "100 million", "10 million", 1)
	// Signs are words: a currency or a comparison sign changes a clause,
	// and a clause can be written in letters that are symbols.
	euros := strings.Replace(exampleLicense, "more than 50 million", "more than €50 million", 1)
	fewer := strings.Replace(exampleLicense, "more than 50 million", "<50 million", 1)
	circled := exampleLicense + "\nⓃⓞ ⓒⓞⓜⓜⓔⓡⓒⓘⓐⓛ ⓤⓢⓔ ⓦⓗⓐⓣⓢⓞⓔⓥⓔⓡ.\n"
	invalid := strings.Replace(exampleLicense, "more than 50 million", "more than \xa350 million", 1)

	for _, tc := range []struct {
		name, text, result, how, key, slot string
	}{
		{"exact copy", exampleLicense, ResultCatalogue, HowExact, "example-open-1.0", ""},
		{"CRLF line ends", string(bytes.ReplaceAll(license, []byte("\n"), []byte("\r\n"))), ResultCatalogue, HowSameText, "example-open-1.0", ""},
		{"one line", rewrapped, ResultCatalogue, HowSameText, "example-open-1.0", ""},
		{"Markdown and curly quotes", markdown, ResultCatalogue, HowSameText, "example-open-1.0", ""},
		{"use policy", examplePolicy, ResultCatalogue, HowExact, "example-aup", ""},
		{"template copy", string(withTerm(t, "Example Model 2")), ResultCatalogue, HowExact, "example-modified-mit", ""},
		{"template, new model name", string(withTerm(t, "Example Model 3.5 Pro")), ResultCatalogue, HowTemplate, "example-modified-mit", "Example Model 3.5 Pro"},
		{"custom text built on Apache-2.0", string(derived), ResultCatalogue, HowExact, "example-derived", ""},
		{"Apache-2.0 itself", string(fx.Text(t, "License/Apache-2.0/pristine.txt")), ResultStandard, "", "", ""},
		{"MIT itself", string(fx.Text(t, "License/MIT/pristine.txt")), ResultStandard, "", "", ""},
		{"near copy with a changed threshold", nearCopy, ResultSimilar, "", "example-open-1.0", ""},
		{"template with a changed threshold", threshold, ResultSimilar, "", "example-modified-mit", ""},
		{"a currency sign added", euros, ResultSimilar, "", "example-open-1.0", ""},
		{"a comparison sign in place of words", fewer, ResultSimilar, "", "example-open-1.0", ""},
		{"a line of circled letters added", circled, ResultSimilar, "", "example-open-1.0", ""},
		{"a byte that is not UTF-8 added", invalid, ResultSimilar, "", "example-open-1.0", ""},
		{"less than half of the sentences", lessThanHalf, ResultUnidentified, "", "", ""},
		{"another text", customLicense, ResultUnidentified, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var txt Text
			s.identify(&txt, []byte(tc.text))
			key, how := "", ""
			switch {
			case txt.Catalogue != nil:
				key, how = txt.Catalogue.Key, txt.Catalogue.How
				t.Logf("%+v", *txt.Catalogue)
			case len(txt.Similar) > 0:
				key = txt.Similar[0].Key
				t.Logf("%+v, %d differ: %q", txt.Similar, txt.DifferentSentences, txt.Differs)
			}
			if txt.Result != tc.result || key != tc.key || how != tc.how {
				t.Errorf("result %s, key %q, how %q; want %s, %q, %q", txt.Result, key, how, tc.result, tc.key, tc.how)
			}
			if tc.slot != "" && (len(txt.Catalogue.Slots) != 1 || txt.Catalogue.Slots[0].Value != tc.slot) {
				t.Errorf("slots %+v, want %q", txt.Catalogue.Slots, tc.slot)
			}
		})
	}

	// A near copy quotes the sentence that differs, from the file.
	var txt Text
	s.identify(&txt, []byte(nearCopy))
	if txt.DifferentSentences != 1 || len(txt.Differs) != 1 || !strings.Contains(txt.Differs[0], "more than 5 million monthly active users") {
		t.Errorf("near copy: %d differ: %q", txt.DifferentSentences, txt.Differs)
	}
	if sim := txt.Similar[0]; sim.Matched != sim.Sentences-1 {
		t.Errorf("near copy: %d of %d sentences", sim.Matched, sim.Sentences)
	}
}

// TestCatalogueFindings scans models whose texts are in the catalogue.
func TestCatalogueFindings(t *testing.T) {
	s := newCatalogScanner(t)
	cache := filepath.Join(t.TempDir(), "hub")
	const commit = "abababababababababababababababababababab"
	fx.HFSnapshot(t, cache, "example-org/with-policy", commit, map[string][]byte{
		"README.md": fx.Card("license: example-open"), "LICENSE": []byte(exampleLicense), "USE_POLICY.md": []byte(examplePolicy),
	}, "main")
	fx.HFSnapshot(t, cache, "example-org/without-policy", commit, map[string][]byte{
		"README.md": fx.Card("license: other\nlicense_name: example-open"), "LICENSE": []byte(exampleLicense),
	}, "main")
	fx.HFSnapshot(t, cache, "example-org/wrong-label", commit, map[string][]byte{
		"README.md": fx.Card("license: example-open"), "LICENSE": withTerm(t, "Example Model 9"),
	}, "main")
	fx.HFSnapshot(t, cache, "example-org/near-copy", commit, map[string][]byte{
		"README.md": fx.Card("license: example-open"),
		"LICENSE":   []byte(strings.Replace(exampleLicense, "governed by the laws of Exampleland", "governed by the laws of Otherland", 1)),
	}, "main")

	r := s.Scan(cache)
	want := map[string][]string{
		"example-org/with-policy":    {"!custom-license"},
		"example-org/without-policy": {"!custom-license", "use-policy-not-included"},
		"example-org/wrong-label":    {"!label-text-mismatch", "!custom-license"},
		"example-org/near-copy":      {"!similar-text"},
	}
	if len(r.Models) != len(want) {
		t.Fatalf("%d models, want %d", len(r.Models), len(want))
	}
	for _, m := range r.Models {
		var got []string
		for _, f := range m.Findings {
			code := f.Code
			if f.Review {
				code = "!" + code
			}
			got = append(got, code)
			t.Logf("%s: %s %s", m.Name, code, f.Message)
		}
		if strings.Join(got, " ") != strings.Join(want[m.Name], " ") {
			t.Errorf("%s: findings %v, want %v", m.Name, got, want[m.Name])
		}
		if !m.NeedsReview {
			t.Errorf("%s: a custom license needs review", m.Name)
		}
		for _, d := range m.Declared {
			if d.Value == "example-open" && (d.Meaning == nil || d.Meaning.Title != "Example Open Model License") {
				t.Errorf("%s: %s %q means %+v", m.Name, d.Field, d.Value, d.Meaning)
			}
		}
	}
}
