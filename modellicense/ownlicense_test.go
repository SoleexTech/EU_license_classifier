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
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// These tests check which texts and labels count as the license of a
// model. The rule: what the scanner does not know never gives "likely
// met" or "identified". It needs review.

// openConditions lists the conditions of the example license as
// conditionsOf writes them, for a source.
func openConditions(source string) []string {
	var out []string
	for _, typ := range []string{CondUserThreshold, CondUsePolicy, CondOutputUse, CondAttribution, CondGoverningLaw} {
		out = append(out, "example-open-1.0 "+typ+" "+source)
	}
	return out
}

// TestOwnLicense scans one model per case, with the example catalogue.
func TestOwnLicense(t *testing.T) {
	s, err := New(Options{Catalog: testCatalog(t)})
	if err != nil {
		t.Fatal(err)
	}
	mit := mitText(t)
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	gguf := fx.GGUF(fx.KV{Key: "general.license", Value: "mit"})
	policyFromText := []string{"example-aup territory " + SourceText}
	r := scanHub(t, s, map[string]map[string][]byte{
		"example-org/unknown-policy":    {"README.md": fx.Card("license: mit"), "LICENSE": mit, "USE_POLICY.md": []byte(ownTerms)},
		"example-org/unknown-for-code":  {"README.md": fx.Card("license: mit"), "LICENSE": mit, "LICENSE-CODE": []byte(ownTerms)},
		"example-org/custom-for-code":   {"LICENSE-CODE": []byte(exampleLicense)},
		"example-org/standard-for-code": {"README.md": fx.Card("license: example-open"), "LICENSE": []byte(exampleLicense), "LICENSE-CODE": mit},
		"example-org/code-only":         {"LICENSE-CODE": mit},
		"example-org/label-and-code":    {"README.md": fx.Card("license: mit"), "LICENSE-CODE": mit},
		"example-org/empty-file":        {"config.json": []byte(`{}`), "LICENSE": nil},
		"example-org/label-and-policy":  {"README.md": fx.Card("license: example-open"), "USE_POLICY.md": []byte(examplePolicy)},
		"example-org/policy-as-license": {"README.md": fx.Card("license: mit"), "LICENSE": []byte(examplePolicy)},
		"example-org/policy-only":       {"LICENSE": []byte(examplePolicy)},
		"example-org/one-file":          {"README.md": fx.Card("license: mit")},
		"example-org/two-files":         {"README.md": fx.Card("license: mit"), "model.gguf": gguf},
		"example-org/labels-disagree":   {"README.md": fx.Card("license: apache-2.0"), "model.gguf": gguf},
		"example-org/mismatch":          {"README.md": fx.Card("license: mit"), "LICENSE": apache},
	})
	for _, tc := range []struct {
		name, findings, flag string
		conditions           []string
		// licenses is the license choice of a CycloneDX 1.7 BOM.
		licenses string
		// reasons must each be a reason of the AI Act flag; noReason must
		// not be part of any.
		reasons  []string
		noReason string
		// messages maps a finding to words its message must hold.
		messages map[string]string
	}{
		// A text that is not identified is unknown, whatever its file is
		// called: no "likely met", and nothing concluded.
		{
			name: "example-org/unknown-policy", findings: "!unidentified-text", flag: AIActNeedsReview, licenses: "MIT/declared",
			reasons: []string{"likely-met: MIT, a permissive license", "needs-review: a license text that is not identified in full"},
		},
		{
			name: "example-org/unknown-for-code", findings: "!unidentified-text", flag: AIActNeedsReview, licenses: "MIT/declared",
			reasons: []string{"needs-review: a license text that is not identified in full"},
		},
		// A custom model license counts, also in a file named for the code.
		{
			name: "example-org/custom-for-code", findings: "text-without-label !custom-license use-policy-not-included", flag: AIActLikelyNotMet,
			conditions: append(openConditions(SourceText), "example-aup territory "+SourcePolicy),
			licenses:   "LicenseRef-Example-Open-1.0/concluded",
		},
		// A standard license for the code is not the license of the weights.
		{
			name: "example-org/standard-for-code", findings: "!custom-license use-policy-not-included", flag: AIActLikelyNotMet,
			conditions: append(openConditions(SourceText), "example-aup territory "+SourcePolicy),
			licenses:   "LicenseRef-Example-Open-1.0/concluded, LicenseRef-Example-Open-1.0/declared",
			noReason:   "MIT",
		},
		// So a model with only that file has no license, and says why.
		{
			name: "example-org/code-only", findings: "!no-license", flag: AIActNeedsReview,
			reasons:  []string{"needs-review: no license is known"},
			messages: map[string]string{CodeNoLicense: "no license file of the model was found: LICENSE-CODE covers the code"},
		},
		{
			name: "example-org/label-and-code", findings: "!label-without-text", flag: AIActLikelyMet, licenses: "MIT/declared",
			messages: map[string]string{CodeLabelOnly: "no license file of the model (LICENSE-CODE covers the code)"},
		},
		// An empty license file is no license either.
		{
			name: "example-org/empty-file", findings: "text-without-label !unidentified-text !no-license", flag: AIActNeedsReview,
			reasons:  []string{"needs-review: no license is known"},
			messages: map[string]string{CodeNoLicense: "no license of the model is known"},
		},
		// A use-policy file does not say what the license is: the label is
		// still read, and gives the conditions of the license.
		{
			name: "example-org/label-and-policy", findings: "!label-without-text", flag: AIActLikelyNotMet,
			conditions: append(openConditions(SourceLabel), policyFromText...),
			licenses:   "LicenseRef-Example-Open-1.0/declared",
		},
		// A use policy in a file named LICENSE is not the license.
		{
			name: "example-org/policy-as-license", findings: "!label-without-text !use-policy-as-license", flag: AIActLikelyNotMet,
			conditions: policyFromText, licenses: "MIT/declared",
			reasons: []string{"needs-review: the license file holds a use policy, not the license (see use-policy-as-license)"},
			messages: map[string]string{
				CodeLabelOnly:       "no license file of the model (LICENSE is a use policy)",
				CodePolicyAsLicense: "LICENSE is the Example Acceptable Use Policy, an exact copy: a use policy, not a license",
			},
		},
		{
			name: "example-org/policy-only", findings: "!no-license !use-policy-as-license", flag: AIActLikelyNotMet,
			conditions: policyFromText,
			messages:   map[string]string{CodeNoLicense: "no license file of the model was found: LICENSE is a use policy"},
		},
		// One file is the subject of the message when it declares every
		// value; values from several files belong to the model.
		{
			name: "example-org/one-file", findings: "!label-without-text", flag: AIActLikelyMet, licenses: "MIT/declared",
			messages: map[string]string{CodeLabelOnly: `README.md declares "mit" (README.md), but this copy has no license file;`},
		},
		{
			name: "example-org/two-files", findings: "!label-without-text", flag: AIActLikelyMet, licenses: "MIT/declared",
			messages: map[string]string{CodeLabelOnly: `the model declares "mit" (README.md), "mit" (model.gguf), but`},
		},
		// Two permissive licenses that disagree leave open which one
		// applies. The concluded license of the BOM stays.
		{
			name: "example-org/labels-disagree", findings: "!label-without-text !labels-disagree", flag: AIActNeedsReview,
			licenses: "Apache-2.0/declared, MIT/declared",
			reasons:  []string{"likely-met: MIT, a permissive license", "needs-review: the declared licenses differ from each other (see labels-disagree)"},
		},
		{
			name: "example-org/mismatch", findings: "!label-text-mismatch", flag: AIActNeedsReview,
			licenses: "Apache-2.0/concluded, MIT/declared",
			reasons: []string{"likely-met: Apache-2.0, a permissive license",
				"needs-review: the declared license and the license text name different licenses (see label-text-mismatch)"},
		},
	} {
		m := modelNamed(t, r, tc.name)
		if got := codes(m); got != tc.findings {
			t.Errorf("%s: findings %q, want %q", tc.name, got, tc.findings)
		}
		if !m.NeedsReview {
			t.Errorf("%s: needs no review", tc.name)
		}
		if m.AIAct == nil || m.AIAct.Flag != tc.flag {
			t.Errorf("%s: AI Act flag %+v, want %s", tc.name, m.AIAct, tc.flag)
		}
		if got := conditionsOf(m); strings.Join(got, "\n") != strings.Join(tc.conditions, "\n") {
			t.Errorf("%s: conditions\n%s\nwant\n%s", tc.name, strings.Join(got, "\n"), strings.Join(tc.conditions, "\n"))
		}
		if got := licenseString(licenseChoice(m, "1.7")); got != tc.licenses {
			t.Errorf("%s: licenses %q, want %q", tc.name, got, tc.licenses)
		}
		got := "\n" + reasonsOf(m) + "\n"
		for _, want := range tc.reasons {
			if !strings.Contains(got, "\n"+want+"\n") {
				t.Errorf("%s: no reason %q in%s", tc.name, want, got)
			}
		}
		if tc.noReason != "" && strings.Contains(got, tc.noReason) {
			t.Errorf("%s: a reason names %q:%s", tc.name, tc.noReason, got)
		}
		for code, want := range tc.messages {
			if msg := findingOf(m, code); !strings.Contains(msg, want) {
				t.Errorf("%s: %s says %q, want %q", tc.name, code, msg, want)
			}
		}
	}

	// The quote of a policy comes from the model's own file.
	policy := findCondition(t, modelNamed(t, r, "example-org/label-and-policy"), CondTerritory)
	if !strings.Contains(policy.Quote, "principal place of business in the European Union") {
		t.Errorf("policy quote %q", policy.Quote)
	}
}

// TestKindOf checks the one function that says how a text counts.
func TestKindOf(t *testing.T) {
	entry := func(role string) *CatalogueMatch {
		return &CatalogueMatch{Key: "x", License: "LicenseRef-x", Role: role}
	}
	similar := []SimilarMatch{{Key: "x", License: "LicenseRef-x"}}
	for _, tc := range []struct {
		name  string
		t     Text
		want  textKind
		holds bool
	}{
		{name: "standard license", t: Text{Role: "license", Result: ResultStandard}, want: textLicense, holds: true},
		{name: "standard license for the code", t: Text{Role: "license", Covers: "code", Result: ResultStandard}, want: textForCode},
		{name: "custom license for the code", t: Text{Role: "license", Covers: "code", Result: ResultCatalogue, Catalogue: entry(RoleLicense)}, want: textLicense, holds: true},
		{name: "unidentified text for the code", t: Text{Role: "license", Covers: "code", Result: ResultUnidentified}, want: textUnknown, holds: true},
		{name: "policy file", t: Text{Role: "use-policy", Result: ResultCatalogue, Catalogue: entry(RoleUsePolicy)}, want: textPolicy},
		{name: "policy in a license file", t: Text{Role: "license", Result: ResultCatalogue, Catalogue: entry(RoleUsePolicy)}, want: textPolicy},
		{name: "license in a policy file", t: Text{Role: "use-policy", Result: ResultCatalogue, Catalogue: entry(RoleLicense)}, want: textLicense, holds: true},
		{name: "unidentified policy", t: Text{Role: "use-policy", Result: ResultUnidentified}, want: textUnknown},
		{name: "similar text", t: Text{Role: "license", Result: ResultSimilar, Similar: similar}, want: textSimilar, holds: true},
		{name: "changed text", t: Text{Role: "license", Result: ResultChanged}, want: textUnknown, holds: true},
		{name: "notice in a license file", t: Text{Role: "license", Result: ResultNoticeOnly}, want: textUnknown, holds: true},
		{name: "file not read", t: Text{Role: "license", Result: ResultNotRead}, want: textUnknown, holds: true},
		{name: "empty license file", t: Text{Role: "license", Result: ResultEmpty}, want: textSilent, holds: true},
		{name: "NOTICE file", t: Text{Role: "notice", Result: ResultUnidentified}, want: textSilent},
		// Texts that no scan makes: they must not pass as identified.
		{name: "catalogue result without an entry", t: Text{Role: "license", Result: ResultCatalogue}, want: textUnknown, holds: true},
		{name: "similar result without an entry", t: Text{Role: "license", Result: ResultSimilar}, want: textUnknown, holds: true},
	} {
		m := Model{Store: StoreFolder}
		tx := tc.t
		if got := m.kindOf(&tx); got != tc.want {
			t.Errorf("%s: kind %d, want %d", tc.name, got, tc.want)
		}
		if got := m.holdsLicense(&tx); got != tc.holds {
			t.Errorf("%s: holds the license %v, want %v", tc.name, got, tc.holds)
		}
	}
}

// TestLabelOfSeveralTexts uses the real catalogue: a declared value that
// stands for several texts gives conditions only when they all set the same
// terms. No license text is used; the models only declare labels.
func TestLabelOfSeveralTexts(t *testing.T) {
	r := scanHub(t, newTestScanner(t), map[string]map[string][]byte{
		// Two texts with different terms: one caps revenue, the other does
		// not.
		"example-org/grok-label": {"README.md": fx.Card("license: grok2-community")},
		// Two texts with the same terms.
		"example-org/glm-label":    {"README.md": fx.Card("license: other\nlicense_name: glm-5.3")},
		"example-org/llama2-label": {"README.md": fx.Card("license: llama2")},
	})

	grok := modelNamed(t, r, "example-org/grok-label")
	if len(grok.Conditions) != 0 || grok.AIAct.Flag != AIActNeedsReview ||
		reasonsOf(grok) != `needs-review: "grok2-community" names 2 custom license texts of the catalogue, and this copy has no text to tell which` {
		t.Errorf("grok2-community: %v, %s\n%s", conditionsOf(grok), grok.AIAct.Flag, reasonsOf(grok))
	}
	for name, entry := range map[string]string{"example-org/glm-label": "zai-glm-5.3", "example-org/llama2-label": "meta-llama-2"} {
		m := modelNamed(t, r, name)
		if len(m.Conditions) == 0 || m.AIAct.Flag != AIActLikelyNotMet {
			t.Errorf("%s: %v, %s", name, conditionsOf(m), m.AIAct.Flag)
		}
		for _, c := range m.Conditions {
			if c.Source == SourceLabel && c.Entry != entry {
				t.Errorf("%s: condition of %s, want %s", name, c.Entry, entry)
			}
		}
	}

	cat, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]struct {
		entries int
		same    bool
	}{
		"LicenseRef-xAI-Grok-2-Community":            {2, false},
		"licenseref-zai-glm-5.3":                     {2, true},
		"LicenseRef-scancode-llama-2-license-2023":   {2, true},
		"LicenseRef-Tencent-Hunyuan-Community":       {5, false},
		"LicenseRef-scancode-llama-3.1-license-2024": {1, true},
		"MIT": {0, true},
	} {
		es := cat.entriesOfLicense(id)
		if len(es) != want.entries || (len(es) > 0 && sameTerms(es) != want.same) {
			t.Errorf("%s: %d entries, same terms %v; want %d, %v", id, len(es), len(es) > 0 && sameTerms(es), want.entries, want.same)
		}
	}
}

func TestNestedStandardLicenseScope(t *testing.T) {
	s := newTestScanner(t)
	mit := fx.Text(t, "License/MIT/pristine.txt")
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	for _, tc := range []struct {
		name, file        string
		extra             map[string][]byte
		finding, licenses string
	}{
		{"vendored", "vendor/lib/LICENSE", nil, CodeNoLicense, ""},
		{"python", "app/LICENSE", map[string][]byte{"app/main.py": []byte("# SPDX-License-Identifier: MIT\n")}, CodeNoLicense, ""},
		{"go", "tools/helper/LICENSE", map[string][]byte{"tools/helper/main.go": []byte("package main\n")}, CodeNoLicense, ""},
		{"mixed", "tools/helper/LICENSE", map[string][]byte{"tools/helper/main.go": []byte("package main\n"), "tools/helper/helper.py": []byte("# helper\n")}, CodeNoLicense, ""},
		{"matching label", "sub/LICENSE", map[string][]byte{"README.md": fx.Card("license: mit")}, CodeLabelOnly, "MIT/declared"},
		{"other root license", "sub/LICENSE", map[string][]byte{"LICENSE": apache}, "", "Apache-2.0/concluded"},
		{"explicit model", "terms/LICENSE-MODEL", nil, "", "MIT/concluded"},
		{"explicit weights", "terms/WEIGHTS-LICENSE.txt", nil, "", "MIT/concluded"},
		{"substring", "tools/license-modeling.txt", nil, CodeNoLicense, ""},
		{"model code", "app/LICENSE-MODEL-CODE", nil, CodeNoLicense, ""},
		{"helper product", "tools/model-server/LICENSE-model-server", nil, CodeNoLicense, ""},
		{"negative", "tools/LICENSE-NOT-FOR-WEIGHTS", nil, CodeNoLicense, ""},
		{"root negative", "LICENSE-NOT-FOR-WEIGHTS", nil, CodeNoLicense, ""},
		{"root product", "LICENSE-model-server", nil, CodeNoLicense, ""},
		{"unknown extension", "tools/LICENSE-MODEL.bak", nil, CodeNoLicense, ""},
		{"compound extension", "tools/WEIGHTS-LICENSE.txt.old", nil, CodeNoLicense, ""},
		{"ambiguous plus declared", "tools/LICENSE-model-server", map[string][]byte{"README.md": fx.Card("license: mit")}, CodeLabelOnly, "MIT/declared"},
		{"ambiguous plus root", "tools/LICENSE-model-server", map[string][]byte{"LICENSE": apache}, "", "Apache-2.0/concluded"},
		{"mixed case", "terms/MoDeL_LiCeNcE.MD", nil, "", "MIT/concluded"},
		{"copying", "terms/COPYING.weights", nil, "", "MIT/concluded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string][]byte{"model.safetensors": fx.Safetensors(nil), tc.file: mit}
			for k, v := range tc.extra {
				files[k] = v
			}
			fx.WriteFiles(t, dir, files)
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != 1 {
				t.Fatalf("models %v errors %v", modelNames(r), r.Errors)
			}
			m := r.Models[0]
			found := false
			for _, txt := range m.Texts {
				if txt.File == tc.file && txt.Result == ResultStandard {
					found = true
				}
			}
			if !found {
				t.Fatalf("lost evidence %v", summarise(m))
			}
			if m.NeedsReview != (tc.finding != "") || (tc.finding != "" && !strings.Contains(findingOf(m, tc.finding), tc.file)) {
				t.Errorf("findings %v", m.Findings)
			}
			if tc.finding == CodeNoLicense && (m.AIAct == nil || m.AIAct.Flag != AIActNeedsReview) {
				t.Errorf("assessment %v", m.AIAct)
			}
			if got := licenseString(licenseChoice(m, "1.7")); got != tc.licenses {
				t.Errorf("licenses %q want %q", got, tc.licenses)
			}
			if tc.finding == CodeNoLicense && len(licenseChoice(m, "1.6")) != 0 {
				t.Error("unexpected concluded license in 1.6")
			}
		})
	}
}

func TestLicenseLayerScope(t *testing.T) {
	// Only an Ollama manifest gives a generic blob path model scope.
	layer := Text{File: "blobs/sha256-example", Role: RoleLicense, Result: ResultStandard}
	for _, store := range []string{StoreOllama, StoreFolder, StoreHuggingFace} {
		m := Model{Store: store}
		if m.holdsLicense(&layer) != (store == StoreOllama) {
			t.Errorf("unexpected license scope for %s", store)
		}
	}
}
