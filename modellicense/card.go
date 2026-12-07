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

package modellicense

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Card is what the scanner reads from a model card: the YAML front matter
// of README.md (https://github.com/huggingface/hub-docs/blob/main/modelcard.md).
type Card struct {
	License           []string `json:"license,omitempty"`
	LicenseName       []string `json:"license_name,omitempty"`
	LicenseLink       []string `json:"license_link,omitempty"`
	BaseModel         []string `json:"base_model,omitempty"`
	BaseModelRelation []string `json:"base_model_relation,omitempty"`
	// Gated lists the extra_gated_* fields, which ask for details or
	// consent before the Hub gives access.
	Gated []string `json:"gated,omitempty"`
	// EUDisallowed is the value of extra_gated_eu_disallowed, if set. The
	// Hub uses it to refuse access from the EU; it is not reliable either
	// way (Llama 4 excludes EU companies from its multimodal models without
	// it).
	EUDisallowed *bool `json:"eu_disallowed,omitempty"`
}

// Limits of the model card reader.
const (
	// Bytes of YAML given to the parser: as much as a model card may hold
	// (maxCardFile). Embedding models keep their benchmark results in the
	// front matter (model-index), close to 500 KB of it.
	maxCardFrontMatter = 1 << 20
	maxCardValues      = 64      // values kept of one field
	maxCardValue       = 4 << 10 // bytes kept of one value
)

var errNoFrontMatter = errors.New("no YAML front matter")

// frontMatter returns the YAML block at the start of a model card: the
// lines between a first line "---" and the next line "---". Blank lines
// may come before the block, and a line "..." does not end it. This follows
// the pattern of the Hub's own library (REGEX_YAML_BLOCK in
// huggingface_hub), so the scanner reads the block that the Hub reads. One
// difference: blanks after the first "---" are accepted here.
//
// A block longer than maxCardFrontMatter is refused, so the YAML parser
// never gets more.
func frontMatter(readme []byte) ([]byte, error) {
	b := bytes.TrimPrefix(readme, []byte("\xef\xbb\xbf"))
	b = bytes.TrimLeft(b, " \t\r\n")
	first, rest, ok := bytes.Cut(b, []byte("\n"))
	if !ok || string(bytes.TrimRight(first, " \t\r")) != "---" {
		return nil, errNoFrontMatter
	}
	off := 0
	for off < len(rest) {
		line, _, _ := bytes.Cut(rest[off:], []byte("\n"))
		if string(bytes.TrimRight(line, " \t\r")) == "---" {
			if off > maxCardFrontMatter {
				break
			}
			return rest[:off], nil
		}
		off += len(line) + 1
	}
	if off > maxCardFrontMatter {
		return nil, fmt.Errorf("front matter is longer than %d bytes", maxCardFrontMatter)
	}
	return nil, errors.New("front matter has no closing ---")
}

// ParseCard reads the license fields from the front matter of a model
// card. Only scalar values are used.
func ParseCard(readme []byte) (*Card, error) {
	fm, err := frontMatter(readme)
	if err != nil {
		return nil, err
	}
	// Decode into a yaml.Node, never into a map or a struct. A Node keeps
	// an alias as an alias, so a card cannot grow by expansion (the
	// "billion laughs" attack). The cost: a value given as an alias
	// ("license: *x") or by a merge key is not read.
	var doc yaml.Node
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		return nil, fmt.Errorf("front matter: %v", err)
	}
	c := &Card{}
	if len(doc.Content) == 0 {
		return c, nil // empty front matter
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil, errors.New("front matter is not a mapping")
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode {
			continue
		}
		switch key := k.Value; {
		case key == "license":
			c.License = scalars(v)
		case key == "license_name":
			c.LicenseName = scalars(v)
		case key == "license_link":
			c.LicenseLink = scalars(v)
		case key == "base_model":
			c.BaseModel = scalars(v)
		case key == "base_model_relation":
			c.BaseModelRelation = scalars(v)
		case strings.HasPrefix(key, "extra_gated_"):
			if len(c.Gated) < maxCardValues {
				c.Gated = append(c.Gated, cutUTF8(key, maxCardValue))
			}
			if key == "extra_gated_eu_disallowed" && v.Kind == yaml.ScalarNode {
				var b bool
				if v.Decode(&b) == nil {
					c.EUDisallowed = &b
				}
			}
		}
	}
	return c, nil
}

// scalars returns a scalar, or the scalars of a sequence, as strings.
func scalars(n *yaml.Node) []string {
	var nodes []*yaml.Node
	switch n.Kind {
	case yaml.ScalarNode:
		nodes = []*yaml.Node{n}
	case yaml.SequenceNode:
		nodes = n.Content
	}
	var out []string
	for _, s := range nodes {
		if s.Kind != yaml.ScalarNode || s.Tag == "!!null" || len(out) == maxCardValues {
			continue
		}
		if v := strings.TrimSpace(s.Value); v != "" {
			out = append(out, cutUTF8(v, maxCardValue))
		}
	}
	return out
}
