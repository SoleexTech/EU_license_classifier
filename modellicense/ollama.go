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
		// os.Stat, not isRealDir: the store is often a link to a larger disk.
		if fi, err := os.Stat(c); err != nil || !fi.IsDir() {
			continue
		}
		// One store can be named twice: $OLLAMA_MODELS set to the default
		// place, written with a slash at the end, or reached through a link.
		// The resolved path tells; the store is returned as it was named.
		real, err := filepath.EvalSymlinks(c)
		if err != nil {
			real = filepath.Clean(c)
		}
		if !seen[real] {
			seen[real] = true
			out = append(out, c)
		}
	}
	return out
}

type ollamaLayer struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
}

// ollamaManifest holds what the scanner reads of a manifest. The size a
// manifest gives for a layer is not read: the size of a file comes from
// the file.
type ollamaManifest struct {
	Layers []ollamaLayer `json:"layers"`
	// Manifests is set in a manifest list: each entry is a manifest blob.
	Manifests []ollamaLayer `json:"manifests"`
}

// ollamaSub is a manifest blob that a manifest list names: its layers, or
// why it was not read.
type ollamaSub struct {
	layers []ollamaLayer
	err    string
}

var digestRE = regexp.MustCompile(`^sha256:([0-9a-f]{64})$`)

// maxDigestShown is how many bytes the report shows of a digest that is
// not a SHA-256: a manifest may hold any text there. A SHA-256 digest is 71
// bytes.
const maxDigestShown = 80

// blobPath returns the file of a digest and its name in the store
// (blobs/sha256-<hex>), or two empty strings for a malformed digest.
//
// The digest comes from a manifest, which is untrusted, and becomes part
// of a path. digestRE lets through only 64 lower-case hex digits, so it
// cannot hold a separator or "..".
func blobPath(store, digest string) (file, rel string) {
	m := digestRE.FindStringSubmatch(digest)
	if m == nil {
		return "", ""
	}
	rel = "blobs/sha256-" + m[1]
	return filepath.Join(store, filepath.FromSlash(rel)), rel
}

// badDigest is the error for a digest that blobPath refuses.
func badDigest(digest string) string {
	return fmt.Sprintf("the digest %q is not a SHA-256", cutUTF8(digest, maxDigestShown))
}

// scanOllama scans every manifest of an Ollama store.
func (sc *scan) scanOllama(store string) {
	seen := map[string]bool{}
	for _, tree := range []string{"manifests", "manifests-v2"} {
		base := filepath.Join(store, tree)
		if !isRealDir(base) {
			continue
		}
		sc.walkFolders(base, nil, maxManifestDepth, func(rel string, entries []os.DirEntry) bool {
			for _, e := range entries {
				// A hidden file (.DS_Store) is not a manifest.
				if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
					continue
				}
				name := path.Join(rel, e.Name())
				sc.scanOllamaManifest(store, filepath.Join(base, filepath.FromSlash(name)), name, seen)
			}
			return true
		}, func(rel string, err error) {
			sc.failed(filepath.Join(base, filepath.FromSlash(rel)), err)
		})
	}
}

// ollamaName turns "host/namespace/model/tag" into "host/namespace/model:tag".
func ollamaName(rel string) string {
	if i := strings.LastIndex(rel, "/"); i > 0 {
		return rel[:i] + ":" + rel[i+1:]
	}
	return rel
}

// scanOllamaManifest scans the model of one manifest: the file at rel
// below manifests/ or manifests-v2/.
//
// A manifest is untrusted input. It can name the same blob many times and
// list more layers than any model has, so: a manifest list is read for at
// most maxOllamaManifests manifests, a model for at most maxOllamaLayers
// layers, each layer of a model once, and each blob of the store once per
// scan. What is left out gives a finding that needs review.
func (sc *scan) scanOllamaManifest(store, file, rel string, seen map[string]bool) {
	b, _, err := sc.root.readFile(file, maxSmallFile)
	if err != nil {
		sc.failed(file, err)
		return
	}
	var manifest ollamaManifest
	if err := json.Unmarshal(b, &manifest); err != nil {
		sc.errorf("%s: not an Ollama manifest: %v", sc.shown(file), err)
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
	if !sc.once(StoreOllama, store, key) {
		return
	}

	m := &Model{Store: StoreOllama, Path: sc.shown(file), Name: name}
	sc.report.Models = append(sc.report.Models, m)

	layers := manifest.Layers
	subs := manifest.Manifests
	if len(subs) > maxOllamaManifests {
		notRead(m, "the manifest list names %d manifests: only the first %d were read", len(subs), maxOllamaManifests)
		subs = subs[:maxOllamaManifests]
	}
	for _, sub := range subs {
		if s := sc.ollamaSubManifest(store, sub.Digest); s.err != "" {
			// Its layers are unknown: one of them may be the license.
			notRead(m, "a manifest of the model was not read: %s", s.err)
		} else {
			layers = append(layers, s.layers...)
		}
	}

	var texts leftOut
	done := map[ollamaLayer]bool{}
	for _, l := range layers {
		if done[l] {
			continue
		}
		if len(done) == maxOllamaLayers {
			notRead(m, "the model lists more than %d different layers: only the first %d were looked at", maxOllamaLayers, maxOllamaLayers)
			break
		}
		done[l] = true
		switch l.MediaType {
		case ollamaLicense:
			if len(m.Texts) >= maxTexts {
				texts.add(cutUTF8(l.Digest, maxDigestShown))
				continue
			}
			m.Texts = append(m.Texts, sc.ollamaText(store, l.Digest))
		case ollamaModel:
			weights := sc.ollamaWeights(store, l.Digest)
			m.Files = append(m.Files, weights)
			if weights.GGUF != nil {
				sc.addGGUF(m, weights.File, weights.GGUF)
			}
		}
	}
	if texts.count > 0 {
		notRead(m, "the model has more than %d license layers: %d were not read, the first is %s", maxTexts, texts.count, texts.first)
	}
}

// ollamaSubManifest reads a manifest blob that a manifest list names.
func (sc *scan) ollamaSubManifest(store, digest string) ollamaSub {
	if s, ok := sc.ollamaManifests[digest]; ok {
		return s
	}
	var s ollamaSub
	var manifest ollamaManifest
	if p, rel := blobPath(store, digest); p == "" {
		s.err = badDigest(digest)
	} else if b, _, err := sc.readBlob(p, digest, maxSmallFile); err != nil {
		s.err = fileError(rel, err)
	} else if err := json.Unmarshal(b, &manifest); err != nil {
		s.err = fmt.Sprintf("%s: not an Ollama manifest: %v", rel, err)
	} else {
		s.layers = manifest.Layers
	}
	sc.ollamaManifests[digest] = s
	return s
}

// ollamaText reads and identifies a license layer.
func (sc *scan) ollamaText(store, digest string) Text {
	if t, ok := sc.ollamaTexts[digest]; ok {
		return t
	}
	p, rel := blobPath(store, digest)
	t := Text{File: rel, Role: RoleLicense}
	if p == "" {
		t.File, t.Result, t.Error = cutUTF8(digest, maxDigestShown), ResultNotRead, badDigest(digest)
	} else if b, size, err := sc.readBlob(p, digest, maxTextFile); err != nil {
		t.Size, t.Result, t.Error = size, ResultNotRead, fileError(rel, err)
	} else {
		t.Size = size
		sc.s.identify(&t, b)
	}
	sc.ollamaTexts[digest] = t
	return t
}

// ollamaWeights reads the GGUF header of a model layer.
func (sc *scan) ollamaWeights(store, digest string) ModelFile {
	if f, ok := sc.ollamaFiles[digest]; ok {
		return f
	}
	p, rel := blobPath(store, digest)
	f := ModelFile{File: rel, Format: FormatGGUF}
	if p == "" {
		f.File, f.Error = cutUTF8(digest, maxDigestShown), badDigest(digest)
	} else {
		sc.readOllamaWeights(&f, p, digest)
	}
	sc.ollamaFiles[digest] = f
	return f
}

// readBlob reads a blob of at most limit bytes and checks that its SHA-256
// is its digest. The hash is taken of the bytes just read, so the check
// and the use see the same data. size is the size of the file, also when
// it is not read because it is too large.
func (sc *scan) readBlob(p, digest string, limit int64) (b []byte, size int64, err error) {
	b, fi, err := sc.root.readFile(p, limit)
	if fi != nil {
		size = fi.Size()
	}
	if err != nil {
		return nil, size, err
	}
	if "sha256:"+sha256Hex(b) != digest {
		return nil, size, errDigest
	}
	return b, size, nil
}

// readOllamaWeights reads the GGUF header of the model layer at p into f.
//
// ATTENTION: by default the digest of a model layer is not checked,
// because hashing it reads gigabytes. The header is parsed as untrusted
// input either way, and f.Note says that the digest was not checked. With
// Options.VerifyAllBlobs the whole file is read once to hash it, up to
// maxHashBlob bytes.
func (sc *scan) readOllamaWeights(f *ModelFile, p, digest string) {
	file, fi, err := sc.root.open(p)
	if err != nil {
		f.Error = fileError(f.File, err)
		return
	}
	defer file.Close()
	f.Size = fi.Size()
	if sc.s.opts.VerifyAllBlobs {
		if fi.Size() > maxHashBlob {
			f.Error = fmt.Sprintf("%s is larger than %d bytes; its digest is not checked", f.File, int64(maxHashBlob))
			return
		}
		h := sha256.New()
		if _, err := io.Copy(h, file); err != nil {
			f.Error = fileError(f.File, err)
			return
		}
		if "sha256:"+hex.EncodeToString(h.Sum(nil)) != digest {
			f.Error = fileError(f.File, errDigest)
			return
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			f.Error = fileError(f.File, err)
			return
		}
	} else {
		f.Note = "digest not checked (see -verify_blobs)"
	}
	g, err := ReadGGUF(file)
	if err != nil {
		f.Error = f.File + ": " + err.Error()
		return
	}
	f.GGUF = g
}
