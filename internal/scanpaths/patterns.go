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

// Package scanpaths handles the shared path filters of the scanning commands.
package scanpaths

import (
	"regexp"
	"strings"
)

// Patterns matches whole names or paths.
type Patterns []*regexp.Regexp

// Matches reports whether any filter matches path.
func (ignorePaths Patterns) Matches(path string) bool {
	for _, r := range ignorePaths {
		if r.MatchString(path) {
			return true
		}
	}
	return false
}

// Parse compiles the value of -ignore_paths_re. Each expression
// must match the whole of a name or path, so it is compiled as ^(?:p)$:
// with "vendor|vendor_old", both names are skipped.
//
// The value is split at commas, so an expression cannot contain one: "a{1,3}"
// is read as "a{1" and "3}". An empty expression, as in the empty value or
// after a last comma, is left out.
func Parse(value string) (out Patterns, err error) {
	for _, p := range strings.Split(value, ",") {
		if p == "" {
			continue
		}
		// Compile p alone first: "a)|(b" is not an expression, but it would
		// be one between "^(?:" and ")$".
		if _, err := regexp.Compile(p); err != nil {
			return nil, err
		}
		r, err := regexp.Compile("^(?:" + p + ")$")
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
