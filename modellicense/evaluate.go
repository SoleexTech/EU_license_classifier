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
	"strings"
)

// This file evaluates a condition against the profile of a company. The
// rule of every function here: a fact that is not known is never read as
// "no". It makes the result "needs review".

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

// tri is a three-valued answer: yes, no or unknown. Unknown is the zero
// value, so an answer that nobody set is unknown.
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

// and combines answers that must all be yes. One known "no" decides it,
// even when another answer is unknown: the condition then cannot apply.
// With no "no", one unknown makes the result unknown, which Evaluate
// reports as "needs review". Never map unknown to no.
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

// or combines answers of which one is enough. One known "yes" decides it;
// with no "yes", one unknown makes the result unknown.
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

// above says whether a figure of the profile is above a threshold. At
// exactly the threshold the answer is unknown: one clause says "more
// than", another "or more" or "under", and the catalogue records only the
// figure. The clause decides.
func above(figure, threshold float64) tri {
	switch {
	case figure > threshold:
		return yes
	case figure < threshold:
		return no
	}
	return unknown
}

// Evaluate says whether the condition concerns the company of the profile,
// and why. It applies when the activity, a threshold and the territory are
// all met. It does not apply when one of them is known not to be met. In
// every other case it needs review: a fact the profile leaves out is
// unknown, never "no". The switch at the end is the only place where a
// result is made. A nil profile knows nothing.
//
// Evaluate reads the condition as recorded in the catalogue. It does not
// read the model's copy of the clause (conditions does that, and overrides
// the result when the copy differs), and it does not evaluate the
// exemptions.
func (c *Condition) Evaluate(p *Profile) (result, reason string) {
	if p == nil {
		p = &Profile{}
	}
	var why []string
	var parts []tri

	// The activity.
	act := yes
	switch c.When {
	case WhenCommercialUse:
		act = triOf(p.CommercialUse)
		why = append(why, factText("commercial use", act))
		// "Not commercial" is wider than "research" or "evaluation". A
		// company that uses a model for its own work, without selling
		// anything, may still be outside a research-only license. So a
		// "no" does not clear such a condition: it needs review.
		if act == no && c.Type == CondCommercialUse && (c.Use == "research-only" || c.Use == "evaluation-only") {
			act = unknown
			why = append(why, fmt.Sprintf("the license allows %s use only, and a company's own use may still be outside it", strings.TrimSuffix(c.Use, "-only")))
		}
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

	// The thresholds: either one reached is enough. A threshold is reached
	// above the figure and not reached below it; at exactly the figure the
	// clause decides (see above). The profile gives the company's own
	// figures. Whose users or revenue the clause counts (the company, its
	// group, one product) is in UsersMeasure and the summary, and is for
	// the reviewer.
	if c.Users > 0 || c.Revenue > 0 {
		var reached []tri
		if c.Users > 0 {
			t := unknown
			if p.MonthlyActiveUsers != nil {
				t = above(*p.MonthlyActiveUsers, float64(c.Users))
				if t == unknown {
					why = append(why, fmt.Sprintf("%s monthly active users, exactly the threshold of %s: read the clause", number(*p.MonthlyActiveUsers), number(float64(c.Users))))
				} else {
					why = append(why, fmt.Sprintf("%s monthly active users, threshold %s", number(*p.MonthlyActiveUsers), number(float64(c.Users))))
				}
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
				// No exchange rate is used: the answer stays unknown.
				why = append(why, fmt.Sprintf("the threshold is in %s; the profile gives US dollars", c.Currency))
			case c.Window == "year":
				t = above(*p.AnnualRevenueUSD, c.Revenue)
				if t == unknown {
					why = append(why, fmt.Sprintf("annual revenue US$%s, exactly the threshold of US$%s a year: read the clause", number(*p.AnnualRevenueUSD), number(c.Revenue)))
				} else {
					why = append(why, fmt.Sprintf("annual revenue US$%s, threshold US$%s a year", number(*p.AnnualRevenueUSD), number(c.Revenue)))
				}
			default:
				// The profile has no monthly figure. A year's revenue
				// below the monthly threshold means that no month reached
				// it; this assumes annual_revenue_usd covers the last 12
				// months. At or above it, one month may have reached the
				// threshold or not: the answer is unknown.
				if *p.AnnualRevenueUSD < c.Revenue {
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
		// No file says whether a model is multimodal. When the clause
		// covers only such models, a company in the territory gets "needs
		// review", not "applies".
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
// condition. The place-of-business test reads clauses such as the EU
// clause of the Llama policies, which look at the principal place of
// business. The place-of-use test reads clauses that forbid use in a
// territory. A fact the profile leaves out is unknown, and so is an empty
// list of places of use. A list with places in it is taken as complete: a
// place left out counts as not used.
func (c *Condition) inTerritory(p *Profile) (tri, string) {
	regions := strings.Join(c.Regions, ", ")
	switch c.Test {
	case TestPlaceOfBusiness:
		if p.PrincipalPlaceOfBusiness == nil {
			return unknown, "principal place of business unknown"
		}
		place := *p.PrincipalPlaceOfBusiness
		switch inRegions(place, c.Regions) {
		case yes:
			return yes, fmt.Sprintf("principal place of business %s is in %s", place, regions)
		case no:
			return no, fmt.Sprintf("principal place of business %s is not in %s", place, regions)
		}
		return unknown, fmt.Sprintf("principal place of business %s may be in %s: name the country", place, regions)
	default:
		if len(p.PlacesOfUse) == 0 {
			return unknown, "places of use unknown"
		}
		var in, maybe []string
		for _, place := range p.PlacesOfUse {
			switch inRegions(place, c.Regions) {
			case yes:
				in = append(in, place)
			case unknown:
				maybe = append(maybe, place)
			}
		}
		switch {
		case len(in) > 0:
			return yes, fmt.Sprintf("used in %s, in %s", strings.Join(in, ", "), regions)
		case len(maybe) > 0:
			return unknown, fmt.Sprintf("used in %s, which may include %s: name the countries", strings.Join(maybe, ", "), regions)
		}
		return no, fmt.Sprintf("used in %s, none in %s", strings.Join(p.PlacesOfUse, ", "), regions)
	}
}

// euMembers are the 27 member states of the European Union, by ISO 3166
// code. Update the list when a state joins or leaves. EEA states and
// Switzerland are not in it: the clauses say "European Union".
var euMembers = map[string]bool{
	"AT": true, "BE": true, "BG": true, "HR": true, "CY": true, "CZ": true,
	"DK": true, "EE": true, "FI": true, "FR": true, "DE": true, "GR": true,
	"HU": true, "IE": true, "IT": true, "LV": true, "LT": true, "LU": true,
	"MT": true, "NL": true, "PL": true, "PT": true, "RO": true, "SK": true,
	"SI": true, "ES": true, "SE": true,
}

// recognizedRegion accepts ISO 3166-1 alpha-2 codes and the aliases used
// in company profiles and model licenses.
func recognizedRegion(s string) bool {
	const countries = " AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE " +
		"BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD " +
		"CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM " +
		"DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF " +
		"GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU " +
		"ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN " +
		"KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME " +
		"MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA " +
		"NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM " +
		"PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI " +
		"SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK " +
		"TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI " +
		"VN VU WF WS YE YT ZA ZM ZW "
	return s == "EU" || s == "EL" || s == "UK" || (len(s) == 2 && strings.Contains(countries, " "+s+" "))
}

// regionCode returns the code that places and regions are compared by.
// Two countries have two codes in use: the catalogue writes "UK" where ISO
// 3166 says "GB", and the EU writes "EL" where ISO 3166 says "GR".
func regionCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	switch s {
	case "GB":
		return "UK"
	case "EL":
		return "GR"
	}
	return s
}

// inRegions says whether a place (a country code, or "EU") is in one of
// the regions. A member state is in the region "EU". The place "EU" is in
// the region "EU"; against a single member state the answer is unknown,
// because "EU" does not say which countries.
func inRegions(place string, regions []string) tri {
	place = regionCode(place)
	if !recognizedRegion(place) {
		return unknown
	}
	out := no
	for _, r := range regions {
		r = regionCode(r)
		switch {
		case r == place, r == "EU" && euMembers[place]:
			return yes
		case !recognizedRegion(r), place == "EU" && euMembers[r]:
			out = unknown
		}
	}
	return out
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
