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

package classifier

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/google/go-cmp/cmp"
)

var defaultThreshold = .8

// corpusDir is the license corpus, which the engine tests load from disk:
// package corpus embeds it, but importing that package here would be an
// import cycle.
var corpusDir = filepath.Join("..", "corpus")

// classifier returns a classifier loaded with the License, Header and
// Supplement texts of the corpus.
func classifier() (*Classifier, error) {
	c := NewClassifier(defaultThreshold)
	for _, category := range []string{"License", "Header", "Supplement"} {
		root := filepath.Join(corpusDir, category)
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".txt") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			c.AddContent(category, filepath.Base(filepath.Dir(p)), filepath.Base(p), b)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return c, nil
}

func TestContainsAndOverlaps(t *testing.T) {
	tests := []struct {
		name     string
		a, b     *Match
		contains bool
		overlaps bool
	}{
		{
			name: "no intersection",
			a: &Match{
				StartLine: 1,
				EndLine:   3,
			},
			b: &Match{
				StartLine: 4,
				EndLine:   5,
			},
			contains: false,
			overlaps: false,
		},
		{
			name: "overlap at end",
			a: &Match{
				StartLine: 4,
				EndLine:   10,
			},
			b: &Match{
				StartLine: 1,
				EndLine:   5,
			},
			contains: false,
			overlaps: true,
		},
		{
			name: "overlap at end",
			a: &Match{
				StartLine: 1,
				EndLine:   10,
			},
			b: &Match{
				StartLine: 4,
				EndLine:   12,
			},
			contains: false,
			overlaps: true,
		},
		{
			name: "contains",
			a: &Match{
				StartLine: 1,
				EndLine:   10,
			},
			b: &Match{
				StartLine: 4,
				EndLine:   7,
			},
			contains: true,
			overlaps: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := contains(test.a, test.b); got != test.contains {
				t.Errorf("contains: got %v want %v", got, test.contains)
			}
			if got := overlaps(test.a, test.b); got != test.overlaps {
				t.Errorf("overlaps: got %v want %v", got, test.overlaps)
			}
		})
	}
}

// TestWithinTokensAndSeparateNotice checks the two rules of the overlap
// filter for texts written one paragraph per line.
func TestWithinTokensAndSeparateNotice(t *testing.T) {
	// NTP on lines 1-5, the c-ares notice inside its last line.
	ntp := &Match{MatchType: "License", StartLine: 1, EndLine: 5, StartTokenIndex: 0, EndTokenIndex: 90}
	cares := &Match{MatchType: "License", StartLine: 5, EndLine: 5, StartTokenIndex: 20, EndTokenIndex: 90}
	next := &Match{MatchType: "License", StartLine: 5, EndLine: 9, StartTokenIndex: 91, EndTokenIndex: 150}
	if !withinTokens(cares, ntp) {
		t.Error("the c-ares notice is not within the NTP text")
	}
	if withinTokens(ntp, cares) || withinTokens(next, ntp) {
		t.Error("a larger or a following match is within the NTP text")
	}

	notice := &Match{MatchType: "Copyright", StartLine: 1, EndLine: 1}
	lbnl := &Match{MatchType: "License", StartLine: 1, EndLine: 12}
	later := &Match{MatchType: "License", StartLine: 3, EndLine: 12}
	// A title on line 1, then the notice on line 3 and the text of NCSA,
	// whose corpus text has a placeholder notice; GPL-2.0 has the FSF's.
	fileNotice := &Match{MatchType: "Copyright", StartLine: 3, EndLine: 3}
	ncsa := &Match{MatchType: "License", StartLine: 1, EndLine: 34}
	gpl := &Match{MatchType: "License", StartLine: 1, EndLine: 339}
	ownNotice := map[*Match]bool{lbnl: true, later: true, ntp: true, gpl: true}
	for _, tc := range []struct {
		a, b *Match
		want bool
	}{
		{notice, lbnl, true},
		{lbnl, notice, true},
		{notice, later, false},
		{lbnl, ntp, false},
		{notice, notice, false},
		{fileNotice, ncsa, true},
		{gpl, fileNotice, false},
	} {
		if got := separateNotice(tc.a, tc.b, ownNotice); got != tc.want {
			t.Errorf("separateNotice(%+v, %+v) = %v, want %v", *tc.a, *tc.b, got, tc.want)
		}
	}
}

func TestLicName(t *testing.T) {
	tests := []struct {
		name     string
		expected string
	}{
		{
			// The filename for a license
			name:     "GPL-2.0.txt",
			expected: "GPL-2.0",
		},
		{
			// The filename for a header reference to a license
			name:     "GPL-2.0.header.txt",
			expected: "GPL-2.0",
		},
		{
			// The filename for a variant header reference to a license
			name:     "GPL-2.0.header_a.txt",
			expected: "GPL-2.0",
		},
		{
			// The filename for a variant license body
			name:     "Apache-2.0_no_toc.txt",
			expected: "Apache-2.0",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {

		})
	}
}

func TestMatchFrom(t *testing.T) {
	tr := iotest.TimeoutReader(strings.NewReader("some data"))
	c, err := classifier()
	if err != nil {
		t.Fatalf("couldn't instantiate the test classifier: %v", err)
	}

	_, err = c.MatchFrom(tr)
	if !errors.Is(err, iotest.ErrTimeout) {
		t.Errorf("got %v want %v", err, iotest.ErrTimeout)
	}

	// MatchFrom reports what Match reports for the same text. The corpus
	// package runs this check on every regression scenario.
	text, err := os.ReadFile(filepath.Join(corpusDir, "License", "MIT", "pristine.txt"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.MatchFrom(bytes.NewReader(text))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if diff := cmp.Diff(c.Match(text).Matches, m.Matches); diff != "" {
		t.Errorf("MatchFrom and Match differ (-Match +MatchFrom):\n%s", diff)
	}
}

func TestLicenseName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{
			input: "License/example/file.txt",
			want:  "example",
		},
		{
			input: "License/example/a.txt",
			want:  "example",
		},
		{
			input: "Header/example/header.txt",
			want:  "example",
		},
		{
			input: "Header/example/a.txt",
			want:  "example",
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := LicenseName(tt.input)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Unexpected result; diff %v", diff)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{
			input: "Words  With   Extra Spaces are flattened out, preserving case",
			want:  "Words With Extra Spaces are flattened out preserving case",
		},
		{
			input: "",
			want:  "",
		},
		{
			input: "   License  ",
			want:  "License",
		},
		{
			// This tests that the line breaks in the input text are properly
			// preserved, which is important for visual diffing.
			input: `Preserving
line

breaks is important`,
			want: `Preserving
line

breaks is important`,
		},
		{
			// This tests that soft EOL functionality doesn't affect normalized output
			input: `This is a sentence looking construct. This is another sentence. What happens?`,
			want:  `This is a sentence looking construct This is another sentence What happens`,
		},
		{
			input: `header
........................ This is oddly formatted`,
			want: `header
This is oddly formatted`,
		},
		{
			input: `baseball basket-
ball football`,
			want: "baseball basketball\nfootball",
		},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			c, err := classifier()
			if err != nil {
				t.Fatalf("couldn't instantiate standard Google classifier: %v", err)
			}

			got := c.Normalize([]byte(tt.input))
			if diff := cmp.Diff(tt.want, string(got)); diff != "" {
				t.Errorf("Unexpected result; diff %v", diff)
			}
		})
	}

}

// TestLoadLicenses checks that LoadLicenses reads dir/category/name/variant
// in whatever form dir is given, and passes over a file that is not deep
// enough to have a category, a name and a variant.
func TestLoadLicenses(t *testing.T) {
	text, err := os.ReadFile(filepath.Join(corpusDir, "License", "MIT", "pristine.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range []string{
		"License/MIT/license.txt",
		"License/stray.txt", // no variant: this made LoadLicenses panic
		"stray.txt",
		"License/MIT/notes.md", // not a text
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, text, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, form := range []string{
		dir,
		dir + string(os.PathSeparator),
		filepath.Join(dir, "License") + string(os.PathSeparator) + "..",
	} {
		c := NewClassifier(defaultThreshold)
		// The files that are passed over are traced; keep that out of the
		// test output.
		c.SetTraceConfiguration(&TraceConfiguration{Tracer: func(string, ...interface{}) {}})
		if err := c.LoadLicenses(form); err != nil {
			t.Errorf("LoadLicenses(%q): %v", form, err)
			continue
		}
		if len(c.docs) != 1 || c.getIndexedDocument("License", "MIT", "license.txt") == nil {
			t.Errorf("LoadLicenses(%q) loaded %d documents, want only License/MIT/license.txt", form, len(c.docs))
		}
		m := c.Match(text).Matches
		if len(m) != 1 || m[0].Name != "MIT" || m[0].MatchType != "License" || m[0].Variant != "license.txt" || m[0].Confidence != 1 {
			t.Errorf("LoadLicenses(%q): the MIT text matches as %+v, want License MIT license.txt at 1.0", form, m)
		}
	}
}

// TestMatchConcurrently calls Match from several goroutines on one
// Classifier, as identify_license does, and checks that each call gives what
// it gives alone. Run with -race, it also checks that Match only reads the
// corpus: the diff library writes into the slices it is given, so it must
// never get the runes of a corpus document.
func TestMatchConcurrently(t *testing.T) {
	c, err := classifier()
	if err != nil {
		t.Fatal(err)
	}
	// License headers are short, and many of them are close to another one,
	// so every text is scored against several corpus documents.
	files, err := filepath.Glob(filepath.Join(corpusDir, "Header", "*", "*.txt"))
	if err != nil || len(files) < 50 {
		t.Fatalf("found %d header texts (%v), want at least 50", len(files), err)
	}
	// Matches of equal confidence come in no fixed order, so the lines are
	// sorted.
	describe := func(text []byte) string {
		var lines []string
		for _, m := range c.Match(text).Matches {
			lines = append(lines, fmt.Sprintf("%s %s %s %.4f %d-%d\n", m.MatchType, m.Name, m.Variant, m.Confidence, m.StartLine, m.EndLine))
		}
		sort.Strings(lines)
		return strings.Join(lines, "")
	}
	texts := make([][]byte, len(files))
	want := make([]string, len(files))
	for i, f := range files {
		if texts[i], err = os.ReadFile(f); err != nil {
			t.Fatal(err)
		}
		want[i] = describe(texts[i])
	}

	got := make([]string, len(files))
	next := make(chan int)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				got[i] = describe(texts[i])
			}
		}()
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	for i, f := range files {
		if got[i] != want[i] {
			t.Errorf("%s: Match next to other calls gives\n%swant\n%s", f, got[i], want[i])
		}
	}
}

// TestMatchWaitingForTheProcessor matches one text from many goroutines on
// one processor, as identify_license does in a large folder (-tasks 1000).
// A goroutine can then wait seconds for its turn in the middle of a diff,
// and that must not change what it finds. With the diff library's default
// time limit of one second, the diffs that waited were cut short and the
// MPL-1.1 text below lost its match in about one call in ten, and only
// its header was reported (diffTimeLimit).
func TestMatchWaitingForTheProcessor(t *testing.T) {
	if testing.Short() {
		t.Skip("matches one text 200 times on one processor")
	}
	c, err := classifier()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(corpusDir, "License", "MPL-1.1", "license.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// 300 words in reverse order, so that the diff has work to do.
	words := strings.Fields(string(b))
	for i, j := 1000, 1299; i < j; i, j = i+1, j-1 {
		words[i], words[j] = words[j], words[i]
	}
	text := []byte(strings.Join(words, " "))
	describe := func() string {
		var out []string
		for _, m := range c.Match(text).Matches {
			out = append(out, fmt.Sprintf("%s %s %.4f", m.Name, m.Variant, m.Confidence))
		}
		sort.Strings(out)
		return strings.Join(out, ", ")
	}
	want := describe()
	if !strings.HasPrefix(want, "MPL-1.1 ") {
		t.Fatalf("alone, the text matches as %q, want MPL-1.1", want)
	}

	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	const n = 200
	got := make([]string, n)
	var wg sync.WaitGroup
	for g := 0; g < n; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			got[g] = describe()
		}(g)
	}
	wg.Wait()
	differ := 0
	for _, g := range got {
		if g != want {
			if differ == 0 {
				t.Errorf("one of %d calls at once gives %q, want %q", n, g, want)
			}
			differ++
		}
	}
	if differ > 0 {
		t.Errorf("%d of %d calls differ", differ, n)
	}
}
