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
	"fmt"
	"os"
	"sort"

	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

// entryConditions is an entry of conditions.json: the conditions of one
// text, or the key of another entry whose text sets the same ones.
type entryConditions struct {
	Conditions     []modellicense.Condition `json:"conditions,omitempty"`
	ConditionsFrom string                   `json:"conditions_from,omitempty"`
	// Notes are for the reviewer of conditions.json; the catalogue does
	// not hold them.
	Notes string `json:"notes,omitempty"`
}

// addConditions reads conditions.json and adds the conditions to the
// entries. Every entry must be listed, so that none is forgotten, and every
// anchor must be found once, inside one sentence, in every published copy.
func addConditions(path string, entries []modellicense.Entry, texts map[string][][]byte) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var all map[string]entryConditions
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&all); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	byKey := map[string]*modellicense.Entry{}
	for i := range entries {
		byKey[entries[i].Key] = &entries[i]
	}
	var keys []string
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if byKey[k] == nil {
			return fmt.Errorf("%s: %s is not an entry", path, k)
		}
	}
	for i := range entries {
		e := &entries[i]
		ec, ok := all[e.Key]
		if !ok {
			return fmt.Errorf("%s: entry %s is not listed; list it, with an empty list if its text sets no condition", path, e.Key)
		}
		conds := ec.Conditions
		if ec.ConditionsFrom != "" {
			src, ok := all[ec.ConditionsFrom]
			if !ok || src.ConditionsFrom != "" || len(ec.Conditions) > 0 {
				return fmt.Errorf("%s: entry %s: conditions_from %q must name an entry with conditions of its own, and replaces them", path, e.Key, ec.ConditionsFrom)
			}
			conds = src.Conditions
		}
		for j, c := range conds {
			c.Anchor = modellicense.AnchorWords(c.Anchor)
			if err := c.Check(); err != nil {
				return fmt.Errorf("%s: entry %s: condition %d: %v", path, e.Key, j, err)
			}
			if c.Policy != "" && byKey[c.Policy] == nil {
				return fmt.Errorf("%s: entry %s: the policy %s is not an entry", path, e.Key, c.Policy)
			}
			for n, b := range texts[e.Key] {
				count, inSentence := modellicense.CountAnchor(b, c.Anchor)
				switch {
				case count != 1:
					return fmt.Errorf("%s: entry %s: the %s anchor %q is %d times in %s", path, e.Key, c.Type, c.Anchor, count, e.Copies[n].URL)
				case !inSentence:
					return fmt.Errorf("%s: entry %s: the %s anchor %q crosses a sentence end in %s", path, e.Key, c.Type, c.Anchor, e.Copies[n].URL)
				}
			}
			e.Conditions = append(e.Conditions, c)
		}
	}
	return nil
}
