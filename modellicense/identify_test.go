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
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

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
		{"MIT with a changed grant", changedGrant, ResultChanged, "MIT", false},
		{"Apache-2.0 notice", fx.Text(t, "Header/Apache-2.0/header.txt"), ResultNoticeOnly, "Apache-2.0", false},
		{"custom license", []byte(customLicense), ResultUnidentified, "", false},
		{"empty", []byte(" \n\t\n"), ResultEmpty, "", false},
		{"invalid UTF-8", []byte("\xff\xfe license \xff"), ResultUnidentified, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var txt Text
			identify(s.classifier, &txt, tc.text)
			var names []string
			for _, m := range txt.Matches {
				if m.Kind != "copyright" {
					names = append(names, m.License)
				}
				t.Logf("%s %s %.3f lines %d-%d", m.Kind, m.License, m.Confidence, m.StartLine, m.EndLine)
			}
			sortStrings(names)
			if txt.Result != tc.result || strings.Join(names, ",") != tc.licenses {
				t.Errorf("result %s %v, want %s %s", txt.Result, names, tc.result, tc.licenses)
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

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestWords(t *testing.T) {
	for in, want := range map[string]int{
		"":                                 0,
		"---":                              0,
		"2.0 (c) 1999":                     1,
		"SPDX-License-Identifier: MIT":     4,
		"版权所有 2026":                        1,
		"Licensed under the License, v2.0": 5,
	} {
		if got := words(in); got != want {
			t.Errorf("words(%q) = %d, want %d", in, got, want)
		}
	}
}
