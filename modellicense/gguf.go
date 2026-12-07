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
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"
)

// GGUF is what the scanner reads from the header of a GGUF file
// (https://github.com/ggml-org/ggml/blob/master/docs/gguf.md): the version,
// the counts, and the metadata keys that start with "general.". It stops
// before the tensor information and never reads tensor data.
type GGUF struct {
	Version     uint32 `json:"version"`
	BigEndian   bool   `json:"big_endian,omitempty"`
	TensorCount uint64 `json:"tensor_count"`
	KeyCount    uint64 `json:"key_count"`
	// General holds the general.* keys: strings (cut at maxGGUFValue bytes),
	// numbers, booleans, and arrays as lists of at most maxGGUFArrayItems
	// values. An array in an array is a list in a list.
	General map[string]any `json:"general,omitempty"`
	// Truncated lists the general.* keys whose value was cut: a string or
	// an array, at any level.
	Truncated []string `json:"truncated,omitempty"`
}

// Limits of the GGUF reader. Every count and every length read from the
// file is checked against one of them before it is used.
const (
	// maxGGUFHeader: bytes parsed from one file. Real headers, tokenizer
	// included, are a few megabytes. A longer header is an error.
	maxGGUFHeader = 64 << 20
	// maxGGUFKeys is checked before the first key is read.
	maxGGUFKeys = 1 << 16
	// maxGGUFKeyLen: a longer key is an error, not a cut.
	maxGGUFKeyLen = 1 << 16
	// maxGGUFString and maxGGUFArrayLen: lengths no real file has. Data
	// that is skipped is never held, so they do not bound memory; they
	// keep the sums in take from overflowing.
	maxGGUFString   = 16 << 20
	maxGGUFArrayLen = 1 << 24
	// maxGGUFDepth bounds the recursion of value.
	maxGGUFDepth = 4
	// maxGGUFValue and maxGGUFArrayItems: what is kept of one general.*
	// string, and of one array at each level.
	maxGGUFValue      = 64 << 10
	maxGGUFArrayItems = 64
	// maxGGUFKept and maxGGUFKeptBytes: what is kept of one file, all
	// general.* keys together. Every kept value counts, items of arrays
	// included, so arrays in arrays cannot multiply. A file with more is
	// an error: it is reported as not read, which needs review.
	maxGGUFKept      = 4096
	maxGGUFKeptBytes = 4 << 20
	// ggufBuffer is the size of the read buffer.
	ggufBuffer = 64 << 10
)

// GGUF value types.
const (
	ggufUint8 uint32 = iota
	ggufInt8
	ggufUint16
	ggufInt16
	ggufUint32
	ggufInt32
	ggufFloat32
	ggufBool
	ggufString
	ggufArray
	ggufUint64
	ggufInt64
	ggufFloat64
)

var errNotGGUF = errors.New("not a GGUF file")

type ggufReader struct {
	r       *bufio.Reader
	order   binary.ByteOrder
	version uint32
	read    int64 // bytes consumed
	// kept and keptBytes count the values and the bytes of keys and
	// strings that go into GGUF.General.
	kept, keptBytes int
	buf             [8]byte
}

// take counts n bytes against maxGGUFHeader before they are read. Callers
// pass at most maxGGUFString, or maxGGUFArrayLen (2^24) times 8, so neither
// the product nor the sum can overflow.
func (g *ggufReader) take(n int64) error {
	g.read += n
	if g.read > maxGGUFHeader {
		return fmt.Errorf("GGUF header is longer than %d bytes", maxGGUFHeader)
	}
	return nil
}

// keepValue counts one kept value, and n bytes of a key or a string,
// against what is kept of one file.
func (g *ggufReader) keepValue(n int) error {
	g.kept++
	g.keptBytes += n
	if g.kept > maxGGUFKept || g.keptBytes > maxGGUFKeptBytes {
		return fmt.Errorf("GGUF header holds more general.* metadata than is kept of one file (%d values, %d bytes)", maxGGUFKept, maxGGUFKeptBytes)
	}
	return nil
}

func (g *ggufReader) fixed(n int) ([]byte, error) {
	if err := g.take(int64(n)); err != nil {
		return nil, err
	}
	b := g.buf[:n]
	if _, err := io.ReadFull(g.r, b); err != nil {
		return nil, unexpected(err)
	}
	return b, nil
}

func (g *ggufReader) u32() (uint32, error) {
	b, err := g.fixed(4)
	if err != nil {
		return 0, err
	}
	return g.order.Uint32(b), nil
}

func (g *ggufReader) u64() (uint64, error) {
	b, err := g.fixed(8)
	if err != nil {
		return 0, err
	}
	return g.order.Uint64(b), nil
}

// length reads a count or a string length: 32 bits in version 1, 64 bits
// after.
func (g *ggufReader) length() (uint64, error) {
	if g.version == 1 {
		v, err := g.u32()
		return uint64(v), err
	}
	return g.u64()
}

// str reads a string and keeps at most keep bytes of it; keep is 0 to skip
// it. The rest is read and dropped, and truncated is true. Only the kept
// bytes are allocated. A cut never splits a character.
func (g *ggufReader) str(keep int) (s string, truncated bool, err error) {
	n, err := g.length()
	if err != nil {
		return "", false, err
	}
	if n > maxGGUFString {
		return "", false, fmt.Errorf("GGUF string of %d bytes is longer than %d", n, maxGGUFString)
	}
	if err := g.take(int64(n)); err != nil {
		return "", false, err
	}
	k := int(n)
	if k > keep {
		k = keep
	}
	b := make([]byte, k)
	if _, err := io.ReadFull(g.r, b); err != nil {
		return "", false, unexpected(err)
	}
	if rest := int64(n) - int64(k); rest > 0 {
		if _, err := io.CopyN(io.Discard, g.r, rest); err != nil {
			return "", false, unexpected(err)
		}
		truncated = true
		// Do not cut a character in two.
		for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
			if utf8.RuneStart(b[i]) {
				if !utf8.FullRune(b[i:]) {
					b = b[:i]
				}
				break
			}
		}
	}
	return strings.ToValidUTF8(string(b), "�"), truncated, nil
}

var ggufScalarSize = map[uint32]int{
	ggufUint8: 1, ggufInt8: 1, ggufBool: 1,
	ggufUint16: 2, ggufInt16: 2,
	ggufUint32: 4, ggufInt32: 4, ggufFloat32: 4,
	ggufUint64: 8, ggufInt64: 8, ggufFloat64: 8,
}

// value reads a value of type t. When keep is false it is read and
// dropped. truncated is true when a string or an array was cut. Every
// value that is kept is counted (keepValue).
func (g *ggufReader) value(t uint32, keep bool, depth int) (v any, truncated bool, err error) {
	if size, ok := ggufScalarSize[t]; ok {
		b, err := g.fixed(size)
		if err != nil || !keep {
			return nil, false, err
		}
		return g.scalar(t, b), false, g.keepValue(0)
	}
	switch t {
	case ggufString:
		limit := 0
		if keep {
			limit = maxGGUFValue
		}
		s, cut, err := g.str(limit)
		if err != nil || !keep {
			return nil, false, err
		}
		return s, cut, g.keepValue(len(s))
	case ggufArray:
		if depth >= maxGGUFDepth {
			return nil, false, fmt.Errorf("GGUF arrays nested more than %d deep", maxGGUFDepth)
		}
		et, err := g.u32()
		if err != nil {
			return nil, false, err
		}
		n, err := g.length()
		if err != nil {
			return nil, false, err
		}
		if n > maxGGUFArrayLen {
			return nil, false, fmt.Errorf("GGUF array of %d items is longer than %d", n, maxGGUFArrayLen)
		}
		if size, ok := ggufScalarSize[et]; ok && !keep {
			// Skip a numeric array in one step.
			total := int64(n) * int64(size)
			if err := g.take(total); err != nil {
				return nil, false, err
			}
			_, err := io.CopyN(io.Discard, g.r, total)
			return nil, false, unexpected(err)
		}
		var items []any
		for i := uint64(0); i < n; i++ {
			keepItem := keep && i < maxGGUFArrayItems
			item, cut, err := g.value(et, keepItem, depth+1)
			if err != nil {
				return nil, false, err
			}
			if keepItem {
				items = append(items, item)
				truncated = truncated || cut
			}
		}
		if !keep {
			return nil, false, nil
		}
		return items, truncated || n > maxGGUFArrayItems, g.keepValue(0)
	}
	return nil, false, fmt.Errorf("unknown GGUF value type %d", t)
}

func (g *ggufReader) scalar(t uint32, b []byte) any {
	switch t {
	case ggufUint8:
		return uint64(b[0])
	case ggufInt8:
		return int64(int8(b[0]))
	case ggufBool:
		return b[0] != 0
	case ggufUint16:
		return uint64(g.order.Uint16(b))
	case ggufInt16:
		return int64(int16(g.order.Uint16(b)))
	case ggufUint32:
		return uint64(g.order.Uint32(b))
	case ggufInt32:
		return int64(int32(g.order.Uint32(b)))
	case ggufFloat32:
		return finite(float64(math.Float32frombits(g.order.Uint32(b))))
	case ggufUint64:
		return g.order.Uint64(b)
	case ggufInt64:
		return int64(g.order.Uint64(b))
	default: // ggufFloat64
		return finite(math.Float64frombits(g.order.Uint64(b)))
	}
}

// finite keeps a float printable as JSON.
func finite(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Sprint(f)
	}
	return f
}

// ReadGGUF reads the header of a GGUF file from r. It parses at most
// maxGGUFHeader bytes and stops before the tensor table. Its buffer may
// take up to ggufBuffer more bytes from r; those are never looked at.
func ReadGGUF(r io.Reader) (*GGUF, error) {
	g := &ggufReader{r: bufio.NewReaderSize(r, ggufBuffer), order: binary.LittleEndian}
	magic, err := g.fixed(4)
	if err != nil || string(magic) != "GGUF" {
		return nil, errNotGGUF
	}
	b, err := g.fixed(4)
	if err != nil {
		return nil, err
	}
	out := &GGUF{}
	switch le, be := binary.LittleEndian.Uint32(b), binary.BigEndian.Uint32(b); {
	case le >= 1 && le <= 3:
		g.version = le
	case be >= 1 && be <= 3:
		g.version, g.order, out.BigEndian = be, binary.BigEndian, true
	default:
		return nil, fmt.Errorf("unsupported GGUF version %d", le)
	}
	out.Version = g.version
	if out.TensorCount, err = g.length(); err != nil {
		return nil, err
	}
	if out.KeyCount, err = g.length(); err != nil {
		return nil, err
	}
	if out.KeyCount > maxGGUFKeys {
		return nil, fmt.Errorf("GGUF header has %d keys, more than %d", out.KeyCount, maxGGUFKeys)
	}
	for i := uint64(0); i < out.KeyCount; i++ {
		key, cut, err := g.str(maxGGUFKeyLen)
		if err != nil {
			return nil, err
		}
		if cut {
			return nil, fmt.Errorf("GGUF key longer than %d bytes", maxGGUFKeyLen)
		}
		t, err := g.u32()
		if err != nil {
			return nil, err
		}
		keep := strings.HasPrefix(key, "general.")
		if keep {
			if err := g.keepValue(len(key)); err != nil {
				return nil, err
			}
		}
		v, truncated, err := g.value(t, keep, 0)
		if err != nil {
			return nil, fmt.Errorf("GGUF key %q: %v", cutUTF8(key, maxQuote), err)
		}
		if keep {
			if out.General == nil {
				out.General = map[string]any{}
			}
			out.General[key] = v
			if truncated {
				out.Truncated = append(out.Truncated, key)
			}
		}
	}
	return out, nil
}

// StringValue returns a general.* value as a string, or "" if it is absent
// or not a string.
func (g *GGUF) StringValue(key string) string {
	s, _ := g.General[key].(string)
	return s
}

// count returns a general.* value as a count: a whole number of any width
// that is not negative. A writer may store a count signed or unsigned.
func (g *GGUF) count(key string) uint64 {
	switch n := g.General[key].(type) {
	case uint64:
		return n
	case int64:
		if n > 0 {
			return uint64(n)
		}
	}
	return 0
}

// baseModels returns the general.base_model.N.* keys of each base model
// that general.base_model.count counts, at most maxGGUFArrayItems. The
// entry of a base model without any of the keys is empty.
func (g *GGUF) baseModels() []map[string]string {
	n := g.count("general.base_model.count")
	if n > maxGGUFArrayItems {
		n = maxGGUFArrayItems
	}
	var out []map[string]string
	for i := uint64(0); i < n; i++ {
		m := map[string]string{}
		for _, f := range []string{"name", "organization", "version", "repo_url", "doi", "uuid"} {
			if s := g.StringValue(fmt.Sprintf("general.base_model.%d.%s", i, f)); s != "" {
				m[f] = s
			}
		}
		out = append(out, m)
	}
	return out
}
