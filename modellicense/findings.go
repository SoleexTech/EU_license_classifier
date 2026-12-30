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
	"slices"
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

// The findings. Those marked "review" set Finding.Review. check adds the
// first group, from the files of one model. assess adds the second group,
// which needs the other models of the scan, the catalogue's conditions or
// the profile.
const (
	// CodeNoLicense: no license of the model is known: no license value
	// and no license text, or only a text for the code (review).
	CodeNoLicense = "no-license"
	// CodeLabelOnly: a license value but no license text of the model
	// (review).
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
	// CodePolicyAsLicense: a file named as the license holds a use policy
	// of the catalogue, so the license itself is not in it (review).
	CodePolicyAsLicense = "use-policy-as-license"
	// CodeSimilar: a text resembles a catalogue entry but is not one: a
	// custom license changed, or another version (review).
	CodeSimilar = "similar-text"
	// CodeUnidentified: a license or policy text the scanner does not
	// hold, or an empty license file (review). A NOTICE file gets it
	// without review.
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

// Findings of the assessment (assess.go).
const (
	// CodeInherited: the model has no license of its own; its base model's
	// license is reported, unconfirmed.
	CodeInherited = "inherited-license"
	// CodeMorePermissive: the base model is under a license that the model
	// does not carry, and that is a custom license, is not an open-source
	// license, or sets more conditions than the model's permissive license
	// (review).
	CodeMorePermissive = "more-permissive-than-base"
	// CodeBaseUnknown: the base model is in this scan, and its license is
	// not fully known: one of its license texts is not identified, or its
	// copies in this scan are under different licenses (review).
	CodeBaseUnknown = "base-license-unknown"
	// CodeConditionsApply: with the profile, a condition that limits the
	// license (commercial use, a threshold, hosting, a territory) applies
	// or needs review (review).
	CodeConditionsApply = "conditions-apply"
)

// textKind says how one text of a model counts for the license of its
// weights. kindOf is the only place that decides this. check (which
// findings), ownLicenses (which licenses and conditions) and concluded
// (the license of the BOM) all ask it, so that they cannot disagree.
type textKind int

const (
	// textSilent: the text says nothing about the license: a NOTICE file,
	// or an empty file.
	textSilent textKind = iota
	// textForCode: a standard license in a file named for the code
	// (LICENSE-CODE). It licenses the scripts, not the weights.
	textForCode
	// A standard license in a subdirectory may belong to a dependency.
	// Keep the text as evidence without treating it as a grant for weights.
	textUnscoped
	// textLicense: a license, identified in full: a standard text, or a
	// custom model license of the catalogue.
	textLicense
	// textPolicy: a use policy of the catalogue, identified in full,
	// whatever the file is called. A policy adds conditions and grants
	// nothing: it is never the model's license.
	textPolicy
	// textSimilar: the text resembles a catalogue entry but is not a
	// published copy of it. The entry is reported; the text is not
	// identified in full.
	textSimilar
	// textUnknown: a license or use-policy text that is not identified in
	// full: changed, only a notice, unidentified or not read. The scanner
	// does not know what it says.
	textUnknown
)

// kindOf classifies a text for findings, assessment and BOM conclusions.
//
// A file named for the code is left out only when it is a standard
// license. A custom model license or an unidentified text in such a file
// still counts: the name of a file is weaker evidence than its content,
// and leaving it out would hide the license of the weights.
//
// What is not identified in full is textUnknown or textSimilar, never
// textSilent. Unknown must lead to a review, not to silence.
func (m *Model) kindOf(t *Text) textKind {
	if t.Role != RoleLicense && t.Role != RoleUsePolicy {
		return textSilent
	}
	switch t.Result {
	case ResultEmpty:
		return textSilent
	case ResultStandard:
		if t.Covers == CoversCode {
			return textForCode
		}
		// An Ollama manifest explicitly identifies its license layers.
		// Preserve the usual root LICENSE convention, but never let an
		// ambiguous model filename fall back to it (LICENSE-NOT-FOR-WEIGHTS).
		if m.Store != StoreOllama && t.Covers != CoversModel {
			if strings.Contains(t.File, "/") || hasWord(strings.ToLower(t.File), "model", "models", "weight", "weights") {
				return textUnscoped
			}
		}
		return textLicense
	case ResultCatalogue:
		switch {
		case t.Catalogue == nil:
			return textUnknown
		case t.Catalogue.Role == RoleUsePolicy:
			return textPolicy
		}
		return textLicense
	case ResultSimilar:
		if len(t.Similar) == 0 {
			return textUnknown
		}
		return textSimilar
	}
	return textUnknown
}

// holdsLicense says whether a text is, or may be, the license of the
// model: any text identified as a license, and a file named as a license
// unless its scope is unclear or it holds a code license or use policy.
func (m *Model) holdsLicense(t *Text) bool {
	switch m.kindOf(t) {
	case textLicense:
		return true
	case textForCode, textUnscoped, textPolicy:
		return false
	}
	return t.Role == RoleLicense
}

// notTheLicense says, for the license-named files of a model that are not
// its license, what they are: "LICENSE-CODE covers the code", "LICENSE is
// a use policy". It is empty when there is no such file.
func notTheLicense(m *Model) string {
	var parts []string
	for i := range m.Texts {
		t := &m.Texts[i]
		if t.Role != RoleLicense {
			continue
		}
		switch m.kindOf(t) {
		case textUnscoped:
			parts = append(parts, t.File+" does not specify whether it covers the model")
		case textForCode:
			parts = append(parts, t.File+" covers the code")
		case textPolicy:
			parts = append(parts, t.File+" is a use policy")
		}
	}
	return strings.Join(parts, "; ")
}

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

	// The license texts of the model: a text for the code only and a use
	// policy in a file named LICENSE are not among them (kindOf). A model
	// with only such files has no license text, whatever its file names
	// say.
	licenseValues := licenseDeclarations(m)
	var licenseTexts []Text
	for i := range m.Texts {
		if m.holdsLicense(&m.Texts[i]) {
			licenseTexts = append(licenseTexts, m.Texts[i])
		}
	}
	notLicense := notTheLicense(m)

	switch {
	case len(licenseValues) == 0 && len(licenseTexts) == 0 && m.unreadCard != "":
		msg := m.unreadCard + " could not be read, and no license file was found"
		if notLicense != "" {
			msg = m.unreadCard + " could not be read, and no license file of the model was found: " + notLicense
		}
		add(CodeNoLicense, true, "%s", msg)
	case len(licenseValues) == 0 && len(licenseTexts) == 0 && notLicense != "":
		add(CodeNoLicense, true, "no license is declared and no license file of the model was found: %s", notLicense)
	case len(licenseValues) == 0 && len(licenseTexts) == 0:
		add(CodeNoLicense, true, "no license is declared and no license file was found")
	case len(licenseTexts) == 0:
		// One file is the subject when it declares every value; values
		// from several files belong to the model.
		subject := licenseValues[0].File
		for _, d := range licenseValues {
			if d.File != subject {
				subject = "the model"
			}
		}
		missing := "no license file"
		if notLicense != "" {
			missing = "no license file of the model (" + notLicense + ")"
		}
		add(CodeLabelOnly, true, "%s declares %s, but this copy has %s; a label does not show the terms",
			subject, quoteValues(licenseValues), missing)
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

	// A value that names a license must find that license among the texts.
	//
	// identified maps a lower-case identifier to the identifier, for each
	// license text that was identified. A text with changes counts here by
	// the license it was changed from: the label then agrees with the
	// text, and the changes have their own finding.
	identified := map[string]string{}
	for _, t := range licenseTexts {
		switch t.Result {
		case ResultCatalogue:
			if t.Catalogue != nil {
				identified[strings.ToLower(t.Catalogue.License)] = t.Catalogue.License
			}
		case ResultStandard, ResultChanged:
			for _, mt := range t.Matches {
				if mt.Kind == MatchLicense {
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
			switch {
			case t.Result == ResultCatalogue && t.Catalogue != nil && !slices.Contains(mn.Entries, t.Catalogue.Key):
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
		// A scan always names the entry of a catalogue or similar result. A
		// text without one was built by hand. It is not identified: say so,
		// as kindOf does, and never say nothing.
		result := t.Result
		if (result == ResultCatalogue && t.Catalogue == nil) || (result == ResultSimilar && len(t.Similar) == 0) {
			result = ResultUnidentified
		}
		switch result {
		case ResultCatalogue:
			switch {
			case t.Catalogue.Role == RoleLicense:
				add(CodeCustom, true, "%s is %s: a custom model license; its conditions need review", t.File, describeEntry(t.Catalogue))
			case t.Role == RoleLicense:
				// The file is named as the license but holds a use policy.
				// The policy's conditions are reported; the license itself
				// is missing, and nothing else would say so.
				add(CodePolicyAsLicense, true, "%s is %s: a use policy, not a license; the license of the model is not in this file", t.File, describeEntry(t.Catalogue))
			}
		case ResultSimilar:
			add(CodeSimilar, true, "%s", similarMessage(t))
		case ResultNotRead:
			add(CodeFileNotRead, true, "%s", t.Error)
		case ResultUnidentified:
			if t.Role == RoleNotice {
				// No review for an unidentified NOTICE file. Attribution
				// notices are never in the corpus, so asking each time
				// would be noise. Terms added in a file named NOTICE* are
				// not flagged.
				add(CodeUnidentified, false, "%s is not a license text the scanner holds (attribution notices usually are not)", t.File)
			} else {
				add(CodeUnidentified, true, "%s is not a license text the scanner holds in full: a custom model license needs review", t.File)
			}
		case ResultChanged:
			add(CodeChanged, true, "%s", changedMessage(t))
		case ResultNoticeOnly:
			if t.Role == RoleLicense {
				add(CodeNoticeOnly, true, "%s holds only a notice of %s, not the license text", t.File, matchNames(t))
			}
		case ResultEmpty:
			if t.Role == RoleLicense {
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
		if role, _, ok := textRole(path.Base(name)); ok && role == RoleLicense {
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
		if f.Format == FormatPyTorch {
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

// matchNames lists the licenses of a text's matches. A supplement or a
// notice goes with a license, so its name is listed only when the text
// holds no license: the preface of the CC 4.0 licenses is the same in all
// six, and must not make a CC-BY-NC-4.0 text read as CC-BY-4.0 as well.
func matchNames(t Text) string {
	var names []string
	seen := map[string]bool{}
	for _, licenseOnly := range []bool{true, false} {
		for _, mt := range t.Matches {
			if mt.Kind == MatchCopyright || licenseOnly && mt.Kind != MatchLicense || seen[mt.License] {
				continue
			}
			seen[mt.License] = true
			names = append(names, mt.License)
		}
		if len(names) > 0 {
			break
		}
	}
	return strings.Join(names, ", ")
}

func changedMessage(t Text) string {
	best := 0.0
	for _, mt := range t.Matches {
		if mt.Kind != MatchCopyright && mt.Confidence > best {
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
	s := "the " + c.titled()
	switch c.How {
	case HowExact:
		s += ", an exact copy"
	case HowSameText:
		s += ", the same text in another layout"
	case HowTemplate:
		s += ", from its template with " + c.slotValues()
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
