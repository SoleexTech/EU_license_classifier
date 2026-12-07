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
	"fmt"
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
	if err := addTexts(c, licenseFS); err != nil {
		return nil, err
	}
	return c, nil
}

// addTexts adds every file of fsys to c.
//
// Every file is a corpus text; there is no filter on the name. The path must
// have three parts, category/license/variant, such as
// "License/EUPL-1.2/license.de.txt": the license part is the name a match
// reports. A file anywhere else is an error. go:embed leaves out files whose
// names start with "." or "_".
func addTexts(c *classifier.Classifier, fsys fs.FS) error {
	return fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		parts := strings.Split(path, "/")
		if len(parts) != 3 {
			return fmt.Errorf("corpus file %s is not at category/license/variant", path)
		}
		b, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		c.AddContent(parts[0], parts[1], parts[2], b)
		return nil
	})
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
