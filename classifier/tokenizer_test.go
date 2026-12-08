// Copyright 2020 Google Inc.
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

package classifier

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestCleanupToken(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{{
		input:  "cleanup!",
		output: "cleanup",
	},
		{
			input:  "12345",
			output: "12345",
		},
		{
			input:  "r1@zx42-",
			output: "rzx",
		},
		{
			input:  "12345,",
			output: "12345",
		},
		{
			input:  "12345-6789",
			output: "12345-6789",
		},
		{
			input:  "1(a)",
			output: "1",
		},
		{
			input:  "1.2.3",
			output: "1.2.3",
		},
	}
	for _, test := range tests {
		if got := cleanupToken(0, test.input, true); got != test.output {
			t.Errorf("%q: got %q want %q", test.input, got, test.output)
		}
	}
}

func TestTokenize(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		output *indexedDocument
	}{
		{name: "hyphenization recovery",
			input: `basket-
ball`,
			output: &indexedDocument{
				Tokens: []indexedToken{
					{
						ID:   1,
						Line: 1,
					},
				},
				Norm: "basketball",
			},
		},
		{
			name: "basic scenario",
			input: `The AWESOME Project LICENSE

Modifi-
cations prohibited

Copyright 1996-2002, 2006 by A. Developer

Introduction

The AWESOME Project`,
			output: &indexedDocument{
				Tokens: []indexedToken{
					{
						ID:   1,
						Line: 1,
					},
					{
						ID:   2,
						Line: 1,
					},
					{
						ID:   3,
						Line: 1,
					},
					{
						ID:   4,
						Line: 1,
					},
					{
						ID:   5,
						Line: 3,
					},
					{
						ID:   6,
						Line: 4,
					},
					{
						ID:   7,
						Line: 8,
					},
					{
						ID:   1,
						Line: 10,
					},
					{
						ID:   2,
						Line: 10,
					},
					{
						ID:   3,
						Line: 10,
					},
				},
				Matches: Matches{&Match{Name: "Copyright", Confidence: 1.0, MatchType: "Copyright", StartLine: 6, EndLine: 6}},
				Norm:    "the awesome project license modifications prohibited introduction the awesome project",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			d, err := tokenizeStream(bytes.NewReader([]byte(test.input)), true, newDictionary(), true)
			if err != nil {
				t.Errorf("%s failed: got unexpected error %v", test.name, err)
			}
			if diff := cmp.Diff(d, test.output, cmpopts.IgnoreUnexported(indexedDocument{})); diff != "" {
				t.Errorf("%s failed:\nDiff(+got,-want): %s", test.name, diff)
			}
		})
	}
}

type mockReader struct {
	t        *testing.T
	schedule []int
	cur      int
}

func (m *mockReader) Read(buf []byte) (int, error) {
	if m.cur > len(m.schedule) {
		m.t.Fatal("Unexpected read on mock")
	}

	if m.cur == len(m.schedule) {
		return 0, io.EOF
	}

	if len(buf) != m.schedule[m.cur] {
		m.t.Fatalf("step %d: got %d, want %d", m.cur, len(buf), m.schedule[m.cur])
	}
	m.cur++

	for i := range buf {
		buf[i] = 'a'
	}

	return len(buf), nil
}

func TestTokenizerBuffering(t *testing.T) {
	dict := newDictionary()
	mr := mockReader{
		t:        t,
		schedule: []int{1024, 1020, 1020},
	}
	d, err := tokenizeStream(&mr, true, dict, true)
	if err != nil {
		t.Errorf("Read returned unexpected error: %v", err)
	}

	// Do a basic test to make sure the data returned is sound
	if len(d.Tokens) != 1 {
		t.Errorf("Got %d tokens, expected 1", len(d.Tokens))
	}

	if len(d.Norm) != 3064 {
		t.Errorf("Got %d bytes, expected 3064", len(d.Norm))
	}
}

func TestTokenizer(t *testing.T) {
	// This test focuses primarily on the textual content extracted and does not look
	// at the other parts of the document.
	tests := []struct {
		name   string
		input  string
		output string
	}{
		{
			name:   "Basic Tokens",
			input:  "Here are some words. ",
			output: "here are some words",
		},
		{
			name:   "skips bullet headers",
			input:  "* item the first\n· item the second",
			output: "item the first item the second",
		},
		{
			name:   "preserves version numbers but not header numbers",
			input:  "sample rules\n1. Python 2.7.8 is a version of the language.",
			output: "sample rules python 2.7.8 is a version of the language",
		},
		{
			name:   "preserves version numbers across line breaks",
			input:  "Python version\n2.7.8 is a version of the language.",
			output: "python version 2.7.8 is a version of the language",
		},
		{
			name:   "preserves punctuation",
			input:  "Bill, Larry, and Sergey agree precision is critical!",
			output: "bill larry and sergey agree precision is critical",
		},
		{
			name:   "ignores comment characters and bullet formatting",
			input:  "/* * item the first",
			output: "item the first",
		},
		{
			name:   "produces blank line as needed",
			input:  "/* *",
			output: "",
		},
		{
			name:   "clobbers header looking thing as appropriate",
			input:  " iv. this is a test",
			output: "this is a test",
		},
		{
			name:   "clobbers header looking thing as appropriate even in comment",
			input:  "/* 1.2.3. this is a test",
			output: "this is a test",
		},
		{
			name:   "preserve version number (not a header, but header-looking) not at beginning of sentence",
			input:  "This is version 1.1.",
			output: "this is version 1.1",
		},
		{
			name:   "copyright inside a comment",
			input:  " /* Copyright (c) 1998-2008 The OpenSSL Project. All rights reserved",
			output: "",
		},
		{
			name: "FTL copyright text",
			input: `The FreeType Project LICENSE

2006-Jan-27
2006-01-27

Copyright 1996-2002, 2006 by David Turner, Robert Wilhelm, and Werner Lemberg

Introduction

The FreeType Project`,
			output: "the freetype project license introduction the freetype project",
		},
		{
			name: "Separated text",
			input: `distribution and modifi‐
				       cation follow.`,
			output: "distribution and modification follow",
		},
		{
			name:   "preserve internal references, even on line break",
			input:  "(ii) should be preserved as (ii) is preserved",
			output: "ii should be preserved as ii is preserved",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dict := newDictionary()
			d, err := tokenizeStream(bytes.NewReader([]byte(test.input)), true, dict, true)
			if err != nil {
				t.Errorf("%s failed: got unexpected error %v", test.name, err)
			}
			var b strings.Builder
			for _, tok := range d.Tokens {
				b.WriteString(dict.getWord(tok.ID))
				b.WriteString(" ")
			}
			actual := strings.TrimSpace(b.String())
			if actual != test.output {
				t.Errorf("Tokenize(%q): got %q want %q", test.name, actual, test.output)
			}
		})
	}
}

func TestTokenizeWindows1252(t *testing.T) {
	// "Logiciel modifié à l’usage de « tous »" in UTF-8 and in Windows-1252:
	// both must give the same tokens.
	utf := "Logiciel modifié à l’usage de « tous »\n"
	cp := []byte("Logiciel modifi\xe9 \xe0 l\x92usage de \xab tous \xbb\n")

	tokens := func(b []byte) string {
		d, err := tokenizeStream(bytes.NewReader(b), true, newDictionary(), true)
		if err != nil {
			t.Fatal(err)
		}
		return d.normalized()
	}
	if got, want := tokens(cp), tokens([]byte(utf)); got != want {
		t.Errorf("Windows-1252 input tokenized as %q, want %q", got, want)
	}

	for _, tc := range []struct {
		in   []byte
		want rune
		n    int
	}{
		{[]byte("\xc3\xa9"), 'é', 2}, // valid UTF-8 is unchanged
		{[]byte("\xe9x"), 'é', 1},    // Latin-1 e acute
		{[]byte("\x92"), '’', 1},     // Windows-1252 right quote
		{[]byte("\x81"), utf8.RuneError, 1},
	} {
		if r, n := decodeRune(tc.in); r != tc.want || n != tc.n {
			t.Errorf("decodeRune(%q) = %q, %d; want %q, %d", tc.in, r, n, tc.want, tc.n)
		}
	}
}

// TestCopyrightNotices checks which lines are taken for copyright notices:
// removed from the text and reported as a Copyright match. Lines of license
// text must never be, or the corpus and the input would lose words.
func TestCopyrightNotices(t *testing.T) {
	for _, tc := range []struct {
		line   string
		notice bool
	}{
		// Upstream forms, with a year.
		{"// Copyright 2024 Example Ltd", true},
		{" * Copyright (c) 2019-2024 Example Ltd", true},
		{"# Copyright 2019-2024, Example Ltd", true},
		// Without a year, or with the year elsewhere.
		{"// Copyright (c) Meta Platforms, Inc. and affiliates.", true},
		{"/* Copyright (C) The Apache Software Foundation */", true},
		{"Copyright © 2018 MongoDB, Inc.", true},
		{" * Copyright (C)2004 USAGI/WIDE Project", true},
		{" * (C) Copyright IBM Corp. 2012", true},
		{"// (c) 2024 Example Ltd", true},
		{"# © 2024 Example GmbH", true},
		{"# ©2006-2017 Example GmbH", true},
		{"# © Example GmbH", true},
		{"// Copyright The Kubernetes Authors.", true},
		{"// Copyright the original author or authors.", true},
		{"// Copyright Contributors to the OpenTelemetry project", true},
		{"// SPDX-FileCopyrightText: 2024 Example Ltd", true},
		{"# SPDX-FileCopyrightText: Copyright (c) Example Ltd", true},
		// License text that starts with "Copyright" or a (c) list marker.
		{`"Copyright Holder" means the individual(s) or organization(s)`, false},
		{"Copyright Holder that are necessarily infringed by the Package.", false},
		{"## Copyright License", false},
		{"   (c) copyright notices must be kept intact", false},
		{"(c) The licensee shall keep this notice.", false},
		{"EUPL © the European Union 2007, 2016", false},
		{"are Copyright (C) _____ . All Rights Reserved.", false},
		// Placeholders in license texts and their appendices.
		{"Copyright (C) <year>  <name of author>", false},
		{"Copyright (c) [year] [fullname]", false},
		{"Copyright (c) [xxxx]-[xxxx] [Owner Organization]", false},
		{"Copyright (C) YEAR YOUR NAME.", false},
		{"Copyright (C) [$date-of-software] World Wide Web Consortium", false},
		{`"Copyright (C) 20[jj] [Name des Rechtsinhabers].`, false},
		{"Copyright (c) (CopyrightHoldersName) (From 4-digit-year)-(To 4-digit-year)", false},
		// Without a marker, a name cannot be told from license text.
		{"// Copyright Elasticsearch B.V. and/or licensed to Elasticsearch B.V.", false},
	} {
		doc, err := tokenizeStream(strings.NewReader(tc.line+"\nint x;\n"), true, newDictionary(), true)
		if err != nil {
			t.Fatal(err)
		}
		got := len(doc.Matches) == 1
		t.Logf("%-75q notice: %v", tc.line, got)
		if got != tc.notice {
			t.Errorf("%q: notice %v, want %v", tc.line, got, tc.notice)
		}
	}

	// A leading © is kept as a word for the patterns above, but it must not
	// change the tokens: "© 2024" and "2024" give the same document.
	a, _ := tokenizeStream(strings.NewReader("Licensed © 2024 under the terms"), true, newDictionary(), true)
	b, _ := tokenizeStream(strings.NewReader("Licensed 2024 under the terms"), true, newDictionary(), true)
	if diff := cmp.Diff(b.Tokens, a.Tokens); diff != "" {
		t.Errorf("a leading © changed the tokens (-want +got):\n%s", diff)
	}
}

// TestTextAfterNotice checks that a copyright line that goes on with license
// text after "All rights reserved." is still reported as a notice, and that
// the license text stays in the document: the SPDX texts, written one
// paragraph per line, start the grant of BSD-3-Clause-LBNL on its notice line.
func TestTextAfterNotice(t *testing.T) {
	for _, tc := range []struct {
		line string
		text string // the words kept as text
	}{
		{"Copyright (c) 2003, The Regents of the University of California. All rights reserved. Redistribution and use in source and binary forms are permitted.",
			"redistribution and use in source and binary forms are permitted"},
		{"// Copyright 2009 The Go Authors. All rights reserved. Use of this source code is governed by a BSD-style license",
			"use of this source code is governed by a bsdstyle license"},
		{"Copyright 1999-2003 The OpenLDAP Foundation, Redwood City, California, USA. All Rights Reserved. Permission to copy and distribute verbatim copies of this document is granted.",
			"permission to copy and distribute verbatim copies of this document is granted"},
		// Too few words after the notice to be license text.
		{"Copyright (c) 2020 Example Ltd. All rights reserved. Confidential.", ""},
		{"Copyright (c) 2020 Example Ltd. All rights reserved.", ""},
		// No "All rights reserved": the whole line is the notice, as before.
		{"Copyright (c) 2020 Example Ltd. Licensed under the terms of the MIT license.", ""},
	} {
		dict := newDictionary()
		doc, err := tokenizeStream(strings.NewReader(tc.line), true, dict, true)
		if err != nil {
			t.Fatal(err)
		}
		var words []string
		for _, tok := range doc.Tokens {
			words = append(words, dict.getWord(tok.ID))
		}
		if got := strings.Join(words, " "); got != tc.text {
			t.Errorf("%q: kept %q, want %q", tc.line, got, tc.text)
		}
		// Normalize, which does not lower the case, keeps the same words.
		c := NewClassifier(defaultThreshold)
		if got := strings.ToLower(string(c.Normalize([]byte(tc.line)))); got != tc.text {
			t.Errorf("%q: Normalize kept %q, want %q", tc.line, got, tc.text)
		}
		if len(doc.Matches) != 1 || doc.Matches[0].MatchType != "Copyright" {
			t.Errorf("%q: matches %v, want one Copyright match", tc.line, doc.Matches)
		}
	}
}

// TestTokenizeEndOfInput checks that the last word of a text does not depend
// on what the text holds further up. The tokenizer reads in blocks of 1024
// bytes and keeps the buffer between blocks, so after the last, short block
// the buffer still holds bytes of the block before. A text that ends in the
// middle of a UTF-8 character, such as a Windows-1252 text that ends in an
// accented letter, must not borrow those bytes to complete the character.
func TestTokenizeEndOfInput(t *testing.T) {
	lastWord := func(in []byte) string {
		c := NewClassifier(defaultThreshold)
		words := strings.Fields(string(c.Normalize(in)))
		return words[len(words)-1]
	}
	// "é" in UTF-8 (0xC3 0xA9) at offsets 13 and 14 of the first block.
	text := append([]byte("abcdefghijkl "), 0xC3, 0xA9, ' ')
	for len(text) < 1024 {
		text = append(text, "word "[len(text)%5])
	}
	// The second block has 10 bytes, after the 4 bytes the tokenizer keeps
	// from the first. Its last byte is 0xC3 alone: "Ã" in Windows-1252, and
	// the first byte of "é" in UTF-8. The byte after it in the buffer is the
	// 0xA9 of the first block.
	tail := append([]byte(" word caf"), 0xC3)
	text = append(text, tail...)

	const want = "cafã"
	if got := lastWord(tail); got != want {
		t.Fatalf("last word of the tail alone = %q, want %q", got, want)
	}
	if got := lastWord(text); got != want {
		t.Errorf("last word of the whole text = %q, want %q: the tokenizer read past the end of the text", got, want)
	}
}
