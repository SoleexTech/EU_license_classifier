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
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/corpus"
)

// Where a model was found.
const (
	StoreHuggingFace = "huggingface-cache"
	StoreFolder      = "folder"
	StoreFile        = "file"
	StoreOllama      = "ollama"
)

// Model is one model found on disk, with every piece of license evidence.
type Model struct {
	// Store is one of the Store* constants.
	Store string `json:"store"`
	// Path is the folder (a snapshot, a model folder), the manifest (Ollama)
	// or the file that was scanned.
	Path string `json:"path"`
	// Name is "org/name" in a Hugging Face cache, "host/namespace/model:tag"
	// in Ollama, and the folder or file name otherwise.
	Name string `json:"name"`
	// Revision is the commit of a Hugging Face snapshot, and Refs the
	// branches and tags that point to it.
	Revision string   `json:"revision,omitempty"`
	Refs     []string `json:"refs,omitempty"`
	// Declared holds the license values the model card and the GGUF
	// headers declare, each with what it names.
	Declared []Declared `json:"declared"`
	// BaseModels holds the models this one says it was derived from.
	BaseModels []Declared `json:"base_models,omitempty"`
	// Texts are the license, notice and policy texts, identified.
	Texts []Text `json:"texts"`
	// Files are the weight files. Only GGUF and safetensors headers are
	// read; other formats are listed.
	Files []ModelFile `json:"files"`
	// Card is the license part of the model card, if there is one.
	Card *Card `json:"card,omitempty"`
	// Missing lists the files that huggingface_hub recorded as absent from
	// the repository at this revision (.no_exist).
	Missing []string `json:"missing,omitempty"`
	// Lineage holds what is known of the licenses of the base models.
	Lineage []BaseLicense `json:"lineage,omitempty"`
	// Conditions are the conditions of the custom licenses the model
	// ships, declares or inherits, evaluated against the profile if one
	// was given.
	Conditions []ModelCondition `json:"conditions,omitempty"`
	// AIAct reads the license against the AI Act's open-source exemption.
	AIAct    *AIActFlag `json:"ai_act"`
	Findings []Finding  `json:"findings"`
	// NeedsReview is true when a finding needs a person's review.
	NeedsReview bool `json:"needs_review"`
}

// Declared is a value a model declares in a file.
type Declared struct {
	// File is the file the value is in (README.md, a GGUF file).
	File string `json:"file"`
	// Field is the key: license, license_name, license_link, base_model,
	// general.license, general.base_model.0.name, ...
	Field string `json:"field"`
	Value string `json:"value"`
	// Meaning says what a license value names; nil for links and names
	// that are not Hub labels.
	Meaning *Meaning `json:"meaning,omitempty"`
}

// ModelFile is a weight file.
type ModelFile struct {
	File string `json:"file"`
	// Format is gguf, safetensors, pytorch or the file's extension.
	Format      string       `json:"format"`
	Size        int64        `json:"size"`
	GGUF        *GGUF        `json:"gguf,omitempty"`
	Safetensors *Safetensors `json:"safetensors,omitempty"`
	// Note says what was not done: a PyTorch file is never opened, an
	// Ollama blob's digest is not checked unless asked.
	Note  string `json:"note,omitempty"`
	Error string `json:"error,omitempty"`
}

// Report is the result of a scan.
type Report struct {
	Models []*Model `json:"models"`
	// Profile is the company profile the conditions were evaluated
	// against, if any.
	Profile *Profile `json:"profile,omitempty"`
	// AIActReminders go with every AI Act flag.
	AIActReminders []string `json:"ai_act_reminders"`
	// Errors are problems that do not belong to one model: a path that
	// cannot be read, a manifest that cannot be parsed.
	Errors []string `json:"errors,omitempty"`
}

// Options change how a scan reads files.
type Options struct {
	// VerifyAllBlobs checks the SHA-256 of every Ollama blob that is read,
	// model layers included. Model layers are gigabytes, so by default only
	// small layers (license texts, manifests) are checked.
	VerifyAllBlobs bool
	// Catalog is the catalogue to identify texts and labels with; nil
	// means the embedded one.
	Catalog *Catalog
	// Profile holds the facts about the company that the conditions are
	// evaluated against; nil lists the conditions without results.
	Profile *Profile
}

// Scanner finds models and reads their license evidence.
type Scanner struct {
	opts       Options
	classifier *classifier.Classifier
	catalog    *Catalog
}

// New returns a scanner. It loads the corpus, which takes about a second.
func New(opts Options) (*Scanner, error) {
	cat := opts.Catalog
	if cat == nil {
		var err error
		if cat, err = LoadCatalog(); err != nil {
			return nil, err
		}
	} else if err := cat.prepare(); err != nil {
		return nil, fmt.Errorf("modellicense: the catalogue: %v", err)
	}
	c, err := corpus.DefaultClassifier()
	if err != nil {
		return nil, err
	}
	return &Scanner{opts: opts, classifier: c, catalog: cat}, nil
}

// Limits of the walk and of the files read.
const (
	maxTextFile   = 1 << 20  // a license, notice or policy text
	maxCardFile   = 1 << 20  // README.md
	maxSmallFile  = 1 << 20  // refs, manifests
	maxWalkDepth  = 8        // folders below the scanned one
	maxModelDepth = 4        // folders below a model folder
	maxEntries    = 20000    // files and folders looked at below one path
	maxTexts      = 64       // texts per model
	maxListed     = 1 << 10  // weight files and missing names per model
	maxHashBlob   = 64 << 30 // largest Ollama blob hashed with VerifyAllBlobs
)

// scan is the state of one Scan call for one path.
type scan struct {
	s       *Scanner
	root    *root
	report  *Report
	entries int
}

func (sc *scan) errorf(format string, args ...any) {
	sc.report.Errors = append(sc.report.Errors, fmt.Sprintf(format, args...))
}

// readDir lists a folder, counting the entries against maxEntries.
func (sc *scan) readDir(dir string) ([]os.DirEntry, error) {
	if sc.entries > maxEntries {
		return nil, fmt.Errorf("more than %d files and folders; the rest is not scanned", maxEntries)
	}
	es, err := os.ReadDir(dir)
	sc.entries += len(es)
	return es, err
}

// Scan finds the models under each path and reads their evidence. A path
// may be a Hugging Face cache or one of its repositories or snapshots, an
// Ollama model store, a model folder, a folder of model folders, or a
// GGUF or safetensors file.
func (s *Scanner) Scan(paths ...string) *Report {
	r := &Report{}
	for _, p := range paths {
		s.scanPath(r, p)
	}
	for _, m := range r.Models {
		check(m, s.catalog)
	}
	assess(r, s.catalog, s.opts.Profile)
	r.Profile = s.opts.Profile
	r.AIActReminders = AIActReminders
	sort.SliceStable(r.Models, func(i, j int) bool {
		a, b := r.Models[i], r.Models[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Name < b.Name
	})
	if r.Models == nil {
		r.Models = []*Model{}
	}
	return r
}

func (s *Scanner) scanPath(r *Report, p string) {
	fi, err := os.Stat(p)
	if err != nil {
		r.Errors = append(r.Errors, fileError(p, err))
		return
	}
	if !fi.IsDir() {
		// A file named on the command line may be a link: read it where it is.
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			r.Errors = append(r.Errors, fileError(p, err))
			return
		}
		rt, err := newRoot(filepath.Dir(real))
		if err != nil {
			r.Errors = append(r.Errors, fileError(p, err))
			return
		}
		sc := &scan{s: s, root: rt, report: r}
		sc.scanFile(p)
		return
	}
	dir := p
	// A snapshot links to blobs/ two levels up: scan from the repository.
	if parent := filepath.Dir(filepath.Clean(dir)); filepath.Base(parent) == "snapshots" && isHFRepoName(filepath.Base(filepath.Dir(parent))) {
		repo := filepath.Dir(parent)
		rt, err := newRoot(repo)
		if err != nil {
			r.Errors = append(r.Errors, fileError(p, err))
			return
		}
		sc := &scan{s: s, root: rt, report: r}
		sc.scanHFRepo(repo, filepath.Base(dir))
		return
	}
	rt, err := newRoot(dir)
	if err != nil {
		r.Errors = append(r.Errors, fileError(p, err))
		return
	}
	sc := &scan{s: s, root: rt, report: r}
	sc.walk(dir, 0)
}

func isHFRepoName(name string) bool {
	return strings.HasPrefix(name, "models--") && len(name) > len("models--")
}

// isHFOtherRepoName reports whether name is the folder of a dataset or a
// Space in a Hugging Face cache. The cache keeps them next to the models,
// in the same layout.
func isHFOtherRepoName(name string) bool {
	return strings.HasPrefix(name, "datasets--") || strings.HasPrefix(name, "spaces--")
}

func isDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// walk looks for model stores and model folders under dir.
func (sc *scan) walk(dir string, depth int) {
	switch {
	case isHFRepoName(filepath.Base(dir)) && isDir(filepath.Join(dir, "snapshots")):
		sc.scanHFRepo(dir, "")
		return
	case isDir(filepath.Join(dir, "blobs")) && (isDir(filepath.Join(dir, "manifests")) || isDir(filepath.Join(dir, "manifests-v2"))):
		sc.scanOllama(dir)
		return
	case isHFOtherRepoName(filepath.Base(dir)) && isDir(filepath.Join(dir, "snapshots")):
		// A dataset has a card and often a license file, so its snapshot
		// would pass for a model folder. It is not a model: skip it, and
		// say so only when it is the path that was asked for.
		if depth == 0 {
			sc.errorf("%s is a dataset or a Space of a Hugging Face cache, not a model", dir)
		}
		return
	}
	entries, err := sc.readDir(dir)
	if err != nil {
		sc.errorf("%s", fileError(dir, err))
		return
	}
	if looksLikeModel(entries) {
		m := &Model{Store: StoreFolder, Path: dir, Name: filepath.Base(dir)}
		sc.scanTree(m, dir)
		sc.report.Models = append(sc.report.Models, m)
		return
	}
	if depth >= maxWalkDepth {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue // links to folders are not followed while walking
		}
		sc.walk(filepath.Join(dir, e.Name()), depth+1)
	}
}

// looksLikeModel reports whether a folder holds a model: a weight file, or
// a model card or config.json next to a license file.
func looksLikeModel(entries []os.DirEntry) bool {
	var card, license bool
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if format, _ := weightFormat(name); format != "" {
			return true
		}
		switch strings.ToLower(name) {
		case "readme.md", "config.json", "model_index.json":
			card = true
		}
		if _, _, ok := textRole(name); ok {
			license = true
		}
	}
	return card && license
}

// weightFormat says whether a file name is a weight file, and what is done
// with it.
func weightFormat(name string) (format, note string) {
	n := strings.ToLower(name)
	switch ext := path.Ext(n); ext {
	case ".gguf":
		return "gguf", ""
	case ".safetensors":
		return "safetensors", ""
	case ".bin", ".pt", ".pth", ".ckpt", ".pkl", ".pickle":
		return "pytorch", "not opened: PyTorch files are pickles, and unpickling runs code"
	case ".onnx", ".h5", ".msgpack", ".tflite", ".mlmodel", ".npz", ".keras", ".pb", ".nemo", ".llamafile":
		return strings.TrimPrefix(ext, "."), "listed only"
	}
	return "", ""
}

// textExtensionsSkipped are extensions of files whose name mentions a
// license but which are code or data, not a license text.
var textExtensionsSkipped = map[string]bool{
	".py": true, ".json": true, ".jsonl": true, ".yaml": true, ".yml": true, ".toml": true,
	".js": true, ".ts": true, ".go": true, ".sh": true, ".ipynb": true, ".html": true,
	".csv": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true,
	".pdf": true, ".zip": true, ".gz": true, ".tar": true, ".model": true, ".tiktoken": true,
}

// textRole says whether a file name is a license, notice or use-policy
// text, and which part of the repository it covers.
func textRole(name string) (role, covers string, ok bool) {
	n := strings.ToLower(name)
	if f, _ := weightFormat(n); f != "" || textExtensionsSkipped[path.Ext(n)] {
		return "", "", false
	}
	switch {
	case containsAny(n, "use_policy", "use-policy", "usepolicy", "acceptable_use", "acceptable-use", "prohibited_use", "prohibited-use"):
		role = "use-policy"
	case strings.HasPrefix(n, "notice"):
		role = "notice"
	case containsAny(n, "license", "licence") || strings.HasPrefix(n, "copying"):
		role = "license"
	default:
		return "", "", false
	}
	switch {
	case containsAny(n, "model", "weight"):
		covers = "model"
	case hasWord(n, "code", "software"):
		covers = "code"
	}
	return role, covers, true
}

// hasWord reports whether one of the words is a whole word of a file name:
// "code" is a word of LICENSE-CODE and code_license.txt, and not of
// LICENSE-encoder or CODELLAMA_LICENSE. A text that covers only the code is
// left out of the model's license, so a loose match here would hide the
// license of the weights.
func hasWord(name string, words ...string) bool {
	for _, w := range strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		for _, want := range words {
			if w == want {
				return true
			}
		}
	}
	return false
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// scanTree reads the evidence in a model folder and its subfolders.
func (sc *scan) scanTree(m *Model, dir string) {
	var visit func(rel string, depth int)
	visit = func(rel string, depth int) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		entries, err := sc.readDir(full)
		if err != nil {
			m.Files = append(m.Files, ModelFile{File: rel, Format: "folder", Error: fileError(rel, err)})
			return
		}
		for _, e := range entries {
			name := path.Join(rel, e.Name())
			if e.IsDir() {
				if depth < maxModelDepth && !strings.HasPrefix(e.Name(), ".") {
					visit(name, depth+1)
				}
				continue
			}
			if !e.Type().IsRegular() && e.Type()&os.ModeSymlink == 0 {
				continue
			}
			sc.scanEntry(m, filepath.Join(dir, filepath.FromSlash(name)), name, depth == 0)
		}
	}
	visit(".", 0)
}

// scanEntry reads one file of a model folder.
func (sc *scan) scanEntry(m *Model, full, rel string, top bool) {
	rel = strings.TrimPrefix(rel, "./")
	base := path.Base(rel)
	if top && strings.EqualFold(base, "README.md") {
		sc.readCard(m, full, rel)
		return
	}
	if role, covers, ok := textRole(base); ok {
		if len(m.Texts) >= maxTexts {
			return
		}
		t := Text{File: rel, Role: role, Covers: covers}
		b, fi, err := sc.root.readFile(full, maxTextFile)
		if fi != nil {
			t.Size = fi.Size()
		}
		if err != nil {
			t.Result, t.Error = ResultNotRead, fileError(rel, err)
		} else {
			sc.s.identify(&t, b)
		}
		m.Texts = append(m.Texts, t)
		return
	}
	if format, note := weightFormat(base); format != "" && len(m.Files) < maxListed {
		mf := ModelFile{File: rel, Format: format, Note: note}
		sc.readWeights(m, &mf, full)
		m.Files = append(m.Files, mf)
	}
}

// readWeights reads the header of a GGUF or safetensors file and adds its
// license keys to the model.
func (sc *scan) readWeights(m *Model, mf *ModelFile, full string) {
	if mf.Format != "gguf" && mf.Format != "safetensors" {
		if _, fi, err := sc.root.stat(full); err != nil {
			mf.Error = fileError(mf.File, err)
		} else {
			mf.Size = fi.Size()
		}
		return
	}
	f, fi, err := sc.root.open(full)
	if err != nil {
		mf.Error = fileError(mf.File, err)
		return
	}
	defer f.Close()
	mf.Size = fi.Size()
	switch mf.Format {
	case "gguf":
		g, err := ReadGGUF(f)
		if err != nil {
			mf.Error = mf.File + ": " + err.Error()
			return
		}
		mf.GGUF = g
		sc.addGGUF(m, mf.File, g)
	case "safetensors":
		st, err := ReadSafetensors(f, fi.Size())
		if err != nil {
			mf.Error = mf.File + ": " + err.Error()
			return
		}
		mf.Safetensors = st
	}
}

// addGGUF adds the license and base model keys of a GGUF header.
func (sc *scan) addGGUF(m *Model, file string, g *GGUF) {
	for _, key := range []string{"general.license", "general.license.name", "general.license.link"} {
		v := strings.TrimSpace(g.String(key))
		if v == "" {
			continue
		}
		d := Declared{File: file, Field: key, Value: v}
		if key != "general.license.link" {
			d.Meaning = sc.meaningOf(v, key == "general.license")
		}
		m.Declared = append(m.Declared, d)
	}
	for i, b := range g.baseModels() {
		v := b["repo_url"]
		if v == "" {
			v = strings.Trim(b["organization"]+"/"+b["name"], "/")
		}
		m.BaseModels = append(m.BaseModels, Declared{File: file, Field: fmt.Sprintf("general.base_model.%d", i), Value: v})
	}
}

// meaningOf resolves a declared value. A license name (license_name,
// general.license.name) is kept only when it is a Hub label or a name the
// catalogue knows from model cards.
func (sc *scan) meaningOf(v string, isLicense bool) *Meaning {
	if !isLicense {
		mn := sc.s.catalog.ResolveName(v)
		if mn.Kind == LabelNotListed {
			return nil
		}
		return &mn
	}
	mn := sc.s.catalog.Resolve(v)
	return &mn
}

// readCard reads the front matter of README.md.
func (sc *scan) readCard(m *Model, full, rel string) {
	b, _, err := sc.root.readFile(full, maxCardFile)
	if err != nil {
		m.Findings = append(m.Findings, Finding{Code: CodeFileNotRead, Review: true, Message: fileError(rel, err)})
		return
	}
	c, err := ParseCard(b)
	if errors.Is(err, errNoFrontMatter) {
		return
	}
	if err != nil {
		m.Findings = append(m.Findings, Finding{Code: CodeFileNotRead, Review: true, Message: rel + ": " + err.Error()})
		return
	}
	m.Card = c
	for _, f := range []struct {
		field     string
		values    []string
		isLicense bool
		resolve   bool
	}{
		{"license", c.License, true, true},
		{"license_name", c.LicenseName, false, true},
		{"license_link", c.LicenseLink, false, false},
	} {
		for _, v := range f.values {
			d := Declared{File: rel, Field: f.field, Value: v}
			if f.resolve {
				d.Meaning = sc.meaningOf(v, f.isLicense)
			}
			m.Declared = append(m.Declared, d)
		}
	}
	for _, v := range c.BaseModel {
		m.BaseModels = append(m.BaseModels, Declared{File: rel, Field: "base_model", Value: v})
	}
}

// scanFile scans a single GGUF or safetensors file as a model.
func (sc *scan) scanFile(p string) {
	base := filepath.Base(p)
	format, note := weightFormat(base)
	if format != "gguf" && format != "safetensors" {
		sc.errorf("%s is not a GGUF or safetensors file, or a folder", p)
		return
	}
	m := &Model{Store: StoreFile, Path: p, Name: base}
	mf := ModelFile{File: base, Format: format, Note: note}
	sc.readWeights(m, &mf, p)
	m.Files = append(m.Files, mf)
	sc.report.Models = append(sc.report.Models, m)
}
