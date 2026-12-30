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
	// identifiers, or a term of unknown type in a compound expression.
	// A tag with problems is still reported as evidence.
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
	tags            []Tag
	line            int
	ignoring        bool
	previousColumns int
	tableColumns    int
}

// A Markdown delimiter row follows a header with the same number of
// columns. Cell contents (links, emphasis, comments) do not select the mode.
var tableDivider = regexp.MustCompile(`^[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*$`)

// A block can interrupt a table without a blank line. Match markers at
// the start of the row, leaving inline emphasis and links inside cells.
var tableBreak = regexp.MustCompile("^(?:#{1,6}[ \t]|>|[-+*][ \t]|1[.)][ \t]|<!--|~~~|```)")

// The preceding tag was parsed conservatively as ordinary text. Only
// a matching divider confirms a header. Keep the original result at EOF,
// on a read error or if the next line is unrelated.
func (s *scanner) confirmHeader() {
	if len(s.tags) == 0 {
		return
	}
	last := &s.tags[len(s.tags)-1]
	if last.Line != s.line-1 {
		return
	}
	if cell, _, ok := strings.Cut(last.Raw, "|"); ok {
		*last = NewTag(last.Line, strings.TrimSpace(cell))
	}
}

// tableRow only keeps column counts, never a reference to a preceding line.
func (s *scanner) tableRow(line []byte) bool {
	if bytes.IndexByte(line, '|') < 0 || tableBreak.Match(bytes.TrimLeft(line, " \t")) {
		s.previousColumns, s.tableColumns = 0, 0
		return false
	}
	row := bytes.TrimSpace(line)
	bordered := row[0] == '|'
	cells := bytes.TrimSuffix(bytes.TrimPrefix(row, []byte("|")), []byte("|"))
	columns := 1 + bytes.Count(cells, []byte("|"))
	// An escaped pipe is text. Count the backslashes immediately before
	// each pipe so an escaped backslash still permits a cell boundary.
	if bytes.IndexByte(cells, '\\') >= 0 {
		for i, b := range cells {
			if b != '|' {
				continue
			}
			j := i
			for j > 0 && cells[j-1] == '\\' {
				j--
			}
			columns -= (i - j) % 2
		}
	}
	previous := s.previousColumns
	s.previousColumns = columns
	if previous == columns && tableDivider.Match(cells) {
		s.tableColumns = columns
		s.confirmHeader()
		return false
	}
	if s.tableColumns != 0 {
		// Extra separators may be malformed operators, not cell boundaries.
		return columns <= s.tableColumns
	}
	// Preserve explicitly bordered standalone rows in document fragments.
	return bordered && len(row) > 1 && row[len(row)-1] == '|'
}

// scanLine reads the next line of the file, with or without its line end.
func (s *scanner) scanLine(b []byte) {
	s.line++
	if bytes.Contains(b, ignoreStart) {
		s.ignoring = true
		s.previousColumns, s.tableColumns = 0, 0
	}
	if bytes.Contains(b, ignoreEnd) {
		s.ignoring = false
		return
	}
	if s.ignoring {
		return
	}
	inTable := s.tableRow(b)
	loc := tagKey.FindIndex(b)
	if loc == nil {
		return
	}
	raw := tagValue(b[:loc[0]], b[loc[1]:], inTable)
	if len(raw) > maxTagLength {
		raw = raw[:maxTagLength+1] // NewTag records the truncation.
	}
	if len(raw) > 0 {
		s.tags = append(s.tags, NewTag(s.line, string(raw)))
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
	t.Expression, t.Problems = e.check(true)
	return t
}

// Block comments can end before the end of a minified source line.
var blockEnd = regexp.MustCompile(`\*/|\*\)|-{2,}>|--%>|--\]\]|-?%>|-?#\}|-\}|--\}\}`)
var nextLineTag = regexp.MustCompile(`(?i)[ \t]+//[ \t]*spdx-license-identifier\s*:`)

// tagValue returns the expression after the tag's colon. prefix is the
// line before the tag name, rest is the line after the colon.
//
// Keep hyphens in identifiers unless they introduce a comment closer.
// Otherwise "MIT-" would silently become a known permissive license.
//
// What stops the run decides whether the run is the whole declaration. A
// comment closer, a trailing comment, a closing quote or markup ends the
// declaration: "MIT # noqa", "MIT</license>", "MIT */". A separator that
// joins the run to more text does not: "MIT / GPL-2.0-only" declares
// something that is not an expression. Then the text up to the end of the
// comment is returned, so that Parse reports the problem and the tag is
// not read as the first license alone.
func tagValue(prefix, rest []byte, inTable bool) []byte {
	end := bytes.IndexFunc(rest, func(r rune) bool {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return false
		}
		return !strings.ContainsRune(".-+:() \t", r)
	})
	head := rest
	if end >= 0 {
		head = rest[:end]
	}
	if end >= 0 && len(head) > 0 && head[len(head)-1] == '-' {
		start := len(bytes.TrimRight(head, "-"))
		if loc := blockEnd.FindIndex(rest[start:]); loc != nil && loc[0] == 0 {
			head = head[:start]
		}
	}
	head = bytes.Trim(head, " \t")
	// Only a table row gets a cell boundary. A pipe in a source
	// comment can be part of a malformed license expression instead.
	if inTable && end >= 0 && rest[end] == '|' {
		return head
	}
	if len(head) == 0 || end < 0 || !joins(rest[end:]) {
		return head
	}
	return bytes.TrimSpace(declaration(prefix, rest))
}

// joins preserves malformed operators, even when repeated or missing
// their right operand. A trailing comma or semicolon can be punctuation.
func joins(tail []byte) bool {
	next := bytes.TrimLeft(tail[1:], " \t")
	switch tail[0] {
	case '/':
		return !startsComment(tail)
	case '&', '|':
		return true
	case ',', ';':
		if len(next) > 0 && strings.ContainsRune(",;&|/", rune(next[0])) && !startsComment(next) {
			return true
		}
	case '_':
		next = tail[1:]
	default:
		return false
	}
	return len(next) > 0 && (isWord(next[0]) || next[0] == '(')
}

func startsComment(b []byte) bool {
	return bytes.HasPrefix(b, []byte("//")) || bytes.HasPrefix(b, []byte("/*"))
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// declaration returns rest without the source delimiters that end the
// comment or the string the tag is in. Other punctuation stays: it is part
// of what the author declared.
func declaration(prefix, rest []byte) []byte {
	prefix = bytes.TrimSpace(prefix)
	switch {
	case bytes.HasSuffix(prefix, []byte(`"`)):
		rest, _, _ = bytes.Cut(rest, []byte(`"`))
	case bytes.HasSuffix(prefix, []byte("'")):
		rest, _, _ = bytes.Cut(rest, []byte("'"))
	case bytes.HasSuffix(prefix, []byte("//")):
		if i := nextLineTag.FindIndex(rest); i != nil {
			rest = rest[:i[0]]
		}
	default:
		if i := blockEnd.FindIndex(rest); i != nil {
			rest = rest[:i[0]]
		}
	}
	return rest
}
