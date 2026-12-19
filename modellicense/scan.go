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
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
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

	// unreadCard names the model card when it was there but could not be
	// read: the license it may declare is not known.
	unreadCard string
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

// The formats of a weight file that the scanner knows by name. A weight
// file that is only listed has its extension as format ("onnx", "h5").
const (
	FormatGGUF        = "gguf"
	FormatSafetensors = "safetensors"
	// FormatPyTorch: a pickle (.bin, .pt, .pth, .ckpt, .pkl, .pickle). It
	// is never opened.
	FormatPyTorch = "pytorch"
)

// ModelFile is a weight file.
type ModelFile struct {
	File string `json:"file"`
	// Format is FormatGGUF, FormatSafetensors, FormatPyTorch or, for a file
	// that is only listed, its extension.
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

	// listed holds the location of each model in Models (see scan.once).
	listed map[string]bool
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
	// maxEntries is the const of that name; tests set a smaller one.
	maxEntries int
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
	return &Scanner{opts: opts, classifier: c, catalog: cat, maxEntries: maxEntries}, nil
}

// Limits of the walk and of the files read. What a limit leaves out is
// said in the report: as a finding of the model that needs review, or as
// an error of the report.
const (
	// The largest files read whole. A larger one is reported as not read.
	maxTextFile  = 1 << 20 // a license, notice or policy text
	maxCardFile  = 1 << 20 // README.md
	maxSmallFile = 1 << 20 // pipeline index, Ollama manifest or manifest blob
	// maxRefFile: a ref of a Hugging Face repository holds one commit
	// hash. 256 bytes is room for a SHA-256 hash and a line end; a longer
	// file is not a ref.
	maxRefFile = 256

	// maxWalkDepth: folders below the scanned one in which a model is
	// looked for.
	maxWalkDepth = 64
	// maxModelDepth: folders below a model folder that belong to the model.
	maxModelDepth = 4
	// maxRefDepth: folders below refs/ of a Hugging Face repository
	// (refs/pr/1, refs/tags/v1).
	maxRefDepth = 3
	// maxManifestDepth: folders below manifests/ of an Ollama store. A
	// manifest is at host/namespace/model/tag; a registry path can be
	// longer.
	maxManifestDepth = 5

	// maxEntries: files and folders listed below one path given to Scan,
	// all its models together. The scan of the path stops there, with an
	// error of the report.
	maxEntries = 20000
	// dirBatch: entries of a folder listed in one step, so that a huge
	// folder is not read whole before the count is checked.
	dirBatch = 1024

	// maxTexts: texts read per model, at most 64 files of 1 MiB to
	// identify. maxListed: weight files and missing names per model. What
	// is left out gives a finding that needs review.
	maxTexts  = 64
	maxListed = 1 << 10

	// maxOllamaManifests: manifests that a manifest list of an Ollama model
	// may name. maxOllamaLayers: layers of one Ollama model that are looked
	// at, of all its manifests together. A real model has fewer than ten.
	maxOllamaManifests = 16
	maxOllamaLayers    = 256
	// maxHashBlob: the largest Ollama blob hashed with VerifyAllBlobs.
	maxHashBlob = 64 << 30
)

// scan is the state of one Scan call for one path.
type scan struct {
	s      *Scanner
	root   *root
	report *Report
	// given is the path as it was passed to Scan, abs the same path made
	// absolute. Files are read by absolute path and shown by the given one.
	given, abs string
	// entries counts the files and folders listed; full is set when it
	// passed maxEntries.
	entries int
	full    bool
	// What was read from the blobs of an Ollama store, by digest: models
	// of one family share their license layer and often their weights.
	ollamaManifests map[string]ollamaSub
	ollamaTexts     map[string]Text
	ollamaFiles     map[string]ModelFile
}

// newScan starts the scan of one path given to Scan. abs is the path made
// absolute; reads are confined to rootDir. It returns nil, after recording
// the error, when rootDir cannot be resolved.
func (s *Scanner) newScan(r *Report, given, abs, rootDir string) *scan {
	rt, err := newRoot(rootDir)
	if err != nil {
		r.Errors = append(r.Errors, fileError(given, err))
		return nil
	}
	return &scan{
		s: s, root: rt, report: r, given: given, abs: abs,
		ollamaManifests: map[string]ollamaSub{},
		ollamaTexts:     map[string]Text{},
		ollamaFiles:     map[string]ModelFile{},
	}
}

// once reports whether the model of store at dir (and revision, for a
// snapshot) is not yet in the report, and records it. A model reached by
// two paths given to Scan (a folder and its parent, the same folder twice,
// a link to it) is listed once, where it was reached first.
func (sc *scan) once(store, dir, revision string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	key := store + "\x00" + dir + "\x00" + revision
	if sc.report.listed[key] {
		return false
	}
	if sc.report.listed == nil {
		sc.report.listed = map[string]bool{}
	}
	sc.report.listed[key] = true
	return true
}

func (sc *scan) errorf(format string, args ...any) {
	sc.report.Errors = append(sc.report.Errors, fmt.Sprintf(format, args...))
}

// shown returns the absolute path p as the report shows it: the path given
// to Scan stays as it was written, and so does what is below it.
func (sc *scan) shown(p string) string {
	rel, err := filepath.Rel(sc.abs, p)
	switch {
	case err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)):
		return p
	case rel == ".":
		return sc.given
	}
	return filepath.Join(sc.given, rel)
}

// failed records, as an error of the report, that the file or folder p
// could not be read.
func (sc *scan) failed(p string, err error) {
	if errors.Is(err, errEntryLimit) {
		return // readDir reported it, once, when the limit was reached
	}
	sc.errorf("%s", fileError(sc.shown(p), err))
}

// notRead adds a finding that needs review: a part of the model was not
// read, so the report may lack a license text or a declared value.
func notRead(m *Model, format string, args ...any) {
	m.Findings = append(m.Findings, Finding{Code: CodeFileNotRead, Review: true, Message: fmt.Sprintf(format, args...)})
}

// readDir lists the folder dir, sorted by name, and counts its entries
// against maxEntries.
//
// dir goes through root.openDir first. A folder found in a listing is
// never a link (IsDir is false for one), but a path built from names is
// not checked that way: .no_exist/<commit>, refs or a snapshot may be a
// link to any folder, and os.ReadDir would follow it.
//
// When the count passes maxEntries the scan of this path is over: readDir
// records one error in the report, and this call and every later one
// return errEntryLimit.
func (sc *scan) readDir(dir string) ([]os.DirEntry, error) {
	if sc.full {
		return nil, errEntryLimit
	}
	f, err := sc.root.openDir(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var entries []os.DirEntry
	for {
		batch, err := f.ReadDir(dirBatch)
		entries = append(entries, batch...)
		sc.entries += len(batch)
		if sc.entries > sc.s.maxEntries {
			sc.full = true
			sc.errorf("%s holds more than %d files and folders: the scan stopped in %s; what comes after it was not read", sc.given, sc.s.maxEntries, sc.shown(dir))
			return nil, errEntryLimit
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

// walkFolders lists dir and the folders below it, at most maxDepth folders
// down, and calls each for every folder it listed. rel is the folder's path
// below dir, with slashes, and "." for dir itself. each returns false to
// leave the folders below that one alone. top holds the entries of dir if
// the caller has listed it already, and is nil otherwise.
//
// Hidden folders (.git, .cache) are not entered. A link to a folder is not
// followed: IsDir is false for a link. A folder that cannot be listed is
// passed to failed and left out; when the reason is the entry limit, the
// walk ends there.
func (sc *scan) walkFolders(dir string, top []os.DirEntry, maxDepth int, each func(rel string, entries []os.DirEntry) bool, failed func(rel string, err error)) {
	var visit func(rel string, entries []os.DirEntry, depth int) bool
	visit = func(rel string, entries []os.DirEntry, depth int) bool {
		if entries == nil {
			var err error
			if entries, err = sc.readDir(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				failed(rel, err)
				return !errors.Is(err, errEntryLimit)
			}
		}
		if !each(rel, entries) {
			return true
		}
		if depth >= maxDepth {
			sc.reportDepthLimit(filepath.Join(dir, filepath.FromSlash(rel)), entries, maxDepth)
			return true
		}
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !visit(path.Join(rel, e.Name()), nil, depth+1) {
				return false
			}
		}
		return true
	}
	visit(".", top, 0)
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
	// The names of the path say what it is (models--org--name, snapshots),
	// so they are read from the absolute path: "." has no names.
	//
	// ATTENTION: the links of the path are not resolved for this. A link
	// to a snapshot, under another name, is scanned as a plain folder: its
	// files lead out of it, to blobs/, and are reported as not read.
	abs, err := filepath.Abs(p)
	if err != nil {
		r.Errors = append(r.Errors, fileError(p, err))
		return
	}
	if !fi.IsDir() {
		// A file named on the command line may be a link: read it where it
		// is. It keeps the name it was given by: a file of a snapshot is a
		// link to a blob, whose name is a hash.
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			r.Errors = append(r.Errors, fileError(p, err))
			return
		}
		if sc := s.newScan(r, p, abs, filepath.Dir(real)); sc != nil {
			sc.scanFile(abs)
		}
		return
	}
	name, parent := filepath.Base(abs), filepath.Dir(abs)
	switch {
	case filepath.Base(parent) == "snapshots" && isHFRepoName(filepath.Base(filepath.Dir(parent))):
		// A snapshot links to blobs/ two levels up: scan from the repository.
		repo := filepath.Dir(parent)
		if sc := s.newScan(r, p, abs, repo); sc != nil {
			sc.scanHFRepo(repo, name)
		}
	case name == "snapshots" && isHFRepoName(filepath.Base(parent)):
		// The snapshots folder of a repository: scan the repository.
		if sc := s.newScan(r, p, abs, parent); sc != nil {
			sc.scanHFRepo(parent, "")
		}
	case (name == "snapshots" && isHFOtherRepoName(filepath.Base(parent))) ||
		(filepath.Base(parent) == "snapshots" && isHFOtherRepoName(filepath.Base(filepath.Dir(parent)))):
		r.Errors = append(r.Errors, notAModel(p))
	default:
		if sc := s.newScan(r, p, abs, abs); sc != nil {
			sc.walk(abs, name, 0, nil, ".")
		}
	}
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

// notAModel is the error for a dataset or a Space that was asked for.
func notAModel(p string) string {
	return p + " is a dataset or a Space of a Hugging Face cache, not a model"
}

// isRealDir reports whether p is a folder, and not a link to one: it does
// not follow a link (Lstat). The walk uses it to tell a store by the
// folders it holds, without leaving the scanned folder.
func isRealDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// walk looks for model stores and model folders under dir, a folder at
// depth folders below the scanned path. name is the name of dir.
func (sc *scan) walk(dir, name string, depth int, parent *evidence, rel string) {
	if sc.full {
		return
	}
	switch {
	case isHFRepoName(name) && isRealDir(filepath.Join(dir, "snapshots")):
		sc.scanHFRepo(dir, "")
		return
	case isRealDir(filepath.Join(dir, "blobs")) && (isRealDir(filepath.Join(dir, "manifests")) || isRealDir(filepath.Join(dir, "manifests-v2"))):
		sc.scanOllama(dir)
		return
	case isHFOtherRepoName(name) && isRealDir(filepath.Join(dir, "snapshots")):
		// A dataset has a card and often a license file, so its snapshot
		// would pass for a model folder. It is not a model: skip it, and
		// say so only when it is the path that was asked for.
		if depth == 0 {
			sc.errorf("%s", notAModel(sc.shown(dir)))
		}
		return
	}
	entries, err := sc.readDir(dir)
	if err != nil {
		if parent != nil {
			notRead(parent.model, "%s", fileError(rel, err))
		}
		sc.failed(dir, err)
		return
	}

	// Decide ownership before collecting any terms. A child with its own
	// weights starts a new inventory unless it is part of the model above.
	var m Model
	var terms, readme, modelWeights bool
	export := rel == "onnx" || rel == "openvino" || rel == "gguf"
	var index, modules string
	coreFile := -1
	weightCount := 0
	for i, e := range entries {
		if e.IsDir() {
			continue
		}
		file := e.Name()
		switch strings.ToLower(file) {
		case "readme.md":
			readme = true
			sc.readCard(&m, filepath.Join(dir, file), file)
		case "model_index.json":
			index = file
		case "modules.json":
			modules = file
		}
		if format, _ := weightFormat(file); format != "" {
			weightCount++
			switch format {
			case FormatSafetensors, FormatGGUF, "onnx":
				modelWeights = true
			case FormatPyTorch:
				modelWeights = modelWeights || strings.EqualFold(file, "pytorch_model.bin")
			}
			// A mixed folder cannot safely inherit one license.
			export = export && exportWeight(rel, file, format)
			if parent != nil && parent.coreML[rel] == file {
				coreFile = i
			}
		}
		if _, _, ok := textRole(file); ok {
			terms = true
		}
	}
	declared := len(m.Declared) > 0 || len(m.BaseModels) > 0
	// A pipeline index counts beside a card declaration or terms: a
	// software folder with neither is not a pipeline.
	var components map[string]bool
	if index != "" && (declared || terms) {
		components = sc.pipelineComponents(filepath.Join(dir, index))
	} else if index == "" && declared && modules != "" {
		components = sc.moduleComponents(filepath.Join(dir, modules))
	}
	core := coreBundle(dir, name)
	// With no root weights, a card covers the modules it names and a
	// direct ONNX export. With no modules, do not collect unrelated terms
	// from empty folders or siblings.
	weights := weightCount > 0
	onnx := rel == "onnx" && weights && export
	if parent != nil && parent.cardOnly && len(parent.components) == 0 && !(onnx && !readme && !terms) {
		parent = nil
	}
	// An index is authoritative. Never fall back to guessing exports
	// when it omits a component or cannot be read.
	component := parent != nil && !readme && !terms &&
		(parent.components[rel] || parent.variants && export || parent.cardOnly && onnx || coreFile >= 0)
	// Split mixed bundle folders by file. Keep walking subdirectories
	// under the bundle so a loose sibling cannot take its weights too.
	if component && coreFile >= 0 && weightCount > 1 {
		if !sc.once(StoreFolder, dir, "") {
			return
		}
		parent.collect(sc, dir, rel, entries[coreFile:coreFile+1])
		m.Store, m.Path, m.Name = StoreFolder, sc.shown(dir), name
		sc.report.Models = append(sc.report.Models, &m)
		loose := evidence{model: &m}
		other := append(entries[:coreFile:coreFile], entries[coreFile+1:]...)
		loose.collect(sc, dir, ".", other)
		loose.finish()
	} else if (weights && !component) || declared || core != nil || len(components) > 0 || (m.unreadCard != "" && (terms || index != "")) {
		if !sc.once(StoreFolder, dir, "") {
			return
		}
		m.Store, m.Path, m.Name = StoreFolder, sc.shown(dir), name
		sc.report.Models = append(sc.report.Models, &m)
		parent = &evidence{model: &m, components: components, coreML: core, variants: index == "" && declared && modelWeights}
		rel = "."
		defer parent.finish()
		parent.collect(sc, dir, rel, entries)
		if !weights && core == nil {
			if declared && index == "" {
				parent.cardOnly = true
			} else if len(components) == 0 {
				parent = nil
			}
		}
	} else if parent != nil {
		// Discovery continues beyond the evidence limit. Only report an
		// omission when an actual terms file would have been collected.
		if strings.Count(rel, "/")+1 <= maxModelDepth {
			parent.collect(sc, dir, rel, entries)
		} else if terms {
			sc.errorf("%s: terms skipped beyond model depth limit %d", sc.shown(dir), maxModelDepth)
			notRead(parent.model, "%s: terms beyond model depth limit %d", rel, maxModelDepth)
		}
	}
	if depth >= maxWalkDepth {
		sc.reportDepthLimit(dir, entries, maxWalkDepth)
		return
	}
	for _, e := range entries {
		// Hidden folders (.git, .cache, .locks) are skipped. Links to
		// folders are not followed while walking: IsDir is false for a
		// link.
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		childRel := path.Join(rel, e.Name())
		sc.walk(filepath.Join(dir, e.Name()), e.Name(), depth+1, parent, childRel)
	}
}

// Report the first visible child omitted at each boundary. Hidden directories
// and directory symlinks are excluded even below the limit.
func (sc *scan) reportDepthLimit(dir string, entries []os.DirEntry, limit int) {
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			sc.errorf("%s: folder skipped at depth limit %d", sc.shown(filepath.Join(dir, e.Name())), limit)
			return
		}
	}
}

// A Diffusers index maps direct component names to [library, class] pairs.
// Never use index keys as filesystem paths. Unrecognized or unreadable
// indexes fall back to independent discovery, without license inheritance.
func (sc *scan) pipelineComponents(file string) map[string]bool {
	data, _, err := sc.root.readFile(file, maxSmallFile)
	if err != nil {
		return nil
	}
	var index map[string]json.RawMessage
	var class string
	if json.Unmarshal(data, &index) != nil || json.Unmarshal(index["_class_name"], &class) != nil || strings.TrimSpace(class) == "" {
		return nil
	}
	components := make(map[string]bool)
	for name, value := range index {
		if strings.HasPrefix(name, "_") || strings.ContainsAny(name, `/\`) {
			continue
		}
		var pair []string
		if json.Unmarshal(value, &pair) == nil && len(pair) == 2 && strings.TrimSpace(pair[0]) != "" && strings.TrimSpace(pair[1]) != "" {
			components[name] = true
		}
	}
	return components
}

const coreDir = "Data/com.apple.CoreML"

// The weight files of a Core ML bundle, by the folder inside the bundle
// that holds each. A compiled model also holds coremldata.bin in its own
// folder.
var (
	corePackage  = map[string]string{coreDir: "model.mlmodel", coreDir + "/weights": "weight.bin"}
	coreCompiled = map[string]string{"analytics": "coremldata.bin", "weights": "weight.bin"}
)

// coreBundle returns the weight files of the Core ML bundle in dir, or
// nil. A model package (.mlpackage) and a compiled model (.mlmodelc) are
// bundles when their main file is there.
func coreBundle(dir, name string) map[string]string {
	switch strings.ToLower(path.Ext(name)) {
	case ".mlpackage":
		data := filepath.Join(dir, "Data")
		model := filepath.Join(data, "com.apple.CoreML")
		if isRealDir(data) && isRealDir(model) && isRegular(filepath.Join(model, "model.mlmodel")) {
			return corePackage
		}
	case ".mlmodelc":
		if isRegular(filepath.Join(dir, "coremldata.bin")) {
			return coreCompiled
		}
	}
	return nil
}

func isRegular(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode().IsRegular()
}

// moduleComponents returns the direct folders that a Sentence Transformers
// modules.json names. Only the module types of the library count. Never
// resolve a supplied path on disk or treat an arbitrary application
// modules.json as a model index.
func (sc *scan) moduleComponents(file string) map[string]bool {
	data, _, err := sc.root.readFile(file, maxSmallFile)
	var modules []struct{ Path, Type string }
	if err != nil || json.Unmarshal(data, &modules) != nil {
		return nil
	}
	components := make(map[string]bool)
	for _, module := range modules {
		name := module.Path
		if knownModule(module.Type) && name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`) {
			components[name] = true
		}
	}
	return components
}

// Concrete exports from sentence_transformers/models/__init__.py at v5.1.2.
// Unknown classes cannot establish ownership, even in the same namespace.
func knownModule(t string) bool {
	class, ok := strings.CutPrefix(t, "sentence_transformers.models.")
	if !ok {
		return false
	}
	switch class {
	case "Asym", "BoW", "CLIPModel", "CNN", "Dense", "Dropout", "LayerNorm",
		"LSTM", "Normalize", "Pooling", "Router", "StaticEmbedding", "Transformer",
		"WeightedLayerPooling", "WordEmbeddings", "WordWeights":
		return true
	}
	return false
}

// weightFormat says whether a file name is a weight file, and what is done
// with it.
func weightFormat(name string) (format, note string) {
	n := strings.ToLower(name)
	switch ext := path.Ext(n); ext {
	case ".gguf":
		return FormatGGUF, ""
	case ".safetensors":
		return FormatSafetensors, ""
	case ".bin", ".pt", ".pth", ".ckpt", ".pkl", ".pickle":
		return FormatPyTorch, "not opened: PyTorch files are pickles, and unpickling runs code"
	case ".onnx", ".h5", ".msgpack", ".tflite", ".mlmodel", ".npz", ".keras", ".pb", ".nemo", ".llamafile":
		return strings.TrimPrefix(ext, "."), "listed only"
	}
	return "", ""
}

// exportWeight reports whether a weight file is what the export folder
// of that name holds by convention: .onnx files in onnx/, .gguf files in
// gguf/, and in openvino/ the files openvino_model.bin and
// openvino_model_qint8_quantized.bin.
func exportWeight(folder, file, format string) bool {
	switch folder {
	case "onnx":
		return format == "onnx"
	case "gguf":
		return format == FormatGGUF
	case "openvino":
		n := strings.ToLower(file)
		return n == "openvino_model.bin" || n == "openvino_model_qint8_quantized.bin"
	}
	return false
}

// textExtensionsSkipped are extensions of files whose name mentions a
// license but which are code or data, not a license text. They are not
// listed.
var textExtensionsSkipped = map[string]bool{
	".py": true, ".json": true, ".jsonl": true, ".yaml": true, ".yml": true, ".toml": true,
	".js": true, ".ts": true, ".go": true, ".sh": true, ".ipynb": true,
	".csv": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true,
	".zip": true, ".gz": true, ".tar": true, ".model": true, ".tiktoken": true,
}

// documentFormats are extensions of documents the scanner cannot read: it
// reads plain text only.
//
// ATTENTION: a license kept as LICENSE.pdf is listed as not read, which
// needs review. It is not skipped: some publishers ship the license only
// as a PDF, and the model would then show as having no license file.
var documentFormats = map[string]string{
	".pdf":  "a PDF file",
	".html": "an HTML page",
	".htm":  "an HTML page",
	".docx": "a Word document",
	".doc":  "a Word document",
	".odt":  "an OpenDocument text",
	".rtf":  "an RTF document",
}

// Match the entire lower-case stem. "model" can also name a software
// product, and "weights" can appear in a disclaimer.
var modelLicenseStem = regexp.MustCompile(`^((licen[cs]e|copying)[ ._-](models?|weights?)|(models?|weights?)[ ._-]licen[cs]e)$`)

func explicitModelLicense(name string) bool {
	ext := path.Ext(name)
	if documentFormats[ext] != "" || ext == ".md" || ext == ".txt" || ext == ".rst" || ext == ".markdown" {
		name = strings.TrimSuffix(name, ext)
	}
	return modelLicenseStem.MatchString(name)
}

// textRole says whether a file name is a license, notice or use-policy
// text, and which part of the repository it covers. A name counts when it
// holds "license" or "licence" anywhere, starts with "copying" or "notice",
// or names a use policy.
func textRole(name string) (role, covers string, ok bool) {
	n := strings.ToLower(name)
	if f, _ := weightFormat(n); f != "" || textExtensionsSkipped[path.Ext(n)] {
		return "", "", false
	}
	switch {
	case containsAny(n, "use_policy", "use-policy", "usepolicy", "acceptable_use", "acceptable-use", "prohibited_use", "prohibited-use"):
		role = RoleUsePolicy
	case strings.HasPrefix(n, "notice"):
		role = RoleNotice
	case containsAny(n, "license", "licence") || strings.HasPrefix(n, "copying"):
		role = RoleLicense
	default:
		return "", "", false
	}
	switch {
	case hasWord(n, "code", "software"):
		covers = CoversCode
	case role == RoleLicense && explicitModelLicense(n):
		covers = CoversModel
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

// mainLicenseFile reports whether a file name starts as the license of a
// repository usually does: LICENSE, LICENCE, COPYING.
func mainLicenseFile(name string) bool {
	n := strings.ToLower(name)
	return strings.HasPrefix(n, "license") || strings.HasPrefix(n, "licence") || strings.HasPrefix(n, "copying")
}

// leftOut counts the files of a model that a limit left out, and names the
// first.
type leftOut struct {
	count int
	first string
}

func (l *leftOut) add(name string) {
	if l.count == 0 {
		l.first = name
	}
	l.count++
}

// evidence accumulates per-model limits across directories. Plain folders
// share the discovery walk, while each Hub snapshot has a fixed boundary.
type evidence struct {
	model        *Model
	components   map[string]bool
	variants     bool              // direct children may hold more weights of the model
	cardOnly     bool              // a card and no weights: a direct onnx/ export belongs to it
	coreML       map[string]string // in a Core ML bundle: its weight files, by folder
	texts, files leftOut
}

func (sc *scan) scanSnapshot(m *Model, dir string, top []os.DirEntry) {
	ev := evidence{model: m}
	sc.walkFolders(dir, top, maxModelDepth, func(rel string, entries []os.DirEntry) bool {
		ev.collect(sc, filepath.Join(dir, filepath.FromSlash(rel)), rel, entries)
		return true
	}, func(rel string, err error) {
		// The folder may hold a license text or a weight file.
		if rel == "." {
			rel = "the model folder"
		}
		notRead(m, "%s", fileError(rel, err))
	})
	ev.finish()
}

func (ev *evidence) collect(sc *scan, dir, rel string, entries []os.DirEntry) {
	// The license files first: when the model has more texts than
	// maxTexts, the ones left out are not the license of the model.
	for _, first := range []bool{true, false} {
		for _, e := range entries {
			// Every entry but a folder goes to scanEntry, so that a
			// pipe, a socket or a device named LICENSE is reported as
			// not read instead of passing for a missing license.
			// root.open checks the type before it opens: they are
			// never opened. A link is resolved there and refused if it
			// leaves the root.
			if e.IsDir() || mainLicenseFile(e.Name()) != first {
				continue
			}
			name := path.Join(rel, e.Name())
			sc.scanEntry(ev.model, filepath.Join(dir, e.Name()), name, rel == ".", &ev.texts, &ev.files)
		}
	}
}

func (ev *evidence) finish() {
	m, texts, files := ev.model, ev.texts, ev.files
	if texts.count > 0 {
		notRead(m, "the model has more than %d license, notice and policy texts: %d were not read, the first is %s", maxTexts, texts.count, texts.first)
	}
	if files.count > 0 {
		notRead(m, "the model has more than %d weight files: %d are not listed, the first is %s", maxListed, files.count, files.first)
	}
}

// scanEntry reads one file of a model folder: the card (README.md at the
// top of the folder), a license, notice or policy text, or a weight file.
// A file that a limit leaves out is counted in texts or files.
func (sc *scan) scanEntry(m *Model, full, rel string, top bool, texts, files *leftOut) {
	base := path.Base(rel)
	if top && strings.EqualFold(base, "README.md") {
		// Plain folders already read the card during discovery.
		if m.Store == StoreHuggingFace {
			sc.readCard(m, full, rel)
		}
		return
	}
	if role, covers, ok := textRole(base); ok {
		if len(m.Texts) >= maxTexts {
			texts.add(rel)
			return
		}
		t := Text{File: rel, Role: role, Covers: covers}
		if kind := documentFormats[strings.ToLower(path.Ext(base))]; kind != "" {
			if _, fi, err := sc.root.stat(full); err != nil {
				t.Error = fileError(rel, err)
			} else {
				t.Size = fi.Size()
				t.Error = rel + " is " + kind + ": the scanner reads plain text only, so its terms need reading by hand"
			}
			t.Result = ResultNotRead
			m.Texts = append(m.Texts, t)
			return
		}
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
	if format, note := weightFormat(base); format != "" {
		if len(m.Files) >= maxListed {
			files.add(rel)
			return
		}
		mf := ModelFile{File: rel, Format: format, Note: note}
		sc.readWeights(m, &mf, full)
		m.Files = append(m.Files, mf)
	}
}

// readWeights reads the header of a GGUF or safetensors file and adds its
// license keys to the model.
func (sc *scan) readWeights(m *Model, mf *ModelFile, full string) {
	if mf.Format != FormatGGUF && mf.Format != FormatSafetensors {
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
	case FormatGGUF:
		g, err := ReadGGUF(f)
		if err != nil {
			mf.Error = mf.File + ": " + err.Error()
			return
		}
		mf.GGUF = g
		sc.addGGUF(m, mf.File, g)
	case FormatSafetensors:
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
		v := strings.TrimSpace(g.StringValue(key))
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
		if v == "" {
			continue // the header counts a base model and does not name it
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
		m.unreadCard = rel
		return
	}
	c, err := ParseCard(b)
	if errors.Is(err, errNoFrontMatter) {
		return
	}
	if err != nil {
		m.Findings = append(m.Findings, Finding{Code: CodeFileNotRead, Review: true, Message: rel + ": " + err.Error()})
		m.unreadCard = rel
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
	if format != FormatGGUF && format != FormatSafetensors {
		sc.errorf("%s is not a GGUF or safetensors file, or a folder", sc.shown(p))
		return
	}
	if !sc.once(StoreFile, p, "") {
		return
	}
	m := &Model{Store: StoreFile, Path: sc.shown(p), Name: base}
	mf := ModelFile{File: base, Format: format, Note: note}
	sc.readWeights(m, &mf, p)
	m.Files = append(m.Files, mf)
	sc.report.Models = append(sc.report.Models, m)
}
