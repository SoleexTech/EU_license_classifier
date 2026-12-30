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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/internal/cyclonedx"
)

// BOMOptions configure a CycloneDX bill of materials of the models of a
// report.
type BOMOptions struct {
	// ScanStatus is an optional coverage status from the caller.
	ScanStatus string
	// SpecVersion is the CycloneDX version: "1.7" (the default) or "1.6",
	// for tools that do not read 1.7 yet.
	SpecVersion string
	// SerialNumber is the BOM's "urn:uuid:..." serial number; empty
	// leaves it out.
	SerialNumber string
	// Timestamp is when the BOM was made; the zero time leaves it out.
	Timestamp time.Time
	// ToolName and ToolVersion name the program that made the BOM.
	ToolName, ToolVersion string
	// Location rewrites the path of a model, and the path a report error
	// starts with, for example to keep the home folder out of the BOM;
	// nil writes paths as they are.
	Location func(path string) string
	// Catalog is the catalogue the report was made with, for its sources
	// and to tell use policies from licenses; nil means the embedded one.
	Catalog *Catalog
}

// The property names this package adds to the BOM. Those of the metadata
// say how the BOM was made; the others describe one model.
const (
	PropertyNotice        = "soleex:model-license:notice"
	PropertyCatalog       = "soleex:model-license:catalog:" // + the source's id
	PropertyProfile       = "soleex:model-license:profile:" // + the profile's field
	PropertyAIActReminder = "soleex:model-license:ai-act-reminder"
	PropertyError         = "soleex:model-license:error"

	PropertyStore       = "soleex:model-license:store"
	PropertyPath        = "soleex:model-license:path"
	PropertyRef         = "soleex:model-license:ref"
	PropertyDeclared    = "soleex:model-license:declared"
	PropertyText        = "soleex:model-license:text"
	PropertyCondition   = "soleex:model-license:condition"
	PropertyAIAct       = "soleex:model-license:ai-act"
	PropertyAIActReason = "soleex:model-license:ai-act-reason"
	PropertyFinding     = "soleex:model-license:finding"
	PropertyNeedsReview = "soleex:model-license:needs-review"
	// PropertyLicenseSource is set on a base model. Its value starts with
	// BaseLicense.Source ("scan" or "catalogue"). After that it says what
	// the licenses of the ancestor cannot: the alternatives, when the base
	// model is under one of several licenses and the scanner does not
	// know which; the models in between, when the license is that of the
	// base model's own base model; and what is not known of the license.
	PropertyLicenseSource = "soleex:model-license:license-source"
)

// BOM writes the models of a report as a CycloneDX bill of materials in
// JSON. Every model becomes a "machine-learning-model" component. Its
// licenses are the concluded license, when every license text of the model
// was identified, and the declared ones; its base models are pedigree
// ancestors, and its files are evidence. What CycloneDX has no field for
// (the identified texts, the conditions, the AI Act flag, the findings) is
// written as properties whose names start with "soleex:model-license:".
//
// CycloneDX 1.6 defines the licenses of a component as one of two lists:
// {license} items only, or exactly one {expression}. It cannot hold a
// concluded expression next to declared ones, or two expressions. So a 1.6
// BOM lists the concluded license alone; else the single declared value;
// else the declared values when all of them are names; else nothing. What
// is dropped is still in the declared properties. 1.7 allows any mix.
func BOM(r *Report, opts BOMOptions) ([]byte, error) {
	bom, err := cyclonedx.New(cyclonedx.Header{
		SpecVersion:  opts.SpecVersion,
		SerialNumber: opts.SerialNumber,
		Timestamp:    opts.Timestamp,
		ToolName:     opts.ToolName,
		ToolVersion:  opts.ToolVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("modellicense: %v", err)
	}
	spec := bom.SpecVersion
	cat := opts.Catalog
	if cat == nil {
		if cat, err = LoadCatalog(); err != nil {
			return nil, err
		}
	}
	location := opts.Location
	if location == nil {
		location = func(p string) string { return p }
	}

	meta := &bom.Metadata.Properties
	if opts.ScanStatus != "" {
		addProperty(meta, "soleex:scan:status", opts.ScanStatus)
	}
	addProperty(meta, PropertyNotice, Notice)
	for _, s := range cat.Sources {
		v := s.URL
		if s.SHA256 != "" {
			v += " sha256:" + s.SHA256
		}
		addProperty(meta, PropertyCatalog+s.ID, v)
	}
	*meta = append(*meta, profileProperties(r.Profile)...)
	for _, s := range r.AIActReminders {
		addProperty(meta, PropertyAIActReminder, s)
	}
	for _, e := range r.Errors {
		addProperty(meta, PropertyError, LocateError(e, location))
	}

	refs := map[string]bool{}
	for _, m := range r.Models {
		c := modelComponent(m, cat, spec, location)
		ref := c.BOMRef // a model scanned twice
		for n := 2; refs[c.BOMRef]; n++ {
			c.BOMRef = fmt.Sprintf("%s-%d", ref, n)
		}
		refs[c.BOMRef] = true
		bom.Components = append(bom.Components, c)
	}

	return bom.JSON()
}

func addProperty(ps *[]cyclonedx.Property, name, value string) {
	if value != "" {
		*ps = append(*ps, cyclonedx.Property{Name: name, Value: value})
	}
}

// profileProperties writes each fact of the profile as a property named
// after its JSON field. Facts the profile leaves unknown are left out.
func profileProperties(p *Profile) []cyclonedx.Property {
	if p == nil {
		return nil
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	var fields map[string]any
	if json.Unmarshal(b, &fields) != nil {
		return nil
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []cyclonedx.Property
	for _, k := range keys {
		var v string
		switch x := fields[k].(type) {
		case string:
			v = x
		case float64:
			v = strconv.FormatFloat(x, 'f', -1, 64)
		case bool:
			v = strconv.FormatBool(x)
		case []any:
			var parts []string
			for _, e := range x {
				parts = append(parts, fmt.Sprint(e))
			}
			v = strings.Join(parts, ", ")
		default:
			continue
		}
		out = append(out, cyclonedx.Property{Name: PropertyProfile + k, Value: v})
	}
	return out
}

// modelRef returns a stable reference for a model: the same model at the
// same place gets the same reference in every BOM.
func modelRef(m *Model) string {
	sum := sha256.Sum256([]byte(m.Store + "\x00" + m.Path + "\x00" + m.Name + "\x00" + m.Revision))
	return fmt.Sprintf("model/%s@%s", cyclonedx.Slug(m.Name), hex.EncodeToString(sum[:4]))
}

var (
	hfPart    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	gitCommit = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
)

// huggingFacePURL returns the package URL of a model in a Hugging Face
// cache, "pkg:huggingface/namespace/name@commit", when the repository has
// a namespace and the snapshot is a commit; "" otherwise.
func huggingFacePURL(m *Model) string {
	if m.Store != StoreHuggingFace || !gitCommit.MatchString(m.Revision) {
		return ""
	}
	parts := strings.Split(m.Name, "/")
	if len(parts) != 2 || !hfPart.MatchString(parts[0]) || !hfPart.MatchString(parts[1]) {
		return ""
	}
	return "pkg:huggingface/" + parts[0] + "/" + parts[1] + "@" + strings.ToLower(m.Revision)
}

func modelComponent(m *Model, cat *Catalog, spec string, location func(string) string) cyclonedx.Component {
	c := cyclonedx.Component{
		Type:     "machine-learning-model",
		BOMRef:   modelRef(m),
		Name:     m.Name,
		Version:  m.Revision,
		PURL:     huggingFacePURL(m),
		Licenses: licenseChoice(m, spec),
	}
	for _, b := range m.Lineage {
		a := cyclonedx.Component{Type: "machine-learning-model", Name: b.Model}
		var source string
		a.Licenses, source = ancestorLicenses(cat, b)
		addProperty(&a.Properties, PropertyLicenseSource, source)
		if c.Pedigree == nil {
			c.Pedigree = &cyclonedx.Pedigree{}
		}
		c.Pedigree.Ancestors = append(c.Pedigree.Ancestors, a)
	}
	if occ := occurrences(m); len(occ) > 0 {
		c.Evidence = &cyclonedx.Evidence{Occurrences: occ}
	}

	ps := &c.Properties
	addProperty(ps, PropertyStore, m.Store)
	addProperty(ps, PropertyPath, location(m.Path))
	for _, ref := range m.Refs {
		addProperty(ps, PropertyRef, ref)
	}
	for _, d := range DescribeDeclared(m.Declared) {
		addProperty(ps, PropertyDeclared, d)
	}
	for _, t := range m.Texts {
		v := t.Describe()
		if t.Error != "" {
			v += ": " + t.Error
		}
		if t.SHA256 != "" {
			v += "; sha256:" + t.SHA256
		}
		addProperty(ps, PropertyText, v)
	}
	for _, mc := range m.Conditions {
		v := mc.Type
		if mc.Result != "" {
			v += " (" + mc.Result + ")"
		}
		v += fmt.Sprintf(": %s (%s [%s], %s)", mc.Summary, mc.Title, mc.License, mc.DescribeSource())
		if mc.Reason != "" {
			v += " Why: " + mc.Reason
		}
		addProperty(ps, PropertyCondition, v)
	}
	if f := m.AIAct; f != nil {
		addProperty(ps, PropertyAIAct, f.Flag)
		for _, reason := range f.Reasons {
			v := reason.Flag + ": " + reason.Reason
			if reason.Basis != "" {
				v += " (" + reason.Basis + ")"
			}
			addProperty(ps, PropertyAIActReason, v)
		}
	}
	for _, f := range m.Findings {
		code := f.Code
		if f.Review {
			code += " (needs review)"
		}
		addProperty(ps, PropertyFinding, code+": "+f.Message)
	}
	addProperty(ps, PropertyNeedsReview, strconv.FormatBool(m.NeedsReview))
	return c
}

// allOf joins license expressions with AND. A compound expression (one
// with OR, AND or WITH) is put in parentheses.
func allOf(ids []string) string {
	if len(ids) == 1 {
		return ids[0]
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		if strings.Contains(id, " ") {
			id = "(" + id + ")"
		}
		parts[i] = id
	}
	return strings.Join(parts, " AND ")
}

// licenseItems writes licenses that all apply. When every one of them is
// an SPDX expression (spdxExpression), they become one expression, joined
// with AND; a declared expression is kept whole. When one of them is not
// (a license name, a text of the corpus that is not on the SPDX list),
// each becomes a named license: an expression must not hold a word that is
// not an identifier. Both shapes are valid in CycloneDX 1.6 and 1.7.
func licenseItems(ids []string, acknowledgement string) []cyclonedx.License {
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		if _, _, ok := spdxExpression(id); !ok {
			var out []cyclonedx.License
			for _, id := range ids {
				out = append(out, cyclonedx.License{License: &cyclonedx.NamedLicense{Name: id, Acknowledgement: acknowledgement}})
			}
			return out
		}
	}
	return []cyclonedx.License{{Expression: allOf(ids), Acknowledgement: acknowledgement}}
}

// ancestorLicenses writes the licenses of a base model, and the value of
// its license-source property.
//
// Licenses that all apply are written by licenseItems. Use policies are
// left out, as for the model itself (see concluded).
//
// Alternatives (BaseLicense.Alternatives) are the several licenses that
// a repository has published, or those of copies of the base model that
// differ: the scanner does not know which one the base model carried.
// CycloneDX can say "one of" only with an OR expression, and that would
// read as a choice the licensee may make. So alternatives are not written
// as licenses at all: the property names them.
func ancestorLicenses(cat *Catalog, b BaseLicense) ([]cyclonedx.License, string) {
	ids := baseLicenseIDs(cat, b)
	source := b.Source
	var ls []cyclonedx.License
	if b.Alternatives && len(ids) > 1 {
		source += ": one of " + strings.Join(ids, ", ")
	} else {
		ls = licenseItems(ids, "")
	}
	if source == "" {
		return ls, ""
	}
	if len(b.Via) > 0 {
		source += "; the license of its own base model " + strings.Join(b.Via, ", ")
	}
	if b.Unknown != "" {
		source += "; " + b.Unknown
	}
	return ls, source
}

// concluded returns the licenses of the model's license texts, when every
// one of them was identified in full: published texts of the catalogue
// and standard texts. kindOf decides how each text counts. A text that is
// similar, changed, only a notice, unidentified or not read leaves nothing
// to conclude, also when it is a use policy: the scanner does not know
// what it adds.
//
// Two kinds of text are left out. LICENSE-CODE licenses the code, not the
// weights. A use policy adds conditions and grants nothing: joined with
// AND it would read as a second license. Both stay in the text properties
// and in the evidence.
//
// Several texts are joined with AND (licenseItems). The scanner cannot
// tell a choice from a combination, and AND is the stricter reading.
// "Concluded" is the CycloneDX word for what the tool identified from the
// files. It is not a legal conclusion, and it stays when a label says
// something else: the label is then listed as declared, and a finding
// reports the difference.
func concluded(m *Model) []string {
	var ids []string
	add := func(id string) {
		for _, x := range ids {
			if strings.EqualFold(x, id) {
				return
			}
		}
		ids = append(ids, id)
	}
	for i := range m.Texts {
		t := &m.Texts[i]
		switch m.kindOf(t) {
		case textLicense:
			if t.Result == ResultCatalogue {
				add(t.Catalogue.License)
				continue
			}
			for _, mt := range t.Matches {
				if mt.Kind == MatchLicense {
					add(mt.License)
				}
			}
		case textSimilar, textUnknown:
			return nil
		}
	}
	return ids
}

// declared returns the declared licenses: SPDX expressions (with
// LicenseRef- names for licenses that are not on the SPDX list) and the
// names of the licenses that have no identifier. Links and the labels
// "other" and "unknown", which name no license, are left out.
func declared(m *Model) []cyclonedx.License {
	var out []cyclonedx.License
	seen := map[string]bool{}
	for _, d := range m.Declared {
		switch d.Field {
		case "license", "license_name", "general.license", "general.license.name":
		default:
			continue
		}
		mn := d.Meaning
		var l cyclonedx.License
		switch {
		case mn != nil && mn.License != "":
			l = cyclonedx.License{Expression: mn.License, Acknowledgement: cyclonedx.Declared}
		case mn != nil && (mn.Kind == LabelOther || mn.Kind == LabelUnknown):
			continue
		case strings.TrimSpace(d.Value) == "":
			continue
		default:
			l = cyclonedx.License{License: &cyclonedx.NamedLicense{Name: strings.TrimSpace(d.Value), Acknowledgement: cyclonedx.Declared}}
		}
		k := strings.ToLower(l.Expression)
		if l.License != nil {
			k = "name:" + strings.ToLower(l.License.Name)
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, l)
		}
	}
	return out
}

// licenseChoice returns the component's licenses: the concluded license
// first, then the declared ones (1.7), or what a 1.6 license choice can
// hold.
func licenseChoice(m *Model, spec string) []cyclonedx.License {
	out := licenseItems(concluded(m), cyclonedx.Concluded)
	decl := declared(m)
	if spec != "1.6" {
		return append(out, decl...)
	}
	// 1.6: exactly one expression, or named licenses only (see BOM).
	if len(out) > 0 {
		return out
	}
	if len(decl) == 1 {
		return decl
	}
	for _, l := range decl {
		if l.License == nil {
			return nil
		}
	}
	return decl
}

// occurrences lists the files the evidence was read from: the model card,
// the license texts and the weight files, by their path in the model
// folder (or the Ollama store).
func occurrences(m *Model) []cyclonedx.Occurrence {
	var out []cyclonedx.Occurrence
	seen := map[string]bool{}
	add := func(file, context string) {
		if file == "" || seen[file] {
			return
		}
		seen[file] = true
		out = append(out, cyclonedx.Occurrence{Location: file, AdditionalContext: context})
	}
	for _, d := range m.Declared {
		if d.Field == "license" || d.Field == "license_name" || d.Field == "license_link" {
			add(d.File, "model card")
		}
	}
	for _, d := range m.BaseModels {
		if d.Field == "base_model" {
			add(d.File, "model card")
		}
	}
	for _, t := range m.Texts {
		context := t.Role + " text"
		if t.Role == RoleUsePolicy {
			context = "use policy"
		}
		if t.Covers != "" {
			context += " for the " + t.Covers
		}
		add(t.File, context)
	}
	for _, f := range m.Files {
		context := "weights, " + f.Format
		if f.Note != "" {
			context += ", " + f.Note
		}
		if f.Error != "" {
			context += "; " + f.Error
		}
		add(f.File, context)
	}
	return out
}
