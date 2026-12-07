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
	"strings"

	"github.com/SoleexTech/EU_license_classifier/licensetype"
	"github.com/SoleexTech/EU_license_classifier/spdx"
)

// This file says what a declared license value names: a label of the
// Hugging Face Hub, a license name that model cards use, or an SPDX
// expression.

// What a declared value can be. The first block holds the kinds of a Hub
// label; the second holds the kinds Resolve and ResolveName give to a
// value that is not a Hub label.
const (
	// LabelLicense names one license, on the SPDX list or not.
	LabelLicense = "license"
	// LabelFamily names a family of licenses ("bsd", "gpl", "cc") without
	// saying which one.
	LabelFamily = "family"
	// LabelOther is "other": the model card names the license in
	// license_name and license_link, and the text should be in a LICENSE
	// file.
	LabelOther = "other"
	// LabelUnknown is "unknown".
	LabelUnknown = "unknown"
)

const (
	// LabelLicenseName is a license_name value that is not a Hub label,
	// but that published model cards use for texts of the catalogue
	// ("qwen", "modified-mit").
	LabelLicenseName = "license-name"
	// LabelExpression is a valid SPDX license expression that is not a Hub
	// label, such as "Apache-2.0 OR MIT".
	LabelExpression = "spdx-expression"
	// LabelNotListed is a value that is neither a Hub label nor a valid SPDX
	// expression.
	LabelNotListed = "not-listed"
)

// Meaning says what a declared license value names.
type Meaning struct {
	// Kind is one of the Label* constants.
	Kind string `json:"kind"`
	// License is the SPDX expression or LicenseRef- name the value stands
	// for, if any.
	License string `json:"license,omitempty"`
	// Type is the license type of License, from the licensetype package.
	Type licensetype.Type `json:"type,omitempty"`
	// HubName is the Hub's full name for a Hub label.
	HubName string `json:"hub_name,omitempty"`
	// Deprecated is true when License uses a deprecated SPDX identifier.
	Deprecated bool `json:"deprecated,omitempty"`
	// Title is the title of the catalogue entry License names, for a
	// custom model license.
	Title string `json:"title,omitempty"`
	// Entries are the keys of the catalogue entries a license name stands
	// for (LabelLicenseName).
	Entries []string `json:"entries,omitempty"`
}

// Resolve says what a license value from a model card or a GGUF header
// names, by the embedded catalogue.
func Resolve(value string) Meaning {
	c, err := LoadCatalog()
	if err != nil {
		c = &Catalog{}
	}
	return c.Resolve(value)
}

// Resolve says what a license value from a model card or a GGUF header
// names. A Hub label is looked up first, case ignored; otherwise the value
// is read as an SPDX expression.
func (c *Catalog) Resolve(value string) Meaning {
	v := strings.TrimSpace(value)
	if h, ok := c.hubByLabel[strings.ToLower(v)]; ok {
		m := Meaning{Kind: h.Kind, License: h.License, HubName: h.Name, Deprecated: h.Deprecated}
		// A custom license of the catalogue has no type here: its
		// conditions say what it allows.
		if e := c.byLicense[strings.ToLower(h.License)]; h.License != "" && e != nil {
			m.Title = e.Title
		} else if h.License != "" {
			m.Type = licensetype.Of(h.License)
		}
		return m
	}
	e, deprecated, ok := spdxExpression(v)
	if !ok {
		return Meaning{Kind: LabelNotListed}
	}
	t, _ := e.Type()
	return Meaning{Kind: LabelExpression, License: e.String(), Type: t, Deprecated: deprecated}
}

// spdxExpression reads s as an SPDX license expression. It is one when it
// parses and every identifier is on the SPDX License List or is a
// LicenseRef- name. The parser alone accepts any word as an identifier,
// so a license name such as "example-terms" parses but is not an
// expression. A deprecated identifier (GPL-3.0) is still valid.
//
// spdx.Expression.Check reports problems as text. The deprecations are
// told from the others by the word "deprecated": keep that in step with
// Check.
func spdxExpression(s string) (e *spdx.Expression, deprecated, ok bool) {
	if strings.TrimSpace(s) == "" {
		return nil, false, false
	}
	parsed, err := spdx.Parse(s)
	if err != nil {
		return nil, false, false
	}
	checked, problems := parsed.Check()
	for _, p := range problems {
		if !strings.Contains(p, "deprecated") {
			return nil, false, false
		}
	}
	return checked, len(problems) > 0, true
}

// ResolveName says what a license name from a model card (license_name)
// or a GGUF header (general.license.name) names: a Hub label, a name the
// catalogue knows from model cards, or nothing (LabelNotListed).
func (c *Catalog) ResolveName(value string) Meaning {
	v := strings.ToLower(strings.TrimSpace(value))
	if _, ok := c.hubByLabel[v]; ok {
		return c.Resolve(value)
	}
	es := c.byLicenseName[v]
	if len(es) == 0 {
		return Meaning{Kind: LabelNotListed}
	}
	m := Meaning{Kind: LabelLicenseName, License: es[0].License, Title: es[0].Title}
	for _, e := range es {
		m.Entries = append(m.Entries, e.Key)
		if e.License != m.License {
			m.License = ""
		}
		if e.Title != m.Title {
			m.Title = ""
		}
	}
	return m
}
