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

package corpus

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/licensetype"
)

// knownAmbiguities lists corpus files whose text legitimately contains
// another corpus license, mapped to the extra license names the classifier is
// allowed to report next to the expected one. Keep this list short: every
// entry is a place where two licenses are near-identical.
//
// It is empty: 0BSD in ISC and the c-ares notice in NTP were reported because
// both sit in the last line of the text, and a match on the last line of a
// better one was kept. One that lies inside the better one's text no longer
// is (classifier.withinTokens).
var knownAmbiguities = map[string][]string{}

// TestCorpusSelfMatch classifies every License and Header text in the corpus
// and checks that it is identified as exactly its own license, with full
// confidence, and that no other license is reported. This is the guard that
// stops a new near-identical text (EUPL-1.1 vs 1.2, CeCILL-2.0 vs 2.1,
// CeCILL-B vs C, ...) from silently stealing matches from an existing one.
func TestCorpusSelfMatch(t *testing.T) {
	c := testClassifier(t)

	var files []string
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(p)
		category := strings.Split(rel, "/")[0]
		if d.IsDir() || !strings.HasSuffix(p, ".txt") || (category != "License" && category != "Header") {
			// Supplements are fragments that only make sense next to a full text.
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walking corpus: %v", err)
	}
	if len(files) < 300 {
		t.Fatalf("found only %d corpus files", len(files))
	}

	for _, rel := range files {
		rel := rel
		t.Run(rel, func(t *testing.T) {
			want := strings.Split(rel, "/")[1]
			allowed := map[string]bool{want: true, "Copyright": true}
			for _, n := range knownAmbiguities[rel] {
				allowed[n] = true
			}

			b, err := os.ReadFile(filepath.FromSlash(rel))
			if err != nil {
				t.Fatal(err)
			}
			best := 0.0
			matches := c.Match(b).Matches
			logMatches(t, matches)
			for _, m := range matches {
				if !allowed[m.Name] {
					t.Errorf("reported %s (%s, confidence %.3f, lines %d-%d); want only %s",
						m.Name, m.MatchType, m.Confidence, m.StartLine, m.EndLine, want)
				}
				if m.Name == want && m.Confidence > best {
					best = m.Confidence
				}
			}
			if best < 0.99 {
				t.Errorf("best confidence for %s is %.3f, want >= 0.99", want, best)
			}
		})
	}
}

// TestProvenanceManifest checks that provenance.json and the corpus agree:
// every recorded file exists and has the recorded SHA-256, and every license
// directory added by this fork is recorded. Whether the source still serves
// the same bytes is checked by scripts/corpus/fetch_corpus.py --check, which
// needs the network.
func TestProvenanceManifest(t *testing.T) {
	b, err := os.ReadFile("provenance.json")
	if err != nil {
		t.Fatalf("reading provenance manifest: %v", err)
	}
	var manifest struct {
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatalf("parsing provenance manifest: %v", err)
	}
	if len(manifest.Files) == 0 {
		t.Fatal("provenance manifest lists no files")
	}

	recordedDirs := map[string]bool{}
	for _, f := range manifest.Files {
		b, err := os.ReadFile(filepath.FromSlash(f.Path))
		if err != nil {
			t.Errorf("%s is recorded in provenance.json but cannot be read: %v", f.Path, err)
		} else if got := fmt.Sprintf("%x", sha256.Sum256(b)); got != f.SHA256 {
			t.Errorf("%s has SHA-256 %s, but provenance.json records %s: the text was changed after it was fetched", f.Path, got, f.SHA256)
		}
		recordedDirs[filepath.Dir(f.Path)] = true
	}

	// Every license added by this fork must stay traceable.
	for _, dir := range []string{
		"License/EUPL-1.2", "License/CECILL-B", "License/CECILL-C", "License/CECILL-2.0",
		"License/etalab-2.0", "License/DL-DE-BY-2.0", "License/LiLiQ-R-1.1", "Header/EUPL-1.2",
		"License/MIT-0", "License/BlueOak-1.0.0", "License/ECL-2.0", "License/Unicode-3.0",
		"License/GFDL-1.3", "License/CERN-OHL-S-2.0", "License/PolyForm-Noncommercial-1.0.0",
		"License/OpenMDW-1.0", "License/LicenseRef-OpenMDW-1.1",
		"License/FSL-1.1-MIT", "License/BSD-3-Clause-No-Nuclear-License", "License/MS-LPL",
		"License/HPND-export-US-modify", "License/FSFAP", "License/Spencer-94",
	} {
		if !recordedDirs[dir] {
			t.Errorf("%s is not recorded in provenance.json", dir)
		}
	}
	recordedFiles := map[string]bool{}
	for _, f := range manifest.Files {
		recordedFiles[f.Path] = true
	}
	// Files added next to inherited texts.
	for _, path := range []string{
		"License/CECILL-2.1/license.fr.txt",
		"Header/GPL-2.0/short.txt", "Header/GPL-3.0/short.txt",
		"Header/LGPL-2.1/short.txt", "Header/AGPL-3.0/short.txt",
		"Header/GPL-2.0/grant.txt", "Header/GPL-3.0/grant.txt",
		"Header/LGPL-2.1/grant.txt", "Header/AGPL-3.0/grant.txt",
		"License/BUSL-1.1/terms.txt", "Header/Apache-2.0/openssl.txt",
		"Header/MIT/license-file.txt",
		"Header/GPL-2.0/only.txt", "Header/GPL-3.0/only.txt", "Header/AGPL-3.0/only.txt",
		"License/NCL/spdx.txt", "License/hdparm/spdx.txt",
		"License/Bitstream-Vera/spdx.txt", "License/Info-ZIP/spdx.txt",
	} {
		if !recordedFiles[path] {
			t.Errorf("%s is not recorded in provenance.json", path)
		}
	}

	var langs []string
	for _, f := range manifest.Files {
		if strings.HasPrefix(f.Path, "License/EUPL-1.2/license.") {
			langs = append(langs, f.Path)
		}
	}
	sort.Strings(langs)
	// 22 translations from the Official Journal plus the English SPDX text.
	if len(langs) != 23 {
		t.Errorf("EUPL-1.2 has %d language versions recorded, want 23: %v", len(langs), langs)
	}
}

// TestCorpusLayout checks that only files at category/license/variant are
// accepted as corpus texts: a file anywhere else has no license name to
// report, so loading stops with an error that names it.
func TestCorpusLayout(t *testing.T) {
	text, err := ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	file := &fstest.MapFile{Data: text}
	c := classifier.NewClassifier(.8)
	if err := addTexts(c, fstest.MapFS{"License/MIT/pristine.txt": file, "Header/MIT/header.txt": file}); err != nil {
		t.Fatalf("a corpus of two texts: %v", err)
	}
	if m := c.Match(text).Matches; len(m) == 0 || m[0].Name != "MIT" {
		t.Errorf("the MIT text matches as %+v, want MIT", m)
	}
	for _, stray := range []string{"License/README.txt", "notes.txt", "License/MIT/old/license.txt"} {
		err := addTexts(classifier.NewClassifier(.8), fstest.MapFS{"License/MIT/pristine.txt": file, stray: file})
		if err == nil || !strings.Contains(err.Error(), stray) {
			t.Errorf("a corpus with %s: error %v, want one that names the file", stray, err)
		}
	}
}

// licenseRef is the SPDX idstring rule for names that are not on the SPDX
// License List.
var licenseRef = regexp.MustCompile(`^LicenseRef-[A-Za-z0-9.-]+$`)

// exceptionNames are corpus names for a license with an exception that has
// no SPDX identifier of its own. They are kept until the classifier reports
// SPDX "WITH" expressions (roadmap M1).
var exceptionNames = map[string]bool{
	"Apache-with-LLVM-Exception":    true, // Apache-2.0 WITH LLVM-exception
	"Apache-with-Runtime-Exception": true, // Apache-2.0 WITH Swift-exception
	"GPL-3.0-with-bison-exception":  true, // GPL-3.0-or-later WITH Bison-exception-2.2
}

// TestCorpusIdentifiers checks the name of every corpus directory, which is
// the Name the classifier reports: it must be an SPDX License List
// identifier, a valid LicenseRef-, or a known license-with-exception name,
// and the licensetype package must give it a type.
func TestCorpusIdentifiers(t *testing.T) {
	for _, category := range []string{"License", "Header", "Supplement"} {
		entries, err := os.ReadDir(category)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			l, ok := licensetype.Lookup(name)
			switch {
			case !ok:
				t.Errorf("%s/%s has no licensetype entry; run scripts/licensetype/build_license_types.py", category, name)
			case l.ID != name:
				t.Errorf("%s/%s: the SPDX spelling is %s", category, name, l.ID)
			case !l.SPDX && !licenseRef.MatchString(name) && !exceptionNames[name]:
				t.Errorf("%s/%s is neither an SPDX identifier nor a LicenseRef- name", category, name)
			}
		}
	}
}
