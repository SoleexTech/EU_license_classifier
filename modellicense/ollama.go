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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// An Ollama model store (https://github.com/ollama/ollama/blob/main/manifest/paths.go)
// holds manifests and content-addressed blobs:
//
//	manifests/<host>/<namespace>/<model>/<tag>     JSON manifest
//	manifests-v2/<host>/<namespace>/<model>/<tag>  the same, newer layout
//	blobs/sha256-<hex>                             layers, named by digest

// Ollama media types (https://github.com/ollama/ollama/blob/main/manifest/layer.go).
const (
	ollamaLicense = "application/vnd.ollama.image.license"
	ollamaModel   = "application/vnd.ollama.image.model"
)

// DefaultOllamaStores returns the Ollama model stores that exist on this
// machine: $OLLAMA_MODELS, ~/.ollama/models and, on Linux, the store of
// the service user that the installer creates.
func DefaultOllamaStores() []string {
	var candidates []string
	if d := os.Getenv("OLLAMA_MODELS"); d != "" {
		candidates = append(candidates, d)
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".ollama", "models"))
	}
	if runtime.GOOS == "linux" {
		candidates = append(candidates, "/usr/share/ollama/.ollama/models")
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range candidates {
		// os.Stat, not isDir: the store is often a link to a larger disk.
		if fi, err := os.Stat(c); err == nil && fi.IsDir() && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

type ollamaLayer struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

type ollamaManifest struct {
	SchemaVersion int           `json:"schemaVersion"`
	MediaType     string        `json:"mediaType"`
	Config        *ollamaLayer  `json:"config"`
	Layers        []ollamaLayer `json:"layers"`
	// Manifests is set in a manifest list: each entry is a manifest blob.
	Manifests []ollamaLayer `json:"manifests"`
}

var digestRE = regexp.MustCompile(`^sha256:([0-9a-f]{64})$`)

// blobPath returns the file of a digest, or "" for a malformed digest.
func blobPath(store, digest string) (string, string) {
	m := digestRE.FindStringSubmatch(digest)
	if m == nil {
		return "", ""
	}
	rel := "blobs/sha256-" + m[1]
	return filepath.Join(store, filepath.FromSlash(rel)), rel
}

// scanOllama scans every manifest of an Ollama store.
func (sc *scan) scanOllama(store string) {
	seen := map[string]bool{}
	for _, tree := range []string{"manifests", "manifests-v2"} {
		base := filepath.Join(store, tree)
		if !isDir(base) {
			continue
		}
		var visit func(rel string, depth int)
		visit = func(rel string, depth int) {
			entries, err := sc.readDir(filepath.Join(base, filepath.FromSlash(rel)))
			if err != nil {
				sc.errorf("%s", fileError(filepath.Join(base, filepath.FromSlash(rel)), err))
				return
			}
			for _, e := range entries {
				name := path.Join(rel, e.Name())
				if e.IsDir() {
					if depth < 5 {
						visit(name, depth+1)
					}
					continue
				}
				sc.scanOllamaManifest(store, filepath.Join(base, filepath.FromSlash(name)), strings.TrimPrefix(name, "./"), seen)
			}
		}
		visit(".", 0)
	}
}

// ollamaName turns "host/namespace/model/tag" into "host/namespace/model:tag".
func ollamaName(rel string) string {
	if i := strings.LastIndex(rel, "/"); i > 0 {
		return rel[:i] + ":" + rel[i+1:]
	}
	return rel
}

func (sc *scan) scanOllamaManifest(store, file, rel string, seen map[string]bool) {
	b, _, err := sc.root.readFile(file, maxSmallFile)
	if err != nil {
		sc.errorf("%s", fileError(file, err))
		return
	}
	var mf ollamaManifest
	if err := json.Unmarshal(b, &mf); err != nil {
		sc.errorf("%s: not an Ollama manifest: %v", file, err)
		return
	}
	name := ollamaName(rel)
	// The same model can be in manifests/ and manifests-v2/, under another
	// host name: report it once.
	key := sha256Hex(b) + " " + name[strings.Index(name, "/")+1:]
	if seen[key] {
		return
	}
	seen[key] = true

	m := &Model{Store: StoreOllama, Path: file, Name: name}
	layers := mf.Layers
	for _, sub := range mf.Manifests {
		p, _ := blobPath(store, sub.Digest)
		if p == "" {
			continue
		}
		sb, err := sc.readBlob(p, sub.Digest, maxSmallFile)
		var smf ollamaManifest
		if err == nil && json.Unmarshal(sb, &smf) == nil {
			layers = append(layers, smf.Layers...)
		}
	}
	for _, l := range layers {
		p, relBlob := blobPath(store, l.Digest)
		switch l.MediaType {
		case ollamaLicense:
			if len(m.Texts) >= maxTexts {
				continue
			}
			t := Text{File: relBlob, Role: "license", Size: l.Size}
			if p == "" {
				t.File, t.Result, t.Error = l.Digest, ResultNotRead, "the layer's digest is not a SHA-256"
			} else if b, err := sc.readBlob(p, l.Digest, maxTextFile); err != nil {
				t.Result, t.Error = ResultNotRead, fileError(relBlob, err)
			} else {
				sc.s.identify(&t, b)
			}
			m.Texts = append(m.Texts, t)
		case ollamaModel:
			mf := ModelFile{File: relBlob, Format: "gguf", Size: l.Size}
			if p == "" {
				mf.File, mf.Error = l.Digest, "the layer's digest is not a SHA-256"
			} else {
				sc.readOllamaModel(m, &mf, p, l.Digest)
			}
			m.Files = append(m.Files, mf)
		}
	}
	sc.report.Models = append(sc.report.Models, m)
}

// readBlob reads a blob of at most limit bytes and checks that its SHA-256
// is its digest.
func (sc *scan) readBlob(p, digest string, limit int64) ([]byte, error) {
	b, _, err := sc.root.readFile(p, limit)
	if err != nil {
		return nil, err
	}
	if "sha256:"+sha256Hex(b) != digest {
		return nil, errDigest
	}
	return b, nil
}

var errDigest = fmt.Errorf("does not match its digest; not read")

// readOllamaModel reads the GGUF header of a model layer. Its digest is
// checked only with Options.VerifyAllBlobs, because the file is large.
func (sc *scan) readOllamaModel(m *Model, mf *ModelFile, p, digest string) {
	f, fi, err := sc.root.open(p)
	if err != nil {
		mf.Error = fileError(mf.File, err)
		return
	}
	defer f.Close()
	mf.Size = fi.Size()
	if sc.s.opts.VerifyAllBlobs {
		if fi.Size() > maxHashBlob {
			mf.Error = fmt.Sprintf("%s is larger than %d bytes; its digest is not checked", mf.File, int64(maxHashBlob))
			return
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			mf.Error = fileError(mf.File, err)
			return
		}
		if "sha256:"+hex.EncodeToString(h.Sum(nil)) != digest {
			mf.Error = mf.File + " " + errDigest.Error()
			return
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			mf.Error = fileError(mf.File, err)
			return
		}
	} else {
		mf.Note = "digest not checked (see -verify_blobs)"
	}
	g, err := ReadGGUF(f)
	if err != nil {
		mf.Error = mf.File + ": " + err.Error()
		return
	}
	mf.GGUF = g
	sc.addGGUF(m, mf.File, g)
}
