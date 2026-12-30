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
	"slices"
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
	// Clause is set when the copy the condition is read from is only
	// similar to the published text, and the clause is not in it as
	// published: ClauseMissing or ClauseChanged. Such a condition needs
	// review whatever the profile says.
	Clause string `json:"clause,omitempty"`
	// Result is one of the Condition* results, when a profile was given
	// or when Clause is set; Reason gives the facts it rests on.
	Result string `json:"result,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// What a copy that is only similar to the published text holds of a
// clause.
const (
	// ClauseMissing: the words that mark the clause are not in the copy.
	ClauseMissing = "missing"
	// ClauseChanged: the sentence of the clause is not the published one.
	// It may say something else, such as another threshold.
	ClauseChanged = "changed"
)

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

// aiActReminders are repeated with every report. assess gives each Report
// its own copy (Report.AIActReminders), so that a caller who changes one
// report changes no other.
var aiActReminders = []string{
	"The license is one of four conditions of the AI Act's open-source exemption (Art. 53(2) and 54(6)). A reviewer must also check that the weights, the architecture and the usage information are public, that the model is not monetised, and that it is not a general-purpose AI model with systemic risk.",
	"The copyright policy and the public summary of training content are required in every case.",
	"Someone who fine-tunes a model becomes its provider only after a significant change; the Guidelines' indicator is more than a third of the original training compute (paras 62 to 64), and the duties then cover only the change (para 68).",
	"The flags are readings of the Commission's Guidelines C(2025) 5045 for a human review, not legal conclusions; the Guidelines are not binding either (para 9).",
}

// Where the license of a base model was found (BaseLicense.Source).
const (
	// BaseFromScan: the base model is a model of this scan.
	BaseFromScan = "scan"
	// BaseFromCatalogue: the catalogue holds the license file that the
	// base model's Hugging Face repository published. The files of the
	// base model were not read.
	BaseFromCatalogue = "catalogue"
)

// BaseLicense is what the scanner knows of the license of a model this one
// was derived from.
type BaseLicense struct {
	// Model is the base model as declared.
	Model string `json:"model"`
	// Source is BaseFromScan or BaseFromCatalogue, and empty when the
	// license of the base model is not known.
	Source string `json:"source,omitempty"`
	// Licenses are its licenses. An item is an SPDX identifier, a whole
	// SPDX expression as the base model declares it, a LicenseRef- name,
	// or a declared license name as written when the name stands for
	// several texts. They all apply, unless Alternatives is set. With
	// BaseFromScan they may include a use policy. Entries are the
	// catalogue entries among them.
	Licenses []string `json:"licenses,omitempty"`
	Entries  []string `json:"entries,omitempty"`
	// Alternatives is true when the Licenses do not all apply: the base
	// model is under one of them, and the scanner does not know which.
	// This is so when the catalogue holds several licenses that the
	// repository has published, and when the copies of the base model in
	// this scan are under different licenses.
	Alternatives bool `json:"alternatives,omitempty"`
	// Via names the models between the base model and the model whose
	// license is reported, when the base model is in this scan and has no
	// license of its own: the license is that of its own base model.
	Via []string `json:"via,omitempty"`
	// Unknown says what the scanner does not know of the license of a
	// base model found in this scan: one of its license texts is not
	// identified in full, or its copies in this scan are under different
	// licenses. The derived model then needs review.
	Unknown string `json:"unknown,omitempty"`
}

// gateTypes are the condition types that can take away the right to use
// the model: for what purpose, above what size, for whom and where. Only
// these give the conditions-apply finding. Limits on outputs and on
// redistribution, and duties such as attribution and naming, are listed
// with their result but are not gates.
var gateTypes = map[string]bool{
	CondCommercialUse:    true,
	CondUserThreshold:    true,
	CondRevenueThreshold: true,
	CondHostingGate:      true,
	CondTerritory:        true,
}

// ownLicense is a license or a use policy that a model ships or declares.
type ownLicense struct {
	// id is an SPDX identifier, a whole SPDX expression as declared, a
	// LicenseRef- name, or a declared license name (see versions).
	id     string
	entry  *Entry // a catalogue entry, or nil for a standard license
	source string // SourceText, SourceSimilarText or SourceLabel
	from   string
	text   *Text // the file, for SourceText and SourceSimilarText
	// versions are the catalogue entries a declared value stands for, when
	// it names several texts that set different terms and no file says
	// which; entry is then nil. named is the value as declared.
	versions []string
	named    string
}

// isLicense is false for a use policy: it adds conditions and grants
// nothing.
func (l ownLicense) isLicense() bool {
	return l.entry == nil || l.entry.Role == RoleLicense
}

// hasLicense says whether a model has a license of its own among what it
// ships or declares. A model with only a use policy has none.
func hasLicense(ls []ownLicense) bool {
	for _, l := range ls {
		if l.isLicense() {
			return true
		}
	}
	return false
}

// ownLicenses returns the licenses of the model's weights: those of its
// license and use-policy texts or, when no text says what the license is,
// those its labels declare. A text wins over a label: the label is then
// only reported, and a disagreement is a finding of check.
//
// kindOf decides how each text counts. A standard license in a file named
// for the code (LICENSE-CODE) is left out: it licenses the scripts, not
// the weights.
//
// unidentified is true when a license or use-policy text is not
// identified in full. The scanner then does not know the model's terms:
// the base model's license is not inherited, the BOM concludes nothing,
// and the AI Act flag needs review. When the unidentified text may be the
// license itself (a file named as a license), the labels are not read as
// the license either: the text may say something else.
func ownLicenses(m *Model, cat *Catalog) (out []ownLicense, unidentified bool) {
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
	// mayBeLicense is true when a text that is not identified is in a file
	// named as a license.
	mayBeLicense := false
	for i := range m.Texts {
		t := &m.Texts[i]
		switch m.kindOf(t) {
		case textLicense, textPolicy:
			if t.Result != ResultCatalogue {
				for _, mt := range t.Matches {
					if mt.Kind == MatchLicense {
						add(ownLicense{id: mt.License, source: SourceText, from: t.File, text: t})
					}
				}
				continue
			}
			if e := cat.Entry(t.Catalogue.Key); e != nil {
				add(ownLicense{id: e.License, entry: e, source: SourceText, from: t.File, text: t})
				continue
			}
			// The text is an entry of another catalogue than this one:
			// its terms are not known here.
			unidentified = true
			mayBeLicense = mayBeLicense || t.Role == RoleLicense
		case textSimilar:
			unidentified = true
			if e := cat.Entry(t.Similar[0].Key); e != nil {
				add(ownLicense{id: e.License, entry: e, source: SourceSimilarText, from: t.File, text: t})
				continue
			}
			mayBeLicense = mayBeLicense || t.Role == RoleLicense
		case textUnknown:
			unidentified = true
			mayBeLicense = mayBeLicense || t.Role == RoleLicense
		}
	}
	// A use-policy file alone does not say what the license is: the label
	// still does.
	if hasLicense(out) || mayBeLicense {
		return out, unidentified
	}
	for _, d := range m.Declared {
		mn := d.Meaning
		if mn == nil {
			continue
		}
		from := fmt.Sprintf("%s: %s (%s)", d.Field, d.Value, d.File)
		var es []*Entry
		switch {
		case mn.Kind == LabelLicenseName:
			for _, k := range mn.Entries {
				if e := cat.Entry(k); e != nil {
					es = append(es, e)
				}
			}
		case mn.License != "" && (mn.Kind == LabelLicense || mn.Kind == LabelExpression):
			es = cat.entriesOfLicense(mn.License)
			if len(es) == 0 {
				// A standard license, or an expression of several. The
				// expression is kept whole: "A OR B" is a choice, not two
				// licenses that both apply.
				add(ownLicense{id: mn.License, source: SourceLabel, from: from})
			}
		}
		if len(es) == 0 {
			continue
		}
		// A value may stand for several texts of the catalogue. When they
		// all set the same terms, the first stands for the others. When
		// they do not (the two texts of grok2-community, the versions of
		// the Tencent Hunyuan license), no file says which one this is:
		// the value is reported with its versions and without conditions,
		// and the AI Act flag needs review. Never pick one silently.
		same := sameTerms(es)
		for _, e := range es[1:] {
			same = same && e.License == es[0].License
		}
		if same {
			add(ownLicense{id: es[0].License, entry: es[0], source: SourceLabel, from: from})
			continue
		}
		l := ownLicense{id: mn.License, source: SourceLabel, from: from, named: d.Value}
		if l.id == "" {
			l.id = d.Value
		}
		for _, e := range es {
			l.versions = append(l.versions, e.Key)
		}
		add(l)
	}
	return out, unidentified
}

// assessment is what assess knows of every model of a report while it
// works.
type assessment struct {
	cat *Catalog
	// own and unidentified are the results of ownLicenses.
	own          map[*Model][]ownLicense
	unidentified map[*Model]bool
	// byName lists the models that a base_model value may name, by their
	// name in lower case: "org/name" in a Hugging Face cache, the folder
	// name for a model folder. A name may have several models: two
	// snapshots of one repository, or two folders of one name.
	byName map[string][]*Model
}

// assess adds, for every model of a report, its base models' licenses,
// the conditions of its licenses and the AI Act flag.
func assess(r *Report, cat *Catalog, p *Profile) {
	a := &assessment{cat: cat, own: map[*Model][]ownLicense{}, unidentified: map[*Model]bool{}, byName: map[string][]*Model{}}
	// The order matters. The own licenses of every model are found first,
	// because lineage reads those of the base models. Then, for each
	// model: missingLicense reads the findings of check; lineage sets
	// m.Lineage and its findings; conditions reads the base models;
	// gates reads the results in m.Conditions; aiActFlag reads
	// m.Conditions and the findings; and NeedsReview is set last, from all
	// findings, those of check included. Texts are in file-name order
	// (check sorts them): of two files that are the same catalogue entry,
	// the first gives the quotes.
	for _, m := range r.Models {
		a.own[m], a.unidentified[m] = ownLicenses(m, cat)
		if m.Store == StoreHuggingFace || m.Store == StoreFolder {
			k := strings.ToLower(m.Name)
			a.byName[k] = append(a.byName[k], m)
		}
	}
	for _, m := range r.Models {
		mine, unidentified := a.own[m], a.unidentified[m]
		missingLicense(m, mine, unidentified)
		bases := a.lineage(m)
		if hasLicense(mine) || unidentified {
			// Only a model with no license at all inherits.
			bases = nil
		}
		conditions(m, cat, mine, bases, p)
		if p != nil {
			gates(m)
		}
		m.AIAct = aiActFlag(m, cat, mine, unidentified, bases)
		m.NeedsReview = false
		for _, f := range m.Findings {
			m.NeedsReview = m.NeedsReview || f.Review
		}
	}
	r.AIActReminders = slices.Clone(aiActReminders)
}

// missingLicense adds the no-license finding to a model that has no
// license of its own and no text that might be one, unless check has said
// so already. Without it, such a model could pass as "identified": a
// label that names no license ("other") next to a license for the code,
// for example.
func missingLicense(m *Model, mine []ownLicense, unidentified bool) {
	if hasLicense(mine) || unidentified {
		return
	}
	for _, f := range m.Findings {
		if f.Code == CodeNoLicense || f.Code == CodeLabelOnly {
			return
		}
	}
	msg := "no license of the model is known: its files and declared values name none"
	if s := notTheLicense(m); s != "" {
		msg += " (" + s + ")"
	}
	m.Findings = append(m.Findings, Finding{Code: CodeNoLicense, Review: true, Message: msg})
}

// baseModelKey returns the name a declared base model is looked up by: a
// Hugging Face repository id ("org/name"), also from its URL, or a plain
// name, in lower case. It is "" for a value that is neither.
func baseModelKey(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "https://huggingface.co/")
	v = strings.TrimSuffix(v, "/")
	parts := strings.Split(v, "/")
	if len(parts) > 2 || strings.ContainsAny(v, " :") {
		return ""
	}
	for _, p := range parts {
		if p == "" {
			return ""
		}
	}
	return strings.ToLower(v)
}

// base is what lineage knows of one base model: what the report says of
// it, and its licenses themselves when they come from models of this
// scan.
type base struct {
	BaseLicense
	own []ownLicense
}

func (b *base) add(ls []ownLicense) {
	for _, l := range ls {
		b.own = append(b.own, l)
		b.Licenses = appendUnique(b.Licenses, l.id)
		if l.entry != nil {
			b.Entries = appendUnique(b.Entries, l.entry.Key)
		}
	}
}

// sameLicenses says whether two models carry the same licenses.
func sameLicenses(a, b []ownLicense) bool {
	key := func(ls []ownLicense) string {
		var ks []string
		for _, l := range ls {
			k := l.id
			if l.entry != nil {
				k = l.entry.Key
			}
			ks = append(ks, strings.ToLower(k))
		}
		sort.Strings(ks)
		return strings.Join(ks, "\x00")
	}
	return key(a) == key(b)
}

// resolve finds the license of a base model, in this order.
//
// In the scan: a Hugging Face model or a model folder whose name is the
// declared value. All models of that name are read: two snapshots of one
// repository may carry different licenses, and the scanner cannot tell
// which one the derived model was made from. They are then all reported,
// and Unknown says so. A license text of the base model that is not
// identified also sets Unknown.
//
// Up the chain: a base model in the scan with no license of its own (a
// quantised file of a fine-tune) passes the question on to its own base
// models. visited holds the models already asked, so that a loop of
// base_model values ends.
//
// In the catalogue: the license files that the base model's Hugging Face
// repository published.
func (a *assessment) resolve(value string, visited map[*Model]bool) base {
	b := base{BaseLicense: BaseLicense{Model: value}}
	key := baseModelKey(value)
	if key == "" {
		return b
	}
	var copies []*Model
	for _, c := range a.byName[key] {
		if !visited[c] {
			copies = append(copies, c)
		}
	}
	if len(copies) > 0 {
		first := copies[0]
		differ := false
		for _, c := range copies[1:] {
			differ = differ || !sameLicenses(a.own[first], a.own[c]) || a.unidentified[first] != a.unidentified[c]
		}
		switch {
		case differ:
			b.Source = BaseFromScan
			for _, c := range copies {
				b.add(a.own[c])
			}
			b.Alternatives = true
			b.Unknown = fmt.Sprintf("this scan holds %d copies of it, under different licenses", len(copies))
			return b
		case hasLicense(a.own[first]) || a.unidentified[first]:
			b.Source = BaseFromScan
			b.add(a.own[first])
			if a.unidentified[first] {
				b.Unknown = "one of its license texts is not identified in full"
			}
			return b
		}
		for _, c := range copies {
			visited[c] = true
		}
		seen := map[string]bool{}
		for _, d := range first.BaseModels {
			k := baseModelKey(d.Value)
			if seen[d.Value] || (k != "" && seen[k]) {
				continue
			}
			seen[d.Value], seen[k] = true, true
			up := a.resolve(d.Value, visited)
			if up.Source == "" {
				continue
			}
			if b.Source == "" {
				b.Source = up.Source
			}
			b.own = append(b.own, up.own...)
			for _, id := range up.Licenses {
				b.Licenses = appendUnique(b.Licenses, id)
			}
			for _, k := range up.Entries {
				b.Entries = appendUnique(b.Entries, k)
			}
			b.Via = appendUnique(b.Via, up.Model)
			for _, v := range up.Via {
				b.Via = appendUnique(b.Via, v)
			}
			b.Alternatives = b.Alternatives || up.Alternatives
			if b.Unknown == "" {
				b.Unknown = up.Unknown
			}
		}
		if b.Source != "" {
			return b
		}
	}
	for _, e := range a.cat.EntriesOfRepository(key) {
		if e.Role == RoleLicense {
			b.Source = BaseFromCatalogue
			b.Licenses = appendUnique(b.Licenses, e.License)
			b.Entries = appendUnique(b.Entries, e.Key)
		}
	}
	// The repository has published each of these licenses, and the scanner
	// does not know which one the base model carried.
	b.Alternatives = len(b.Licenses) > 1
	return b
}

// lineage finds the licenses of the model's base models, sets m.Lineage
// and adds the findings. It returns what it found, in the order of
// m.Lineage.
func (a *assessment) lineage(m *Model) []base {
	var bases []base
	seen := map[string]bool{}
	for _, d := range m.BaseModels {
		k := baseModelKey(d.Value)
		if seen[d.Value] || (k != "" && seen[k]) {
			continue
		}
		seen[d.Value], seen[k] = true, true
		b := a.resolve(d.Value, map[*Model]bool{m: true})
		bases = append(bases, b)
		m.Lineage = append(m.Lineage, b.BaseLicense)
	}

	add := func(code string, review bool, format string, args ...any) {
		m.Findings = append(m.Findings, Finding{Code: code, Review: review, Message: fmt.Sprintf(format, args...)})
	}
	mine, unidentified := a.own[m], a.unidentified[m]
	var mineIDs []string
	for _, l := range mine {
		if l.isLicense() {
			mineIDs = appendUnique(mineIDs, l.id)
		}
	}
	for _, bl := range m.Lineage {
		if bl.Unknown != "" {
			add(CodeBaseUnknown, true, "the license of its base model %s is not fully known: %s; the base model's terms may apply", bl.Model, bl.Unknown)
		}
		theirs := baseLicenseIDs(a.cat, bl)
		switch {
		case len(theirs) == 0:
		case len(mineIDs) == 0 && !unidentified:
			add(CodeInherited, false, "no license of its own; its base model %s is under %s (%s), which may apply: inherited, unconfirmed",
				bl.Model, describeLicenses(a.cat, bl), bl.where())
		case len(mineIDs) == 0:
			// The model's own text is not identified. That finding asks
			// for the review; nothing is known to compare.
		case a.otherTerms(mine, theirs):
			add(CodeMorePermissive, true, "the model's license is %s, but its base model %s is under %s (%s); the base model's terms may still apply",
				strings.Join(mineIDs, ", "), bl.Model, describeLicenses(a.cat, bl), bl.where())
		}
	}
	return bases
}

// baseLicenseIDs returns the licenses of a base model without its use
// policies: a policy adds conditions to a license and is not one.
func baseLicenseIDs(cat *Catalog, bl BaseLicense) []string {
	var ids []string
	for _, id := range bl.Licenses {
		if e := cat.byLicense[strings.ToLower(id)]; e != nil && e.Role == RoleUsePolicy {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// otherTerms says whether a base model's licenses call for a review of a
// model that carries its own. They do when one of them is not among the
// model's own licenses and
//
//   - it is a custom license of the catalogue, or a name the scanner
//     cannot read as a license: its conditions go with the weights;
//   - or it is not an open-source license (openTypes), so it limits use;
//   - or it is not permissive (a copyleft license) while every license of
//     the model is: the model then promises more than its base allows.
//
// A weak-copyleft model on a strong-copyleft base is not flagged: both
// are open-source licenses, and telling their duties apart is beyond
// what a scanner can say.
func (a *assessment) otherTerms(mine []ownLicense, theirs []string) bool {
	for _, id := range theirs {
		among := false
		for _, l := range mine {
			among = among || strings.EqualFold(l.id, id)
		}
		if among {
			continue
		}
		// A name that is not a license identifier has the type unknown,
		// which is not an open type.
		t := typeOf(id)
		if len(a.cat.entriesOfLicense(id)) > 0 || !openTypes[t] || (!permissiveType(t) && allPermissive(mine)) {
			return true
		}
	}
	return false
}

func appendUnique(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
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
	if len(parts) > 1 && bl.Alternatives {
		return "one of " + strings.Join(parts, ", ")
	}
	return strings.Join(parts, " and ")
}

// openTypes are the license types read as free and open-source for the AI
// Act: the license lets anyone access, use, modify and distribute the
// model, with credit and same-terms conditions at most (Art. 53(2),
// recital 102, Guidelines C(2025) 5045 paras 78, 80 and 82). This is our
// reading. The types come from licensetype, which classifies software
// licenses. A type that is not listed never gives "likely met".
var openTypes = map[licensetype.Type]bool{
	licensetype.PublicDomain:    true,
	licensetype.Permissive:      true,
	licensetype.WeakCopyleft:    true,
	licensetype.StrongCopyleft:  true,
	licensetype.NetworkCopyleft: true,
}

// typeOf returns the license type of an identifier, or of a whole SPDX
// expression: "A OR B" has the type of the less restrictive choice, "A
// AND B" of the more restrictive one (spdx.Expression.Type). A name that
// is not an expression is unknown.
func typeOf(id string) licensetype.Type {
	if e, err := spdx.Parse(id); err == nil {
		t, _ := e.Type()
		return t
	}
	return licensetype.Of(id)
}

func permissiveType(t licensetype.Type) bool {
	return t == licensetype.Permissive || t == licensetype.PublicDomain
}

// allPermissive says whether every license of a model is a permissive
// standard license. A use policy does not count: it is not a license.
func allPermissive(ls []ownLicense) bool {
	n := 0
	for _, l := range ls {
		if !l.isLicense() {
			continue
		}
		if l.entry != nil || len(l.versions) > 0 || !permissiveType(typeOf(l.id)) {
			return false
		}
		n++
	}
	return n > 0
}

// conditions lists the conditions of the model's licenses and evaluates
// them against the profile. inherited holds the base models of a model
// that inherits, and is nil for any other model. A model inherits the
// conditions of its base models only when it has no license at all: no
// identified text, no declared license and no text that is not
// identified. An unidentified text of its own stops the inheritance: the
// scanner does not know what it says. Inherited conditions have no quote:
// the quotes of a report come from the model's own files only.
func conditions(m *Model, cat *Catalog, mine []ownLicense, inherited []base, p *Profile) {
	done := map[string]bool{}
	var out []ModelCondition
	// add lists the conditions of an entry. l is the license of the model,
	// or of its base model, that is the entry; nil when no file holds it.
	add := func(e *Entry, source, from string, l *ownLicense) {
		if done[e.Key] {
			return
		}
		done[e.Key] = true
		var clauses map[int]clause
		similar := false
		if l != nil && l.text != nil {
			clauses, similar = l.text.clauses, l.source == SourceSimilarText
		}
		var list []ModelCondition
		for i, c := range e.Conditions {
			cl := clauses[i]
			mc := ModelCondition{Condition: c, Entry: e.Key, License: e.License, Title: e.Title, Source: source, From: from}
			if source != SourceInherited {
				mc.Quote = cl.quote
			}
			switch {
			case similar && cl.quote == "":
				mc.Clause = ClauseMissing
			case cl.changed:
				mc.Clause = ClauseChanged
			}
			list = append(list, mc)
		}
		sort.SliceStable(list, func(i, j int) bool { return typeOrder(list[i].Type) < typeOrder(list[j].Type) })
		out = append(out, list...)
	}
	// policyFile returns the use policy k when it is a file among ls.
	policyFile := func(ls []ownLicense, k string) *ownLicense {
		for i := range ls {
			if pl := &ls[i]; pl.entry != nil && pl.entry.Key == k && pl.text != nil {
				return pl
			}
		}
		return nil
	}

	// The model's own licenses, each followed by the use policies it
	// incorporates. A policy that is a file of the model comes with the
	// quotes from that file; one that is not comes from the catalogue,
	// without quotes.
	for i := range mine {
		l := &mine[i]
		if l.entry == nil {
			continue
		}
		if l.entry.Role == RoleLicense {
			add(l.entry, l.source, l.from, l)
		}
		for _, k := range l.entry.Companions {
			if pl := policyFile(mine, k); pl != nil {
				add(pl.entry, pl.source, pl.from, pl)
			} else if pe := cat.Entry(k); pe != nil {
				add(pe, SourcePolicy, "incorporated by the "+l.entry.Title, nil)
			}
		}
	}
	// Then the use policies that are files of the model and that none of
	// its licenses incorporates.
	for i := range mine {
		if l := &mine[i]; l.entry != nil && l.entry.Role == RoleUsePolicy && l.text != nil {
			add(l.entry, l.source, l.from, l)
		}
	}
	// The licenses of the base models, for a model that inherits. A base
	// model of this scan passes on what its own copy holds: a clause that
	// is missing or changed there needs review here too.
	for bi := range inherited {
		b := &inherited[bi]
		from := "base model " + b.Model
		inherit := func(e *Entry, l *ownLicense) {
			add(e, SourceInherited, from, l)
			for _, k := range e.Companions {
				if pl := policyFile(b.own, k); pl != nil {
					add(pl.entry, SourceInherited, from, pl)
				} else if pe := cat.Entry(k); pe != nil {
					add(pe, SourceInherited, from, nil)
				}
			}
		}
		for i := range b.own {
			if l := &b.own[i]; l.entry != nil {
				inherit(l.entry, l)
			}
		}
		for _, k := range b.Entries {
			if e := cat.Entry(k); e != nil {
				inherit(e, nil)
			}
		}
	}

	for i := range out {
		mc := &out[i]
		if p != nil {
			mc.Result, mc.Reason = mc.Evaluate(p)
		}
		// The result of the profile holds only for the clause as
		// published. When the copy lacks the clause, or words it
		// differently, the condition needs review whatever the profile
		// says. Keep these cases after Evaluate.
		fromBase := mc.Source == SourceInherited
		switch {
		case mc.Clause == ClauseMissing && fromBase:
			mc.Result = ConditionNeedsReview
			mc.Reason = joinReasons("the clause is not in the base model's copy as published; it may have changed", mc.Reason)
		case mc.Clause == ClauseMissing:
			mc.Result = ConditionNeedsReview
			mc.Reason = joinReasons("the clause is not in this copy as published; it may have changed", mc.Reason)
		case mc.Clause == ClauseChanged && fromBase:
			mc.Result = ConditionNeedsReview
			mc.Reason = joinReasons("in the base model's copy, the sentence of this clause differs from the published text; read it for the terms", mc.Reason)
		case mc.Clause == ClauseChanged:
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
		title := mc.Title
		if mc.Source == SourceInherited {
			title += ", inherited, unconfirmed"
		}
		parts = appendUnique(parts, fmt.Sprintf("%s %s (%s)", mc.Type, result, title))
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

// How each condition type reads against the license condition of the
// open-source exemption (Guidelines C(2025) 5045, paras 78 to 86). Each
// line is our reading, with the paragraph it rests on. A feature the
// Guidelines do not name gives "needs review", never "likely met". Two
// types are absent and do not change the flag: plain attribution, which
// recital 102 allows, and governing law. Keep this table in step with
// "The EU AI Act flag" in docs/model-licenses.md.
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

// aiActByFinding lists the findings that leave open which license
// applies. Each adds a "needs review" reason: with one of them, a
// standard license among the model's own does not make the flag "likely
// met".
var aiActByFinding = []struct{ code, reason string }{
	{CodeMorePermissive, "a base model under other terms, which may still apply"},
	{CodeBaseUnknown, "a base model whose license is not fully known"},
	{CodeLabelMismatch, "the declared license and the license text name different licenses"},
	{CodeLabelsDisagree, "the declared licenses differ from each other"},
	{CodePolicyAsLicense, "the license file holds a use policy, not the license"},
}

// aiActFlag reads the model's licenses against the open-source exemption.
// inherited holds the base models of a model that inherits, and is nil
// for any other model.
func aiActFlag(m *Model, cat *Catalog, mine []ownLicense, unidentified bool, inherited []base) *AIActFlag {
	f := &AIActFlag{}
	seen := map[string]bool{}
	add := func(r AIActReason) {
		k := r.Flag + "\x00" + r.Reason
		if !seen[k] {
			seen[k] = true
			f.Reasons = append(f.Reasons, r)
		}
	}
	const unconfirmed = ", inherited from the base model, unconfirmed"
	// Conditions of catalogue entries, own or inherited.
	byEntry := map[string]bool{}
	for _, mc := range m.Conditions {
		r, ok := aiActByType[mc.Type]
		// A duty to display the license's name above a threshold is more
		// than credit to the author: it depends on the size of the
		// company.
		if mc.Type == CondAttribution && (mc.Users > 0 || mc.Revenue > 0) {
			r, ok = AIActReason{AIActNeedsReview, "a display duty above a threshold", "not named in the Guidelines"}, true
		}
		if !ok {
			continue
		}
		r.Reason = fmt.Sprintf("%s (%s)", r.Reason, mc.Title)
		if mc.Source == SourceInherited {
			r.Reason += unconfirmed
		}
		add(r)
		if r.Flag == AIActLikelyNotMet {
			byEntry[mc.Entry] = true
		}
	}
	// A custom license with no condition that reads "likely not met"
	// still needs review: the catalogue records the conditions that may
	// concern a company, not everything the text says.
	entries := map[string]*Entry{}
	isInherited := map[string]bool{}
	for _, l := range mine {
		if l.entry != nil && l.entry.Role == RoleLicense {
			entries[l.entry.Key] = l.entry
		}
	}
	for _, b := range inherited {
		for _, k := range b.Entries {
			if e := cat.Entry(k); e != nil && e.Role == RoleLicense && entries[k] == nil {
				entries[k], isInherited[k] = e, true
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
		reason := ""
		switch {
		case len(e.Conditions) == 0:
			reason = fmt.Sprintf("a custom license without recorded conditions (%s)", e.Title)
		case !byEntry[k]:
			reason = fmt.Sprintf("a custom license (%s)", e.Title)
		default:
			continue
		}
		if isInherited[k] {
			reason += unconfirmed
		}
		add(AIActReason{AIActNeedsReview, reason, "Guidelines paras 78 to 82: check access, use, modification and distribution"})
	}
	// Standard licenses.
	for _, l := range mine {
		if len(l.versions) > 0 {
			add(AIActReason{AIActNeedsReview, fmt.Sprintf("%q names %d custom license texts of the catalogue, and this copy has no text to tell which", l.named, len(l.versions)), "Guidelines paras 78 to 82: check access, use, modification and distribution"})
			continue
		}
		if l.entry != nil {
			continue
		}
		t := typeOf(l.id)
		switch {
		case openTypes[t]:
			add(AIActReason{AIActLikelyMet, fmt.Sprintf("%s, a %s license", l.id, t), "Art. 53(2); recital 102; Guidelines paras 78, 80 and 82"})
		case t == licensetype.NonCommercial:
			add(AIActReason{AIActLikelyNotMet, fmt.Sprintf("%s does not allow commercial use", l.id), "Guidelines para 83"})
		default:
			add(AIActReason{AIActNeedsReview, fmt.Sprintf("%s, a license of type %s", l.id, t), "Guidelines paras 78 to 82"})
		}
	}
	// What the scanner does not know never gives "likely met": a text that
	// is not identified, a finding that leaves open which license applies,
	// and no license at all each add a "needs review" reason.
	if unidentified {
		add(AIActReason{AIActNeedsReview, "a license text that is not identified in full", "not named in the Guidelines"})
	}
	for _, by := range aiActByFinding {
		for _, fd := range m.Findings {
			if fd.Code == by.code {
				add(AIActReason{AIActNeedsReview, by.reason + " (see " + by.code + ")", "Guidelines paras 78 to 82"})
				break
			}
		}
	}
	if len(f.Reasons) == 0 {
		add(AIActReason{AIActNeedsReview, "no license is known", "Art. 53(2)"})
	}
	// The flag is the worst of the reasons: one "likely not met" decides,
	// then one "needs review". "Likely met" needs every reason to say so.
	// There is always at least one reason.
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
