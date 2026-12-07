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

package cyclonedx

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	for _, spec := range []string{"1.5", "2.0", "1.7.0", "latest"} {
		if _, err := New(Header{SpecVersion: spec}); err == nil || !strings.Contains(err.Error(), spec+" is not supported") {
			t.Errorf("version %q: error %v", spec, err)
		}
	}

	// The defaults: 1.7 and nothing that was not given.
	bom, err := New(Header{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := bom.JSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "$schema": "http://cyclonedx.org/schema/bom-1.7.schema.json",
  "bomFormat": "CycloneDX",
  "specVersion": "1.7",
  "version": 1,
  "metadata": {},
  "components": []
}
`
	if string(b) != want {
		t.Errorf("empty BOM:\n%s\nwant:\n%s", b, want)
	}

	// A full header. The timestamp is written in UTC.
	when := time.Date(2026, 12, 1, 10, 30, 0, 0, time.FixedZone("CET", 3600))
	bom, err = New(Header{SpecVersion: "1.6", SerialNumber: "urn:uuid:x", Timestamp: when, ToolName: "tool", ToolVersion: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	tool := bom.Metadata.Tools.Components[0]
	if bom.SpecVersion != "1.6" || bom.Schema != "http://cyclonedx.org/schema/bom-1.6.schema.json" ||
		bom.SerialNumber != "urn:uuid:x" || bom.Metadata.Timestamp != "2026-12-01T09:30:00Z" ||
		tool.Type != "application" || tool.Name != "tool" || tool.Version != "v1" || tool.Supplier.Name != Supplier {
		t.Errorf("header: %+v", bom)
	}
}

// TestOccurrenceOffset checks that an offset of 0 is written and a missing
// offset is not: the schema reads 0 as the first column.
func TestOccurrenceOffset(t *testing.T) {
	zero := 0
	bom, _ := New(Header{})
	bom.Components = append(bom.Components, Component{Type: "application", Name: "a", Evidence: &Evidence{Occurrences: []Occurrence{
		{Location: "with.go", Line: 3, Offset: &zero},
		{Location: "without"},
	}}})
	b, err := bom.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), `"offset": 0`); n != 1 {
		t.Errorf("%d offsets written, want 1:\n%s", n, b)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"AES-256-GCM":                 "aes-256-gcm",
		"example-org/Model.v2_x":      "example-org-model-v2-x",
		"  spaces  and (brackets) ":   "spaces-and-brackets",
		"registry.ollama.ai/x:latest": "registry-ollama-ai-x-latest",
		"模型":                          "",
		"":                            "",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSerialNumber(t *testing.T) {
	// The form the CycloneDX schema asks for: a version 4 UUID as a URN.
	form := regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		s := SerialNumber()
		if !form.MatchString(s) || seen[s] {
			t.Fatalf("serial number %q (seen before: %v)", s, seen[s])
		}
		seen[s] = true
	}
	if ToolVersion() == "" {
		t.Error("no tool version")
	}
}
