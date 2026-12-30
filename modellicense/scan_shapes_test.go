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

// Tests of the shapes a scan must not get wrong: paths written as ".",
// models inside models, links that lead out of the scanned folder, and
// folders, manifests and models larger than the scanner reads.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
)

// notReadFindings returns the messages of the findings that say a part of
// the model was not read.
func notReadFindings(m *Model) []string {
	var out []string
	for _, f := range m.Findings {
		if f.Code == CodeFileNotRead {
			if !f.Review {
				out = append(out, "NOT FOR REVIEW: "+f.Message)
			}
			out = append(out, f.Message)
		}
	}
	return out
}

// oneContains reports whether exactly one of the messages holds every part.
func oneContains(messages []string, parts ...string) bool {
	n := 0
	for _, m := range messages {
		all := true
		for _, p := range parts {
			all = all && strings.Contains(m, p)
		}
		if all {
			n++
		}
	}
	return n == 1
}

func modelNames(r *Report) []string {
	var out []string
	for _, m := range r.Models {
		out = append(out, m.Store+" "+m.Name+" "+m.Path)
	}
	sort.Strings(out)
	return out
}

// TestScanRelativePath checks that a path written as "." is read like the
// same folder written in full: the names that tell a snapshot or a
// repository of a Hugging Face cache are those of the folder, not of the
// path as written.
func TestScanRelativePath(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "hub")
	const commit = commitApache
	snap := fx.HFSnapshot(t, cache, "example-org/apache-model", commit, map[string][]byte{
		"README.md": fx.Card("license: apache-2.0"),
		"LICENSE":   fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"m.gguf":    fx.GGUF(),
	}, "main")
	plain := filepath.Join(t.TempDir(), "plain-model")
	fx.WriteFiles(t, plain, map[string][]byte{
		"README.md": fx.Card("license: mit"),
		"LICENSE":   fx.Text(t, "License/MIT/pristine.txt"),
		"m.gguf":    fx.GGUF(),
	})
	s := newTestScanner(t)
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)

	for _, tc := range []struct {
		name, dir, path string
		want            string // store, name and path of the one model
	}{
		{"in a snapshot", snap, ".", "huggingface-cache example-org/apache-model ."},
		{"in a repository", filepath.Dir(filepath.Dir(snap)), ".", "huggingface-cache example-org/apache-model " + filepath.Join("snapshots", commit)},
		{"in snapshots", filepath.Dir(snap), ".", "huggingface-cache example-org/apache-model " + commit},
		{"in a cache", cache, ".", "huggingface-cache example-org/apache-model " + filepath.Join("models--example-org--apache-model", "snapshots", commit)},
		{"a snapshot from its repository", filepath.Dir(filepath.Dir(snap)), filepath.Join("snapshots", commit), "huggingface-cache example-org/apache-model " + filepath.Join("snapshots", commit)},
		{"in a model folder", plain, ".", "folder plain-model ."},
		{"a model folder from above", filepath.Dir(plain), "plain-model", "folder plain-model plain-model"},
		{"a file", plain, "m.gguf", "file m.gguf m.gguf"},
		// In a snapshot a file is a link to a blob, which is named by a hash.
		{"a file of a snapshot", snap, "m.gguf", "file m.gguf m.gguf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Chdir(tc.dir); err != nil {
				t.Fatal(err)
			}
			r := s.Scan(tc.path)
			if got := modelNames(r); len(r.Errors) > 0 || !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("models %q, errors %q; want %q", got, r.Errors, tc.want)
			}
			m := r.Models[0]
			if m.Store == StoreFile && (len(m.Files) != 1 || m.Files[0].GGUF == nil) {
				t.Errorf("files %+v", m.Files)
			}
			if m.Store == StoreHuggingFace {
				if got := summarise(m); !reflect.DeepEqual(got.Texts, []string{"LICENSE:standard:Apache-2.0"}) || got.Review ||
					!reflect.DeepEqual(m.Refs, []string{"main"}) || m.Revision != commit {
					t.Errorf("%+v, refs %q, revision %q", got, m.Refs, m.Revision)
				}
			}
		})
	}
}

// TestScanModelsInsideModels checks which folders below a plain model
// folder are models of their own.
func TestScanModelsInsideModels(t *testing.T) {
	s := newTestScanner(t)
	apache := fx.Text(t, "License/Apache-2.0/pristine.txt")
	mit := fx.Text(t, "License/MIT/pristine.txt")
	gguf := func(license string) []byte { return fx.GGUF(fx.KV{Key: "general.license", Value: license}) }
	shape := func(m *Model) string {
		sm := summarise(m)
		return fmt.Sprintf("%s texts=%v files=%v declared=%v", m.Name, sm.Texts, sm.Files, sm.Declared)
	}
	shapes := func(r *Report) []string {
		var out []string
		for _, m := range r.Models {
			out = append(out, shape(m))
		}
		sort.Strings(out)
		return out
	}

	t.Run("a weight file next to model folders", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "models")
		fx.WriteFiles(t, dir, map[string][]byte{
			"loose.gguf":             fx.GGUF(),
			"apache-model/LICENSE":   apache,
			"apache-model/m.gguf":    gguf("apache-2.0"),
			"custom-model/README.md": fx.Card("license: other"),
			"custom-model/LICENSE":   []byte(customLicense),
			"custom-model/m.gguf":    fx.GGUF(),
			// A model in a model in a model.
			"custom-model/variants/q4/NOTICE":       []byte("Example notice.\n"),
			"custom-model/variants/q4/m.q4.gguf":    gguf("mit"),
			"custom-model/variants/q4/LICENSE":      mit,
			"custom-model/variants/q4/lora/LICENSE": apache,
			"custom-model/variants/q4/lora/a.bin":   []byte("not a real pickle"),
		})
		r := s.Scan(dir)
		want := []string{
			"apache-model texts=[LICENSE:standard:Apache-2.0] files=[m.gguf:gguf] declared=[general.license=apache-2.0→Apache-2.0]",
			"custom-model texts=[LICENSE:unidentified:] files=[m.gguf:gguf] declared=[license=other]",
			"lora texts=[LICENSE:standard:Apache-2.0] files=[a.bin:pytorch] declared=[]",
			"models texts=[] files=[loose.gguf:gguf] declared=[]",
			"q4 texts=[LICENSE:standard:MIT NOTICE:unidentified:] files=[m.q4.gguf:gguf] declared=[general.license=mit→MIT]",
		}
		if got := shapes(r); len(r.Errors) > 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("errors %q, models:\n%s\nwant:\n%s", r.Errors, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for _, m := range r.Models {
			if m.Name == "q4" && m.Path != filepath.Join(dir, "custom-model", "variants", "q4") {
				t.Errorf("path of q4: %s", m.Path)
			}
		}
	})

	t.Run("a pipeline", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pipeline")
		fx.WriteFiles(t, dir, map[string][]byte{
			"README.md": fx.Card("license: apache-2.0"),
			"LICENSE":   apache,
			"model_index.json": []byte(`{"_class_name":"ExamplePipeline",
                "unet":["diffusers","UNet2DModel"],"text_encoder":["transformers","CLIPTextModel"],
                "onnx":["optimum","ORTModel"]}`),
			"unet/config.json":                         []byte(`{}`),
			"unet/diffusion_pytorch_model.safetensors": fx.Safetensors(nil),
			"text_encoder/config.json":                 []byte(`{}`),
			"text_encoder/model.safetensors":           fx.Safetensors(nil),
			"onnx/model.onnx":                          []byte("not a real model"),
			// Third-party terms without weights stay with the model too.
			"third_party/LICENSE-code.txt": mit,
		})
		r := s.Scan(dir)
		want := []string{"pipeline texts=[LICENSE:standard:Apache-2.0 third_party/LICENSE-code.txt:standard:MIT] " +
			"files=[onnx/model.onnx:onnx text_encoder/model.safetensors:safetensors unet/diffusion_pytorch_model.safetensors:safetensors] " +
			"declared=[license=apache-2.0→Apache-2.0]"}
		if got := shapes(r); len(r.Errors) > 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("errors %q, models:\n%s\nwant:\n%s", r.Errors, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("never in a Hugging Face snapshot", func(t *testing.T) {
		cache := filepath.Join(t.TempDir(), "hub")
		fx.HFSnapshot(t, cache, "example-org/two-in-one", commitApache, map[string][]byte{
			"README.md":      fx.Card("license: apache-2.0"),
			"LICENSE":        apache,
			"m.gguf":         gguf("apache-2.0"),
			"gguf/README.md": fx.Card("license: mit"),
			"gguf/LICENSE":   mit,
			"gguf/m.q4.gguf": gguf("apache-2.0"),
		}, "main")
		r := s.Scan(cache)
		want := []string{"example-org/two-in-one texts=[LICENSE:standard:Apache-2.0 gguf/LICENSE:standard:MIT] files=[gguf/m.q4.gguf:gguf m.gguf:gguf] " +
			"declared=[general.license=apache-2.0→Apache-2.0 general.license=apache-2.0→Apache-2.0 license=apache-2.0→Apache-2.0]"}
		if got := shapes(r); len(r.Errors) > 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("errors %q, models:\n%s\nwant:\n%s", r.Errors, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

// TestScanLinksOutOfARepository checks the folders of a Hugging Face
// repository that the scanner opens by name: none of them is listed when it
// is a link to a folder outside the repository.
func TestScanLinksOutOfARepository(t *testing.T) {
	s := newTestScanner(t)
	const commit = commitMIT
	files := map[string][]byte{"README.md": fx.Card("license: mit"), "LICENSE": fx.Text(t, "License/MIT/pristine.txt")}
	outside := func(t *testing.T) string {
		dir := filepath.Join(t.TempDir(), "private")
		fx.WriteFiles(t, dir, map[string][]byte{"id_rsa": nil, "passwords/LICENSE": nil, "main": []byte(commit)})
		return dir
	}
	leaks := func(r *Report) string {
		for _, part := range []string{"id_rsa", "passwords"} {
			for _, m := range r.Models {
				for _, x := range append(append(m.Missing, m.Refs...), notReadFindings(m)...) {
					if strings.Contains(x, part) {
						return x
					}
				}
				for _, f := range m.Findings {
					if strings.Contains(f.Message, part) {
						return f.Message
					}
				}
			}
		}
		return ""
	}

	t.Run(".no_exist", func(t *testing.T) {
		cache := filepath.Join(t.TempDir(), "hub")
		fx.HFSnapshot(t, cache, "example-org/m", commit, files, "main")
		repo := fx.RepoDir(cache, "example-org/m")
		if err := os.MkdirAll(filepath.Join(repo, ".no_exist"), 0o755); err != nil {
			t.Fatal(err)
		}
		symlink(t, outside(t), filepath.Join(repo, ".no_exist", commit))
		r := s.Scan(cache)
		if len(r.Models) != 1 || len(r.Errors) > 0 {
			t.Fatalf("%d models, errors %q", len(r.Models), r.Errors)
		}
		m := r.Models[0]
		if leak := leaks(r); leak != "" || len(m.Missing) > 0 {
			t.Errorf("names from outside the repository are reported: %q, missing %q", leak, m.Missing)
		}
		if got := notReadFindings(m); !oneContains(got, ".no_exist", "outside the scanned folder") || !m.NeedsReview {
			t.Errorf("findings %q, review %v", got, m.NeedsReview)
		}
	})

	t.Run(".no_exist inside the repository", func(t *testing.T) {
		cache := filepath.Join(t.TempDir(), "hub")
		fx.HFSnapshot(t, cache, "example-org/m", commit, map[string][]byte{"README.md": fx.Card("license: mit")}, "main")
		fx.HFNoExist(t, cache, "example-org/m", commit, "LICENSE", "sub/LICENSE.md", ".hidden/x")
		r := s.Scan(cache)
		if len(r.Models) != 1 || len(r.Errors) > 0 {
			t.Fatalf("%d models, errors %q", len(r.Models), r.Errors)
		}
		if m := r.Models[0]; !reflect.DeepEqual(m.Missing, []string{"LICENSE", "sub/LICENSE.md"}) || len(notReadFindings(m)) > 0 {
			t.Errorf("missing %q, findings %q", m.Missing, notReadFindings(m))
		}
	})

	t.Run("refs", func(t *testing.T) {
		cache := filepath.Join(t.TempDir(), "hub")
		fx.HFSnapshot(t, cache, "example-org/m", commit, files)
		symlink(t, outside(t), filepath.Join(fx.RepoDir(cache, "example-org/m"), "refs"))
		r := s.Scan(cache)
		if len(r.Models) != 1 || len(r.Models[0].Refs) > 0 || leaks(r) != "" {
			t.Fatalf("models %q, refs read through the link", modelNames(r))
		}
		if !oneContains(r.Errors, "refs", "outside the scanned folder") {
			t.Errorf("errors %q", r.Errors)
		}
	})

	t.Run("a snapshot", func(t *testing.T) {
		cache := filepath.Join(t.TempDir(), "hub")
		snap := fx.HFSnapshot(t, cache, "example-org/m", commit, files, "main")
		away := filepath.Join(t.TempDir(), "away")
		fx.WriteFiles(t, away, files)
		symlink(t, away, filepath.Join(filepath.Dir(snap), commitApache))
		// A link to a snapshot of the same repository is read.
		symlink(t, commit, filepath.Join(filepath.Dir(snap), commitOpenMDW))
		r := s.Scan(cache)
		var revisions []string
		for _, m := range r.Models {
			revisions = append(revisions, m.Revision)
		}
		if !reflect.DeepEqual(revisions, []string{commit, commitOpenMDW}) {
			t.Errorf("revisions %q", revisions)
		}
		if len(r.Errors) != 1 || !oneContains(r.Errors, commitApache, "outside the scanned folder") {
			t.Errorf("errors %q", r.Errors)
		}
	})
}

// TestScanEntryLimit checks that a path with more files and folders than
// the scanner lists gives one error, not one for each folder, and that a
// model that was not read in full says so.
func TestScanEntryLimit(t *testing.T) {
	// The same scanner with a limit that a test can reach quickly.
	limited := *newTestScanner(t)
	limited.maxEntries = 300
	s := &limited
	flood := func(dir string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for i := 0; i <= s.maxEntries; i++ {
			if err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("d%06d", i)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	model := map[string][]byte{"README.md": fx.Card("license: mit"), "LICENSE": fx.Text(t, "License/MIT/pristine.txt"), "m.gguf": fx.GGUF()}

	t.Run("folders before the models", func(t *testing.T) {
		dir := t.TempDir()
		flood(filepath.Join(dir, "a"))
		fx.WriteFiles(t, filepath.Join(dir, "b", "model"), model)
		fx.WriteFiles(t, filepath.Join(dir, "c", "model"), model)
		r := s.Scan(dir)
		if len(r.Models) != 0 || len(r.Errors) != 1 || !strings.Contains(r.Errors[0], "more than 300 files and folders") {
			t.Errorf("%d models, %d errors, the first: %.300q", len(r.Models), len(r.Errors), r.Errors)
		}
		// Under the limit, the same folders are scanned in full.
		if r := newTestScanner(t).Scan(dir); len(r.Models) != 2 || len(r.Errors) != 0 {
			t.Errorf("without the limit: %d models, errors %q", len(r.Models), r.Errors)
		}
	})

	t.Run("inside a model", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "model")
		fx.WriteFiles(t, dir, model)
		flood(filepath.Join(dir, "checkpoints"))
		fx.WriteFiles(t, filepath.Join(dir, "weights"), map[string][]byte{"LICENSE-MODEL": []byte(customLicense)})
		r := s.Scan(dir)
		if len(r.Models) != 1 || len(r.Errors) != 1 {
			t.Fatalf("%d models, errors %q", len(r.Models), r.Errors)
		}
		m := r.Models[0]
		if got := notReadFindings(m); len(got) != 1 || !oneContains(got, "checkpoints", "was not listed") || !m.NeedsReview {
			t.Errorf("findings %q, review %v", got, m.NeedsReview)
		}
		for _, f := range m.Files {
			if f.Format == "folder" || f.Error != "" {
				t.Errorf("a folder that was not listed is not a weight file: %+v", f)
			}
		}
		if got := summarise(m).Texts; !reflect.DeepEqual(got, []string{"LICENSE:standard:MIT"}) {
			t.Errorf("texts %q", got)
		}
	})

	t.Run("one folder larger than a batch", func(t *testing.T) {
		// Under the limit, a folder is listed whole, in name order, however
		// many steps the listing takes.
		dir := filepath.Join(t.TempDir(), "model")
		files := map[string][]byte{"LICENSE": fx.Text(t, "License/MIT/pristine.txt"), "m.gguf": fx.GGUF()}
		for i := 0; i < dirBatch+10; i++ {
			files[fmt.Sprintf("notes-%05d.txt", i)] = nil
		}
		fx.WriteFiles(t, dir, files)
		r := newTestScanner(t).Scan(dir)
		if len(r.Models) != 1 || len(r.Errors) != 0 || !reflect.DeepEqual(summarise(r.Models[0]).Texts, []string{"LICENSE:standard:MIT"}) {
			t.Errorf("%d models, errors %q", len(r.Models), r.Errors)
		}
	})
}

// TestScanMoreTextsThanRead checks that texts the scanner leaves out are
// reported, and that the license file of the model is not among them.
func TestScanMoreTextsThanRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model")
	files := map[string][]byte{
		"README.md":         fx.Card("license: mit"),
		"model.safetensors": fx.Safetensors(nil),
		"LICENSE":           []byte(customLicense),
		"COPYING.txt":       []byte(customPolicy),
	}
	mit := fx.Text(t, "License/MIT/pristine.txt")
	for i := 0; i < maxTexts; i++ {
		files[fmt.Sprintf("3rdparty-licenses-%02d.txt", i)] = mit
		files[fmt.Sprintf("3rdparty/%02d/LICENSE", i)] = mit
	}
	fx.WriteFiles(t, dir, files)
	r := newTestScanner(t).Scan(dir)
	if len(r.Models) != 1 || len(r.Errors) > 0 {
		t.Fatalf("%d models, errors %q", len(r.Models), r.Errors)
	}
	m := r.Models[0]
	read := map[string]string{}
	for _, x := range m.Texts {
		read[x.File] = x.Result
	}
	if len(m.Texts) != maxTexts || read["LICENSE"] != ResultUnidentified || read["COPYING.txt"] != ResultUnidentified {
		t.Errorf("%d texts read; LICENSE %q, COPYING.txt %q", len(m.Texts), read["LICENSE"], read["COPYING.txt"])
	}
	want := fmt.Sprintf("more than %d license, notice and policy texts: %d were not read, the first is 3rdparty-licenses-62.txt", maxTexts, maxTexts+2)
	if got := notReadFindings(m); len(got) != 1 || !strings.Contains(got[0], want) || !m.NeedsReview {
		t.Errorf("findings %q, review %v; want %q", got, m.NeedsReview, want)
	}
}

// TestScanMoreWeightFilesThanListed is the same check for weight files.
func TestScanMoreWeightFilesThanListed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model")
	files := map[string][]byte{"README.md": fx.Card("license: mit"), "LICENSE": fx.Text(t, "License/MIT/pristine.txt")}
	for i := 0; i < maxListed+3; i++ {
		files[fmt.Sprintf("shard-%05d.onnx", i)] = nil
	}
	fx.WriteFiles(t, dir, files)
	r := newTestScanner(t).Scan(dir)
	if len(r.Models) != 1 || len(r.Errors) > 0 {
		t.Fatalf("%d models, errors %q", len(r.Models), r.Errors)
	}
	m := r.Models[0]
	want := fmt.Sprintf("more than %d weight files: 3 are not listed, the first is shard-%05d.onnx", maxListed, maxListed)
	if got := notReadFindings(m); len(m.Files) != maxListed || len(got) != 1 || !strings.Contains(got[0], want) || !m.NeedsReview {
		t.Errorf("%d files, findings %q, review %v; want %q", len(m.Files), got, m.NeedsReview, want)
	}
}

// ollamaStore writes blobs and manifests of an Ollama store by hand, for
// manifests that the fixture does not write.
type ollamaStore struct {
	t   *testing.T
	dir string
}

// blob stores b and returns its digest.
func (o ollamaStore) blob(b []byte) string {
	sum := sha256.Sum256(b)
	h := hex.EncodeToString(sum[:])
	fx.WriteFiles(o.t, filepath.Join(o.dir, "blobs"), map[string][]byte{"sha256-" + h: b})
	return "sha256:" + h
}

func (o ollamaStore) manifest(name, json string) {
	fx.WriteFiles(o.t, filepath.Join(o.dir, "manifests"), map[string][]byte{name: []byte(json)})
}

func layerJSON(mediaType, digest string) string {
	return fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":-5}`, mediaType, digest)
}

// TestScanOllamaManifestLimits checks what a manifest cannot make the
// scanner do: read one blob many times, read more layers than a model has,
// or leave out a manifest without saying so.
func TestScanOllamaManifestLimits(t *testing.T) {
	s := newTestScanner(t)
	o := ollamaStore{t, filepath.Join(t.TempDir(), "models")}
	mit := fx.Text(t, "License/MIT/pristine.txt")
	weights := o.blob(fx.GGUF(fx.KV{Key: "general.license", Value: "mit"}))
	license := o.blob(mit)
	model, text := layerJSON(fx.OllamaModel, weights), layerJSON(fx.OllamaLicense, license)

	// One manifest named 100 times, with one layer listed 2,000 times.
	sub := o.blob([]byte(`{"layers":[` + strings.Repeat(model+",", 2000) + text + `]}`))
	list := strings.TrimSuffix(strings.Repeat(fmt.Sprintf(`{"digest":%q},`, sub), 100), ",")
	o.manifest("h/n/repeated/latest", `{"manifests":[`+list+`]}`)

	// More layers than are looked at: each digest is another one.
	var many []string
	for i := 0; i < maxOllamaLayers+44; i++ {
		many = append(many, layerJSON(fx.OllamaModel, fmt.Sprintf("sha256:%064x", i)))
	}
	o.manifest("h/n/many/latest", `{"layers":[`+strings.Join(many, ",")+`]}`)

	// A manifest list with a manifest that is missing, one whose blob does
	// not match its digest, and one whose digest is not a digest.
	bad := "sha256:" + strings.Repeat("0", 64)
	fx.WriteFiles(t, filepath.Join(o.dir, "blobs"), map[string][]byte{"sha256-" + strings.Repeat("0", 64): []byte(`{"layers":[]}`)})
	o.manifest("h/n/gaps/latest", fmt.Sprintf(`{"layers":[%s],"manifests":[{"digest":"sha256:%064x"},{"digest":%q},{"digest":"../../outside"}]}`, model, 7, bad))

	// The same license and weights as the first model, in a plain manifest.
	o.manifest("h/n/plain/latest", `{"layers":[`+model+","+text+`]}`)
	// More license layers than are read.
	var texts []string
	for i := 0; i < maxTexts+2; i++ {
		texts = append(texts, layerJSON(fx.OllamaLicense, o.blob([]byte(fmt.Sprintf("Example terms %d: ask Example Org.\n", i)))))
	}
	o.manifest("h/n/texts/latest", `{"layers":[`+strings.Join(texts, ",")+`]}`)
	// A hidden file is not a manifest.
	o.manifest("h/n/.DS_Store", "not JSON")

	r := s.Scan(o.dir)
	if len(r.Errors) > 0 || len(r.Models) != 5 {
		t.Fatalf("%d models, errors %.300q", len(r.Models), r.Errors)
	}
	byName := map[string]*Model{}
	for _, m := range r.Models {
		byName[strings.TrimSuffix(strings.TrimPrefix(m.Name, "h/n/"), ":latest")] = m
	}

	m := byName["repeated"]
	if got := notReadFindings(m); len(m.Files) != 1 || len(m.Texts) != 1 || len(m.Declared) != 1 ||
		len(got) != 1 || !oneContains(got, "names 100 manifests", "first 16") {
		t.Errorf("repeated: %d files, %d texts, %d declared values, findings %q", len(m.Files), len(m.Texts), len(m.Declared), got)
	}
	// The size is the file's, not the manifest's.
	if x := m.Texts[0]; x.Size != int64(len(mit)) || x.Result != ResultStandard {
		t.Errorf("repeated: license layer %+v", x)
	}
	if f := m.Files[0]; f.Size == 0 || f.GGUF == nil {
		t.Errorf("repeated: model layer %+v", f)
	}

	m = byName["many"]
	if got := notReadFindings(m); len(m.Files) != maxOllamaLayers || !oneContains(got, "more than 256 different layers", "first 256") || !m.NeedsReview {
		t.Errorf("many: %d files, findings %.200q", len(m.Files), got)
	}

	m = byName["gaps"]
	got := notReadFindings(m)
	if len(got) != 3 || !oneContains(got, "a manifest of the model was not read", "0000007", "no such file") ||
		!oneContains(got, "a manifest of the model was not read", "does not match its digest") ||
		!oneContains(got, "a manifest of the model was not read", `"../../outside" is not a SHA-256`) || !m.NeedsReview {
		t.Errorf("gaps: findings %q", got)
	}

	// The blobs of the first model were read once; this model gets the same
	// results.
	m, first := byName["plain"], byName["repeated"]
	if !reflect.DeepEqual(m.Texts, first.Texts) || !reflect.DeepEqual(m.Files, first.Files) || len(notReadFindings(m)) > 0 {
		t.Errorf("plain: texts %+v, files %+v", m.Texts, m.Files)
	}

	m = byName["texts"]
	if got := notReadFindings(m); len(m.Texts) != maxTexts || !oneContains(got, "more than 64 license layers: 2 were not read") {
		t.Errorf("texts: %d texts, findings %q", len(m.Texts), got)
	}
}

// TestScanGGUFBaseModels checks the base models of a GGUF header: a count
// may be stored signed, and a base model that the header counts and does
// not name is left out.
func TestScanGGUFBaseModels(t *testing.T) {
	dir := t.TempDir()
	fx.WriteFiles(t, dir, map[string][]byte{
		"signed.gguf": fx.GGUF(
			fx.KV{Key: "general.base_model.count", Value: int32(2)},
			fx.KV{Key: "general.base_model.0.version", Value: "1.0"},
			fx.KV{Key: "general.base_model.1.organization", Value: "Example Org"},
			fx.KV{Key: "general.base_model.1.name", Value: "Base"},
		),
		"unnamed.gguf": fx.GGUF(
			fx.KV{Key: "general.base_model.count", Value: uint32(1)},
			fx.KV{Key: "general.base_model.0.version", Value: "1.0"},
		),
		"negative.gguf": fx.GGUF(
			fx.KV{Key: "general.base_model.count", Value: int32(-1)},
			fx.KV{Key: "general.base_model.0.name", Value: "Base"},
		),
	})
	s := newTestScanner(t)
	for file, want := range map[string][]string{
		"signed.gguf":   {"general.base_model.1=Example Org/Base"},
		"unnamed.gguf":  nil,
		"negative.gguf": nil,
	} {
		r := s.Scan(filepath.Join(dir, file))
		if len(r.Models) != 1 || len(r.Errors) > 0 {
			t.Fatalf("%s: %d models, errors %q", file, len(r.Models), r.Errors)
		}
		var got []string
		for _, b := range r.Models[0].BaseModels {
			got = append(got, b.Field+"="+b.Value)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: base models %q, want %q", file, got, want)
		}
		for _, f := range r.Models[0].Findings {
			if f.Code == CodeBaseModel && len(want) == 0 {
				t.Errorf("%s: %s", file, f.Message)
			}
		}
	}
}

// TestScanCardAfterBlankLines checks that the license of a card is read
// when blank lines come before the front matter, as on the Hub.
func TestScanCardAfterBlankLines(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model")
	fx.WriteFiles(t, dir, map[string][]byte{
		"README.md": []byte("\n\n---\nlicense: mit\n---\n# Example\n"),
		"LICENSE":   fx.Text(t, "License/MIT/pristine.txt"),
		"m.gguf":    fx.GGUF(),
	})
	r := newTestScanner(t).Scan(dir)
	if len(r.Models) != 1 || !reflect.DeepEqual(summarise(r.Models[0]).Declared, []string{"license=mit→MIT"}) || r.Models[0].NeedsReview {
		t.Errorf("%+v", summarise(r.Models[0]))
	}
}

// TestScanCardNotRead checks what is said of a model whose card could not
// be read and which has no license file: not that no license is declared,
// since the card may declare one.
func TestScanCardNotRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model")
	fx.WriteFiles(t, dir, map[string][]byte{
		"README.md": []byte("---\nlicense: [mit\n---\n# Example\n"),
		"m.gguf":    fx.GGUF(),
	})
	r := newTestScanner(t).Scan(dir)
	if len(r.Models) != 1 {
		t.Fatalf("%d models", len(r.Models))
	}
	got := map[string]string{}
	for _, f := range r.Models[0].Findings {
		got[f.Code] = f.Message
	}
	if !strings.HasPrefix(got[CodeFileNotRead], "README.md: ") {
		t.Errorf("file-not-read: %q", got[CodeFileNotRead])
	}
	if want := "README.md could not be read, and no license file was found"; got[CodeNoLicense] != want {
		t.Errorf("no-license: %q, want %q", got[CodeNoLicense], want)
	}
}

func TestSoftwareRootAndModelDepth(t *testing.T) {
	s := newTestScanner(t)
	dir := t.TempDir()
	deep := strings.Repeat("sub/", maxWalkDepth)
	fx.WriteFiles(t, dir, map[string][]byte{
		"README.md":                     []byte("# Python project"),
		"config.json":                   []byte("{}"),
		"LICENSE":                       fx.Text(t, "License/MIT/pristine.txt"),
		"docs/README.md":                fx.Card("license: llama3.1"),
		"docs/child/m.gguf":             fx.GGUF(),
		deep + "m.gguf":                 fx.GGUF(),
		deep + ".hidden/ignored/m.gguf": fx.GGUF(),
	})
	r := s.Scan(dir)
	if len(r.Errors) != 0 || len(r.Models) != 3 {
		t.Fatalf("models %v errors %v", modelNames(r), r.Errors)
	}
	if len(r.Models[0].Declared) != 1 || len(r.Models[0].Files) != 0 {
		t.Fatal(modelNames(r))
	}
	for _, m := range r.Models[1:] {
		if len(m.Files) != 1 || len(m.Texts) != 0 || len(m.Declared) != 0 || !m.NeedsReview {
			t.Fatal(modelNames(r))
		}
	}
	for _, tc := range []struct {
		prefix string
		limit  int
	}{{"", maxWalkDepth}, {"model_index.json", maxModelDepth}} {
		root := t.TempDir()
		files := map[string][]byte{strings.Repeat("a/", tc.limit) + "deep_artifact/model.gguf": fx.GGUF()}
		if tc.prefix != "" {
			files = map[string][]byte{
				tc.prefix: []byte(`{"_class_name":"ExamplePipeline","a":["lib","Class"]}`),
				strings.Repeat("a/", tc.limit) + "deep_artifact/LICENSE": []byte(customLicense),
			}
			files["README.md"] = fx.Card("license: mit")
		}
		fx.WriteFiles(t, root, files)
		r := s.Scan(root)
		if len(r.Errors) != 1 || !strings.Contains(r.Errors[0], filepath.Join(root, strings.Repeat("a/", tc.limit), "deep_artifact")) || !strings.Contains(r.Errors[0], fmt.Sprintf("depth limit %d", tc.limit)) {
			t.Errorf("limit %d errors %v", tc.limit, r.Errors)
		}
	}
}

func TestWeightNameDoesNotLicenseDescendants(t *testing.T) {
	s := newTestScanner(t)
	mit := fx.Text(t, "License/MIT/pristine.txt")
	for _, file := range strings.Fields("unused.gguf sample.safetensors cache.bin a.pt a.pth a.ckpt cache.pkl a.pickle a.onnx measurements.h5 a.msgpack a.tflite a.mlmodel testdata.npz a.keras schema.pb a.nemo a.llamafile model_index.json") {
		t.Run(file, func(t *testing.T) {
			dir := t.TempDir()
			data := []byte("{}")
			switch file {
			case "unused.gguf":
				data = fx.GGUF()
			case "sample.safetensors":
				data = fx.Safetensors(nil)
			}
			fx.WriteFiles(t, dir, map[string][]byte{"README.md": []byte("# App"), "LICENSE": mit, file: data, "models/local/model.safetensors": fx.Safetensors(nil)})
			r := s.Scan(dir)
			if len(r.Errors) > 0 {
				t.Fatal(r.Errors)
			}
			for _, m := range r.Models {
				if m.Path == filepath.Join(dir, "models", "local") && m.NeedsReview && len(m.Texts) == 0 && len(m.Files) == 1 && m.Files[0].File == "model.safetensors" {
					return
				}
			}
			t.Fatalf("missing independent unlicensed model: %v", modelNames(r))
		})
	}
}

func TestCardProbeRetainsReadFailures(t *testing.T) {
	s := newTestScanner(t)
	header := string(fx.Card("license: mit"))
	exact := header + strings.Repeat("x", maxCardFile-len(header))
	for _, tc := range []struct {
		name, card string
		bad        bool
	}{{"limit", exact, false}, {"over", exact + "x", true}, {"malformed", "---\nlicense: [mit\n---\n", true}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fx.WriteFiles(t, dir, map[string][]byte{"README.md": []byte(tc.card), "LICENSE": fx.Text(t, "License/MIT/pristine.txt")})
			r := s.Scan(dir)
			if len(r.Errors) > 0 || len(r.Models) != 1 {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
			m := r.Models[0]
			failures := notReadFindings(m)
			if tc.bad {
				if !m.NeedsReview || len(failures) != 1 || !strings.Contains(failures[0], "README.md") {
					t.Fatalf("missing card warning %v", m.Findings)
				}
			} else if len(failures) != 0 || len(m.Declared) != 1 || m.Declared[0].Value != "mit" {
				t.Fatalf("card %v findings %v", m.Declared, m.Findings)
			}
		})
	}
}

func TestNestedModelTerms(t *testing.T) {
	s := newTestScanner(t)
	dir := t.TempDir()
	fx.WriteFiles(t, dir, map[string][]byte{
		"model.safetensors":       fx.Safetensors(nil),
		"LICENSE":                 fx.Text(t, "License/MIT/pristine.txt"),
		"licenses/LICENSE":        []byte("Custom model terms. No commercial use."),
		"child/model.safetensors": fx.Safetensors(nil),
		"child/LICENSE":           fx.Text(t, "License/Apache-2.0/pristine.txt"),
		strings.Repeat("deep/", 9) + "model.safetensors": fx.Safetensors(nil),
	})
	r := s.Scan(dir)
	if len(r.Errors) != 0 || len(r.Models) != 3 {
		t.Fatalf("%v %v", r.Errors, modelNames(r))
	}
	root, child, deep := r.Models[0], r.Models[1], r.Models[2]
	if !root.NeedsReview || len(root.Texts) != 2 || root.Texts[1].File != "licenses/LICENSE" || len(root.Files) != 1 {
		t.Errorf("root %v", summarise(root))
	}
	if child.NeedsReview || len(child.Texts) != 1 || child.Texts[0].File != "LICENSE" || !deep.NeedsReview || len(deep.Texts) != 0 {
		t.Errorf("children %v %v", summarise(child), summarise(deep))
	}
}

func TestPipelineComponentScope(t *testing.T) {
	s := newTestScanner(t)
	for _, tc := range []struct {
		name, index string
		grouped     bool
	}{
		{"empty", "{}", false}, {"invalid", "invalid", false},
		{"missing class", `{"unet":["diffusers","UNet"]}`, false},
		{"bad tuple", `{"_class_name":"ExamplePipeline","unet":["diffusers","UNet","extra"]}`, false},
		{"absent", `{"_class_name":"ExamplePipeline","unet":[null,null]}`, false},
		{"oversize", strings.Repeat(" ", 1<<20) + `{"_class_name":"ExamplePipeline","unet":["diffusers","UNet"]}`, false},
		{"valid", `{"_class_name":"ExamplePipeline","unet":["diffusers","UNet"],"extra":true}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fx.WriteFiles(t, dir, map[string][]byte{
				"README.md":                      fx.Card("license: mit"),
				"LICENSE":                        fx.Text(t, "License/MIT/pristine.txt"),
				"model_index.json":               []byte(tc.index),
				"unet/model.safetensors":         fx.Safetensors(nil),
				"models/local/model.safetensors": fx.Safetensors(nil),
				"unet/other/model.safetensors":   fx.Safetensors(nil),
			})
			r := s.Scan(dir)
			wantFiles := 0
			if tc.grouped {
				wantFiles = 1
			}
			if len(r.Errors) != 0 || len(r.Models) != 4-wantFiles {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
			root := r.Models[0]
			if root.NeedsReview || len(root.Files) != wantFiles || (tc.grouped && root.Files[0].File != "unet/model.safetensors") {
				t.Errorf("root %v", summarise(root))
			}
			for _, child := range r.Models[1:] {
				if !child.NeedsReview || len(child.Texts) != 0 || len(child.Files) != 1 {
					t.Errorf("child %v", summarise(child))
				}
			}
		})
	}
}

func TestPipelineComponentWithOwnEvidence(t *testing.T) {
	dir := t.TempDir()
	fx.WriteFiles(t, dir, map[string][]byte{
		"README.md":                 fx.Card("license: mit"),
		"LICENSE":                   fx.Text(t, "License/MIT/pristine.txt"),
		"model_index.json":          []byte(`{"_class_name":"ExamplePipeline","encoder":["lib","Encoder"],"decoder":["lib","Decoder"]}`),
		"encoder/model.safetensors": fx.Safetensors(nil),
		"encoder/LICENSE":           fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"decoder/model.safetensors": fx.Safetensors(nil),
		"decoder/README.md":         fx.Card("license: llama3.1"),
	})
	r := newTestScanner(t).Scan(dir)
	if len(r.Errors) != 0 || len(r.Models) != 3 {
		t.Fatalf("%v %v", r.Errors, modelNames(r))
	}
	root, decoder, encoder := r.Models[0], r.Models[1], r.Models[2]
	if len(root.Files) != 0 || len(root.Texts) != 1 || !decoder.NeedsReview || len(decoder.Texts) != 0 || len(decoder.Declared) != 1 || decoder.Declared[0].Value != "llama3.1" || !reflect.DeepEqual(summarise(encoder).Texts, []string{"LICENSE:standard:Apache-2.0"}) {
		t.Fatalf("root %v, decoder %v, encoder %v", summarise(root), summarise(decoder), summarise(encoder))
	}
}

// A model with weights and a card declaration keeps matching exports in
// direct child folders. Without the declaration they stay independent, and
// so do deeper folders and folders with terms of their own.
func TestDeclaredModelVariantFolders(t *testing.T) {
	s := newTestScanner(t)
	for _, tc := range []struct {
		name, card string
		root       []string
		models     int
	}{
		{"declared", string(fx.Card("license: mit")), []string{"gguf/model-f16.gguf", "model.safetensors", "onnx/model.onnx", "openvino/openvino_model.bin", "openvino/openvino_model_qint8_quantized.bin"}, 3},
		{"plain", "# Model", []string{"model.safetensors"}, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fx.WriteFiles(t, dir, map[string][]byte{
				"README.md":                   []byte(tc.card),
				"LICENSE":                     fx.Text(t, "License/MIT/pristine.txt"),
				"model.safetensors":           fx.Safetensors(nil),
				"onnx/model.onnx":             []byte("x"),
				"onnx/deeper/model.onnx":      []byte("x"),
				"openvino/openvino_model.bin": []byte("x"),
				"openvino/openvino_model_qint8_quantized.bin": []byte("x"),
				"gguf/model-f16.gguf":                         fx.GGUF(),
				"own/model.safetensors":                       fx.Safetensors(nil),
				"own/LICENSE":                                 fx.Text(t, "License/Apache-2.0/pristine.txt"),
			})
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != tc.models {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
			var files []string
			for _, f := range r.Models[0].Files {
				files = append(files, f.File)
			}
			if r.Models[0].NeedsReview || !reflect.DeepEqual(files, tc.root) {
				t.Errorf("root %v", summarise(r.Models[0]))
			}
			for _, m := range r.Models[1:] {
				own := m.Name == "own"
				if len(m.Files) == 0 || m.NeedsReview == own || (len(m.Texts) == 1) != own {
					t.Errorf("child %s %v", m.Name, summarise(m))
				}
			}
		})
	}
}

func TestMixedExportStaysIndependent(t *testing.T) {
	dir := t.TempDir()
	fx.WriteFiles(t, dir, map[string][]byte{
		"README.md":                   fx.Card("license: mit"),
		"LICENSE":                     fx.Text(t, "License/MIT/pristine.txt"),
		"pytorch_model.bin":           []byte("x"),
		"onnx/cache.bin":              []byte("x"),
		"onnx/model.onnx":             []byte("x"),
		"openvino/openvino_model.bin": []byte("x"),
	})
	r := newTestScanner(t).Scan(dir)
	if len(r.Errors) != 0 || len(r.Models) != 2 {
		t.Fatalf("%v %v", r.Errors, modelNames(r))
	}
	root, child := r.Models[0], r.Models[1]
	if root.NeedsReview || len(root.Files) != 2 || !child.NeedsReview ||
		child.Name != "onnx" || len(child.Files) != 2 || len(child.Texts) != 0 {
		t.Fatalf("root %v, child %v", summarise(root), summarise(child))
	}
}

func TestDeclaredModelUnverifiedChildren(t *testing.T) {
	s := newTestScanner(t)
	const pipeline = `{"_class_name":"ExamplePipeline","unet":["diffusers","UNet"]}`
	for _, tc := range []struct {
		name, root, index, child string
	}{
		{"unrelated", "model.onnx", "", "unrelated/other.onnx"},
		{"cache", "cache.bin", "", "onnx/model.onnx"},
		{"wrong format", "model.onnx", "", "onnx/other.bin"},
		{"generic binary", "model.onnx", "", "openvino/cache.bin"},
		{"prefix collision", "model.onnx", "", "openvino/openvino_modeling_cache.bin"},
		{"unknown suffix", "model.onnx", "", "openvino/openvino_model_cache.bin"},
		{"voices", "model.onnx", "", "voices/af.pt"},
		{"decoder", "model.onnx", "", "vae_decoder/model.onnx"},
		{"encoder", "model.onnx", "", "vae_encoder/model.onnx"},
		{"alternate", "model.onnx", "", "vae_1_0/model.onnx"},
		{"wrong export", "model.onnx", "", "gguf/model.onnx"},
		{"unlisted export", "model.onnx", pipeline, "onnx/model.onnx"},
		{"cache with index", "cache.bin", pipeline, "unrelated/other.onnx"},
		{"invalid index", "model.onnx", "{}", "onnx/model.onnx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string][]byte{
				"README.md": fx.Card("license: mit"),
				"LICENSE":   fx.Text(t, "License/MIT/pristine.txt"),
				tc.root:     []byte("x"),
				tc.child:    []byte("x"),
			}
			want := []string{tc.root}
			if tc.index != "" {
				files["model_index.json"] = []byte(tc.index)
			}
			if tc.index == pipeline {
				files["unet/model.onnx"] = []byte("x")
				want = append(want, "unet/model.onnx")
			}
			fx.WriteFiles(t, dir, files)
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != 2 {
				t.Fatalf("want two models, got %v, errors %v", modelNames(r), r.Errors)
			}
			root, child := r.Models[0], r.Models[1]
			var got []string
			for _, f := range root.Files {
				got = append(got, f.File)
			}
			if root.NeedsReview || !reflect.DeepEqual(got, want) ||
				!child.NeedsReview || len(child.Texts) != 0 || len(child.Files) != 1 ||
				child.Name+"/"+child.Files[0].File != tc.child {
				t.Fatalf("root %v, child %v", summarise(root), summarise(child))
			}
		})
	}
}

func TestPortableModelLayouts(t *testing.T) {
	s := newTestScanner(t)
	for _, layout := range []string{"onnx", "dense", "modules"} {
		t.Run(layout, func(t *testing.T) {
			files := map[string][]byte{"README.md": fx.Card("license: mit"), "LICENSE": fx.Text(t, "License/MIT/pristine.txt")}
			want := []string{"onnx/model.onnx"}
			if layout == "dense" {
				files["modules.json"] = []byte(`[{"path":"","type":"sentence_transformers.models.Transformer"},{"path":"2_Dense","type":"sentence_transformers.models.Dense"}]`)
				want = []string{"2_Dense/pytorch_model.bin", "pytorch_model.bin"}
			}
			// No weights at the root: a module of another type, and onnx/.
			if layout == "modules" {
				files["modules.json"] = []byte(`[{"path":"0_StaticEmbedding","type":"sentence_transformers.models.StaticEmbedding"}]`)
				want = []string{"0_StaticEmbedding/pytorch_model.bin", "onnx/model.onnx"}
			}
			for _, name := range want {
				files[name] = []byte("x")
			}
			dir, cache := t.TempDir(), t.TempDir()
			fx.WriteFiles(t, dir, files)
			fx.HFSnapshot(t, cache, "example-org/model", commitMIT, files, "main")
			for _, source := range []string{dir, cache} {
				r := s.Scan(source)
				if len(r.Errors) != 0 || len(r.Models) != 1 {
					t.Fatalf("%s: %v %v", source, r.Errors, modelNames(r))
				}
				m := r.Models[0]
				var got []string
				for _, file := range m.Files {
					got = append(got, file.File)
				}
				if m.NeedsReview || len(m.Texts) != 1 || len(m.Texts[0].Matches) != 1 || m.Texts[0].Matches[0].License != "MIT" || !reflect.DeepEqual(got, want) {
					t.Fatalf("%s: %v", source, summarise(m))
				}
			}
		})
	}
}

func TestONNXOnlyBoundaries(t *testing.T) {
	s := newTestScanner(t)
	for _, extra := range []string{"onnx/README.md", "onnx/cache.bin", "model_index.json", "onnx/deeper/model.onnx", "voices/af.pt"} {
		t.Run(extra, func(t *testing.T) {
			dir := t.TempDir()
			fx.WriteFiles(t, dir, map[string][]byte{
				"README.md":       fx.Card("license: mit"),
				"LICENSE":         fx.Text(t, "License/MIT/pristine.txt"),
				"onnx/model.onnx": nil,
				extra:             []byte("{}"),
			})
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != 2 || !r.Models[1].NeedsReview || len(r.Models[1].Texts) != 0 {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
		})
	}
}

func TestRejectUnverifiedModules(t *testing.T) {
	s := newTestScanner(t)
	for _, tc := range []struct{ name, modules, extra string }{
		{"malformed", "[", ""},
		{"untyped", `[{"path":"2_Dense"}]`, ""},
		{"other", `[{"path":"2_Dense","type":"app.Dense"}]`, ""},
		{"empty class", `[{"path":"2_Dense","type":"sentence_transformers.models."}]`, ""},
		{"invented class", `[{"path":"2_Dense","type":"sentence_transformers.models.NotARealClass"}]`, ""},
		{"nested class", `[{"path":"2_Dense","type":"sentence_transformers.models.Dense.extra"}]`, ""},
		{"missing namespace", `[{"path":"2_Dense","type":"Dense"}]`, ""},
		{"traversal", `[{"path":"../2_Dense","type":"sentence_transformers.models.Dense"}]`, ""},
		{"unlisted", `[{"path":"other","type":"sentence_transformers.models.Dense"}]`, ""},
		{"own card", `[{"path":"2_Dense","type":"sentence_transformers.models.Dense"}]`, "2_Dense/README.md"},
		{"index wins", `[{"path":"2_Dense","type":"sentence_transformers.models.Dense"}]`, "model_index.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string][]byte{"README.md": fx.Card("license: mit"), "LICENSE": fx.Text(t, "License/MIT/pristine.txt"), "modules.json": []byte(tc.modules), "pytorch_model.bin": nil, "2_Dense/pytorch_model.bin": nil}
			if tc.extra != "" {
				files[tc.extra] = []byte("{}")
			}
			fx.WriteFiles(t, dir, files)
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != 2 || r.Models[1].Name != "2_Dense" || !r.Models[1].NeedsReview || len(r.Models[1].Texts) != 0 {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
		})
	}
}

func TestCoreMLBundles(t *testing.T) {
	s := newTestScanner(t)
	for bundle, parts := range map[string][]string{
		"A.mlpackage": {"Data/com.apple.CoreML/model.mlmodel", "Data/com.apple.CoreML/weights/weight.bin"},
		"B.MLPackage": {"Data/com.apple.CoreML/model.mlmodel", "Data/com.apple.CoreML/weights/weight.bin"},
		"C.mlmodelc":  {"coremldata.bin", "analytics/coremldata.bin", "weights/weight.bin"},
	} {
		for _, licensed := range []bool{false, true} {
			dir := t.TempDir()
			files := map[string][]byte{}
			for _, part := range parts {
				files[bundle+"/"+part] = nil
			}
			if licensed {
				files[bundle+"/LICENSE"] = fx.Text(t, "License/MIT/pristine.txt")
			}
			fx.WriteFiles(t, dir, files)
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != 1 || r.Models[0].Name != bundle || len(r.Models[0].Files) != len(parts) || r.Models[0].NeedsReview == licensed {
				t.Fatalf("%s licensed=%v %v %v", bundle, licensed, r.Errors, modelNames(r))
			}
		}
	}
}

// A file that the bundle layout does not name stays a model of its own.
func TestCoreMLBundleUnknownParts(t *testing.T) {
	s := newTestScanner(t)
	for _, tc := range []struct{ extra, name string }{
		{"C.mlmodelc/weights/other.bin", "weights"},
		{"C.mlmodelc/model/coremldata.bin", "model"},
		{"A.mlpackage/Data/other/weight.bin", "other"},
	} {
		dir := t.TempDir()
		fx.WriteFiles(t, dir, map[string][]byte{
			"A.mlpackage/LICENSE":                             fx.Text(t, "License/MIT/pristine.txt"),
			"A.mlpackage/Data/com.apple.CoreML/model.mlmodel": nil,
			"C.mlmodelc/LICENSE":                              fx.Text(t, "License/MIT/pristine.txt"),
			"C.mlmodelc/coremldata.bin":                       nil,
			tc.extra:                                          nil,
		})
		r := s.Scan(dir)
		var loose []*Model
		for _, m := range r.Models {
			if m.NeedsReview {
				loose = append(loose, m)
			}
		}
		if len(r.Errors) != 0 || len(r.Models) != 3 || len(loose) != 1 || loose[0].Name != tc.name || len(loose[0].Texts) != 0 {
			t.Fatalf("%s: %v %v", tc.extra, r.Errors, modelNames(r))
		}
	}
}

func TestCoreMLMixedOwnership(t *testing.T) {
	s := newTestScanner(t)
	for _, tc := range []struct{ bundle, main, part, extra string }{
		{"A.mlmodelc", "coremldata.bin", "weights/weight.bin", "weights/other.bin"},
		{"B.mlmodelc", "coremldata.bin", "analytics/coremldata.bin", "analytics/zzz.bin"},
		{"C.mlpackage", "Data/com.apple.CoreML/model.mlmodel", "Data/com.apple.CoreML/weights/weight.bin", "Data/com.apple.CoreML/weights/other.bin"},
		{"D.mlpackage", "Data/com.apple.CoreML/model.mlmodel", "Data/com.apple.CoreML/weights/weight.bin", "Data/com.apple.CoreML/extra.bin"},
	} {
		t.Run(tc.bundle, func(t *testing.T) {
			dir := t.TempDir()
			fx.WriteFiles(t, filepath.Join(dir, tc.bundle), map[string][]byte{
				"LICENSE": fx.Text(t, "License/MIT/pristine.txt"),
				tc.main:   nil,
				tc.part:   nil,
				tc.extra:  nil,
			})
			r := s.Scan(dir)
			if len(r.Errors) != 0 || len(r.Models) != 2 {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
			bundle, loose := r.Models[0], r.Models[1]
			var got []string
			for _, f := range bundle.Files {
				got = append(got, f.File)
			}
			want := []string{tc.main, tc.part}
			sort.Strings(want)
			if bundle.NeedsReview || !reflect.DeepEqual(got, want) ||
				!loose.NeedsReview || len(loose.Texts) != 0 || len(loose.Files) != 1 ||
				filepath.Join(loose.Path, loose.Files[0].File) != filepath.Join(dir, tc.bundle, tc.extra) {
				t.Fatalf("bundle %v loose %v", summarise(bundle), summarise(loose))
			}
		})
	}
}

func TestPipelineIndexWithTerms(t *testing.T) {
	s := newTestScanner(t)
	const valid = `{"_class_name":"ExamplePipeline","unet":["diffusers","UNet"],"vae":["diffusers","VAE"]}`
	for _, tc := range []struct {
		name, index    string
		terms, grouped bool
	}{
		{"valid with terms", valid, true, true},
		{"valid without terms", valid, false, false},
		{"empty with terms", "{}", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string][]byte{
				"README.md":                      []byte("# Pipeline"),
				"model_index.json":               []byte(tc.index),
				"unet/model.safetensors":         fx.Safetensors(nil),
				"vae/model.safetensors":          fx.Safetensors(nil),
				"models/local/model.safetensors": fx.Safetensors(nil),
			}
			if tc.terms {
				files["LICENSE"] = fx.Text(t, "License/MIT/pristine.txt")
			}
			fx.WriteFiles(t, dir, files)
			r := s.Scan(dir)
			independent := r.Models
			if tc.grouped && len(r.Models) > 0 {
				root := r.Models[0]
				independent = r.Models[1:]
				if root.NeedsReview || len(root.Texts) != 1 || len(root.Files) != 2 || root.Files[0].File != "unet/model.safetensors" || root.Files[1].File != "vae/model.safetensors" {
					t.Errorf("root %v", summarise(root))
				}
			}
			if want := map[bool]int{true: 1, false: 3}[tc.grouped]; len(r.Errors) != 0 || len(independent) != want {
				t.Fatalf("%v %v", r.Errors, modelNames(r))
			}
			for _, m := range independent {
				if !m.NeedsReview || len(m.Texts) != 0 || len(m.Files) != 1 {
					t.Errorf("independent %s %v", m.Name, summarise(m))
				}
			}
		})
	}
}
