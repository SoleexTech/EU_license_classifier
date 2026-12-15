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

// Package spdx reads the license statements that authors write into files:
// SPDX-License-Identifier tags and the SPDX license expressions they hold,
// such as "MIT OR Apache-2.0" or "GPL-2.0-only WITH Classpath-exception-2.0".
//
// A tag is an explicit statement by the author, so it is stage 1 of the
// pipeline described in docs/architecture.md: it wins over text matching,
// which is for the files that have no tag. Identifiers are checked against
// the SPDX License List version used by package licensetype, and every
// expression gets a type.
package spdx

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/licensetype"
)

// Expression is a parsed SPDX license expression (SPDX specification,
// annex "SPDX license expressions").
//
// A compound expression has Op "AND" or "OR" and two or more Terms; nested
// operators of the same kind are flattened, so "A AND (B AND C)" has three
// terms. A simple expression has Op "" and names one license, optionally
// "or later" ("GPL-2.0+") and optionally with an exception ("WITH
// Classpath-exception-2.0").
type Expression struct {
	Op    string
	Terms []*Expression

	// License is an SPDX license identifier, "LicenseRef-<name>" or
	// "DocumentRef-<doc>:LicenseRef-<name>".
	License string
	// OrLater is true for "+" after the identifier.
	OrLater bool
	// Exception is the SPDX exception identifier (or "AdditionRef-<name>")
	// after WITH, or "".
	Exception string
}

// The operators, from the weakest binding to the strongest.
const (
	OpOr   = "OR"
	OpAnd  = "AND"
	opWith = "WITH"
)

// maxDepth limits how deep parentheses may nest. The parser is recursive and
// a tag is untrusted input: without the limit, a megabyte of "(" on a tag
// line overflows the goroutine stack, which ends the process. Real
// expressions nest two or three levels.
const maxDepth = 32

var (
	idRx          = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
	licenseRefRx  = regexp.MustCompile(`^(?:DocumentRef-[A-Za-z0-9.-]+:)?LicenseRef-[A-Za-z0-9.-]+$`)
	additionRefRx = regexp.MustCompile(`^(?:DocumentRef-[A-Za-z0-9.-]+:)?AdditionRef-[A-Za-z0-9.-]+$`)
)

// validName reports whether s can name a license or, with exception set, an
// exception. A name that starts like a reference must be a complete
// reference of the right kind: "LicenseRef-" alone is not a license, and a
// LicenseRef- is not an exception.
func validName(s string, exception bool) bool {
	ref := licenseRefRx
	if exception {
		ref = additionRefRx
	}
	for _, prefix := range []string{"LicenseRef-", "AdditionRef-", "DocumentRef-"} {
		if strings.HasPrefix(s, prefix) {
			return ref.MatchString(s)
		}
	}
	return idRx.MatchString(s)
}

// Parse parses an SPDX license expression. Operators may be upper or lower
// case ("MIT or Apache-2.0"); identifiers are kept as written, see Check for
// their canonical form. Parentheses nested more than maxDepth (32) deep are
// an error.
func Parse(s string) (*Expression, error) {
	p := &parser{toks: tokenize(s)}
	if len(p.toks) == 0 {
		return nil, fmt.Errorf("empty license expression")
	}
	e, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.toks) {
		return nil, fmt.Errorf("unexpected %q after %q", p.toks[p.pos], e)
	}
	return e, nil
}

// tokenize splits s at white space and makes each parenthesis a token of its
// own. Nothing else is special: "+" stays on its identifier, and so does the
// ":" of a DocumentRef-.
func tokenize(s string) []string {
	var toks []string
	for _, f := range strings.Fields(s) {
		for f != "" {
			i := strings.IndexAny(f, "()")
			switch {
			case i < 0:
				toks, f = append(toks, f), ""
			case i == 0:
				toks, f = append(toks, f[:1]), f[1:]
			default:
				toks, f = append(toks, f[:i]), f[i:]
			}
		}
	}
	return toks
}

type parser struct {
	toks []string
	pos  int
	// depth counts the parentheses that are open; see maxDepth.
	depth int
}

func (p *parser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}

// operator reports whether the next token is op, in upper or lower case,
// and consumes it if so.
func (p *parser) operator(op string) bool {
	t := p.peek()
	if t == op || t == strings.ToLower(op) {
		p.pos++
		return true
	}
	return false
}

func isOperator(t string) bool {
	switch strings.ToUpper(t) {
	case OpAnd, OpOr, opWith:
		return t == strings.ToUpper(t) || t == strings.ToLower(t)
	}
	return false
}

// or := and { OR and }
func (p *parser) or() (*Expression, error) {
	return p.compound(OpOr, p.and)
}

// and := term { AND term }
func (p *parser) and() (*Expression, error) {
	return p.compound(OpAnd, p.term)
}

func (p *parser) compound(op string, next func() (*Expression, error)) (*Expression, error) {
	first, err := next()
	if err != nil {
		return nil, err
	}
	terms := []*Expression{first}
	for p.operator(op) {
		e, err := next()
		if err != nil {
			return nil, err
		}
		terms = append(terms, e)
	}
	if len(terms) == 1 {
		return first, nil
	}
	out := &Expression{Op: op}
	for _, t := range terms {
		if t.Op == op {
			out.Terms = append(out.Terms, t.Terms...)
		} else {
			out.Terms = append(out.Terms, t)
		}
	}
	return out, nil
}

// term := "(" or ")" | license [ "+" ] [ WITH exception ]
func (p *parser) term() (*Expression, error) {
	t := p.peek()
	switch {
	case t == "":
		return nil, fmt.Errorf("expression ends where a license was expected")
	case t == "(":
		if p.depth == maxDepth {
			return nil, fmt.Errorf("parentheses are nested more than %d deep", maxDepth)
		}
		p.depth++
		p.pos++
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		if p.peek() != ")" {
			return nil, fmt.Errorf("missing %q after %q", ")", e)
		}
		p.depth--
		p.pos++
		return e, nil
	case t == ")" || isOperator(t):
		return nil, fmt.Errorf("unexpected %q where a license was expected", t)
	}
	p.pos++
	e := &Expression{License: t}
	if strings.HasSuffix(t, "+") {
		e.License, e.OrLater = strings.TrimSuffix(t, "+"), true
	}
	if !validName(e.License, false) {
		return nil, fmt.Errorf("%q is not a license identifier", t)
	}
	if p.operator(opWith) {
		x := p.peek()
		if x == "" || x == "(" || x == ")" || isOperator(x) || !validName(x, true) {
			return nil, fmt.Errorf("WITH after %q is not followed by an exception", t)
		}
		p.pos++
		e.Exception = x
	}
	return e, nil
}

// String returns the expression with upper-case operators and only the
// parentheses that are needed.
func (e *Expression) String() string {
	if e == nil {
		return ""
	}
	if e.Op == "" {
		s := e.License
		if e.OrLater {
			s += "+"
		}
		if e.Exception != "" {
			s += " WITH " + e.Exception
		}
		return s
	}
	parts := make([]string, len(e.Terms))
	for i, t := range e.Terms {
		parts[i] = t.String()
		if t.Op == OpOr && e.Op == OpAnd {
			parts[i] = "(" + parts[i] + ")"
		}
	}
	return strings.Join(parts, " "+e.Op+" ")
}

// Licenses returns the license identifiers in the expression, in order and
// without repeats, with "+" kept ("GPL-2.0+").
func (e *Expression) Licenses() []string {
	var out []string
	seen := map[string]bool{}
	e.walk(func(l *Expression) {
		id := l.License
		if l.OrLater {
			id += "+"
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	})
	return out
}

func (e *Expression) walk(f func(*Expression)) {
	if e.Op == "" {
		f(e)
		return
	}
	for _, t := range e.Terms {
		t.walk(f)
	}
}

// Check returns a copy of the expression with every identifier in its
// canonical case ("mit" becomes "MIT"), and the problems found: identifiers
// that are not on the SPDX License List and deprecated identifiers, with the
// identifier to use instead where there is one. LicenseRef- and
// DocumentRef- names are the author's own and are not checked.
func (e *Expression) Check() (*Expression, []string) {
	return e.check(false)
}

// Tags also report unclassified alternatives and exception effects.
// Check each term independently so a deprecation cannot hide another issue.
func (e *Expression) check(reportTypes bool) (*Expression, []string) {
	var problems []string
	out := e.clone()
	out.walk(func(l *Expression) {
		lic, known := licensetype.Lookup(l.License)
		ref := licenseRefRx.MatchString(l.License)
		if !ref && (!known || !lic.SPDX) {
			problems = append(problems, fmt.Sprintf("%s is not an SPDX license identifier", l.License))
		} else {
			if !ref {
				l.License = lic.ID
				if lic.Deprecated {
					problems = append(problems, deprecation(l))
				}
			}
			if reportTypes && out.Op != "" && (!known || lic.Type == licensetype.Unknown) {
				problems = append(problems, "unknown license type for "+l.License)
			}
		}
		if l.Exception == "" {
			return
		}
		exc, ok := licensetype.LookupException(l.Exception)
		if !ok && !additionRefRx.MatchString(l.Exception) {
			problems = append(problems, fmt.Sprintf("%s is not an SPDX license exception", l.Exception))
			return
		}
		if ok {
			l.Exception = exc.ID
			if exc.Deprecated {
				problems = append(problems, fmt.Sprintf("%s is deprecated", exc.ID))
			}
		}
		if reportTypes && (!ok || exc.Type == licensetype.Unknown) {
			problems = append(problems, "unknown exception type for "+l.Exception)
		}
	})
	return out, problems
}

// deprecation describes a deprecated identifier and, for the GNU licenses,
// names the identifier that replaces it: GPL-2.0 is GPL-2.0-only, GPL-2.0+
// is GPL-2.0-or-later.
func deprecation(l *Expression) string {
	written := l.License
	if l.OrLater {
		written += "+"
	}
	suffix := "-only"
	if l.OrLater {
		suffix = "-or-later"
	}
	if r, ok := licensetype.Lookup(l.License + suffix); ok && r.SPDX && !r.Deprecated {
		return fmt.Sprintf("%s is deprecated; use %s", written, r.ID)
	}
	return fmt.Sprintf("%s is deprecated", written)
}

func (e *Expression) clone() *Expression {
	c := *e
	c.Terms = make([]*Expression, len(e.Terms))
	for i, t := range e.Terms {
		c.Terms[i] = t.clone()
	}
	if len(e.Terms) == 0 {
		c.Terms = nil
	}
	return &c
}

// Type summarises the expression in one license type, for sorting and
// triage, together with whether a network clause applies:
//
//   - a license has the type licensetype gives it (Unknown for a
//     LicenseRef- name it does not know);
//   - "X WITH E", when X is copyleft, has the less restrictive of the types
//     of X and of the exception: an exception can relax copyleft. For any
//     other X the exception changes nothing. It cannot lift a non-commercial
//     or source-available restriction, or make an unknown license known;
//   - "A OR B" has the type of the less restrictive choice, which the
//     licensee may make;
//   - "A AND B" has the type of the more restrictive one, since both apply.
//
// Restrictiveness is the order of licensetype.Types. Unknown counts as the
// most restrictive type. "LicenseRef-X OR MIT" is permissive, because the
// licensee may choose MIT; "LicenseRef-X AND MIT" is unknown. A LicenseRef-
// name that is also a corpus name (LicenseRef-SQLite) gets the type of the
// corpus text, although another project may use the same name for a
// different text.
//
// The summary is not a compliance decision: an OR lets the licensee choose,
// but the choice must still be made and recorded.
func (e *Expression) Type() (licensetype.Type, bool) {
	if e.Op == "" {
		t, network := licensetype.Unknown, false
		if l, ok := licensetype.Lookup(e.License); ok {
			t, network = l.Type, l.Network
		}
		if e.Exception != "" && t.Copyleft() {
			if x, ok := licensetype.LookupException(e.Exception); ok && x.Type != licensetype.Unknown && x.Type.Order() < t.Order() {
				t = x.Type
			}
		}
		return t, network
	}
	best, bestNet := e.Terms[0].Type()
	for _, term := range e.Terms[1:] {
		t, n := term.Type()
		switch e.Op {
		case OpOr:
			if t.Order() < best.Order() || (t == best && bestNet && !n) {
				best, bestNet = t, n
			}
		case OpAnd:
			if t.Order() > best.Order() {
				best = t
			}
			bestNet = bestNet || n
		}
	}
	return best, bestNet
}
