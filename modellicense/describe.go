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

// Notice goes with every report and every BOM. No wording of a report may
// say more: the scanner does not find that a model complies with anything.
const Notice = "The result is input for a human review, not legal advice."

// Describe says what is known of a base model's license and where it comes
// from.
func (b BaseLicense) Describe() string {
	licenses := strings.Join(b.Licenses, ", ")
	switch {
	case len(b.Licenses) == 0:
		licenses = "license not known"
	case b.Alternatives && len(b.Licenses) > 1:
		licenses = "one of " + licenses
	}
	if w := b.where(); w != "" {
		return fmt.Sprintf("%s: %s (%s)", b.Model, licenses, w)
	}
	return b.Model + ": " + licenses
}

// where says where the license of a base model was found, and what is not
// known of it. Describe and the findings of the lineage use the same
// words.
func (b BaseLicense) where() string {
	var parts []string
	if len(b.Via) > 0 {
		parts = append(parts, "the license of its own base model "+strings.Join(b.Via, ", "))
	}
	switch b.Source {
	case BaseFromScan:
		parts = append(parts, "found in this scan")
	case BaseFromCatalogue:
		parts = append(parts, "its published license file")
	}
	if b.Unknown != "" {
		parts = append(parts, b.Unknown)
	}
	return strings.Join(parts, "; ")
}

// LocateError rewrites the path that a report error starts with, as
// BOMOptions.Location rewrites the path of a model. The errors of a
// Report start with the path as it was given to Scan, which may hold the
// home folder; a BOM and a text report show it as they show model paths.
//
// The scanner writes an error as the path and what is wrong with it:
// "PATH: permission denied", "PATH is not a folder", "PATH changed while
// it was being opened; not read", "PATH does not match its digest; not
// read" (fileError and Scanner.Scan). The path ends before the first of
// these words. When the path itself holds one of them, only its first
// part is rewritten; the message is never cut. A message with none of
// them is returned as it is.
func LocateError(msg string, location func(path string) string) string {
	if location == nil {
		return msg
	}
	end := -1
	for _, sep := range []string{": ", " is ", " changed while ", " does not match "} {
		if i := strings.Index(msg, sep); i > 0 && (end < 0 || i < end) {
			end = i
		}
	}
	if end < 0 {
		return msg
	}
	return location(msg[:end]) + msg[end:]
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

// titled names the entry by its title and, if it has one, its version.
func (c *CatalogueMatch) titled() string {
	if c.Version != "" {
		return c.Title + " (" + c.Version + ")"
	}
	return c.Title
}

// slotValues lists the values a file gives to the slots of a template.
func (c *CatalogueMatch) slotValues() string {
	var vals []string
	for _, v := range c.Slots {
		vals = append(vals, fmt.Sprintf("%s %q", v.Name, v.Value))
	}
	return strings.Join(vals, ", ")
}

// Describe says what a text was identified as.
func (t Text) Describe() string {
	s := t.File
	if t.Role != RoleLicense || t.Covers != "" {
		var parts []string
		if t.Role != RoleLicense {
			parts = append(parts, t.Role)
		}
		if t.Covers != "" {
			parts = append(parts, "for the "+t.Covers)
		}
		s += " [" + strings.Join(parts, ", ") + "]"
	}
	var names []string
	for _, m := range t.Matches {
		if m.Kind == MatchCopyright {
			continue
		}
		n := m.License
		if m.Type != "" {
			n += ", " + string(m.Type)
		}
		if m.Kind != MatchLicense {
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
		if c == nil {
			// Not from a scan: there is no entry to name.
			break
		}
		s += ": " + c.titled() + " [" + c.License + "], "
		switch c.How {
		case HowExact:
			return s + "exact copy"
		case HowSameText:
			return s + "same text, other layout"
		}
		return s + "template with " + c.slotValues()
	case ResultSimilar:
		if len(t.Similar) == 0 {
			break
		}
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
