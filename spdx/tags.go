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

package spdx

import (
	"bufio"
	"bytes"
	"io"
	"regexp"
	"strings"
)

// Tag is an SPDX-License-Identifier tag found in a file.
type Tag struct {
	// Line is the 1-based line number of the tag.
	Line int
	// Raw is the expression as written, without the comment syntax around it.
	Raw string
	// Expression is the parsed expression with identifiers in canonical
	// case; nil when Raw does not parse.
	Expression *Expression
	// Problems lists what is wrong with the expression: a syntax error,
	// identifiers that are not on the SPDX License List, deprecated
	// identifiers. A tag with problems is still reported: it is what the
	// author wrote.
	Problems []string
}

// tagKey finds the tag name. REUSE and the SPDX specification write it as
// "SPDX-License-Identifier:"; the case and a space before the colon are
// tolerated.
var tagKey = regexp.MustCompile(`(?i)spdx-license-identifier\s*:`)

// commentEnds are the comment terminators that can follow an expression on
// the same line. Most stop the expression anyway, at their first character;
// these start with characters an expression may contain.
var commentEnds = []string{"-->", "--%>", "--}}"}

// maxLine is the longest line read; minified files have very long lines.
const maxLine = 4 << 20

// ScanTags returns the SPDX-License-Identifier tags in r, in order. Lines
// between REUSE-IgnoreStart and REUSE-IgnoreEnd are skipped, as the REUSE
// tool does, so documentation can quote a tag without declaring one.
func ScanTags(r io.Reader) ([]Tag, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), maxLine)
	var tags []Tag
	line, ignoring := 0, false
	for sc.Scan() {
		line++
		b := sc.Bytes()
		if bytes.Contains(b, []byte("REUSE-IgnoreStart")) {
			ignoring = true
		}
		if bytes.Contains(b, []byte("REUSE-IgnoreEnd")) {
			ignoring = false
			continue
		}
		if ignoring {
			continue
		}
		loc := tagKey.FindIndex(b)
		if loc == nil {
			continue
		}
		raw := value(string(b[loc[1]:]))
		if raw == "" {
			continue
		}
		tags = append(tags, NewTag(line, raw))
	}
	return tags, sc.Err()
}

// NewTag parses and checks the expression of a tag found at line.
func NewTag(line int, raw string) Tag {
	t := Tag{Line: line, Raw: raw}
	e, err := Parse(raw)
	if err != nil {
		t.Problems = []string{err.Error()}
		return t
	}
	t.Expression, t.Problems = e.Check()
	return t
}

// value returns the expression after the tag's colon: the longest run of
// characters an expression can contain, without a trailing comment
// terminator.
func value(s string) string {
	for _, end := range commentEnds {
		if i := strings.Index(s, end); i >= 0 {
			s = s[:i]
		}
	}
	end := strings.IndexFunc(s, func(r rune) bool {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return false
		}
		return !strings.ContainsRune(".-+:() \t", r)
	})
	if end >= 0 {
		s = s[:end]
	}
	return strings.TrimSpace(s)
}
