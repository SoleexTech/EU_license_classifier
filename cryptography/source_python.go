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

import "strings"

// This file says what the reader needs to know about Python: how a file
// imports, which names it assigns once, and which files are tests.

const pythonID = "python"

var pythonDialect = &dialect{
	id: pythonID,
	syntax: syntax{
		lineComments: []string{"#"},
		tripleQuotes: true,
		prefixes:     true,
		newlines:     true,
	},
	headers: pythonKeywords,
	choice:  map[string]bool{"if": true, "or": true, "and": true},
	bind:    bindPython,
	locals:  localsPython,
}

var pythonLanguage = Language{
	ID: pythonID, Name: "Python", Extensions: []string{".py", ".pyw"},
	read: pythonDialect.read,
	// The conventions of unittest and pytest: test_*.py, *_test.py and
	// conftest.py, and everything in a directory named tests or test. They
	// say nothing of a script without an extension ("run_test").
	test: func(name string, dirs []string) bool {
		base := strings.TrimSuffix(strings.TrimSuffix(name, ".pyw"), ".py")
		if base != name && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test") || base == "conftest") {
			return true
		}
		for _, d := range dirs {
			if d == "tests" || d == "test" {
				return true
			}
		}
		return false
	},
}

// bindPython reads the import statements:
//
//	import hashlib                    hashlib is the module
//	import hashlib as h               h is the module
//	import cryptography.hazmat.primitives.hashes
//	                                  cryptography is the start of its name
//	from hashlib import md5 as m      m is hashlib.md5
//	from cryptography.hazmat.primitives import hashes
//	                                  hashes is the module ...primitives.hashes
//
// An import binds its names in the scope it is in: the file, a class or a
// function (see sourceScan.importAt). Relative imports hide outer names but never
// identify catalogue modules. A star import gives no explicit names.
func bindPython(s *sourceScan) {
	// dotted reads a.b.c at token i and returns it with the token after it.
	dotted := func(i, end int) (string, int) {
		var parts []string
		for i < end && s.toks[i].kind == tokIdent {
			parts = append(parts, s.toks[i].text)
			i++
			if i+1 < end && s.toks[i].is(".") && s.toks[i+1].kind == tokIdent {
				i++
				continue
			}
			break
		}
		return strings.Join(parts, "."), i
	}
	// alias reads "as name" at token i.
	alias := func(i, end int) (string, int) {
		if i+1 < end && s.toks[i].kind == tokIdent && s.toks[i].text == "as" && s.toks[i+1].kind == tokIdent {
			return s.toks[i+1].text, i + 2
		}
		return "", i
	}
	for _, st := range s.statements() {
		i, end := st[0], st[1]
		if s.toks[i].kind != tokIdent {
			continue
		}
		if word := s.toks[i].text; word == "import" || word == "from" {
			for j := i; j < end; j++ {
				s.imported[j] = true
			}
		}
		switch s.toks[i].text {
		case "import":
			for i++; i < end; i++ {
				module, next := dotted(i, end)
				if module == "" {
					break
				}
				s.checkPythonLibrary(module, s.toks[i].line)
				local, next := alias(next, end)
				if local != "" {
					s.bind(next-1, module, "")
				} else {
					first, _, _ := strings.Cut(module, ".")
					s.bind(i, first, "")
				}
				if i = next; i >= end || !s.toks[i].is(",") {
					break
				}
			}
		case "from":
			start := i + 1
			for start < end && (s.toks[start].is(".") || s.toks[start].is("...")) {
				start++
			}
			module, next := "", start
			if start < end && s.toks[start].text != "import" {
				module, next = dotted(start, end)
			}
			if start > i+1 {
				module = "." + module
			}
			if module == "" || next >= end || s.toks[next].kind != tokIdent || s.toks[next].text != "import" {
				continue
			}
			s.checkPythonLibrary(module, s.toks[i].line)
			i = next + 1
			if i < end && s.toks[i].is("(") {
				i++
			}
			for ; i < end && s.toks[i].kind == tokIdent; i++ {
				name := s.toks[i].text
				local, next := alias(i+1, end)
				idx := i
				if local != "" {
					idx = next - 1
				}
				if s.prefixes[module+"."+name] {
					s.bind(idx, module+"."+name, "")
				} else {
					s.bind(idx, module, name)
				}
				if i = next; i >= end || !s.toks[i].is(",") {
					break
				}
			}
		}
	}
}

// pythonKeywords are the keywords that can start a statement which holds an
// assignment after a colon: "else: bits = 1024".
var pythonKeywords = map[string]bool{
	"if": true, "elif": true, "else": true, "try": true, "except": true, "finally": true,
	"for": true, "while": true, "with": true, "class": true, "def": true, "async": true,
	"match": true, "case": true,
}

// augmented are the operators that assign and are not "=".
var augmented = map[string]bool{
	"+=": true, "-=": true, "*=": true, "/=": true, "//=": true, "%=": true, "**=": true,
	">>=": true, "<<=": true, "&=": true, "|=": true, "^=": true, "@=": true, ":=": true,
}

// localsPython records what the file does with its names.
//
// A function and a class are scopes: the statements indented under the def
// or class line, and what follows the name on that line (the parameters).
// A variable has a definition when its scope assigns it exactly once, in a
// plain statement (name = value, or name: type = value), and binds it in no
// other way. Every other way of binding a name marks it as changed: a
// second assignment in the scope, an augmented assignment, a target of for,
// with, except or import, a parameter, a name of a case pattern, and a
// function or a class of that name. A name that a function declares global
// or nonlocal has no definition anywhere. That loses a value; it never
// names a wrong one.
//
// The token that binds a name is marked in binding: it is no use of what
// the name was imported as.
func localsPython(s *sourceScan) {
	statements := s.statements()
	s.typeHints = make([]bool, len(s.toks))
	s.loopTargets = map[int]bool{}
	s.contexts = map[int][2]int{}
	s.transfers = map[int]int{}
	// The scopes. A def or class line at column c ends at the next
	// statement that starts at column c or less.
	type open struct{ scope, column int }
	var stack []open
	for _, st := range statements {
		from, to := st[0], st[1]
		column := s.toks[from].column
		for len(stack) > 0 && stack[len(stack)-1].column >= column {
			stack = stack[:len(stack)-1]
		}
		current := 0
		if len(stack) > 0 {
			current = stack[len(stack)-1].scope
		}
		for i := from; i < to; i++ {
			s.scope[i] = current
		}
		word := from
		if s.toks[word].kind == tokIdent && s.toks[word].text == "async" && word+1 < to {
			word++
		}
		if t := s.toks[word]; t.kind == tokIdent && (t.text == "def" || t.text == "class") && word+1 < to && s.toks[word+1].kind == tokIdent {
			name := word + 1
			s.outer[name] = current
			s.classes[name] = t.text == "class"
			for i := name + 1; i < to; i++ {
				s.scope[i] = name
			}
			stack = append(stack, open{name, column})
		}
	}
	// name returns the identifier at token i when it is a name of its own,
	// not an attribute (self.key).
	name := func(i int) (string, bool) {
		if i < 0 || i >= len(s.toks) || s.toks[i].kind != tokIdent || (i > 0 && s.toks[i-1].is(".")) {
			return "", false
		}
		return s.toks[i].text, true
	}
	// change records that the scope of token i may bind its name in a way
	// the reader does not follow.
	change := func(i int) {
		if n, ok := name(i); ok {
			s.changed[variable{s.scope[i], n}] = true
		}
	}
	// rebind records that token i binds its name.
	rebind := func(i int) {
		if n, ok := name(i); ok {
			s.rebound[variable{s.scope[i], n}] = true
			s.binding[i] = true
		}
	}
	// colon returns the first (or the last) ":" outside brackets in the
	// tokens from..to, or -1.
	colon := func(from, to int, last bool) int {
		found := -1
		for i := from; i < to; i++ {
			if s.depth[i] == s.depth[from] && s.toks[i].is(":") {
				if found = i; !last {
					break
				}
			}
		}
		return found
	}
	assigned := map[variable]int{}
	// A bare name can pass the imported object on. A call, attribute
	// lookup or keyword label cannot.
	passed := func(i, end int) (string, bool) {
		n, ok := name(i)
		return n, ok && (i+1 == end || !s.toks[i+1].is(".") && !s.toks[i+1].is("(") && !s.toks[i+1].is("="))
	}
	withTargets := map[int]int{}
	annotation := map[int]bool{}
	for _, st := range statements {
		from, to := st[0], st[1]
		if s.imported[from] {
			// An import binds names of its own, and a star import any name.
			for i := from; i < to; i++ {
				change(i)
				if s.toks[i].is("*") {
					s.stars[s.scope[from]] = append(s.stars[s.scope[from]], i)
				}
			}
			continue
		}
		first, _ := name(from)
		s.markPythonHints(from, to)
		if first == "with" || first == "async" && from+1 < to && s.toks[from+1].text == "with" {
			start := from + 1
			if first == "async" {
				start++
			}
			if start < to && s.toks[start].is("(") && s.match[start] == to-2 {
				start++
			}
			for j := start; j < to; j++ {
				if s.toks[j].is(",") && s.depth[j] == s.depth[start] {
					start = j + 1
				}
				if s.toks[j].kind == tokIdent && s.toks[j].text == "as" {
					withTargets[j] = start
				}
			}
		}
		if first == "case" && from+1 < to && !s.toks[from+1].is("=") && !s.toks[from+1].is(".") {
			// The pattern of a case line binds the names in it: a name on
			// its own captures a value (case {"sum": md5}). A name with
			// dots is a value to compare with (case Color.RED), a name
			// before "(" a class and a name before "=" one of its
			// attributes. The guard after "if" binds nothing.
			if end := colon(from, to, false); end > 0 {
				for i := from + 1; i < end; i++ {
					n, ok := name(i)
					if ok && n == "if" && s.depth[i] == s.depth[from] {
						break
					}
					change(i)
					if next := s.toks[i+1]; ok && n != "_" && n != "as" && !next.is(".") && !next.is("(") && !next.is("=") {
						rebind(i)
					}
				}
			}
		}
		var equals []int // the "=" outside brackets: each one assigns
		for i := from; i < to; i++ {
			if s.depth[i] == s.depth[from] && s.toks[i].is("=") {
				equals = append(equals, i)
			}
		}
		if len(equals) == 0 {
			continue
		}
		// The annotation of a target is read, not bound: the name before
		// the "=" of "context: SSLContext = make()".
		if c := colon(from, equals[0], false); c >= 0 && c < equals[0]-1 && !pythonKeywords[first] {
			annotation[equals[0]-1] = true
		}
		plain := len(equals) == 1 && first != "" && !pythonKeywords[first] &&
			(equals[0] == from+1 || (from+1 < to && s.toks[from+1].is(":")))
		if plain {
			v := variable{s.scope[from], first}
			assigned[v]++
			// A wrapper or fallback can keep the imported object (f = wrap(f),
			// f = f or other). Reading an attribute or calling it uses the
			// object but does not pass the object itself on. Nor does the
			// label of a keyword argument: the h of "h = Local(h=1)" names
			// a parameter.
			s.assigns[from] = to
			for i := equals[0] + 1; i < to; i++ {
				if n, ok := passed(i, to); ok && n == first {
					delete(s.assigns, from)
					break
				}
			}
			s.defs[v] = [2]int{equals[0] + 1, to}
			s.rebound[v] = true
			s.binding[from] = true
			continue
		}
		// Anything else: the targets are left of the last "=". A compound
		// statement on one line has them after the colon of its header
		// (else: bits = 1024), and an annotated one before the colon of
		// the annotation (self.bits: int = 1024).
		start, stop := from, equals[len(equals)-1]
		if s.toks[from].kind == tokIdent && pythonKeywords[s.toks[from].text] {
			if c := colon(from, equals[0], true); c >= 0 {
				start = c + 1
			}
		} else if c := colon(from, equals[0], false); c >= 0 {
			stop = c
		}
		// In an unpacking assignment the targets can be parenthesized.
		// Keep an alias if the RHS passes the imported object through.
		if len(equals) == 1 && stop == equals[0] && start == from {
			reads := map[string]bool{}
			for j := stop + 1; j < to; j++ {
				if n, ok := passed(j, to); ok {
					reads[n] = true
				}
			}
			positions := s.unpackPositions(start, stop, to)
			s.pythonTargets(start, stop, func(i int) {
				rebind(i)
				if rhs, ok := positions[i]; ok {
					for j := rhs[0]; j < rhs[1]; j++ {
						if n, ok := passed(j, rhs[1]); ok && n == s.toks[i].text {
							return
						}
					}
					s.assigns[i] = to
					if rhs[1] == rhs[0]+1 && s.toks[rhs[0]].kind == tokIdent {
						s.transfers[i] = rhs[0]
					}
					return
				}
				if !reads[s.toks[i].text] {
					s.assigns[i] = to
				}
			})
		}
		for i := start; i < stop; i++ {
			change(i) // also the names in brackets: (bits, mode) = ...
			if _, ok := name(i); !ok || s.depth[i] != s.depth[from] {
				continue
			}
			// A target is a name, or an attribute (ssl.SSLContext = ...):
			// neither is a use.
			end := i + 1
			for end+1 < stop && s.toks[end].is(".") && s.toks[end+1].kind == tokIdent {
				end += 2
			}
			if s.toks[end].is("=") || s.toks[end].is(",") {
				if s.binding[i] = true; end == i+1 {
					rebind(i)
				}
			}
		}
	}
	for v, count := range assigned {
		if count > 1 {
			s.changed[v] = true
		}
	}
	for i, t := range s.toks {
		if t.kind == tokPunct && augmented[t.text] {
			change(i - 1)
			rebind(i - 1)
		}
		if t.kind != tokIdent || (i > 0 && s.toks[i-1].is(".")) {
			continue
		}
		switch t.text {
		case "as":
			if s.imported[i] {
				break
			}
			if target := i + 1; target < len(s.toks) {
				end := target + 1
				if s.match[target] > target {
					end = s.match[target] + 1
				}
				s.pythonTargets(target, end, func(j int) {
					change(j)
					rebind(j)
					if start, ok := withTargets[i]; ok {
						s.assigns[j] = end
						s.contexts[j] = [2]int{start, i}
					}
				})
			}
		case "class":
			change(i + 1)
			rebind(i + 1)
		case "def":
			change(i + 1)
			rebind(i + 1)
			// The parameters: the names after "(", "," and "*".
			if open := i + 2; open < len(s.toks) && s.toks[open].is("(") && s.match[open] > open {
				for j := open + 1; j < s.match[open]; j++ {
					if s.depth[j] == s.depth[open]+1 && (s.toks[j-1].is("(") || s.toks[j-1].is(",") || s.toks[j-1].is("*") || s.toks[j-1].is("**")) {
						change(j)
						rebind(j)
					}
				}
			}
		case "del":
			// The names up to the end of the statement.
			if i > 0 && s.toks[i-1].kind != tokNewline && !s.toks[i-1].is(":") {
				break // not the start of a statement
			}
			for j := i + 1; j < len(s.toks) && s.toks[j].kind != tokNewline; j++ {
				change(j)
				if _, ok := name(j); ok && s.depth[j] == s.depth[i] {
					s.binding[j] = true
				}
			}
		case "for", "lambda":
			// The names up to "in" (for) or ":" (lambda). Only the
			// variables of a for statement are those of the scope: a
			// comprehension and a lambda have their own, which hide what
			// the name stands for outside them.
			statement := t.text == "for" && (i == 0 || s.toks[i-1].kind == tokNewline ||
				(s.toks[i-1].kind == tokIdent && s.toks[i-1].text == "async"))
			var targets []int
			value := false // in the default value of a parameter: lambda h=sha1: ...
			j := i + 1
			for ; j < len(s.toks) && s.toks[j].kind != tokNewline; j++ {
				if u := s.toks[j]; u.is(":") && s.depth[j] == s.depth[i] ||
					u.kind == tokIdent && (u.text == "in" || u.text == "for" || u.text == "lambda") {
					break
				}
				if s.depth[j] == s.depth[i] && (s.toks[j].is("=") || s.toks[j].is(",")) {
					value = s.toks[j].is("=")
				}
				if value {
					continue // a default value reads its names
				}
				if open := s.toks[j]; (open.is("(") || open.is("[")) && s.match[j] > j && j > i+1 &&
					(s.toks[j-1].kind == tokIdent || s.toks[j-1].is(")") || s.toks[j-1].is("]")) {
					// A call or a subscript in a target (for x[i] in ...)
					// reads its names.
					j = s.match[j]
					continue
				}
				change(j)
				// A target is a name of its own, also inside the brackets
				// of a tuple: for (i, name) in pairs.
				if _, ok := name(j); ok && (s.depth[j] == s.depth[i] || t.text == "for") &&
					!s.toks[j+1].is(".") && !s.toks[j+1].is("(") && !s.toks[j+1].is("[") {
					targets = append(targets, j)
				}
			}
			var carried map[string]bool
			boundAt := 0
			if statement && j < len(s.toks) && s.toks[j].text == "in" {
				carried = map[string]bool{}
				comprehension := false
				for k := j + 1; k < len(s.toks) && s.toks[k].kind != tokNewline; k++ {
					if s.depth[k] == s.depth[i] && s.toks[k].is(":") {
						if !comprehension && k > j+3 && s.toks[j+1].is("[") && s.match[j+1] == k-1 {
							boundAt = k + 1
							// A single direct alias has the same value inside
							// and after the loop. Never guess for mixed lists.
							if len(targets) == 1 && targets[0] == i+1 && j == i+2 && s.toks[j+2].kind == tokIdent &&
								(k == j+4 || k == j+5 && s.toks[j+3].is(",")) {
								s.transfers[targets[0]] = j + 2
							}
						}
						break
					}
					if s.toks[k].text == "for" || s.toks[k].is("*") {
						comprehension = true
					}
					if n, ok := passed(k, len(s.toks)); ok {
						carried[n] = true
					}
				}
			}
			for _, k := range targets {
				switch {
				case statement:
					rebind(k)
					if !carried[s.toks[k].text] {
						if boundAt != 0 {
							s.assigns[k] = boundAt
						} else {
							s.loopTargets[k] = true
						}
					}
				case t.text == "lambda":
					s.hideLambdaParameter(i, j, s.toks[k].text)
				case s.depth[i] > 0:
					s.hideComprehensionTarget(i, s.toks[k].text)
				}
				s.binding[k] = true
			}
		case "global", "nonlocal":
			for j := i + 1; j < len(s.toks) && s.toks[j].kind != tokNewline; j++ {
				n, ok := name(j)
				if !ok {
					continue
				}
				if n == "global" || n == "nonlocal" {
					break // the next one reads its own names
				}
				s.shared[n] = true
				s.binding[j] = true
				if t.text == "global" {
					s.globals[variable{s.scope[j], n}] = true
				}
			}
		}
	}
	// A name is read wherever it stands and is not bound: not a target, and
	// not the keyword of an argument (f(key_size=2048)). An annotation
	// before "=" is read.
	for i := range s.toks {
		if _, ok := name(i); !ok || s.imported[i] {
			continue
		}
		if i+1 < len(s.toks) && s.toks[i+1].is("=") && !annotation[i] && (s.depth[i] == 0 || s.toks[i-1].is("(") || s.toks[i-1].is(",")) {
			s.binding[i] = true
		}
		if s.binding[i] {
			continue
		}
		if v, ok := s.variableAt(i); ok {
			s.refs[v]++
		}
	}
}

// unpackPositions pairs flat targets with explicit tuple or list elements.
// Starred, nested or computed sequences retain the conservative fallback.
func (s *sourceScan) unpackPositions(start, eq, end int) map[int][2]int {
	split := func(lo, hi int) [][2]int {
		lo, hi = s.trim(lo, hi)
		if lo < hi && s.toks[lo].is("[") && s.match[lo] == hi-1 {
			lo++
			hi--
		}
		var parts [][2]int
		for i := lo; i < hi; i++ {
			t := s.toks[i]
			if i == lo && t.is("*") || t.kind == tokIdent && (t.text == "for" || t.text == "lambda") {
				return nil
			}
			if s.match[i] > i {
				i = s.match[i]
				continue
			}
			if t.is(",") {
				parts = append(parts, [2]int{lo, i})
				lo = i + 1
			}
		}
		if lo < hi {
			parts = append(parts, [2]int{lo, hi})
		}
		return parts
	}
	left := split(start, eq)
	if len(left) < 2 {
		return nil
	}
	right := split(eq+1, end)
	if len(left) != len(right) {
		return nil
	}
	pairs := map[int][2]int{}
	for n, l := range left {
		if l[1] != l[0]+1 || s.toks[l[0]].kind != tokIdent {
			return nil
		}
		pairs[l[0]] = right[n]
	}
	return pairs
}

// keepContextImport runs while indexing names, after preceding imports
// have been resolved. nullcontext returns its input unchanged.
func (s *sourceScan) keepContextImport(target int) bool {
	expr, ok := s.contexts[target]
	if !ok {
		return false
	}
	start, end := expr[0], expr[1]
	name := s.toks[target].text
	for i := start; i < end; i++ {
		if s.toks[i].kind != tokIdent || s.toks[i].text != name || i > start && s.toks[i-1].is(".") ||
			i+1 < end && (s.toks[i+1].is(".") || s.toks[i+1].is("=") || s.toks[i+1].is("(")) {
			continue
		}
		b, found := s.importAt(i)
		if !found {
			continue
		}
		if manager, ok := s.importAt(start); ok && manager.module == "contextlib" {
			open := start + 1
			if manager.symbol == "" && start+2 < end && s.toks[start+1].is(".") && s.toks[start+2].text == "nullcontext" {
				open += 2
			}
			if (manager.symbol == "nullcontext" || open == start+3) && open < end && s.toks[open].is("(") && s.match[open] == end-1 {
				pos, kw := s.arguments(open)
				arg, named := kw["enter_result"]
				if len(pos) == 1 && len(kw) == 0 {
					arg = pos[0]
				} else if !named || len(pos) != 0 || len(kw) != 1 {
					arg = argument{}
				}
				from, to := s.trim(arg.from, arg.to)
				if from == i && to == i+1 {
					return true
				}
			}
		}
		if s.prefixes[b.module] && len(s.gaps) < maxConflicts {
			s.gaps = append(s.gaps, SourceIssue{"CRYPTOGRAPHY_AMBIGUOUS_SYMBOL", s.toks[target].line, "context manager may replace imported " + name})
		}
		return true
	}
	return false
}

// pythonTargets visits bare assignment targets, skipping attributes and
// subscripts. Expressions inside a subscript still use their imports.
func (s *sourceScan) pythonTargets(from, to int, bind func(int)) {
	for i := from; i < to; i++ {
		t := s.toks[i]
		if (t.is("[") || t.is("(")) && i > from && (s.toks[i-1].kind == tokIdent || s.toks[i-1].is("]") || s.toks[i-1].is(")")) && s.match[i] > i {
			i = s.match[i]
			continue
		}
		if t.kind != tokIdent || i > from && s.toks[i-1].is(".") {
			continue
		}
		if i+1 < len(s.toks) && (s.toks[i+1].is(".") || s.toks[i+1].is("[") || s.toks[i+1].is("(")) {
			continue
		}
		bind(i)
	}
}

// markPythonHints separates annotations from defaults and the function body.
func (s *sourceScan) markPythonHints(from, to int) {
	if s.toks[from].text == "async" {
		from++
	}
	if from >= to {
		return
	}
	def := s.toks[from].text == "def"
	if !def && (pythonKeywords[s.toks[from].text] || s.toks[from].kind != tokIdent) {
		return
	}
	hint := false
	for i := from; i < to; i++ {
		t, d := s.toks[i], s.depth[i]
		if def && d == 1 && t.is(":") || def && d == 0 && t.is("->") || !def && d == 0 && t.is(":") {
			hint = true
		} else if def && (d == 1 && (t.is(",") || t.is("=")) || d == 0 && (t.is(")") || t.is(":"))) {
			hint = false
		} else if !def && d == 0 && t.is("=") {
			return
		} else if hint {
			s.typeHints[i] = true
		}
	}
}

func (s *sourceScan) pythonSecurityFlag(open int) *bool {
	_, kw := s.arguments(open)
	arg, ok := kw["usedforsecurity"]
	if !ok {
		return nil
	}
	from, to := s.trim(arg.from, arg.to)
	if from+1 != to || s.toks[from].kind != tokIdent {
		return nil
	}
	value := s.toks[from].text
	if value != "True" && value != "False" {
		return nil
	}
	flag := value == "True"
	return &flag
}

// checkPythonLibrary records the first import of each library for
// cryptography that the catalogue does not cover.
func (s *sourceScan) checkPythonLibrary(module string, line int) {
	name, _, _ := strings.Cut(module, ".")
	library := s.cat.Unread[name]
	if library == "" || len(s.gaps) >= maxConflicts {
		return
	}
	detail := name + " (" + library + ") is outside the Python catalogue"
	for _, g := range s.gaps {
		if g.Detail == detail {
			return
		}
	}
	s.gaps = append(s.gaps, SourceIssue{"CRYPTOGRAPHY_UNSUPPORTED_LIBRARY", line, detail})
}

func (s *sourceScan) checkPythonCoverage(b binding, rest []string, line int) {
	if len(s.gaps) >= maxConflicts || !strings.HasPrefix(b.module, "Crypto") {
		return
	}
	call := b.module
	if b.symbol != "" {
		call += "." + b.symbol
	}
	if len(rest) > 0 {
		call += "." + strings.Join(rest, ".")
	}
	if call == "Crypto.Cipher.AES.new" || call == "Cryptodome.Cipher.AES.new" {
		s.gaps = append(s.gaps, SourceIssue{"CRYPTOGRAPHY_UNSUPPORTED_CALL", line, call + " is outside the Python catalogue"})
	}
}

// hideLambdaParameter excludes the uses of a parameter in the body of the
// lambda at the token lambda. The body runs from the token after colon to
// the end of the expression the lambda is in: a comma or a closing bracket
// of the brackets around it, or the end of the statement.
func (s *sourceScan) hideLambdaParameter(lambda, colon int, name string) {
	depth := s.depth[lambda]
	for k := colon + 1; k < len(s.toks) && s.toks[k].kind != tokNewline && s.depth[k] >= depth; k++ {
		t := s.toks[k]
		if s.depth[k] == depth && t.is(",") {
			break
		}
		if t.kind == tokIdent && t.text == name && !s.toks[k-1].is(".") {
			s.binding[k] = true
		}
	}
}

// hideComprehensionTarget excludes uses of the loop variable in the result,
// filters and subsequent clauses. The iterable itself sees the outer binding.
//
// Each clause looks at the whole comprehension. The work of all of them is
// limited to a multiple of the size of the file: no real comprehension has
// that many clauses, and one made up to have them must not take minutes.
func (s *sourceScan) hideComprehensionTarget(loop int, name string) {
	depth := s.depth[loop]
	for k := loop - 1; k >= 0 && s.depth[k] >= depth; k-- {
		if s.hidden++; s.hidden > 16*len(s.toks) {
			return
		}
		if s.toks[k].kind == tokIdent && s.toks[k].text == name {
			s.binding[k] = true
		}
	}
	inFilter := false
	for k := loop + 1; k < len(s.toks) && s.depth[k] >= depth; k++ {
		if s.hidden++; s.hidden > 16*len(s.toks) {
			return
		}
		t := s.toks[k]
		if t.kind != tokIdent {
			continue
		}
		if s.depth[k] == depth && (t.text == "if" || t.text == "for") {
			inFilter = true
		}
		if inFilter && t.text == name {
			s.binding[k] = true
		}
	}
}
