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
	"fmt"
	"regexp"
	"strings"
)

// The types of condition.
const (
	// CondCommercialUse: only non-commercial use, research or evaluation.
	CondCommercialUse = "commercial-use"
	// CondUserThreshold: above a number of users, another license or no
	// rights.
	CondUserThreshold = "user-threshold"
	// CondRevenueThreshold: above a revenue, another license or no rights.
	CondRevenueThreshold = "revenue-threshold"
	// CondHostingGate: offering the model to third parties as a service
	// needs a separate agreement, notice or review.
	CondHostingGate = "hosting-gate"
	// CondTerritory: the license, or some of its rights, do not apply in
	// some regions.
	CondTerritory = "territory"
	// CondUsePolicy: an acceptable-use or prohibited-use policy applies.
	CondUsePolicy = "use-policy"
	// CondAttribution: a notice or display duty ("Built with Llama").
	CondAttribution = "attribution"
	// CondNaming: derived models must carry a name prefix.
	CondNaming = "naming"
	// CondOutputUse: limits on using outputs, such as training other
	// models.
	CondOutputUse = "output-use"
	// CondDistribution: limits on redistributing the model or derivatives.
	CondDistribution = "distribution"
	// CondRemoteRestriction: the publisher may restrict use remotely.
	CondRemoteRestriction = "remote-restriction"
	// CondUpdate: the publisher may change the terms or the policy.
	CondUpdate = "update"
	// CondGoverningLaw: the governing law and the forum.
	CondGoverningLaw = "governing-law"
)

// conditionTypes lists the types in the order a report shows them.
var conditionTypes = []string{
	CondCommercialUse, CondUserThreshold, CondRevenueThreshold, CondHostingGate,
	CondTerritory, CondUsePolicy, CondOutputUse, CondDistribution,
	CondAttribution, CondNaming, CondRemoteRestriction, CondUpdate, CondGoverningLaw,
}

// When a condition concerns a company: the activities of the profile.
const (
	WhenAlways            = "always"
	WhenCommercialUse     = "commercial-use"
	WhenRedistribution    = "redistribution"
	WhenThirdPartyAccess  = "third-party-access"
	WhenRedistOrAccess    = "redistribution-or-access"
	WhenTrainingOnOutputs = "training-on-outputs"
)

// The tests of a territory condition.
const (
	// TestPlaceOfBusiness: where the licensee is domiciled or has its
	// principal place of business.
	TestPlaceOfBusiness = "place-of-business"
	// TestPlaceOfUse: where the model is used, deployed or offered.
	TestPlaceOfUse = "place-of-use"
)

// Condition is one term of a custom model license that may concern a
// company: a threshold, a territory, a duty. The values are read from the
// text by hand and recorded in scripts/modellicense/conditions.json; the
// catalogue never holds the clause itself. The report quotes it from the
// scanned file, found by its anchor.
type Condition struct {
	// Type is one of the Cond* constants.
	Type string `json:"type"`
	// Anchor is a few words of the sentence that sets the condition, as
	// words (lower case, joined by spaces), to find that sentence in a
	// copy of the text.
	Anchor string `json:"anchor"`
	// Summary says in plain words what the condition requires.
	Summary string `json:"summary"`
	// When is one of the When* constants: the activity the condition
	// concerns.
	When string `json:"when"`
	// Users is a threshold of monthly active users, if any; UsersMeasure
	// says what is counted and when.
	Users        int64  `json:"users,omitempty"`
	UsersMeasure string `json:"users_measure,omitempty"`
	// Revenue is a revenue threshold, if any, in Currency, per Window
	// ("year" or "month"). A users and a revenue threshold together mean
	// "either".
	Revenue  float64 `json:"revenue,omitempty"`
	Currency string  `json:"currency,omitempty"`
	Window   string  `json:"window,omitempty"`
	// Regions, Test and Scope describe a territory condition: the regions
	// ("EU", "UK", or country codes), TestPlaceOfBusiness or
	// TestPlaceOfUse, and which models or rights it covers ("all",
	// "multimodal", or a short text).
	Regions []string `json:"regions,omitempty"`
	Test    string   `json:"test,omitempty"`
	Scope   string   `json:"scope,omitempty"`
	// Use is "non-commercial", "research-only" or "evaluation-only", for
	// CondCommercialUse.
	Use string `json:"use,omitempty"`
	// Policy is the catalogue key of the use policy, or empty when the
	// policy is part of the license text; Downstream is true when it must
	// be passed on to the licensee's users.
	Policy     string `json:"policy,omitempty"`
	Downstream bool   `json:"downstream,omitempty"`
	// Notice is the text to display, for CondAttribution; Prefix the name
	// prefix, for CondNaming.
	Notice string `json:"notice,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	// Law and Forum are the governing law and the courts or arbitration.
	Law   string `json:"law,omitempty"`
	Forum string `json:"forum,omitempty"`
	// Consequence says what happens when the condition applies;
	// Exemptions who or what is exempt.
	Consequence string `json:"consequence,omitempty"`
	Exemptions  string `json:"exemptions,omitempty"`
}

// The limits of an anchor, in words.
const (
	minAnchorWords = 3
	maxAnchorWords = 12
)

var (
	regionRE   = regexp.MustCompile(`^(EU|[A-Z]{2})$`)
	currencyRE = regexp.MustCompile(`^[A-Z]{3}$`)
)

// AnchorWords returns the words of s as an anchor: lower case, joined by
// single spaces.
func AnchorWords(s string) string {
	ws := splitWords(s)
	return joinWords(ws, 0, len(ws))
}

// Check reports what is wrong with a condition, if anything.
func (c *Condition) Check() error {
	known := false
	for _, t := range conditionTypes {
		known = known || t == c.Type
	}
	if !known {
		return fmt.Errorf("type %q", c.Type)
	}
	switch c.When {
	case WhenAlways, WhenCommercialUse, WhenRedistribution, WhenThirdPartyAccess, WhenRedistOrAccess, WhenTrainingOnOutputs:
	default:
		return fmt.Errorf("%s: when %q", c.Type, c.When)
	}
	if n := len(strings.Fields(c.Anchor)); n < minAnchorWords || n > maxAnchorWords || c.Anchor != AnchorWords(c.Anchor) {
		return fmt.Errorf("%s: the anchor %q must be %d to %d words, lower case, joined by spaces", c.Type, c.Anchor, minAnchorWords, maxAnchorWords)
	}
	if strings.TrimSpace(c.Summary) == "" {
		return fmt.Errorf("%s: no summary", c.Type)
	}
	if c.Users < 0 || c.Revenue < 0 {
		return fmt.Errorf("%s: a negative threshold", c.Type)
	}
	if (c.Revenue > 0) != (c.Currency != "") || (c.Revenue > 0) != (c.Window != "") {
		return fmt.Errorf("%s: a revenue needs a currency and a window, and the other way round", c.Type)
	}
	if c.Currency != "" && !currencyRE.MatchString(c.Currency) {
		return fmt.Errorf("%s: currency %q", c.Type, c.Currency)
	}
	if c.Window != "" && c.Window != "year" && c.Window != "month" {
		return fmt.Errorf("%s: window %q", c.Type, c.Window)
	}
	for _, r := range c.Regions {
		if !regionRE.MatchString(r) {
			return fmt.Errorf("%s: region %q", c.Type, r)
		}
	}
	switch c.Type {
	case CondCommercialUse:
		if c.Use != "non-commercial" && c.Use != "research-only" && c.Use != "evaluation-only" {
			return fmt.Errorf("%s: use %q", c.Type, c.Use)
		}
		if c.When != WhenCommercialUse {
			return fmt.Errorf("%s: when must be %s", c.Type, WhenCommercialUse)
		}
	case CondUserThreshold:
		if c.Users == 0 {
			return fmt.Errorf("%s: no users", c.Type)
		}
	case CondRevenueThreshold:
		if c.Revenue == 0 {
			return fmt.Errorf("%s: no revenue", c.Type)
		}
	case CondTerritory:
		if len(c.Regions) == 0 || (c.Test != TestPlaceOfBusiness && c.Test != TestPlaceOfUse) || c.Scope == "" {
			return fmt.Errorf("%s: needs regions, a test and a scope", c.Type)
		}
	case CondNaming:
		if c.Prefix == "" {
			return fmt.Errorf("%s: no prefix", c.Type)
		}
	case CondGoverningLaw:
		if c.Law == "" {
			return fmt.Errorf("%s: no law", c.Type)
		}
	}
	if c.Type != CondTerritory && (len(c.Regions) > 0 || c.Test != "") {
		return fmt.Errorf("%s: regions and test are for a territory", c.Type)
	}
	return nil
}

// The results of a condition for a company.
const (
	// ConditionApplies: by the profile, the condition concerns the company.
	ConditionApplies = "applies"
	// ConditionDoesNotApply: by the profile, it does not.
	ConditionDoesNotApply = "does-not-apply"
	// ConditionNeedsReview: the profile does not hold the facts, or the
	// clause depends on more than the profile says.
	ConditionNeedsReview = "needs-review"
)

// tri is a three-valued answer: yes, no or unknown.
type tri int

const (
	unknown tri = iota
	yes
	no
)

func triOf(b *bool) tri {
	switch {
	case b == nil:
		return unknown
	case *b:
		return yes
	}
	return no
}

// and combines answers: no wins, then unknown.
func and(ts ...tri) tri {
	out := yes
	for _, t := range ts {
		if t == no {
			return no
		}
		if t == unknown {
			out = unknown
		}
	}
	return out
}

// or combines answers: yes wins, then unknown.
func or(ts ...tri) tri {
	out := no
	for _, t := range ts {
		if t == yes {
			return yes
		}
		if t == unknown {
			out = unknown
		}
	}
	return out
}

// Evaluate says whether the condition concerns the company of the profile,
// and why.
func (c *Condition) Evaluate(p *Profile) (result, reason string) {
	var why []string
	var parts []tri

	// The activity.
	act := yes
	switch c.When {
	case WhenCommercialUse:
		act = triOf(p.CommercialUse)
		why = append(why, factText("commercial use", act))
	case WhenRedistribution:
		act = triOf(p.RedistributesModels)
		why = append(why, factText("redistributes models", act))
	case WhenThirdPartyAccess:
		act = triOf(p.OffersModelAccess)
		why = append(why, factText("offers model access to third parties", act))
	case WhenRedistOrAccess:
		act = or(triOf(p.RedistributesModels), triOf(p.OffersModelAccess))
		why = append(why, factText("redistributes models or offers access to them", act))
	case WhenTrainingOnOutputs:
		act = triOf(p.UsesOutputsToTrainModels)
		why = append(why, factText("uses outputs to train models", act))
	}
	parts = append(parts, act)

	// The thresholds: either one reached is enough.
	if c.Users > 0 || c.Revenue > 0 {
		var reached []tri
		if c.Users > 0 {
			t := unknown
			if p.MonthlyActiveUsers != nil {
				t = no
				if *p.MonthlyActiveUsers > float64(c.Users) {
					t = yes
				}
				why = append(why, fmt.Sprintf("%s monthly active users, threshold %s", number(*p.MonthlyActiveUsers), number(float64(c.Users))))
			} else {
				why = append(why, "monthly active users unknown")
			}
			reached = append(reached, t)
		}
		if c.Revenue > 0 {
			t := unknown
			switch {
			case p.AnnualRevenueUSD == nil:
				why = append(why, "annual revenue unknown")
			case c.Currency != "USD":
				why = append(why, fmt.Sprintf("the threshold is in %s; the profile gives US dollars", c.Currency))
			case c.Window == "year":
				t = no
				if *p.AnnualRevenueUSD > c.Revenue {
					t = yes
				}
				why = append(why, fmt.Sprintf("annual revenue US$%s, threshold US$%s a year", number(*p.AnnualRevenueUSD), number(c.Revenue)))
			default:
				// A month's revenue is at most the year's.
				if *p.AnnualRevenueUSD <= c.Revenue {
					t = no
					why = append(why, fmt.Sprintf("annual revenue US$%s, below the threshold of US$%s a month", number(*p.AnnualRevenueUSD), number(c.Revenue)))
				} else {
					why = append(why, fmt.Sprintf("the threshold is US$%s a month; the profile gives annual revenue", number(c.Revenue)))
				}
			}
			reached = append(reached, t)
		}
		parts = append(parts, or(reached...))
	}

	// The territory.
	if c.Type == CondTerritory {
		t, w := c.inTerritory(p)
		why = append(why, w)
		parts = append(parts, t)
		if t == yes && c.Scope != "all" {
			why = append(why, "only for "+c.Scope+" models or rights: check whether this model is one")
			parts = append(parts, unknown)
		}
	}

	switch and(parts...) {
	case yes:
		result = ConditionApplies
	case no:
		result = ConditionDoesNotApply
	default:
		result = ConditionNeedsReview
	}
	var out []string
	for _, w := range why {
		if w != "" {
			out = append(out, w)
		}
	}
	return result, strings.Join(out, "; ")
}

func factText(what string, t tri) string {
	switch t {
	case yes:
		return what + ": yes"
	case no:
		return what + ": no"
	}
	return what + ": unknown"
}

// inTerritory says whether the company is in the regions of a territory
// condition.
func (c *Condition) inTerritory(p *Profile) (tri, string) {
	regions := strings.Join(c.Regions, ", ")
	switch c.Test {
	case TestPlaceOfBusiness:
		if p.PrincipalPlaceOfBusiness == nil {
			return unknown, "principal place of business unknown"
		}
		place := *p.PrincipalPlaceOfBusiness
		if inRegions(place, c.Regions) {
			return yes, fmt.Sprintf("principal place of business %s is in %s", place, regions)
		}
		return no, fmt.Sprintf("principal place of business %s is not in %s", place, regions)
	default:
		if p.PlacesOfUse == nil {
			return unknown, "places of use unknown"
		}
		var in []string
		for _, place := range p.PlacesOfUse {
			if inRegions(place, c.Regions) {
				in = append(in, place)
			}
		}
		if len(in) > 0 {
			return yes, fmt.Sprintf("used in %s, in %s", strings.Join(in, ", "), regions)
		}
		return no, fmt.Sprintf("used in %s, none in %s", strings.Join(p.PlacesOfUse, ", "), regions)
	}
}

// euMembers are the member states of the European Union, by ISO 3166
// code (Greece also as "EL", the EU's own code).
var euMembers = map[string]bool{
	"AT": true, "BE": true, "BG": true, "HR": true, "CY": true, "CZ": true,
	"DK": true, "EE": true, "FI": true, "FR": true, "DE": true, "GR": true,
	"EL": true, "HU": true, "IE": true, "IT": true, "LV": true, "LT": true,
	"LU": true, "MT": true, "NL": true, "PL": true, "PT": true, "RO": true,
	"SK": true, "SI": true, "ES": true, "SE": true,
}

// inRegions says whether a place (a country code, or "EU") is in one of
// the regions.
func inRegions(place string, regions []string) bool {
	place = strings.ToUpper(place)
	if place == "GB" {
		place = "UK"
	}
	for _, r := range regions {
		switch {
		case r == place:
			return true
		case r == "EU" && euMembers[place]:
			return true
		}
	}
	return false
}

// number writes n with thousands separators.
func number(n float64) string {
	s := fmt.Sprintf("%.0f", n)
	if n != float64(int64(n)) {
		s = fmt.Sprintf("%.2f", n)
	}
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if frac != "" {
		b.WriteString("." + frac)
	}
	return b.String()
}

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

// findAnchor returns where the anchor's words first are in ws, and how
// many words it has; -1 if they are not there.
func findAnchor(ws []word, anchor string) (int, int) {
	aw := strings.Fields(anchor)
	if len(aw) == 0 {
		return -1, 0
	}
	for i := 0; i+len(aw) <= len(ws); i++ {
		match := true
		for j, w := range aw {
			if ws[i+j].text != w {
				match = false
				break
			}
		}
		if match {
			return i, len(aw)
		}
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
	for i := 0; len(aw) > 0 && i+len(aw) <= len(ws); i++ {
		match := true
		for j, w := range aw {
			if ws[i+j].text != w {
				match = false
				break
			}
		}
		if match {
			n++
			if first < 0 {
				first = i
			}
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
