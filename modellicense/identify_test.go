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
	"bytes"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// licenseNames returns the licenses of the matches of a text, sorted.
func licenseNames(txt Text) string {
	var names []string
	for _, m := range txt.Matches {
		if m.Kind != MatchCopyright {
			names = append(names, m.License)
		}
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

// TestIdentify checks each result of identify on standard texts, standard
// texts with changes, notices, custom texts and empty files.
func TestIdentify(t *testing.T) {
	s := newTestScanner(t)
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	mit := fx.Text(t, "License/MIT/pristine.txt")
	openmdw10 := fx.Text(t, "License/OpenMDW-1.0/license.txt")
	openmdw11 := fx.Text(t, "License/LicenseRef-OpenMDW-1.1/license.txt")
	crlf := bytes.ReplaceAll(apache, []byte("\n"), []byte("\r\n"))
	mitWithTitle := append([]byte("MIT License\n\nCopyright (c) 2026 Example Org\nCopyright (c) 2025 Other Org\n\n"), mit...)
	longTitle := append([]byte("The Example Model Software and Weights License, Version 2, which is the MIT License with a few words\n\n"), mit...)
	twoLicenses := append(append(append([]byte{}, mit...), "\n\n"...), apache...)
	// Change the grant inside the text.
	changedGrant := bytes.Replace(mit, []byte("to deal\nin the Software without restriction"),
		[]byte("to deal\nin the Software for non-commercial research only, and not\nfor any product or service that is offered to the public"), 1)

	for _, tc := range []struct {
		name     string
		text     []byte
		result   string
		licenses string
		extra    bool
	}{
		{"Apache-2.0", apache, ResultStandard, "Apache-2.0", false},
		{"Apache-2.0 with CRLF line ends", crlf, ResultStandard, "Apache-2.0", false},
		{"MIT with title and copyright lines", mitWithTitle, ResultStandard, "MIT", false},
		{"OpenMDW-1.0", openmdw10, ResultStandard, "OpenMDW-1.0", false},
		{"OpenMDW-1.1", openmdw11, ResultStandard, "LicenseRef-OpenMDW-1.1", false},
		{"MIT and Apache-2.0", twoLicenses, ResultStandard, "Apache-2.0,MIT", false},
		{"MIT with an added term", append(append([]byte{}, mitWithTitle...), modifiedMITTerm...), ResultChanged, "MIT", true},
		{"MIT under a long title", longTitle, ResultChanged, "MIT", true},
		{"MIT with a changed grant", changedGrant, ResultChanged, "MIT", true},
		{"Apache-2.0 notice", fx.Text(t, "Header/Apache-2.0/header.txt"), ResultNoticeOnly, "Apache-2.0", false},
		{"custom license", []byte(customLicense), ResultUnidentified, "", false},
		{"empty", []byte(" \n\t\n"), ResultEmpty, "", false},
		{"punctuation only", []byte("---\n***\n"), ResultEmpty, "", false},
		{"invalid UTF-8", []byte("\xff\xfe license \xff"), ResultUnidentified, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var txt Text
			s.identify(&txt, tc.text)
			for _, m := range txt.Matches {
				t.Logf("%s %s %.3f lines %d-%d", m.Kind, m.License, m.Confidence, m.StartLine, m.EndLine)
			}
			if got := licenseNames(txt); txt.Result != tc.result || got != tc.licenses {
				t.Errorf("result %s %s, want %s %s", txt.Result, got, tc.result, tc.licenses)
			}
			if (txt.ExtraWords > 0) != tc.extra {
				t.Errorf("%d extra words %q", txt.ExtraWords, txt.Extra)
			}
			if len(txt.SHA256) != 64 {
				t.Errorf("sha256 %q", txt.SHA256)
			}
		})
	}
}

// TestIdentifyUsualFiles checks the forms a standard license usually has in
// a repository. None of them adds a term, so each is the standard text and
// needs no review.
func TestIdentifyUsualFiles(t *testing.T) {
	s := newTestScanner(t)
	text := func(name string) string { return string(fx.Text(t, name)) }
	apache, mit, bsd := text("License/Apache-2.0/pristine.txt"), text("License/MIT/pristine.txt"), text("License/BSD-3-Clause/pristine.txt")
	const bsdHead = "BSD 3-Clause License\n\nCopyright (c) 2026, Example Org B.V.\nAll rights reserved.\n\n"
	// The older form of BSD-3-Clause names the organisation in clause 3.
	bsdOld := text("License/BSD-3-Clause/libpcap.txt")
	if !strings.Contains(bsdOld, "the <ORGANIZATION>") {
		t.Fatal("the corpus text has no <ORGANIZATION> placeholder")
	}
	const rule = "\n=======================================================================\n\n"

	tests := []struct{ name, text, license string }{
		{"Apache-2.0, appendix filled in", strings.Replace(apache, "Copyright [yyyy] [name of copyright owner]", "Copyright 2024 Example Org", 1), "Apache-2.0"},
		{"MIT, title and copyright line", "MIT License\n\nCopyright (c) 2026 Example Org B.V.\n\n" + mit, "MIT"},
		{"MIT, Markdown title and ruled lines", "# The MIT License (MIT)\n\n**Copyright © 2026 Example Org**\n\n=====\n\n" + mit + "\n=====\n", "MIT"},
		{"MIT, copyright line without a year", "Copyright (c) Example Platforms, Inc. and affiliates.\n\n" + mit, "MIT"},
		{"BSD-3-Clause, title, copyright line, all rights reserved", bsdHead + bsd, "BSD-3-Clause"},
		{"BSD-3-Clause, bullets for numbers", bsdHead + strings.NewReplacer("\n1. ", "\n* ", "\n2. ", "\n* ", "\n3. ", "\n* ").Replace(bsd), "BSD-3-Clause"},
		{"BSD-3-Clause, organisation named", "Copyright (c) 2026, Example Org B.V.\n" + strings.Replace(bsdOld, "the <ORGANIZATION>", "Example Org B.V.", 1), "BSD-3-Clause"},
		{"GPL-3.0 with its appendix", text("License/GPL-3.0/license.txt"), "GPL-3.0"},
	}
	// The CC 4.0 licenses as published: the same preface in all six, under
	// a title that names the license. The preface must be found under that
	// license alone, not under CC-BY-4.0 or CC-BY-SA-4.0 too.
	_, preface, _ := strings.Cut(text("Supplement/CC-BY-4.0/preface.txt"), "\n")
	for _, id := range []string{"CC-BY-4.0", "CC-BY-SA-4.0", "CC-BY-NC-4.0", "CC-BY-NC-SA-4.0", "CC-BY-ND-4.0", "CC-BY-NC-ND-4.0"} {
		title, _, _ := strings.Cut(text("Supplement/"+id+"/preface.txt"), "\n")
		tests = append(tests, struct{ name, text, license string }{
			id + " as published, with its preface",
			title + "\n" + preface + rule + text("License/"+id+"/license.txt"),
			id + "," + id,
		})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			txt := s.IdentifyText([]byte(tc.text))
			if got := licenseNames(txt); txt.Result != ResultStandard || got != tc.license || txt.ExtraWords != 0 {
				t.Errorf("result %s %s, %d extra words %q; want %s %s", txt.Result, got, txt.ExtraWords, txt.Extra, ResultStandard, tc.license)
			}
		})
	}
}

// TestIdentifyAddedTerms checks that a standard text with a term added or
// changed is never "standard", wherever the term is put.
func TestIdentifyAddedTerms(t *testing.T) {
	s := newTestScanner(t)
	apache, mit, bsd := string(fx.Text(t, "License/Apache-2.0/pristine.txt")), string(fx.Text(t, "License/MIT/pristine.txt")), string(fx.Text(t, "License/BSD-3-Clause/pristine.txt"))
	oneLine := strings.Join(strings.Fields(mit), " ")
	const paid = "Commercial use of the model weights needs a separate license from Example Org."

	for _, tc := range []struct {
		name, text string
		// extra is the least number of additional words to report.
		extra int
	}{
		// Words on a line that the match covers.
		{"after the last word, on its line", strings.TrimRight(mit, "\n") + " " + paid + "\n", 10},
		{"before the first word, on its line", "For non-commercial research only: " + mit, 4},
		{"a license on one line, and a term", oneLine + " " + paid, 10},
		// Lines that look like something else.
		{"a list item that starts with (c)", mit + "\n(c) You may not use the model weights for any commercial purpose.\n", 10},
		{"a term on a copyright line", "Copyright (c) 2026 Example Org. " + paid + "\n\n" + mit, 10},
		{"a short term on a copyright line", "Copyright (c) 2026 Example Lab. For research use only.\n\n" + mit, 6},
		{"a term after a copyright sign", mit + "\n© Example Org. The weights may not be used commercially.\n", 8},
		{"a term in the title", "MIT License - non-commercial research use only, no production use\n\n" + mit, 8},
		{"a title that is not the license's name", "Modified MIT License\n\n" + mit, 3},
		{"one more condition", "BSD 3-Clause License\n\nCopyright (c) 2026, Example Org B.V.\nAll rights reserved.\n\n" + bsd + "\n4. The software may not be used for any commercial purpose.\n", 10},
		{"a term where the appendix has a placeholder", strings.Replace(apache, "[name of copyright owner]", "Example Org. "+paid, 1), 10},
		// One word of the text changed: the classifier's confidence stays
		// above 0.99.
		{"MIT: without restriction, to with", strings.Replace(mit, "without restriction", "with restriction", 1), 1},
		{"Apache-2.0: may, to may not", strings.Replace(apache, "You may reproduce and distribute copies", "You may not reproduce and distribute copies", 1), 1},
		{"Apache-2.0: a sentence added", strings.Replace(apache, "2. Grant of Copyright License.", "2. Grant of Copyright License. Commercial use is excluded.", 1), 4},
		{"MIT: words left out", strings.Replace(mit, ", free of charge,", "", 1), 0},
		// Characters the classifier does not read.
		{"a line of circled letters", mit + "\nⓃⓞ ⓒⓞⓜⓜⓔⓡⓒⓘⓐⓛ ⓤⓢⓔ.\n", 10},
		{"a line of digits", mit + "\n2026 2027\n", 2},
		{"a sign inside the text", strings.Replace(mit, "free of charge", "free of charge <$100", 1), 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			txt := s.IdentifyText([]byte(tc.text))
			if txt.Result != ResultChanged || txt.ExtraWords < tc.extra {
				t.Errorf("result %s, %d extra words %q; want %s and at least %d", txt.Result, txt.ExtraWords, txt.Extra, ResultChanged, tc.extra)
			}
		})
	}

	// A title or a preface alone names a license. It is not its text.
	for _, text := range []string{"MIT License\n", string(fx.Text(t, "Supplement/CC-BY-4.0/preface.txt"))} {
		if txt := s.IdentifyText([]byte(text)); txt.Result != ResultNoticeOnly {
			t.Errorf("%.20q: result %s %s, want %s", text, txt.Result, licenseNames(txt), ResultNoticeOnly)
		}
	}
}

// TestIdentifyEveryCorpusLicense checks that each license text of the
// corpus is identified as itself: the word for word comparison must not
// find changes in a text the classifier holds.
func TestIdentifyEveryCorpusLicense(t *testing.T) {
	if testing.Short() {
		t.Skip("identifies every text of the corpus")
	}
	s := newTestScanner(t)
	root := filepath.Join("..", "corpus", "License")
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".txt" {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		n++
		id := filepath.Base(filepath.Dir(p))
		if txt := s.IdentifyText(b); txt.Result != ResultStandard || !strings.Contains(","+licenseNames(txt)+",", ","+id+",") {
			t.Errorf("%s: result %s %s, %d extra words %q", p, txt.Result, licenseNames(txt), txt.ExtraWords, txt.Extra)
		}
		return nil
	})
	if err != nil || n < 300 {
		t.Fatalf("%d corpus texts read: %v", n, err)
	}
}

// TestIdentifyStableOrder checks that the matches of a text come in the
// same order on every run. The corpus holds WTFPL in two variants, which
// match one text equally well; only one is listed.
func TestIdentifyStableOrder(t *testing.T) {
	s := newTestScanner(t)
	wtfpl := fx.Text(t, "License/WTFPL/license.txt")
	both := append(append(append([]byte{}, fx.Text(t, "License/MIT/pristine.txt")...), "\n\n"...), fx.Text(t, "License/ISC/pristine.txt")...)
	for _, text := range [][]byte{wtfpl, both} {
		first := s.IdentifyText(text)
		if first.Result != ResultStandard {
			t.Errorf("result %s %s", first.Result, licenseNames(first))
		}
		for i := 0; i < 20; i++ {
			if again := s.IdentifyText(text); !reflect.DeepEqual(again.Matches, first.Matches) {
				t.Fatalf("run %d: matches %+v, first %+v", i, again.Matches, first.Matches)
			}
		}
	}
	if got := licenseNames(s.IdentifyText(wtfpl)); got != "WTFPL" {
		t.Errorf("WTFPL: matches %s, want one", got)
	}
}

func TestCopyrightLine(t *testing.T) {
	for line, want := range map[string]bool{
		"Copyright (c) 2026 Example Org":                           true,
		"Copyright 2024 Example Org B.V. All rights reserved.":     true,
		" * Copyright © 2018-2024, Example, Inc. and contributors": true,
		"© 2024 Example GmbH":                                      true,
		"Copyright (c) Example Platforms, Inc. and affiliates.":    true,
		"(C) Copyright Example Corp. and others, 2012-2016":        true,
		"Copyright [yyyy] [name of copyright owner]":               true,
		"Copyright (c) <year> <copyright holders>":                 true,
		// More than one statement on a line.
		"Copyright (C) 2000-2008 Example Org, Other Org and various contributors Copyright (C) 2004-2008 Example Person": true,
		"Copyright 2020 Example Org. All rights reserved. Copyright 2021 Other Org. All rights reserved.":                true,
		"Copyright 2020 Example Org Copyright 2021 Other Lab. For research use only.":                                    false,
		"Copyright 2026 The Copyright Holders":                                                                           true,
		// License text that starts with the word.
		"Copyright Holder means the person named in the notice.":     false,
		"copyright notice and this permission notice shall be":       false,
		"(c) You may not use the Software for a commercial purpose.": false,
		"(c) copyright notices must be kept":                         false,
		// A term on the line.
		"Copyright (c) 2026 Example Lab. For research use only.":           false,
		"Copyright 2026 Example Org. Licensed under other terms.":          false,
		"© Example Org. The weights may not be used commercially.":         false,
		"Copyright 2026 a b c d e f g h i j k l m n o p":                   false,
		"Copyright (c) 2026 Example Org, see the file TERMS for all terms": false,
		"Copyright 2026 Example Lab academic research exclusively":         false,
		"Copyright 2026 Example Lab, internal evaluation":                  false,
		// A name with a restriction word errs the safe way.
		"Copyright 2026 Example Research Institute": false,
	} {
		p := newPage(line, splitWords(line))
		if got := p.copyrightLine(1, span{0, len(p.words)}); got != want {
			t.Errorf("copyrightLine(%q) = %v, want %v", line, got, want)
		}
	}
}

// TestAlignWords compares alignWords with the textbook table for the
// longest common subsequence, on random sequences over a few words.
func TestAlignWords(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	random := func() []word {
		ws := make([]word, rng.Intn(40))
		for i := range ws {
			ws[i].text = string(rune('a' + rng.Intn(4)))
		}
		return ws
	}
	for round := 0; round < 2000; round++ {
		a, b := random(), random()
		lcs := make([][]int, len(a)+1)
		for i := range lcs {
			lcs[i] = make([]int, len(b)+1)
		}
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if a[i].text == b[j].text {
					lcs[i][j] = lcs[i+1][j+1] + 1
				} else {
					lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
				}
			}
		}
		pair, ok := alignWords(a, b, len(a)+len(b))
		if !ok || len(pair) != len(a) {
			t.Fatalf("alignWords(%v, %v) = %v, %v", a, b, pair, ok)
		}
		n, last := 0, -1
		for i, j := range pair {
			if j < 0 {
				continue
			}
			if j <= last || j >= len(b) || a[i].text != b[j].text {
				t.Fatalf("alignWords(%v, %v) = %v: pair %d-%d", a, b, pair, i, j)
			}
			n, last = n+1, j
		}
		if n != lcs[0][0] {
			t.Fatalf("alignWords(%v, %v) pairs %d words, the longest common subsequence has %d", a, b, n, lcs[0][0])
		}
		// With fewer edits allowed than the texts need, it gives up.
		if edits := len(a) + len(b) - 2*n; edits > 1 {
			if _, ok := alignWords(a, b, edits-1); ok {
				t.Fatalf("alignWords(%v, %v, %d) did not give up at %d edits", a, b, edits-1, edits)
			}
		}
	}
}

// TestMatchNames checks the licenses a finding names for a text: those of
// its license matches, and a supplement's or a notice's only when the text
// holds no license.
func TestMatchNames(t *testing.T) {
	m := func(kind, license string) TextMatch { return TextMatch{Kind: kind, License: license} }
	for _, tc := range []struct {
		name    string
		matches []TextMatch
		want    string
	}{
		{"a CC 4.0 license and the preface under other names",
			[]TextMatch{m(MatchLicense, "CC-BY-NC-4.0"), m(MatchSupplement, "CC-BY-4.0"), m(MatchSupplement, "CC-BY-SA-4.0"), m(MatchCopyright, "Copyright")},
			"CC-BY-NC-4.0"},
		{"two licenses, one twice", []TextMatch{m(MatchLicense, "MIT"), m(MatchLicense, "Apache-2.0"), m(MatchLicense, "MIT")}, "MIT, Apache-2.0"},
		{"a notice alone", []TextMatch{m(MatchCopyright, "Copyright"), m(MatchNotice, "Apache-2.0")}, "Apache-2.0"},
		{"a supplement alone", []TextMatch{m(MatchSupplement, "CC-BY-4.0"), m(MatchSupplement, "CC-BY-NC-4.0")}, "CC-BY-4.0, CC-BY-NC-4.0"},
		{"a copyright line alone", []TextMatch{m(MatchCopyright, "Copyright")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchNames(Text{Matches: tc.matches}); got != tc.want {
				t.Errorf("matchNames = %q, want %q", got, tc.want)
			}
		})
	}
}
