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
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

func TestReadGGUF(t *testing.T) {
	kvs := []fx.KV{
		{Key: "general.architecture", Value: "llama"},
		{Key: "general.license", Value: "apache-2.0"},
		{Key: "general.tags", Value: []string{"text-generation", "gguf"}},
		{Key: "general.quantization_version", Value: uint32(2)},
		{Key: "general.experimental", Value: true},
		{Key: "general.score", Value: float32(0.5)},
		{Key: "llama.context_length", Value: uint32(4096)},
		{Key: "tokenizer.ggml.tokens", Value: []string{"a", "b", "c"}},
	}
	want := map[string]any{
		"general.architecture":         "llama",
		"general.license":              "apache-2.0",
		"general.tags":                 []any{"text-generation", "gguf"},
		"general.quantization_version": uint64(2),
		"general.experimental":         true,
		"general.score":                0.5,
	}
	for _, tc := range []struct {
		name    string
		order   binary.ByteOrder
		version uint32
	}{
		{"v3", binary.LittleEndian, 3},
		{"v2", binary.LittleEndian, 2},
		{"v1", binary.LittleEndian, 1},
		{"v3 big-endian", binary.BigEndian, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := ReadGGUF(bytes.NewReader(fx.GGUFWith(tc.order, tc.version, kvs...)))
			if err != nil {
				t.Fatal(err)
			}
			if g.Version != tc.version || g.BigEndian != (tc.order == binary.BigEndian) || g.TensorCount != 1 || g.KeyCount != uint64(len(kvs)) {
				t.Errorf("header %+v", g)
			}
			if !reflect.DeepEqual(g.General, want) {
				t.Errorf("general keys\ngot  %#v\nwant %#v", g.General, want)
			}
		})
	}
}

func TestReadGGUFLimits(t *testing.T) {
	le := binary.LittleEndian
	header := func(keys uint64, rest ...[]byte) []byte {
		var b bytes.Buffer
		b.WriteString("GGUF")
		binary.Write(&b, le, uint32(3))
		binary.Write(&b, le, uint64(1))
		binary.Write(&b, le, keys)
		for _, r := range rest {
			b.Write(r)
		}
		return b.Bytes()
	}
	u32 := func(v uint32) []byte { b := make([]byte, 4); le.PutUint32(b, v); return b }
	u64 := func(v uint64) []byte { b := make([]byte, 8); le.PutUint64(b, v); return b }
	key := func(k string) []byte { return append(u64(uint64(len(k))), k...) }

	long := strings.Repeat("x", maxGGUFValue+10)
	g, err := ReadGGUF(bytes.NewReader(fx.GGUF(fx.KV{Key: "general.license", Value: long})))
	if err != nil || len(g.StringValue("general.license")) != maxGGUFValue || !reflect.DeepEqual(g.Truncated, []string{"general.license"}) {
		t.Errorf("a long value is cut: err %v, truncated %q", err, g.Truncated)
	}
	many := make([]string, maxGGUFArrayItems+5)
	g, err = ReadGGUF(bytes.NewReader(fx.GGUF(fx.KV{Key: "general.tags", Value: many})))
	if err != nil || len(g.General["general.tags"].([]any)) != maxGGUFArrayItems {
		t.Errorf("a long array is cut: err %v", err)
	}

	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"not GGUF", []byte("GGML...."), "not a GGUF file"},
		{"empty", nil, "not a GGUF file"},
		{"version 9", append([]byte("GGUF"), u32(9)...), "unsupported GGUF version"},
		{"too many keys", header(maxGGUFKeys + 1), "more than"},
		{"string too long", header(1, key("general.x"), u32(8), u64(maxGGUFString+1)), "longer than"},
		{"array too long", header(1, key("general.x"), u32(9), u32(8), u64(maxGGUFArrayLen+1)), "longer than"},
		{"header too long", header(1, key("tokenizer.x"), u32(9), u32(10), u64(maxGGUFHeader/8+1)), "longer than"},
		{"unknown type", header(1, key("general.x"), u32(99)), "unknown GGUF value type"},
		{"cut short", header(2, key("general.x"), u32(8), u64(100), []byte("abc")), "unexpected EOF"},
		{"nested arrays", header(1, key("general.x"),
			u32(9), u32(9), u64(1), u32(9), u64(1), u32(9), u64(1), u32(9), u64(1), u32(8), u64(0)), "nested"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadGGUF(bytes.NewReader(tc.data))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v, want %q", err, tc.want)
			}
		})
	}
}

// TestReadGGUFKeptBudget checks that the values kept of one file are
// bounded as a whole. The limit of items kept of an array is per level, so
// arrays in arrays could otherwise keep 64 x 64 x 64 x 64 values of one key.
func TestReadGGUFKeptBudget(t *testing.T) {
	le := binary.LittleEndian
	file := func(keys int, write func(b *bytes.Buffer)) []byte {
		var b bytes.Buffer
		b.WriteString("GGUF")
		binary.Write(&b, le, uint32(3))
		binary.Write(&b, le, uint64(1))
		binary.Write(&b, le, uint64(keys))
		write(&b)
		return b.Bytes()
	}
	str := func(b *bytes.Buffer, s string) {
		binary.Write(b, le, uint64(len(s)))
		b.WriteString(s)
	}
	// One key: arrays of 64 arrays, four deep, with 64 bytes at the end.
	nested := file(1, func(b *bytes.Buffer) {
		str(b, "general.x")
		binary.Write(b, le, uint32(ggufArray))
		var level func(depth int)
		level = func(depth int) {
			if depth == maxGGUFDepth-1 {
				binary.Write(b, le, uint32(ggufUint8))
				binary.Write(b, le, uint64(maxGGUFArrayItems))
				b.Write(make([]byte, maxGGUFArrayItems))
				return
			}
			binary.Write(b, le, uint32(ggufArray))
			binary.Write(b, le, uint64(maxGGUFArrayItems))
			for i := 0; i < maxGGUFArrayItems; i++ {
				level(depth + 1)
			}
		}
		level(0)
	})
	// Many keys, each with a string of the longest kept length.
	long := strings.Repeat("x", maxGGUFValue)
	strings100 := file(100, func(b *bytes.Buffer) {
		for i := 0; i < 100; i++ {
			str(b, fmt.Sprintf("general.text.%d", i))
			binary.Write(b, le, uint32(ggufString))
			str(b, long)
		}
	})
	for name, data := range map[string][]byte{"arrays in arrays": nested, "long strings": strings100} {
		g, err := ReadGGUF(bytes.NewReader(data))
		if err == nil || !strings.Contains(err.Error(), "more general.* metadata than is kept") {
			t.Errorf("%s (%d bytes): error %v, %d keys kept", name, len(data), err, len(g.General))
		}
	}

	// The same data under keys that are not kept is skipped, as before.
	skipped := bytes.Replace(nested, []byte("general.x"), []byte("another.x"), 1)
	if g, err := ReadGGUF(bytes.NewReader(skipped)); err != nil || len(g.General) != 0 {
		t.Errorf("arrays in arrays under a key that is not kept: %v", err)
	}
	// A header of the usual size is far below the limits.
	var kvs []fx.KV
	for i := 0; i < 200; i++ {
		kvs = append(kvs, fx.KV{Key: fmt.Sprintf("general.dataset.%d.name", i), Value: "Example data"})
	}
	kvs = append(kvs, fx.KV{Key: "general.languages", Value: make([]string, 200)})
	if g, err := ReadGGUF(bytes.NewReader(fx.GGUF(kvs...))); err != nil || len(g.General) != 201 || !reflect.DeepEqual(g.Truncated, []string{"general.languages"}) {
		t.Errorf("a header with 201 general keys: %v", err)
	}
}

func FuzzReadGGUF(f *testing.F) {
	f.Add(fx.GGUF(fx.KV{Key: "general.license", Value: "mit"}, fx.KV{Key: "general.tags", Value: []string{"a"}}))
	f.Add(fx.GGUFWith(binary.BigEndian, 3, fx.KV{Key: "general.base_model.count", Value: uint32(1)}))
	f.Add(fx.GGUFWith(binary.LittleEndian, 1, fx.KV{Key: "general.score", Value: float32(1)}))
	f.Fuzz(func(t *testing.T, data []byte) {
		g, err := ReadGGUF(bytes.NewReader(data))
		if err == nil && g == nil {
			t.Fatal("no header and no error")
		}
		if err == nil {
			g.baseModels()
			// What is kept is bounded, whatever the file says.
			var count func(v any) int
			count = func(v any) int {
				n := 1
				if items, ok := v.([]any); ok {
					for _, item := range items {
						n += count(item)
					}
				}
				return n
			}
			kept := 0
			for _, v := range g.General {
				kept += 1 + count(v)
			}
			if kept > maxGGUFKept {
				t.Fatalf("%d values kept, more than %d", kept, maxGGUFKept)
			}
		}
	})
}

func TestReadSafetensors(t *testing.T) {
	data := fx.Safetensors(map[string]string{"format": "pt", "license": "apache-2.0"})
	st, err := ReadSafetensors(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if st.Tensors != 1 || !reflect.DeepEqual(st.Metadata, map[string]string{"format": "pt", "license": "apache-2.0"}) {
		t.Errorf("header %+v", st)
	}

	le := func(n uint64, rest string) []byte {
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, n)
		return append(b, rest...)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"short", []byte{1, 2}},
		{"length past the end", le(1000, "{}")},
		{"length too large", le(maxSafetensorsHeader+1, "{}")},
		{"not an object", le(2, "[]")},
		{"not JSON", le(3, "{x}")},
		{"metadata not an object", le(18, `{"__metadata__":1}`)},
		{"metadata is a list", le(19, `{"__metadata__":[]}`)},
		{"data after the object", le(4, `{}{}`)},
		{"a value cut short", le(7, `{"a":[}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ReadSafetensors(bytes.NewReader(tc.data), int64(len(tc.data))); !errors.Is(err, errNotSafetensors) {
				t.Errorf("error %v, want %v", err, errNotSafetensors)
			}
		})
	}
	// A size smaller than the length field itself.
	if _, err := ReadSafetensors(bytes.NewReader(le(2, "{}")), 3); !errors.Is(err, errNotSafetensors) {
		t.Errorf("size 3: %v", err)
	}
	// A file that ends inside the header, when the size is not known.
	if _, err := ReadSafetensors(bytes.NewReader(le(50, `{"a":{"dtype":"F32"`)), -1); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("a header cut short: %v", err)
	}
}

// safetensorsFile returns a file with the given header.
func safetensorsFile(header string) []byte {
	b := make([]byte, 8, 8+len(header))
	binary.LittleEndian.PutUint64(b, uint64(len(header)))
	return append(b, header...)
}

// TestReadSafetensorsHeader checks what is counted and kept of a header.
func TestReadSafetensorsHeader(t *testing.T) {
	tensor := `{"dtype":"F32","shape":[1],"data_offsets":[0,4]}`
	read := func(t *testing.T, header string) *Safetensors {
		t.Helper()
		data := safetensorsFile(header)
		st, err := ReadSafetensors(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	t.Run("counts and padding", func(t *testing.T) {
		st := read(t, `{"a":`+tensor+`, "__metadata__":{"format":"pt"}, "b":`+tensor+`}    `)
		if st.Tensors != 2 || !reflect.DeepEqual(st.Metadata, map[string]string{"format": "pt"}) || st.Truncated {
			t.Errorf("%+v", st)
		}
	})
	t.Run("no metadata", func(t *testing.T) {
		for _, header := range []string{`{"a":` + tensor + `}`, `{"__metadata__":null,"a":` + tensor + `}`, `{"__metadata__":{},"a":` + tensor + `}`} {
			if st := read(t, header); st.Tensors != 1 || len(st.Metadata) != 0 || st.Truncated {
				t.Errorf("%s: %+v", header, st)
			}
		}
	})
	t.Run("values that are not strings", func(t *testing.T) {
		st := read(t, `{"__metadata__":{"n":1,"list":["a", {"b":true}],"s":"line\nbreak \u00e9"}}`)
		want := map[string]string{"n": "1", "list": `["a", {"b":true}]`, "s": "line\nbreak é"}
		if !reflect.DeepEqual(st.Metadata, want) || st.Truncated {
			t.Errorf("got %q, want %q", st.Metadata, want)
		}
	})
	t.Run("a key given twice", func(t *testing.T) {
		st := read(t, `{"__metadata__":{"license":"mit","license":"apache-2.0"},"__metadata__":{"license":"other","license":"cc-by-4.0"}}`)
		if !reflect.DeepEqual(st.Metadata, map[string]string{"license": "cc-by-4.0"}) || st.Tensors != 0 {
			t.Errorf("%+v", st)
		}
	})
	t.Run("long values and many entries", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`{"__metadata__":{`)
		// More entries than are kept, the first by key last in the file.
		for i := 3*maxSafetensorsEntries - 1; i >= 0; i-- {
			fmt.Fprintf(&b, `"k%05d":"v%d",`, i, i)
		}
		// A long value made of escapes: 6 bytes of JSON for each character.
		fmt.Fprintf(&b, `"k00000":"%s","k00001":%q,"k00002":[%s0]}}`,
			strings.Repeat(`\u00e9`, 3*maxSafetensorsValue), strings.Repeat("é", 3*maxSafetensorsValue), strings.Repeat("0,", 3*maxSafetensorsValue))
		st := read(t, b.String())
		if len(st.Metadata) != maxSafetensorsEntries || !st.Truncated {
			t.Fatalf("%d entries, truncated %v", len(st.Metadata), st.Truncated)
		}
		for i := 0; i < maxSafetensorsEntries; i++ {
			key := fmt.Sprintf("k%05d", i)
			v, ok := st.Metadata[key]
			switch {
			case !ok:
				t.Fatalf("%s is not kept", key)
			case i < 2 && v != strings.Repeat("é", maxSafetensorsValue/2):
				t.Errorf("%s: %d bytes kept, %.20q...", key, len(v), v)
			case i == 2 && v != "["+strings.Repeat("0,", maxSafetensorsValue/2)[:maxSafetensorsValue-1]:
				t.Errorf("%s: %d bytes kept, %.20q...", key, len(v), v)
			case i > 2 && v != fmt.Sprintf("v%d", i):
				t.Errorf("%s = %q", key, v)
			}
		}
	})
}

// meter reads from r and, when most of the data has been read, notes how
// much memory is in use.
type meter struct {
	r        io.Reader
	read, at int
	inUse    uint64
}

func (m *meter) Read(p []byte) (int, error) {
	if m.inUse == 0 && m.read >= m.at {
		runtime.GC()
		var st runtime.MemStats
		runtime.ReadMemStats(&st)
		m.inUse = st.HeapAlloc
	}
	n, err := m.r.Read(p)
	m.read += n
	return n, err
}

// TestReadSafetensorsManyEntries checks that a header is read as a stream:
// its entries are counted and dropped, so a header of very many small
// entries does not need memory for all of them.
func TestReadSafetensorsManyEntries(t *testing.T) {
	const entries = 400_000
	var b strings.Builder
	b.WriteString(`{"__metadata__":{"format":"pt"}`)
	for i := 0; i < entries; i++ {
		fmt.Fprintf(&b, `,"%x":0`, i)
	}
	b.WriteString("}")
	data := safetensorsFile(b.String())
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	m := &meter{r: bytes.NewReader(data), at: len(data) * 9 / 10}
	st, err := ReadSafetensors(m, int64(len(data)))
	if err != nil || st.Tensors != entries || st.Metadata["format"] != "pt" {
		t.Fatalf("%+v, %v", st, err)
	}
	// Holding the header alone would take len(data) bytes, and holding its
	// entries many times that.
	if grown := int64(m.inUse) - int64(before.HeapAlloc); grown > int64(len(data))/4 {
		t.Errorf("with 9/10 of a header of %d bytes read, %d bytes more are in use", len(data), grown)
	}
}

func FuzzReadSafetensors(f *testing.F) {
	f.Add(fx.Safetensors(map[string]string{"format": "pt"}))
	f.Add(fx.Safetensors(nil))
	f.Fuzz(func(t *testing.T, data []byte) {
		st, err := ReadSafetensors(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		if st.Tensors < 0 || len(st.Metadata) > maxSafetensorsEntries {
			t.Fatalf("%d tensors, %d metadata entries", st.Tensors, len(st.Metadata))
		}
		for k, v := range st.Metadata {
			if len(k) > maxSafetensorsValue || len(v) > maxSafetensorsValue || !utf8.ValidString(k) || !utf8.ValidString(v) {
				t.Fatalf("metadata %q: %d bytes kept of the key and %d of the value", k, len(k), len(v))
			}
		}
	})
}

func TestParseCard(t *testing.T) {
	yes := true
	for _, tc := range []struct {
		name   string
		readme string
		want   *Card
		err    string
	}{
		{"string", "---\nlicense: apache-2.0\n---\n# Model", &Card{License: []string{"apache-2.0"}}, ""},
		{"list and fields", "---\nlicense:\n- mit\n- apache-2.0\nlicense_name: example\nlicense_link: LICENSE\nbase_model:\n- org/a\n- org/b\nbase_model_relation: merge\n---\n",
			&Card{License: []string{"mit", "apache-2.0"}, LicenseName: []string{"example"}, LicenseLink: []string{"LICENSE"},
				BaseModel: []string{"org/a", "org/b"}, BaseModelRelation: []string{"merge"}}, ""},
		{"CRLF and BOM", "\xef\xbb\xbf---\r\nlicense: mit\r\n---\r\n", &Card{License: []string{"mit"}}, ""},
		// As the Hub reads it: blank lines may come first, the block ends
		// at a line "---" only, and that line may end in blanks.
		{"blank lines first", "\n\n  \n---\nlicense: mit\n---\n# Model", &Card{License: []string{"mit"}}, ""},
		{"blank lines and CRLF first", "\xef\xbb\xbf\r\n\r\n---\r\nlicense: mit\r\n---\r\n", &Card{License: []string{"mit"}}, ""},
		{"blanks after the closing line", "---\nlicense: mit\n--- \t\n", &Card{License: []string{"mit"}}, ""},
		{"three dots do not close", "---\nlicense: mit\n...\n# Model\n", nil, "no closing"},
		{"text first", "Model\n---\nlicense: mit\n---\n", nil, "no YAML front matter"},
		{"closing line with text", "---\nlicense: mit\n--- end\n", nil, "no closing"},
		{"gated", "---\nextra_gated_prompt: agree\nextra_gated_eu_disallowed: true\n---\n",
			&Card{Gated: []string{"extra_gated_prompt", "extra_gated_eu_disallowed"}, EUDisallowed: &yes}, ""},
		{"empty", "---\n---\n", &Card{}, ""},
		{"null and nested values ignored", "---\nlicense: null\nlicense_name: {a: b}\n---\n", &Card{}, ""},
		{"aliases are not expanded", "---\na: &x [mit, mit]\nb: &y [*x, *x]\nlicense: *y\n---\n", &Card{}, ""},
		{"no front matter", "# Model\n\nlicense: mit\n", nil, "no YAML front matter"},
		{"not closed", "---\nlicense: mit\n", nil, "no closing"},
		{"not a mapping", "---\n- a\n---\n", nil, "not a mapping"},
		{"bad YAML", "---\nlicense: [\n---\n", nil, "front matter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := ParseCard([]byte(tc.readme))
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Errorf("error %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(c, tc.want) {
				t.Errorf("got  %+v\nwant %+v", c, tc.want)
			}
		})
	}
}

// TestParseCardLong checks the limit on the front matter: embedding models
// keep benchmark results there (model-index), close to 500 KB of them, and
// their license must still be read.
func TestParseCardLong(t *testing.T) {
	result := "  - task:\n      type: Retrieval\n    dataset:\n      name: MTEB Example\n    metrics:\n    - type: ndcg_at_10\n      value: 51.2\n"
	card := func(size int) []byte {
		b := []byte("---\nlicense: mit\nmodel-index:\n- name: example\n  results:\n")
		for len(b) < size {
			b = append(b, result...)
		}
		return append(b, "---\n# Model\n"...)
	}
	c, err := ParseCard(card(600 << 10))
	if err != nil || c == nil || !reflect.DeepEqual(c.License, []string{"mit"}) {
		t.Errorf("a front matter of 600 KiB: %+v, %v", c, err)
	}
	if _, err := ParseCard(card(maxCardFrontMatter + 1)); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("a front matter over the limit: error %v", err)
	}
}

func FuzzParseCard(f *testing.F) {
	f.Add([]byte("---\nlicense: apache-2.0\nbase_model: [a, b]\nextra_gated_eu_disallowed: true\n---\n"))
	f.Add([]byte("---\na: &x [1, 2]\nb: [*x, *x]\n---\n"))
	f.Add([]byte("---\r\nlicense:\r\n  - mit\r\n...\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := ParseCard(data)
		if err == nil && c == nil {
			t.Fatal("no card and no error")
		}
	})
}

func TestTextRole(t *testing.T) {
	for _, tc := range []struct{ name, role, covers string }{
		{"LICENSE", "license", ""},
		{"LICENSE.md", "license", ""},
		{"License.txt", "license", ""},
		{"LICENCE", "license", ""},
		{"LICENSE-MODEL", "license", "model"},
		{"LICENSE-CODE", "license", "code"},
		{"code_license.txt", "license", "code"},
		{"LICENSE-SOFTWARE", "license", "code"},
		// "code" inside another word says nothing about what is covered.
		{"LICENSE-encoder", "license", ""},
		{"CODELLAMA_LICENSE", "license", ""},
		// A product prefix alone cannot establish which weights are covered.
		{"CODESTRAL_MODEL_LICENSE", "license", ""},
		{"MODEL_LICENSE", "license", "model"},
		{"LICENSE.OpenMDW-1.1", "license", ""},
		{"COPYING", "license", ""},
		{"NOTICE", "notice", ""},
		{"NOTICE.txt", "notice", ""},
		{"USE_POLICY.md", "use-policy", ""},
		{"Acceptable-Use-Policy.md", "use-policy", ""},
		// Documents are listed as not read, not skipped (scanEntry).
		{"LICENSE.pdf", "license", ""},
		{"Model-License.HTML", "license", "model"},
		{"license_check.py", "", ""},
		{"licenses.json", "", ""},
		{"README.md", "", ""},
		{"model.safetensors", "", ""},
	} {
		role, covers, ok := textRole(tc.name)
		if role != tc.role || covers != tc.covers || ok != (tc.role != "") {
			t.Errorf("textRole(%q) = %q, %q, %v; want %q, %q", tc.name, role, covers, ok, tc.role, tc.covers)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, tc := range []struct {
		dir, p string
		want   bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/b/c", true},
		{"/a/b", "/a/bc", false},
		{"/a/b", "/a", false},
		{"/a/b", "/a/b/../c", false},
		{"/a/b", "/a/b/..c", true},
	} {
		if got := within(tc.dir, tc.p); got != tc.want {
			t.Errorf("within(%q, %q) = %v", tc.dir, tc.p, got)
		}
	}
}

// Vary the stem and the extension independently. Extra words must never
// promote a helper or a disclaimer into model terms.
func TestModelLicenseFilenameScope(t *testing.T) {
	var stems []string
	for _, scope := range []string{"model", "models", "weight", "weights"} {
		for _, sep := range []string{"-", "_", ".", " "} {
			for _, license := range []string{"license", "licence"} {
				stems = append(stems, license+sep+scope, scope+sep+license)
			}
		}
	}
	for _, stem := range stems {
		for _, ext := range []string{"", ".txt", ".MD", ".rst", ".markdown"} {
			name := strings.ToUpper(stem) + ext
			role, covers, ok := textRole(name)
			// .model is a data extension, even on a file called LICENSE.model.
			if strings.HasSuffix(name, ".MODEL") {
				if ok {
					t.Errorf("treated data file %q as text", name)
				}
				continue
			}
			if !ok || role != RoleLicense || covers != CoversModel {
				t.Fatalf("expected explicit model scope for %q, got %q", name, covers)
			}
			for _, other := range []string{
				"not-for-" + name, "third_party_" + name, stem + "-server" + ext,
				stem + "-tools" + ext, name + ".bak", stem + "-CODE" + ext,
			} {
				if _, covers, ok := textRole(other); !ok || covers == CoversModel {
					t.Fatalf("ambiguous %q: recognized=%t covers=%q", other, ok, covers)
				}
			}
		}
	}
}
