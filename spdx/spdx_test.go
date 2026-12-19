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
	"errors"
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

// TestParseDepth checks the limit on nested parentheses. Without it, the
// last case overflows the stack of the goroutine, which ends the process.
func TestParseDepth(t *testing.T) {
	nested := func(n int) string {
		return strings.Repeat("(", n) + "MIT" + strings.Repeat(")", n)
	}
	if e, err := Parse(nested(maxDepth)); err != nil || e.String() != "MIT" {
		t.Errorf("%d levels: %v, %v; want MIT", maxDepth, e, err)
	}
	// The limit counts open parentheses, not parentheses in all.
	if _, err := Parse(strings.Repeat("(MIT) AND ", 2*maxDepth) + "(MIT)"); err != nil {
		t.Errorf("%d groups side by side: %v", 2*maxDepth+1, err)
	}
	for _, in := range []string{
		nested(maxDepth + 1),
		strings.Repeat("(MIT OR ", maxDepth+1) + "ISC" + strings.Repeat(")", maxDepth+1),
		strings.Repeat("(", 1<<20),
	} {
		_, err := Parse(in)
		if err == nil || !strings.Contains(err.Error(), "nested more than") {
			t.Errorf("%d bytes starting %.20q: error %v, want one about nesting", len(in), in, err)
		}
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
		{"DocumentRef-X:LicenseRef-Own", "DocumentRef-X:LicenseRef-Own", nil},
		{"MIT-", "MIT-", []string{"MIT- is not an SPDX license identifier"}},
		{"invalidLicenseRef-foo OR MIT", "invalidLicenseRef-foo OR MIT", []string{"invalidLicenseRef-foo is not an SPDX license identifier"}},
		{"MIT WITH FakeAdditionRef-x", "MIT WITH FakeAdditionRef-x", []string{"FakeAdditionRef-x is not an SPDX license exception"}},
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
		{"AGPL-3.0-only WITH Classpath-exception-2.0", licensetype.WeakCopyleft, true},
		// An exception relaxes copyleft only. It does not make an unknown
		// license known, or lift another kind of restriction.
		{"LicenseRef-Proprietary WITH LLVM-exception", licensetype.Unknown, false},
		{"LicenseRef-Proprietary WITH Classpath-exception-2.0", licensetype.Unknown, false},
		{"BUSL-1.1 WITH LLVM-exception", licensetype.SourceAvailable, false},
		{"CC-BY-NC-4.0 WITH LLVM-exception", licensetype.NonCommercial, false},
		{"SSPL-1.0 WITH Classpath-exception-2.0", licensetype.SourceAvailable, true},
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
<!--- @KEY@: MIT --->
{#- @KEY@: Zlib -#}
<%# @KEY@: Apache-2.0 -%>
{- @KEY@: BSD-3-Clause -}
--[[ @KEY@: ISC --]]
// @KEY@: MIT // @KEY@: ISC
# @KEY@: MIT   #
# @KEY@: MIT # noqa
<license>@KEY@: MIT</license>
// @KEY@: MIT /* generated */
{ @KEY@: MIT }
--[[ @KEY@: MIT ]]
 * @KEY@: MIT *
// @KEY@: MIT // keep
fmt.Println("// @KEY@: MIT")
puts("@KEY@: MIT\n");
<?php // @KEY@: MIT ?>
_@KEY@: MIT_
Add an ` + "`@KEY@:`" + ` line to each file.
// @KEY@: MIT / GPL-2.0-only
/* @KEY@: MIT/GPL-2.0-only */
# @KEY@: MIT, Apache-2.0
# @KEY@: MIT & ISC
# @KEY@: MIT_License
# @KEY@: MIT,
# @KEY@: MIT || GPL-2.0-only
# @KEY@: MIT && Apache-2.0
# @KEY@: MIT ||
| @KEY@: MIT | | notes |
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
		// Comment terminators that start with a hyphen.
		{18, "MIT", ""},
		{19, "Zlib", ""},
		{20, "Apache-2.0", ""},
		{21, "BSD-3-Clause", ""},
		{22, "ISC", ""},
		// Only the first tag on a line is read.
		{23, "MIT", ""},
		// What follows the expression ends the comment, the string or the
		// markup the tag is in.
		{24, "MIT", ""},
		{25, "MIT", ""},
		{26, "MIT", ""},
		{27, "MIT", ""},
		{28, "MIT", ""},
		{29, "MIT", ""},
		{30, "MIT", ""},
		{31, "MIT", ""},
		{32, "MIT", ""},
		{33, "MIT", ""},
		{34, "MIT", ""},
		{35, "MIT", ""},
		// Line 36 quotes the tag name and declares nothing.
		// A separator joins the first license to more text: the tag is not
		// read as the first license alone.
		{37, "", `unexpected "/" after "MIT"`},
		{38, "", `"MIT/GPL-2.0-only" is not a license identifier`},
		{39, "", `"MIT," is not a license identifier`},
		{40, "", `unexpected "&" after "MIT"`},
		{41, "", `"MIT_License" is not a license identifier`},
		// A separator with nothing after it is punctuation.
		{42, "MIT", ""},
		// A doubled operator joins too.
		{43, "", `unexpected "||" after "MIT"`},
		{44, "", `unexpected "&&" after "MIT"`},
		{45, "", `unexpected "||" after "MIT"`},
		// An empty table cell is not a doubled operator.
		{46, "MIT", ""},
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

// TestScanTagsLongLine checks that a line of any length is read: a minified
// file has lines of many megabytes, and a tag can be on one of them or after
// one.
func TestScanTagsLongLine(t *testing.T) {
	filler := strings.Repeat("x", 5<<20)
	long := filler + withKey("\n// @KEY@: MIT\n/*! @KEY@: ISC */") + filler + "\n"
	tags, err := ScanTags(strings.NewReader(long))
	if err != nil {
		t.Fatal(err)
	}
	fromBytes := ScanBytes([]byte(long))
	for name, got := range map[string][]Tag{"ScanTags": tags, "ScanBytes": fromBytes} {
		if len(got) != 2 || got[0].Line != 2 || got[0].Raw != "MIT" || got[1].Line != 3 || got[1].Raw != "ISC" {
			t.Errorf("%s around 5 MiB lines = %+v, want MIT on line 2 and ISC on line 3", name, got)
		}
	}
}

// TestScanBytesMatchesScanTags checks that the two scanners agree, with and
// without a line end at the end of the file and with Windows line ends.
func TestScanBytesMatchesScanTags(t *testing.T) {
	for _, file := range []string{
		"",
		"\n",
		"// @KEY@: MIT",
		"// @KEY@: MIT\n",
		"\n\n// @KEY@: MIT\r\n// @key@: gpl-2.0+\r\n",
		"REUSE-IgnoreStart\n// @KEY@: MIT\nREUSE-IgnoreEnd\n// @KEY@: ISC",
		"REUSE-IgnoreStart\n// @KEY@: MIT\n",
	} {
		file = withKey(file)
		fromReader, err := ScanTags(strings.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		fromBytes := ScanBytes([]byte(file))
		if len(fromReader) != len(fromBytes) {
			t.Errorf("%q: ScanTags found %d tags, ScanBytes %d", file, len(fromReader), len(fromBytes))
			continue
		}
		for i := range fromReader {
			a, b := fromReader[i], fromBytes[i]
			if a.Line != b.Line || a.Raw != b.Raw || a.Expression.String() != b.Expression.String() {
				t.Errorf("%q: tag %d is %+v from ScanTags, %+v from ScanBytes", file, i, a, b)
			}
		}
	}
}

// TestScanTagsReadError checks that the tags found before a read error are
// returned with the error.
func TestScanTagsReadError(t *testing.T) {
	broken := errors.New("broken reader")
	tags, err := ScanTags(&failAfter{data: withKey("// @KEY@: MIT\nint x;\n"), err: broken})
	if !errors.Is(err, broken) || len(tags) != 1 || tags[0].Raw != "MIT" {
		t.Errorf("ScanTags = %+v, %v; want the MIT tag and the reader's error", tags, err)
	}
}

// failAfter returns data and then err.
type failAfter struct {
	data string
	err  error
}

func (f *failAfter) Read(p []byte) (int, error) {
	if f.data == "" {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

// TestTagLength checks that a tag is untrusted input: its expression is cut
// at maxTagLength, and deep nesting is a problem of the tag, not a crash.
func TestTagLength(t *testing.T) {
	long := "MIT" + strings.Repeat(" OR MIT", maxTagLength)
	file := withKey("// @KEY@: " + long + "\n// @KEY@: " + strings.Repeat("(", 1<<20) + "\n// @KEY@: MIT\n")
	tags := ScanBytes([]byte(file))
	if len(tags) != 3 {
		t.Fatalf("found %d tags, want 3", len(tags))
	}
	for i, tag := range tags[:2] {
		if len(tag.Raw) != maxTagLength || tag.Expression != nil || len(tag.Problems) != 1 || !strings.Contains(tag.Problems[0], "longer than") {
			t.Errorf("tag %d: %d bytes kept, expression %v, problems %q; want %d bytes, no expression and one problem about the length",
				i, len(tag.Raw), tag.Expression, tag.Problems, maxTagLength)
		}
	}
	if tags[2].Line != 3 || tags[2].Expression.String() != "MIT" {
		t.Errorf("tag after the long ones = %+v, want MIT on line 3", tags[2])
	}

	// An expression of exactly the limit is parsed.
	if tag := NewTag(1, "MIT"+strings.Repeat(" ", maxTagLength-6)+"ISC"); len(tag.Raw) != maxTagLength || len(tag.Problems) != 1 || strings.Contains(tag.Problems[0], "longer than") {
		t.Errorf("an expression of %d bytes: problems %q, want a syntax problem, not one about the length", len(tag.Raw), tag.Problems)
	}
	// A cut never splits a character.
	if tag := NewTag(1, "x"+strings.Repeat("é", maxTagLength)); len(tag.Raw) != maxTagLength-1 || !strings.HasSuffix(tag.Raw, "é") {
		t.Errorf("cut inside a two-byte character: %d bytes kept, ending %q", len(tag.Raw), tag.Raw[len(tag.Raw)-2:])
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

func TestDeclarationBoundaries(t *testing.T) {
	for _, raw := range []string{
		"MIT / / GPL-2.0-only", "MIT /", "MIT, ||", "MIT; &",
		"MIT | | GPL-2.0-only", "MIT & & Apache-2.0", "MIT &&& Apache-2.0",
		"MIT ||", "MIT &&", "MIT |", "MIT; GPL-3.0-only", "MIT,, Apache-2.0",
	} {
		for _, line := range []string{
			"# @KEY@: " + raw, "/* @KEY@: " + raw + " */", "// @KEY@: " + raw + "\r\n",
			"flags = 1 | 2 # @KEY@: " + raw, "const flags = 1 | 2 // @KEY@: " + raw,
			"# Generated | @KEY@: " + raw, "// Generated | @KEY@: " + raw,
			"/* Generated | @KEY@: " + raw + " */", "<!-- Generated | @KEY@: " + raw + " -->",
		} {
			tags := ScanBytes([]byte(withKey(line)))
			if len(tags) != 1 || tags[0].Raw != raw || tags[0].Expression != nil || len(tags[0].Problems) == 0 {
				t.Errorf("%q: expected the whole invalid expression, got %+v", line, tags)
			}
		}
	}
	for _, line := range []string{
		"File | License\n--- | ---\nsrc | @KEY@: MIT |", "File | License | Notes\n--- | --- | ---\nsrc | @KEY@: MIT | notes",
		"| src | License: @KEY@: MIT |", "File | License | Notes\n--- | --- | ---\nsrc | License: @KEY@: MIT | notes",
		"| @KEY@: MIT | | notes |", "| src | @KEY@: MIT | notes |",
		"# @KEY@: MIT,", "// @KEY@: MIT, // notes", "// @KEY@: MIT // notes", "<!-- @KEY@: MIT -->",
	} {
		tags := ScanBytes([]byte(withKey(line)))
		if len(tags) != 1 || tags[0].Raw != "MIT" || len(tags[0].Problems) != 0 {
			t.Errorf("%q: expected MIT, got %+v", line, tags)
		}
	}
}

func TestCatalogTagTypes(t *testing.T) {
	for _, l := range licensetype.All() {
		tags := ScanBytes([]byte(withKey("# @KEY@: " + l.ID)))
		if len(tags) != 1 || tags[0].Expression == nil || tags[0].Expression.String() != l.ID {
			t.Errorf("%s: lost identifier: %+v", l.ID, tags)
			continue
		}
		if ty, network := tags[0].Expression.Type(); ty != l.Type || network != l.Network {
			t.Errorf("%s: got %s/%t, want %s/%t", l.ID, ty, network, l.Type, l.Network)
		}
	}
}

func TestTagIndependentProblems(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"GPL-2.0+ OR LicenseRef-Own", "GPL-2.0+ is deprecated; use GPL-2.0-or-later; unknown license type for LicenseRef-Own"},
		{"LicenseRef-Own OR GPL-2.0+", "unknown license type for LicenseRef-Own; GPL-2.0+ is deprecated; use GPL-2.0-or-later"},
		{"GPL-2.0+ WITH AdditionRef-Custom", "GPL-2.0+ is deprecated; use GPL-2.0-or-later; unknown exception type for AdditionRef-Custom"},
		{"Bogus OR LicenseRef-Own", "Bogus is not an SPDX license identifier; unknown license type for LicenseRef-Own"},
	} {
		tag := NewTag(1, tc.raw)
		if got := strings.Join(tag.Problems, "; "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func FuzzMalformedSeparator(f *testing.F) {
	for _, s := range []string{" / / ", ", ||", " && ", " | | ", " / ", "; &"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, sep string) {
		if len(sep) > 64 || strings.Trim(sep, " \t/|&,;") != "" {
			return
		}
		op := strings.TrimSpace(sep)
		if op == "" || strings.HasPrefix(op, "//") || (strings.ContainsAny(op[:1], ",;") && strings.HasPrefix(strings.TrimSpace(op[1:]), "//")) {
			return
		}
		raw := "MIT" + sep + "GPL-2.0-only"
		for _, prefix := range []string{"# ", "# Generated | ", "// Generated | ", "-- Generated | ", "flags = 1 | 2 # ", "const flags = 1 | 2 // "} {
			tags := ScanBytes([]byte(withKey(prefix + "@KEY@: " + raw)))
			if len(tags) != 1 || tags[0].Expression != nil || tags[0].Raw != raw {
				t.Fatalf("lost malformed declaration %q: %+v", prefix+raw, tags)
			}
		}
	})
}

func TestTableContext(t *testing.T) {
	const header = "File | License |\r\n:--- | ---: |\r\n"
	for _, tc := range []struct {
		name, input string
		valid       bool
	}{
		{"escaped pipe", header + "src\\|lib | @KEY@: MIT |", true},
		{"bold", header + "**src** | @KEY@: MIT |", true},
		{"url", header + "https://example.org | @KEY@: MIT |", true},
		{"link", header + "[src](#src) | License: @KEY@: MIT |", true},
		{"first cell", "License | File\n--- | ---\n@KEY@: MIT | src", true},
		{"second row", header + "source | none |\n**file** | @KEY@: MIT |", true},
		{"blank ends table", header + "\nmask = a | b # @KEY@: MIT || GPL-2.0-only", false},
		{"ordinary line ends table", header + "end\nmask = a | b # @KEY@: MIT || GPL-2.0-only", false},
		{"ignore resets table", header + "REUSE-IgnoreStart\nREUSE-IgnoreEnd\na | b # @KEY@: MIT || GPL-2.0-only", false},
		{"invalid separator", "File | License\n--- | label\nmask = a | b # @KEY@: MIT || GPL-2.0-only", false},
		{"extra separator", header + "src | @KEY@: MIT || GPL-2.0-only |", false},
		{"mismatched columns", "A | B | C\n--- | ---\nflags = a | b # @KEY@: MIT || GPL-2.0-only", false},
	} {
		input := withKey(tc.input)
		streamed, err := ScanTags(strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		for _, tags := range [][]Tag{streamed, ScanBytes([]byte(input))} {
			if len(tags) != 1 {
				t.Errorf("%s: %+v", tc.name, tags)
				continue
			}
			tag := tags[0]
			if tc.valid {
				if tag.Raw != "MIT" || tag.Expression == nil || len(tag.Problems) != 0 {
					t.Errorf("%s: %+v", tc.name, tag)
				}
			} else if tag.Expression != nil || len(tag.Problems) == 0 || !strings.Contains(tag.Raw, "|| GPL-2.0-only") {
				t.Errorf("%s: %+v", tc.name, tag)
			}
		}
	}
}

func TestTableTransitions(t *testing.T) {
	const table = "A | B | C\n--- | --- | ---\nx | y | z\n"
	const bad = "MIT || GPL-2.0-only"
	for _, prefix := range []string{"# ", "   ######\t", "> ", "- ", "1. ", "<!-- "} {
		input := withKey(table + prefix + "@KEY@: " + bad + "\n@KEY@: " + bad)
		tags := ScanBytes([]byte(input))
		if len(tags) != 2 || tags[0].Raw != bad || tags[0].Expression != nil || tags[1].Expression != nil {
			t.Errorf("block %q: %+v", prefix, tags)
		}
	}
}

func TestHeaderLookahead(t *testing.T) {
	const first = "File | @KEY@: MIT |"
	for _, tc := range []struct {
		name, tail string
		valid      bool
	}{
		{"divider at EOF", "\n--- | --- |", true},
		{"alignment", "\r\n:-- | --: |\r\n", true},
		{"EOF", "", false},
		{"newline at EOF", "\n", false},
		{"mismatch", "\n--- | --- | ---", false},
		{"blank", "\n\n--- | --- |", false},
		{"ignored", "\nREUSE-IgnoreStart\n--- | --- |\nREUSE-IgnoreEnd", false},
	} {
		input := withKey(first + tc.tail)
		streamed, err := ScanTags(strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		for _, tags := range [][]Tag{ScanBytes([]byte(input)), streamed} {
			if len(tags) != 1 || tags[0].Line != 1 {
				t.Errorf("%s: expected one tag on line 1, got %+v", tc.name, tags)
				continue
			}
			tag := tags[0]
			if tc.valid {
				if tag.Raw != "MIT" || tag.Expression == nil || len(tag.Problems) != 0 {
					t.Errorf("%s: expected MIT, got %+v", tc.name, tag)
				}
			} else if tag.Raw != "MIT |" || tag.Expression != nil || len(tag.Problems) == 0 {
				t.Errorf("%s: lost unconfirmed declaration: %+v", tc.name, tag)
			}
		}
	}
	broken := errors.New("read error")
	tags, err := ScanTags(&failAfter{data: withKey(first + "\n"), err: broken})
	if !errors.Is(err, broken) || len(tags) != 1 || tags[0].Expression != nil || tags[0].Raw != "MIT |" {
		t.Errorf("partial read: %+v, %v", tags, err)
	}
}
