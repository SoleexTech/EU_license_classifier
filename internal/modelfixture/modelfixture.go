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

// Package modelfixture writes tiny model stores for tests: GGUF and
// safetensors files with a header and no real weights, Hugging Face cache
// repositories made of blobs and links, and Ollama stores. The license
// texts come from the corpus or are written for the tests; no real model
// license text is committed.
package modelfixture

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SoleexTech/EU_license_classifier/corpus"
)

// KV is a GGUF metadata key and its value: a string, uint32, int32, uint64,
// bool, float32 or []string.
type KV struct {
	Key   string
	Value any
}

// GGUF returns a little-endian GGUF version 3 file with the given keys. The
// header counts one tensor; where the tensor table would start, the file
// holds a tensor name and 64 zero bytes, which the scanner never reads.
func GGUF(kvs ...KV) []byte {
	return GGUFWith(binary.LittleEndian, 3, kvs...)
}

// GGUFWith returns a GGUF file of the given byte order and version (1 uses
// 32-bit counts and lengths).
func GGUFWith(order binary.ByteOrder, version uint32, kvs ...KV) []byte {
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, order, v) }
	length := func(n int) {
		if version == 1 {
			w(uint32(n))
		} else {
			w(uint64(n))
		}
	}
	str := func(s string) { length(len(s)); b.WriteString(s) }
	b.WriteString("GGUF")
	w(version)
	length(1) // tensors
	length(len(kvs))
	for _, kv := range kvs {
		str(kv.Key)
		switch v := kv.Value.(type) {
		case string:
			w(uint32(8))
			str(v)
		case uint32:
			w(uint32(4))
			w(v)
		case int32:
			w(uint32(5))
			w(v)
		case uint64:
			w(uint32(10))
			w(v)
		case bool:
			w(uint32(7))
			if v {
				b.WriteByte(1)
			} else {
				b.WriteByte(0)
			}
		case float32:
			w(uint32(6))
			w(math.Float32bits(v))
		case []string:
			w(uint32(9))
			w(uint32(8))
			length(len(v))
			for _, s := range v {
				str(s)
			}
		default:
			panic("modelfixture: unsupported GGUF value")
		}
	}
	// The tensor table would follow; the scanner never reads it.
	str("token_embd.weight")
	b.Write(make([]byte, 64))
	return b.Bytes()
}

// Safetensors returns a safetensors file with one tensor and the given
// __metadata__ (none when nil).
func Safetensors(meta map[string]string) []byte {
	header := map[string]any{
		"weight": map[string]any{"dtype": "F32", "shape": []int{1}, "data_offsets": []int{0, 4}},
	}
	if meta != nil {
		header["__metadata__"] = meta
	}
	h, _ := json.Marshal(header)
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, uint64(len(h)))
	b.Write(h)
	b.Write(make([]byte, 4))
	return b.Bytes()
}

// Text returns a corpus text, such as "License/MIT/pristine.txt".
func Text(t testing.TB, name string) []byte {
	t.Helper()
	b, err := corpus.ReadLicenseFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Card returns a README.md with the given front matter.
func Card(frontMatter string) []byte {
	return []byte("---\n" + frontMatter + "\n---\n\n# Example model\n\nA model written for tests.\n")
}

// WriteFiles writes files (slash-separated path → content) under dir.
func WriteFiles(t testing.TB, dir string, files map[string][]byte) {
	t.Helper()
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// RepoDir returns the folder of a repository in a Hugging Face cache:
// models--org--name for "org/name", models--name for a repository without
// an organisation, such as "gpt2".
func RepoDir(cache, repoID string) string {
	return filepath.Join(cache, "models--"+strings.ReplaceAll(repoID, "/", "--"))
}

// HFSnapshot writes the files of one commit of a repository into a Hugging
// Face cache, as huggingface_hub does: each file is a blob named by its
// SHA-256 and linked from snapshots/<commit>/. Each ref (such as "main")
// is written to point to the commit. It returns the snapshot folder.
func HFSnapshot(t testing.TB, cache, repoID, commit string, files map[string][]byte, refs ...string) string {
	t.Helper()
	repo := RepoDir(cache, repoID)
	snap := filepath.Join(repo, "snapshots", commit)
	for name, data := range files {
		blob := filepath.Join(repo, "blobs", sum(data))
		WriteFiles(t, filepath.Dir(blob), map[string][]byte{filepath.Base(blob): data})
		link := filepath.Join(snap, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(filepath.Dir(link), blob)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(rel, link); err != nil {
			t.Skipf("cannot create links here: %v", err)
		}
	}
	for _, ref := range refs {
		WriteFiles(t, filepath.Join(repo, "refs"), map[string][]byte{ref: []byte(commit)})
	}
	return snap
}

// HFNoExist records names as absent from a commit, as huggingface_hub does
// in .no_exist/<commit>/.
func HFNoExist(t testing.TB, cache, repoID, commit string, names ...string) {
	t.Helper()
	files := map[string][]byte{}
	for _, n := range names {
		files[n] = nil
	}
	WriteFiles(t, filepath.Join(RepoDir(cache, repoID), ".no_exist", commit), files)
}

// Ollama media types.
const (
	OllamaModel    = "application/vnd.ollama.image.model"
	OllamaLicense  = "application/vnd.ollama.image.license"
	OllamaTemplate = "application/vnd.ollama.image.template"
)

// Layer is a layer of an Ollama model. Digest, when set, is written to the
// manifest instead of the digest of Data, and the blob is stored under it,
// to test a blob that does not match its digest.
type Layer struct {
	MediaType string
	Data      []byte
	Digest    string
}

// OllamaManifest writes an Ollama manifest at tree/name (such as
// "manifests", "registry.ollama.ai/library/tiny/latest") and its layers as
// blobs. It returns the manifest's path.
func OllamaManifest(t testing.TB, store, tree, name string, layers ...Layer) string {
	t.Helper()
	type desc struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int    `json:"size"`
	}
	config := []byte(`{"model_format":"gguf","model_family":"test"}`)
	mf := struct {
		SchemaVersion int    `json:"schemaVersion"`
		MediaType     string `json:"mediaType"`
		Config        desc   `json:"config"`
		Layers        []desc `json:"layers"`
	}{2, "application/vnd.docker.distribution.manifest.v2+json",
		desc{"application/vnd.docker.container.image.v1+json", "sha256:" + sum(config), len(config)}, nil}
	blobs := map[string][]byte{"sha256-" + sum(config): config}
	for _, l := range layers {
		d := "sha256:" + sum(l.Data)
		if l.Digest != "" {
			d = l.Digest
		}
		blobs["sha256-"+strings.TrimPrefix(d, "sha256:")] = l.Data
		mf.Layers = append(mf.Layers, desc{l.MediaType, d, len(l.Data)})
	}
	WriteFiles(t, filepath.Join(store, "blobs"), blobs)
	b, _ := json.Marshal(mf)
	p := filepath.Join(store, tree, filepath.FromSlash(name))
	WriteFiles(t, filepath.Dir(p), map[string][]byte{filepath.Base(p): b})
	return p
}
