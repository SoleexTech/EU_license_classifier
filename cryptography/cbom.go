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

package cryptography

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// CBOMOptions configure a CycloneDX cryptography bill of materials.
type CBOMOptions struct {
	// SpecVersion is the CycloneDX version: "1.7" (the default) or
	// "1.6", for tools that do not read 1.7 yet. 1.6 has no algorithm
	// family and calls the elliptic curve "curve".
	SpecVersion string
	// SerialNumber is the BOM's "urn:uuid:..." serial number; empty
	// leaves it out.
	SerialNumber string
	// Timestamp is when the BOM was made; the zero time leaves it out.
	Timestamp time.Time
	// ToolName and ToolVersion name the program that made the BOM.
	ToolName, ToolVersion string
	// Component names the software that was scanned; empty leaves the
	// component, and the dependency that says it provides the assets,
	// out.
	Component string
	// Catalog names the catalogue's sources, recorded as metadata
	// properties.
	Catalog map[string]string
}

// The property names this package adds to the BOM.
const (
	PropertyStatus      = "soleex:cryptography:status"
	PropertyNotice      = "soleex:cryptography:notice"
	PropertyQuantum     = "soleex:cryptography:quantum"
	PropertyIdentifier  = "soleex:cryptography:identifier"
	PropertyTLSVersions = "soleex:cryptography:tls-versions"
	PropertyCatalog     = "soleex:cryptography:catalog:"
)

type cdxBOM struct {
	Schema       string          `json:"$schema"`
	BOMFormat    string          `json:"bomFormat"`
	SpecVersion  string          `json:"specVersion"`
	SerialNumber string          `json:"serialNumber,omitempty"`
	Version      int             `json:"version"`
	Metadata     cdxMetadata     `json:"metadata"`
	Components   []cdxComponent  `json:"components"`
	Dependencies []cdxDependency `json:"dependencies,omitempty"`
}

type cdxMetadata struct {
	Timestamp  string        `json:"timestamp,omitempty"`
	Tools      *cdxTools     `json:"tools,omitempty"`
	Component  *cdxComponent `json:"component,omitempty"`
	Properties []cdxProperty `json:"properties,omitempty"`
}

type cdxTools struct {
	Components []cdxComponent `json:"components"`
}

type cdxComponent struct {
	Type             string               `json:"type"`
	BOMRef           string               `json:"bom-ref,omitempty"`
	Name             string               `json:"name"`
	Version          string               `json:"version,omitempty"`
	Supplier         *cdxOrganization     `json:"supplier,omitempty"`
	CryptoProperties *cdxCryptoProperties `json:"cryptoProperties,omitempty"`
	Evidence         *cdxEvidence         `json:"evidence,omitempty"`
	Properties       []cdxProperty        `json:"properties,omitempty"`
}

type cdxOrganization struct {
	Name string `json:"name"`
}

type cdxCryptoProperties struct {
	AssetType           string                  `json:"assetType"`
	AlgorithmProperties *cdxAlgorithmProperties `json:"algorithmProperties,omitempty"`
	ProtocolProperties  *cdxProtocolProperties  `json:"protocolProperties,omitempty"`
}

type cdxAlgorithmProperties struct {
	Primitive              string   `json:"primitive,omitempty"`
	AlgorithmFamily        string   `json:"algorithmFamily,omitempty"`
	ParameterSetIdentifier string   `json:"parameterSetIdentifier,omitempty"`
	Curve                  string   `json:"curve,omitempty"`
	EllipticCurve          string   `json:"ellipticCurve,omitempty"`
	Mode                   string   `json:"mode,omitempty"`
	Padding                string   `json:"padding,omitempty"`
	CryptoFunctions        []string `json:"cryptoFunctions,omitempty"`
	NISTQuantumLevel       *int     `json:"nistQuantumSecurityLevel,omitempty"`
}

type cdxProtocolProperties struct {
	Type         string           `json:"type"`
	Version      string           `json:"version,omitempty"`
	CipherSuites []cdxCipherSuite `json:"cipherSuites,omitempty"`
}

type cdxCipherSuite struct {
	Name        string   `json:"name"`
	Identifiers []string `json:"identifiers,omitempty"`
}

type cdxEvidence struct {
	Occurrences []cdxOccurrence `json:"occurrences"`
}

type cdxOccurrence struct {
	Location string `json:"location"`
	Line     int    `json:"line,omitempty"`
	Offset   int    `json:"offset"`
	Symbol   string `json:"symbol,omitempty"`
}

type cdxProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type cdxDependency struct {
	Ref      string   `json:"ref"`
	Provides []string `json:"provides,omitempty"`
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// bomRef returns a stable reference for an asset.
func bomRef(a Asset) string {
	sum := sha256.Sum256([]byte(key(a.Properties)))
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(a.Name), "-"), "-")
	return fmt.Sprintf("cryptography/%s/%s@%s", a.AssetType, slug, hex.EncodeToString(sum[:4]))
}

// CBOM writes assets as a CycloneDX cryptography bill of materials in JSON.
// Every asset becomes a "cryptographic-asset" component with its
// cryptoProperties and, as evidence, every place it is used. What the
// CycloneDX schema has no field for (the status and notices quoted from the
// Go documentation, whether the algorithm is quantum-vulnerable, a
// protocol's own name for it) is written as properties whose names start
// with "soleex:cryptography:".
func CBOM(assets []Asset, opts CBOMOptions) ([]byte, error) {
	spec := opts.SpecVersion
	if spec == "" {
		spec = "1.7"
	}
	if spec != "1.6" && spec != "1.7" {
		return nil, fmt.Errorf("cryptography: CycloneDX %s is not supported (use 1.6 or 1.7)", spec)
	}
	bom := cdxBOM{
		Schema:       "http://cyclonedx.org/schema/bom-" + spec + ".schema.json",
		BOMFormat:    "CycloneDX",
		SpecVersion:  spec,
		SerialNumber: opts.SerialNumber,
		Version:      1,
		Components:   []cdxComponent{},
	}
	if !opts.Timestamp.IsZero() {
		bom.Metadata.Timestamp = opts.Timestamp.UTC().Format(time.RFC3339)
	}
	if opts.ToolName != "" {
		bom.Metadata.Tools = &cdxTools{Components: []cdxComponent{{
			Type:     "application",
			Name:     opts.ToolName,
			Version:  opts.ToolVersion,
			Supplier: &cdxOrganization{Name: "Soleex BV"},
		}}}
	}
	var sources []string
	for k := range opts.Catalog {
		sources = append(sources, k)
	}
	sort.Strings(sources)
	for _, k := range sources {
		bom.Metadata.Properties = append(bom.Metadata.Properties, cdxProperty{Name: PropertyCatalog + k, Value: opts.Catalog[k]})
	}

	var refs []string
	for _, a := range assets {
		c := cdxComponent{
			Type:             "cryptographic-asset",
			BOMRef:           bomRef(a),
			Name:             a.Name,
			CryptoProperties: &cdxCryptoProperties{AssetType: a.AssetType},
		}
		refs = append(refs, c.BOMRef)
		switch a.AssetType {
		case "protocol":
			pp := &cdxProtocolProperties{Type: "other"}
			if a.Protocol != nil {
				pp.Type = a.Protocol.Type
				pp.Version = a.Protocol.Version
				if cs := a.Protocol.CipherSuite; cs != nil {
					pp.CipherSuites = []cdxCipherSuite{{Name: cs.Name, Identifiers: cs.Identifiers}}
				}
				if len(a.Protocol.Versions) > 1 {
					c.Properties = append(c.Properties, cdxProperty{Name: PropertyTLSVersions, Value: strings.Join(a.Protocol.Versions, ", ")})
				}
			}
			c.CryptoProperties.ProtocolProperties = pp
		default:
			ap := &cdxAlgorithmProperties{
				Primitive:              a.Primitive,
				ParameterSetIdentifier: a.Param,
				Mode:                   a.Mode,
				Padding:                a.Padding,
				CryptoFunctions:        a.Functions,
				NISTQuantumLevel:       a.NISTQuantumLevel,
			}
			if spec == "1.6" {
				ap.Curve = a.Curve
			} else {
				ap.AlgorithmFamily = a.Family
				ap.EllipticCurve = a.Curve
			}
			c.CryptoProperties.AlgorithmProperties = ap
		}
		if a.Identifier != "" {
			c.Properties = append(c.Properties, cdxProperty{Name: PropertyIdentifier, Value: a.Identifier})
		}
		if a.Quantum != "" {
			c.Properties = append(c.Properties, cdxProperty{Name: PropertyQuantum, Value: a.Quantum})
		}
		if a.Status != "" {
			c.Properties = append(c.Properties, cdxProperty{Name: PropertyStatus, Value: a.Status})
		}
		for _, n := range a.Notices {
			c.Properties = append(c.Properties, cdxProperty{Name: PropertyNotice, Value: fmt.Sprintf("%s: %s (%s)", n.Status, n.Text, n.Source)})
		}
		ev := &cdxEvidence{}
		for _, o := range a.Occurrences {
			offset := o.Column - 1
			if offset < 0 {
				offset = 0
			}
			ev.Occurrences = append(ev.Occurrences, cdxOccurrence{Location: o.Path, Line: o.Line, Offset: offset, Symbol: o.Symbol})
		}
		if len(ev.Occurrences) > 0 {
			c.Evidence = ev
		}
		bom.Components = append(bom.Components, c)
	}

	if opts.Component != "" {
		ref := "application/" + strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(opts.Component), "-"), "-")
		bom.Metadata.Component = &cdxComponent{Type: "application", BOMRef: ref, Name: opts.Component}
		bom.Dependencies = []cdxDependency{{Ref: ref, Provides: refs}}
	}

	out, err := json.MarshalIndent(bom, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
