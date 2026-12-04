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
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
