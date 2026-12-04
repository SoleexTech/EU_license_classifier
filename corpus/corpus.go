// Copyright 2022 Google Inc.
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
// Package corpus holds the license texts the classifier matches against,
// embedded in the binary: License/ (full texts), Header/ (the notices put at
// the top of source files) and Supplement/ (text that appears next to a
// license, such as a preamble or an addendum). Every text added by this fork
// is listed with its source and SHA-256 in provenance.json.
package corpus

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/classifier"
)

//go:embed License Header Supplement
var licenseFS embed.FS

// DefaultClassifier returns a classifier loaded with the whole corpus, with
// the default confidence threshold of 0.8.
func DefaultClassifier() (*classifier.Classifier, error) {
	c := classifier.NewClassifier(.8)

	err := fs.WalkDir(licenseFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		b, err := licenseFS.ReadFile(path)
		if err != nil {
			return err
		}
		splits := strings.Split(path, "/")
		category, name, variant := splits[0], splits[1], splits[2]
		c.AddContent(category, name, variant, b)
		return nil
	})

	if err != nil {
		return nil, err
	}
	return c, nil

}

// ReadLicenseFile reads a corpus text by its path in the corpus, for example
// "License/EUPL-1.2/license.de.txt".
func ReadLicenseFile(filename string) ([]byte, error) {
	return licenseFS.ReadFile(filename)
}

// ReadLicenseDir lists the top level of the corpus: License, Header and
// Supplement.
func ReadLicenseDir() ([]fs.DirEntry, error) {
	return licenseFS.ReadDir(".")
}
