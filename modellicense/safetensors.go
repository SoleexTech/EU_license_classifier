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
)

// Safetensors is what the scanner reads from the header of a safetensors
// file (https://github.com/huggingface/safetensors): the number of tensors
// and the free-form __metadata__ map. The format has no license key, but
// the metadata is reported because some exporters put one there.
type Safetensors struct {
	HeaderBytes uint64            `json:"header_bytes"`
	Tensors     int               `json:"tensors"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	// Truncated is true when metadata values or entries were left out.
	Truncated bool `json:"truncated,omitempty"`
}

// Limits of the safetensors reader. The format itself limits the header to
// 100 MB.
const (
	maxSafetensorsHeader  = 100_000_000
	maxSafetensorsEntries = 256
	maxSafetensorsValue   = 4 << 10
)

var errNotSafetensors = errors.New("not a safetensors file")

// ReadSafetensors reads the header of a safetensors file of the given size
// from r.
func ReadSafetensors(r io.Reader, size int64) (*Safetensors, error) {
	var lenBuf [8]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, errNotSafetensors
	}
	n := binary.LittleEndian.Uint64(lenBuf[:])
	if n < 2 || n > maxSafetensorsHeader || (size >= 0 && n > uint64(size)-8) {
		return nil, fmt.Errorf("%w: header length %d", errNotSafetensors, n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, unexpected(err)
	}
	if buf[0] != '{' {
		return nil, fmt.Errorf("%w: header is not a JSON object", errNotSafetensors)
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(buf, &header); err != nil {
		return nil, fmt.Errorf("%w: %v", errNotSafetensors, err)
	}
	out := &Safetensors{HeaderBytes: n, Tensors: len(header)}
	raw, ok := header["__metadata__"]
	if !ok {
		return out, nil
	}
	out.Tensors--
	var meta map[string]any
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, fmt.Errorf("%w: __metadata__ is not an object", errNotSafetensors)
	}
	keys := make([]string, 0, len(meta))
	for k := range meta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > maxSafetensorsEntries {
		keys, out.Truncated = keys[:maxSafetensorsEntries], true
	}
	out.Metadata = make(map[string]string, len(keys))
	for _, k := range keys {
		s, ok := meta[k].(string)
		if !ok {
			b, _ := json.Marshal(meta[k]) // the format says strings; keep others as JSON
			s = string(b)
		}
		if len(s) > maxSafetensorsValue {
			s, out.Truncated = cutUTF8(s, maxSafetensorsValue), true
		}
		out.Metadata[cutUTF8(k, maxSafetensorsValue)] = s
	}
	return out, nil
}
