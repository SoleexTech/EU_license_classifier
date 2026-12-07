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

// Package printable makes text from scanned files safe to print for a
// person to read.
//
// File names, folder names and the values in model cards and file headers
// come from the files being scanned, so anyone who wrote those files
// chose them. Printed as they are, a newline in a file name adds a line
// that looks like a result of its own, and a terminal escape sequence can
// erase or overwrite a line already printed. String escapes every such
// character, so each line of the output is one line, and shows what it
// says. JSON and CycloneDX output need none of this: their encoders escape
// control characters.
package printable

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"
)

// String returns s with the characters that could change how a terminal
// shows the output written as escapes: "\n", "\r", "\t", "\x1b" and
// "\u0085" for control characters, "\u2028" for the Unicode line and
// paragraph separators, "\u202e" for the marks that change the direction
// of text, and "\xff" for each byte that is not valid UTF-8. Everything
// else, other scripts and emoji among it, is kept.
//
// A backslash is kept as it is, so a name may hold the two characters
// "\n". That cannot break a line, which is what matters here.
func String(s string) string {
	if !needsEscape(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case escaped(r) && r < utf8.RuneSelf:
			fmt.Fprintf(&b, `\x%02x`, r)
		case escaped(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

func needsEscape(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || escaped(r) {
			return true
		}
		i += size
	}
	return false
}

// escaped reports whether r is printed as an escape.
//
// ATTENTION: the direction marks are format characters (Unicode category
// Cf) that reorder the text around them: a name can show "LICENSE.txt"
// while it ends in ".exe". Other format characters, such as the zero-width
// joiner of emoji and the zero-width non-joiner of Persian, are kept.
func escaped(r rune) bool {
	switch {
	case unicode.IsControl(r): // C0, DEL and C1
		return true
	case r == '\u2028' || r == '\u2029': // line and paragraph separators
		return true
	case r == '\u061c' || r == '\u200e' || r == '\u200f':
		return true
	case r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
		return true
	}
	return false
}

// Writer escapes what is written to it with String, except the newline
// at the end of each write. It suits the log package, which writes each
// message in one call that ends in a newline.
type Writer struct {
	W io.Writer
}

func (w Writer) Write(p []byte) (int, error) {
	s, end := string(p), ""
	if strings.HasSuffix(s, "\n") {
		s, end = s[:len(s)-1], "\n"
	}
	if _, err := io.WriteString(w.W, String(s)+end); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Checked passes what is written to it on to W, and keeps the first
// error. The commands print their report through one: a report that could
// not be written (a full disk, a closed standard output) must fail the
// run, not end with the exit status of a complete report.
type Checked struct {
	W   io.Writer
	err error
}

func (c *Checked) Write(p []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	n, err := c.W.Write(p)
	if err != nil {
		c.err = err
	}
	return n, err
}

// Err returns the first error of a write, without the file name it holds
// (for standard output, only /dev/stdout), or nil.
func (c *Checked) Err() error {
	var pathErr *fs.PathError
	if errors.As(c.err, &pathErr) {
		return pathErr.Err
	}
	return c.err
}
