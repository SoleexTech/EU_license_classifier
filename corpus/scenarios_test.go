// Copyright 2020 Google Inc.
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
	"bytes"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/davecgh/go-spew/spew"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// scenarioDir holds the regression scenarios: one file each, a description,
// a line "EXPECTED: A,B" with the licenses it must report, then the text.
const scenarioDir = "testdata/scenarios"

var (
	loadOnce sync.Once
	loaded   *classifier.Classifier
	loadErr  error
)

// testClassifier returns the classifier users get, DefaultClassifier, loaded
// once for all the tests of this package.
func testClassifier(t *testing.T) *classifier.Classifier {
	t.Helper()
	loadOnce.Do(func() { loaded, loadErr = DefaultClassifier() })
	if loadErr != nil {
		t.Fatalf("loading the corpus: %v", loadErr)
	}
	return loaded
}

type scenario struct {
	expected []string
	data     []byte
}

func getScenarioFilenames() ([]string, error) {
	scenarios := scenarioDir
	var files []string
	err := filepath.Walk(path.Join(scenarios), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "md") || info.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	})

	return files, err
}

// sameMatches compares two lists of matches regardless of their order.
var sameMatches = cmpopts.SortSlices(func(a, b *classifier.Match) bool {
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	if a.Variant != b.Variant {
		return a.Variant < b.Variant
	}
	return a.StartLine < b.StartLine
})

// TestMatchScenarios runs every regression scenario through Match and
// MatchFrom. Each scenario is a subtest, so "go test -v" lists them and logs
// what was found: go test -v -run 'TestMatchScenarios/eu-' ./corpus
func TestMatchScenarios(t *testing.T) {
	c := testClassifier(t)

	files, err := getScenarioFilenames()
	if err != nil {
		t.Fatalf("encountered error walking scenarios directory: %v", err)
	}
	if len(files) < 100 {
		t.Fatalf("found only %d scenarios in %s", len(files), scenarioDir)
	}

	for _, f := range files {
		f := f
		name := strings.TrimPrefix(filepath.ToSlash(f), scenarioDir+"/")
		t.Run(name, func(t *testing.T) {
			s := readScenario(f)
			m := c.Match(s.data)
			logMatches(t, m.Matches)
			t.Logf("expected: %s", strings.Join(s.expected, ","))
			checkMatches(t, m.Matches, f, s.expected)

			r, err := c.MatchFrom(bytes.NewReader(s.data))
			if err != nil {
				t.Fatalf("MatchFrom: %v", err)
			}
			// Matches of equal confidence may come in either order.
			if diff := cmp.Diff(m.Matches, r.Matches, sameMatches); diff != "" {
				t.Errorf("MatchFrom and Match differ (-Match +MatchFrom):\n%s", diff)
			}
		})
	}
}

// logMatches logs every match, for "go test -v" and for failures.
func logMatches(t *testing.T, m classifier.Matches) {
	t.Helper()
	if len(m) == 0 {
		t.Log("no match")
	}
	for _, x := range m {
		t.Logf("found %s %s (variant %q, confidence %.3f, lines %d-%d)",
			x.MatchType, x.Name, x.Variant, x.Confidence, x.StartLine, x.EndLine)
	}
}

func readScenario(path string) *scenario {
	var s scenario
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("Couldn't read scenario %s: %v", path, err)
	}

	// A scenario consists of any number of comment lines, which are ignored, then a line of the form
	// EXPECTED: A,B,C
	//
	// or EXPECTED:<EOL>
	// where A,B,C is a comma-separated list of expected licenses.
	lines := strings.SplitN(string(b), "EXPECTED:", 2)
	// The first part of lines is description, which we ignore. We then split on a linefeed to get the
	// list of licenses and the rest of the data content.
	lines = strings.SplitN(lines[1], "\n", 2)
	if lines[0] != "" {
		s.expected = strings.Split(lines[0], ",")
	} else {
		s.expected = []string{}
	}
	s.data = []byte(lines[1])
	return &s
}

// checkMatches diffs the resulting matches against the expected content and
// sets test results.
func checkMatches(t *testing.T, m classifier.Matches, f string, e []string) {
	found := make(map[string]bool)
	// Uniquify the licenses found
	for _, l := range m {
		found[l.Name] = true
	}

	var names []string
	for l := range found {
		names = append(names, l)
	}
	sort.Strings(names)

	if len(names) != len(e) {
		t.Errorf("Match(%q) number matches: %v, want %v: %v", f, len(names), len(e), spew.Sdump(m))
		return
	}

	for i := 0; i < len(names); i++ {
		w := strings.TrimSpace(e[i])
		if got, want := names[i], w; got != want {
			t.Errorf("Match(%q) = %q, want %q", f, got, want)
		}
	}
}
