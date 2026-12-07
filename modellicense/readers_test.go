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
	"reflect"
	"strings"
	"testing"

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
	if err != nil || len(g.String("general.license")) != maxGGUFValue || !reflect.DeepEqual(g.Truncated, []string{"general.license"}) {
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
		{"metadata not an object", le(19, `{"__metadata__":1}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ReadSafetensors(bytes.NewReader(tc.data), int64(len(tc.data))); !errors.Is(err, errNotSafetensors) {
				t.Errorf("error %v, want %v", err, errNotSafetensors)
			}
		})
	}
}

func FuzzReadSafetensors(f *testing.F) {
	f.Add(fx.Safetensors(map[string]string{"format": "pt"}))
	f.Add(fx.Safetensors(nil))
	f.Fuzz(func(t *testing.T, data []byte) {
		st, err := ReadSafetensors(bytes.NewReader(data), int64(len(data)))
		if err == nil && st.Tensors < 0 {
			t.Fatalf("%d tensors", st.Tensors)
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
		{"CODESTRAL_MODEL_LICENSE", "license", "model"},
		{"MODEL_LICENSE", "license", "model"},
		{"LICENSE.OpenMDW-1.1", "license", ""},
		{"COPYING", "license", ""},
		{"NOTICE", "notice", ""},
		{"NOTICE.txt", "notice", ""},
		{"USE_POLICY.md", "use-policy", ""},
		{"Acceptable-Use-Policy.md", "use-policy", ""},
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
