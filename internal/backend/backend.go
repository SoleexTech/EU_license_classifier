// Copyright 2017 Google Inc.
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

// Package backend runs the scan behind identify_license. It reads each file,
// skips binary files and files over the size limit, reports SPDX tags
// (package spdx) and text matches (package classifier), and gives each
// license its type (package licensetype).
package backend

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/corpus"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
	"github.com/SoleexTech/EU_license_classifier/licensetype"
	"github.com/SoleexTech/EU_license_classifier/spdx"
)

// DefaultMaxSize is the size limit of a new backend: 16 MiB. License texts
// and source files are far smaller. See SetMaxSize.
const DefaultMaxSize = 16 << 20

// ClassifierBackend classifies files and collects the matches. Set the
// options first: they must not change while files are being classified.
type ClassifierBackend struct {
	mu         sync.Mutex // guards matches
	matches    results.Matches
	analyzed   int
	oversize   []string
	classifier *classifier.Classifier
	noTags     bool
	binary     bool
	maxSize    int64
	keepText   bool
}

// SetSPDXTags sets whether SPDX-License-Identifier tags are reported, as
// matches of type "Tag". They are by default.
func (b *ClassifierBackend) SetSPDXTags(on bool) {
	b.noTags = !on
}

// SetBinaryFiles sets whether files that look binary are classified. They
// are skipped by default: see IsBinary.
func (b *ClassifierBackend) SetBinaryFiles(on bool) {
	b.binary = on
}

// SetMaxSize sets the size, in bytes, above which a file is skipped and
// named in the log. Zero means no limit.
//
// The limit is there for two reasons. A task holds its whole file in memory.
// And the time to match a text grows faster than its size: a text that
// repeats part of a license many thousand times takes minutes (see
// fuseRanges in package classifier).
func (b *ClassifierBackend) SetMaxSize(bytes int64) {
	b.maxSize = bytes
}

// SetIncludeText sets whether each match keeps the lines it covers, in
// Match.Text. It does not by default.
func (b *ClassifierBackend) SetIncludeText(on bool) {
	b.keepText = on
}

// binarySniffLen is how much of a file IsBinary looks at, as in Git.
const binarySniffLen = 8000

// IsBinary reports whether contents look like a binary file rather than
// text: whether there is a NUL byte in the first 8000 bytes, which is the
// test Git uses. Images, fonts, archives and compiled code have one;
// license texts, source code and notices in UTF-8 or a single-byte encoding
// do not.
//
// Binary files are skipped because their bytes, decoded as text, produce
// accidental matches: in a compressed archive, the byte 0xA9 (©) followed by
// four digits is a "copyright notice" every few hundred kilobytes. A license
// text inside an archive is compressed and cannot be matched anyway.
//
// UTF-16 text has NUL bytes too. The backend does not give it to IsBinary as
// it is: a file that starts with a UTF-16 byte order mark is decoded to
// UTF-8 first (see utf16Order). UTF-16 with no byte order mark is still
// skipped as binary.
func IsBinary(contents []byte) bool {
	if len(contents) > binarySniffLen {
		contents = contents[:binarySniffLen]
	}
	return bytes.IndexByte(contents, 0) >= 0
}

// utf16Order returns the byte order of head when it is the start of a
// UTF-16 text: it begins with a byte order mark, and what follows decodes
// with no NUL character and no broken surrogate pair. A binary file that
// happens to begin with the same two bytes fails that test, and is then
// handled as the bytes it is.
func utf16Order(head []byte) (binary.ByteOrder, bool) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xFE}):
		order = binary.LittleEndian
	case bytes.HasPrefix(head, []byte{0xFE, 0xFF}):
		order = binary.BigEndian
	default:
		return nil, false
	}
	units := head[2 : len(head)-len(head)%2]
	// The last unit of head may be the first half of a pair whose second
	// half was not read yet. Leave it out.
	if n := len(units); n >= 2 {
		if last := order.Uint16(units[n-2:]); last >= 0xD800 && last < 0xDC00 {
			units = units[:n-2]
		}
	}
	text := decodeUTF16(units, order)
	if bytes.IndexByte(text, 0) >= 0 || bytes.ContainsRune(text, utf8.RuneError) {
		return nil, false
	}
	return order, true
}

// decodeUTF16 returns UTF-16 text, without its byte order mark, as UTF-8. A
// broken surrogate pair becomes U+FFFD. An odd last byte is left out.
func decodeUTF16(units []byte, order binary.ByteOrder) []byte {
	out := make([]byte, 0, len(units)/2+len(units)/8)
	for i := 0; i+1 < len(units); i += 2 {
		r := rune(order.Uint16(units[i:]))
		if utf16.IsSurrogate(r) {
			second := utf8.RuneError
			if i+3 < len(units) {
				second = rune(order.Uint16(units[i+2:]))
			}
			if r = utf16.DecodeRune(r, second); r != utf8.RuneError {
				i += 2
			}
		}
		out = utf8.AppendRune(out, r)
	}
	return out
}

// New creates a new backend working on the local filesystem.
func New() (*ClassifierBackend, error) {
	lc, err := corpus.DefaultClassifier()
	if err != nil {
		return nil, err
	}
	return &ClassifierBackend{classifier: lc, maxSize: DefaultMaxSize}, nil
}

// SetTraceConfiguration makes the classifier print what it does in the
// phases and for the corpus texts that tc names. The lines go to the log
// (standard error) unless tc has its own Tracer.
func (b *ClassifierBackend) SetTraceConfiguration(tc *classifier.TraceConfiguration) {
	if tc != nil && tc.Tracer == nil {
		withLog := *tc
		withLog.Tracer = log.Printf
		tc = &withLog
	}
	b.classifier.SetTraceConfiguration(tc)
}

// ClassifyLicenses classifies the files, at most numTasks at a time, and
// returns one error for each file that failed. The matches of the other
// files are kept: see GetResults. numTasks must be at least 1.
//
// A task holds its whole file in memory, so numTasks also limits memory: up
// to numTasks times the size limit (see SetMaxSize). It also limits how many
// files are open at one time, which the operating system restricts.
func (b *ClassifierBackend) ClassifyLicenses(numTasks int, filenames []string, headers bool) []error {
	return b.ClassifyLicensesWithContext(context.Background(), numTasks, filenames, headers)
}

// ClassifyLicensesWithContext is ClassifyLicenses with a context, which can
// carry a time limit. When ctx is done, no new file is started and the call
// returns at once: the errors so far, and ctx.Err() as the last one. Files
// that are being classified at that moment go on in the background and may
// still add matches. GetResults is safe to call all the same: it returns
// what has been found up to then.
func (b *ClassifierBackend) ClassifyLicensesWithContext(ctx context.Context, numTasks int, filenames []string, headers bool) []error {
	if numTasks < 1 {
		return []error{fmt.Errorf("the number of tasks must be at least 1, not %d", numTasks)}
	}

	if err := ctx.Err(); err != nil {
		return []error{err}
	}

	var (
		mu      sync.Mutex // guards errs
		errs    []error
		wg      sync.WaitGroup
		started int // files given to a task; read only after done is closed
	)
	// A task takes a slot before it starts and gives it back when it ends.
	// The channel is never closed, so a task can never send on a closed
	// channel, however late it ends.
	slots := make(chan struct{}, numTasks)
	done := make(chan struct{})
	go func() {
	files:
		for _, filename := range filenames {
			if ctx.Err() != nil {
				break
			}
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				break files
			}
			started++
			wg.Add(1)
			go func(filename string) {
				defer wg.Done()
				defer func() { <-slots }() // runs before wg.Done
				if err := b.classifyLicense(filename, headers); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}(filename)
		}
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
	}
	// Both may be ready at the same moment, and select then picks either
	// one: look at done again. The run is complete only when every file
	// was given to a task and every task has ended.
	finished := false
	select {
	case <-done:
		finished = started == len(filenames)
	default:
	}
	mu.Lock()
	defer mu.Unlock()
	// A copy: a task that is still running may add an error later.
	out := append([]error(nil), errs...)
	if !finished {
		out = append(out, ctx.Err())
	}
	return out
}

// readFile returns the contents of a file to classify, as UTF-8 when the
// file is UTF-16 with a byte order mark. When the file is not to be
// classified, it returns no contents and says why in skip.
//
// Only the first 8000 bytes are read before the binary test, so a large
// binary file costs no memory.
func (b *ClassifierBackend) readFile(filename string) (contents []byte, skip string, err error) {
	// Stat first: opening a named pipe would wait for a writer.
	info, err := os.Stat(filename)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "file that is not a regular file", nil
	}
	if b.maxSize > 0 && info.Size() > b.maxSize {
		return nil, b.tooLarge(), nil
	}
	f, err := os.Open(filename)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()

	head := make([]byte, binarySniffLen)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, "", err
	}
	head = head[:n]
	order, isUTF16 := utf16Order(head)
	if !isUTF16 && !b.binary && IsBinary(head) {
		return nil, "binary file", nil
	}

	contents = head
	if n == binarySniffLen {
		if contents, skip, err = b.readRest(f, head, info.Size()); err != nil || skip != "" {
			return nil, skip, err
		}
	}
	if isUTF16 {
		contents = decodeUTF16(contents[2:], order)
	}
	return contents, "", nil
}

// readRest returns head followed by what is left to read in f, which had
// size bytes when it was opened. The file may have grown since: no more
// than one byte over the size limit is read, to see that the file is over it.
func (b *ClassifierBackend) readRest(f io.Reader, head []byte, size int64) (contents []byte, skip string, err error) {
	if b.maxSize > 0 {
		f = io.LimitReader(f, b.maxSize-int64(len(head))+1)
	}
	buf := bytes.NewBuffer(head)
	if more := size - int64(len(head)); more > 0 && more < math.MaxInt32 {
		buf.Grow(int(more)) // one allocation of the right size
	}
	if _, err := buf.ReadFrom(f); err != nil {
		return nil, "", err
	}
	if b.maxSize > 0 && int64(buf.Len()) > b.maxSize {
		return nil, b.tooLarge(), nil
	}
	return buf.Bytes(), "", nil
}

// tooLarge is the reason to skip a file over the size limit.
func (b *ClassifierBackend) tooLarge() string {
	return fmt.Sprintf("file larger than %d bytes", b.maxSize)
}

// classifyLicense classifies one file and adds its matches to the results.
func (b *ClassifierBackend) classifyLicense(filename string, headers bool) error {
	contents, skip, err := b.readFile(filename)
	if err != nil {
		return fmt.Errorf("unable to read %q: %w", filename, err)
	}
	if skip != "" {
		if skip == b.tooLarge() {
			b.mu.Lock()
			b.oversize = append(b.oversize, filename)
			b.mu.Unlock()
		}
		log.Printf("Skipping %s: %s", skip, filename)
		return nil
	}

	log.Printf("Classifying license(s): %s", filename)
	start := time.Now()
	var found results.Matches
	if !b.noTags {
		// The tags are scanned in the bytes that are already in memory. A
		// tag that cannot be parsed is a match with a problem, never an
		// error: it does not stop the text matching below.
		found = tagMatches(filename, contents)
	}
	for _, m := range b.classifier.Match(contents).Matches {
		// If not looking for headers, skip them
		if !headers && m.MatchType == "Header" {
			continue
		}
		r := &results.Match{
			Filename:   filename,
			MatchType:  m.MatchType,
			Name:       m.Name,
			Variant:    m.Variant,
			Confidence: m.Confidence,
			StartLine:  m.StartLine,
			EndLine:    m.EndLine,
		}
		// Only license texts and headers get a type. Copyright and
		// Supplement matches keep Type empty; the command's output relies
		// on that to leave "type:" out.
		if m.MatchType == "License" || m.MatchType == "Header" {
			r.Type = string(licensetype.Unknown)
			if l, ok := licensetype.Lookup(m.Name); ok {
				r.Type, r.Network = string(l.Type), l.Network
			}
		}
		found = append(found, r)
	}
	if b.keepText && len(found) > 0 {
		lines := splitLines(contents)
		for _, r := range found {
			r.Text = joinLines(lines, r.StartLine, r.EndLine)
		}
	}

	b.mu.Lock()
	b.analyzed++
	b.matches = append(b.matches, found...)
	b.mu.Unlock()
	log.Printf("Finished Classifying License %q: %v", filename, time.Since(start))
	return nil
}

// tagMatches returns the SPDX-License-Identifier tags in contents as
// matches.
func tagMatches(filename string, contents []byte) results.Matches {
	var found results.Matches
	for _, t := range spdx.ScanBytes(contents) {
		r := &results.Match{
			Filename:   filename,
			MatchType:  "Tag",
			Name:       t.Raw,
			Variant:    "SPDX-License-Identifier",
			Confidence: 1,
			StartLine:  t.Line,
			EndLine:    t.Line,
			Type:       string(licensetype.Unknown),
			Problems:   t.Problems,
		}
		if t.Expression != nil {
			r.Name = t.Expression.String()
			r.Licenses = t.Expression.Licenses()
			ty, network := t.Expression.Type()
			r.Type, r.Network = string(ty), network
		}
		found = append(found, r)
	}
	return found
}

// splitLines returns the lines of contents without their line ends. Lines
// end in a line feed, as the classifier counts them; a carriage return
// before it is dropped. There is no limit on the length of a line.
func splitLines(contents []byte) [][]byte {
	lines := bytes.Split(contents, []byte("\n"))
	if last := len(lines) - 1; len(lines[last]) == 0 {
		lines = lines[:last] // what follows the last line feed is not a line
	}
	for i, l := range lines {
		lines[i] = bytes.TrimSuffix(l, []byte("\r"))
	}
	return lines
}

// joinLines returns the lines first to last, counted from 1, each followed
// by a line feed.
func joinLines(lines [][]byte, first, last int) string {
	if first < 1 {
		first = 1
	}
	if last > len(lines) {
		last = len(lines)
	}
	if first > last {
		return ""
	}
	var text strings.Builder
	for _, l := range lines[first-1 : last] {
		text.Write(l)
		text.WriteByte('\n')
	}
	return text.String()
}

// GetResults returns the matches found so far, in no fixed order. The list
// is a copy, so it is safe to sort and to read while files are still being
// classified.
func (b *ClassifierBackend) GetResults() results.Matches {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append(results.Matches(nil), b.matches...)
}

// Snapshot copies counts and matches together, including on timeout.
func (b *ClassifierBackend) Snapshot() (results.Matches, int, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append(results.Matches(nil), b.matches...), b.analyzed, append([]string(nil), b.oversize...)
}
