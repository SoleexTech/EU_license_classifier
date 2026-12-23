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
	"path/filepath"
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

func ptr[T any](v T) *T { return &v }

// nlProfile is a small company in the Netherlands that uses models in its
// own products, and neither hosts them for others nor redistributes them.
func nlProfile() *Profile {
	return &Profile{
		PrincipalPlaceOfBusiness: ptr("NL"),
		PlacesOfUse:              []string{"EU"},
		MonthlyActiveUsers:       ptr(50_000.0),
		AnnualRevenueUSD:         ptr(3_000_000.0),
		CommercialUse:            ptr(true),
		RedistributesModels:      ptr(false),
		OffersModelAccess:        ptr(false),
		UsesOutputsToTrainModels: ptr(false),
	}
}

func TestConditionCheck(t *testing.T) {
	valid := Condition{Type: CondUserThreshold, Anchor: "monthly active users in the month", When: WhenAlways, Summary: "Above 10 users, ask.", Users: 10}
	if err := valid.Check(); err != nil {
		t.Errorf("valid condition: %v", err)
	}
	for _, tc := range []struct {
		name   string
		change func(c *Condition)
		want   string
	}{
		{"type", func(c *Condition) { c.Type = "price" }, `type "price"`},
		{"when", func(c *Condition) { c.When = "sometimes" }, `when "sometimes"`},
		{"short anchor", func(c *Condition) { c.Anchor = "two words" }, "3 to 12 words"},
		{"long anchor", func(c *Condition) { c.Anchor = strings.TrimSpace(strings.Repeat("word ", 13)) }, "3 to 12 words"},
		{"anchor as written", func(c *Condition) { c.Anchor = "Monthly active users" }, "lower case"},
		{"summary", func(c *Condition) { c.Summary = " " }, "no summary"},
		{"negative", func(c *Condition) { c.Users = -1 }, "negative"},
		{"revenue alone", func(c *Condition) { c.Revenue = 5 }, "currency and a window"},
		{"currency", func(c *Condition) { c.Revenue, c.Currency, c.Window = 5, "usd", "year" }, `currency "usd"`},
		{"window", func(c *Condition) { c.Revenue, c.Currency, c.Window = 5, "USD", "week" }, `window "week"`},
		{"no users", func(c *Condition) { c.Users = 0 }, "no users"},
		{"regions elsewhere", func(c *Condition) { c.Regions = []string{"EU"} }, "for a territory"},
		{"territory", func(c *Condition) { c.Type, c.Users, c.Regions = CondTerritory, 0, []string{"EU"} }, "a test and a scope"},
		{"region", func(c *Condition) {
			c.Type, c.Users, c.Regions, c.Test, c.Scope = CondTerritory, 0, []string{"Europe"}, TestPlaceOfUse, "all"
		}, `region "Europe"`},
		{"commercial use when", func(c *Condition) { c.Type, c.Users, c.Use = CondCommercialUse, 0, "research-only" }, "when must be commercial-use"},
		{"commercial use", func(c *Condition) {
			c.Type, c.Users, c.When, c.Use = CondCommercialUse, 0, WhenCommercialUse, "personal"
		}, `use "personal"`},
		{"naming", func(c *Condition) { c.Type, c.Users = CondNaming, 0 }, "no prefix"},
		{"law", func(c *Condition) { c.Type, c.Users = CondGoverningLaw, 0 }, "no law"},
	} {
		c := valid
		tc.change(&c)
		if err := c.Check(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.want)
		}
	}
	if got := AnchorWords("If, on the  “Llama 4” release date"); got != "if on the llama 4 release date" {
		t.Errorf("AnchorWords: %q", got)
	}
}

func TestEvaluate(t *testing.T) {
	users := Condition{Type: CondUserThreshold, When: WhenAlways, Users: 700_000_000}
	revenue := Condition{Type: CondRevenueThreshold, When: WhenCommercialUse, Revenue: 1_000_000, Currency: "USD", Window: "year"}
	display := Condition{Type: CondAttribution, When: WhenCommercialUse, Users: 100_000_000, Revenue: 20_000_000, Currency: "USD", Window: "month"}
	euro := Condition{Type: CondRevenueThreshold, When: WhenAlways, Revenue: 1_000_000, Currency: "EUR", Window: "year"}
	hosting := Condition{Type: CondHostingGate, When: WhenThirdPartyAccess}
	business := Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"EU"}, Test: TestPlaceOfBusiness, Scope: "all"}
	multimodal := business
	multimodal.Scope = "multimodal"
	use := Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"EU", "UK", "KR"}, Test: TestPlaceOfUse, Scope: "all"}
	outputs := Condition{Type: CondOutputUse, When: WhenTrainingOnOutputs}
	shared := Condition{Type: CondAttribution, When: WhenRedistOrAccess}
	law := Condition{Type: CondGoverningLaw, When: WhenAlways, Law: "Exampleland"}
	research := Condition{Type: CondCommercialUse, When: WhenCommercialUse, Use: "research-only"}
	evaluation := Condition{Type: CondCommercialUse, When: WhenCommercialUse, Use: "evaluation-only"}
	nonCommercial := Condition{Type: CondCommercialUse, When: WhenCommercialUse, Use: "non-commercial"}
	greece := Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"GR"}, Test: TestPlaceOfBusiness, Scope: "all"}
	germany := Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"DE"}, Test: TestPlaceOfBusiness, Scope: "all"}
	britain := Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"GB"}, Test: TestPlaceOfUse, Scope: "all"}
	usedInGermany := germany
	usedInGermany.Test = TestPlaceOfUse
	noCommercialUse := func(p *Profile) { p.CommercialUse = ptr(false) }

	for _, tc := range []struct {
		name    string
		c       Condition
		profile func(p *Profile)
		want    string
		reason  string
	}{
		{"users below", users, nil, ConditionDoesNotApply, "50,000 monthly active users, threshold 700,000,000"},
		{"users above", users, func(p *Profile) { p.MonthlyActiveUsers = ptr(800e6) }, ConditionApplies, "800,000,000 monthly active users"},
		{"users unknown", users, func(p *Profile) { p.MonthlyActiveUsers = nil }, ConditionNeedsReview, "monthly active users unknown"},
		{"revenue above", revenue, nil, ConditionApplies, "annual revenue US$3,000,000, threshold US$1,000,000 a year"},
		{"revenue, no commercial use", revenue, func(p *Profile) { p.CommercialUse = ptr(false) }, ConditionDoesNotApply, "commercial use: no"},
		{"a month's revenue, small company", display, nil, ConditionDoesNotApply, "below the threshold of US$20,000,000 a month"},
		{"a month's revenue, large company", display, func(p *Profile) { p.AnnualRevenueUSD = ptr(500e6) }, ConditionNeedsReview, "the profile gives annual revenue"},
		{"either threshold", display, func(p *Profile) { p.AnnualRevenueUSD, p.MonthlyActiveUsers = ptr(500e6), ptr(200e6) }, ConditionApplies, ""},
		{"another currency", euro, nil, ConditionNeedsReview, "in EUR"},
		{"no hosting", hosting, nil, ConditionDoesNotApply, "offers model access to third parties: no"},
		{"hosting unknown", hosting, func(p *Profile) { p.OffersModelAccess = nil }, ConditionNeedsReview, "offers model access to third parties: unknown"},
		{"based in the EU", business, nil, ConditionApplies, "principal place of business NL is in EU"},
		{"based in the UK", business, func(p *Profile) { p.PrincipalPlaceOfBusiness = ptr("GB") }, ConditionDoesNotApply, "GB is not in EU"},
		{"multimodal models only", multimodal, nil, ConditionNeedsReview, "only for multimodal models"},
		{"used in Korea", use, func(p *Profile) { p.PlacesOfUse = []string{"US", "KR"} }, ConditionApplies, "used in KR, in EU, UK, KR"},
		{"used in the US", use, func(p *Profile) { p.PlacesOfUse = []string{"US"} }, ConditionDoesNotApply, "none in EU, UK, KR"},
		{"used in Great Britain", use, func(p *Profile) { p.PlacesOfUse = []string{"GB"} }, ConditionApplies, "used in GB"},
		{"places unknown", use, func(p *Profile) { p.PlacesOfUse = nil }, ConditionNeedsReview, "places of use unknown"},
		{"no training on outputs", outputs, nil, ConditionDoesNotApply, "uses outputs to train models: no"},
		{"hosts, does not redistribute", shared, func(p *Profile) { p.OffersModelAccess = ptr(true) }, ConditionApplies, ""},
		{"always", law, nil, ConditionApplies, ""},
		{"empty profile", users, func(p *Profile) { *p = Profile{} }, ConditionNeedsReview, "unknown"},

		// "Not commercial" is wider than "research" or "evaluation": a
		// company's own use may still be outside such a license.
		{"research only, commercial use", research, nil, ConditionApplies, "commercial use: yes"},
		{"research only, no commercial use", research, noCommercialUse, ConditionNeedsReview,
			"commercial use: no; the license allows research use only, and a company's own use may still be outside it"},
		{"evaluation only, no commercial use", evaluation, noCommercialUse, ConditionNeedsReview, "the license allows evaluation use only"},
		{"research only, use unknown", research, func(p *Profile) { p.CommercialUse = nil }, ConditionNeedsReview, "commercial use: unknown"},
		{"non-commercial, no commercial use", nonCommercial, noCommercialUse, ConditionDoesNotApply, "commercial use: no"},

		// At exactly the figure the clause decides: "more than" or "or more".
		{"users at the threshold", users, func(p *Profile) { p.MonthlyActiveUsers = ptr(700e6) }, ConditionNeedsReview,
			"700,000,000 monthly active users, exactly the threshold of 700,000,000: read the clause"},
		{"users one above", users, func(p *Profile) { p.MonthlyActiveUsers = ptr(700e6 + 1) }, ConditionApplies, "700,000,001 monthly active users"},
		{"users one below", users, func(p *Profile) { p.MonthlyActiveUsers = ptr(700e6 - 1) }, ConditionDoesNotApply, "699,999,999 monthly active users"},
		{"revenue at the threshold", revenue, func(p *Profile) { p.AnnualRevenueUSD = ptr(1e6) }, ConditionNeedsReview,
			"annual revenue US$1,000,000, exactly the threshold of US$1,000,000 a year: read the clause"},
		{"a month's revenue, a year at the figure", display, func(p *Profile) { p.AnnualRevenueUSD = ptr(20e6) }, ConditionNeedsReview,
			"the threshold is US$20,000,000 a month; the profile gives annual revenue"},
		{"a month's revenue, a year just below", display, func(p *Profile) { p.AnnualRevenueUSD = ptr(20e6 - 1) }, ConditionDoesNotApply,
			"annual revenue US$19,999,999, below the threshold of US$20,000,000 a month"},

		// An empty list of places is unknown, not "nowhere".
		{"no places of use", use, func(p *Profile) { p.PlacesOfUse = []string{} }, ConditionNeedsReview, "places of use unknown"},

		// GB and UK are one country, and so are GR and EL.
		{"region GB, used in the UK", britain, func(p *Profile) { p.PlacesOfUse = []string{"UK"} }, ConditionApplies, "used in UK, in GB"},
		{"region GB, used in GB", britain, func(p *Profile) { p.PlacesOfUse = []string{"GB"} }, ConditionApplies, "used in GB, in GB"},
		{"region GR, based in EL", greece, func(p *Profile) { p.PrincipalPlaceOfBusiness = ptr("EL") }, ConditionApplies, "EL is in GR"},
		{"region EU, based in EL", business, func(p *Profile) { p.PrincipalPlaceOfBusiness = ptr("EL") }, ConditionApplies, "EL is in EU"},
		{"region GR, based in the UK", greece, func(p *Profile) { p.PrincipalPlaceOfBusiness = ptr("UK") }, ConditionDoesNotApply, "UK is not in GR"},

		// "EU" does not say which countries: against one member state it
		// is unknown.
		{"region DE, based in the EU", germany, func(p *Profile) { p.PrincipalPlaceOfBusiness = ptr("EU") }, ConditionNeedsReview,
			"principal place of business EU may be in DE: name the country"},
		{"region DE, used in the EU", usedInGermany, nil, ConditionNeedsReview, "used in EU, which may include DE: name the countries"},
		{"region DE, used in the EU and Germany", usedInGermany, func(p *Profile) { p.PlacesOfUse = []string{"EU", "DE"} }, ConditionApplies, "used in DE, in DE"},
		{"region DE, used in France", usedInGermany, func(p *Profile) { p.PlacesOfUse = []string{"FR"} }, ConditionDoesNotApply, "used in FR, none in DE"},
		{"region KR, used in the EU", Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"KR"}, Test: TestPlaceOfUse, Scope: "all"},
			nil, ConditionDoesNotApply, "used in EU, none in KR"},
	} {
		p := nlProfile()
		if tc.profile != nil {
			tc.profile(p)
		}
		got, reason := tc.c.Evaluate(p)
		if got != tc.want || !strings.Contains(reason, tc.reason) {
			t.Errorf("%s: %s (%s), want %s (%s)", tc.name, got, reason, tc.want, tc.reason)
		}
	}
	for _, c := range []Condition{research, evaluation, nonCommercial, greece, germany, britain, usedInGermany} {
		c.Anchor, c.Summary = "three words here", "A summary."
		if err := c.Check(); err != nil {
			t.Errorf("a condition of the test is not valid: %v", err)
		}
	}
}

// TestTri checks the three-valued answers. Unknown is never read as no.
func TestTri(t *testing.T) {
	var zero tri
	if zero != unknown {
		t.Error("the zero value is not unknown")
	}
	for _, tc := range []struct {
		name      string
		got, want tri
	}{
		{"and of nothing", and(), yes},
		{"and: yes, yes", and(yes, yes), yes},
		{"and: yes, unknown", and(yes, unknown), unknown},
		{"and: unknown, no", and(unknown, no), no},
		{"and: no, unknown", and(no, unknown), no},
		{"or of nothing", or(), no},
		{"or: no, no", or(no, no), no},
		{"or: no, unknown", or(no, unknown), unknown},
		{"or: unknown, yes", or(unknown, yes), yes},
		{"above", above(2, 1), yes},
		{"below", above(1, 2), no},
		{"at the figure", above(1, 1), unknown},
		{"EU in EU", inRegions("EU", []string{"EU"}), yes},
		{"unassigned country", inRegions("ZZ", []string{"EU"}), unknown},
		{"UK alias", inRegions("GB", []string{"UK"}), yes},
		{"Greece alias", inRegions("EL", []string{"EU"}), yes},
		{"NL in EU", inRegions("nl", []string{"EU"}), yes},
		{"CH in EU", inRegions("CH", []string{"EU"}), no},
		{"EU in DE", inRegions("EU", []string{"DE"}), unknown},
		{"EU in KR", inRegions("EU", []string{"KR"}), no},
		{"EU in DE or EU", inRegions("EU", []string{"DE", "EU"}), yes},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestParseProfile(t *testing.T) {
	p, err := ParseProfile([]byte(`{
		"principal_place_of_business": "nl",
		"places_of_use": ["EU", " us "],
		"monthly_active_users": 50000,
		"annual_revenue_usd": "unknown",
		"commercial_use": true,
		"redistributes_models": null,
		"offers_model_access_to_third_parties": false,
		"uses_outputs_to_train_models": "unknown"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if *p.PrincipalPlaceOfBusiness != "NL" || strings.Join(p.PlacesOfUse, " ") != "EU US" || *p.MonthlyActiveUsers != 50000 ||
		p.AnnualRevenueUSD != nil || !*p.CommercialUse || p.RedistributesModels != nil || *p.OffersModelAccess ||
		p.UsesOutputsToTrainModels != nil {
		t.Errorf("profile: %+v", p)
	}
	if p, err := ParseProfile([]byte(`{}`)); err != nil || p.CommercialUse != nil {
		t.Errorf("empty profile: %+v, %v", p, err)
	}
	for _, tc := range []struct{ in, want string }{
		{`{"principal_place_of_business": "ZZ"}`, "not a recognized country code"},
		{`{"places_of_use": ["ZZ"]}`, "not a recognized country code"},
		{`{"revenue": 1}`, `unknown field "revenue"`},
		{`{"principal_place_of_business": "Netherlands"}`, "not a recognized country code"},
		{`{"places_of_use": ["EU", "Europe"]}`, "not a recognized country code"},
		{`{"monthly_active_users": -1}`, "negative"},
		{`{"commercial_use": "yes"}`, "commercial_use"},
		{`[]`, "profile"},
		{`null`, "not a JSON object"},
		// A second object would be dropped without a word.
		{`{"commercial_use": true} {"commercial_use": false}`, "data after the JSON object"},
		{`{"commercial_use": true} x`, "data after the JSON object"},
		{`{"commercial_use": true}]`, "data after the JSON object"},
		{`{"annual_revenue_usd": -5}`, "annual_revenue_usd is negative"},
	} {
		if _, err := ParseProfile([]byte(tc.in)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", tc.in, err, tc.want)
		}
	}
	if _, err := ParseProfile([]byte("{\"commercial_use\": true}\n\n")); err != nil {
		t.Errorf("blank space after the object: %v", err)
	}

	// An empty list of places of use is unknown: a clause that forbids use
	// in a territory needs review, it is not cleared.
	p, err = ParseProfile([]byte(`{"places_of_use": []}`))
	if err != nil {
		t.Fatal(err)
	}
	use := Condition{Type: CondTerritory, When: WhenAlways, Regions: []string{"EU"}, Test: TestPlaceOfUse, Scope: "all"}
	if got, reason := use.Evaluate(p); got != ConditionNeedsReview || reason != "places of use unknown" {
		t.Errorf("empty places of use: %s (%s)", got, reason)
	}
}

func TestClauses(t *testing.T) {
	license := []byte(exampleLicense)
	for _, tc := range []struct {
		anchor     string
		n          int
		inSentence bool
	}{
		{"monthly active users in the month before the model was released", 1, true},
		{"the model", 8, true},
		{"of any kind 9 law", 1, false},
		{"not in the text", 0, false},
	} {
		n, in := CountAnchor(license, tc.anchor)
		if n != tc.n || in != tc.inSentence {
			t.Errorf("%q: %d times, in a sentence %v; want %d, %v", tc.anchor, n, in, tc.n, tc.inSentence)
		}
	}

	// The clause is quoted from the text as written; a long sentence is
	// cut around the anchor.
	e := &Entry{Conditions: exampleConditions}
	clauses := findClauses(e, exampleLicense, splitWords(exampleLicense), false)
	if q := clauses[0].quote; q != "3. Users. If the products or services you offer had more than 50 million monthly active users in the month before the Model was released, you must ask Example Org for a separate license" {
		t.Errorf("quote %q", q)
	}
	long := strings.Repeat("filler words go on and on ", 30) + "the anchor words here " + strings.Repeat("and more words follow them ", 30) + "end."
	e = &Entry{Conditions: []Condition{{Anchor: "the anchor words here"}}}
	q := findClauses(e, long, splitWords(long), false)[0].quote
	if len(q) > maxClause+2*len("…") || !strings.HasPrefix(q, "…") || !strings.HasSuffix(q, "…") || !strings.Contains(q, "the anchor words here") {
		t.Errorf("long sentence: %q", q)
	}

	// In a text that is only similar to the entry, a clause whose sentence
	// is not the entry's is marked changed.
	cat := testCatalog(t)
	open := cat.Entry("example-open-1.0")
	nearCopy := strings.Replace(exampleLicense, "more than 50 million", "more than 5 million", 1)
	for name, text := range map[string]string{"published": exampleLicense, "near copy": nearCopy} {
		cs := findClauses(open, text, splitWords(text), true)
		if len(cs) != len(exampleConditions) {
			t.Errorf("%s: %d clauses", name, len(cs))
		}
		for i, c := range cs {
			if want := name == "near copy" && i == 0; c.changed != want {
				t.Errorf("%s: clause %d changed %v", name, i, c.changed)
			}
		}
	}
}

// codes lists a model's findings, with "!" before those that need review.
func codes(m *Model) string {
	var out []string
	for _, f := range m.Findings {
		if f.Review {
			out = append(out, "!"+f.Code)
		} else {
			out = append(out, f.Code)
		}
	}
	return strings.Join(out, " ")
}

// conditionsOf lists a model's conditions as "entry type source result".
func conditionsOf(m *Model) []string {
	var out []string
	for _, c := range m.Conditions {
		s := c.Entry + " " + c.Type + " " + c.Source
		if c.Result != "" {
			s += " " + c.Result
		}
		out = append(out, s)
	}
	return out
}

// reasonsOf lists the reasons of a model's AI Act flag, one "flag: reason"
// a line.
func reasonsOf(m *Model) string {
	if m.AIAct == nil {
		return ""
	}
	var out []string
	for _, r := range m.AIAct.Reasons {
		out = append(out, r.Flag+": "+r.Reason)
	}
	return strings.Join(out, "\n")
}

// findingOf returns the message of a model's first finding with the code,
// or "".
func findingOf(m *Model, code string) string {
	for _, f := range m.Findings {
		if f.Code == code {
			return f.Message
		}
	}
	return ""
}

// scanHub writes a Hugging Face cache with one snapshot of each repository
// and scans it.
func scanHub(t *testing.T, s *Scanner, repos map[string]map[string][]byte) *Report {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "hub")
	for repo, files := range repos {
		fx.HFSnapshot(t, cache, repo, "abababababababababababababababababababab", files, "main")
	}
	return s.Scan(cache)
}

// mitText returns the MIT license with a copyright line.
func mitText(t *testing.T) []byte {
	t.Helper()
	return append([]byte("MIT License\n\nCopyright (c) 2026 Example Org\n\n"), fx.Text(t, "License/MIT/pristine.txt")...)
}

// ownTerms is a text the scanner cannot identify.
const ownTerms = "These are our own terms, written for tests.\nYou may look at the model.\n"

func findCondition(t *testing.T, m *Model, typ string) *ModelCondition {
	t.Helper()
	for i := range m.Conditions {
		if m.Conditions[i].Type == typ {
			return &m.Conditions[i]
		}
	}
	t.Fatalf("%s: no %s condition in %v", m.Name, typ, conditionsOf(m))
	return nil
}

func modelNamed(t *testing.T, r *Report, name string) *Model {
	t.Helper()
	for _, m := range r.Models {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no model %s", name)
	return nil
}

// TestFailureCases scans the failure cases of the design doc with the
// example catalogue: a label with no text, a license name that model cards
// use for another text (as MiniMax-M2.5 does), an EU clause in a policy
// with no extra_gated_eu_disallowed (as Llama 4 has), a derivative more
// permissive than its base, a copy with no license of its own, and a near
// copy of a license with another threshold.
func TestFailureCases(t *testing.T) {
	cat := testCatalog(t)
	cache := filepath.Join(t.TempDir(), "hub")
	const commit = "cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"
	mit := append([]byte("MIT License\n\nCopyright (c) 2026 Example Org\n\n"), fx.Text(t, "License/MIT/pristine.txt")...)
	nearCopy := strings.Replace(strings.Replace(exampleLicense, "more than 50 million", "more than 5 million", 1),
		"governed by the laws of Exampleland", "governed by the laws of Otherland", 1)
	for repo, files := range map[string]map[string][]byte{
		"example-org/label-only": {"README.md": fx.Card("license: example-open")},
		"example-org/wrong-name": {"README.md": fx.Card("license: other\nlicense_name: modified-mit"), "LICENSE": []byte(exampleLicense)},
		"example-org/base":       {"README.md": fx.Card("license: example-open"), "LICENSE": []byte(exampleLicense), "USE_POLICY.md": []byte(examplePolicy)},
		"example-org/relicensed": {"README.md": fx.Card("license: mit\nbase_model: example-org/base"), "LICENSE": mit},
		"example-org/quantized":  {"README.md": fx.Card("base_model: Example-Org/Base\nbase_model_relation: quantized")},
		"example-org/own-terms": {"README.md": fx.Card("base_model: example-org/base"),
			"LICENSE": append(append([]byte{}, mit...), "\nOne more condition, written for tests, says that nobody may use the Software on Sundays.\n"...)},
		"example-org/near-copy": {"README.md": fx.Card("license: example-open"), "LICENSE": []byte(nearCopy)},
	} {
		fx.HFSnapshot(t, cache, repo, commit, files, "main")
	}

	s, err := New(Options{Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	r := s.Scan(cache)
	for _, tc := range []struct {
		name, findings, flag string
		conditions           []string
	}{
		{"example-org/label-only", "!label-without-text", AIActLikelyNotMet, []string{
			"example-open-1.0 user-threshold label", "example-open-1.0 use-policy label", "example-open-1.0 output-use label",
			"example-open-1.0 attribution label", "example-open-1.0 governing-law label", "example-aup territory incorporated-policy",
		}},
		{"example-org/wrong-name", "!label-text-mismatch !custom-license use-policy-not-included", AIActLikelyNotMet, []string{
			"example-open-1.0 user-threshold text", "example-open-1.0 use-policy text", "example-open-1.0 output-use text",
			"example-open-1.0 attribution text", "example-open-1.0 governing-law text", "example-aup territory incorporated-policy",
		}},
		{"example-org/base", "!custom-license", AIActLikelyNotMet, []string{
			"example-open-1.0 user-threshold text", "example-open-1.0 use-policy text", "example-open-1.0 output-use text",
			"example-open-1.0 attribution text", "example-open-1.0 governing-law text", "example-aup territory text",
		}},
		{"example-org/relicensed", "base-model !more-permissive-than-base", AIActNeedsReview, nil},
		{"example-org/quantized", "!no-license base-model inherited-license", AIActLikelyNotMet, []string{
			"example-open-1.0 user-threshold inherited", "example-open-1.0 use-policy inherited", "example-open-1.0 output-use inherited",
			"example-open-1.0 attribution inherited", "example-open-1.0 governing-law inherited", "example-aup territory inherited",
		}},
		// A license of its own that is not identified in full: nothing is
		// inherited.
		{"example-org/own-terms", "text-without-label !changed-text base-model", AIActNeedsReview, nil},
		{"example-org/near-copy", "!similar-text", AIActLikelyNotMet, []string{
			"example-open-1.0 user-threshold similar-text needs-review", "example-open-1.0 use-policy similar-text",
			"example-open-1.0 output-use similar-text", "example-open-1.0 attribution similar-text",
			"example-open-1.0 governing-law similar-text needs-review", "example-aup territory incorporated-policy",
		}},
	} {
		m := modelNamed(t, r, tc.name)
		if got := codes(m); got != tc.findings {
			t.Errorf("%s: findings %q, want %q", m.Name, got, tc.findings)
		}
		if got := conditionsOf(m); strings.Join(got, "\n") != strings.Join(tc.conditions, "\n") {
			t.Errorf("%s: conditions\n%s\nwant\n%s", m.Name, strings.Join(got, "\n"), strings.Join(tc.conditions, "\n"))
		}
		if m.AIAct == nil || m.AIAct.Flag != tc.flag {
			t.Errorf("%s: AI Act flag %+v, want %s", m.Name, m.AIAct, tc.flag)
		}
		if !m.NeedsReview {
			t.Errorf("%s: needs no review", m.Name)
		}
		for _, f := range m.Findings {
			t.Logf("%s: %s %s", m.Name, f.Code, f.Message)
		}
	}

	// Quotes come from the model's own files, and only from them.
	base := modelNamed(t, r, "example-org/base")
	if q := findCondition(t, base, CondTerritory).Quote; !strings.Contains(q, "principal place of business in the European Union") {
		t.Errorf("territory quote %q", q)
	}
	for _, name := range []string{"example-org/label-only", "example-org/quantized"} {
		for _, c := range modelNamed(t, r, name).Conditions {
			if c.Quote != "" {
				t.Errorf("%s: a quote with no file: %q", name, c.Quote)
			}
		}
	}
	near := modelNamed(t, r, "example-org/near-copy")
	if c := findCondition(t, near, CondUserThreshold); !strings.Contains(c.Quote, "more than 5 million") || !strings.Contains(c.Reason, "differs from the published text") {
		t.Errorf("near copy, users: %q, %q", c.Quote, c.Reason)
	}
	if c := findCondition(t, near, CondGoverningLaw); c.Quote != "" || !strings.Contains(c.Reason, "not in this copy") {
		t.Errorf("near copy, law: %q, %q", c.Quote, c.Reason)
	}
	relicensed := modelNamed(t, r, "example-org/relicensed")
	if len(relicensed.Lineage) != 1 || relicensed.Lineage[0].Source != "scan" ||
		strings.Join(relicensed.Lineage[0].Entries, " ") != "example-open-1.0 example-aup" {
		t.Errorf("relicensed: lineage %+v", relicensed.Lineage)
	}

	// With the profile of a company in the Netherlands, the EU clause
	// needs review: it covers only multimodal models. The other limits do
	// not apply.
	s, err = New(Options{Catalog: cat, Profile: nlProfile()})
	if err != nil {
		t.Fatal(err)
	}
	r = s.Scan(cache)
	base = modelNamed(t, r, "example-org/base")
	if got, want := strings.Join(conditionsOf(base), "\n"), strings.Join([]string{
		"example-open-1.0 user-threshold text does-not-apply", "example-open-1.0 use-policy text applies",
		"example-open-1.0 output-use text does-not-apply", "example-open-1.0 attribution text does-not-apply",
		"example-open-1.0 governing-law text applies", "example-aup territory text needs-review",
	}, "\n"); got != want {
		t.Errorf("with the profile:\n%s\nwant\n%s", got, want)
	}
	if got := codes(base); got != "!custom-license !conditions-apply" {
		t.Errorf("with the profile: findings %q", got)
	}
	if m := modelNamed(t, r, "example-org/relicensed"); strings.Contains(codes(m), "conditions-apply") {
		t.Errorf("relicensed: %s", codes(m))
	}

	// A base model known only by the catalogue: its repository holds the
	// published license file.
	other := filepath.Join(t.TempDir(), "hub")
	fx.HFSnapshot(t, other, "elsewhere/relicensed", commit, map[string][]byte{
		"README.md": fx.Card("license: mit\nbase_model: https://huggingface.co/example-org/base"), "LICENSE": mit,
	}, "main")
	m := s.Scan(other).Models[0]
	if codes(m) != "base-model !more-permissive-than-base" || len(m.Lineage) != 1 || m.Lineage[0].Source != "catalogue" ||
		!strings.Contains(m.Findings[1].Message, "published license file") {
		t.Errorf("base in the catalogue: %s, %+v, %v", codes(m), m.Lineage, m.Findings)
	}
}

// TestFailureCasesRealCatalogue runs the cases that need the real
// catalogue. No real license text is used: the models only declare labels,
// or ship SPDX texts.
func TestFailureCasesRealCatalogue(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "hub")
	const commit = "efefefefefefefefefefefefefefefefefefefef"
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	mit := append([]byte("MIT License\n\nCopyright (c) 2026 Example Org\n\n"), fx.Text(t, "License/MIT/pristine.txt")...)
	for repo, files := range map[string]map[string][]byte{
		// Llama 4 excludes the EU in its policy, and the card does not set
		// extra_gated_eu_disallowed.
		"example-org/llama-4-finetune": {"README.md": fx.Card("license: llama4\nbase_model: meta-llama/Llama-4-Scout-17B-16E-Instruct")},
		// A Hub label in a GGUF header.
		"example-org/llama-3.1-gguf": {"llama-3.1-8b-Q4_K_M.gguf": fx.GGUF(
			fx.KV{Key: "general.architecture", Value: "llama"},
			fx.KV{Key: "general.license", Value: "llama3.1"},
		)},
		// A Llama fine-tune relabelled MIT.
		"example-org/relicensed-llama": {"README.md": fx.Card("license: mit\nbase_model: meta-llama/Llama-3.1-8B-Instruct"), "LICENSE": mit},
		// An MIT label on an Apache-2.0 text (as Xiaomi MiMo had).
		"example-org/mimo-like": {"README.md": fx.Card("license: mit"), "LICENSE": apache},
		// A license name that stands for several texts.
		"example-org/hunyuan-label": {"README.md": fx.Card("license: other\nlicense_name: tencent-hunyuan-community")},
	} {
		fx.HFSnapshot(t, cache, repo, commit, files, "main")
	}
	s, err := New(Options{Profile: nlProfile()})
	if err != nil {
		t.Fatal(err)
	}
	r := s.Scan(cache)

	llama4 := modelNamed(t, r, "example-org/llama-4-finetune")
	if got := codes(llama4); got != "!label-without-text base-model !conditions-apply" {
		t.Errorf("Llama 4: findings %q", got)
	}
	territory := findCondition(t, llama4, CondTerritory)
	if territory.Entry != "meta-llama-4-aup" || territory.Source != SourcePolicy || territory.Result != ConditionNeedsReview ||
		!strings.Contains(territory.Reason, "NL is in EU") {
		t.Errorf("Llama 4 territory: %+v", territory)
	}
	if c := findCondition(t, llama4, CondUserThreshold); c.Result != ConditionDoesNotApply || c.Source != SourceLabel {
		t.Errorf("Llama 4 users: %+v", c)
	}
	if llama4.AIAct.Flag != AIActLikelyNotMet || len(llama4.Lineage) != 1 || llama4.Lineage[0].Source != "catalogue" {
		t.Errorf("Llama 4: %+v, %+v", llama4.AIAct, llama4.Lineage)
	}

	gguf := modelNamed(t, r, "example-org/llama-3.1-gguf")
	if got := codes(gguf); got != "!label-without-text" {
		t.Errorf("GGUF: findings %q", got)
	}
	if c := findCondition(t, gguf, CondUserThreshold); c.Entry != "meta-llama-3.1" || c.Source != SourceLabel || !strings.Contains(c.From, "general.license") {
		t.Errorf("GGUF users: %+v", c)
	}
	if gguf.AIAct.Flag != AIActLikelyNotMet {
		t.Errorf("GGUF: %+v", gguf.AIAct)
	}

	relicensed := modelNamed(t, r, "example-org/relicensed-llama")
	if got := codes(relicensed); got != "base-model !more-permissive-than-base" {
		t.Errorf("relicensed Llama: findings %q", got)
	}
	if len(relicensed.Conditions) != 0 || relicensed.AIAct.Flag != AIActNeedsReview {
		t.Errorf("relicensed Llama: %v, %+v", conditionsOf(relicensed), relicensed.AIAct)
	}

	// The label and the text name different licenses. Both are permissive,
	// but which one applies is open: the flag is not "likely met".
	mimo := modelNamed(t, r, "example-org/mimo-like")
	if got := codes(mimo); got != "!label-text-mismatch" || mimo.AIAct.Flag != AIActNeedsReview ||
		!strings.Contains(reasonsOf(mimo), "needs-review: the declared license and the license text name different licenses (see label-text-mismatch)") {
		t.Errorf("MIT label on Apache-2.0: %q, %+v", got, mimo.AIAct)
	}

	hunyuan := modelNamed(t, r, "example-org/hunyuan-label")
	if hunyuan.AIAct.Flag != AIActNeedsReview || len(hunyuan.AIAct.Reasons) != 1 || !strings.Contains(hunyuan.AIAct.Reasons[0].Reason, "custom license texts of the catalogue") {
		t.Errorf("license name of several texts: %+v", hunyuan.AIAct)
	}
}

// TestAIActFlag checks the flag of standard licenses.
func TestAIActFlag(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "hub")
	const commit = "abcdabcdabcdabcdabcdabcdabcdabcdabcdabcd"
	for repo, files := range map[string]map[string][]byte{
		"example-org/apache":  {"README.md": fx.Card("license: apache-2.0"), "LICENSE": fx.Text(t, "License/Apache-2.0/pristine.txt")},
		"example-org/nc":      {"README.md": fx.Card("license: cc-by-nc-4.0")},
		"example-org/none":    {"config.json": []byte(`{}`)},
		"example-org/unknown": {"README.md": fx.Card("license: apache-2.0"), "LICENSE": []byte("These are our own terms, written for tests.\nYou may look at the model.\n")},
	} {
		fx.HFSnapshot(t, cache, repo, commit, files, "main")
	}
	r := newTestScanner(t).Scan(cache)
	for name, want := range map[string]string{
		"example-org/apache":  AIActLikelyMet,
		"example-org/nc":      AIActLikelyNotMet,
		"example-org/none":    AIActNeedsReview,
		"example-org/unknown": AIActNeedsReview,
	} {
		m := modelNamed(t, r, name)
		if m.AIAct == nil || m.AIAct.Flag != want || len(m.AIAct.Reasons) == 0 {
			t.Errorf("%s: %+v, want %s", name, m.AIAct, want)
		}
	}
	if len(r.AIActReminders) != len(aiActReminders) || r.Profile != nil {
		t.Errorf("report: %d reminders, profile %+v", len(r.AIActReminders), r.Profile)
	}
}
