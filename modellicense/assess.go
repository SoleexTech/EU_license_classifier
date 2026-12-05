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
	"sort"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/licensetype"
	"github.com/SoleexTech/EU_license_classifier/spdx"
)

// Where the license of a condition comes from.
const (
	// SourceText: a license or policy file of the model is the entry.
	SourceText = "text"
	// SourceSimilarText: a file of the model resembles the entry.
	SourceSimilarText = "similar-text"
	// SourcePolicy: the license incorporates the policy, and this copy has
	// no file with it.
	SourcePolicy = "incorporated-policy"
	// SourceLabel: only a declared value names the entry.
	SourceLabel = "label"
	// SourceInherited: the model has no license of its own; its base
	// model's license is the entry.
	SourceInherited = "inherited"
)

// ModelCondition is a condition of a license that a model ships, declares
// or inherits, with what it means for the company of the profile.
type ModelCondition struct {
	Condition
	// Entry is the catalogue key of the text that sets the condition;
	// License and Title name it.
	Entry   string `json:"entry"`
	License string `json:"license"`
	Title   string `json:"title"`
	// Source is one of the Source* constants; From is the file, the
	// declared value or the base model it comes from.
	Source string `json:"source"`
	From   string `json:"from"`
	// Quote is the clause, quoted from the model's own file.
	Quote string `json:"quote,omitempty"`
	// Result is one of the Condition* results, when a profile was given;
	// Reason gives the facts it rests on.
	Result string `json:"result,omitempty"`
	Reason string `json:"reason,omitempty"`

	changed bool // the quoted sentence is not the published one
}

// The AI Act flags.
const (
	AIActLikelyMet    = "likely-met"
	AIActLikelyNotMet = "likely-not-met"
	AIActNeedsReview  = "needs-review"
)

// AIActFlag reads the model's license against the open-source exemption of
// the EU AI Act (Art. 53(2) and 54(6)), by the Commission's Guidelines
// C(2025) 5045. It covers the license only, one of four conditions, and is
// input for a review, not a legal conclusion.
type AIActFlag struct {
	Flag    string        `json:"flag"`
	Reasons []AIActReason `json:"reasons"`
}

// AIActReason is one feature of the license and how it reads.
type AIActReason struct {
	Flag   string `json:"flag"`
	Reason string `json:"reason"`
	// Basis cites the Guidelines or the Act.
	Basis string `json:"basis,omitempty"`
}

// AIActReminders are repeated with every report.
var AIActReminders = []string{
	"The license is one of four conditions of the AI Act's open-source exemption (Art. 53(2) and 54(6)). A reviewer must also check that the weights, the architecture and the usage information are public, that the model is not monetised, and that it is not a general-purpose AI model with systemic risk.",
	"The copyright policy and the public summary of training content are required in every case.",
	"Someone who fine-tunes a model becomes its provider only after a significant change; the Guidelines' indicator is more than a third of the original training compute (paras 62 to 64), and the duties then cover only the change (para 68).",
	"The flags are readings of the Commission's Guidelines C(2025) 5045 for a human review, not legal conclusions; the Guidelines are not binding either (para 9).",
}

// BaseLicense is what the scanner knows of the license of a model this one
// was derived from.
type BaseLicense struct {
	// Model is the base model as declared.
	Model string `json:"model"`
	// Source is "scan" when the base model is in this scan, "catalogue"
	// when the catalogue holds the license file of its Hugging Face
	// repository, and empty when its license is not known.
	Source string `json:"source,omitempty"`
	// Licenses are the identifiers of its licenses; Entries the catalogue
	// entries among them.
	Licenses []string `json:"licenses,omitempty"`
	Entries  []string `json:"entries,omitempty"`
}

// Findings of the assessment.
const (
	// CodeInherited: the model has no license of its own; its base model's
	// license is reported, unconfirmed.
	CodeInherited = "inherited-license"
	// CodeMorePermissive: the model declares a permissive license, but its
	// base model's license sets more conditions (review).
	CodeMorePermissive = "more-permissive-than-base"
	// CodeConditionsApply: with the profile, a condition that limits the
	// license (commercial use, a threshold, hosting, a territory) applies
	// or needs review (review).
	CodeConditionsApply = "conditions-apply"
)

// gateTypes are the condition types that limit who may use the model, or
// for what; the others are duties that come with the license.
var gateTypes = map[string]bool{
	CondCommercialUse:    true,
	CondUserThreshold:    true,
	CondRevenueThreshold: true,
	CondHostingGate:      true,
	CondTerritory:        true,
}

// ownLicense is a license a model ships or declares.
type ownLicense struct {
	id     string
	entry  *Entry // a catalogue entry, or nil for a standard license
	source string // SourceText, SourceSimilarText or SourceLabel
	from   string
	text   *Text // the file, for SourceText and SourceSimilarText
	// versions are the catalogue entries a declared license name stands
	// for, when it names more than one text; entry is then nil.
	versions []string
}

// ownLicenses returns the licenses a model ships, or else declares.
// Texts that cover only the code (LICENSE-CODE) are left out. unknown is
// true when a license text is not identified in full.
func ownLicenses(m *Model, cat *Catalog) (out []ownLicense, unknown bool) {
	seen := map[string]bool{}
	add := func(l ownLicense) {
		k := l.id
		if l.entry != nil {
			k = l.entry.Key
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, l)
		}
	}
	for i := range m.Texts {
		t := &m.Texts[i]
		if t.Covers == "code" || (t.Role != "license" && t.Role != "use-policy") {
			continue
		}
		switch t.Result {
		case ResultCatalogue:
			if e := cat.Entry(t.Catalogue.Key); e != nil {
				add(ownLicense{id: e.License, entry: e, source: SourceText, from: t.File, text: t})
			}
		case ResultSimilar:
			if e := cat.Entry(t.Similar[0].Key); e != nil {
				add(ownLicense{id: e.License, entry: e, source: SourceSimilarText, from: t.File, text: t})
			}
		case ResultStandard:
			for _, mt := range t.Matches {
				if mt.Kind == "license" {
					add(ownLicense{id: mt.License, source: SourceText, from: t.File, text: t})
				}
			}
		case ResultChanged, ResultUnidentified, ResultNoticeOnly, ResultNotRead:
			if t.Role == "license" {
				unknown = true
			}
		}
	}
	if len(out) > 0 || unknown {
		return out, unknown
	}
	for _, d := range m.Declared {
		mn := d.Meaning
		if mn == nil {
			continue
		}
		from := fmt.Sprintf("%s: %s (%s)", d.Field, d.Value, d.File)
		switch {
		case mn.Kind == LabelLicenseName && len(mn.Entries) == 1:
			add(ownLicense{id: mn.License, entry: cat.Entry(mn.Entries[0]), source: SourceLabel, from: from})
		case mn.Kind == LabelLicenseName:
			add(ownLicense{id: d.Value, source: SourceLabel, from: from, versions: mn.Entries})
		case mn.License != "" && (mn.Kind == LabelLicense || mn.Kind == LabelExpression):
			if e := cat.byLicense[strings.ToLower(mn.License)]; e != nil {
				add(ownLicense{id: e.License, entry: e, source: SourceLabel, from: from})
				continue
			}
			ids := []string{mn.License}
			if ex, err := spdx.Parse(mn.License); err == nil {
				ids = ex.Licenses()
			}
			for _, id := range ids {
				add(ownLicense{id: id, source: SourceLabel, from: from})
			}
		}
	}
	return out, false
}

// assess adds, for every model of a report, its base models' licenses,
// the conditions of its licenses and the AI Act flag.
func assess(r *Report, cat *Catalog, p *Profile) {
	own := map[*Model][]ownLicense{}
	unknown := map[*Model]bool{}
	byName := map[string]*Model{}
	for _, m := range r.Models {
		own[m], unknown[m] = ownLicenses(m, cat)
		if m.Store == StoreHuggingFace || m.Store == StoreFolder {
			byName[strings.ToLower(m.Name)] = m
		}
	}
	for _, m := range r.Models {
		lineage(m, cat, own, unknown[m], byName)
		conditions(m, cat, own[m], unknown[m], p)
		if p != nil {
			gates(m)
		}
		m.AIAct = aiActFlag(m, cat, own[m], unknown[m])
		m.NeedsReview = false
		for _, f := range m.Findings {
			m.NeedsReview = m.NeedsReview || f.Review
		}
	}
}

// baseModelID returns a Hugging Face repository id ("org/name", lower
// case) from a declared base model, or "" when it is not one.
func baseModelID(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "https://huggingface.co/")
	v = strings.TrimSuffix(v, "/")
	parts := strings.Split(v, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.ContainsAny(v, " :") {
		return ""
	}
	return strings.ToLower(v)
}

// lineage finds the licenses of the model's base models, in the scan or in
// the catalogue, and adds the findings. unknownOwn is true when the model
// has a license text that is not identified in full.
func lineage(m *Model, cat *Catalog, own map[*Model][]ownLicense, unknownOwn bool, byName map[string]*Model) {
	seen := map[string]bool{}
	for _, b := range m.BaseModels {
		id := baseModelID(b.Value)
		if seen[b.Value] || (id != "" && seen[id]) {
			continue
		}
		seen[b.Value], seen[id] = true, true
		bl := BaseLicense{Model: b.Value}
		if base := byName[id]; id != "" && base != nil && base != m && len(own[base]) > 0 {
			bl.Source = "scan"
			for _, l := range own[base] {
				bl.Licenses = appendUnique(bl.Licenses, l.id)
				if l.entry != nil {
					bl.Entries = appendUnique(bl.Entries, l.entry.Key)
				}
			}
		} else if es := cat.EntriesOfRepository(id); id != "" && len(es) > 0 {
			bl.Source = "catalogue"
			for _, e := range es {
				if e.Role == RoleLicense {
					bl.Licenses = appendUnique(bl.Licenses, e.License)
					bl.Entries = appendUnique(bl.Entries, e.Key)
				}
			}
		}
		m.Lineage = append(m.Lineage, bl)
	}

	add := func(code string, review bool, format string, args ...any) {
		m.Findings = append(m.Findings, Finding{Code: code, Review: review, Message: fmt.Sprintf(format, args...)})
	}
	mine := own[m]
	for _, bl := range m.Lineage {
		if len(bl.Licenses) == 0 {
			continue
		}
		where := "found in this scan"
		if bl.Source == "catalogue" {
			where = "by the published license file of its repository"
		}
		if len(mine) == 0 && !unknownOwn {
			add(CodeInherited, false, "no license of its own; its base model %s is under %s (%s), which may apply: inherited, unconfirmed",
				bl.Model, describeLicenses(cat, bl), where)
			continue
		}
		if allPermissive(mine) && !allPermissiveIDs(cat, bl) {
			var ids []string
			for _, l := range mine {
				ids = appendUnique(ids, l.id)
			}
			add(CodeMorePermissive, true, "the model's license is %s, but its base model %s is under %s (%s); the base model's terms may still apply",
				strings.Join(ids, ", "), bl.Model, describeLicenses(cat, bl), where)
		}
	}
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// describeLicenses names a base model's licenses, with the titles of the
// catalogue entries.
func describeLicenses(cat *Catalog, bl BaseLicense) string {
	var parts []string
	titled := map[string]bool{}
	for _, k := range bl.Entries {
		if e := cat.Entry(k); e != nil && !titled[e.License] {
			titled[e.License] = true
			parts = append(parts, fmt.Sprintf("the %s [%s]", e.Title, e.License))
		}
	}
	for _, id := range bl.Licenses {
		if !titled[id] {
			parts = append(parts, id)
		}
	}
	if len(parts) > 1 && bl.Source == "catalogue" {
		return "one of " + strings.Join(parts, ", ")
	}
	return strings.Join(parts, " and ")
}

// openTypes are the license types the Guidelines' open-source reading
// covers: the licence lets anyone access, use, modify and distribute,
// with attribution or same-terms conditions at most.
var openTypes = map[licensetype.Type]bool{
	licensetype.PublicDomain:    true,
	licensetype.Permissive:      true,
	licensetype.WeakCopyleft:    true,
	licensetype.StrongCopyleft:  true,
	licensetype.NetworkCopyleft: true,
}

func permissiveID(id string) bool {
	t := licensetype.Of(id)
	return t == licensetype.Permissive || t == licensetype.PublicDomain
}

func allPermissive(ls []ownLicense) bool {
	for _, l := range ls {
		if l.entry != nil || !permissiveID(l.id) {
			return false
		}
	}
	return len(ls) > 0
}

func allPermissiveIDs(cat *Catalog, bl BaseLicense) bool {
	if len(bl.Entries) > 0 {
		return false
	}
	for _, id := range bl.Licenses {
		if !permissiveID(id) {
			return false
		}
	}
	return true
}

// conditions lists the conditions of the model's licenses and evaluates
// them against the profile. A model with no license of its own, known or
// not, gets those of its base models.
func conditions(m *Model, cat *Catalog, mine []ownLicense, unknownOwn bool, p *Profile) {
	done := map[string]bool{}
	var out []ModelCondition
	addEntry := func(e *Entry, source, from string, clauses map[int]clause) {
		if done[e.Key] {
			return
		}
		done[e.Key] = true
		var list []ModelCondition
		for i, c := range e.Conditions {
			cl := clauses[i]
			mc := ModelCondition{Condition: c, Entry: e.Key, License: e.License, Title: e.Title, Source: source, From: from, Quote: cl.quote, changed: cl.changed}
			list = append(list, mc)
		}
		sort.SliceStable(list, func(i, j int) bool { return typeOrder(list[i].Type) < typeOrder(list[j].Type) })
		out = append(out, list...)
	}

	var licenses []ownLicense
	for _, l := range mine {
		if l.entry != nil {
			licenses = append(licenses, l)
		}
	}
	// Use policies that are files of the model come with their own quotes.
	for _, l := range licenses {
		if l.entry.Role == RoleLicense {
			var clauses map[int]clause
			if l.text != nil {
				clauses = l.text.clauses
			}
			addEntry(l.entry, l.source, l.from, clauses)
		}
		for _, k := range l.entry.Companions {
			for _, pl := range licenses {
				if pl.entry.Key == k && pl.text != nil {
					addEntry(pl.entry, pl.source, pl.from, pl.text.clauses)
				}
			}
			if pe := cat.Entry(k); pe != nil {
				addEntry(pe, SourcePolicy, "incorporated by the "+l.entry.Title, nil)
			}
		}
	}
	for _, l := range licenses {
		if l.entry.Role == RoleUsePolicy && l.text != nil {
			addEntry(l.entry, l.source, l.from, l.text.clauses)
		}
	}
	if len(mine) == 0 && !unknownOwn {
		for _, bl := range m.Lineage {
			for _, k := range bl.Entries {
				if e := cat.Entry(k); e != nil {
					addEntry(e, SourceInherited, "base model "+bl.Model, nil)
					for _, pk := range e.Companions {
						if pe := cat.Entry(pk); pe != nil {
							addEntry(pe, SourceInherited, "base model "+bl.Model, nil)
						}
					}
				}
			}
		}
	}

	for i := range out {
		mc := &out[i]
		if p != nil {
			mc.Result, mc.Reason = mc.Evaluate(p)
		}
		switch {
		case mc.Source == SourceSimilarText && mc.Quote == "":
			mc.Result = ConditionNeedsReview
			mc.Reason = joinReasons("the clause is not in this copy as published; it may have changed", mc.Reason)
		case mc.changed:
			mc.Result = ConditionNeedsReview
			mc.Reason = joinReasons("the quoted sentence differs from the published text; read it for the terms", mc.Reason)
		}
	}
	m.Conditions = out
}

// gates adds a finding for the conditions that limit the license and,
// with the profile, apply or need review.
func gates(m *Model) {
	var parts []string
	for _, mc := range m.Conditions {
		if !gateTypes[mc.Type] || mc.Result == ConditionDoesNotApply {
			continue
		}
		result := "applies"
		if mc.Result == ConditionNeedsReview {
			result = "needs review"
		}
		parts = appendUnique(parts, fmt.Sprintf("%s %s (%s)", mc.Type, result, mc.Title))
	}
	if len(parts) > 0 {
		m.Findings = append(m.Findings, Finding{Code: CodeConditionsApply, Review: true,
			Message: "with the profile, conditions that limit the license: " + strings.Join(parts, "; ")})
	}
}

func joinReasons(a, b string) string {
	if b == "" {
		return a
	}
	return a + "; " + b
}

func typeOrder(t string) int {
	for i, x := range conditionTypes {
		if x == t {
			return i
		}
	}
	return len(conditionTypes)
}

// How each condition type reads against the open-source exemption.
var aiActByType = map[string]AIActReason{
	CondCommercialUse:     {AIActLikelyNotMet, "commercial use is not allowed", "Guidelines para 83"},
	CondUserThreshold:     {AIActLikelyNotMet, "a user threshold", "Guidelines para 83"},
	CondRevenueThreshold:  {AIActLikelyNotMet, "a revenue threshold", "Guidelines paras 83 and 86; applying them to a threshold is a reading"},
	CondHostingGate:       {AIActLikelyNotMet, "a separate agreement for hosting the model for others", "Guidelines paras 83 (\"separate commercial licences for specific use cases\") and 86; a reading"},
	CondTerritory:         {AIActLikelyNotMet, "a territorial exclusion", "Guidelines para 79 (access for \"anyone\"); a reading"},
	CondUsePolicy:         {AIActNeedsReview, "a use policy", "Guidelines para 84 allows proportionate, objective safety-oriented terms"},
	CondOutputUse:         {AIActNeedsReview, "limits on the use of outputs", "not named in the Guidelines"},
	CondDistribution:      {AIActNeedsReview, "limits on redistribution", "Guidelines para 83 if they ban distribution"},
	CondNaming:            {AIActNeedsReview, "a naming duty", "not named in the Guidelines"},
	CondRemoteRestriction: {AIActNeedsReview, "the publisher may restrict use remotely", "not named in the Guidelines"},
	CondUpdate:            {AIActNeedsReview, "the publisher may change the terms", "not named in the Guidelines"},
}

// aiActFlag reads the model's licenses against the open-source exemption.
func aiActFlag(m *Model, cat *Catalog, mine []ownLicense, unknownText bool) *AIActFlag {
	f := &AIActFlag{}
	seen := map[string]bool{}
	add := func(r AIActReason) {
		k := r.Flag + "\x00" + r.Reason
		if !seen[k] {
			seen[k] = true
			f.Reasons = append(f.Reasons, r)
		}
	}
	// Conditions of catalogue entries, own or inherited.
	byEntry := map[string]bool{}
	for _, mc := range m.Conditions {
		r, ok := aiActByType[mc.Type]
		if mc.Type == CondAttribution && (mc.Users > 0 || mc.Revenue > 0) {
			r, ok = AIActReason{AIActNeedsReview, "a display duty above a threshold", "not named in the Guidelines"}, true
		}
		if !ok {
			continue
		}
		r.Reason = fmt.Sprintf("%s (%s)", r.Reason, mc.Title)
		if mc.Source == SourceInherited {
			r.Reason += ", inherited from the base model, unconfirmed"
		}
		add(r)
		if r.Flag == AIActLikelyNotMet {
			byEntry[mc.Entry] = true
		}
	}
	entries := map[string]*Entry{}
	for _, l := range mine {
		if l.entry != nil && l.entry.Role == RoleLicense {
			entries[l.entry.Key] = l.entry
		}
	}
	if len(mine) == 0 {
		for _, mc := range m.Conditions {
			if e := cat.Entry(mc.Entry); e != nil && e.Role == RoleLicense {
				entries[e.Key] = e
			}
		}
	}
	var keys []string
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		e := entries[k]
		if len(e.Conditions) == 0 {
			add(AIActReason{AIActNeedsReview, fmt.Sprintf("a custom license without recorded conditions (%s)", e.Title), "Guidelines paras 78 to 82: check access, use, modification and distribution"})
		} else if !byEntry[k] {
			add(AIActReason{AIActNeedsReview, fmt.Sprintf("a custom license (%s)", e.Title), "Guidelines paras 78 to 82: check access, use, modification and distribution"})
		}
	}
	// Standard licenses.
	for _, l := range mine {
		if len(l.versions) > 0 {
			add(AIActReason{AIActNeedsReview, fmt.Sprintf("%q names %d custom license texts of the catalogue, and this copy has no text to tell which", l.id, len(l.versions)), "Guidelines paras 78 to 82: check access, use, modification and distribution"})
			continue
		}
		if l.entry != nil {
			continue
		}
		t := licensetype.Of(l.id)
		switch {
		case openTypes[t]:
			add(AIActReason{AIActLikelyMet, fmt.Sprintf("%s, a %s license", l.id, t), "Art. 53(2); recital 102; Guidelines paras 78, 80 and 82"})
		case t == licensetype.NonCommercial:
			add(AIActReason{AIActLikelyNotMet, fmt.Sprintf("%s does not allow commercial use", l.id), "Guidelines para 83"})
		default:
			add(AIActReason{AIActNeedsReview, fmt.Sprintf("%s, a license of type %s", l.id, t), "Guidelines paras 78 to 82"})
		}
	}
	if unknownText {
		add(AIActReason{AIActNeedsReview, "a license text that is not identified in full", "not named in the Guidelines"})
	}
	for _, f := range m.Findings {
		if f.Code == CodeMorePermissive {
			add(AIActReason{AIActNeedsReview, "a base model under other terms, which may still apply (see " + CodeMorePermissive + ")", "Guidelines paras 78 to 82"})
		}
	}
	if len(f.Reasons) == 0 {
		add(AIActReason{AIActNeedsReview, "no license is known", "Art. 53(2)"})
	}
	f.Flag = AIActLikelyMet
	for _, r := range f.Reasons {
		switch {
		case r.Flag == AIActLikelyNotMet:
			f.Flag = AIActLikelyNotMet
		case r.Flag == AIActNeedsReview && f.Flag == AIActLikelyMet:
			f.Flag = AIActNeedsReview
		}
	}
	return f
}
