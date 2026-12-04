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

package spdx

import (
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/licensetype"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		licenses string
	}{
		{"MIT", "MIT", "MIT"},
		{"  EUPL-1.2  ", "EUPL-1.2", "EUPL-1.2"},
		{"GPL-2.0+", "GPL-2.0+", "GPL-2.0+"},
		{"MIT OR Apache-2.0", "MIT OR Apache-2.0", "MIT Apache-2.0"},
		{"MIT or Apache-2.0", "MIT OR Apache-2.0", "MIT Apache-2.0"},
		{"GPL-2.0-only WITH Classpath-exception-2.0", "GPL-2.0-only WITH Classpath-exception-2.0", "GPL-2.0-only"},
		{"Apache-2.0 with LLVM-exception", "Apache-2.0 WITH LLVM-exception", "Apache-2.0"},
		// AND binds tighter than OR, WITH tighter than both.
		{"MIT OR Apache-2.0 AND BSD-3-Clause", "MIT OR Apache-2.0 AND BSD-3-Clause", "MIT Apache-2.0 BSD-3-Clause"},
		{"(MIT OR Apache-2.0) AND BSD-3-Clause", "(MIT OR Apache-2.0) AND BSD-3-Clause", "MIT Apache-2.0 BSD-3-Clause"},
		{"((MIT))", "MIT", "MIT"},
		{"MIT AND (Zlib AND ISC)", "MIT AND Zlib AND ISC", "MIT Zlib ISC"},
		{"(MIT AND Zlib)OR(ISC)", "MIT AND Zlib OR ISC", "MIT Zlib ISC"},
		{"MIT OR MIT", "MIT OR MIT", "MIT"},
		{"LicenseRef-Qt-Commercial OR LGPL-3.0-only OR GPL-2.0-only OR GPL-3.0-only",
			"LicenseRef-Qt-Commercial OR LGPL-3.0-only OR GPL-2.0-only OR GPL-3.0-only",
			"LicenseRef-Qt-Commercial LGPL-3.0-only GPL-2.0-only GPL-3.0-only"},
		{"DocumentRef-spdx-tool-1.2:LicenseRef-MIT-Style-2", "DocumentRef-spdx-tool-1.2:LicenseRef-MIT-Style-2", "DocumentRef-spdx-tool-1.2:LicenseRef-MIT-Style-2"},
		{"GPL-3.0-or-later WITH AdditionRef-My-Exception", "GPL-3.0-or-later WITH AdditionRef-My-Exception", "GPL-3.0-or-later"},
	} {
		e, err := Parse(tc.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.in, err)
			continue
		}
		t.Logf("Parse(%q) = %s, licenses %v", tc.in, e, e.Licenses())
		if got := e.String(); got != tc.want {
			t.Errorf("Parse(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := strings.Join(e.Licenses(), " "); got != tc.licenses {
			t.Errorf("Parse(%q).Licenses() = %q, want %q", tc.in, got, tc.licenses)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{
		"",
		"   ",
		"MIT OR",
		"OR MIT",
		"MIT AND AND Zlib",
		"(MIT",
		"MIT)",
		"()",
		"MIT Apache-2.0",
		"MIT And Apache-2.0", // operators are all upper or all lower case
		"MIT WITH",
		"MIT WITH (Classpath-exception-2.0)",
		"(MIT OR Zlib) WITH Classpath-exception-2.0",
		"MIT_License",
		"GPL-2.0 +",
		"LicenseRef-",
		"DocumentRef-x:",
		"MIT WITH AdditionRef-",
		"LicenseRef-Foo WITH LicenseRef-Bar",
		"EUPL-1.2 is the job of stage 1",
	} {
		e, err := Parse(in)
		if err == nil {
			t.Errorf("Parse(%q) = %s, want an error", in, e)
			continue
		}
		t.Logf("Parse(%q): %v", in, err)
	}
}

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		problems []string
	}{
		{"mit OR apache-2.0", "MIT OR Apache-2.0", nil},
		{"gpl-2.0-only with classpath-exception-2.0", "GPL-2.0-only WITH Classpath-exception-2.0", nil},
		{"GPL-2.0", "GPL-2.0", []string{"GPL-2.0 is deprecated; use GPL-2.0-only"}},
		{"GPL-2.0+", "GPL-2.0+", []string{"GPL-2.0+ is deprecated; use GPL-2.0-or-later"}},
		{"LGPL-2.1+ AND MIT", "LGPL-2.1+ AND MIT", []string{"LGPL-2.1+ is deprecated; use LGPL-2.1-or-later"}},
		{"EUPL-1.2 OR Foo-1.0", "EUPL-1.2 OR Foo-1.0", []string{"Foo-1.0 is not an SPDX license identifier"}},
		{"MIT WITH No-Such-exception", "MIT WITH No-Such-exception", []string{"No-Such-exception is not an SPDX license exception"}},
		{"Apache-with-LLVM-Exception", "Apache-with-LLVM-Exception", []string{"Apache-with-LLVM-Exception is not an SPDX license identifier"}},
		{"LicenseRef-Proprietary", "LicenseRef-Proprietary", nil},
	} {
		e, err := Parse(tc.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.in, err)
			continue
		}
		before := e.String()
		got, problems := e.Check()
		t.Logf("Check(%q) = %s, problems %q", tc.in, got, problems)
		if got.String() != tc.want || strings.Join(problems, "|") != strings.Join(tc.problems, "|") {
			t.Errorf("Check(%q) = %s, %q; want %s, %q", tc.in, got, problems, tc.want, tc.problems)
		}
		if e.String() != before {
			t.Errorf("Check(%q) changed its receiver from %s to %s", tc.in, before, e)
		}
	}
}

func TestType(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    licensetype.Type
		network bool
	}{
		{"MIT", licensetype.Permissive, false},
		{"GPL-2.0-only", licensetype.StrongCopyleft, false},
		{"AGPL-3.0-or-later", licensetype.NetworkCopyleft, true},
		{"EUPL-1.2", licensetype.WeakCopyleft, true},
		// The licensee may choose: the least restrictive choice.
		{"MIT OR Apache-2.0", licensetype.Permissive, false},
		{"GPL-2.0-only OR MIT", licensetype.Permissive, false},
		{"LicenseRef-Qt-Commercial OR LGPL-3.0-only OR GPL-2.0-only", licensetype.WeakCopyleft, false},
		// Both apply: the most restrictive.
		{"MIT AND GPL-3.0-only", licensetype.StrongCopyleft, false},
		{"MIT AND AGPL-3.0-only", licensetype.NetworkCopyleft, true},
		{"(MIT OR GPL-2.0-only) AND LGPL-2.1-only", licensetype.WeakCopyleft, false},
		// An exception only adds permissions.
		{"GPL-2.0-only WITH Classpath-exception-2.0", licensetype.WeakCopyleft, false},
		{"Apache-2.0 WITH LLVM-exception", licensetype.Permissive, false},
		{"GPL-2.0-only WITH Linux-syscall-note", licensetype.WeakCopyleft, false},
		{"MIT WITH Classpath-exception-2.0", licensetype.Permissive, false},
		{"GPL-2.0-only WITH AdditionRef-Mine", licensetype.StrongCopyleft, false},
		// Unknown names are the most restrictive: someone has to look.
		{"LicenseRef-Proprietary", licensetype.Unknown, false},
		{"MIT AND LicenseRef-Proprietary", licensetype.Unknown, false},
		{"BUSL-1.1", licensetype.SourceAvailable, false},
	} {
		e, err := Parse(tc.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.in, err)
			continue
		}
		got, network := e.Type()
		t.Logf("Type(%q) = %s, network %v", tc.in, got, network)
		if got != tc.want || network != tc.network {
			t.Errorf("Type(%q) = %s, network %v; want %s, network %v", tc.in, got, network, tc.want, tc.network)
		}
	}
}

// withKey puts the tag name into a test file. The tests write it as @KEY@
// (@key@ in lower case), so that scanning this repository does not report
// the test files as tagged.
func withKey(s string) string {
	key := "SPDX-License-" + "Identifier"
	return strings.NewReplacer("@KEY@", key, "@key@", strings.ToLower(key)).Replace(s)
}

func TestScanTags(t *testing.T) {
	const file = `// @KEY@: MIT
/* @KEY@: GPL-2.0-only WITH Linux-syscall-note */
# @KEY@: Apache-2.0 OR MIT
<!-- @KEY@: CC-BY-4.0 -->
{{/* @KEY@: MPL-2.0 */}}
<%-- @KEY@: EUPL-1.2 --%>
-- @KEY@: (MIT OR Zlib)
(* @KEY@: BSD-3-Clause *)
.. @KEY@: GPL-2.0+
"""@KEY@: LGPL-2.1-or-later"""
const tag = "@KEY@:"
@key@ : isc
REUSE-IgnoreStart
The tag looks like this: @KEY@: EUPL-1.2
REUSE-IgnoreEnd
// @KEY@: MIT OR Foo-1.0
// @KEY@: MIT Apache-2.0
`
	tags, err := ScanTags(strings.NewReader(withKey(file)))
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		line     int
		expr     string
		problems string
	}
	wants := []want{
		{1, "MIT", ""},
		{2, "GPL-2.0-only WITH Linux-syscall-note", ""},
		{3, "Apache-2.0 OR MIT", ""},
		{4, "CC-BY-4.0", ""},
		{5, "MPL-2.0", ""},
		{6, "EUPL-1.2", ""},
		{7, "MIT OR Zlib", ""},
		{8, "BSD-3-Clause", ""},
		{9, "GPL-2.0+", "GPL-2.0+ is deprecated; use GPL-2.0-or-later"},
		{10, "LGPL-2.1-or-later", ""},
		{12, "ISC", ""},
		{16, "MIT OR Foo-1.0", "Foo-1.0 is not an SPDX license identifier"},
		{17, "", `unexpected "Apache-2.0" after "MIT"`},
	}
	for _, tag := range tags {
		t.Logf("line %d: raw %q, expression %s, problems %q", tag.Line, tag.Raw, tag.Expression, tag.Problems)
	}
	if len(tags) != len(wants) {
		t.Fatalf("found %d tags, want %d", len(tags), len(wants))
	}
	for i, w := range wants {
		got := tags[i]
		expr := ""
		if got.Expression != nil {
			expr = got.Expression.String()
		}
		if got.Line != w.line || expr != w.expr || strings.Join(got.Problems, "|") != w.problems {
			t.Errorf("tag %d = line %d, %q, problems %q; want line %d, %q, problems %q",
				i, got.Line, expr, got.Problems, w.line, w.expr, w.problems)
		}
	}
}

func TestScanTagsLongLine(t *testing.T) {
	long := strings.Repeat("x", 1<<20) + withKey("\n// @KEY@: MIT\n")
	tags, err := ScanTags(strings.NewReader(long))
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0].Line != 2 {
		t.Errorf("tags after a 1 MiB line = %+v, want MIT on line 2", tags)
	}
}

// FuzzParse checks that Parse never panics, and that the canonical form of
// an expression parses back to itself with the same type.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"MIT", "MIT OR Apache-2.0", "(MIT OR Zlib) AND ISC", "GPL-2.0+ WITH Classpath-exception-2.0",
		"DocumentRef-a:LicenseRef-b", "((((MIT))))", "MIT and (Zlib or ISC)", "OR", ")(",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		e, err := Parse(s)
		if err != nil {
			return
		}
		again, err := Parse(e.String())
		if err != nil {
			t.Fatalf("Parse(%q) = %s, which does not parse: %v", s, e, err)
		}
		if again.String() != e.String() {
			t.Fatalf("Parse(%q) = %s, which parses as %s", s, e, again)
		}
		t1, n1 := e.Type()
		t2, n2 := again.Type()
		if t1 != t2 || n1 != n2 {
			t.Fatalf("%s has type %s/%v, its canonical form %s/%v", s, t1, n1, t2, n2)
		}
		e.Check()
	})
}
