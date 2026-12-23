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
	"sort"
	"strconv"
	"strings"
)

// This file is the reader for the languages other than Go. It works on the
// tokens of a file (source_lexer.go), not on a syntax tree, and is the same
// for every language: a dialect says how the language imports and how it
// assigns. The reader then does what the Go reader does. It collects the
// sites (the uses of catalogued identifiers), resolves each one from the
// arguments of its call, and reports the sites that are not folded into
// another one.
//
// It knows less than the Go reader, which has a syntax tree and the
// parser's resolution of names. A name is taken for what the file imports
// under it, except where it is bound (assigned, or the keyword of an
// argument) and inside a function that has a variable of that name. A value
// is followed to a variable that is assigned exactly once in its scope (a
// function, a class or the file).

// dialect is what the reader needs to know about one language.
type dialect struct {
	id     string
	syntax syntax
	// headers holds the words that start a statement whose header ends
	// with a colon and can have its body on the same line: "try: import x".
	headers map[string]bool
	// choice holds the words that make an expression one of several
	// values: "a if c else b", "a or b".
	choice map[string]bool
	// bind reads the import statements and records what each imported name
	// is, with sourceScan.bind. It marks their tokens in imported (an
	// import is not a use) and lists in bound the tokens of the names they
	// bind.
	bind func(s *sourceScan)
	// locals records the scope of each token (sourceScan.scope, outer and
	// classes), the variables assigned once (defs), the variables whose
	// value can change (changed), the tokens that bind a name (binding) and
	// their variables (rebound), the names a function declares global
	// (globals), and how often each variable is read (refs).
	locals func(s *sourceScan)
}

// A variable is a name in the scope that binds it. The scope is 0 for the
// file, and for a function or a class the index of the token that names it.
type variable struct {
	scope int
	name  string
}

// read returns the reader of a language for Language.read.
func (d *dialect) read(cat *Catalog, path string, src []byte) ([]Finding, error) {
	found, _ := d.inspect(cat, path, src, false)
	return found, nil
}

// inspect keeps recovery available to callers while identifying incomplete coverage.
func (d *dialect) inspect(cat *Catalog, path string, src []byte, strict bool) ([]Finding, []SourceIssue) {
	lc := cat.Languages[d.id]
	if lc == nil {
		return nil, nil
	}
	s := &sourceScan{
		d:        d,
		cat:      lc,
		path:     path,
		toks:     lex(src, d.syntax),
		prefixes: lc.prefixes,
		imports:  map[variable][]int{},
		block:    map[int]int{},
		assigns:  map[int]int{},
		shadows:  map[int][]int{},
		bound:    map[int]binding{},
		globals:  map[variable]bool{},
		choices:  map[[2]int]bool{},
		outer:    map[int]int{},
		classes:  map[int]bool{},
		defs:     map[variable][2]int{},
		changed:  map[variable]bool{},
		rebound:  map[variable]bool{},
		stars:    map[int][]int{},
		shared:   map[string]bool{},
		refs:     map[variable]int{},
		at:       map[int]*sourceSite{},
		passed:   map[int]bool{},
		passes:   map[variable]int{},
	}
	s.imported = make([]bool, len(s.toks))
	s.binding = make([]bool, len(s.toks))
	s.scope = make([]int, len(s.toks))
	found := s.scan()
	if !strict {
		return found, nil
	}
	var issues []SourceIssue
	// One issue for each name that the imports of a scope give two
	// meanings, when one of them is in the catalogue: the others cannot
	// lead to a finding.
	seen := map[variable]bool{}
	for _, i := range s.conflicts {
		v := variable{s.scope[i], s.toks[i].text}
		if s.globals[v] {
			v.scope = 0
		}
		// Check the complete list once per name, including names with
		// no catalogue match. Only reported conflicts count toward the cap.
		if seen[v] {
			continue
		}
		seen[v] = true
		catalogued := false
		for _, c := range s.imports[v] {
			if s.prefixes[s.bound[c].module] {
				catalogued = true
				break
			}
		}
		if !catalogued {
			continue
		}
		issues = append(issues, SourceIssue{"CRYPTOGRAPHY_AMBIGUOUS_SYMBOL", s.toks[i].line, "the imports of one scope give " + strconv.Quote(v.name) + " two meanings"})
		if len(issues) == maxConflicts {
			break
		}
	}
	field := false
	for i, t := range s.toks {
		if t.unterminated || (t.kind == tokPunct && len(t.text) == 1 && strings.Contains("()[]{}", t.text) && s.match[i] < 0) {
			return nil, []SourceIssue{{"SOURCE_PARSE_ERROR", t.line, "unclosed string or mismatched bracket; file excluded"}}
		}
		if t.replacement && !field {
			field = true
			issues = append(issues, SourceIssue{"SOURCE_UNSUPPORTED_EXPRESSION", t.line, "formatted string contains an unsupported field"})
		}
	}
	return found, append(issues, s.gaps...)
}

// binding says what an imported name is.
type binding struct {
	// module is a catalogued module, or the start of the name of one: after
	// "import cryptography" the name cryptography stands for the start of
	// cryptography.hazmat.primitives.hashes.
	module string
	// symbol is set when the name is an identifier of the module:
	// "from hashlib import md5".
	symbol string
}

// A sourceSite is a use of a catalogued identifier.
type sourceSite struct {
	start  int // the token the use starts at
	open   int // the "(" of its call, or -1 when it is not called
	module string
	name   string
	spec   *Spec

	// argument and via are those of the Go reader's site: see folded.
	argument bool
	via      []variable

	resolving bool
	resolved  *Properties
	bits      int
	keyBits   int // see operand
}

// sourceScan is the scan of one file.
type sourceScan struct {
	d    *dialect
	cat  *LanguageCatalog
	path string
	toks []sourceToken
	// match gives, for a bracket, the index of the bracket that closes or
	// opens it, and -1 for a bracket without a partner and for every other
	// token. depth is the number of brackets open around a token.
	match []int
	depth []int
	// prefixes holds the name of every module and every start of one that
	// ends at a dot: "cryptography", "cryptography.hazmat", ...
	prefixes map[string]bool

	// stmts holds the statements, once statements has listed them.
	stmts [][2]int
	// nested counts the calls of resolve that are running, and hidden the
	// tokens that the dialect looked at to hide the variables of
	// comprehensions.
	nested int
	hidden int

	// imported marks the tokens of the import statements, and bound lists
	// the tokens of the names they bind.
	imported []bool
	bound    map[int]binding
	// imports lists, for each name a scope imports, the tokens that bind
	// it, in the order of the file, and block gives the block of
	// statements each of those tokens is in. conflicts holds the tokens of
	// the imports that give a name another meaning than the first import
	// of the name in its scope.
	imports   map[variable][]int
	block     map[int]int
	conflicts []int
	// assigns maps targets to the first token after the value is bound.
	// For each import, shadows
	// lists the starts and ends of the ranges where assignments hide it.
	assigns     map[int]int
	shadows     map[int][]int
	loopTargets map[int]bool
	contexts    map[int][2]int // target -> context expression
	transfers   map[int]int    // unpacked target -> bare name on the right
	typeHints   []bool
	gaps        []SourceIssue

	// scope is the scope of each token (see variable) and outer the scope
	// around each scope other than the file. classes holds the scopes that
	// are classes: the functions inside a class do not see its names.
	scope   []int
	outer   map[int]int
	classes map[int]bool
	// defs holds the tokens of the value of each variable that is assigned
	// once. changed holds the variables that are bound in any other way,
	// and shared the names a function declares to be of another scope
	// (global, nonlocal): neither has a value the reader can rely on.
	// globals holds the names each scope declares global: what the scope
	// binds under such a name is a name of the file.
	// stars lists, for each scope, the imports of every name of a module
	// (from m import *): one can bind any name again.
	defs    map[variable][2]int
	changed map[variable]bool
	shared  map[string]bool
	globals map[variable]bool
	stars   map[int][]int
	refs    map[variable]int
	// choices remembers, for the expressions siteOf has looked at, whether
	// each one is a choice between values.
	choices map[[2]int]bool
	// binding marks the tokens that bind a name or are the keyword of an
	// argument: no use of what the name stands for. rebound holds the
	// variables bound by anything but an import.
	binding []bool
	rebound map[variable]bool

	sites []*sourceSite
	at    map[int]*sourceSite // by the token a site starts at
	// passed holds the tokens (identifiers) through which a site was found
	// as an argument, and passes counts them for each variable.
	passed   map[int]bool
	passes   map[variable]int
	findings []Finding
}

func (s *sourceScan) scan() []Finding {
	s.brackets()
	s.d.bind(s)
	if len(s.bound) == 0 {
		return nil // nothing below can match
	}
	s.d.locals(s)
	s.indexImports()
	s.collect()
	// Resolve every site first: resolving a site marks the sites in its
	// arguments, whatever their order in the file, and folded needs all the
	// marks.
	for _, st := range s.sites {
		s.resolve(st)
	}
	for _, st := range s.sites {
		if !s.folded(st) {
			t := s.toks[st.start]
			occ := Occurrence{Path: s.path, Line: t.line, Column: t.column, Symbol: st.module + "." + st.name, Language: s.d.id}
			if s.d.id == pythonID && st.module == "hashlib" && st.open >= 0 {
				occ.UsedForSecurity = s.pythonSecurityFlag(st.open)
			}
			s.findings = append(s.findings, Finding{
				Properties: *st.resolved,
				Occurrence: occ,
			})
		}
	}
	sort.SliceStable(s.findings, func(i, j int) bool {
		return s.findings[i].Occurrence.Before(s.findings[j].Occurrence)
	})
	return s.findings
}

// brackets fills in match and depth.
func (s *sourceScan) brackets() {
	s.match = make([]int, len(s.toks))
	s.depth = make([]int, len(s.toks))
	closes := map[string]string{")": "(", "]": "[", "}": "{"}
	var open []int
	for i, t := range s.toks {
		s.match[i] = -1
		s.depth[i] = len(open)
		if t.kind != tokPunct {
			continue
		}
		switch t.text {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			if n := len(open); n > 0 && s.toks[open[n-1]].text == closes[t.text] {
				s.match[i], s.match[open[n-1]] = open[n-1], i
				open = open[:n-1]
				s.depth[i] = len(open)
			}
		}
	}
}

// statements returns the token ranges of the statements, where the language
// ends them with a tokNewline. A header that has its body on the same line
// is a statement of its own, and so is the body: "try: import hashlib" is
// "try:" and "import hashlib". The two ranges touch; other statements have
// a tokNewline between them.
func (s *sourceScan) statements() [][2]int {
	if s.stmts != nil {
		return s.stmts
	}
	out := [][2]int{}
	add := func(from, to int) {
		if t := s.toks[from]; t.kind == tokIdent && s.d.headers[t.text] {
			for i := from + 1; i < to-1; i++ {
				if s.depth[i] == s.depth[from] && s.toks[i].is(":") {
					out = append(out, [2]int{from, i + 1})
					from = i + 1
					break
				}
			}
		}
		out = append(out, [2]int{from, to})
	}
	from := 0
	for i, t := range s.toks {
		if t.kind == tokNewline {
			if i > from {
				add(from, i)
			}
			from = i + 1
		}
	}
	if from < len(s.toks) {
		add(from, len(s.toks))
	}
	s.stmts = out
	return out
}

// The reader resolves a call inside a call inside a call down to maxNesting
// calls at a time: no real file nests them deeper, and following them
// further would use that much stack. It looks at no more than importWindow
// imports of one name in one scope, and reports no more than maxConflicts
// names that imports give two meanings.
const (
	maxNesting   = 500
	importWindow = 16
	maxConflicts = 20
)

// indexImports files the names that the imports bind under their scopes.
// It runs after the dialect's locals, which knows the scopes.
func (s *sourceScan) indexImports() {
	// A block is a run of statements at one indentation with no statement
	// between them that is indented less: the statements of a block run
	// one after the other. A body on the line of its header is a block of
	// its own.
	type level struct {
		column, id int
		hidden     []int // imports first hidden at this level
		copies     []int // aliases assigned from imports in this block
	}
	var stack []level
	ids, id := 0, 0
	first := map[variable]binding{}
	stmts := s.statements()
	var pending []int
	for k, st := range stmts {
		switch {
		case k > 0 && stmts[k-1][1] == st[0]:
			ids++
			id = ids
			// Pop this inline body on the next logical line.
			stack = append(stack, level{column: -1, id: id})
		case k > 0 && s.toks[st[0]-1].line == s.toks[st[0]].line:
			// A statement after a semicolon ("a = 1; import b", and
			// "if x: a = 1; import b") is in the block of the statement
			// before it: the token that ends that one is on this line.
		default:
			column := s.toks[st[0]].column
			for len(stack) > 0 {
				top := stack[len(stack)-1]
				if top.column >= 0 && top.column <= column {
					break
				}
				for _, c := range top.hidden {
					s.shadows[c] = append(s.shadows[c], st[0])
				}
				for _, c := range top.copies {
					s.shadows[c] = append(s.shadows[c], st[0])
				}
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 || stack[len(stack)-1].column < column {
				ids++
				stack = append(stack, level{column: column, id: ids})
			}
			id = stack[len(stack)-1].id
		}
		// The RHS still reads the old binding. Hide earlier imports in
		// this body and its children, then restore them on dedent. A
		// later import has its own token and starts visible.
		hide := func(i, start int) {
			list := s.imports[variable{s.scope[i], s.toks[i].text}]
			top := &stack[len(stack)-1]
			for _, c := range list[max(0, len(list)-importWindow):] {
				if len(s.shadows[c])%2 == 0 {
					s.shadows[c] = append(s.shadows[c], start)
					top.hidden = append(top.hidden, c)
				}
			}
		}
		// A loop may run zero times. Shadow its targets in the body
		// only, after reading the iterable, and restore them on dedent.
		for _, i := range pending {
			hide(i, st[0])
		}
		pending = pending[:0]
		for i := st[0]; i < st[1]; i++ {
			if s.loopTargets[i] {
				pending = append(pending, i)
			} else if start := s.assigns[i]; start != 0 && !s.keepContextImport(i) {
				hide(i, start)
			}
			// A copy becomes visible only after the whole RHS, even when
			// replacing an existing import in a simultaneous swap.
			if rhs, ok := s.transfers[i]; ok {
				v := variable{s.scope[i], s.toks[i].text}
				if original, found := s.importAt(rhs); found && original.symbol == "" && !s.shared[v.name] {
					s.bound[i] = original
					s.shadows[i] = []int{0, st[1]}
					top := &stack[len(stack)-1]
					top.copies = append(top.copies, i)
				}
			}
			b, ok := s.bound[i]
			if !ok {
				continue
			}
			v := variable{s.scope[i], s.toks[i].text}
			if s.globals[v] {
				v.scope = 0
			}
			// An explicit assignment is not a competing import.
			if _, copy := s.transfers[i]; !copy {
				if old, ok := first[v]; !ok {
					first[v] = b
				} else if old != b {
					s.conflicts = append(s.conflicts, i)
				}
			}
			s.imports[v] = append(s.imports[v], i)
			s.block[i] = id
		}
	}
}

// bind delays import resolution until the lexical scopes are known.
// Record unrecognised modules too, so they hide imports in outer scopes.
func (s *sourceScan) bind(index int, module, symbol string) {
	s.bound[index] = binding{module: module, symbol: symbol}
}

// collect finds the sites: every chain of identifiers (a.b.c) that starts
// with an imported name and leads to a catalogued identifier.
func (s *sourceScan) collect() {
	for i, t := range s.toks {
		if t.kind != tokIdent || s.imported[i] || s.binding[i] || (i > 0 && s.toks[i-1].is(".")) {
			continue
		}
		b, ok := s.importAt(i)
		if !ok {
			continue
		}
		// parts are the identifiers of the chain.
		parts := []string{t.text}
		end := i + 1
		for end+1 < len(s.toks) && s.toks[end].is(".") && s.toks[end+1].kind == tokIdent {
			parts = append(parts, s.toks[end+1].text)
			end += 2
		}
		if s.d.id == pythonID && end < len(s.toks) && s.toks[end].is("(") && s.match[end] >= 0 {
			s.checkPythonCoverage(b, parts[1:], t.line)
		}
		module, rest := b.module, parts[1:]
		prefix := b.symbol
		if prefix == "" {
			// Follow the chain into the modules inside the one imported.
			for len(rest) > 0 && s.prefixes[module+"."+rest[0]] {
				module, rest = module+"."+rest[0], rest[1:]
			}
		}
		m := s.cat.Modules[module]
		if m == nil {
			continue
		}
		// The identifier is the longest name the module has: "TLSVersion"
		// is none, "TLSVersion.TLSv1_2" is one.
		name, used := "", 0
		for n := 0; n <= len(rest) && n <= 2; n++ {
			candidate := strings.Join(rest[:n], ".")
			if prefix != "" && candidate != "" {
				candidate = prefix + "." + candidate
			} else if prefix != "" {
				candidate = prefix
			}
			if candidate != "" && m.Symbols[candidate] != nil {
				name, used = candidate, n
			}
		}
		if name == "" {
			continue
		}
		last := i + 2*(len(parts)-len(rest)+used) - 1 // the token after the identifier
		st := &sourceSite{start: i, open: -1, module: module, name: name, spec: m.Symbols[name]}
		if last < len(s.toks) && s.toks[last].is("(") && s.match[last] >= 0 {
			st.open = last
		}
		if module == "ssl" && name == "SSLContext" && st.open < 0 && len(s.typeHints) > i && s.typeHints[i] {
			continue
		}
		s.sites = append(s.sites, st)
		s.at[i] = st
	}
}

// importAt returns what the name at token i was imported as. It stops at
// the nearest scope that imports the name, even from a module outside the
// catalogue, and at a function that binds the name in another way.
func (s *sourceScan) importAt(i int) (binding, bool) {
	name := s.toks[i].text
	for scope := s.scope[i]; ; scope = s.outer[scope] {
		if scope != s.scope[i] && s.classes[scope] {
			continue
		}
		v := variable{scope, name}
		if list := s.imports[v]; len(list) > 0 {
			c := s.importFor(list, i, scope == s.scope[i])
			// An odd number of boundaries through i means the assignment
			// still applies. The final range can extend to EOF.
			if c < 0 || sort.SearchInts(s.shadows[c], i+1)%2 != 0 {
				return binding{}, false
			}
			b := s.bound[c]
			return b, b.module != ""
		}
		if scope == 0 || (!s.classes[scope] && s.rebound[v] && !s.shared[name]) {
			return binding{}, false
		}
	}
}

// importFor returns the import that a use at the token use reads, of the
// imports in list, which bind one name in one scope. same says that the use
// is in that scope.
//
// An import replaces the earlier imports of its block. Imports in different
// blocks are alternatives: the branches of a try or an if statement, of
// which the reader cannot tell which one ran. Of the alternatives it takes
// one from a catalogued module before any other, and then the nearest one
// before the use:
//
//	try:
//	    from hashlib import md5
//	except ImportError:
//	    from md5 import md5       # md5 is still read as hashlib.md5
//
// A use in another scope (a function that runs later) reads the last
// import of each block.
func (s *sourceScan) importFor(list []int, use int, same bool) int {
	before := len(list)
	if same {
		before = sort.SearchInts(list, use)
	}
	// The imports nearest before the use, and the first one after it.
	window := list[max(0, before-importWindow):min(len(list), before+1)]
	// A copy outside its lifetime must neither win nor displace the
	// previous import. In particular every RHS reads the pre-swap values.
	if len(s.transfers) > 0 {
		var active [importWindow + 1]int
		n := 0
		for _, c := range window {
			if _, copy := s.transfers[c]; copy && sort.SearchInts(s.shadows[c], use+1)%2 != 0 {
				continue
			}
			active[n] = c
			n++
		}
		window = active[:n]
	}
	best := -1
	for pass := 0; pass < 2 && best < 0; pass++ {
		for k, c := range window {
			if pass == 0 && !s.prefixes[s.bound[c].module] {
				continue
			}
			replaced := false
			for _, d := range window[k+1:] {
				if (d < use || !same) && s.block[d] == s.block[c] {
					replaced = true
					break
				}
			}
			if !replaced && (best < 0 || c < use || !same) {
				best = c
			}
		}
	}
	return best
}

// An argument is one argument of a call: the tokens of its value, and its
// keyword when it has one.
type argument struct {
	keyword  string
	from, to int
}

// arguments splits the arguments of the call that opens at the token open.
// The positional arguments stop at the first one that is unpacked (*args):
// the positions after it are not known.
func (s *sourceScan) arguments(open int) (positional []argument, keywords map[string]argument) {
	keywords = map[string]argument{}
	end := s.match[open]
	unpacked := false
	add := func(from, to int) {
		if from >= to {
			return
		}
		switch {
		case s.toks[from].is("*") || s.toks[from].is("**"):
			unpacked = true
		case to-from >= 2 && s.toks[from].kind == tokIdent && s.toks[from+1].is("="):
			keywords[s.toks[from].text] = argument{keyword: s.toks[from].text, from: from + 2, to: to}
		case !unpacked:
			positional = append(positional, argument{from: from, to: to})
		}
	}
	from := open + 1
	for i := open + 1; i < end; i++ {
		if m := s.match[i]; m > i {
			i = m // skip what is inside brackets
			continue
		}
		if s.toks[i].is(",") {
			add(from, i)
			from = i + 1
		}
	}
	add(from, end)
	return positional, keywords
}

// locate returns the tokens of the argument of a kind in the call of st.
func (s *sourceScan) locate(st *sourceSite, kind string) (from, to int, ok bool) {
	if st.open < 0 {
		return 0, 0, false
	}
	positional, keywords := s.arguments(st.open)
	if k, has := st.spec.Keywords[kind]; has {
		if a, found := keywords[k]; found {
			return a.from, a.to, true
		}
	}
	if i, has := st.spec.Args[kind]; has && i < len(positional) {
		return positional[i].from, positional[i].to, true
	}
	return 0, 0, false
}

// trim removes the parentheses around a whole expression.
func (s *sourceScan) trim(from, to int) (int, int) {
	for to-from >= 2 && s.toks[from].is("(") && s.match[from] == to-1 {
		from, to = from+1, to-1
	}
	return from, to
}

// binds reports whether a scope binds a name.
func (s *sourceScan) binds(v variable) bool {
	_, ok := s.defs[v]
	return ok || s.changed[v]
}

// variableAt returns the variable that the name at token i stands for: the
// name in the nearest scope around the token that binds it. The names of a
// class are seen in the class only, not in its functions. It returns false
// for a name that no scope of the file binds.
func (s *sourceScan) variableAt(i int) (variable, bool) {
	name := s.toks[i].text
	for scope := s.scope[i]; ; scope = s.outer[scope] {
		if v := (variable{scope, name}); s.binds(v) && (scope == s.scope[i] || !s.classes[scope]) {
			return v, true
		}
		if scope == 0 {
			return variable{}, false
		}
	}
}

// definition returns the tokens of the value of the variable at token i,
// when its scope assigns it exactly once and nothing else can change it.
func (s *sourceScan) definition(i int) (from, to int, ok bool) {
	v, ok := s.variableAt(i)
	if !ok || s.changed[v] || s.shared[v.name] {
		return 0, 0, false
	}
	d, ok := s.defs[v]
	if !ok {
		return 0, 0, false
	}
	// A star import after the assignment can bind the name again.
	for _, star := range s.stars[v.scope] {
		if star > d[0] {
			return 0, 0, false
		}
	}
	// A class reads a name from the code around it until the class assigns
	// it: when both bind the name, the reader cannot tell which one a use
	// in the class reads.
	if s.classes[v.scope] {
		for scope := s.outer[v.scope]; ; scope = s.outer[scope] {
			if s.binds(variable{scope, v.name}) {
				return 0, 0, false
			}
			if scope == 0 {
				break
			}
		}
	}
	return d[0], d[1], true
}

// intValue returns the integer an expression stands for: a number, a name
// assigned one, or two of those with *, //, +, - or << between them.
func (s *sourceScan) intValue(from, to, depth int) (int, bool) {
	if depth > maxDepth {
		return 0, false
	}
	from, to = s.trim(from, to)
	switch to - from {
	case 1:
		t := s.toks[from]
		switch t.kind {
		case tokNumber:
			n, err := strconv.ParseInt(strings.ReplaceAll(t.text, "_", ""), 0, 32)
			return int(n), err == nil
		case tokIdent:
			if a, b, ok := s.definition(from); ok {
				return s.intValue(a, b, depth+1)
			}
		}
	case 3:
		x, ok1 := s.intValue(from, from+1, depth+1)
		y, ok2 := s.intValue(from+2, to, depth+1)
		if !ok1 || !ok2 || s.toks[from+1].kind != tokPunct {
			return 0, false
		}
		switch s.toks[from+1].text {
		case "*":
			return x * y, true
		case "//":
			if y != 0 {
				return x / y, true
			}
		case "+":
			return x + y, true
		case "-":
			return x - y, true
		case "<<":
			if y >= 0 && y < 31 {
				return x << y, true
			}
		}
	}
	return 0, false
}

// byteLen returns the length in bytes of the value of an expression: a
// string written in the file, the result of a call that returns a given
// number of bytes (the "length" argument of its Spec) or that generates a
// key of a known size, or a name assigned one of those.
func (s *sourceScan) byteLen(from, to, depth int) (int, bool) {
	if depth > maxDepth {
		return 0, false
	}
	from, to = s.trim(from, to)
	if to <= from {
		return 0, false
	}
	t := s.toks[from]
	if to-from == 1 {
		switch {
		case t.kind == tokString && t.constant:
			return len(t.text), true
		case t.kind == tokIdent:
			if a, b, ok := s.definition(from); ok {
				return s.byteLen(a, b, depth+1)
			}
		}
		return 0, false
	}
	if st := s.at[from]; st != nil && st.open >= 0 && s.match[st.open] == to-1 {
		if a, b, ok := s.locate(st, "length"); ok {
			return s.intValue(a, b, depth+1)
		}
		// A call that generates a key of a known size returns that key:
		// AESGCM.generate_key(bit_length=256) is 32 bytes long.
		if generates(st.spec) {
			if s.resolve(st); st.bits > 0 && st.bits%8 == 0 {
				return st.bits / 8, true
			}
		}
	}
	return 0, false
}

// generates reports whether an identifier generates a key.
func generates(spec *Spec) bool {
	for _, f := range spec.Functions {
		if f == "keygen" {
			return true
		}
	}
	return false
}

// stringValue returns the string an expression stands for: a string written
// in the file, or a name assigned one.
func (s *sourceScan) stringValue(from, to, depth int) (string, bool) {
	if depth > maxDepth {
		return "", false
	}
	from, to = s.trim(from, to)
	if to-from != 1 {
		return "", false
	}
	switch t := s.toks[from]; {
	case t.kind == tokString && t.constant:
		return t.text, true
	case t.kind == tokIdent:
		if a, b, ok := s.definition(from); ok {
			return s.stringValue(a, b, depth+1)
		}
	}
	return "", false
}

// siteOf returns the site an expression comes from: a site that starts the
// expression (hashlib.sha256, hashes.SHA256()), a lambda that returns one,
// or a name assigned one. An expression that chooses between values comes
// from none. It adds the tokens of the names it went through
// to via. Like the Go reader's siteOf it guesses: what follows the site in
// the expression (a method called on it) is taken for the site itself, and
// callers check that the site is of the kind they expect.
func (s *sourceScan) siteOf(from, to, depth int, via *[]int) *sourceSite {
	if depth > maxDepth {
		return nil
	}
	from, to = s.trim(from, to)
	if to <= from || s.chooses(from, to) {
		return nil
	}
	if st := s.at[from]; st != nil {
		return st
	}
	t := s.toks[from]
	if t.kind != tokIdent {
		return nil
	}
	if t.text == "lambda" && to-from > 2 && s.toks[from+1].is(":") {
		return s.siteOf(from+2, to, depth+1, via)
	}
	if to-from == 1 {
		if a, b, ok := s.definition(from); ok {
			*via = append(*via, from)
			return s.siteOf(a, b, depth+1, via)
		}
	}
	return nil
}

// chooses reports whether the expression in the tokens from..to is a choice
// between values (hashlib.sha256 if strong else hashlib.md5): it is none of
// them for certain.
func (s *sourceScan) chooses(from, to int) bool {
	key := [2]int{from, to}
	found, ok := s.choices[key]
	if !ok {
		for i := from; i < to && !found; i++ {
			if m := s.match[i]; m > i {
				i = m // what is inside brackets chooses for itself
				continue
			}
			found = s.toks[i].kind == tokIdent && s.d.choice[s.toks[i].text]
		}
		s.choices[key] = found
	}
	return found
}

// An operand is an algorithm found in an argument: a site, or a name of a
// table of the catalogue.
type operand struct {
	spec  *Spec
	props *Properties
	bits  int
	// keyBits is the length of the key in bits, when the code shows it:
	// also a length that is no key size of the Spec.
	keyBits int
}

// operand returns the algorithm in the argument of a kind, when accept
// takes its Spec. A site found is marked as an argument (see folded).
func (s *sourceScan) operand(st *sourceSite, kind string, accept func(*Spec) bool) *operand {
	from, to, ok := s.locate(st, kind)
	if !ok {
		return nil
	}
	var via []int
	if t := s.siteOf(from, to, 0, &via); t != nil && t != st && accept(t.spec) {
		s.fold(t, via)
		props := s.resolve(t)
		return &operand{spec: t.spec, props: props, bits: t.bits, keyBits: t.keyBits}
	}
	if table := st.spec.Tables[kind]; table != "" {
		if name, ok := s.stringValue(from, to, 0); ok {
			if spec := s.cat.Names[table][strings.ToLower(name)]; spec != nil && accept(spec) {
				p := fill(spec, nil)
				return &operand{spec: spec, props: &p}
			}
		}
	}
	return nil
}

// resolve fills in a site's Properties from its arguments.
func (s *sourceScan) resolve(st *sourceSite) *Properties {
	if st.resolved != nil {
		return st.resolved
	}
	if st.resolving || s.nested >= maxNesting {
		// A cycle through assignments, or calls nested too deep to follow
		// in one go: the site is resolved when scan comes to it.
		p := fill(st.spec, nil)
		return &p
	}
	st.resolving = true
	s.nested++
	defer func() { st.resolving = false; s.nested-- }()

	var v argValues
	spec := st.spec
	if from, to, ok := s.locate(st, "bits"); ok {
		if n, ok := s.intValue(from, to, 0); ok && spec.accepts(n) {
			v.bits = n
		}
	}
	if from, to, ok := s.locate(st, "keyBytes"); ok {
		if n, ok := s.byteLen(from, to, 0); ok {
			st.keyBits = 8 * n
			if spec.accepts(8 * n) {
				v.bits = 8 * n
			}
		}
	}
	isHash := func(t *Spec) bool { return t.Primitive == primitiveHash || t.Primitive == primitiveXOF }
	if o := s.operand(st, "hash", isHash); o != nil {
		v.hash = o.props
	}
	isCurve := func(t *Spec) bool { return t.Curve != "" && !strings.Contains(t.Curve, "{") }
	if o := s.operand(st, "curve", isCurve); o != nil {
		v.curve, v.curveNotices = o.spec.Curve, o.props.Notices
	}
	// A mode of operation has a mode and the primitive "block-cipher" too
	// (CBC, CTR). Only a cipher without a mode can be the block of one.
	isBlock := func(t *Spec) bool { return t.Primitive == primitiveBlockCipher && t.Mode == "" }
	block := s.operand(st, "block", isBlock)
	if block != nil {
		v.block = block.props
		v.bits = block.bits
	}
	if o := s.operand(st, "variant", func(*Spec) bool { return true }); o != nil {
		v.variant = o.props
	}
	var p Properties
	if o := s.operand(st, "mode", func(t *Spec) bool { return t.Mode != "" }); o != nil {
		if o.spec.DoubleKey && block != nil && block.keyBits > 0 {
			// The key is two keys of the block cipher: with XTS, a key of
			// 256 bits is AES-128 and one of 512 bits is AES-256. The size
			// is named when the cipher and the mode both take it.
			v.bits = 0
			if half := block.keyBits / 2; block.keyBits%2 == 0 && block.spec.accepts(half) && o.spec.accepts(half) {
				v.bits = half
			}
			halved := fill(block.spec, &argValues{bits: v.bits})
			v.block = &halved
		}
		// The mode names the result, filled with the block cipher of this
		// call: AES-256 and GCM give AES-256-GCM.
		p = fill(o.spec, &argValues{bits: v.bits, block: v.block})
		p.Functions = union(p.Functions, spec.Functions)
		p.Notices = sortNotices(append(append([]Notice(nil), p.Notices...), spec.Notices...))
		p.Status = worstStatus(p.Notices)
	} else {
		p = fill(spec, &v)
	}
	st.bits = v.bits
	st.resolved = &p
	return st.resolved
}

// fold records that the site t is an argument of another site, found through
// the variables at the tokens in via (none when t is written in the call).
func (s *sourceScan) fold(t *sourceSite, via []int) {
	t.argument = true
	for _, i := range via {
		if v, ok := s.variableAt(i); ok && !s.passed[i] {
			s.passed[i] = true
			s.passes[v]++
			t.via = append(t.via, v)
		}
	}
}

// folded reports whether a site is left out of the report because it is
// reported as part of the sites it is an argument of. The rule is the Go
// reader's (see fileScan.folded): a site held in a variable is folded only
// when every use of that variable is such an argument.
func (s *sourceScan) folded(st *sourceSite) bool {
	if !st.argument {
		return false
	}
	for _, v := range st.via {
		if s.passes[v] != s.refs[v] {
			return false
		}
	}
	return true
}
