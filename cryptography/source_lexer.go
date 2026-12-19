// Copyright 2026 Soleex BV
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cryptography

import (
	"bytes"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file turns the source of a language other than Go into tokens:
// identifiers, strings, numbers and punctuation, without comments. It does
// not check the syntax. A file that is not valid in its language still
// gives tokens, and the reader reports what it recognises in them.

// syntax says how a language writes comments and strings.
type syntax struct {
	lineComments  []string    // "#", "//"
	blockComments [][2]string // "/*" and "*/"
	// tripleQuotes: a string can open and close with three quotes and then
	// spans lines.
	tripleQuotes bool
	// prefixes: a string can have Python's prefix letters (r, b, f, u and
	// their pairs). A raw string keeps its backslashes, and a formatted
	// string with a replacement field has no constant value.
	prefixes bool
	// newlines: a line end outside brackets ends a statement.
	newlines bool
}

type tokenKind uint8

const (
	tokIdent   tokenKind = iota
	tokString            // text is the value
	tokNumber            // text is the number as written
	tokPunct             // text is the operator or the bracket
	tokNewline           // the end of a statement
)

// A sourceToken is one word of a source file.
type sourceToken struct {
	kind tokenKind
	text string
	// constant, for a string: text is the whole value. It is false for a
	// formatted string with a replacement field, whose value the file does
	// not fix.
	constant bool
	// unterminated: the string is not closed. replacement: the string has
	// a replacement field that the lexer could not read; the tokens of the
	// fields it could read follow the string.
	unterminated, replacement bool
	line                      int // from 1
	column                    int // in bytes, from 1, as the Go parser counts
}

// is reports whether the token is the punctuation p.
func (t sourceToken) is(p string) bool { return t.kind == tokPunct && t.text == p }

// operators are the punctuation of more than one character, longest first.
// The reader needs them told apart from "=" (an assignment or a keyword
// argument) and from "." and ":".
var operators = []string{
	"**=", "//=", ">>=", "<<=", "...", "===", "!==",
	"==", "!=", "<=", ">=", ":=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "@=",
	"->", "=>", "::", "**", "//", "<<", ">>", "&&", "||", "??", "?.",
}

// lex returns the tokens of src.
func lex(src []byte, syn syntax) []sourceToken {
	// A carriage return on its own ends a line, as a line feed does. A
	// carriage return before a line feed is skipped as white space.
	copied := false
	for i := bytes.IndexByte(src, '\r'); i >= 0 && i < len(src); i++ {
		if src[i] == '\r' && (i+1 == len(src) || src[i+1] != '\n') {
			if !copied {
				src, copied = append([]byte(nil), src...), true // not the caller's bytes
			}
			src[i] = '\n'
		}
	}
	budget := 2*len(src) + maxField
	l := &lexer{src: src, syn: syn, line: 1, lineStart: 0, budget: &budget}
	// A byte order mark is not part of the text.
	if len(src) >= 3 && src[0] == 0xEF && src[1] == 0xBB && src[2] == 0xBF {
		l.pos, l.lineStart = 3, 3
	}
	l.run()
	return l.toks
}

type lexer struct {
	src       []byte
	syn       syntax
	pos       int
	line      int
	lineStart int // offset of the first byte of the line
	depth     int // open brackets
	// inField: the lexer reads the expression of one replacement field of
	// a formatted string, and stops where the expression ends. level is
	// the number of fields around it.
	inField bool
	level   int
	// budget is the number of bytes the lexer may still read ahead in
	// fields that turn out to be none. It is shared by the lexers of the
	// fields, and it keeps the work linear in the size of the file.
	budget *int
	toks   []sourceToken
}

// A replacement field is read on one line and within maxField bytes, and
// fields are read inside fields down to maxFieldLevel: real code has one or
// two levels.
const (
	maxField      = 4096
	maxFieldLevel = 4
)

func (l *lexer) emit(kind tokenKind, text string, start int) *sourceToken {
	l.toks = append(l.toks, sourceToken{kind: kind, text: text, line: l.line, column: start - l.lineStart + 1})
	return &l.toks[len(l.toks)-1]
}

// newline counts a line end at offset i (the byte after it starts a line).
func (l *lexer) newline(i int) {
	l.line++
	l.lineStart = i + 1
}

func (l *lexer) hasPrefix(s string) bool {
	return bytes.HasPrefix(l.src[l.pos:], []byte(s))
}

func (l *lexer) run() {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if l.inField && (c == '\n' || l.depth == 0 && (c == '}' || c == ':' || c == ';' ||
			c == '!' && !l.hasPrefix("!="))) {
			return
		}
		switch {
		case c == '\n':
			if l.syn.newlines && l.depth == 0 {
				l.endStatement()
			}
			l.newline(l.pos)
			l.pos++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			l.pos++
		case c == '\\' && l.pos+1 < len(l.src) && (l.src[l.pos+1] == '\n' || l.src[l.pos+1] == '\r'):
			// A backslash at the end of a line joins it to the next one.
			l.pos++
			if l.src[l.pos] == '\r' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n' {
				l.pos++
			}
			l.newline(l.pos)
			l.pos++
		case l.comment():
		case c == '"' || c == '\'':
			l.str(l.pos, "")
		case isIdentStart(l.src[l.pos:]):
			l.ident()
		case c >= '0' && c <= '9', c == '.' && l.pos+1 < len(l.src) && l.src[l.pos+1] >= '0' && l.src[l.pos+1] <= '9':
			l.number()
		default:
			l.punct()
		}
	}
	if l.syn.newlines {
		l.endStatement()
	}
}

// endStatement emits a tokNewline, once after each statement.
func (l *lexer) endStatement() {
	if n := len(l.toks); n > 0 && l.toks[n-1].kind != tokNewline {
		l.emit(tokNewline, "", l.pos)
	}
}

// comment skips a comment at the current position, if there is one.
func (l *lexer) comment() bool {
	for _, c := range l.syn.lineComments {
		if l.hasPrefix(c) {
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			return true
		}
	}
	for _, c := range l.syn.blockComments {
		if l.hasPrefix(c[0]) {
			l.pos += len(c[0])
			for l.pos < len(l.src) && !l.hasPrefix(c[1]) {
				if l.src[l.pos] == '\n' {
					l.newline(l.pos)
				}
				l.pos++
			}
			l.pos = min(len(l.src), l.pos+len(c[1]))
			return true
		}
	}
	return false
}

func isIdentStart(b []byte) bool {
	if b[0] < utf8.RuneSelf {
		return b[0] == '_' || b[0] == '$' || (b[0] >= 'a' && b[0] <= 'z') || (b[0] >= 'A' && b[0] <= 'Z')
	}
	r, _ := utf8.DecodeRune(b)
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsNumber(r))
}

func (l *lexer) ident() {
	start := l.pos
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c < utf8.RuneSelf {
			if c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
				l.pos++
				continue
			}
			break
		}
		r, size := utf8.DecodeRune(l.src[l.pos:])
		if r == utf8.RuneError || !(unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)) {
			break
		}
		l.pos += size
	}
	word := string(l.src[start:l.pos])
	if l.syn.prefixes && l.pos < len(l.src) && (l.src[l.pos] == '"' || l.src[l.pos] == '\'') && isStringPrefix(word) {
		l.str(start, strings.ToLower(word))
		return
	}
	l.emit(tokIdent, word, start)
}

// isStringPrefix reports whether word is one of Python's string prefixes:
// one or two of the letters r, b, u, f and t, in either case.
func isStringPrefix(word string) bool {
	if len(word) == 0 || len(word) > 2 {
		return false
	}
	for _, c := range strings.ToLower(word) {
		if !strings.ContainsRune("rbuft", c) {
			return false
		}
	}
	return true
}

// field reads the replacement field of a formatted string that opens at
// offset start, with "{", and returns its tokens and the offset after its
// "}". closing is what closes the string. A field is
//
//	{ expression [=] [!conversion] [:format] }
//
// and the format can hold fields of its own: f"{total:>{width}.2f}". The
// tokens are those of the expression between a "{" and a "}", which keep
// it apart from the arguments around the string, followed by those of the
// fields of the format.
//
// It reads with a cursor of its own, so that text which is no field costs
// nothing but the look-ahead: at most maxField bytes, on one line.
func (l *lexer) field(start int, closing string) ([]sourceToken, int, bool) {
	if l.level >= maxFieldLevel || *l.budget <= 0 {
		return nil, 0, false
	}
	sub := lexer{src: l.src[:min(len(l.src), start+maxField)], pos: start + 1, line: l.line, lineStart: l.lineStart,
		syn: l.syn, inField: true, level: l.level + 1, budget: l.budget}
	sub.run()
	pos := sub.pos
	fail := func() ([]sourceToken, int, bool) {
		*l.budget -= pos - start
		return nil, 0, false
	}
	if len(sub.toks) == 0 || sub.line != l.line {
		return fail()
	}
	brace := func(text string, at int) sourceToken {
		return sourceToken{kind: tokPunct, text: text, line: l.line, column: at - l.lineStart + 1}
	}
	toks := append([]sourceToken{brace("{", start)}, sub.toks...)
	toks = append(toks, brace("}", pos))
	if pos+1 < len(sub.src) && sub.src[pos] == '!' {
		// A conversion: !r, !s or !a.
		if c := sub.src[pos+1]; c < 'a' || c > 'z' {
			return fail()
		}
		pos += 2
	}
	if pos < len(sub.src) && sub.src[pos] == ':' {
		for pos++; pos < len(sub.src) && sub.src[pos] != '}'; {
			switch {
			case sub.src[pos] == '\n', bytes.HasPrefix(sub.src[pos:], []byte(closing)):
				return fail() // the string ends inside the field
			case sub.src[pos] == '{':
				sub.pos = pos
				inner, next, ok := sub.field(pos, closing)
				if !ok {
					return fail()
				}
				toks = append(toks, inner...)
				pos = next
			default:
				pos++
			}
		}
	}
	if pos >= len(sub.src) || sub.src[pos] != '}' {
		return fail()
	}
	return toks, pos + 1, true
}

// str reads a string that opens at l.pos; start is where its token starts
// (the prefix, when it has one).
func (l *lexer) str(start int, prefix string) {
	line, column := l.line, start-l.lineStart+1
	quote := l.src[l.pos]
	closing := string(quote)
	if l.syn.tripleQuotes && l.pos+2 < len(l.src) && l.src[l.pos+1] == quote && l.src[l.pos+2] == quote {
		closing = strings.Repeat(closing, 3)
	}
	l.pos += len(closing)
	raw := strings.Contains(prefix, "r")
	formatted := strings.ContainsAny(prefix, "ft")
	constant := true
	closed, field := false, false
	// Reserve a string token before any embedded expressions.
	idx := len(l.toks)
	l.toks = append(l.toks, sourceToken{})
	var b strings.Builder
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if l.hasPrefix(closing) {
			closed = true
			l.pos += len(closing)
			break
		}
		if c == '\n' {
			if len(closing) == 1 {
				break // not closed on its line: the string ends here
			}
			l.newline(l.pos)
		}
		if c == '\\' && l.pos+1 < len(l.src) {
			next := l.src[l.pos+1]
			crlf := next == '\r' && l.pos+2 < len(l.src) && l.src[l.pos+2] == '\n'
			switch {
			case next == '\n' || crlf:
				// A backslash and a line end join two lines.
				if l.pos++; crlf {
					l.pos++
				}
				l.newline(l.pos)
				if raw {
					b.WriteString("\\\n")
				}
				l.pos++
			case formatted && (next == '{' || next == '}'):
				// A backslash does not escape a brace: "\{{" is a
				// backslash and one brace, "\{x}" a backslash and a field.
				b.WriteByte(c)
				l.pos++
			case raw:
				b.WriteByte(c)
				b.WriteByte(next)
				l.pos += 2
			default:
				text, known := l.escape(strings.Contains(prefix, "b"))
				b.WriteString(text)
				if !known {
					constant = false
				}
			}
			continue
		}
		if formatted && (c == '{' || c == '}') {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == c {
				l.pos++ // "{{" is one brace
			} else {
				constant = false
				if c == '{' {
					if toks, next, ok := l.field(l.pos, closing); ok {
						l.toks = append(l.toks, toks...)
						l.pos = next
						continue
					}
				}
				field = true
			}
		}
		b.WriteByte(c)
		l.pos++
	}
	l.toks[idx] = sourceToken{kind: tokString, text: b.String(), constant: constant, unterminated: !closed, replacement: field, line: line, column: column}
}

// escape reads the escape sequence at l.pos, a backslash and what follows,
// and returns the bytes it stands for. The length of a string must be
// right: it can be the length of a key. known is false for a sequence whose
// value the lexer does not know (\N{name}); the string is then not a
// constant.
func (l *lexer) escape(bytesLiteral bool) (text string, known bool) {
	c := l.src[l.pos+1]
	l.pos += 2
	digits := func(max int, base func(byte) bool) string {
		start := l.pos
		for l.pos < len(l.src) && l.pos-start < max && base(l.src[l.pos]) {
			l.pos++
		}
		return string(l.src[start:l.pos])
	}
	hex := func(b byte) bool {
		return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
	}
	octal := func(b byte) bool { return b >= '0' && b <= '7' }
	switch c {
	case 'n':
		return "\n", true
	case 't':
		return "\t", true
	case 'r':
		return "\r", true
	case 'a':
		return "\a", true
	case 'b':
		return "\b", true
	case 'f':
		return "\f", true
	case 'v':
		return "\v", true
	case '\\', '\'', '"':
		return string(c), true
	case 'x':
		if d := digits(2, hex); len(d) == 2 {
			n, _ := strconv.ParseUint(d, 16, 8)
			return string([]byte{byte(n)}), true
		}
		return "", false
	case 'u', 'U':
		if bytesLiteral {
			break // not an escape in bytes
		}
		size := 4
		if c == 'U' {
			size = 8
		}
		if d := digits(size, hex); len(d) == size {
			if n, err := strconv.ParseUint(d, 16, 32); err == nil && n <= unicode.MaxRune {
				return string(rune(n)), true
			}
		}
		return "", false
	case 'N':
		if bytesLiteral {
			break
		}
		if l.pos < len(l.src) && l.src[l.pos] == '{' {
			if end := bytes.IndexByte(l.src[l.pos:], '}'); end >= 0 {
				l.pos += end + 1
			}
		}
		return "", false
	}
	if octal(c) {
		l.pos--
		n, _ := strconv.ParseUint(digits(3, octal), 8, 16)
		if bytesLiteral || n < 0x80 {
			return string([]byte{byte(n)}), true
		}
		return string(rune(n)), true
	}
	// Any other character: the backslash stays in the string.
	return "\\" + string(c), true
}

func (l *lexer) number() {
	start := l.pos
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '_' || c == '.' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			// The sign of an exponent belongs to the number: 1e-3.
			if (c == 'e' || c == 'E') && l.pos+1 < len(l.src) && (l.src[l.pos+1] == '-' || l.src[l.pos+1] == '+') &&
				!strings.HasPrefix(strings.ToLower(string(l.src[start:l.pos])), "0x") {
				l.pos++
			}
			l.pos++
			continue
		}
		break
	}
	l.emit(tokNumber, string(l.src[start:l.pos]), start)
}

func (l *lexer) punct() {
	start := l.pos
	for _, op := range operators {
		if l.hasPrefix(op) {
			l.pos += len(op)
			l.emit(tokPunct, op, start)
			return
		}
	}
	c := l.src[l.pos]
	size := 1
	if c >= utf8.RuneSelf {
		_, size = utf8.DecodeRune(l.src[l.pos:])
	}
	switch c {
	case '(', '[', '{':
		l.depth++
	case ')', ']', '}':
		if l.depth > 0 {
			l.depth--
		}
	case ';':
		// A semicolon ends a statement as a line end does.
		if l.syn.newlines && l.depth == 0 {
			l.pos++
			l.endStatement()
			return
		}
	}
	l.pos += size
	l.emit(tokPunct, string(l.src[start:l.pos]), start)
}
