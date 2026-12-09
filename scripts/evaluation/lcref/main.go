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

// Command lcref runs google/licensecheck (the engine of pkg.go.dev) on the
// license files at the root of each component, as an independent second
// detector for the evaluation in docs/reliability.md.
//
// Input (stdin): lines "component<TAB>dir". Output (stdout): one JSON object
// per license file.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/licensecheck"
)

// licenseFile matches the names of the license files at the root of a
// component. Keep the same as LICENSE_FILE in
// scripts/evaluation/evaluate_aggregate.py: both detectors must read the
// same files.
var licenseFile = regexp.MustCompile(`(?i)^(un)?licen[cs]e([-._].*)?$|^copying([-._].*)?$|^[a-z0-9]+[-_.]licen[cs]e(\.[a-z]+)?$`)

type result struct {
	Component string   `json:"component"`
	File      string   `json:"file"`
	IDs       []string `json:"ids"`
	Percent   float64  `json:"percent"`
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		comp, dir, ok := strings.Cut(sc.Text(), "\t")
		if !ok {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !licenseFile.MatchString(e.Name()) {
				continue
			}
			p := filepath.Join(dir, e.Name())
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			cov := licensecheck.Scan(b)
			r := result{Component: comp, File: p, Percent: cov.Percent}
			seen := map[string]bool{}
			for _, m := range cov.Match {
				if !seen[m.ID] {
					seen[m.ID] = true
					r.IDs = append(r.IDs, m.ID)
				}
			}
			enc.Encode(r)
		}
	}
}
