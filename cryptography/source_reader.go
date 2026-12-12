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
	// bind reads the import statements and records what each imported name
	// is, with sourceScan.bind. It marks their tokens in imported (an
	// import is not a use) and lists in bound the tokens of the names they
	// bind.
	bind func(s *sourceScan)
	// locals records the scope of each token (sourceScan.scope, outer and
	// classes), the variables assigned once (defs), the variables whose
	// value can change (changed), the tokens that bind a name (binding) and
	// their variables (rebound, names), and how often each variable is
	// read (refs).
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
		prefixes: map[string]bool{},
		names:    map[variable]binding{},
		bound:    map[int]binding{},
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
	if s.ambiguous {
		issues = append(issues, SourceIssue{"CRYPTO_AMBIGUOUS_SYMBOL", 0, "conflicting imports in one scope"})
	}
	field := false
	for i, t := range s.toks {
		if t.unterminated || (t.kind == tokPunct && len(t.text) == 1 && strings.Contains("()[]{}", t.text) && s.match[i] < 0) {
			return nil, []SourceIssue{{"SOURCE_PARSE_ERROR", t.line, "unclosed string or mismatched bracket; file excluded"}}
		}
		if t.replacement && !field {
			field = true
			issues = append(issues, SourceIssue{"SOURCE_UNSUPPORTED_EXPRESSION", t.line, "formatted string expressions are outside the reader's coverage"})
		}
	}
	return found, issues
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

	ambiguous bool
	names     map[variable]binding
	// imported marks the tokens of the import statements, and bound lists
	// the tokens of the names they bind.
	imported []bool
	bound    map[int]binding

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
	// stars lists, for each scope, the imports of every name of a module
	// (from m import *): one can bind any name again.
	defs    map[variable][2]int
	changed map[variable]bool
	shared  map[string]bool
	stars   map[int][]int
	refs    map[variable]int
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
	for name := range s.cat.Modules {
		for i := 0; i <= len(name); i++ {
			if i == len(name) || name[i] == '.' {
				s.prefixes[name[:i]] = true
			}
		}
	}
	s.brackets()
	s.d.bind(s)
	if len(s.bound) == 0 {
		return nil // nothing below can match
	}
	s.d.locals(s)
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
			s.findings = append(s.findings, Finding{
				Properties: *st.resolved,
				Occurrence: Occurrence{Path: s.path, Line: t.line, Column: t.column, Symbol: st.module + "." + st.name, Language: s.d.id},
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
// ends them with a tokNewline.
func (s *sourceScan) statements() [][2]int {
	var out [][2]int
	from := 0
	for i, t := range s.toks {
		if t.kind == tokNewline {
			if i > from {
				out = append(out, [2]int{from, i})
			}
			from = i + 1
		}
	}
	if from < len(s.toks) {
		out = append(out, [2]int{from, len(s.toks)})
	}
	return out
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
		s.sites = append(s.sites, st)
		s.at[i] = st
	}
}

// importAt stops at the nearest import, even one outside the catalogue.
func (s *sourceScan) importAt(i int) (binding, bool) {
	name := s.toks[i].text
	for scope := s.scope[i]; ; scope = s.outer[scope] {
		if scope != s.scope[i] && s.classes[scope] {
			continue
		}
		v := variable{scope, name}
		if b, ok := s.names[v]; ok {
			return b, b.module != ""
		}
		if scope == 0 || (!s.classes[scope] && s.rebound[v] && !s.shared[name]) {
			return binding{}, false
		}
	}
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
// or a name assigned one. It adds the tokens of the names it went through
// to via. Like the Go reader's siteOf it guesses: what follows the site in
// the expression (a method called on it) is taken for the site itself, and
// callers check that the site is of the kind they expect.
func (s *sourceScan) siteOf(from, to, depth int, via *[]int) *sourceSite {
	if depth > maxDepth {
		return nil
	}
	from, to = s.trim(from, to)
	if to <= from {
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

// An operand is an algorithm found in an argument: a site, or a name of a
// table of the catalogue.
type operand struct {
	spec  *Spec
	props *Properties
	bits  int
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
		return &operand{spec: t.spec, props: s.resolve(t), bits: t.bits}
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
	if st.resolving { // a cycle through assignments
		p := fill(st.spec, nil)
		return &p
	}
	st.resolving = true
	defer func() { st.resolving = false }()

	var v argValues
	spec := st.spec
	allowed := func(bits int) bool {
		if bits <= 0 {
			return false
		}
		if len(spec.Bits) == 0 {
			return true
		}
		for _, b := range spec.Bits {
			if b == bits {
				return true
			}
		}
		return false
	}
	if from, to, ok := s.locate(st, "bits"); ok {
		if n, ok := s.intValue(from, to, 0); ok && allowed(n) {
			v.bits = n
		}
	}
	if from, to, ok := s.locate(st, "keyBytes"); ok {
		if n, ok := s.byteLen(from, to, 0); ok && allowed(8*n) {
			v.bits = 8 * n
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
	if o := s.operand(st, "block", isBlock); o != nil {
		v.block = o.props
		v.bits = o.bits
	}
	if o := s.operand(st, "variant", func(*Spec) bool { return true }); o != nil {
		v.variant = o.props
	}
	var p Properties
	if o := s.operand(st, "mode", func(t *Spec) bool { return t.Mode != "" }); o != nil {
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
