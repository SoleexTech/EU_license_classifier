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
	"path"
	"sort"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/spdx"
)

// Finding is something a reviewer should know about a model.
type Finding struct {
	// Code is one of the Code* constants.
	Code string `json:"code"`
	// Review is true when a person has to look at the model before relying
	// on the result.
	Review  bool   `json:"needs_review"`
	Message string `json:"message"`
}

// The findings. Those marked "review" set Finding.Review.
const (
	// CodeNoLicense: no license value and no license text (review).
	CodeNoLicense = "no-license"
	// CodeLabelOnly: a license value but no license text (review).
	CodeLabelOnly = "label-without-text"
	// CodeTextOnly: license texts but no license value.
	CodeTextOnly = "text-without-label"
	// CodeLabelMismatch: the value names a license, the texts are standard
	// texts of other licenses (review).
	CodeLabelMismatch = "label-text-mismatch"
	// CodeLabelsDisagree: the model card and GGUF headers declare
	// different licenses (review).
	CodeLabelsDisagree = "labels-disagree"
	// CodeCustom: a license text is a custom model license of the
	// catalogue; its conditions need review (review).
	CodeCustom = "custom-license"
	// CodeCompanion: the license incorporates a use policy that this copy
	// does not hold.
	CodeCompanion = "use-policy-not-included"
	// CodeSimilar: a text resembles a catalogue entry but is not one: a
	// custom license changed, or another version (review).
	CodeSimilar = "similar-text"
	// CodeUnidentified: a license or policy text the scanner does not hold
	// (review).
	CodeUnidentified = "unidentified-text"
	// CodeChanged: a standard text with changes or additional terms
	// (review).
	CodeChanged = "changed-text"
	// CodeNoticeOnly: a license file that holds only a notice (review).
	CodeNoticeOnly = "notice-only"
	// CodeFileNotRead: a license, card or weight file could not be read
	// (review).
	CodeFileNotRead = "file-not-read"
	// CodeAbsentUpstream: huggingface_hub recorded that the repository has
	// no license file at this revision.
	CodeAbsentUpstream = "license-absent-upstream"
	// CodeEUGate: the card refuses access from the EU (review).
	CodeEUGate = "eu-gate"
	// CodeGated: access on the Hub needs details or consent.
	CodeGated = "gated"
	// CodePickle: PyTorch files are present; they were not opened.
	CodePickle = "pickle-files"
	// CodeBaseModel: the model names the models it was derived from.
	CodeBaseModel = "base-model"
)

// check adds the findings of a model, after all its files were read.
func check(m *Model, cat *Catalog) {
	sort.SliceStable(m.Texts, func(i, j int) bool { return m.Texts[i].File < m.Texts[j].File })
	sort.SliceStable(m.Files, func(i, j int) bool { return m.Files[i].File < m.Files[j].File })
	if m.Declared == nil {
		m.Declared = []Declared{}
	}
	if m.Texts == nil {
		m.Texts = []Text{}
	}
	if m.Files == nil {
		m.Files = []ModelFile{}
	}
	add := func(code string, review bool, format string, args ...any) {
		m.Findings = append(m.Findings, Finding{Code: code, Review: review, Message: fmt.Sprintf(format, args...)})
	}

	licenseValues := licenseDeclarations(m)
	var licenseTexts []Text
	for _, t := range m.Texts {
		if t.Role == "license" {
			licenseTexts = append(licenseTexts, t)
		}
	}

	switch {
	case len(licenseValues) == 0 && len(licenseTexts) == 0:
		add(CodeNoLicense, true, "no license is declared and no license file was found")
	case len(licenseTexts) == 0:
		add(CodeLabelOnly, true, "%s declares %s, but this copy has no license file; a label does not show the terms",
			licenseValues[0].File, quoteValues(licenseValues))
	case len(licenseValues) == 0:
		add(CodeTextOnly, false, "license files but no declared license")
	}

	// Values that disagree with each other.
	distinct := map[string]bool{}
	for _, d := range licenseValues {
		distinct[strings.ToLower(d.Value)] = true
	}
	if len(distinct) > 1 {
		add(CodeLabelsDisagree, true, "the declared licenses differ: %s", quoteValues(licenseValues))
	}

	// Values that name a license whose text is not among the texts
	// identified.
	// identified maps the lower-case identifier to the identifier.
	identified := map[string]string{}
	for _, t := range licenseTexts {
		switch t.Result {
		case ResultCatalogue:
			if t.Catalogue.Role == RoleLicense {
				identified[strings.ToLower(t.Catalogue.License)] = t.Catalogue.License
			}
		case ResultStandard, ResultChanged:
			for _, mt := range t.Matches {
				if mt.Kind == "license" {
					identified[strings.ToLower(mt.License)] = mt.License
				}
			}
		}
	}
	if len(identified) > 0 {
		for _, d := range licenseValues {
			named := namedLicenses(d.Meaning)
			if len(named) == 0 {
				continue
			}
			found := false
			for _, n := range named {
				found = found || identified[n] != ""
			}
			if !found {
				add(CodeLabelMismatch, true, "%s declares %q (%s), but the license files hold %s",
					d.File, d.Value, d.Meaning.License, strings.Join(sortedValues(identified), ", "))
			}
		}
	}

	// License names that model cards use for other texts.
	for _, d := range m.Declared {
		mn := d.Meaning
		if mn == nil || mn.Kind != LabelLicenseName || cat == nil {
			continue
		}
		var other []string
		for _, t := range licenseTexts {
			if t.Covers == "code" {
				continue
			}
			switch {
			case t.Result == ResultCatalogue && t.Catalogue.Role == RoleLicense && !containsString(mn.Entries, t.Catalogue.Key):
				other = append(other, fmt.Sprintf("%s is the %s", t.File, t.Catalogue.Title))
			case t.Result == ResultStandard:
				other = append(other, fmt.Sprintf("%s is %s", t.File, matchNames(t)))
			}
		}
		if len(other) > 0 {
			add(CodeLabelMismatch, true, "%s declares %s %q, which model cards use for %s, but %s",
				d.File, d.Field, d.Value, entryTitles(cat, mn.Entries), strings.Join(other, "; "))
		}
	}

	held := map[string]bool{}
	for _, t := range m.Texts {
		if t.Catalogue != nil {
			held[t.Catalogue.Key] = true
		}
	}
	for _, t := range m.Texts {
		switch t.Result {
		case ResultCatalogue:
			if t.Catalogue.Role == RoleLicense {
				add(CodeCustom, true, "%s is %s: a custom model license; its conditions need review", t.File, describeEntry(t.Catalogue))
			}
		case ResultSimilar:
			add(CodeSimilar, true, "%s", similarMessage(t))
		case ResultNotRead:
			add(CodeFileNotRead, true, "%s", t.Error)
		case ResultUnidentified:
			if t.Role == "notice" {
				add(CodeUnidentified, false, "%s is not a license text the scanner holds (attribution notices usually are not)", t.File)
			} else {
				add(CodeUnidentified, true, "%s is not a license text the scanner holds in full: a custom model license needs review", t.File)
			}
		case ResultChanged:
			add(CodeChanged, true, "%s", changedMessage(t))
		case ResultNoticeOnly:
			if t.Role == "license" {
				add(CodeNoticeOnly, true, "%s holds only a notice of %s, not the license text", t.File, matchNames(t))
			}
		case ResultEmpty:
			if t.Role == "license" {
				add(CodeUnidentified, true, "%s is empty", t.File)
			}
		}
	}

	if cat != nil {
		noted := map[string]bool{}
		for _, t := range m.Texts {
			if t.Catalogue == nil {
				continue
			}
			e := cat.Entry(t.Catalogue.Key)
			if e == nil {
				continue
			}
			for _, k := range e.Companions {
				if held[k] || noted[k] {
					continue
				}
				noted[k] = true
				if c := cat.Entry(k); c != nil {
					add(CodeCompanion, false, "the %s incorporates the %s, which this copy does not include", e.Title, c.Title)
				}
			}
		}
	}

	for _, f := range m.Files {
		if f.Error != "" {
			add(CodeFileNotRead, true, "%s", f.Error)
		}
	}
	var absent []string
	for _, name := range m.Missing {
		if role, _, ok := textRole(path.Base(name)); ok && role == "license" {
			absent = append(absent, name)
		}
	}
	if len(absent) > 0 {
		add(CodeAbsentUpstream, false, "huggingface_hub recorded that the repository has no %s at this revision", strings.Join(absent, ", "))
	}
	if c := m.Card; c != nil {
		if c.EUDisallowed != nil && *c.EUDisallowed {
			add(CodeEUGate, true, "the card sets extra_gated_eu_disallowed: the Hub refuses access from the EU; read the license for territorial terms")
		}
		if len(c.Gated) > 0 {
			add(CodeGated, false, "access on the Hub is gated (%s)", strings.Join(c.Gated, ", "))
		}
	}
	pickles := 0
	for _, f := range m.Files {
		if f.Format == "pytorch" {
			pickles++
		}
	}
	if pickles > 0 {
		add(CodePickle, false, "%d PyTorch file(s) listed, not opened: unpickling runs code", pickles)
	}
	if len(m.BaseModels) > 0 {
		var names []string
		seen := map[string]bool{}
		for _, b := range m.BaseModels {
			if !seen[b.Value] {
				seen[b.Value] = true
				names = append(names, b.Value)
			}
		}
		add(CodeBaseModel, false, "derived from %s; its license may also apply", strings.Join(names, ", "))
	}

	for _, f := range m.Findings {
		m.NeedsReview = m.NeedsReview || f.Review
	}
}

// licenseDeclarations returns the declared values that state a license
// (license, general.license), not names or links.
func licenseDeclarations(m *Model) []Declared {
	var out []Declared
	for _, d := range m.Declared {
		if d.Field == "license" || d.Field == "general.license" {
			out = append(out, d)
		}
	}
	return out
}

// namedLicenses returns the lower-case license identifiers a value names.
func namedLicenses(mn *Meaning) []string {
	if mn == nil || mn.License == "" {
		return nil
	}
	e, err := spdx.Parse(mn.License)
	if err != nil {
		return []string{strings.ToLower(mn.License)}
	}
	var out []string
	for _, l := range e.Licenses() {
		out = append(out, strings.ToLower(l))
	}
	return out
}

func quoteValues(ds []Declared) string {
	var parts []string
	seen := map[string]bool{}
	for _, d := range ds {
		s := fmt.Sprintf("%q (%s)", d.Value, d.File)
		if !seen[s] {
			seen[s] = true
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

func sortedValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// matchNames lists the licenses of a text's matches.
func matchNames(t Text) string {
	var names []string
	seen := map[string]bool{}
	for _, mt := range t.Matches {
		if mt.Kind != "copyright" && !seen[mt.License] {
			seen[mt.License] = true
			names = append(names, mt.License)
		}
	}
	return strings.Join(names, ", ")
}

func changedMessage(t Text) string {
	best := 0.0
	for _, mt := range t.Matches {
		if mt.Kind != "copyright" && mt.Confidence > best {
			best = mt.Confidence
		}
	}
	msg := fmt.Sprintf("%s is %s text with changes (best match %.2f)", t.File, matchNames(t), best)
	if t.ExtraWords > 0 {
		msg += fmt.Sprintf(" and %d words the match does not explain", t.ExtraWords)
		if len(t.Extra) > 0 {
			msg += fmt.Sprintf(", from %q", t.Extra[0])
		}
	}
	return msg + ": additional terms need review"
}

// describeEntry names a catalogue entry and says how the text matched it.
func describeEntry(c *CatalogueMatch) string {
	s := "the " + c.Title
	if c.Version != "" {
		s += " (" + c.Version + ")"
	}
	switch c.How {
	case HowExact:
		s += ", an exact copy"
	case HowSameText:
		s += ", the same text in another layout"
	case HowTemplate:
		var vals []string
		for _, v := range c.Slots {
			vals = append(vals, fmt.Sprintf("%s %q", v.Name, v.Value))
		}
		s += ", from its template with " + strings.Join(vals, ", ")
	}
	return s
}

func similarMessage(t Text) string {
	best := t.Similar[0]
	msg := fmt.Sprintf("%s is similar to the %s (%d of its %d sentences) but is not a published copy", t.File, best.Title, best.Matched, best.Sentences)
	if t.DifferentSentences > 0 {
		msg += fmt.Sprintf("; %d sentence(s) differ", t.DifferentSentences)
		if len(t.Differs) > 0 {
			msg += fmt.Sprintf(", from %q", t.Differs[0])
		}
	}
	return msg + ": the changes need review"
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// entryTitles names the texts of some catalogue entries, each title once.
func entryTitles(cat *Catalog, keys []string) string {
	var titles []string
	for _, k := range keys {
		if e := cat.Entry(k); e != nil {
			titles = appendUnique(titles, "the "+e.Title)
		}
	}
	if len(titles) > 3 {
		titles = append(titles[:3], fmt.Sprintf("%d more", len(titles)-3))
	}
	switch len(titles) {
	case 0:
		return "other texts"
	case 1:
		return titles[0]
	}
	return strings.Join(titles[:len(titles)-1], ", ") + " and " + titles[len(titles)-1]
}
