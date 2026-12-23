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
	"sort"
	"strconv"
	"strings"
)

// This file names what a reader found. It has no knowledge of any
// programming language.

// argValues are the values found in the arguments of a site.
type argValues struct {
	bits  int
	hash  *Properties
	curve string
	// curveNotices are the notices of the curve's own Spec.
	curveNotices []Notice
	block        *Properties
	variant      *Properties
}

// fill fills in a Spec with the argument values (v may be nil). It is the
// same for every language: a reader finds the values, fill names the result.
func fill(spec *Spec, v *argValues) Properties {
	if v == nil {
		v = &argValues{}
	}
	if v.variant != nil {
		// A variant replaces the Spec. Only the functions and the notices
		// of the called identifier are added to it.
		p := *v.variant
		p.Functions = union(p.Functions, spec.Functions)
		p.Notices = sortNotices(append(append([]Notice(nil), p.Notices...), spec.Notices...))
		p.Status = worstStatus(p.Notices)
		return p
	}
	values := map[string]string{}
	if v.bits > 0 {
		values["{bits}"] = strconv.Itoa(v.bits)
	}
	if v.hash != nil {
		values["{hash}"] = v.hash.Name
	}
	if v.curve != "" {
		_, short, _ := strings.Cut(v.curve, "/")
		values["{curve}"] = short
	}
	blockFamily := ""
	if v.block != nil {
		values["{block}"] = v.block.Name
		blockFamily = v.block.Family
	}
	// fill replaces the placeholders in s. One without a value is removed
	// with the hyphen next to it: "AES-{bits}" becomes "AES" and
	// "{block}-GCM" becomes "GCM". own gives the values that differ for one
	// field: the family of the block instead of its name, the full
	// identifier of the curve instead of its short name.
	fill := func(s string, own map[string]string) string {
		for _, ph := range []string{"{bits}", "{hash}", "{curve}", "{block}"} {
			if !strings.Contains(s, ph) {
				continue
			}
			val, ok := own[ph]
			if !ok {
				val = values[ph]
			}
			if val == "" {
				s = strings.ReplaceAll(s, "-"+ph, "")
				s = strings.ReplaceAll(s, ph+"-", "")
				s = strings.ReplaceAll(s, ph, "")
				continue
			}
			s = strings.ReplaceAll(s, ph, val)
		}
		return s
	}
	assetType := spec.AssetType
	if assetType == "" {
		assetType = AssetAlgorithm
	}
	p := Properties{
		Name:             fill(spec.Name, nil),
		AssetType:        assetType,
		Family:           fill(spec.Family, map[string]string{"{block}": blockFamily}),
		Primitive:        spec.Primitive,
		Mode:             spec.Mode,
		Padding:          spec.Padding,
		Functions:        union(nil, spec.Functions),
		Curve:            fill(spec.Curve, map[string]string{"{curve}": v.curve}),
		Param:            fill(spec.Param, nil),
		Identifier:       spec.Identifier,
		Protocol:         spec.Protocol,
		Quantum:          spec.Quantum,
		NISTQuantumLevel: spec.NISTQuantumLevel,
	}
	// Security-relevant: this is the only place where the weakness of an
	// argument reaches the asset. Only "hash", "block" and "curve" are
	// handled, and the generator refuses any other kind in Inherit. A new
	// kind must be added in both places.
	notices := append([]Notice(nil), spec.Notices...)
	for _, kind := range spec.Inherit {
		switch {
		case kind == "hash" && v.hash != nil:
			notices = append(notices, v.hash.Notices...)
		case kind == "block" && v.block != nil:
			notices = append(notices, v.block.Notices...)
		case kind == "curve":
			notices = append(notices, v.curveNotices...)
		}
	}
	p.Notices = sortNotices(notices)
	p.Status = worstStatus(p.Notices)
	return p
}

// union returns the sorted union of two lists.
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range [][]string{a, b} {
		for _, s := range l {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}
