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
	"regexp"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/licensetype"
)

// TestCatalog checks the structure of the embedded catalogue; that it
// matches its sources is checked by go run ./scripts/modellicense -check.
func TestCatalog(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	hex := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if len(c.Sources) == 0 {
		t.Error("no sources")
	}
	for _, s := range c.Sources {
		// A URL with {key} is a pattern; each entry records its own file.
		if !strings.HasPrefix(s.URL, "https://") || s.Title == "" || (!hex.MatchString(s.SHA256) && !strings.Contains(s.URL, "{key}")) {
			t.Errorf("source %+v: needs an https URL, a SHA-256 and a title", s)
		}
	}
	if len(c.HubLabels) < 50 {
		t.Fatalf("only %d Hub labels", len(c.HubLabels))
	}
	kinds := map[string]bool{LabelLicense: true, LabelFamily: true, LabelOther: true, LabelUnknown: true}
	seen := map[string]bool{}
	for _, h := range c.HubLabels {
		if seen[strings.ToLower(h.Label)] {
			t.Errorf("%s is listed twice", h.Label)
		}
		seen[strings.ToLower(h.Label)] = true
		if !kinds[h.Kind] || h.Name == "" {
			t.Errorf("%s: kind %q, name %q", h.Label, h.Kind, h.Name)
		}
		if h.License == "" {
			continue
		}
		if h.Basis == "catalogue" {
			if e := c.byLicense[strings.ToLower(h.License)]; e == nil || e.Role != RoleLicense {
				t.Errorf("%s maps to %s, which is no license of the catalogue", h.Label, h.License)
			}
			continue
		}
		l, ok := licensetype.Lookup(h.License)
		switch {
		case !ok || l.ID != h.License:
			t.Errorf("%s maps to %s, which licensetype does not know", h.Label, h.License)
		case h.Basis == "spdx-id" && (!l.SPDX || !strings.EqualFold(h.Label, h.License)):
			t.Errorf("%s maps to %s as an SPDX identifier, but it is not one", h.Label, h.License)
		case h.Basis == "":
			t.Errorf("%s maps to %s without a basis", h.Label, h.License)
		case h.Deprecated != l.Deprecated:
			t.Errorf("%s: deprecated %v, licensetype says %v", h.Label, h.Deprecated, l.Deprecated)
		}
	}
	for _, label := range []string{"apache-2.0", "mit", "openmdw-1.0", "openmdw-1.1", "llama4", "gemma", "other", "unknown"} {
		if !seen[label] {
			t.Errorf("the Hub label %s is missing", label)
		}
	}

	// The catalogue holds fingerprints of custom texts, never the texts.
	if len(c.Entries) < 50 {
		t.Fatalf("only %d entries", len(c.Entries))
	}
	licenseRef := regexp.MustCompile(`^LicenseRef-[A-Za-z0-9.-]+$`)
	for _, e := range c.Entries {
		if !licenseRef.MatchString(e.License) || e.Publisher == "" || e.Embed != "fingerprint" || e.Basis == "" {
			t.Errorf("entry %s: license %q, publisher %q, embed %q, basis %q", e.Key, e.License, e.Publisher, e.Embed, e.Basis)
		}
		for _, cp := range e.Copies {
			if !strings.HasPrefix(cp.URL, "https://") || !hex.MatchString(cp.SHA256) || !hex.MatchString(cp.NormalizedSHA256) {
				t.Errorf("entry %s: copy %+v", e.Key, cp)
			}
		}
		if sc := e.ScanCode; sc != nil && (e.License != "LicenseRef-scancode-"+sc.Key || !hex.MatchString(sc.SHA256) || sc.Shared < 0.95 || sc.SharedReverse < 0.95) {
			t.Errorf("entry %s: ScanCode %+v", e.Key, sc)
		}
	}

	// Conditions: each is valid, and the catalogue holds summaries and
	// anchors, not clauses.
	conditions := 0
	for _, e := range c.Entries {
		if e.Role == RoleLicense && len(e.Conditions) == 0 {
			t.Errorf("license %s has no conditions", e.Key)
		}
		for _, cond := range e.Conditions {
			conditions++
			if err := cond.Check(); err != nil {
				t.Errorf("entry %s: %v", e.Key, err)
			}
			if len(cond.Summary) > 300 {
				t.Errorf("entry %s: the %s summary is %d bytes; summarise, do not quote", e.Key, cond.Type, len(cond.Summary))
			}
		}
	}
	if conditions < 200 {
		t.Errorf("only %d conditions", conditions)
	}
	aup := c.Entry("meta-llama-4-aup")
	if aup == nil || len(aup.Conditions) != 1 || aup.Conditions[0].Type != CondTerritory || strings.Join(aup.Conditions[0].Regions, " ") != "EU" {
		t.Errorf("the Llama 4 policy: %+v", aup)
	}
}

func TestResolveName(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value, kind string
		entries     int
	}{
		{"modified-mit", LabelLicenseName, 3},
		{"Kimi-K3", LabelLicenseName, 1},
		// NVIDIA's own cards name both layouts of its license this way.
		{"nvidia-open-model-license", LabelLicenseName, 2},
		{"tencent-hunyuan-community", LabelLicenseName, 0},
		{"llama4", LabelLicense, 0},
		{"my own license", LabelNotListed, 0},
	} {
		got := c.ResolveName(tc.value)
		if got.Kind != tc.kind || (tc.entries > 0 && len(got.Entries) != tc.entries) {
			t.Errorf("ResolveName(%q) = %+v; want kind %s with %d entries", tc.value, got, tc.kind, tc.entries)
		}
	}
	if got := c.ResolveName("tencent-hunyuan-community"); len(got.Entries) < 5 {
		t.Errorf("tencent-hunyuan-community names %d entries", len(got.Entries))
	}
}

func TestResolve(t *testing.T) {
	for _, tc := range []struct {
		value, kind, license string
		typ                  licensetype.Type
		deprecated           bool
	}{
		{"apache-2.0", LabelLicense, "Apache-2.0", licensetype.Permissive, false},
		{" MIT ", LabelLicense, "MIT", licensetype.Permissive, false},
		{"openmdw-1.1", LabelLicense, "LicenseRef-OpenMDW-1.1", licensetype.Permissive, false},
		{"gpl-3.0", LabelLicense, "GPL-3.0", licensetype.StrongCopyleft, true},
		{"cc-by-nc-4.0", LabelLicense, "CC-BY-NC-4.0", licensetype.NonCommercial, false},
		{"LLAMA3.1", LabelLicense, "LicenseRef-scancode-llama-3.1-license-2024", "", false},
		{"h-research", LabelLicense, "", "", false},
		{"bsd", LabelFamily, "", "", false},
		{"other", LabelOther, "", "", false},
		{"unknown", LabelUnknown, "", "", false},
		{"Apache-2.0 OR MIT", LabelExpression, "Apache-2.0 OR MIT", licensetype.Permissive, false},
		{"GPL-2.0+", LabelExpression, "GPL-2.0+", licensetype.StrongCopyleft, true},
		{"llama3.1 license", LabelNotListed, "", "", false},
		{"Not-A-License", LabelNotListed, "", "", false},
		{"", LabelNotListed, "", "", false},
	} {
		got := Resolve(tc.value)
		if got.Kind != tc.kind || got.License != tc.license || got.Type != tc.typ || got.Deprecated != tc.deprecated {
			t.Errorf("Resolve(%q) = %+v; want kind %s, license %q, type %q, deprecated %v", tc.value, got, tc.kind, tc.license, tc.typ, tc.deprecated)
		}
	}
}

// TestSPDXExpression: a value is an SPDX expression only when every
// identifier in it is a known one. A word that only parses is a name.
func TestSPDXExpression(t *testing.T) {
	for _, tc := range []struct {
		value          string
		ok, deprecated bool
	}{
		{"MIT", true, false},
		{"Apache-2.0 OR MIT", true, false},
		{"GPL-2.0-only WITH Classpath-exception-2.0", true, false},
		{"LicenseRef-example-terms", true, false},
		{"MIT AND LicenseRef-example-terms", true, false},
		{"GPL-3.0", true, true},
		{"example-terms", false, false},
		{"MIT AND example-terms", false, false},
		{"my own license", false, false},
		{"MIT OR", false, false},
		{"  ", false, false},
		{"", false, false},
	} {
		e, deprecated, ok := spdxExpression(tc.value)
		if ok != tc.ok || deprecated != tc.deprecated || (e != nil) != tc.ok {
			t.Errorf("spdxExpression(%q) = %v, deprecated %v, ok %v; want ok %v, deprecated %v", tc.value, e, deprecated, ok, tc.ok, tc.deprecated)
		}
	}
}
