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
	"bufio"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Tag is an SPDX-License-Identifier tag found in a file.
type Tag struct {
	// Line is the 1-based line number of the tag.
	Line int
	// Raw is the expression as written, without the comment syntax around
	// it. It is cut after maxTagLength bytes.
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

// maxTagLength is the longest expression a Tag keeps, in bytes. A tag is
// untrusted input, and its expression is printed in the results: a line of
// megabytes after the tag name must not become a result of megabytes. The
// longest expressions in real files have a few hundred bytes.
const maxTagLength = 4096

// The marks of the REUSE tool around text that quotes a tag without
// declaring one.
var (
	ignoreStart = []byte("REUSE-IgnoreStart")
	ignoreEnd   = []byte("REUSE-IgnoreEnd")
)

// scanner holds the state of a scan between lines.
type scanner struct {
	tags     []Tag
	line     int
	ignoring bool
}

// scanLine reads the next line of the file, with or without its line end.
func (s *scanner) scanLine(b []byte) {
	s.line++
	if bytes.Contains(b, ignoreStart) {
		s.ignoring = true
	}
	if bytes.Contains(b, ignoreEnd) {
		s.ignoring = false
		return
	}
	if s.ignoring {
		return
	}
	loc := tagKey.FindIndex(b)
	if loc == nil {
		return
	}
	// Only the start of a long line can be a tag's expression; the cut also
	// keeps the conversion to a string small.
	rest := b[loc[1]:]
	if len(rest) > 2*maxTagLength {
		rest = rest[:2*maxTagLength]
	}
	if raw := value(string(rest)); raw != "" {
		s.tags = append(s.tags, NewTag(s.line, raw))
	}
}

// ScanBytes returns the SPDX-License-Identifier tags in contents, in order.
// Lines between REUSE-IgnoreStart and REUSE-IgnoreEnd are skipped, as the
// REUSE tool does, so documentation can quote a tag without declaring one.
//
// Only the first tag on a line is read, and an expression must fit on that
// line. A REUSE-IgnoreStart with no REUSE-IgnoreEnd hides the rest of the
// file. There is no limit on the length of a line: minified files have lines
// of many megabytes.
func ScanBytes(contents []byte) []Tag {
	var s scanner
	for len(contents) > 0 {
		line := contents
		if i := bytes.IndexByte(contents, '\n'); i >= 0 {
			line, contents = contents[:i], contents[i+1:]
		} else {
			contents = nil
		}
		s.scanLine(line)
	}
	return s.tags
}

// ScanTags returns the SPDX-License-Identifier tags in r, in order, as
// ScanBytes does for a file that is already in memory. It holds one line of
// r in memory at a time, and there is no limit on the length of a line: put
// an io.LimitReader around input of unknown size. The error is the error of
// r, if any; the tags found before it are still returned.
func ScanTags(r io.Reader) ([]Tag, error) {
	var s scanner
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			s.scanLine(line)
		}
		if err == io.EOF {
			return s.tags, nil
		}
		if err != nil {
			return s.tags, err
		}
	}
}

// NewTag parses and checks the expression of a tag found at line. An
// expression longer than maxTagLength bytes is cut there and not parsed.
func NewTag(line int, raw string) Tag {
	if len(raw) > maxTagLength {
		cut := maxTagLength
		for cut > 0 && !utf8.RuneStart(raw[cut]) {
			cut--
		}
		return Tag{Line: line, Raw: raw[:cut], Problems: []string{
			fmt.Sprintf("the expression is longer than %d bytes; the rest is left out and it is not parsed", maxTagLength),
		}}
	}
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
// characters an expression can contain, without the hyphens and spaces at
// its end. No identifier ends in a hyphen, but many comment terminators
// start with one, and the run takes those hyphens in: "-->", "--%>",
// "--}}", "-#}", "-%>", "-}".
func value(s string) string {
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
	return strings.TrimRight(strings.TrimLeft(s, " \t"), " \t-")
}
