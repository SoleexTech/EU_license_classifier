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

package licensetype

import (
	"fmt"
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
		t.Logf("%-35s %-16s network %-5v source %s", tc.id, l.Type, l.Network, l.TypeSource)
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
		"eupl-1.2":     "EUPL-1.2",
		// A trailing "+" is read as the license itself, except for the six
		// deprecated identifiers that end in "+", which are entries of their
		// own.
		"Apache-2.0+": "Apache-2.0",
		"mit+":        "MIT",
		"GPL-2.0+":    "GPL-2.0+",
		"lgpl-2.1+":   "LGPL-2.1+",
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

// TestLookupFindsEveryLicense checks that every license of All can be looked
// up by its own identifier and comes back as itself.
func TestLookupFindsEveryLicense(t *testing.T) {
	for _, l := range All() {
		if got, ok := Lookup(l.ID); !ok || got.ID != l.ID {
			t.Errorf("Lookup(%q) = %q, %v; want the license itself", l.ID, got.ID, ok)
		}
	}
	for _, e := range Exceptions() {
		if got, ok := LookupException(e.ID); !ok || got.ID != e.ID {
			t.Errorf("LookupException(%q) = %q, %v; want the exception itself", e.ID, got.ID, ok)
		}
	}
}

// TestResultsAreCopies checks that a caller cannot change the package's data
// through a License it was given.
func TestResultsAreCopies(t *testing.T) {
	// describe prints everything in l; the rules are printed apart, because
	// l holds a pointer to them.
	describe := func(l License) string {
		rules := *l.GitHub
		l.GitHub = nil
		return fmt.Sprintf("%+v %+v", rules, l)
	}
	spoil := func(l License) {
		l.GitHub.Permissions[0] = "changed"
		l.GitHub.Conditions = append(l.GitHub.Conditions[:0], "changed")
		l.Notes[0] = "changed"
		l.Evidence[0].Quote = "changed"
	}
	// EUPL-1.2 has GitHub rules, notes and evidence.
	const id = "EUPL-1.2"
	before, ok := Lookup(id)
	if !ok || before.GitHub == nil || len(before.GitHub.Permissions) == 0 || len(before.GitHub.Conditions) == 0 || len(before.Notes) == 0 || len(before.Evidence) == 0 {
		t.Fatalf("%s no longer has GitHub rules, notes and evidence; use another license in this test", id)
	}
	want := describe(before)
	first, _ := Lookup(id)
	spoil(first)
	for _, l := range All() {
		if l.ID == id {
			spoil(l)
		}
	}
	after, _ := Lookup(id)
	if got := describe(after); got != want {
		t.Errorf("Lookup(%q) changed after a caller changed its copy:\n got %s\nwant %s", id, got, want)
	}
}

// gitHubRules is the vocabulary of choosealicense.com (_data/rules.yml).
var gitHubRules = map[string][]string{
	"permissions": {"commercial-use", "modifications", "distribution", "private-use", "patent-use"},
	"conditions": {"include-copyright", "include-copyright--source", "document-changes", "disclose-source",
		"network-use-disclose", "same-license", "same-license--file", "same-license--library"},
	"limitations": {"trademark-use", "liability", "patent-use", "warranty"},
}

// TestGitHubRules checks that every GitHub rule is a word of the
// choosealicense.com vocabulary, in the list it belongs to, and that no rule
// is in two lists of one license. A front-matter parser that reads past the
// end of a list breaks all three.
func TestGitHubRules(t *testing.T) {
	withRules := 0
	for _, l := range All() {
		if l.GitHub == nil {
			continue
		}
		withRules++
		seen := map[string]string{}
		for list, rules := range map[string][]string{
			"permissions": l.GitHub.Permissions,
			"conditions":  l.GitHub.Conditions,
			"limitations": l.GitHub.Limitations,
		} {
			for _, rule := range rules {
				known := false
				for _, word := range gitHubRules[list] {
					known = known || word == rule
				}
				if !known {
					t.Errorf("%s: %q is not one of GitHub's %s", l.ID, rule, list)
				}
				if other, ok := seen[rule]; ok {
					t.Errorf("%s: %q is in both %s and %s", l.ID, rule, other, list)
				}
				seen[rule] = list
			}
		}
		if len(l.GitHub.Permissions) == 0 {
			t.Errorf("%s has GitHub rules but no permissions", l.ID)
		}
	}
	if withRules < 40 {
		t.Errorf("only %d licenses have GitHub rules; choosealicense.com describes more than 40", withRules)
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
// by scripts/licensetype/build_license_types.py.
func TestEvidenceIsInTheCorpus(t *testing.T) {
	checked := 0
	for _, l := range All() {
		for _, e := range l.Evidence {
			if !strings.HasPrefix(e.Text, "License/") {
				continue
			}
			files, err := filepath.Glob(filepath.Join("..", "corpus", filepath.FromSlash(e.Text), "*.txt"))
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

func TestExceptions(t *testing.T) {
	all := Exceptions()
	if len(all) < 80 {
		t.Fatalf("only %d exceptions; the SPDX License List has more than 80", len(all))
	}
	known := map[Type]bool{}
	for _, ty := range Types {
		known[ty] = true
	}
	counts := map[Type]int{}
	for _, e := range all {
		if !known[e.Type] {
			t.Errorf("%s has type %q, which is not one of Types", e.ID, e.Type)
		}
		if e.Name == "" {
			t.Errorf("%s has no name", e.ID)
		}
		counts[e.Type]++
	}
	t.Logf("%d SPDX exceptions by type: %v", len(all), counts)
	for id, want := range map[string]Type{
		"Classpath-exception-2.0": WeakCopyleft,
		"classpath-exception-2.0": WeakCopyleft,
		"LLVM-exception":          Permissive,
		"Linux-syscall-note":      WeakCopyleft,
		"GCC-exception-3.1":       WeakCopyleft,
	} {
		e, ok := LookupException(id)
		if !ok || e.Type != want {
			t.Errorf("LookupException(%q) = %s, %v; want type %s", id, e.Type, ok, want)
		}
	}
	if _, ok := LookupException("MIT"); ok {
		t.Error("LookupException(MIT) found an exception")
	}
	if _, ok := Lookup("Classpath-exception-2.0"); ok {
		t.Error("Lookup(Classpath-exception-2.0) found a license")
	}
}

func TestOrder(t *testing.T) {
	for i, ty := range Types {
		if ty.Order() != i {
			t.Errorf("%s.Order() = %d, want %d", ty, ty.Order(), i)
		}
	}
	if Permissive.Order() >= StrongCopyleft.Order() || Type("no-such-type").Order() != Unknown.Order() {
		t.Error("Order does not follow Types")
	}
}
