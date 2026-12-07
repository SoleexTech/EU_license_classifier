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

// The results of a condition for a company, and how a condition is
// evaluated against the profile, are in evaluate.go. How the clause of a
// condition is found in a license file is in anchor.go.
