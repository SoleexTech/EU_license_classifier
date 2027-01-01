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

package main

import (
	"path"
	"regexp"
	"strings"
)

// This file reads the reStructuredText that Sphinx documentation is written
// in, as far as the generator needs it: which module a part of a page
// documents, which names it declares and with which parameters, and the
// text of each as plain paragraphs to check quotes against.

// rstPage is one documentation file.
type rstPage struct {
	// title is the first heading of the page. A :doc: link without a text
	// of its own is shown as the title of the page it names.
	title string
	lines []string
}

// rstModule is what the pages say about one module.
type rstModule struct {
	// paragraphs is the text of the parts of the pages that document the
	// module, without the text of the names it declares.
	paragraphs []string
	decls      map[string]*rstDecl
}

// rstDecl is a name that a page declares.
type rstDecl struct {
	// kind is the directive: function, class, data, attribute, method,
	// classmethod, staticmethod or exception.
	kind string
	// top is set for a name of the module itself, not of a class.
	top bool
	// params are the parameters of the signature, when it has one.
	params     []rstParam
	paragraphs []string
}

// rstParam is one parameter of a signature.
type rstParam struct {
	name string
	// index is the position of a parameter that can be given by position,
	// and -1 for a keyword-only parameter.
	index int
	// keyword is false for a positional-only parameter.
	keyword bool
}

var (
	rstModuleLine = regexp.MustCompile(`^\s*\.\. (?:module|currentmodule)::\s*(\S+)\s*$`)
	rstDeclLine   = regexp.MustCompile(`^(\s*)\.\. (function|class|data|attribute|method|classmethod|staticmethod|exception)::\s*(\S.*)$`)
	rstDirective  = regexp.MustCompile(`^\.\. ([A-Za-z][A-Za-z0-9_-]*)::\s*(.*)$`)
	rstField      = regexp.MustCompile(`^:[A-Za-z][^:]*:(\s|$)`)
)

// underline reports whether a line underlines a heading: one punctuation
// character, three times or more.
func underline(s string) bool {
	if len(s) < 3 || !strings.ContainsAny(s[:1], "=-~^\"'`#*+.:_") {
		return false
	}
	return strings.Trim(s, s[:1]) == ""
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// contents returns the pages that the page's tables of contents list (its
// toctree directives), by their path under the URL of the documentation. An
// entry is relative to the folder of the page, name, and leaves out the
// extension.
func (p *rstPage) contents(name string) []string {
	var out []string
	indent := -1 // of the directive around the line, and -1 for none
	for _, line := range p.lines {
		entry := strings.TrimSpace(line)
		switch {
		case entry == "":
			continue
		case indent >= 0 && indentOf(line) <= indent:
			indent = -1
		}
		if entry == ".. toctree::" {
			indent = indentOf(line)
			continue
		}
		if indent < 0 || strings.HasPrefix(entry, ":") { // ":maxdepth: 2"
			continue
		}
		if i := strings.LastIndex(entry, "<"); i >= 0 && strings.HasSuffix(entry, ">") { // "Title <page>"
			entry = entry[i+1 : len(entry)-1]
		}
		if !strings.HasPrefix(entry, "/") {
			entry = path.Join(path.Dir(name), entry)
		}
		ext := path.Ext(name)
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(entry, "/"), ext)+ext)
	}
	return out
}

// newRSTPage splits a file into lines and finds its title.
func newRSTPage(text string) *rstPage {
	p := &rstPage{lines: strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")}
	for i := 0; i+1 < len(p.lines); i++ {
		line := strings.TrimSpace(p.lines[i])
		if line != "" && !underline(line) && underline(strings.TrimSpace(p.lines[i+1])) {
			p.title = line
			break
		}
	}
	return p
}

// modules adds what the page says to the modules it documents. titles gives
// the title of the pages a :doc: link can name.
func (p *rstPage) modules(into map[string]*rstModule, titles map[string]string) {
	type open struct {
		indent int
		name   string
	}
	var (
		module  string
		from    int    // the first line of the current module's part
		classes []open // the class directives around the current line
		// pending are the declarations whose text is the text of the next
		// declaration: several directives in a row share one text.
		pending []*rstDecl
	)
	get := func(name string) *rstModule {
		m := into[name]
		if m == nil {
			m = &rstModule{decls: map[string]*rstDecl{}}
			into[name] = m
		}
		return m
	}
	// declared marks the lines of a declaration and of its text. They are
	// the text of that name, not of the module: a sentence about one name
	// must not pass for a sentence about another name of the module.
	declared := make([]bool, len(p.lines))
	closeModule := func(to int) {
		if module == "" {
			return
		}
		lines := make([]string, to-from)
		for k := range lines {
			if !declared[from+k] {
				lines[k] = p.lines[from+k]
			}
		}
		m := get(module)
		m.paragraphs = append(m.paragraphs, rstParagraphs(lines, titles)...)
	}
	for i := 0; i < len(p.lines); i++ {
		line := p.lines[i]
		if m := rstModuleLine.FindStringSubmatch(line); m != nil {
			closeModule(i)
			module, from = m[1], i+1
			classes, pending = nil, nil
			get(module)
			continue
		}
		m := rstDeclLine.FindStringSubmatch(line)
		if m == nil || module == "" {
			continue
		}
		first := i
		indent, kind, signature := len(m[1]), m[2], strings.TrimSpace(m[3])
		// A signature can go on after a backslash at the end of the line.
		for strings.HasSuffix(signature, "\\") && i+1 < len(p.lines) {
			i++
			signature = strings.TrimSpace(strings.TrimSuffix(signature, "\\")) + " " + strings.TrimSpace(p.lines[i])
		}
		for len(classes) > 0 && classes[len(classes)-1].indent >= indent {
			classes = classes[:len(classes)-1]
		}
		name, params := rstSignature(signature)
		if name == "" {
			continue
		}
		d := &rstDecl{kind: kind, params: params}
		switch {
		case len(classes) > 0 && !strings.Contains(name, "."):
			name = classes[len(classes)-1].name + "." + name
		case len(classes) == 0 && !strings.Contains(name, "."):
			d.top = true
		}
		if kind == "class" {
			classes = append(classes, open{indent, name})
		}
		// The text of a declaration is what is indented under it.
		end := i + 1
		empty := true
		for ; end < len(p.lines); end++ {
			if strings.TrimSpace(p.lines[end]) == "" {
				continue
			}
			if indentOf(p.lines[end]) <= indent {
				break
			}
			empty = false
		}
		for k := first; k < end; k++ {
			declared[k] = true
		}
		mod := get(module)
		if _, dup := mod.decls[name]; !dup {
			mod.decls[name] = d
		}
		if empty && end < len(p.lines) {
			if next := rstDeclLine.FindStringSubmatch(p.lines[end]); next != nil && len(next[1]) == indent {
				pending = append(pending, d)
				continue
			}
		}
		d.paragraphs = rstParagraphs(p.lines[i+1:end], titles)
		for _, shared := range pending {
			shared.paragraphs = d.paragraphs
		}
		pending = nil
	}
	closeModule(len(p.lines))
}

// rstSignature reads the name and the parameters of a declaration such as
// "new(key, msg=None, digestmod)", "urandom(size, /)" or "CERT_NONE".
// Square brackets around optional parameters are ignored.
func rstSignature(s string) (name string, params []rstParam) {
	i := strings.IndexAny(s, "( \t")
	if i < 0 {
		return s, nil
	}
	name = s[:i]
	if s[i] != '(' {
		return name, nil
	}
	end := strings.LastIndex(s, ")")
	if end < i {
		return name, nil
	}
	inner := strings.NewReplacer("[", "", "]", "").Replace(s[i+1 : end])
	var parts []string
	depth, quote, start := 0, byte(0), 0
	for j := 0; j < len(inner); j++ {
		c := inner[j]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(' || c == '{':
			depth++
		case c == ')' || c == '}':
			depth--
		case c == ',' && depth == 0:
			parts = append(parts, inner[start:j])
			start = j + 1
		}
	}
	parts = append(parts, inner[start:])
	index := 0
	for _, part := range parts {
		part = strings.TrimSpace(part)
		switch {
		case part == "":
		case part == "/":
			// What comes before can only be given by position.
			for k := range params {
				params[k].keyword = false
			}
		case strings.HasPrefix(part, "**"):
		case strings.HasPrefix(part, "*"):
			// What comes after can only be given by keyword.
			index = -1
		default:
			if k := strings.IndexAny(part, "=: \t"); k >= 0 {
				part = part[:k]
			}
			params = append(params, rstParam{name: part, index: index, keyword: true})
			if index >= 0 {
				index++
			}
		}
	}
	return name, params
}

// rstParagraphs returns the text of some lines as paragraphs of plain text.
// A blank line, a directive, a field (":param key:") and the underline of a
// heading end a paragraph. The paragraph under a "deprecated" directive
// starts with "Deprecated since version N:", as Sphinx shows it.
func rstParagraphs(lines []string, titles map[string]string) []string {
	var (
		out          []string
		current      []string
		prefix       string
		prefixIndent int
	)
	flush := func() {
		if len(current) > 0 {
			if text := rstInline(strings.Join(current, " "), titles); text != "" {
				out = append(out, text)
			}
			current = nil
		}
	}
	for _, line := range lines {
		text := strings.TrimSpace(line)
		switch {
		case text == "":
			flush()
		case strings.HasPrefix(text, ".. "):
			flush()
			prefix = ""
			if m := rstDirective.FindStringSubmatch(text); m != nil && m[1] == "deprecated" {
				version, rest, _ := strings.Cut(m[2], " ")
				prefix, prefixIndent = "Deprecated since version "+version+":", indentOf(line)
				if rest = strings.TrimSpace(rest); rest != "" {
					current, prefix = []string{prefix, rest}, ""
				}
			}
		case underline(text):
			flush()
		default:
			if rstField.MatchString(text) {
				flush()
			}
			if prefix != "" {
				if len(current) == 0 && indentOf(line) > prefixIndent {
					current = append(current, prefix)
				}
				prefix = ""
			}
			current = append(current, text)
		}
	}
	flush()
	return out
}

var (
	rstLiteral = regexp.MustCompile("``([^`]*)``")
	rstRole    = regexp.MustCompile(":([A-Za-z][A-Za-z0-9_.+:-]*):`([^`]*)`")
	rstLink    = regexp.MustCompile("`([^`]*)`__?")
	rstStrong  = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	rstEmph    = regexp.MustCompile(`\*([^*\s][^*]*)\*`)
)

// rstInline turns inline markup into the text a reader of the page sees: a
// literal between double back quotes, a role (:role:`target`), a link
// (`text`_), **strong** and *emphasis*. A role shows its target, or the text
// given for it; "~" in front shows the last part of a dotted name.
func rstInline(s string, titles map[string]string) string {
	titled := func(c string) (string, bool) {
		if i := strings.LastIndex(c, "<"); i > 0 && strings.HasSuffix(c, ">") {
			return strings.TrimSpace(c[:i]), true
		}
		return c, false
	}
	s = rstLiteral.ReplaceAllString(s, "$1")
	s = rstRole.ReplaceAllStringFunc(s, func(match string) string {
		m := rstRole.FindStringSubmatch(match)
		role, c := m[1], m[2]
		if text, ok := titled(c); ok {
			return text
		}
		switch role {
		case "rfc":
			return "RFC " + c
		case "pep":
			return "PEP " + c
		case "doc":
			if title, ok := titles[c]; ok {
				return title
			}
			return c
		}
		c = strings.TrimPrefix(c, "!")
		if strings.HasPrefix(c, "~") {
			c = c[1:]
			if i := strings.LastIndex(c, "."); i >= 0 {
				c = c[i+1:]
			}
		}
		return c
	})
	s = rstLink.ReplaceAllStringFunc(s, func(match string) string {
		text, _ := titled(rstLink.FindStringSubmatch(match)[1])
		return text
	})
	s = rstStrong.ReplaceAllString(s, "$1")
	s = rstEmph.ReplaceAllString(s, "$1")
	return strings.Join(strings.Fields(s), " ")
}

var deprecatedSince = regexp.MustCompile(`^Deprecated since version [^ ]+: $`)

// wholeSentencesOf reports whether q is one or more whole sentences of one
// of the paragraphs. q must start where the paragraph starts, after the end
// of a sentence (". " or ".) ") or after "Deprecated since version N: ". It
// must end where the paragraph ends, or with a period that a space follows.
func wholeSentencesOf(paragraphs []string, q string) bool {
	if q == "" {
		return false
	}
	for _, p := range paragraphs {
		for from := 0; from < len(p); {
			i := strings.Index(p[from:], q)
			if i < 0 {
				break
			}
			start := from + i
			end := start + len(q)
			before := p[:start]
			starts := start == 0 || strings.HasSuffix(before, ". ") || strings.HasSuffix(before, ".) ") || deprecatedSince.MatchString(before)
			ends := end == len(p) || (strings.HasSuffix(q, ".") && p[end] == ' ')
			if starts && ends {
				return true
			}
			from = start + 1
		}
	}
	return false
}
