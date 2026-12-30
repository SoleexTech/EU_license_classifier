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

// This file holds what every reader reports, whatever the language.

// Properties describe an algorithm or protocol as found in the code. The
// fields mean what they mean in Spec, with the placeholders filled in or
// removed.
type Properties struct {
	Name             string    `json:"name"`
	AssetType        string    `json:"assetType"`
	Family           string    `json:"family,omitempty"`
	Primitive        string    `json:"primitive,omitempty"`
	Mode             string    `json:"mode,omitempty"`
	Padding          string    `json:"padding,omitempty"`
	Functions        []string  `json:"functions,omitempty"`
	Curve            string    `json:"curve,omitempty"`
	Param            string    `json:"param,omitempty"`
	Identifier       string    `json:"identifier,omitempty"`
	Protocol         *Protocol `json:"protocol,omitempty"`
	Quantum          string    `json:"quantum,omitempty"`
	NISTQuantumLevel *int      `json:"nistQuantumSecurityLevel,omitempty"`
	// Status is the most severe status of the notices (see Statuses), or
	// empty when there is none. Empty is not a statement that the algorithm
	// is safe: the Go documentation simply says nothing against it.
	Status  string   `json:"status,omitempty"`
	Notices []Notice `json:"notices,omitempty"`
}

// Occurrence is where an algorithm or protocol is used.
type Occurrence struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	// Symbol is the identifier found, such as "crypto/cipher.NewGCM";
	// for an import that names no identifier ("_" or "."), the import
	// path.
	Symbol string `json:"symbol"`
	// Language is the ID of the language of the file, such as "go" or
	// "python" (see Languages).
	Language string `json:"language"`
	// UsedForSecurity records an explicit literal hashlib keyword at this
	// call site. It does not change the algorithm's status or notices.
	UsedForSecurity *bool `json:"usedforsecurity,omitempty"`
}

// Before reports whether o comes before p in a report: by path, then by
// line, then by column. Every sorted list of findings and occurrences uses
// this order.
func (o Occurrence) Before(p Occurrence) bool {
	if o.Path != p.Path {
		return o.Path < p.Path
	}
	if o.Line != p.Line {
		return o.Line < p.Line
	}
	return o.Column < p.Column
}

// Finding is one use of an algorithm or protocol.
type Finding struct {
	Properties
	Occurrence
}
