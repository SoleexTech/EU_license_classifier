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
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SoleexTech/EU_license_classifier/internal/cyclonedx"
	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
	"github.com/SoleexTech/EU_license_classifier/spdx"
)

// The CI validates BOMs of testdata/models against the CycloneDX schemas
// (scripts/cyclonedx/validate_bom.py). These tests check what the
// BOM says, and that each license choice has a shape its version allows.

func decodeBOM(t *testing.T, b []byte) cyclonedx.BOM {
	t.Helper()
	var bom cyclonedx.BOM
	if err := json.Unmarshal(b, &bom); err != nil {
		t.Fatalf("BOM is not JSON: %v", err)
	}
	return bom
}

func componentNamed(t *testing.T, bom cyclonedx.BOM, name string) cyclonedx.Component {
	t.Helper()
	for _, c := range bom.Components {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no component %q", name)
	return cyclonedx.Component{}
}

func propertyValues(ps []cyclonedx.Property, name string) []string {
	var out []string
	for _, p := range ps {
		if p.Name == name {
			out = append(out, p.Value)
		}
	}
	return out
}

// licenseString writes a license choice compactly: "MIT/concluded",
// "name:example-terms/declared".
func licenseString(ls []cyclonedx.License) string {
	var parts []string
	for _, l := range ls {
		if l.License != nil {
			parts = append(parts, "name:"+l.License.Name+"/"+l.License.Acknowledgement)
		} else {
			parts = append(parts, l.Expression+"/"+l.Acknowledgement)
		}
	}
	return strings.Join(parts, ", ")
}

// checkLicenseChoice checks a license choice against the rules of its
// version: in 1.6 one expression or named licenses only, in 1.7 any mix.
// Every expression must be a valid SPDX expression.
func checkLicenseChoice(t *testing.T, where, spec string, ls []cyclonedx.License) {
	t.Helper()
	named := 0
	for _, l := range ls {
		if (l.License == nil) == (l.Expression == "") {
			t.Errorf("%s: an item with both or neither of license and expression: %+v", where, l)
			continue
		}
		ack := l.Acknowledgement
		if l.License != nil {
			named++
			ack = l.License.Acknowledgement
			if l.Acknowledgement != "" {
				t.Errorf("%s: acknowledgement outside the license object", where)
			}
		} else if _, err := spdx.Parse(l.Expression); err != nil {
			t.Errorf("%s: %q is not an SPDX expression: %v", where, l.Expression, err)
		}
		switch ack {
		case "", cyclonedx.Declared, cyclonedx.Concluded:
		default:
			t.Errorf("%s: acknowledgement %q", where, ack)
		}
	}
	if spec == "1.6" && named != len(ls) && len(ls) != 1 {
		t.Errorf("%s: a 1.6 license choice holds one expression or named licenses, not %s", where, licenseString(ls))
	}
}

func TestBOM(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "hub")
	const commit = "abcdef0123456789abcdef0123456789abcdef01"
	fx.HFSnapshot(t, cache, "example-org/base-model", commit, map[string][]byte{
		"README.md":         fx.Card("license: apache-2.0"),
		"LICENSE":           fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"model.safetensors": fx.Safetensors(nil),
	}, "main")
	fx.HFSnapshot(t, cache, "example-org/fine-tune", commit, map[string][]byte{
		"README.md":        fx.Card("license: apache-2.0\nbase_model: example-org/base-model"),
		"model-00001.gguf": fx.GGUF(fx.KV{Key: "general.license", Value: "apache-2.0"}),
		"model-00002.gguf": fx.GGUF(fx.KV{Key: "general.license", Value: "apache-2.0"}),
	}, "main", "v1")
	s, err := New(Options{Profile: nlProfile()})
	if err != nil {
		t.Fatal(err)
	}
	r := s.Scan(filepath.Join("testdata", "models"), cache)
	if len(r.Models) != 5 {
		t.Fatalf("%d models, want 5", len(r.Models))
	}

	when := time.Date(2026, 12, 1, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	for _, spec := range []string{"1.7", "1.6"} {
		t.Run(spec, func(t *testing.T) {
			b, err := BOM(r, BOMOptions{
				SpecVersion:  spec,
				SerialNumber: "urn:uuid:3e671687-395b-41f5-a30f-a58921a69b79",
				Timestamp:    when,
				ToolName:     "identify_model_license",
				ToolVersion:  "v0.0.0-test",
				Location:     func(p string) string { return "shown:" + filepath.Base(p) },
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("BOM:\n%s", b)
			bom := decodeBOM(t, b)
			if bom.BOMFormat != "CycloneDX" || bom.SpecVersion != spec || bom.Version != 1 ||
				bom.Schema != "http://cyclonedx.org/schema/bom-"+spec+".schema.json" ||
				bom.SerialNumber != "urn:uuid:3e671687-395b-41f5-a30f-a58921a69b79" {
				t.Errorf("header: %s %s %d %s %s", bom.BOMFormat, bom.SpecVersion, bom.Version, bom.Schema, bom.SerialNumber)
			}
			md := bom.Metadata
			if md.Timestamp != "2026-12-01T09:00:00Z" || md.Tools == nil || md.Tools.Components[0].Name != "identify_model_license" ||
				md.Tools.Components[0].Supplier.Name != "Soleex BV" {
				t.Errorf("metadata: %+v", md)
			}
			if got := propertyValues(md.Properties, PropertyNotice); len(got) != 1 || got[0] != Notice {
				t.Errorf("notice: %q", got)
			}
			if got := propertyValues(md.Properties, PropertyCatalog+"hub-labels"); len(got) != 1 || !strings.Contains(got[0], " sha256:") {
				t.Errorf("catalogue source: %q", got)
			}
			if got := propertyValues(md.Properties, PropertyProfile+"monthly_active_users"); len(got) != 1 || got[0] != "50000" {
				t.Errorf("profile users: %q", got)
			}
			if got := propertyValues(md.Properties, PropertyProfile+"places_of_use"); len(got) != 1 || got[0] != "EU" {
				t.Errorf("profile places of use: %q", got)
			}
			if got := propertyValues(md.Properties, PropertyAIActReminder); len(got) != len(aiActReminders) {
				t.Errorf("%d reminders", len(got))
			}

			refs := map[string]bool{}
			for _, c := range bom.Components {
				if c.Type != "machine-learning-model" || c.BOMRef == "" || refs[c.BOMRef] {
					t.Errorf("%s: type %q, bom-ref %q", c.Name, c.Type, c.BOMRef)
				}
				refs[c.BOMRef] = true
				checkLicenseChoice(t, c.Name, spec, c.Licenses)
				if c.Pedigree != nil {
					for _, a := range c.Pedigree.Ancestors {
						checkLicenseChoice(t, c.Name+" base "+a.Name, spec, a.Licenses)
					}
				}
				for _, p := range c.Properties {
					if !strings.HasPrefix(p.Name, "soleex:model-license:") || p.Value == "" {
						t.Errorf("%s: property %+v", c.Name, p)
					}
				}
				if got := propertyValues(c.Properties, PropertyNeedsReview); len(got) != 1 {
					t.Errorf("%s: needs-review %q", c.Name, got)
				}
			}

			mit := componentNamed(t, bom, "example-mit")
			want := "MIT/concluded, MIT/declared"
			if spec == "1.6" {
				want = "MIT/concluded"
			}
			if got := licenseString(mit.Licenses); got != want {
				t.Errorf("MIT licenses: %s, want %s", got, want)
			}
			if got := propertyValues(mit.Properties, PropertyText); len(got) != 1 || !strings.HasPrefix(got[0], "LICENSE: MIT, permissive, standard text; sha256:") {
				t.Errorf("MIT text: %q", got)
			}
			if got := propertyValues(mit.Properties, PropertyPath); len(got) != 1 || got[0] != "shown:example-mit" {
				t.Errorf("MIT path: %q", got)
			}
			if mit.Evidence == nil || len(mit.Evidence.Occurrences) != 2 || mit.Evidence.Occurrences[1].Location != "LICENSE" ||
				mit.Evidence.Occurrences[1].AdditionalContext != "license text" {
				t.Errorf("MIT evidence: %+v", mit.Evidence)
			}
			if mit.PURL != "" || mit.Version != "" {
				t.Errorf("MIT folder: purl %q, version %q", mit.PURL, mit.Version)
			}

			llama := componentNamed(t, bom, "example-llama-finetune")
			if got := licenseString(llama.Licenses); got != "LicenseRef-scancode-llama-3.1-license-2024/declared" {
				t.Errorf("Llama licenses: %s", got)
			}
			if llama.Pedigree == nil || len(llama.Pedigree.Ancestors) != 1 {
				t.Fatalf("Llama pedigree: %+v", llama.Pedigree)
			}
			base := llama.Pedigree.Ancestors[0]
			if base.Name != "meta-llama/Llama-3.1-8B-Instruct" || base.Type != "machine-learning-model" ||
				licenseString(base.Licenses) != "LicenseRef-scancode-llama-3.1-license-2024/" ||
				strings.Join(propertyValues(base.Properties, PropertyLicenseSource), ",") != "catalogue" {
				t.Errorf("Llama base: %+v", base)
			}
			conds := propertyValues(llama.Properties, PropertyCondition)
			if len(conds) != 5 || !strings.HasPrefix(conds[0], "user-threshold (does-not-apply): ") ||
				!strings.Contains(conds[0], "(Llama 3.1 Community License Agreement [LicenseRef-scancode-llama-3.1-license-2024], named by license: llama3.1 (README.md); this copy has no text) Why: 50,000 monthly active users") {
				t.Errorf("Llama conditions: %q", conds)
			}
			if got := propertyValues(llama.Properties, PropertyAIAct); len(got) != 1 || got[0] != AIActLikelyNotMet {
				t.Errorf("Llama AI Act: %q", got)
			}
			if got := propertyValues(llama.Properties, PropertyAIActReason); len(got) != 3 || !strings.HasPrefix(got[0], "likely-not-met: a user threshold") {
				t.Errorf("Llama AI Act reasons: %q", got)
			}
			if got := propertyValues(llama.Properties, PropertyFinding); len(got) != 2 ||
				!strings.HasPrefix(got[0], "label-without-text (needs review): ") || !strings.HasPrefix(got[1], "base-model: ") {
				t.Errorf("Llama findings: %q", got)
			}
			if got := propertyValues(llama.Properties, PropertyNeedsReview); got[0] != "true" {
				t.Errorf("Llama needs review: %q", got)
			}
			if ev := llama.Evidence; ev == nil || len(ev.Occurrences) != 2 || ev.Occurrences[1].AdditionalContext != "weights, safetensors" {
				t.Errorf("Llama evidence: %+v", ev)
			}

			own := componentNamed(t, bom, "example-own-terms")
			if got := licenseString(own.Licenses); got != "name:example-terms/declared" {
				t.Errorf("own terms licenses: %s", got)
			}
			if got := propertyValues(own.Properties, PropertyDeclared); len(got) != 3 || got[1] != "license_name: example-terms (README.md)" {
				t.Errorf("own terms declared: %q", got)
			}

			hfBase := componentNamed(t, bom, "example-org/base-model")
			if hfBase.Version != commit || hfBase.PURL != "pkg:huggingface/example-org/base-model@"+commit {
				t.Errorf("Hub model: version %q, purl %q", hfBase.Version, hfBase.PURL)
			}
			want = "Apache-2.0/concluded, Apache-2.0/declared"
			if spec == "1.6" {
				want = "Apache-2.0/concluded"
			}
			if got := licenseString(hfBase.Licenses); got != want {
				t.Errorf("Hub model licenses: %s, want %s", got, want)
			}
			tune := componentNamed(t, bom, "example-org/fine-tune")
			if got := propertyValues(tune.Properties, PropertyRef); strings.Join(got, ",") != "main,v1" {
				t.Errorf("fine-tune refs: %q", got)
			}
			if got := propertyValues(tune.Properties, PropertyDeclared); len(got) != 2 ||
				got[1] != "general.license: apache-2.0 → Apache-2.0, permissive (model-00001.gguf, model-00002.gguf)" {
				t.Errorf("fine-tune declared: %q", got)
			}
			if got := licenseString(tune.Licenses); got != "Apache-2.0/declared" {
				t.Errorf("fine-tune licenses: %s", got)
			}
			if p := tune.Pedigree; p == nil || len(p.Ancestors) != 1 || licenseString(p.Ancestors[0].Licenses) != "Apache-2.0/" ||
				strings.Join(propertyValues(p.Ancestors[0].Properties, PropertyLicenseSource), ",") != "scan" {
				t.Errorf("fine-tune pedigree: %+v", p)
			}
			if ev := tune.Evidence; ev == nil || len(ev.Occurrences) != 3 {
				t.Errorf("fine-tune evidence: %+v", ev)
			}
		})
	}
}

// TestBOMLicenses checks which licenses a model's component lists.
func TestBOMLicenses(t *testing.T) {
	standard := func(file string, ids ...string) Text {
		tx := Text{File: file, Role: "license", Result: ResultStandard}
		for _, id := range ids {
			tx.Matches = append(tx.Matches, TextMatch{License: id, Kind: "license", Confidence: 1})
		}
		tx.Matches = append(tx.Matches, TextMatch{License: "Copyright", Kind: "copyright", Confidence: 1})
		return tx
	}
	custom := func(file, role, id string) Text {
		return Text{File: file, Role: role, Result: ResultCatalogue, Catalogue: &CatalogueMatch{Key: id, License: id, Role: role}}
	}
	label := func(field, value string, mn *Meaning) Declared {
		return Declared{File: "README.md", Field: field, Value: value, Meaning: mn}
	}
	apache := &Meaning{Kind: LabelLicense, License: "Apache-2.0"}
	mit := &Meaning{Kind: LabelLicense, License: "MIT"}
	for _, tc := range []struct {
		name     string
		m        Model
		want17   string
		want16   string
		wantFrom string
	}{
		{
			name:   "standard text and label",
			m:      Model{Texts: []Text{standard("LICENSE", "Apache-2.0")}, Declared: []Declared{label("license", "apache-2.0", apache)}},
			want17: "Apache-2.0/concluded, Apache-2.0/declared",
			want16: "Apache-2.0/concluded",
		},
		{
			name:   "two texts: both apply",
			m:      Model{Texts: []Text{standard("LICENSE", "Apache-2.0"), custom("LICENSE-MODEL", RoleLicense, "LicenseRef-example")}},
			want17: "Apache-2.0 AND LicenseRef-example/concluded",
			want16: "Apache-2.0 AND LicenseRef-example/concluded",
		},
		{
			name:   "a text for the code and a use policy are not the model's license",
			m:      Model{Texts: []Text{withCovers(standard("LICENSE-CODE", "MIT"), "code"), custom("LICENSE", RoleLicense, "LicenseRef-example"), custom("USE_POLICY.md", RoleUsePolicy, "LicenseRef-policy")}},
			want17: "LicenseRef-example/concluded",
			want16: "LicenseRef-example/concluded",
		},
		{
			name:   "a changed text leaves nothing to conclude",
			m:      Model{Texts: []Text{standard("LICENSE", "Apache-2.0"), {File: "LICENSE-MODEL", Role: "license", Result: ResultChanged}}, Declared: []Declared{label("license", "apache-2.0", apache)}},
			want17: "Apache-2.0/declared",
			want16: "Apache-2.0/declared",
		},
		{
			name:   "a similar text leaves nothing to conclude",
			m:      Model{Texts: []Text{{File: "LICENSE", Role: "license", Result: ResultSimilar, Similar: []SimilarMatch{{Key: "x", License: "LicenseRef-x"}}}}},
			want17: "",
			want16: "",
		},
		{
			name:   "a notice only",
			m:      Model{Texts: []Text{{File: "LICENSE", Role: "license", Result: ResultNoticeOnly, Matches: []TextMatch{{License: "Apache-2.0", Kind: "notice"}}}}},
			want17: "",
			want16: "",
		},
		{
			name:   "an empty file is left out",
			m:      Model{Texts: []Text{standard("LICENSE", "MIT"), {File: "LICENSE.txt", Role: "license", Result: ResultEmpty}}},
			want17: "MIT/concluded",
			want16: "MIT/concluded",
		},
		{
			name: "two declared licenses",
			m: Model{Declared: []Declared{
				label("license", "apache-2.0", apache), label("license", "mit", mit),
				{File: "model.gguf", Field: "general.license", Value: "MIT", Meaning: mit},
			}},
			want17: "Apache-2.0/declared, MIT/declared",
			want16: "",
		},
		{
			name: "other, unknown and links name no license",
			m: Model{Declared: []Declared{
				label("license", "other", &Meaning{Kind: LabelOther}), label("license", "unknown", &Meaning{Kind: LabelUnknown}),
				label("license_name", "example-terms", nil), label("license_link", "https://example.com/terms", nil),
			}},
			want17: "name:example-terms/declared",
			want16: "name:example-terms/declared",
		},
		{
			name: "named licenses only",
			m: Model{Declared: []Declared{
				label("license", "bsd", &Meaning{Kind: LabelFamily, HubName: "BSD license family"}),
				label("license_name", "example-terms", nil),
			}},
			want17: "name:bsd/declared, name:example-terms/declared",
			want16: "name:bsd/declared, name:example-terms/declared",
		},
		{
			name: "a named license and an expression",
			m: Model{Declared: []Declared{
				label("license", "mit", mit), label("license_name", "example-terms", nil),
			}},
			want17: "MIT/declared, name:example-terms/declared",
			want16: "",
		},
		{
			name:   "an SPDX expression",
			m:      Model{Declared: []Declared{label("license", "Apache-2.0 OR MIT", &Meaning{Kind: LabelExpression, License: "Apache-2.0 OR MIT"})}},
			want17: "Apache-2.0 OR MIT/declared",
			want16: "Apache-2.0 OR MIT/declared",
		},
	} {
		m := tc.m
		got17, got16 := licenseString(licenseChoice(&m, "1.7")), licenseString(licenseChoice(&m, "1.6"))
		if got17 != tc.want17 || got16 != tc.want16 {
			t.Errorf("%s:\n1.7 %q, want %q\n1.6 %q, want %q", tc.name, got17, tc.want17, got16, tc.want16)
		}
		checkLicenseChoice(t, tc.name, "1.7", licenseChoice(&m, "1.7"))
		checkLicenseChoice(t, tc.name, "1.6", licenseChoice(&m, "1.6"))
	}
	if got := allOf([]string{"MIT", "Apache-2.0 OR GPL-2.0-only"}); got != "MIT AND (Apache-2.0 OR GPL-2.0-only)" {
		t.Errorf("allOf: %q", got)
	}
}

func withCovers(t Text, covers string) Text {
	t.Covers = covers
	return t
}

func TestHuggingFacePURL(t *testing.T) {
	const commit = "0123456789ABCDEF0123456789abcdef01234567"
	for _, tc := range []struct {
		m    Model
		want string
	}{
		{Model{Store: StoreHuggingFace, Name: "Example-Org/Model.v2_x", Revision: commit}, "pkg:huggingface/Example-Org/Model.v2_x@" + strings.ToLower(commit)},
		{Model{Store: StoreHuggingFace, Name: "gpt2", Revision: commit}, ""},           // no namespace
		{Model{Store: StoreHuggingFace, Name: "org/name", Revision: "main"}, ""},       // not a commit
		{Model{Store: StoreHuggingFace, Name: "org/name/extra", Revision: commit}, ""}, // not a repository id
		{Model{Store: StoreHuggingFace, Name: "org/na me", Revision: commit}, ""},      // not a repository id
		{Model{Store: StoreFolder, Name: "org/name", Revision: commit}, ""},            // not from the Hub
		{Model{Store: StoreOllama, Name: "registry.ollama.ai/library/llama3:8b"}, ""},  // not from the Hub
	} {
		m := tc.m
		if got := huggingFacePURL(&m); got != tc.want {
			t.Errorf("%s %s@%s: %q, want %q", m.Store, m.Name, m.Revision, got, tc.want)
		}
	}
}

func TestBOMOptions(t *testing.T) {
	if _, err := BOM(&Report{}, BOMOptions{SpecVersion: "1.5"}); err == nil || !strings.Contains(err.Error(), "1.5 is not supported") {
		t.Errorf("CycloneDX 1.5: %v", err)
	}

	// The defaults: 1.7, no serial number, timestamp or tool, paths as
	// they are. The same model scanned twice gets two references.
	m := &Model{Store: StoreFolder, Path: "/models/x", Name: "x", NeedsReview: true}
	b, err := BOM(&Report{Models: []*Model{m, m}, Errors: []string{"y: not found"}}, BOMOptions{})
	if err != nil {
		t.Fatal(err)
	}
	bom := decodeBOM(t, b)
	if bom.SpecVersion != "1.7" || bom.SerialNumber != "" || bom.Metadata.Timestamp != "" || bom.Metadata.Tools != nil {
		t.Errorf("defaults: %+v", bom)
	}
	if strings.Contains(string(b), `"serialNumber"`) || strings.Contains(string(b), `"licenses"`) || strings.Contains(string(b), `"evidence"`) {
		t.Errorf("empty fields are written:\n%s", b)
	}
	if got := propertyValues(bom.Metadata.Properties, PropertyError); len(got) != 1 || got[0] != "y: not found" {
		t.Errorf("errors: %q", got)
	}
	if len(bom.Components) != 2 || bom.Components[1].BOMRef != bom.Components[0].BOMRef+"-2" ||
		!strings.HasPrefix(bom.Components[0].BOMRef, "model/x@") {
		t.Errorf("references: %+v", bom.Components)
	}
	if got := propertyValues(bom.Components[0].Properties, PropertyPath); len(got) != 1 || got[0] != "/models/x" {
		t.Errorf("path: %q", got)
	}

	// An empty report is a BOM with no components.
	b, err = BOM(&Report{}, BOMOptions{SpecVersion: "1.6"})
	if err != nil || !strings.Contains(string(b), `"components": []`) {
		t.Errorf("empty report: %v\n%s", err, b)
	}

	// Location also rewrites the path that an error starts with.
	b, err = BOM(&Report{Models: []*Model{m}, Errors: []string{"/models/y: permission denied", "/models/z is not a folder"}},
		BOMOptions{Location: func(p string) string { return "shown:" + filepath.Base(p) }})
	if err != nil {
		t.Fatal(err)
	}
	bom = decodeBOM(t, b)
	if got := propertyValues(bom.Metadata.Properties, PropertyError); strings.Join(got, "|") != "shown:y: permission denied|shown:z is not a folder" {
		t.Errorf("errors with a location: %q", got)
	}
	if got := propertyValues(bom.Components[0].Properties, PropertyPath); len(got) != 1 || got[0] != "shown:x" {
		t.Errorf("path with a location: %q", got)
	}
}

// TestLicenseItems checks how licenses that all apply are written: as one
// expression when each of them is an SPDX expression, and as named
// licenses when one of them is not.
func TestLicenseItems(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []string
		want string
	}{
		{"nothing", nil, ""},
		{"an identifier", []string{"Apache-2.0"}, "Apache-2.0/concluded"},
		{"a LicenseRef- name", []string{"LicenseRef-Example-Open-1.0"}, "LicenseRef-Example-Open-1.0/concluded"},
		{"a deprecated identifier", []string{"GPL-3.0"}, "GPL-3.0/concluded"},
		{"a choice is kept whole", []string{"Apache-2.0 OR MIT"}, "Apache-2.0 OR MIT/concluded"},
		{"an exception is kept", []string{"GPL-2.0-only WITH Classpath-exception-2.0"}, "GPL-2.0-only WITH Classpath-exception-2.0/concluded"},
		{"several are joined with AND", []string{"MIT", "Apache-2.0 OR GPL-2.0-only"}, "MIT AND (Apache-2.0 OR GPL-2.0-only)/concluded"},
		{"a license name is not an expression", []string{"tencent-hunyuan-community"}, "name:tencent-hunyuan-community/concluded"},
		{"words are not an expression", []string{"example terms"}, "name:example terms/concluded"},
		{"one name makes them all names", []string{"MIT", "example-terms"}, "name:MIT/concluded, name:example-terms/concluded"},
	} {
		ls := licenseItems(tc.ids, cyclonedx.Concluded)
		if got := licenseString(ls); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
		checkLicenseChoice(t, tc.name, "1.7", ls)
		checkLicenseChoice(t, tc.name, "1.6", ls)
	}
}

// TestAncestorLicenses checks the licenses of a base model in the BOM, and
// its license-source property.
func TestAncestorLicenses(t *testing.T) {
	cat := testCatalog(t)
	scan := func(ids ...string) BaseLicense {
		return BaseLicense{Model: "org/x", Source: BaseFromScan, Licenses: ids}
	}
	for _, tc := range []struct {
		name         string
		b            BaseLicense
		want, source string
	}{
		{"not known", BaseLicense{Model: "org/x"}, "", ""},
		{"found in the scan", scan("Apache-2.0"), "Apache-2.0/", "scan"},
		{"a declared choice is kept whole", scan("Apache-2.0 OR MIT"), "Apache-2.0 OR MIT/", "scan"},
		{"an exception is kept", scan("GPL-2.0-only WITH Classpath-exception-2.0"), "GPL-2.0-only WITH Classpath-exception-2.0/", "scan"},
		{"licenses that all apply", scan("MIT", "Apache-2.0 OR GPL-2.0-only"), "MIT AND (Apache-2.0 OR GPL-2.0-only)/", "scan"},
		{"a license name", scan("tencent-hunyuan-community"), "name:tencent-hunyuan-community/", "scan"},
		{"a use policy is left out", scan("LicenseRef-Example-Open-1.0", "LicenseRef-Example-AUP"), "LicenseRef-Example-Open-1.0/", "scan"},
		{"one license of the catalogue", BaseLicense{Source: BaseFromCatalogue, Licenses: []string{"LicenseRef-Example-Open-1.0"}},
			"LicenseRef-Example-Open-1.0/", "catalogue"},
		// Alternatives are named in the property, not written as licenses.
		{"alternatives of the catalogue", BaseLicense{Source: BaseFromCatalogue, Licenses: []string{"LicenseRef-A", "LicenseRef-B"}, Alternatives: true},
			"", "catalogue: one of LicenseRef-A, LicenseRef-B"},
		{"copies that differ", BaseLicense{Source: BaseFromScan, Licenses: []string{"MIT", "CC-BY-NC-4.0"}, Alternatives: true, Unknown: "this scan holds 2 copies of it, under different licenses"},
			"", "scan: one of MIT, CC-BY-NC-4.0; this scan holds 2 copies of it, under different licenses"},
		{"up the chain", BaseLicense{Source: BaseFromScan, Licenses: []string{"MIT"}, Via: []string{"org/y", "org/z"}},
			"MIT/", "scan; the license of its own base model org/y, org/z"},
		{"not fully known", BaseLicense{Source: BaseFromScan, Unknown: "one of its license texts is not identified in full"},
			"", "scan; one of its license texts is not identified in full"},
	} {
		ls, source := ancestorLicenses(cat, tc.b)
		if got := licenseString(ls); got != tc.want || source != tc.source {
			t.Errorf("%s: %q, source %q; want %q, source %q", tc.name, got, source, tc.want, tc.source)
		}
		checkLicenseChoice(t, tc.name, "1.7", ls)
		checkLicenseChoice(t, tc.name, "1.6", ls)
	}

	// With the real catalogue: the repository of Grok 2 has published more
	// than one license. No license text is used here.
	r := scanHub(t, newTestScanner(t), map[string]map[string][]byte{
		"example-org/grok-tune": {"README.md": fx.Card("license: mit\nbase_model: xai-org/grok-2"), "LICENSE": mitText(t)},
	})
	m := r.Models[0]
	if len(m.Lineage) != 1 || !m.Lineage[0].Alternatives || len(m.Lineage[0].Licenses) < 2 ||
		!strings.Contains(findingOf(m, CodeMorePermissive), "is under one of ") {
		t.Fatalf("Grok 2 fine-tune: %+v, %q", m.Lineage, findingOf(m, CodeMorePermissive))
	}
	for _, spec := range []string{"1.7", "1.6"} {
		b, err := BOM(r, BOMOptions{SpecVersion: spec})
		if err != nil {
			t.Fatal(err)
		}
		base := decodeBOM(t, b).Components[0].Pedigree.Ancestors[0]
		source := propertyValues(base.Properties, PropertyLicenseSource)
		if len(base.Licenses) != 0 || len(source) != 1 || source[0] != "catalogue: one of "+strings.Join(m.Lineage[0].Licenses, ", ") {
			t.Errorf("%s: Grok 2 as a base model: %s, %q", spec, licenseString(base.Licenses), source)
		}
	}
}

// TestHandBuiltTexts: a report that no scan made may hold a text whose
// result names no catalogue entry. It must not stop the program, and it
// must not pass as identified.
func TestHandBuiltTexts(t *testing.T) {
	cat := testCatalog(t)
	m := &Model{Store: StoreFolder, Path: "models/x", Name: "x", Texts: []Text{
		{File: "LICENSE", Role: "license", Result: ResultCatalogue},
		{File: "LICENSE-MODEL", Role: "license", Result: ResultSimilar},
	}}
	r := &Report{Models: []*Model{m}}
	check(m, cat)
	assess(r, cat, nlProfile())
	if got := codes(m); got != "text-without-label !unidentified-text !unidentified-text" || !m.NeedsReview {
		t.Errorf("findings %q, needs review %v", got, m.NeedsReview)
	}
	if m.AIAct.Flag != AIActNeedsReview || reasonsOf(m) != "needs-review: a license text that is not identified in full" {
		t.Errorf("AI Act %s\n%s", m.AIAct.Flag, reasonsOf(m))
	}
	for _, spec := range []string{"1.7", "1.6"} {
		b, err := BOM(r, BOMOptions{SpecVersion: spec, Catalog: cat})
		if err != nil {
			t.Fatal(err)
		}
		c := decodeBOM(t, b).Components[0]
		if len(c.Licenses) != 0 || strings.Join(propertyValues(c.Properties, PropertyText), "|") != "LICENSE: catalogue|LICENSE-MODEL: similar" {
			t.Errorf("%s: licenses %s, texts %q", spec, licenseString(c.Licenses), propertyValues(c.Properties, PropertyText))
		}
	}

	// Evaluate with no profile knows nothing.
	c := Condition{Type: CondUserThreshold, When: WhenAlways, Users: 10}
	if result, reason := c.Evaluate(nil); result != ConditionNeedsReview || reason != "monthly active users unknown" {
		t.Errorf("Evaluate(nil): %s (%s)", result, reason)
	}
}
