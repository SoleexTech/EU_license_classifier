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

// Package backend contains the necessary functions to classify a license.
package backend

import (
	"bytes"
	"context"
	"fmt"
	"io/ioutil"
	"log"
	"sync"
	"time"

	classifier "github.com/SoleexTech/EU_license_classifier"
	"github.com/SoleexTech/EU_license_classifier/assets"
	"github.com/SoleexTech/EU_license_classifier/licensetype"
	"github.com/SoleexTech/EU_license_classifier/spdx"
	"github.com/SoleexTech/EU_license_classifier/tools/identify_license/results"
)

// ClassifierInterface is the interface each backend must implement.
type ClassifierInterface interface {
	Close()
	SetTraceConfiguration(tc *classifier.TraceConfiguration)
	ClassifyLicenses(numTasks int, filenames []string, headers bool) []error
	ClassifyLicensesWithContext(ctx context.Context, numTasks int, filenames []string, headers bool) []error
	GetResults() results.LicenseTypes
	SetSPDXTags(on bool)
	SetBinaryFiles(on bool)
}

// ClassifierBackend is an object that handles classifying a license.
type ClassifierBackend struct {
	results    results.LicenseTypes
	mu         sync.Mutex
	classifier *classifier.Classifier
	noTags     bool
	binary     bool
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
func IsBinary(contents []byte) bool {
	if len(contents) > binarySniffLen {
		contents = contents[:binarySniffLen]
	}
	return bytes.IndexByte(contents, 0) >= 0
}

// New creates a new backend working on the local filesystem.
func New() (*ClassifierBackend, error) {
	_, err := assets.ReadLicenseDir()
	if err != nil {
		return nil, err
	}
	lc, err := assets.DefaultClassifier()
	if err != nil {
		return nil, err
	}
	return &ClassifierBackend{classifier: lc}, nil
}

// Close does nothing here since there's nothing to close.
func (b *ClassifierBackend) Close() {
}

// SetTraceConfiguration injects the supplied trace configuration
func (b *ClassifierBackend) SetTraceConfiguration(tc *classifier.TraceConfiguration) {
	//b.classifier.SetTraceConfiguration((*gc.TraceConfiguration)(tc))
}

// ClassifyLicenses runs the license classifier over the given file.
func (b *ClassifierBackend) ClassifyLicenses(numTasks int, filenames []string, headers bool) (errors []error) {
	// Create a pool from which tasks can later be started. We use a pool because the OS limits
	// the number of files that can be open at any one time.
	task := make(chan bool, numTasks)
	for i := 0; i < numTasks; i++ {
		task <- true
	}

	errs := make(chan error, len(filenames))

	var wg sync.WaitGroup
	analyze := func(filename string) {
		defer func() {
			wg.Done()
			task <- true
		}()
		if err := b.classifyLicense(filename, headers); err != nil {
			errs <- err
		}
	}

	for _, filename := range filenames {
		wg.Add(1)
		<-task
		go analyze(filename)
	}
	go func() {
		wg.Wait()
		close(task)
		close(errs)
	}()

	for err := range errs {
		errors = append(errors, err)
	}
	return errors
}

// ClassifyLicensesWithContext runs the license classifier over the given file; ensure that it will respect the timeout in the provided context.
func (b *ClassifierBackend) ClassifyLicensesWithContext(ctx context.Context, numTasks int, filenames []string, headers bool) (errors []error) {
	done := make(chan bool)
	go func() {
		errors = b.ClassifyLicenses(numTasks, filenames, headers)
		done <- true
	}()
	select {
	case <-ctx.Done():
		err := ctx.Err()
		errors = append(errors, err)
		return errors
	case <-done:
		return errors
	}
}

// classifyLicense is called by a Go-function to perform the actual
// classification of a license.
func (b *ClassifierBackend) classifyLicense(filename string, headers bool) error {
	contents, err := ioutil.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("unable to read %q: %v", filename, err)
	}
	if !b.binary && IsBinary(contents) {
		log.Printf("Skipping binary file: %s", filename)
		return nil
	}

	matchLoop := func(contents []byte) {
		for _, m := range b.classifier.Match(contents).Matches {
			// If not looking for headers, skip them
			if !headers && m.MatchType == "Header" {
				continue
			}

			b.mu.Lock()
			r := &results.LicenseType{
				Filename:   filename,
				MatchType:  m.MatchType,
				Name:       m.Name,
				Variant:    m.Variant,
				Confidence: m.Confidence,
				StartLine:  m.StartLine,
				EndLine:    m.EndLine,
			}
			if m.MatchType == "License" || m.MatchType == "Header" {
				r.Type = string(licensetype.Unknown)
				if l, ok := licensetype.Lookup(m.Name); ok {
					r.Type, r.Network = string(l.Type), l.Network
				}
			}
			b.results = append(b.results, r)
			b.mu.Unlock()
		}
	}

	log.Printf("Classifying license(s): %s", filename)
	start := time.Now()
	if !b.noTags {
		if err := b.readTags(filename, contents); err != nil {
			return err
		}
	}
	matchLoop(contents)
	log.Printf("Finished Classifying License %q: %v", filename, time.Since(start))
	return nil
}

// readTags adds the SPDX-License-Identifier tags in contents to the results.
func (b *ClassifierBackend) readTags(filename string, contents []byte) error {
	tags, err := spdx.ScanTags(bytes.NewReader(contents))
	if err != nil {
		return fmt.Errorf("reading SPDX tags in %q: %v", filename, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, t := range tags {
		r := &results.LicenseType{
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
		b.results = append(b.results, r)
	}
	return nil
}

// GetResults returns the results of the classifications.
func (b *ClassifierBackend) GetResults() results.LicenseTypes {
	return b.results
}
