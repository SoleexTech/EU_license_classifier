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
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMixedReport(t *testing.T) {
	dir := t.TempDir()
	for path, body := range map[string]string{
		"app.py":      "# SPDX-License-Identifier: MIT\nimport hashlib\nhashlib.sha256()",
		"main.go":     "package p\nimport \"crypto/sha256\"\nvar sum = sha256.Sum256",
		"test_app.py": "import hashlib\nhashlib.md5()",
		"app.js":      "// SPDX-License-Identifier: Apache-2.0\nrequire('node:crypto').createHash('md5')",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out, stderr bytes.Buffer
	rc := run([]string{"scan", dir, "--strict"}, &out, &stderr)
	var r report
	if rc != 5 || json.Unmarshal(out.Bytes(), &r) != nil || r.Status != "partial" || !r.Review || r.Models.Scan.Status != "no_input" {
		t.Fatalf("exit %d %s %s", rc, stderr.String(), out.String())
	}
	c := r.Crypto
	if len(c.Assets) != 1 || c.Assets[0].Name != "SHA-256" || len(c.Assets[0].Occurrences) != 2 ||
		c.Assets[0].Occurrences[0].Path != "app.py" || c.Assets[0].Occurrences[1].Path != "main.go" ||
		c.Languages["python"] != 1 || c.Languages["go"] != 1 || len(c.Scan.Issues) != 1 || c.Scan.Issues[0].Code != "UNSUPPORTED_LANGUAGE" || c.Scan.Issues[0].Path != "app.js" {
		t.Fatal(out.String())
	}
	if len(r.Licenses.Findings) != 2 || r.Licenses.Findings[0].Filepath != "app.js" || r.Licenses.Findings[0].Classifications[0].Name != "Apache-2.0" {
		t.Fatal(out.String())
	}
}
func TestSchemaAndUsage(t *testing.T) {
	var out, stderr bytes.Buffer
	if run([]string{"schema"}, &out, &stderr) != 0 || !json.Valid(out.Bytes()) {
		t.Fatal(stderr.String())
	}
	if run([]string{"scan", "--strict=false", "."}, &out, &stderr) != 2 {
		t.Fatal("disabled strict checks")
	}
}
