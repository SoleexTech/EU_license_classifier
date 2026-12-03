// Copyright 2026 SoleexTech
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

package licensetype

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The types of the licenses people ask about most, and of the cases where
// the sources disagree. A change here is a change in meaning: review the
// licence text before editing an expectation.
func TestWellKnownTypes(t *testing.T) {
	for _, tc := range []struct {
		id      string
		want    Type
		network bool
	}{
		{"MIT", Permissive, false},
		{"Apache-2.0", Permissive, false},
		{"BSD-3-Clause", Permissive, false},
		{"ISC", Permissive, false},
		{"0BSD", Permissive, false},
		{"CC0-1.0", PublicDomain, false},
		{"Unlicense", PublicDomain, false},
		{"LGPL-2.1", WeakCopyleft, false},
		{"LGPL-3.0-only", WeakCopyleft, false},
		{"MPL-2.0", WeakCopyleft, false},
		{"EPL-2.0", WeakCopyleft, false},
		{"GPL-2.0", StrongCopyleft, false},
		{"GPL-3.0-or-later", StrongCopyleft, false},
		{"AGPL-3.0", NetworkCopyleft, true},
		{"AGPL-3.0-only", NetworkCopyleft, true},
		{"OSL-3.0", NetworkCopyleft, true},
		// EU licences: EUPL is weak copyleft (its compatibility clause lets
		// combined works go out under a listed licence) with a network clause.
		{"EUPL-1.2", WeakCopyleft, true},
		{"EUPL-1.1", WeakCopyleft, true},
		{"CECILL-1.1", StrongCopyleft, false},
		{"CECILL-2.1", StrongCopyleft, false},
		{"CECILL-C", WeakCopyleft, false},
		{"CECILL-B", Permissive, false},
		{"BUSL-1.1", SourceAvailable, false},
		{"SSPL-1.0", SourceAvailable, true},
		{"Elastic-2.0", SourceAvailable, false},
		{"CC-BY-NC-4.0", NonCommercial, false},
		{"GPL-2.0-with-classpath-exception", WeakCopyleft, false},
		{"Apache-with-LLVM-Exception", Permissive, false},
		{"LicenseRef-SQLite", PublicDomain, false},
		{"LicenseRef-PNG", Permissive, false},
	} {
		l, ok := Lookup(tc.id)
		if !ok {
			t.Errorf("Lookup(%q) found nothing", tc.id)
			continue
		}
		if l.Type != tc.want || l.Network != tc.network {
			t.Errorf("%s: type %s, network %v; want %s, network %v (source %s, notes %q)",
				tc.id, l.Type, l.Network, tc.want, tc.network, l.TypeSource, l.Notes)
		}
	}
}

func TestLookupNormalisesIDs(t *testing.T) {
	for in, want := range map[string]string{
		"mit":          "MIT",
		" Apache-2.0 ": "Apache-2.0",
		"GPL-2.0+":     "GPL-2.0",
		"eupl-1.2":     "EUPL-1.2",
	} {
		l, ok := Lookup(in)
		if !ok || l.ID != want {
			t.Errorf("Lookup(%q) = %q, %v; want %q", in, l.ID, ok, want)
		}
	}
	if _, ok := Lookup("No-Such-License"); ok {
		t.Error("Lookup(No-Such-License) found a license")
	}
	if got := Of("No-Such-License"); got != Unknown {
		t.Errorf("Of(No-Such-License) = %s, want %s", got, Unknown)
	}
}

// TestDataIsConsistent checks invariants that the build script also relies
// on, so a hand edit of licenses.json cannot break them unnoticed.
func TestDataIsConsistent(t *testing.T) {
	known := map[Type]bool{}
	for _, ty := range Types {
		known[ty] = true
	}
	all := All()
	if len(all) < 700 {
		t.Fatalf("only %d licenses; the SPDX License List alone has more than 700", len(all))
	}
	seen := map[string]bool{}
	for _, l := range all {
		key := strings.ToLower(l.ID)
		if seen[key] {
			t.Errorf("%s is listed twice", l.ID)
		}
		seen[key] = true
		if !known[l.Type] {
			t.Errorf("%s has type %q, which is not one of Types", l.ID, l.Type)
		}
		if l.Type == NetworkCopyleft && !l.Network {
			t.Errorf("%s is network-copyleft without the network flag", l.ID)
		}
		if l.TypeSource == "reviewed" && !hasClaim(l, "type") {
			t.Errorf("%s has a reviewed type without quoted evidence", l.ID)
		}
		if l.Network && !hasClaim(l, "network") {
			t.Errorf("%s has the network flag without quoted evidence", l.ID)
		}
		if l.SPDX != (l.Name != "") {
			t.Errorf("%s: SPDX is %v but name is %q", l.ID, l.SPDX, l.Name)
		}
	}
}

func hasClaim(l License, claim string) bool {
	for _, e := range l.Evidence {
		if e.Claim == claim && e.Quote != "" {
			return true
		}
	}
	return false
}

// TestEvidenceIsInTheCorpus checks that every quotation taken from a corpus
// text is still in that text, so a reviewed type cannot outlive the wording
// it was based on. Quotations from SPDX texts outside the corpus are checked
// by scripts/build_license_types.py.
func TestEvidenceIsInTheCorpus(t *testing.T) {
	checked := 0
	for _, l := range All() {
		for _, e := range l.Evidence {
			if !strings.HasPrefix(e.Text, "License/") {
				continue
			}
			files, err := filepath.Glob(filepath.Join("..", "assets", filepath.FromSlash(e.Text), "*.txt"))
			if err != nil || len(files) == 0 {
				t.Errorf("%s: evidence text %s has no files", l.ID, e.Text)
				continue
			}
			var all strings.Builder
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				all.Write(b)
				all.WriteByte('\n')
			}
			if !strings.Contains(normalise(all.String()), normalise(e.Quote)) {
				t.Errorf("%s: %s quotation not found in %s: %q", l.ID, e.Claim, e.Text, e.Quote)
			}
			checked++
		}
	}
	if checked < 40 {
		t.Errorf("checked only %d corpus quotations; is the test running in the licensetype directory?", checked)
	}
}

// normalise folds case, typographic quotes and runs of white space, as the
// build script does.
func normalise(s string) string {
	s = strings.NewReplacer("“", `"`, "”", `"`, "’", "'").Replace(s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}
