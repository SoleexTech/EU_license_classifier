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
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Safetensors is what the scanner reads from the header of a safetensors
// file (https://github.com/huggingface/safetensors): the number of tensors
// and the free-form __metadata__ map. The format has no license key, but
// the metadata is reported because some exporters put one there.
type Safetensors struct {
	HeaderBytes uint64 `json:"header_bytes"`
	// Tensors counts the entries of the header other than __metadata__.
	Tensors  int               `json:"tensors"`
	Metadata map[string]string `json:"metadata,omitempty"`
	// Truncated is true when metadata values or entries were left out.
	Truncated bool `json:"truncated,omitempty"`
}

// Limits of the safetensors reader.
const (
	// maxSafetensorsHeader is the format's own limit: 100 MB.
	maxSafetensorsHeader = 100_000_000
	// maxSafetensorsEntries: metadata entries kept, the first by key.
	// maxSafetensorsValue: bytes kept of one key and of one value.
	maxSafetensorsEntries = 256
	maxSafetensorsValue   = 4 << 10
)

var errNotSafetensors = errors.New("not a safetensors file")

// ReadSafetensors reads the header of a safetensors file from r. size is
// the size of the file, or negative when it is not known.
//
// The header is JSON of up to 100 MB. It is read as a stream: the entries
// are counted and dropped one by one, and only the kept part of
// __metadata__ is held. So memory follows the largest single value of the
// header, not the number of its entries.
//
// ATTENTION: one value can still be as long as the header. Reading it
// takes a few times its size in memory, for a moment.
func ReadSafetensors(r io.Reader, size int64) (*Safetensors, error) {
	var lenBuf [8]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, errNotSafetensors
	}
	// n comes from the file. Refuse it before anything is read: under 2
	// bytes ("{}"), over the format's limit, or past the end of the file.
	n := binary.LittleEndian.Uint64(lenBuf[:])
	if n < 2 || n > maxSafetensorsHeader || (size >= 0 && (size < 8 || n > uint64(size-8))) {
		return nil, fmt.Errorf("%w: header length %d", errNotSafetensors, n)
	}
	out := &Safetensors{HeaderBytes: n}
	dec := json.NewDecoder(io.LimitReader(r, int64(n)))
	fail := func(err error) (*Safetensors, error) {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			return nil, fmt.Errorf("%w: %v", errNotSafetensors, err)
		}
		return nil, unexpected(err)
	}
	if tok, err := dec.Token(); err != nil {
		return fail(err)
	} else if tok != json.Delim('{') {
		return nil, fmt.Errorf("%w: header is not a JSON object", errNotSafetensors)
	}
	var meta metadata
	var value json.RawMessage // one buffer for every value that is dropped
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return fail(err)
		}
		if key != "__metadata__" {
			out.Tensors++
			if err := dec.Decode(&value); err != nil {
				return fail(err)
			}
			continue
		}
		// The key given twice: the last one counts, as for any JSON object.
		meta = metadata{}
		switch tok, err := dec.Token(); {
		case err != nil:
			return fail(err)
		case tok == nil: // null
		case tok != json.Delim('{'):
			return nil, fmt.Errorf("%w: __metadata__ is not an object", errNotSafetensors)
		default:
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return fail(err)
				}
				if err := dec.Decode(&value); err != nil {
					return fail(err)
				}
				meta.add(k.(string), value)
			}
			if _, err := dec.Token(); err != nil { // the closing brace
				return fail(err)
			}
		}
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return fail(err)
	}
	// Only blank space may follow: writers pad the header with spaces.
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: data after the header object", errNotSafetensors)
	}
	out.Metadata, out.Truncated = meta.kept()
	return out, nil
}

// metadata collects the entries of __metadata__ and keeps the first
// maxSafetensorsEntries by key, each key and value cut at
// maxSafetensorsValue bytes.
type metadata struct {
	entries   []metadataEntry
	truncated bool
}

type metadataEntry struct{ key, value string }

// add adds an entry. raw is the value as JSON; it is not kept.
func (m *metadata) add(key string, raw json.RawMessage) {
	// The format says strings. Another value is kept as its JSON.
	value := string(raw[:min(len(raw), maxSafetensorsValue+1)])
	if len(raw) > 0 && raw[0] == '"' {
		value = jsonString(raw, maxSafetensorsValue+1)
	}
	if len(value) > maxSafetensorsValue {
		value, m.truncated = cutUTF8(value, maxSafetensorsValue), true
	}
	m.entries = append(m.entries, metadataEntry{cutUTF8(key, maxSafetensorsValue), strings.ToValidUTF8(value, "\uFFFD")})
	if len(m.entries) >= 2*maxSafetensorsEntries {
		m.compact()
	}
}

// jsonString decodes raw, a JSON string, and returns at least its first n
// bytes, or all of it. A long string is cut before it is decoded, so that
// only the part that is kept is copied.
func jsonString(raw []byte, n int) string {
	var s string
	// An escape takes at most 6 bytes of JSON for each byte it stands for.
	if cut := 6 * n; len(raw) > cut+1 {
		// A cut inside an escape leaves JSON that does not decode: step
		// back, at most the length of one escape.
		for ; cut > 0; cut-- {
			if json.Unmarshal(append(append(make([]byte, 0, cut+1), raw[:cut]...), '"'), &s) == nil {
				return s
			}
		}
	}
	json.Unmarshal(raw, &s)
	return s
}

// compact sorts the entries by key, keeps the last of those with one key,
// and drops all but the first maxSafetensorsEntries.
func (m *metadata) compact() {
	sort.SliceStable(m.entries, func(i, j int) bool { return m.entries[i].key < m.entries[j].key })
	out := m.entries[:0]
	for i, e := range m.entries {
		if i+1 < len(m.entries) && m.entries[i+1].key == e.key {
			continue
		}
		out = append(out, e)
	}
	if len(out) > maxSafetensorsEntries {
		out, m.truncated = out[:maxSafetensorsEntries], true
	}
	m.entries = out
}

// kept returns the metadata map, nil if the header has none.
func (m *metadata) kept() (map[string]string, bool) {
	if m.entries == nil {
		return nil, m.truncated
	}
	m.compact()
	out := make(map[string]string, len(m.entries))
	for _, e := range m.entries {
		out[e.key] = e.value
	}
	return out, m.truncated
}
