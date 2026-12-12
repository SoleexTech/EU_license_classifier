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

package backend

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/corpus"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
)

// The backend writes two lines to the log for every file. The tests keep
// them out of the test output; captureLog reads them where a test checks
// them.
func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// captureLog collects what is written to the log until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(io.Discard) })
	return &buf
}

var (
	loadOnce sync.Once
	loaded   *classifier.Classifier
	loadErr  error
)

// newBackend returns a backend with the default options. Loading the corpus
// takes a second, so the tests share one classifier; each backend has its
// own results.
func newBackend(t *testing.T) *ClassifierBackend {
	t.Helper()
	loadOnce.Do(func() { loaded, loadErr = corpus.DefaultClassifier() })
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	return &ClassifierBackend{classifier: loaded, maxSize: DefaultMaxSize}
}

// tagKey is the name of an SPDX license tag. It is built here so that
// scanning this repository does not report this file as tagged.
const tagKey = "SPDX-License-" + "Identifier"

// mitText returns the MIT license text from the corpus.
func mitText(t *testing.T) string {
	t.Helper()
	b, err := corpus.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// writeFile writes a file in a new directory and returns its path.
func writeFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// describe returns one line for each match, sorted, without the text.
func describe(matches results.Matches) []string {
	var lines []string
	for _, m := range matches {
		lines = append(lines, fmt.Sprintf("%s %s:%s (%s, %s, %v, %d-%d) %v",
			filepath.Base(m.Filename), m.MatchType, m.Name, m.Type, m.Variant, m.Confidence, m.StartLine, m.EndLine, m.Problems))
	}
	sort.Strings(lines)
	return lines
}

// find returns the match of the given type and name.
func find(t *testing.T, matches results.Matches, matchType, name string) *results.Match {
	t.Helper()
	for _, m := range matches {
		if m.MatchType == matchType && m.Name == name {
			return m
		}
	}
	t.Fatalf("no %s match named %q in:\n%s", matchType, name, strings.Join(describe(matches), "\n"))
	return nil
}

// TestClassifyManyRuns runs many short scans with one task each. A scan
// used to close its task channel while the last task could still send on
// it; one run in some ten thousand then ended in a panic. The classifier has
// no corpus here, so that a run takes microseconds.
func TestClassifyManyRuns(t *testing.T) {
	b := &ClassifierBackend{classifier: classifier.NewClassifier(.8)}
	files := []string{writeFile(t, "one.txt", []byte("x"))}
	runs := 50000
	if testing.Short() {
		runs = 5000
	}
	for i := 0; i < runs; i++ {
		if errs := b.ClassifyLicenses(1, files, true); errs != nil {
			t.Fatalf("run %d: %v", i, errs)
		}
	}
	if got := b.GetResults(); len(got) != 0 {
		t.Errorf("matches in a file of one letter: %v", describe(got))
	}
}

// TestClassifyConcurrently checks that eight tasks find what one task
// finds. Run with -race, it also checks that tasks share nothing they write
// to.
func TestClassifyConcurrently(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "corpus", "Header", "*", "*.txt"))
	if err != nil || len(files) < 50 {
		t.Fatalf("%d corpus headers found (%v), want 50 or more", len(files), err)
	}
	one, eight := newBackend(t), newBackend(t)
	if errs := one.ClassifyLicenses(1, files, true); errs != nil {
		t.Fatal(errs)
	}
	stop := make(chan struct{})
	var reader sync.WaitGroup
	reader.Add(1)
	go func() {
		// Reading and sorting the results is safe while tasks add to them.
		defer reader.Done()
		for {
			select {
			case <-stop:
				return
			default:
				sort.Sort(eight.GetResults())
			}
		}
	}()
	errs := eight.ClassifyLicenses(8, files, true)
	close(stop)
	reader.Wait()
	if errs != nil {
		t.Fatal(errs)
	}
	want, got := describe(one.GetResults()), describe(eight.GetResults())
	if len(want) < len(files) {
		t.Errorf("%d matches in %d headers, want one or more in each", len(want), len(files))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("eight tasks found\n%s\none task found\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestContext checks what a scan returns when its context is done: at once,
// with the context's error last, and with results that are safe to read
// while the files that were started go on.
func TestContext(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for i := 0; i < 50; i++ {
		path := filepath.Join(dir, fmt.Sprintf("LICENSE.%d", i))
		if err := os.WriteFile(path, []byte(mitText(t)), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}

	b := newBackend(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	errs := b.ClassifyLicensesWithContext(ctx, 4, files, false)
	if len(errs) == 0 || !errors.Is(errs[len(errs)-1], context.Canceled) {
		t.Errorf("errors with a cancelled context: %v; want context.Canceled last", errs)
	}
	// Files that were started before the call returned may still be running.
	for i := 0; i < 100; i++ {
		sort.Sort(b.GetResults())
	}
	if n := len(b.GetResults()); n >= len(files) {
		t.Errorf("%d matches with a cancelled context, want fewer than the %d files", n, len(files))
	}

	b = newBackend(t)
	ctx, cancel = context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	if errs := b.ClassifyLicensesWithContext(ctx, 4, files, false); errs != nil {
		t.Errorf("errors with time left: %v", errs)
	}
	if n := len(b.GetResults()); n != len(files) {
		t.Errorf("%d matches in %d MIT files, want one in each:\n%s", n, len(files), strings.Join(describe(b.GetResults()), "\n"))
	}
}

// TestNumTasks checks that a number of tasks below 1 is an error. Zero used
// to wait for ever, and a negative number ended in a panic.
func TestNumTasks(t *testing.T) {
	file := writeFile(t, "LICENSE", []byte(mitText(t)))
	for _, n := range []int{0, -1} {
		b := newBackend(t)
		done := make(chan []error, 1)
		go func() { done <- b.ClassifyLicenses(n, []string{file}, false) }()
		select {
		case errs := <-done:
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "at least 1") {
				t.Errorf("%d tasks: errors %v, want one that says the number must be at least 1", n, errs)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("%d tasks: no answer after 30 seconds", n)
		}
		if got := b.GetResults(); len(got) != 0 {
			t.Errorf("%d tasks: matches %v, want none", n, describe(got))
		}
	}
}

// TestLongLine checks a file with a line of 5 MiB, as in a minified
// script: the tags before and after the line are read and the license text
// is matched. The tag scanner used to stop at a line over 4 MiB with an
// error, and the file then got no text matching at all.
func TestLongLine(t *testing.T) {
	content := "// " + tagKey + ": MIT\n" +
		strings.Repeat("var a=1;", 5<<20/8) + "\n" +
		"// " + tagKey + ": Apache-2.0\n" +
		mitText(t)
	file := writeFile(t, "bundle.min.js", []byte(content))
	b := newBackend(t)
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	got := b.GetResults()
	if m := find(t, got, "Tag", "MIT"); m.StartLine != 1 {
		t.Errorf("first tag on line %d, want 1", m.StartLine)
	}
	if m := find(t, got, "Tag", "Apache-2.0"); m.StartLine != 3 {
		t.Errorf("second tag on line %d, want 3", m.StartLine)
	}
	if m := find(t, got, "License", "MIT"); m.StartLine != 4 || m.Type != "permissive" {
		t.Errorf("MIT text: start line %d, type %q; want 4 and permissive", m.StartLine, m.Type)
	}
}

// TestTagProblem checks that a tag that cannot be parsed is reported with
// its problem and does not stop the text matching.
func TestTagProblem(t *testing.T) {
	content := "// " + tagKey + ": MIT AND (\n" +
		"// " + tagKey + ": " + strings.Repeat("MIT AND ", 2000) + "MIT\n" +
		mitText(t)
	file := writeFile(t, "LICENSE", []byte(content))
	b := newBackend(t)
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	got := b.GetResults()
	tags := 0
	for _, m := range got {
		if m.MatchType != "Tag" {
			continue
		}
		tags++
		if len(m.Problems) == 0 || m.Type != "unknown" {
			t.Errorf("tag on line %d: problems %q, type %q; want a problem and type unknown", m.StartLine, m.Problems, m.Type)
		}
		if len(m.Name) > 5000 {
			t.Errorf("tag on line %d has a name of %d bytes, want it cut", m.StartLine, len(m.Name))
		}
	}
	if tags != 2 {
		t.Errorf("%d tags, want 2:\n%s", tags, strings.Join(describe(got), "\n"))
	}
	if m := find(t, got, "License", "MIT"); m.StartLine != 3 {
		t.Errorf("MIT text starts on line %d, want 3", m.StartLine)
	}
}

// encodeUTF16 returns text as UTF-16 with a byte order mark.
func encodeUTF16(text string, order binary.ByteOrder) []byte {
	units := append([]uint16{0xFEFF}, utf16.Encode([]rune(text))...)
	out := make([]byte, 2*len(units))
	for i, u := range units {
		order.PutUint16(out[2*i:], u)
	}
	return out
}

// TestUTF16 checks that a license in UTF-16 with a byte order mark is
// matched like the same text in UTF-8. Every second byte of such a file is
// NUL, so it used to be skipped as binary.
func TestUTF16(t *testing.T) {
	// The text is longer than what the binary test reads, has a character
	// outside the Basic Multilingual Plane, and Windows line ends.
	text := "Copyright 2026 Example \U0001F600 Org\n\n" + mitText(t) + strings.Repeat("\nNothing to see on this line.", 800) + "\n"
	text = strings.ReplaceAll(text, "\n", "\r\n")
	if len(text) < 2*binarySniffLen {
		t.Fatalf("the text has %d bytes, want more than %d", len(text), 2*binarySniffLen)
	}
	plain := newBackend(t)
	if errs := plain.ClassifyLicenses(1, []string{writeFile(t, "LICENSE.txt", []byte(text))}, false); errs != nil {
		t.Fatal(errs)
	}
	want := describe(plain.GetResults())
	find(t, plain.GetResults(), "License", "MIT")
	find(t, plain.GetResults(), "Copyright", "Copyright")

	for name, order := range map[string]binary.ByteOrder{"little endian": binary.LittleEndian, "big endian": binary.BigEndian} {
		b := newBackend(t)
		b.SetIncludeText(true)
		if errs := b.ClassifyLicenses(1, []string{writeFile(t, "LICENSE.txt", encodeUTF16(text, order))}, false); errs != nil {
			t.Fatal(errs)
		}
		if got := describe(b.GetResults()); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("UTF-16 %s:\n%s\nwant, as for UTF-8:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			continue
		}
		if m := find(t, b.GetResults(), "Copyright", "Copyright"); m.Text != "Copyright 2026 Example \U0001F600 Org\n" {
			t.Errorf("UTF-16 %s: text of the copyright match is %q, want the line in UTF-8", name, m.Text)
		}
	}

	// Without a byte order mark the file is still binary, and so is a binary
	// file that happens to start with the two bytes of the mark.
	logged := captureLog(t)
	noMark := writeFile(t, "no-mark.txt", encodeUTF16(text, binary.LittleEndian)[2:])
	notText := writeFile(t, "data.bin", append([]byte{0xFF, 0xFE, 0, 0, 0xA9, 0}, []byte("2019 Example Org")...))
	lone := writeFile(t, "lone.bin", append([]byte{0xFF, 0xFE, 0x00, 0xD8, 'a', 0, 0, 0}, []byte("\n\xa92019 Example Org\n")...))
	b := newBackend(t)
	if errs := b.ClassifyLicenses(1, []string{noMark, notText, lone}, false); errs != nil {
		t.Fatal(errs)
	}
	if got := b.GetResults(); len(got) != 0 {
		t.Errorf("matches in binary files: %v", describe(got))
	}
	for _, f := range []string{noMark, notText, lone} {
		if !strings.Contains(logged.String(), "Skipping binary file: "+f+"\n") {
			t.Errorf("no log line for the skipped %s; log:\n%s", filepath.Base(f), logged)
		}
	}
	// With binary files on, such a file is read as the bytes it is.
	b = newBackend(t)
	b.SetBinaryFiles(true)
	if errs := b.ClassifyLicenses(1, []string{lone}, false); errs != nil {
		t.Fatal(errs)
	}
	find(t, b.GetResults(), "Copyright", "Copyright")
}

// TestUTF16Order checks the test for UTF-16 on the first bytes of a file.
func TestUTF16Order(t *testing.T) {
	// The first half of a pair is the last thing in the bytes looked at.
	text := strings.Repeat("a", binarySniffLen/2-2) + "\U0001F600 end"
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		encoded := encodeUTF16(text, order)
		got, ok := utf16Order(encoded[:binarySniffLen])
		if !ok || got != order {
			t.Errorf("%v: utf16Order = %v, %v; want the order and true", order, got, ok)
		}
		if decoded := string(decodeUTF16(encoded[2:], order)); decoded != text {
			t.Errorf("%v: decoded text ends in %q, want %q", order, decoded[len(decoded)-12:], text[len(text)-12:])
		}
	}
	for name, head := range map[string][]byte{
		"empty":                    {},
		"UTF-8":                    []byte("MIT License"),
		"UTF-8 byte order mark":    {0xEF, 0xBB, 0xBF, 'M', 'I', 'T'},
		"UTF-32 byte order mark":   {0xFF, 0xFE, 0, 0, 'M', 0, 0, 0},
		"NUL character":            {0xFF, 0xFE, 'M', 0, 0, 0, 'T', 0},
		"second half with no pair": {0xFF, 0xFE, 'M', 0, 0x00, 0xDC, 'T', 0},
		"first half with no pair":  {0xFE, 0xFF, 0xD8, 0x00, 0, 'M', 0, 'T'},
	} {
		if order, ok := utf16Order(head); ok {
			t.Errorf("%s: utf16Order = %v, true; want false", name, order)
		}
	}
	for name, head := range map[string][]byte{
		"mark only":        {0xFF, 0xFE},
		"odd last byte":    {0xFF, 0xFE, 'M', 0, 'I'},
		"big endian, pair": {0xFE, 0xFF, 0xD8, 0x3D, 0xDE, 0x00},
	} {
		if _, ok := utf16Order(head); !ok {
			t.Errorf("%s: utf16Order = false, want true", name)
		}
	}
	if got := string(decodeUTF16([]byte{'M', 0, 0x00, 0xD8, 'T', 0, 'x'}, binary.LittleEndian)); got != "M\uFFFDT" {
		t.Errorf("a first half with no pair and an odd last byte decode to %q, want %q", got, "M\uFFFDT")
	}
}

// longLicense returns the MIT text followed by filler lines, so that the
// file is larger than the part read for the binary test.
func longLicense(t *testing.T) []byte {
	t.Helper()
	content := []byte(mitText(t) + strings.Repeat("\nNothing to see on this line.", 800) + "\n")
	if len(content) <= 2*binarySniffLen {
		t.Fatalf("the file has %d bytes, want more than %d", len(content), 2*binarySniffLen)
	}
	return content
}

// TestMaxSize checks the size limit: a file over it is skipped and named in
// the log, a file of exactly that size is classified, and zero means no
// limit.
func TestMaxSize(t *testing.T) {
	content := longLicense(t)
	file := writeFile(t, "LICENSE", content)
	size := int64(len(content))
	for _, tc := range []struct {
		limit   int64
		skipped bool
	}{
		{0, false},
		{size, false},
		{size + 1, false},
		{size - 1, true},
		{binarySniffLen, true},
		{1, true},
	} {
		logged := captureLog(t)
		b := newBackend(t)
		b.SetMaxSize(tc.limit)
		if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
			t.Fatal(errs)
		}
		line := fmt.Sprintf("Skipping file larger than %d bytes: %s\n", tc.limit, file)
		if skipped := strings.Contains(logged.String(), line); skipped != tc.skipped || (len(b.GetResults()) == 0) != tc.skipped {
			t.Errorf("limit %d on a file of %d bytes: skip line in the log: %v, matches: %v; want skipped: %v",
				tc.limit, size, skipped, describe(b.GetResults()), tc.skipped)
		}
	}
}

// TestGrowingFile checks the limit on a file that is larger when it is read
// than it was when its size was asked for.
func TestGrowingFile(t *testing.T) {
	content := longLicense(t)
	b := newBackend(t)
	b.SetMaxSize(int64(len(content)))
	f, err := os.Open(writeFile(t, "LICENSE", append(content, "one more line\n"...)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	head := make([]byte, binarySniffLen)
	if _, err := io.ReadFull(f, head); err != nil {
		t.Fatal(err)
	}
	got, skip, err := b.readRest(f, head, int64(len(content)))
	if err != nil || got != nil || !strings.Contains(skip, "larger than") {
		t.Errorf("readRest = %d bytes, %q, %v; want no contents and a skip that says the file is too large", len(got), skip, err)
	}
}

// TestBinaryFileIsNotRead checks that a large binary file is skipped after
// its first bytes. The whole file used to be read before the test.
func TestBinaryFileIsNotRead(t *testing.T) {
	const size = 64 << 20
	path := filepath.Join(t.TempDir(), "disk.img")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil { // all NUL bytes
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	b := newBackend(t)
	b.SetMaxSize(0)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if errs := b.ClassifyLicenses(1, []string{path}, false); errs != nil {
		t.Fatal(errs)
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > size/16 {
		t.Errorf("skipping a binary file of %d bytes allocated %d bytes, want a few thousand", size, used)
	}
}

// TestIncludeText checks the text kept for each match: the lines of the
// match, each ending in a line feed, also when a line of the file is longer
// than 64 KiB. Such a line used to make the JSON output fail.
func TestIncludeText(t *testing.T) {
	mit := strings.TrimRight(mitText(t), "\n")
	content := strings.Repeat("x", 70000) + "\r\n" +
		"// " + tagKey + ": MIT\r\n" +
		strings.ReplaceAll(mit, "\n", "\r\n") // no line end after the last line
	file := writeFile(t, "LICENSE", []byte(content))

	b := newBackend(t)
	b.SetIncludeText(true)
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	lines := strings.Split(mit, "\n")
	m := find(t, b.GetResults(), "License", "MIT")
	if m.StartLine < 3 || m.EndLine != 2+len(lines) {
		t.Fatalf("MIT text on lines %d to %d, want from line 3 or later to line %d", m.StartLine, m.EndLine, 2+len(lines))
	}
	if want := strings.Join(lines[m.StartLine-3:], "\n") + "\n"; m.Text != want {
		t.Errorf("text of the MIT match:\n%q\nwant\n%q", m.Text, want)
	}
	if tag := find(t, b.GetResults(), "Tag", "MIT"); tag.Text != "// "+tagKey+": MIT\n" {
		t.Errorf("text of the tag: %q, want its line", tag.Text)
	}

	b = newBackend(t)
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	for _, m := range b.GetResults() {
		if m.Text != "" {
			t.Errorf("%s match has text %q, want none unless asked for", m.MatchType, m.Text)
		}
	}
}

func TestLines(t *testing.T) {
	for _, tc := range []struct {
		contents    string
		first, last int
		want        string
	}{
		{"a\r\nb\nc", 1, 3, "a\nb\nc\n"},
		{"a\r\nb\nc\n", 2, 3, "b\nc\n"},
		{"a\nb\r\r\n", 2, 2, "b\r\n"},
		{"a\n\nc\n", 1, 2, "a\n\n"},
		{"a\nb\n", 2, 5, "b\n"},
		{"a\nb\n", 3, 5, ""},
		{"a\nb\n", 0, 1, "a\n"},
		{"a\nb\n", 2, 1, ""},
		{"", 1, 1, ""},
		{"\n", 1, 1, "\n"},
	} {
		if got := joinLines(splitLines([]byte(tc.contents)), tc.first, tc.last); got != tc.want {
			t.Errorf("lines %d to %d of %q: %q, want %q", tc.first, tc.last, tc.contents, got, tc.want)
		}
	}
}

// TestNew checks a backend as the command gets it: the default size limit,
// and the trace settings, which print to the log unless they name another
// place.
func TestNew(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if b.maxSize != DefaultMaxSize || DefaultMaxSize != 16<<20 {
		t.Errorf("size limit %d, default %d; want 16 MiB for both", b.maxSize, DefaultMaxSize)
	}
	file := writeFile(t, "LICENSE", []byte(mitText(t)))

	var mu sync.Mutex
	var traced []string
	b.SetTraceConfiguration(&classifier.TraceConfiguration{
		TracePhases:   "score",
		TraceLicenses: "License/MIT/*",
		Tracer: func(format string, args ...interface{}) {
			mu.Lock()
			defer mu.Unlock()
			traced = append(traced, fmt.Sprintf(format, args...))
		},
	})
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	if len(traced) == 0 || !strings.Contains(strings.Join(traced, "\n"), "Scoring License/MIT/pristine.txt") {
		t.Errorf("trace lines given to the tracer: %q; want the scoring of License/MIT/pristine.txt", traced)
	}
	for _, line := range traced {
		if strings.Contains(line, "Apache") {
			t.Errorf("trace line for a text that was not asked for: %q", line)
		}
	}

	logged := captureLog(t)
	b.SetTraceConfiguration(&classifier.TraceConfiguration{TracePhases: "score", TraceLicenses: "License/MIT/pristine.txt"})
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	if !strings.Contains(logged.String(), "Scoring License/MIT/pristine.txt") {
		t.Errorf("no trace line in the log:\n%s", logged)
	}

	logged.Reset()
	b.SetTraceConfiguration(nil)
	if errs := b.ClassifyLicenses(1, []string{file}, false); errs != nil {
		t.Fatal(errs)
	}
	if strings.Contains(logged.String(), "Scoring") {
		t.Errorf("trace lines in the log with tracing off:\n%s", logged)
	}
}

// TestUnreadableFile checks that the error of a file that cannot be read
// carries the path, so that a report can name the file.
func TestUnreadableFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.txt")
	errs := newBackend(t).ClassifyLicenses(1, []string{missing}, false)
	var pathErr *os.PathError
	if len(errs) != 1 || !errors.As(errs[0], &pathErr) || pathErr.Path != missing {
		t.Errorf("errors %v, want one that names %s", errs, missing)
	}
}
