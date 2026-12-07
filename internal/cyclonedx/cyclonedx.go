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

// Package cyclonedx holds the CycloneDX JSON document that the two bill of
// materials writers of this module share: the cryptography BOM (package
// cryptography) and the model BOM (package modellicense).
//
// It models only the fields those writers set, in CycloneDX 1.6 and 1.7.
// The types follow the official JSON schema field for field; where the two
// versions differ, the comment on the field says so. The schemas themselves
// are in the schemas folder next to this file, and CI validates a BOM of
// each writer against them (scripts/cyclonedx/validate_bom.py).
//
// The order of the struct fields is the order of the keys in the written
// file. Add a field where it belongs in a component, not at the end.
package cyclonedx

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
)

// DefaultSpecVersion is the CycloneDX version written when none is asked
// for.
const DefaultSpecVersion = "1.7"

// Supplier is the supplier named for the tools of this module.
const Supplier = "Soleex BV"

// Supported reports whether this package can write the given CycloneDX
// version.
func Supported(specVersion string) bool {
	return specVersion == "1.6" || specVersion == "1.7"
}

// Header is what every BOM starts with.
type Header struct {
	// SpecVersion is "1.7" or "1.6"; empty means DefaultSpecVersion.
	SpecVersion string
	// SerialNumber is the BOM's "urn:uuid:..." serial number; empty
	// leaves it out.
	SerialNumber string
	// Timestamp is when the BOM was made; the zero time leaves it out.
	Timestamp time.Time
	// ToolName and ToolVersion name the program that made the BOM; an
	// empty name leaves the tool out.
	ToolName, ToolVersion string
}

// New returns a BOM with its header filled in and no components. It fails
// when the version is not supported.
func New(h Header) (*BOM, error) {
	spec := h.SpecVersion
	if spec == "" {
		spec = DefaultSpecVersion
	}
	if !Supported(spec) {
		return nil, fmt.Errorf("CycloneDX %s is not supported (use 1.6 or 1.7)", spec)
	}
	bom := &BOM{
		Schema:       "http://cyclonedx.org/schema/bom-" + spec + ".schema.json",
		BOMFormat:    "CycloneDX",
		SpecVersion:  spec,
		SerialNumber: h.SerialNumber,
		Version:      1,
		// An empty list, not null: the schema wants an array.
		Components: []Component{},
	}
	if !h.Timestamp.IsZero() {
		bom.Metadata.Timestamp = h.Timestamp.UTC().Format(time.RFC3339)
	}
	if h.ToolName != "" {
		bom.Metadata.Tools = &Tools{Components: []Component{{
			Type:     "application",
			Name:     h.ToolName,
			Version:  h.ToolVersion,
			Supplier: &Organization{Name: Supplier},
		}}}
	}
	return bom, nil
}

// JSON returns the BOM as indented JSON that ends with a newline.
func (b *BOM) JSON() ([]byte, error) {
	out, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// BOM is a CycloneDX document.
type BOM struct {
	Schema       string       `json:"$schema"`
	BOMFormat    string       `json:"bomFormat"`
	SpecVersion  string       `json:"specVersion"`
	SerialNumber string       `json:"serialNumber,omitempty"`
	Version      int          `json:"version"`
	Metadata     Metadata     `json:"metadata"`
	Components   []Component  `json:"components"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
}

// Metadata says how the BOM was made and, optionally, what it describes.
type Metadata struct {
	Timestamp string `json:"timestamp,omitempty"`
	Tools     *Tools `json:"tools,omitempty"`
	// Component is the software the BOM is about (the scanned program).
	Component  *Component `json:"component,omitempty"`
	Properties []Property `json:"properties,omitempty"`
}

// Tools lists the programs that made the BOM.
type Tools struct {
	Components []Component `json:"components"`
}

// Component is a CycloneDX component. A cryptographic asset sets
// CryptoProperties; a machine learning model sets Licenses, PURL and
// Pedigree.
type Component struct {
	// Type is "application", "cryptographic-asset" or
	// "machine-learning-model".
	Type     string        `json:"type"`
	BOMRef   string        `json:"bom-ref,omitempty"`
	Name     string        `json:"name"`
	Version  string        `json:"version,omitempty"`
	Supplier *Organization `json:"supplier,omitempty"`
	// Licenses is a license choice. Its shape depends on the version:
	// see License.
	Licenses         []License         `json:"licenses,omitempty"`
	PURL             string            `json:"purl,omitempty"`
	Pedigree         *Pedigree         `json:"pedigree,omitempty"`
	CryptoProperties *CryptoProperties `json:"cryptoProperties,omitempty"`
	Evidence         *Evidence         `json:"evidence,omitempty"`
	Properties       []Property        `json:"properties,omitempty"`
}

// Organization names a supplier.
type Organization struct {
	Name string `json:"name"`
}

// License is one item of a license choice: a named license (License) or an
// SPDX expression (Expression), never both.
//
// The two versions allow different lists. In 1.7 a list may mix named
// licenses and expressions. In 1.6 a list is either named licenses only, or
// exactly one expression. A writer must build a list its version allows;
// nothing here checks it.
//
// A named license carries its acknowledgement inside the license object,
// an expression next to the expression.
type License struct {
	License         *NamedLicense `json:"license,omitempty"`
	Expression      string        `json:"expression,omitempty"`
	Acknowledgement string        `json:"acknowledgement,omitempty"`
}

// NamedLicense is a license known by a name only. The schema also allows an
// "id", which must be one of the SPDX identifiers the schema lists. The
// writers of this module use expressions for those instead: the schema of
// a version lists the SPDX identifiers of its day, and an expression is not
// tied to that list.
type NamedLicense struct {
	Name            string `json:"name"`
	Acknowledgement string `json:"acknowledgement,omitempty"`
}

// License acknowledgements, as CycloneDX names them.
const (
	// Declared: what the authors say the license is.
	Declared = "declared"
	// Concluded: what an analysis of the files found.
	Concluded = "concluded"
)

// Pedigree lists the components a component was derived from.
type Pedigree struct {
	Ancestors []Component `json:"ancestors"`
}

// Evidence lists where a component was found.
type Evidence struct {
	Occurrences []Occurrence `json:"occurrences"`
}

// Occurrence is one place a component was found.
type Occurrence struct {
	Location string `json:"location"`
	Line     int    `json:"line,omitempty"`
	// Offset is the position in the line, from 0. It is a pointer so that
	// an offset of 0 is written and no offset is left out.
	Offset            *int   `json:"offset,omitempty"`
	Symbol            string `json:"symbol,omitempty"`
	AdditionalContext string `json:"additionalContext,omitempty"`
}

// Property is a name and a value. CycloneDX has no fields for much of what
// the scanners report, so they write it as properties whose names start
// with "soleex:cryptography:" or "soleex:model-license:".
type Property struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Dependency says which components another component provides.
type Dependency struct {
	Ref      string   `json:"ref"`
	Provides []string `json:"provides,omitempty"`
}

// CryptoProperties describe a cryptographic asset.
type CryptoProperties struct {
	// AssetType is "algorithm" or "protocol".
	AssetType           string               `json:"assetType"`
	AlgorithmProperties *AlgorithmProperties `json:"algorithmProperties,omitempty"`
	ProtocolProperties  *ProtocolProperties  `json:"protocolProperties,omitempty"`
}

// AlgorithmProperties describe an algorithm.
type AlgorithmProperties struct {
	Primitive string `json:"primitive,omitempty"`
	// AlgorithmFamily is new in 1.7; leave it empty in a 1.6 BOM.
	AlgorithmFamily        string `json:"algorithmFamily,omitempty"`
	ParameterSetIdentifier string `json:"parameterSetIdentifier,omitempty"`
	// Curve is the 1.6 name of the elliptic curve field, EllipticCurve the
	// 1.7 name. Set the one of the BOM's version.
	Curve            string   `json:"curve,omitempty"`
	EllipticCurve    string   `json:"ellipticCurve,omitempty"`
	Mode             string   `json:"mode,omitempty"`
	Padding          string   `json:"padding,omitempty"`
	CryptoFunctions  []string `json:"cryptoFunctions,omitempty"`
	NISTQuantumLevel *int     `json:"nistQuantumSecurityLevel,omitempty"`
}

// ProtocolProperties describe a protocol.
type ProtocolProperties struct {
	Type         string        `json:"type"`
	Version      string        `json:"version,omitempty"`
	CipherSuites []CipherSuite `json:"cipherSuites,omitempty"`
}

// CipherSuite is a cipher suite of a protocol, with its identifiers.
type CipherSuite struct {
	Name        string   `json:"name"`
	Identifiers []string `json:"identifiers,omitempty"`
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug writes a name in lower case with a hyphen for every run of other
// characters, for use in a bom-ref.
func Slug(name string) string {
	return strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// SerialNumber returns a new serial number for a BOM: a random (version 4)
// UUID as a URN. It returns "" when the system gives no random bytes; the
// BOM is then written without a serial number, which the schema allows.
func SerialNumber() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ToolVersion returns the version of the running program for the BOM's
// tool entry: the module version when it was installed with "go install
// ...@version", and "devel" when it was built from a checkout.
func ToolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "devel"
}
