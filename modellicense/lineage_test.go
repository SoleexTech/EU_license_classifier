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
	"path/filepath"
	"sort"
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// These tests check what a model takes from its base models.

func TestBaseModelKey(t *testing.T) {
	for in, want := range map[string]string{
		"Example-Org/Base":                         "example-org/base",
		"https://huggingface.co/Example-Org/Base/": "example-org/base",
		" base-folder ":                            "base-folder",
		"a/b/c":                                    "",
		"two words":                                "",
		"C:/models/base":                           "",
		"/name":                                    "",
		"":                                         "",
	} {
		if got := baseModelKey(in); got != want {
			t.Errorf("baseModelKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestBaseUnderOtherTerms checks when the base model's license calls for a
// review of a model that has its own. It uses the real catalogue; the
// models declare labels or ship SPDX texts.
func TestBaseUnderOtherTerms(t *testing.T) {
	mit := mitText(t)
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	r := scanHub(t, newTestScanner(t), map[string]map[string][]byte{
		"example-org/gpl-base":    {"README.md": fx.Card("license: gpl-3.0")},
		"example-org/nc-base":     {"README.md": fx.Card("license: cc-by-nc-4.0")},
		"example-org/apache-base": {"README.md": fx.Card("license: apache-2.0"), "LICENSE": apache},
		"example-org/choice-base": {"README.md": fx.Card("license: Apache-2.0 OR MIT")},

		"example-org/mpl-on-llama":     {"README.md": fx.Card("license: mpl-2.0\nbase_model: meta-llama/Llama-3.1-8B-Instruct"), "LICENSE": fx.Text(t, "License/MPL-2.0/pristine.txt")},
		"example-org/mit-on-gpl":       {"README.md": fx.Card("license: mit\nbase_model: example-org/gpl-base"), "LICENSE": mit},
		"example-org/mit-on-nc":        {"README.md": fx.Card("license: mit\nbase_model: example-org/nc-base"), "LICENSE": mit},
		"example-org/gpl-on-nc":        {"README.md": fx.Card("license: gpl-3.0\nbase_model: example-org/nc-base")},
		"example-org/lgpl-on-gpl":      {"README.md": fx.Card("license: lgpl-3.0\nbase_model: example-org/gpl-base")},
		"example-org/apache-on-apache": {"README.md": fx.Card("license: apache-2.0\nbase_model: example-org/apache-base"), "LICENSE": apache},
		"example-org/mit-on-apache":    {"README.md": fx.Card("license: mit\nbase_model: example-org/apache-base"), "LICENSE": mit},
		"example-org/mit-on-choice":    {"README.md": fx.Card("license: mit\nbase_model: example-org/choice-base"), "LICENSE": mit},
		"example-org/llama-on-llama":   {"README.md": fx.Card("license: llama3.1\nbase_model: meta-llama/Llama-3.1-8B-Instruct")},
	})
	const reason = "needs-review: a base model under other terms, which may still apply (see more-permissive-than-base)"
	for _, tc := range []struct {
		name string
		// under is what the finding says the base model is under; empty
		// when no finding is expected.
		under string
	}{
		// A custom license, whatever the type of the model's own license.
		{"example-org/mpl-on-llama", "the model's license is MPL-2.0, but its base model meta-llama/Llama-3.1-8B-Instruct is under the Llama 3.1 Community License Agreement"},
		// A copyleft base under a permissive model.
		{"example-org/mit-on-gpl", "its base model example-org/gpl-base is under GPL-3.0 (found in this scan)"},
		// A base that is not under an open-source license.
		{"example-org/mit-on-nc", "is under CC-BY-NC-4.0"},
		{"example-org/gpl-on-nc", "the model's license is GPL-3.0, but its base model example-org/nc-base is under CC-BY-NC-4.0"},
		// Two open-source licenses, the model's not permissive: not flagged.
		{"example-org/lgpl-on-gpl", ""},
		// The same license, and two permissive ones.
		{"example-org/apache-on-apache", ""},
		{"example-org/mit-on-apache", ""},
		{"example-org/mit-on-choice", ""},
		{"example-org/llama-on-llama", ""},
	} {
		m := modelNamed(t, r, tc.name)
		msg := findingOf(m, CodeMorePermissive)
		has := strings.Contains("\n"+reasonsOf(m)+"\n", "\n"+reason+"\n")
		if tc.under == "" {
			if msg != "" || has {
				t.Errorf("%s: %q\n%s", tc.name, msg, reasonsOf(m))
			}
			continue
		}
		if !strings.Contains(msg, tc.under) || !strings.HasSuffix(msg, "the base model's terms may still apply") {
			t.Errorf("%s: finding %q, want %q", tc.name, msg, tc.under)
		}
		if !has || m.AIAct.Flag != AIActNeedsReview || !m.NeedsReview {
			t.Errorf("%s: AI Act %s, needs review %v\n%s", tc.name, m.AIAct.Flag, m.NeedsReview, reasonsOf(m))
		}
	}
}

// TestBaseLicenseUnknown: a base model whose license text is not identified
// is not a base model with no license, and not one with only the licenses
// that were identified.
func TestBaseLicenseUnknown(t *testing.T) {
	cat := testCatalog(t)
	s, err := New(Options{Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	mit := mitText(t)
	r := scanHub(t, s, map[string]map[string][]byte{
		"example-org/unknown-base":      {"LICENSE": []byte(ownTerms)},
		"example-org/mixed-base":        {"README.md": fx.Card("license: mit"), "LICENSE": mit, "LICENSE-MODEL": []byte(ownTerms)},
		"example-org/quantized-unknown": {"README.md": fx.Card("base_model: example-org/unknown-base")},
		"example-org/mit-on-unknown":    {"README.md": fx.Card("license: mit\nbase_model: example-org/unknown-base"), "LICENSE": mit},
		"example-org/mit-on-mixed":      {"README.md": fx.Card("license: mit\nbase_model: example-org/mixed-base"), "LICENSE": mit},
	})
	const unknown = "one of its license texts is not identified in full"
	for _, tc := range []struct {
		name, findings, licenses string
	}{
		{"example-org/quantized-unknown", "!no-license base-model !base-license-unknown", ""},
		{"example-org/mit-on-unknown", "base-model !base-license-unknown", ""},
		{"example-org/mit-on-mixed", "base-model !base-license-unknown", "MIT"},
	} {
		m := modelNamed(t, r, tc.name)
		if got := codes(m); got != tc.findings {
			t.Errorf("%s: findings %q, want %q", tc.name, got, tc.findings)
		}
		if len(m.Lineage) != 1 {
			t.Fatalf("%s: lineage %+v", tc.name, m.Lineage)
		}
		b := m.Lineage[0]
		if b.Source != BaseFromScan || b.Unknown != unknown || strings.Join(b.Licenses, " ") != tc.licenses {
			t.Errorf("%s: lineage %+v", tc.name, b)
		}
		if !strings.Contains(findingOf(m, CodeBaseUnknown), "is not fully known: "+unknown) {
			t.Errorf("%s: %q", tc.name, findingOf(m, CodeBaseUnknown))
		}
		if m.AIAct.Flag != AIActNeedsReview || !m.NeedsReview ||
			!strings.Contains(reasonsOf(m), "needs-review: a base model whose license is not fully known (see base-license-unknown)") {
			t.Errorf("%s: AI Act %s\n%s", tc.name, m.AIAct.Flag, reasonsOf(m))
		}
		if len(m.Conditions) != 0 {
			t.Errorf("%s: conditions %v", tc.name, conditionsOf(m))
		}
	}

	// The BOM says what is not known next to the license that is.
	mixed := modelNamed(t, r, "example-org/mit-on-mixed").Lineage[0]
	ls, source := ancestorLicenses(cat, mixed)
	if licenseString(ls) != "MIT/" || source != "scan; "+unknown {
		t.Errorf("ancestor: %s, %q", licenseString(ls), source)
	}
	if got := mixed.Describe(); got != "example-org/mixed-base: MIT (found in this scan; "+unknown+")" {
		t.Errorf("Describe: %q", got)
	}
}

// TestInheritedConditions: a model with no license inherits the conditions
// of its base model as the base model's own copy shows them, and every
// message says that they are inherited.
func TestInheritedConditions(t *testing.T) {
	p := nlProfile()
	p.MonthlyActiveUsers = ptr(6_000_000.0)
	s, err := New(Options{Catalog: testCatalog(t), Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	// The threshold of the near copy is 5 million users, not 50 million,
	// and its law clause is not the published one.
	nearCopy := strings.Replace(strings.Replace(exampleLicense, "more than 50 million", "more than 5 million", 1),
		"governed by the laws of Exampleland", "governed by the laws of Otherland", 1)
	derived := append([]byte(exampleDerivedHead), fx.Text(t, "License/Apache-2.0/pristine.txt")...)
	r := scanHub(t, s, map[string]map[string][]byte{
		"example-org/near-copy":         {"README.md": fx.Card("license: example-open"), "LICENSE": []byte(nearCopy)},
		"example-org/quantized-near":    {"README.md": fx.Card("base_model: example-org/near-copy\nbase_model_relation: quantized")},
		"example-org/derived-base":      {"LICENSE": derived},
		"example-org/quantized-derived": {"README.md": fx.Card("base_model: example-org/derived-base")},
	})

	m := modelNamed(t, r, "example-org/quantized-near")
	if got, want := strings.Join(conditionsOf(m), "\n"), strings.Join([]string{
		"example-open-1.0 user-threshold inherited needs-review", "example-open-1.0 use-policy inherited applies",
		"example-open-1.0 output-use inherited does-not-apply", "example-open-1.0 attribution inherited does-not-apply",
		"example-open-1.0 governing-law inherited needs-review", "example-aup territory inherited needs-review",
	}, "\n"); got != want {
		t.Errorf("conditions:\n%s\nwant\n%s", got, want)
	}
	users := findCondition(t, m, CondUserThreshold)
	if users.Clause != ClauseChanged || users.Quote != "" ||
		!strings.HasPrefix(users.Reason, "in the base model's copy, the sentence of this clause differs from the published text; read it for the terms; ") {
		t.Errorf("users: %+v", users)
	}
	law := findCondition(t, m, CondGoverningLaw)
	if law.Clause != ClauseMissing || law.Quote != "" || law.Reason != "the clause is not in the base model's copy as published; it may have changed" {
		t.Errorf("law: %+v", law)
	}
	if c := findCondition(t, m, CondOutputUse); c.Clause != "" {
		t.Errorf("a clause that the copy holds as published: %+v", c)
	}
	if got := codes(m); got != "!no-license base-model !base-license-unknown inherited-license !conditions-apply" {
		t.Errorf("findings %q", got)
	}
	if msg := findingOf(m, CodeConditionsApply); !strings.Contains(msg, "user-threshold needs review (Example Open Model License, inherited, unconfirmed)") ||
		!strings.Contains(msg, "territory needs review (Example Acceptable Use Policy, inherited, unconfirmed)") {
		t.Errorf("conditions-apply: %q", msg)
	}
	const unconfirmed = ", inherited from the base model, unconfirmed"
	for _, reason := range m.AIAct.Reasons {
		if strings.Contains(reason.Reason, "Example") && !strings.HasSuffix(reason.Reason, unconfirmed) {
			t.Errorf("a reason that does not say it is inherited: %q", reason.Reason)
		}
	}
	if m.AIAct.Flag != AIActLikelyNotMet {
		t.Errorf("AI Act %s\n%s", m.AIAct.Flag, reasonsOf(m))
	}

	// The base model itself: the same clauses, read from its own file.
	base := modelNamed(t, r, "example-org/near-copy")
	if c := findCondition(t, base, CondUserThreshold); c.Clause != ClauseChanged || c.Result != ConditionNeedsReview || !strings.Contains(c.Quote, "more than 5 million") {
		t.Errorf("the near copy, users: %+v", c)
	}

	// A custom license with no recorded condition is marked too.
	m = modelNamed(t, r, "example-org/quantized-derived")
	if got := reasonsOf(m); got != "needs-review: a custom license without recorded conditions (Example Derived License)"+unconfirmed {
		t.Errorf("inherited license without conditions:\n%s", got)
	}
}

// TestLineageLookup: a base model is found among the models of the scan by
// its name, also when it is a folder, when the scan holds two copies of
// it, and when the license is that of its own base model.
func TestLineageLookup(t *testing.T) {
	cat := testCatalog(t)
	s, err := New(Options{Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	mit := mitText(t)
	weights := fx.Safetensors(nil)

	// Model folders are found by the name of the folder.
	dir := t.TempDir()
	for name, files := range map[string]map[string][]byte{
		"base-folder": {"README.md": fx.Card("license: example-open"), "LICENSE": []byte(exampleLicense), "model.safetensors": weights},
		"quantized":   {"README.md": fx.Card("base_model: Base-Folder"), "model.safetensors": weights},
		"relicensed":  {"README.md": fx.Card("license: mit\nbase_model: base-folder"), "LICENSE": mit, "model.safetensors": weights},
	} {
		fx.WriteFiles(t, filepath.Join(dir, name), files)
	}
	r := s.Scan(dir)
	m := modelNamed(t, r, "quantized")
	if got := codes(m); got != "!no-license base-model inherited-license" {
		t.Errorf("folder: findings %q", got)
	}
	if len(m.Lineage) != 1 || m.Lineage[0].Source != BaseFromScan || strings.Join(m.Lineage[0].Entries, " ") != "example-open-1.0" {
		t.Errorf("folder: lineage %+v", m.Lineage)
	}
	if got := conditionsOf(m); len(got) != 6 || got[0] != "example-open-1.0 user-threshold inherited" {
		t.Errorf("folder: conditions %v", got)
	}
	if got := codes(modelNamed(t, r, "relicensed")); got != "base-model !more-permissive-than-base" {
		t.Errorf("folder, relicensed: findings %q", got)
	}

	// Two snapshots of one repository under different licenses: the scanner
	// cannot tell which one the model was made from.
	cache := filepath.Join(t.TempDir(), "hub")
	const first, second, third = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222", "3333333333333333333333333333333333333333"
	apacheFiles := map[string][]byte{"README.md": fx.Card("license: apache-2.0"), "LICENSE": fx.Text(t, "License/Apache-2.0/pristine.txt")}
	mitFiles := map[string][]byte{"README.md": fx.Card("license: mit"), "LICENSE": mit}
	fx.HFSnapshot(t, cache, "example-org/two-licenses", first, mitFiles, "v1")
	fx.HFSnapshot(t, cache, "example-org/two-licenses", second, apacheFiles, "main")
	fx.HFSnapshot(t, cache, "example-org/one-license", first, mitFiles, "v1")
	fx.HFSnapshot(t, cache, "example-org/one-license", second, mitFiles, "main")
	fx.HFSnapshot(t, cache, "example-org/tuned", third, map[string][]byte{"README.md": fx.Card("base_model: example-org/two-licenses")}, "main")
	fx.HFSnapshot(t, cache, "example-org/tuned-mit", third, map[string][]byte{"README.md": fx.Card("license: mit\nbase_model: example-org/two-licenses"), "LICENSE": mit}, "main")
	fx.HFSnapshot(t, cache, "example-org/tuned-same", third, map[string][]byte{"README.md": fx.Card("base_model: example-org/one-license")}, "main")
	r = s.Scan(cache)

	m = modelNamed(t, r, "example-org/tuned")
	if got := codes(m); got != "!no-license base-model !base-license-unknown inherited-license" {
		t.Errorf("two copies: findings %q", got)
	}
	b := m.Lineage[0]
	licenses := append([]string{}, b.Licenses...)
	sort.Strings(licenses)
	const differ = "this scan holds 2 copies of it, under different licenses"
	if b.Source != BaseFromScan || !b.Alternatives || b.Unknown != differ || strings.Join(licenses, " ") != "Apache-2.0 MIT" {
		t.Errorf("two copies: lineage %+v", b)
	}
	if got := b.Describe(); !strings.HasPrefix(got, "example-org/two-licenses: one of ") || !strings.HasSuffix(got, "(found in this scan; "+differ+")") {
		t.Errorf("two copies: %q", got)
	}
	// Alternatives are not written as licenses: AND would say that both
	// apply, and OR that the licensee may choose.
	ls, source := ancestorLicenses(cat, b)
	if len(ls) != 0 || !strings.HasPrefix(source, "scan: one of ") || !strings.HasSuffix(source, "; "+differ) {
		t.Errorf("two copies: ancestor %s, %q", licenseString(ls), source)
	}
	// A model with one of the two licenses is still told.
	if got := codes(modelNamed(t, r, "example-org/tuned-mit")); got != "base-model !base-license-unknown" {
		t.Errorf("two copies, own license: findings %q", got)
	}
	m = modelNamed(t, r, "example-org/tuned-same")
	if b := m.Lineage[0]; codes(m) != "!no-license base-model inherited-license" || b.Alternatives || b.Unknown != "" || strings.Join(b.Licenses, " ") != "MIT" {
		t.Errorf("two copies, one license: %s, %+v", codes(m), b)
	}

	// Up the chain: a quantised file of a fine-tune with no license of its
	// own takes the license of the fine-tune's base model. A loop ends.
	r = scanHub(t, s, map[string]map[string][]byte{
		"example-org/c":    {"README.md": fx.Card("license: example-open"), "LICENSE": []byte(exampleLicense)},
		"example-org/b":    {"README.md": fx.Card("base_model: example-org/c")},
		"example-org/a":    {"README.md": fx.Card("base_model: example-org/b")},
		"example-org/x":    {"README.md": fx.Card("base_model: example-org/y")},
		"example-org/y":    {"README.md": fx.Card("base_model: example-org/x")},
		"example-org/self": {"README.md": fx.Card("base_model: example-org/self")},
	})
	m = modelNamed(t, r, "example-org/a")
	b = m.Lineage[0]
	if b.Model != "example-org/b" || b.Source != BaseFromScan || strings.Join(b.Via, " ") != "example-org/c" || strings.Join(b.Entries, " ") != "example-open-1.0" {
		t.Errorf("chain: lineage %+v", b)
	}
	if got := codes(m); got != "!no-license base-model inherited-license" || len(m.Conditions) != 6 ||
		!strings.Contains(findingOf(m, CodeInherited), "(the license of its own base model example-org/c; found in this scan)") {
		t.Errorf("chain: %s, %v, %q", got, conditionsOf(m), findingOf(m, CodeInherited))
	}
	if _, source := ancestorLicenses(cat, b); source != "scan; the license of its own base model example-org/c" {
		t.Errorf("chain: source %q", source)
	}
	for _, name := range []string{"example-org/x", "example-org/y", "example-org/self"} {
		m := modelNamed(t, r, name)
		if got := codes(m); got != "!no-license base-model" || len(m.Lineage) != 1 || m.Lineage[0].Source != "" || len(m.Conditions) != 0 {
			t.Errorf("%s: %s, %+v", name, got, m.Lineage)
		}
		if got := m.Lineage[0].Describe(); !strings.HasSuffix(got, ": license not known") {
			t.Errorf("%s: %q", name, got)
		}
	}
}
