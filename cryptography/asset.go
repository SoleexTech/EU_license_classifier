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
	"fmt"
	"sort"
	"strings"
)

// Asset is an algorithm or protocol with every place it is used.
type Asset struct {
	Properties
	Occurrences []Occurrence `json:"occurrences"`
}

// Group merges findings that describe the same algorithm or protocol into
// assets. Findings that differ only in the functions they perform (encrypt
// and decrypt, say) are one asset; findings with different notices are not.
// The assets are sorted by type and name, and the occurrences of each by
// path, line and column.
func Group(findings []Finding) []Asset {
	index := map[string]int{}
	var assets []Asset
	for _, f := range findings {
		k := key(f.Properties)
		i, ok := index[k]
		if !ok {
			i = len(assets)
			index[k] = i
			p := f.Properties
			p.Functions = append([]string(nil), p.Functions...)
			assets = append(assets, Asset{Properties: p})
		}
		a := &assets[i]
		a.Functions = union(a.Functions, f.Functions)
		a.Occurrences = append(a.Occurrences, f.Occurrence)
	}
	sort.SliceStable(assets, func(i, j int) bool {
		a, b := assets[i], assets[j]
		if a.AssetType != b.AssetType {
			return a.AssetType < b.AssetType
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return key(a.Properties) < key(b.Properties)
	})
	for i := range assets {
		occ := assets[i].Occurrences
		sort.SliceStable(occ, func(x, y int) bool { return occ[x].Before(occ[y]) })
	}
	return assets
}

// key identifies an asset: every property except the functions, which Group
// merges, and the status, which follows from the notices. bomRef hashes this
// string: changing its format changes the bom-ref of every asset.
func key(p Properties) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%s", p.AssetType, p.Name, p.Family, p.Primitive, p.Mode, p.Padding, p.Curve, p.Param, p.Identifier, p.Quantum)
	if p.NISTQuantumLevel != nil {
		fmt.Fprintf(&b, "|L%d", *p.NISTQuantumLevel)
	}
	if pr := p.Protocol; pr != nil {
		fmt.Fprintf(&b, "|%s|%s|%s", pr.Type, pr.Version, strings.Join(pr.Versions, ","))
		if cs := pr.CipherSuite; cs != nil {
			fmt.Fprintf(&b, "|%s", cs.Name)
		}
	}
	for _, n := range p.Notices {
		fmt.Fprintf(&b, "|%s:%s:%s", n.Status, n.Source, n.Text)
	}
	return b.String()
}
