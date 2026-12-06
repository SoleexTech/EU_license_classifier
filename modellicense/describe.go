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

// This file words the evidence for a person. The text report of
// identify_model_license and the properties of the CycloneDX BOM use the
// same words.

// Describe says what is known of a base model's license and where it comes
// from.
func (b BaseLicense) Describe() string {
	where := "found in this scan"
	if b.Source == "catalogue" {
		where = "its published license file"
	}
	return fmt.Sprintf("%s: %s (%s)", b.Model, strings.Join(b.Licenses, ", "), where)
}

// DescribeSource says where a condition comes from.
func (c ModelCondition) DescribeSource() string {
	switch c.Source {
	case SourceText:
		return "from " + c.From
	case SourceSimilarText:
		return "from " + c.From + ", a text similar to it"
	case SourcePolicy:
		return c.From + "; this copy has no file with it"
	case SourceLabel:
		return "named by " + c.From + "; this copy has no text"
	case SourceInherited:
		return "from the " + c.From + ": inherited, unconfirmed"
	}
	return c.From
}

// DescribeDeclared describes the declared values, one line per field and
// value, with the files that declare it.
func DescribeDeclared(ds []Declared) []string {
	type key struct{ field, value string }
	var order []key
	files := map[key][]string{}
	meaning := map[key]*Meaning{}
	for _, d := range ds {
		k := key{d.Field, d.Value}
		if _, ok := files[k]; !ok {
			order = append(order, k)
			meaning[k] = d.Meaning
		}
		files[k] = append(files[k], d.File)
	}
	var out []string
	for _, k := range order {
		s := fmt.Sprintf("%s: %s", k.field, k.value)
		if mn := meaning[k]; mn != nil {
			s += " → " + mn.Describe()
		}
		fs := files[k]
		if len(fs) > 3 {
			s += fmt.Sprintf(" (%s and %d more)", strings.Join(fs[:2], ", "), len(fs)-2)
		} else {
			s += " (" + strings.Join(fs, ", ") + ")"
		}
		out = append(out, s)
	}
	return out
}

// Describe says what a declared value names.
func (mn Meaning) Describe() string {
	switch mn.Kind {
	case LabelLicense, LabelExpression:
		if mn.License == "" {
			return fmt.Sprintf("%q, a Hub label for a license that is not on the SPDX list", mn.HubName)
		}
		s := mn.License
		if mn.Title != "" {
			s += fmt.Sprintf(" (%s, a custom license in the catalogue)", mn.Title)
		}
		if mn.Type != "" {
			s += ", " + string(mn.Type)
		}
		if mn.Deprecated {
			s += ", deprecated SPDX identifier"
		}
		return s
	case LabelFamily:
		return fmt.Sprintf("%q, a family of licenses, not one license", mn.HubName)
	case LabelLicenseName:
		if len(mn.Entries) == 1 && mn.Title != "" {
			return fmt.Sprintf("%s (%s, a custom license in the catalogue)", mn.License, mn.Title)
		}
		return fmt.Sprintf("a name model cards use for %d texts in the catalogue", len(mn.Entries))
	case LabelOther:
		return "other: see license_name, license_link and the license file"
	case LabelUnknown:
		return "unknown"
	}
	return "not a Hub label or SPDX expression"
}

// Describe says what a text was identified as.
func (t Text) Describe() string {
	s := t.File
	if t.Role != "license" || t.Covers != "" {
		var parts []string
		if t.Role != "license" {
			parts = append(parts, t.Role)
		}
		if t.Covers != "" {
			parts = append(parts, "for the "+t.Covers)
		}
		s += " [" + strings.Join(parts, ", ") + "]"
	}
	var names []string
	for _, m := range t.Matches {
		if m.Kind == "copyright" {
			continue
		}
		n := m.License
		if m.Type != "" {
			n += ", " + string(m.Type)
		}
		if m.Kind != "license" {
			n += ", " + m.Kind
		}
		if m.Confidence < 1 {
			n += fmt.Sprintf(", %.2f", m.Confidence)
		}
		names = append(names, n)
	}
	switch t.Result {
	case ResultCatalogue:
		c := t.Catalogue
		s += ": " + c.Title
		if c.Version != "" {
			s += " (" + c.Version + ")"
		}
		s += " [" + c.License + "], "
		switch c.How {
		case HowExact:
			return s + "exact copy"
		case HowSameText:
			return s + "same text, other layout"
		}
		var vals []string
		for _, v := range c.Slots {
			vals = append(vals, fmt.Sprintf("%s %q", v.Name, v.Value))
		}
		return s + "template with " + strings.Join(vals, ", ")
	case ResultSimilar:
		sim := t.Similar[0]
		return fmt.Sprintf("%s: similar to %s [%s], %d of %d sentences", s, sim.Title, sim.License, sim.Matched, sim.Sentences)
	case ResultStandard:
		return s + ": " + strings.Join(names, "; ") + ", standard text"
	case ResultChanged:
		return s + ": " + strings.Join(names, "; ") + ", with changes"
	case ResultNoticeOnly:
		return s + ": notice of " + strings.Join(names, "; ")
	case ResultNotRead:
		return s + ": not read"
	}
	return s + ": " + t.Result
}
