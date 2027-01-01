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
	"reflect"
	"sort"
	"strings"
	"testing"
)

// page is a documentation page written for these tests, in the forms the
// real pages use.
const page = `Example ciphers
===============

.. module:: example.ciphers

Text of the module.  It has two sentences.

.. warning::

    The ciphers of this page are examples. Do **not** use them.

.. function:: first([, data], *, flag=True)
.. function:: second([, data], *, flag=True)

   Both constructors share this text.

.. function:: derive(name, password, /, salt, *, rounds=1, \
                     length=None)

   Derives a key. See :rfc:` + "`2898`" + ` and :func:` + "`~example.ciphers.first`" + `.

   .. deprecated:: 3.6
      Use :func:` + "`first`" + ` instead.  It is faster.

.. class:: Box(key)

    A box. It was moved to the :doc:` + "`/other/page`" + ` module (see
    ` + "`the notes`_" + `.) It stays here for now.

    :param key: The key, ` + "``16``" + ` bytes long.

    .. classmethod:: generate_key(bit_length)

        Makes a key.

    .. attribute:: size

        The size.

.. data:: LIMIT

   A limit.

.. attribute:: Box.mode

   The mode.

.. currentmodule:: example.other

.. class:: Other

    Another class.

    .. deprecated:: 1.2

        Not used any more.
`

// contentsPage is a page with tables of contents, in the forms the real pages
// use.
const contentsPage = `Example
=======

.. toctree::
    :maxdepth: 2
    :caption: The ciphers

    ciphers
    The project <about/index>

Text between the tables.

.. toctree::

   /about/license.rst
`

func TestRSTContents(t *testing.T) {
	for name, want := range map[string][]string{
		"index.rst":       {"ciphers.rst", "about/index.rst", "about/license.rst"},
		"guide/index.rst": {"guide/ciphers.rst", "guide/about/index.rst", "about/license.rst"},
	} {
		if got := newRSTPage(contentsPage).contents(name); !reflect.DeepEqual(got, want) {
			t.Errorf("the contents of %s = %q, want %q", name, got, want)
		}
	}
	if got := newRSTPage(page).contents("ciphers.rst"); len(got) != 0 {
		t.Errorf("the contents of a page without a table = %q", got)
	}
}

func parsePage(t *testing.T) map[string]*rstModule {
	t.Helper()
	p := newRSTPage(page)
	if p.title != "Example ciphers" {
		t.Errorf("title = %q", p.title)
	}
	modules := map[string]*rstModule{}
	p.modules(modules, map[string]string{"/other/page": "Other page"})
	return modules
}

func TestRSTDeclarations(t *testing.T) {
	modules := parsePage(t)
	if len(modules) != 2 {
		t.Fatalf("got %d modules, want 2", len(modules))
	}
	m := modules["example.ciphers"]
	var top, nested []string
	for name, d := range m.decls {
		if d.top {
			top = append(top, name)
		} else {
			nested = append(nested, name)
		}
	}
	if got, want := strings.Join(sorted(top), " "), "Box LIMIT derive first second"; got != want {
		t.Errorf("names of the module = %q, want %q", got, want)
	}
	if got, want := strings.Join(sorted(nested), " "), "Box.generate_key Box.mode Box.size"; got != want {
		t.Errorf("names of classes = %q, want %q", got, want)
	}
	if modules["example.other"].decls["Other"] == nil {
		t.Errorf("example.other has no Other")
	}

	// Signatures: brackets around optional parameters, "*", "/" and a
	// continued line.
	wantParams := map[string][]rstParam{
		"first":            {{"data", 0, true}, {"flag", -1, true}},
		"derive":           {{"name", 0, false}, {"password", 1, false}, {"salt", 2, true}, {"rounds", -1, true}, {"length", -1, true}},
		"Box":              {{"key", 0, true}},
		"Box.generate_key": {{"bit_length", 0, true}},
		"LIMIT":            nil,
	}
	for name, want := range wantParams {
		if got := m.decls[name].params; !reflect.DeepEqual(got, want) {
			t.Errorf("parameters of %s = %+v, want %+v", name, got, want)
		}
	}
}

func TestRSTText(t *testing.T) {
	m := parsePage(t)["example.ciphers"]
	// Directives in a row share the text under the last one.
	for _, name := range []string{"first", "second"} {
		if got := m.decls[name].paragraphs; !reflect.DeepEqual(got, []string{"Both constructors share this text."}) {
			t.Errorf("text of %s = %q", name, got)
		}
	}
	wantDerive := []string{
		"Derives a key. See RFC 2898 and first.",
		"Deprecated since version 3.6: Use first instead. It is faster.",
	}
	if got := m.decls["derive"].paragraphs; !reflect.DeepEqual(got, wantDerive) {
		t.Errorf("text of derive = %q, want %q", got, wantDerive)
	}
	box := m.decls["Box"].paragraphs
	if len(box) == 0 || box[0] != "A box. It was moved to the Other page module (see the notes.) It stays here for now." {
		t.Errorf("text of Box = %q", box)
	}
	other := parsePage(t)["example.other"].decls["Other"].paragraphs
	if want := []string{"Another class.", "Deprecated since version 1.2: Not used any more."}; !reflect.DeepEqual(other, want) {
		t.Errorf("text of Other = %q, want %q", other, want)
	}

	// A quote is one or more whole sentences.
	quotes := []struct {
		paragraphs []string
		quote      string
		want       bool
	}{
		{m.paragraphs, "Text of the module. It has two sentences.", true},
		{m.paragraphs, "It has two sentences.", true},
		{m.paragraphs, "Text of the module.", true},
		{m.paragraphs, "It has two", false},
		{m.paragraphs, "has two sentences.", false},
		{m.paragraphs, "Do not use them.", true},
		{m.paragraphs, "Both constructors share this text.", false}, // the text of a name is not text of its module
		{m.paragraphs, "A limit.", false},
		{box, "It stays here for now.", true},    // after ".) "
		{wantDerive, "Use first instead.", true}, // after "Deprecated since version N: "
		{wantDerive, "Deprecated since version 3.6: Use first instead.", true},
		{wantDerive, "first instead.", false},
		{wantDerive, "", false},
	}
	for _, q := range quotes {
		if got := wholeSentencesOf(q.paragraphs, q.quote); got != q.want {
			t.Errorf("wholeSentencesOf(%q) = %v, want %v", q.quote, got, q.want)
		}
	}
}

func sorted(s []string) []string {
	out := append([]string(nil), s...)
	sort.Strings(out)
	return out
}
