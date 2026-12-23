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
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/internal/cyclonedx"
)

// CBOMOptions configure a CycloneDX cryptography bill of materials.
type CBOMOptions struct {
	// ScanStatus is an optional coverage status from the caller.
	ScanStatus string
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

// bomRef returns the bom-ref of an asset: its type, a slug of its name and
// four bytes of the SHA-256 of its key. It stays the same between scans made
// with the same catalogue; a notice that is reworded in a new Go release
// changes it. bom-refs must be unique in a BOM: that rests on Group giving
// every asset a different key.
func bomRef(a Asset) string {
	sum := sha256.Sum256([]byte(key(a.Properties)))
	return fmt.Sprintf("cryptography/%s/%s@%s", a.AssetType, cyclonedx.Slug(a.Name), hex.EncodeToString(sum[:4]))
}

// CBOM writes assets as a CycloneDX cryptography bill of materials in JSON.
// Every asset becomes a "cryptographic-asset" component with its
// cryptoProperties and, as evidence, every place it is used. What the
// CycloneDX schema has no field for (the status and notices quoted from the
// Go documentation, whether the algorithm is quantum-vulnerable, a
// protocol's own name for it) is written as properties whose names start
// with "soleex:cryptography:".
func CBOM(assets []Asset, opts CBOMOptions) ([]byte, error) {
	bom, err := cyclonedx.New(cyclonedx.Header{
		SpecVersion:  opts.SpecVersion,
		SerialNumber: opts.SerialNumber,
		Timestamp:    opts.Timestamp,
		ToolName:     opts.ToolName,
		ToolVersion:  opts.ToolVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("cryptography: %v", err)
	}
	if opts.ScanStatus != "" {
		bom.Metadata.Properties = append(bom.Metadata.Properties, cyclonedx.Property{Name: "soleex:scan:status", Value: opts.ScanStatus})
	}
	spec := bom.SpecVersion
	var sources []string
	for k := range opts.Catalog {
		sources = append(sources, k)
	}
	sort.Strings(sources)
	for _, k := range sources {
		bom.Metadata.Properties = append(bom.Metadata.Properties, cyclonedx.Property{Name: PropertyCatalog + k, Value: opts.Catalog[k]})
	}

	var refs []string
	for _, a := range assets {
		c := cyclonedx.Component{
			Type:             "cryptographic-asset",
			BOMRef:           bomRef(a),
			Name:             a.Name,
			CryptoProperties: &cyclonedx.CryptoProperties{AssetType: a.AssetType},
		}
		refs = append(refs, c.BOMRef)
		switch a.AssetType {
		case AssetProtocol:
			pp := &cyclonedx.ProtocolProperties{Type: "other"}
			if a.Protocol != nil {
				pp.Type = a.Protocol.Type
				pp.Version = a.Protocol.Version
				if cs := a.Protocol.CipherSuite; cs != nil {
					pp.CipherSuites = []cyclonedx.CipherSuite{{Name: cs.Name, Identifiers: cs.Identifiers}}
				}
				// One version is in protocolProperties.version. CycloneDX
				// has no field for several, so they go in a property.
				if len(a.Protocol.Versions) > 1 {
					c.Properties = append(c.Properties, cyclonedx.Property{Name: PropertyTLSVersions, Value: strings.Join(a.Protocol.Versions, ", ")})
				}
			}
			c.CryptoProperties.ProtocolProperties = pp
		default:
			ap := &cyclonedx.AlgorithmProperties{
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
			c.Properties = append(c.Properties, cyclonedx.Property{Name: PropertyIdentifier, Value: a.Identifier})
		}
		if a.Quantum != "" {
			c.Properties = append(c.Properties, cyclonedx.Property{Name: PropertyQuantum, Value: a.Quantum})
		}
		if a.Status != "" {
			c.Properties = append(c.Properties, cyclonedx.Property{Name: PropertyStatus, Value: a.Status})
		}
		for _, n := range a.Notices {
			c.Properties = append(c.Properties, cyclonedx.Property{Name: PropertyNotice, Value: fmt.Sprintf("%s: %s (%s)", n.Status, n.Text, n.Source)})
		}
		ev := &cyclonedx.Evidence{}
		for _, o := range a.Occurrences {
			// CycloneDX does not say what the offset of an occurrence
			// counts. Here it is the column of the identifier in its line,
			// in bytes, starting at 0.
			offset := o.Column - 1
			if offset < 0 {
				offset = 0
			}
			ev.Occurrences = append(ev.Occurrences, cyclonedx.Occurrence{Location: o.Path, Line: o.Line, Offset: &offset, Symbol: o.Symbol})
		}
		if len(ev.Occurrences) > 0 {
			c.Evidence = ev
		}
		bom.Components = append(bom.Components, c)
	}

	if opts.Component != "" {
		ref := "application/" + cyclonedx.Slug(opts.Component)
		bom.Metadata.Component = &cyclonedx.Component{Type: "application", BOMRef: ref, Name: opts.Component}
		bom.Dependencies = []cyclonedx.Dependency{{Ref: ref, Provides: refs}}
	}

	return bom.JSON()
}
