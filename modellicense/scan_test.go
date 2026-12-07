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
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// Texts written for the tests. They are not real licenses.
const (
	customLicense = `EXAMPLE MODEL COMMUNITY LICENSE

This license was written for tests. It is not a real license.

1. You may use the Example Model for research and in your products.
2. If your products have more than 1,000 monthly active users, ask Example
   Org for a separate license before you use the Example Model.
3. You may not use the Example Model or its outputs to improve another model.
`
	customPolicy = `Example Model Acceptable Use Policy

This policy was written for tests. Do not use the Example Model to write
spam, to break the law, or to hide that a text was written by a model.
`
	modifiedMITTerm = "\nOur only change: if the Software is used in a product with more than 1,000\n" +
		"monthly active users, you shall display \"Example Model\" in its user interface.\n"
)

const (
	commitApache    = "1111111111111111111111111111111111111111"
	commitApacheOld = "1111111111111111111111111111111111111110"
	commitMIT       = "2222222222222222222222222222222222222222"
	commitOpenMDW   = "3333333333333333333333333333333333333333"
	commitCustom    = "4444444444444444444444444444444444444444"
	commitModified  = "5555555555555555555555555555555555555555"
	commitMismatch  = "6666666666666666666666666666666666666666"
	commitNotice    = "7777777777777777777777777777777777777777"
	commitOutside   = "8888888888888888888888888888888888888888"
)

var (
	scannerOnce sync.Once
	testScanner *Scanner
	scannerErr  error
)

func newTestScanner(t *testing.T) *Scanner {
	t.Helper()
	scannerOnce.Do(func() { testScanner, scannerErr = New(Options{}) })
	if scannerErr != nil {
		t.Fatal(scannerErr)
	}
	return testScanner
}

// testCache writes a Hugging Face cache with one repository per case.
func testCache(t *testing.T) string {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "hub")
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	mit := append([]byte("MIT License\n\nCopyright (c) 2026 Example Org\n\n"), fx.Text(t, "License/MIT/pristine.txt")...)
	openmdw := fx.Text(t, "License/LicenseRef-OpenMDW-1.1/license.txt")

	fx.HFSnapshot(t, cache, "example-org/apache-model", commitApache, map[string][]byte{
		"README.md":         fx.Card("license: apache-2.0\nlibrary_name: transformers"),
		"LICENSE":           apache,
		"config.json":       []byte(`{"model_type":"example"}`),
		"model.safetensors": fx.Safetensors(map[string]string{"format": "pt"}),
	}, "main")
	fx.HFSnapshot(t, cache, "example-org/apache-model", commitApacheOld, map[string][]byte{
		"README.md": fx.Card("license: apache-2.0"),
	}, "v0.1")
	fx.HFNoExist(t, cache, "example-org/apache-model", commitApacheOld, "LICENSE")

	fx.HFSnapshot(t, cache, "example-org/mit-gguf", commitMIT, map[string][]byte{
		"README.md": fx.Card("license: mit\nbase_model: example-org/apache-model\nbase_model_relation: quantized"),
		"LICENSE":   mit,
		"mit-gguf-Q4_K_M.gguf": fx.GGUF(
			fx.KV{Key: "general.architecture", Value: "llama"},
			fx.KV{Key: "general.name", Value: "Mit Gguf"},
			fx.KV{Key: "general.license", Value: "mit"},
			fx.KV{Key: "general.base_model.count", Value: uint32(1)},
			fx.KV{Key: "general.base_model.0.name", Value: "Apache Model"},
			fx.KV{Key: "general.base_model.0.organization", Value: "Example Org"},
			fx.KV{Key: "general.base_model.0.repo_url", Value: "https://huggingface.co/example-org/apache-model"},
			fx.KV{Key: "tokenizer.ggml.tokens", Value: []string{"<s>", "</s>", "a", "b"}},
		),
	}, "main")

	fx.HFSnapshot(t, cache, "example-org/openmdw-model", commitOpenMDW, map[string][]byte{
		"README.md":                         fx.Card("license: openmdw-1.1"),
		"LICENSE":                           openmdw,
		"model-00001-of-00002.safetensors":  fx.Safetensors(nil),
		"model-00002-of-00002.safetensors":  fx.Safetensors(nil),
		"original/consolidated.00.pth":      []byte("not a real pickle"),
		"original/params.json":              []byte(`{}`),
		"tokenizer/tokenizer_config.json":   []byte(`{}`),
		"tokenizer/special_tokens_map.json": []byte(`{}`),
	}, "main")

	fx.HFSnapshot(t, cache, "example-org/custom-model", commitCustom, map[string][]byte{
		"README.md": fx.Card("license: other\nlicense_name: example-community\nlicense_link: https://example.org/license\n" +
			"extra_gated_prompt: Please agree.\nextra_gated_eu_disallowed: true"),
		"LICENSE":           []byte(customLicense),
		"USE_POLICY.md":     []byte(customPolicy),
		"pytorch_model.bin": []byte("not a real pickle"),
	}, "main")

	fx.HFSnapshot(t, cache, "example-org/modified-mit", commitModified, map[string][]byte{
		"README.md": fx.Card("license: mit"),
		"LICENSE":   append(append([]byte{}, mit...), modifiedMITTerm...),
	}, "main")

	fx.HFSnapshot(t, cache, "example-org/mismatch", commitMismatch, map[string][]byte{
		"README.md": fx.Card("license: mit"),
		"LICENSE":   apache,
	}, "main")

	fx.HFSnapshot(t, cache, "example-org/notice-only", commitNotice, map[string][]byte{
		"README.md": fx.Card("license: apache-2.0"),
		"LICENSE":   fx.Text(t, "Header/Apache-2.0/header.txt"),
	}, "main")

	// A link that leaves the cache.
	snap := fx.HFSnapshot(t, cache, "example-org/outside", commitOutside, map[string][]byte{
		"README.md": fx.Card("license: mit"),
	}, "main")
	secret := filepath.Join(t.TempDir(), "secret.txt")
	fx.WriteFiles(t, filepath.Dir(secret), map[string][]byte{"secret.txt": mit})
	if err := os.Symlink(secret, filepath.Join(snap, "LICENSE")); err != nil {
		t.Skipf("cannot create links here: %v", err)
	}
	return cache
}

func findModel(t *testing.T, r *Report, name, revision string) *Model {
	t.Helper()
	for _, m := range r.Models {
		if m.Name == name && m.Revision == revision {
			return m
		}
	}
	t.Fatalf("model %s @ %s not found", name, revision)
	return nil
}

// summary is what a test checks of a model.
type summary struct {
	Declared []string // field=value→license
	Texts    []string // file:result:licenses
	Files    []string // file:format
	Findings []string // codes
	Review   bool
}

func summarise(m *Model) summary {
	var s summary
	for _, d := range m.Declared {
		v := d.Field + "=" + d.Value
		if d.Meaning != nil && d.Meaning.License != "" {
			v += "→" + d.Meaning.License
		}
		s.Declared = append(s.Declared, v)
	}
	for _, t := range m.Texts {
		var names []string
		for _, mt := range t.Matches {
			if mt.Kind != "copyright" {
				names = append(names, mt.License)
			}
		}
		s.Texts = append(s.Texts, t.File+":"+t.Result+":"+strings.Join(names, ","))
	}
	for _, f := range m.Files {
		s.Files = append(s.Files, f.File+":"+f.Format)
	}
	for _, f := range m.Findings {
		s.Findings = append(s.Findings, f.Code)
	}
	sort.Strings(s.Declared)
	sort.Strings(s.Findings)
	s.Review = m.NeedsReview
	return s
}

// TestScanHuggingFaceCache is the check for step 1 of docs/model-licenses.md:
// a scan of a test cache lists every label and file, and identifies
// Apache-2.0, MIT and OpenMDW texts.
func TestScanHuggingFaceCache(t *testing.T) {
	cache := testCache(t)
	r := newTestScanner(t).Scan(cache)
	if len(r.Errors) > 0 {
		t.Errorf("errors: %q", r.Errors)
	}
	out, _ := json.MarshalIndent(r, "", "  ")
	t.Logf("report:\n%s", out)

	tests := []struct {
		name, revision string
		refs           []string
		want           summary
	}{
		{"example-org/apache-model", commitApache, []string{"main"}, summary{
			Declared: []string{"license=apache-2.0→Apache-2.0"},
			Texts:    []string{"LICENSE:standard:Apache-2.0"},
			Files:    []string{"model.safetensors:safetensors"},
		}},
		{"example-org/apache-model", commitApacheOld, []string{"v0.1"}, summary{
			Declared: []string{"license=apache-2.0→Apache-2.0"},
			Findings: []string{CodeLabelOnly, CodeAbsentUpstream},
			Review:   true,
		}},
		{"example-org/mit-gguf", commitMIT, []string{"main"}, summary{
			Declared: []string{"general.license=mit→MIT", "license=mit→MIT"},
			Texts:    []string{"LICENSE:standard:MIT"},
			Files:    []string{"mit-gguf-Q4_K_M.gguf:gguf"},
			Findings: []string{CodeBaseModel},
		}},
		{"example-org/openmdw-model", commitOpenMDW, []string{"main"}, summary{
			Declared: []string{"license=openmdw-1.1→LicenseRef-OpenMDW-1.1"},
			Texts:    []string{"LICENSE:standard:LicenseRef-OpenMDW-1.1"},
			Files: []string{
				"model-00001-of-00002.safetensors:safetensors",
				"model-00002-of-00002.safetensors:safetensors",
				"original/consolidated.00.pth:pytorch",
			},
			Findings: []string{CodePickle},
		}},
		{"example-org/custom-model", commitCustom, []string{"main"}, summary{
			Declared: []string{"license=other", "license_link=https://example.org/license", "license_name=example-community"},
			Texts:    []string{"LICENSE:unidentified:", "USE_POLICY.md:unidentified:"},
			Files:    []string{"pytorch_model.bin:pytorch"},
			Findings: []string{CodeEUGate, CodeGated, CodePickle, CodeUnidentified, CodeUnidentified},
			Review:   true,
		}},
		{"example-org/modified-mit", commitModified, []string{"main"}, summary{
			Declared: []string{"license=mit→MIT"},
			Texts:    []string{"LICENSE:standard-with-changes:MIT"},
			Findings: []string{CodeChanged},
			Review:   true,
		}},
		{"example-org/mismatch", commitMismatch, []string{"main"}, summary{
			Declared: []string{"license=mit→MIT"},
			Texts:    []string{"LICENSE:standard:Apache-2.0"},
			Findings: []string{CodeLabelMismatch},
			Review:   true,
		}},
		{"example-org/notice-only", commitNotice, []string{"main"}, summary{
			Declared: []string{"license=apache-2.0→Apache-2.0"},
			Texts:    []string{"LICENSE:notice-only:Apache-2.0"},
			Findings: []string{CodeNoticeOnly},
			Review:   true,
		}},
		{"example-org/outside", commitOutside, []string{"main"}, summary{
			Declared: []string{"license=mit→MIT"},
			Texts:    []string{"LICENSE:not-read:"},
			Findings: []string{CodeFileNotRead},
			Review:   true,
		}},
	}
	if len(r.Models) != len(tests) {
		t.Errorf("found %d models, want %d", len(r.Models), len(tests))
	}
	for _, tc := range tests {
		t.Run(tc.name+"@"+tc.refs[0], func(t *testing.T) {
			m := findModel(t, r, tc.name, tc.revision)
			if m.Store != StoreHuggingFace {
				t.Errorf("store %q, want %q", m.Store, StoreHuggingFace)
			}
			if !reflect.DeepEqual(m.Refs, tc.refs) {
				t.Errorf("refs %q, want %q", m.Refs, tc.refs)
			}
			if got := summarise(m); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}

	// The GGUF header's base model and the card's.
	m := findModel(t, r, "example-org/mit-gguf", commitMIT)
	var bases []string
	for _, b := range m.BaseModels {
		bases = append(bases, b.Field+"="+b.Value)
	}
	want := []string{"base_model=example-org/apache-model", "general.base_model.0=https://huggingface.co/example-org/apache-model"}
	if !reflect.DeepEqual(bases, want) {
		t.Errorf("base models %q, want %q", bases, want)
	}
	// The tokenizer array is skipped; general.* keys are kept.
	g := m.Files[0].GGUF
	if g == nil || g.StringValue("general.architecture") != "llama" || g.KeyCount != 8 || g.General["tokenizer.ggml.tokens"] != nil {
		t.Errorf("GGUF header: %+v", g)
	}
	// The link outside the cache was not read.
	m = findModel(t, r, "example-org/outside", commitOutside)
	if !strings.Contains(m.Texts[0].Error, "outside the scanned folder") {
		t.Errorf("error %q, want a link outside the folder", m.Texts[0].Error)
	}
	// The safetensors metadata is recorded.
	m = findModel(t, r, "example-org/apache-model", commitApache)
	if st := m.Files[0].Safetensors; st == nil || st.Tensors != 1 || st.Metadata["format"] != "pt" {
		t.Errorf("safetensors header: %+v", st)
	}
}

// TestScanOneRepositoryOrSnapshot checks that a repository folder and a
// snapshot folder can be given on their own: a snapshot's links go to the
// repository's blobs/.
func TestScanOneRepositoryOrSnapshot(t *testing.T) {
	cache := testCache(t)
	s := newTestScanner(t)
	repo := fx.RepoDir(cache, "example-org/apache-model")
	r := s.Scan(repo)
	if len(r.Models) != 2 || len(r.Errors) > 0 {
		t.Fatalf("repository: %d models, errors %q; want 2 snapshots", len(r.Models), r.Errors)
	}
	r = s.Scan(filepath.Join(repo, "snapshots", commitApache))
	if len(r.Models) != 1 || len(r.Errors) > 0 {
		t.Fatalf("snapshot: %d models, errors %q", len(r.Models), r.Errors)
	}
	if got := summarise(r.Models[0]).Texts; !reflect.DeepEqual(got, []string{"LICENSE:standard:Apache-2.0"}) {
		t.Errorf("texts %q", got)
	}
}

// TestScanSkipsDatasetsAndSpaces checks that the datasets and Spaces of a
// Hugging Face cache are not taken for models. A dataset has a card and
// often a license file, which is what a model folder looks like.
func TestScanSkipsDatasetsAndSpaces(t *testing.T) {
	cache := testCache(t)
	before := len(newTestScanner(t).Scan(cache).Models)
	for _, repo := range []string{"datasets--example-org--some-data", "spaces--example-org--demo"} {
		fx.WriteFiles(t, filepath.Join(cache, repo, "snapshots", commitApache), map[string][]byte{
			"README.md": fx.Card("license: mit"),
			"LICENSE":   fx.Text(t, "License/MIT/pristine.txt"),
		})
	}
	s := newTestScanner(t)
	r := s.Scan(cache)
	if len(r.Models) != before || len(r.Errors) > 0 {
		t.Errorf("the whole cache: %d models, want %d; errors %q", len(r.Models), before, r.Errors)
	}
	for _, m := range r.Models {
		if m.Store != StoreHuggingFace {
			t.Errorf("%s (%s) was found in a cache of models", m.Name, m.Store)
		}
	}
	// Asked for by name, a dataset is an error, not silence.
	r = s.Scan(filepath.Join(cache, "datasets--example-org--some-data"))
	if len(r.Models) != 0 || len(r.Errors) != 1 || !strings.Contains(r.Errors[0], "not a model") {
		t.Errorf("a dataset: %d models, errors %q", len(r.Models), r.Errors)
	}
}

// TestDefaultOllamaStores checks that a store that is a link to another
// folder is found: people move the store to a larger disk and link it.
func TestDefaultOllamaStores(t *testing.T) {
	real := filepath.Join(t.TempDir(), "disk", "models")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "models")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("cannot create links here: %v", err)
	}
	t.Setenv("OLLAMA_MODELS", link)
	if got := DefaultOllamaStores(); len(got) == 0 || got[0] != link {
		t.Errorf("stores %q, want %q first", got, link)
	}
	t.Setenv("OLLAMA_MODELS", filepath.Join(t.TempDir(), "missing"))
	for _, got := range DefaultOllamaStores() {
		if strings.HasSuffix(got, "missing") {
			t.Errorf("a store that does not exist is listed: %q", got)
		}
	}

	// One store named twice is listed once: $OLLAMA_MODELS set to the
	// default place, written with a slash at the end or reached by a link.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	store := filepath.Join(home, ".ollama", "models")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		n := 0
		for _, got := range DefaultOllamaStores() {
			if a, err := filepath.EvalSymlinks(got); err == nil {
				if b, err := filepath.EvalSymlinks(store); err == nil && a == b {
					n++
				}
			}
		}
		return n
	}
	other := filepath.Join(t.TempDir(), "other-name")
	if err := os.Symlink(store, other); err != nil {
		t.Skipf("cannot create links here: %v", err)
	}
	sep := string(filepath.Separator)
	for _, named := range []string{store, store + sep, filepath.Join(home, ".ollama") + sep + "." + sep + "models", other} {
		t.Setenv("OLLAMA_MODELS", named)
		if n := count(); n != 1 {
			t.Errorf("OLLAMA_MODELS=%s: the store is listed %d times: %q", named, n, DefaultOllamaStores())
		}
	}
}

// TestScanFoldersAndFiles checks plain model folders, a folder of them,
// and a GGUF file named on its own.
func TestScanFoldersAndFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "models")
	gguf := fx.GGUF(fx.KV{Key: "general.license", Value: "Apache-2.0"}, fx.KV{Key: "general.license.link", Value: "https://www.apache.org/licenses/LICENSE-2.0"})
	fx.WriteFiles(t, dir, map[string][]byte{
		"publisher/model-a/model-a.Q8_0.gguf": gguf,
		"publisher/model-a/LICENSE.md":        fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"model-b/README.md":                   fx.Card("license: llama3.2"),
		"model-b/LICENSE.txt":                 []byte(customLicense),
		"model-b/config.json":                 []byte(`{}`),
		"notes/readme.txt":                    []byte("not a model"),
	})
	s := newTestScanner(t)
	r := s.Scan(dir)
	if len(r.Models) != 2 || len(r.Errors) > 0 {
		t.Fatalf("%d models, errors %q; want 2", len(r.Models), r.Errors)
	}
	a := summarise(r.Models[1])
	if r.Models[1].Name != "model-a" || r.Models[1].Store != StoreFolder || a.Review ||
		!reflect.DeepEqual(a.Declared, []string{"general.license.link=https://www.apache.org/licenses/LICENSE-2.0", "general.license=Apache-2.0→Apache-2.0"}) {
		t.Errorf("model-a: %+v", a)
	}
	b := summarise(r.Models[0])
	if r.Models[0].Name != "model-b" || !b.Review || !reflect.DeepEqual(b.Texts, []string{"LICENSE.txt:unidentified:"}) {
		t.Errorf("model-b: %+v", b)
	}
	// llama3.2 is a Hub label for a license that is not on the SPDX list;
	// the catalogue names it.
	if mn := r.Models[0].Declared[0].Meaning; mn == nil || mn.Kind != LabelLicense || mn.License != "LicenseRef-scancode-llama-3.2-license-2024" ||
		mn.Type != "" || mn.Title != "Llama 3.2 Community License Agreement" || mn.HubName != "Llama 3.2 Community License Agreement" {
		t.Errorf("llama3.2 means %+v", mn)
	}

	r = s.Scan(filepath.Join(dir, "publisher/model-a/model-a.Q8_0.gguf"))
	if len(r.Models) != 1 || r.Models[0].Store != StoreFile {
		t.Fatalf("file: %+v", r)
	}
	if f := summarise(r.Models[0]).Findings; !reflect.DeepEqual(f, []string{CodeLabelOnly}) {
		t.Errorf("a GGUF file alone has a label and no text: findings %q", f)
	}

	r = s.Scan(filepath.Join(dir, "notes/readme.txt"), filepath.Join(dir, "missing"))
	if len(r.Models) != 0 || len(r.Errors) != 2 {
		t.Errorf("not a model and a missing path: %+v", r)
	}
}

// TestScanDocumentLicense checks a license kept as a PDF: some publishers
// ship the license only as LICENSE.pdf. The file is listed as not read,
// and the report must not say that the model has no license file.
func TestScanDocumentLicense(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "models")
	fx.WriteFiles(t, dir, map[string][]byte{
		"pdf-only/README.md":     fx.Card("license: other\nlicense_name: example-model-license"),
		"pdf-only/LICENSE.pdf":   []byte("%PDF-1.7\n"),
		"pdf-only/config.json":   []byte(`{}`),
		"both/README.md":         fx.Card("license: mit"),
		"both/LICENSE":           fx.Text(t, "License/MIT/pristine.txt"),
		"both/LICENSE.html":      []byte("<p>MIT</p>"),
		"both/config.json":       []byte(`{}`),
		"both/license_check.py":  []byte("print()"),
		"both/docs/notes.pdf":    []byte("%PDF-1.7\n"),
		"none/README.md":         fx.Card("license: other"),
		"none/LICENSE-CODE.pdf":  []byte("%PDF-1.7\n"),
		"none/model.safetensors": fx.Safetensors(nil),
	})
	r := newTestScanner(t).Scan(dir)
	if len(r.Models) != 3 || len(r.Errors) > 0 {
		t.Fatalf("%d models, errors %q; want 3", len(r.Models), r.Errors)
	}
	byName := map[string]*Model{}
	for _, m := range r.Models {
		byName[m.Name] = m
	}
	message := func(m *Model, code string) string {
		for _, f := range m.Findings {
			if f.Code == code {
				return f.Message
			}
		}
		return ""
	}

	pdf := byName["pdf-only"]
	if s := summarise(pdf); !s.Review || !reflect.DeepEqual(s.Texts, []string{"LICENSE.pdf:not-read:"}) ||
		!reflect.DeepEqual(s.Findings, []string{CodeFileNotRead}) {
		t.Errorf("pdf-only: %+v", s)
	}
	if got, want := message(pdf, CodeFileNotRead), "LICENSE.pdf is a PDF file: the scanner reads plain text only, so its terms need reading by hand"; got != want {
		t.Errorf("pdf-only: file-not-read says %q; want %q", got, want)
	}
	if pdf.Texts[0].Size != int64(len("%PDF-1.7\n")) {
		t.Errorf("pdf-only: size %d", pdf.Texts[0].Size)
	}

	// Next to a plain-text copy the document still needs a look: it may
	// say something else. Files that are not license-named are not listed.
	both := byName["both"]
	if s := summarise(both); !s.Review || !reflect.DeepEqual(s.Texts, []string{"LICENSE:standard:MIT", "LICENSE.html:not-read:"}) ||
		!reflect.DeepEqual(s.Findings, []string{CodeFileNotRead}) {
		t.Errorf("both: %+v", s)
	}

	// A document for the code only is not the license of the model.
	none := byName["none"]
	if got := message(none, CodeFileNotRead); got != "LICENSE-CODE.pdf is a PDF file: the scanner reads plain text only, so its terms need reading by hand" {
		t.Errorf("none: file-not-read says %q", got)
	}
}

// TestScanOverlappingPaths checks that a model reached by several paths
// given to Scan (the same path twice, a folder and the model in it, a
// link to it) is listed once.
func TestScanOverlappingPaths(t *testing.T) {
	cache := testCache(t)
	repo := fx.RepoDir(cache, "example-org/apache-model")
	snapshot := filepath.Join(repo, "snapshots", commitApache)

	folders := filepath.Join(t.TempDir(), "models")
	fx.WriteFiles(t, folders, map[string][]byte{
		"a/README.md":         fx.Card("license: mit"),
		"a/LICENSE":           fx.Text(t, "License/MIT/pristine.txt"),
		"a/config.json":       []byte(`{}`),
		"b/model.safetensors": fx.Safetensors(nil),
	})
	link := filepath.Join(t.TempDir(), "link-to-a")
	if err := os.Symlink(filepath.Join(folders, "a"), link); err != nil {
		t.Logf("no link: %v", err)
		link = filepath.Join(folders, "a")
	}

	store := filepath.Join(t.TempDir(), "ollama")
	fx.OllamaManifest(t, store, "manifests", "registry.ollama.ai/library/tiny/latest",
		fx.Layer{MediaType: fx.OllamaModel, Data: fx.GGUF(fx.KV{Key: "general.license", Value: "mit"})})

	s := newTestScanner(t)
	for _, tc := range []struct {
		name  string
		once  []string
		again []string
	}{
		{"cache", []string{cache}, []string{cache, cache, repo, snapshot}},
		{"folders", []string{folders}, []string{folders, filepath.Join(folders, "a"), link, folders + string(filepath.Separator)}},
		{"file", []string{filepath.Join(folders, "b", "model.safetensors")}, []string{filepath.Join(folders, "b", "model.safetensors"), filepath.Join(folders, "b", "model.safetensors")}},
		{"ollama", []string{store}, []string{store, store}},
	} {
		want := s.Scan(tc.once...)
		got := s.Scan(tc.again...)
		if len(want.Models) == 0 || len(got.Models) != len(want.Models) {
			t.Errorf("%s: %d models from %q, %d from %q", tc.name, len(want.Models), tc.once, len(got.Models), tc.again)
		}
	}
}

// TestScanOllama checks an Ollama store: the license layer is identified,
// the model layer's GGUF header is read, a blob that does not match its
// digest is not read, and a model listed in both manifest trees is
// reported once.
func TestScanOllama(t *testing.T) {
	store := filepath.Join(t.TempDir(), "models")
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	gguf := fx.GGUF(fx.KV{Key: "general.license", Value: "apache-2.0"}, fx.KV{Key: "general.name", Value: "Tiny"})
	layers := []fx.Layer{
		{MediaType: fx.OllamaModel, Data: gguf},
		{MediaType: fx.OllamaTemplate, Data: []byte("{{ .Prompt }}")},
		{MediaType: fx.OllamaLicense, Data: apache},
	}
	fx.OllamaManifest(t, store, "manifests", "registry.ollama.ai/library/tiny/latest", layers...)
	fx.OllamaManifest(t, store, "manifests-v2", "ollama.com/library/tiny/latest", layers...)
	fx.OllamaManifest(t, store, "manifests", "registry.ollama.ai/example/tampered/latest",
		fx.Layer{MediaType: fx.OllamaModel, Data: gguf},
		fx.Layer{MediaType: fx.OllamaLicense, Data: []byte(customLicense),
			Digest: "sha256:0000000000000000000000000000000000000000000000000000000000000000"})

	r := newTestScanner(t).Scan(store)
	if len(r.Errors) > 0 {
		t.Errorf("errors %q", r.Errors)
	}
	if len(r.Models) != 2 {
		t.Fatalf("%d models, want 2 (the same model in both trees counts once)", len(r.Models))
	}
	var tiny, tampered *Model
	for _, m := range r.Models {
		switch {
		case strings.HasSuffix(m.Name, "library/tiny:latest"):
			tiny = m
		case strings.HasSuffix(m.Name, "example/tampered:latest"):
			tampered = m
		}
	}
	if tiny == nil || tampered == nil {
		t.Fatalf("models %+v", r.Models)
	}
	s := summarise(tiny)
	if s.Review || len(s.Texts) != 1 || !strings.HasSuffix(s.Texts[0], ":standard:Apache-2.0") ||
		!reflect.DeepEqual(s.Declared, []string{"general.license=apache-2.0→Apache-2.0"}) {
		t.Errorf("tiny: %+v", s)
	}
	if tiny.Files[0].Note == "" {
		t.Error("the model layer's digest is not checked by default; the note should say so")
	}
	if tampered.Texts[0].Result != ResultNotRead || !strings.Contains(tampered.Texts[0].Error, "digest") || !tampered.NeedsReview {
		t.Errorf("tampered license layer: %+v", tampered.Texts[0])
	}

	// With VerifyAllBlobs the model layer's digest is checked too.
	v, err := New(Options{VerifyAllBlobs: true})
	if err != nil {
		t.Fatal(err)
	}
	r = v.Scan(store)
	for _, m := range r.Models {
		if f := m.Files[0]; f.Error != "" || f.Note != "" || f.GGUF == nil {
			t.Errorf("%s: verified model layer %+v", m.Name, f)
		}
	}
}
