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
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// A Hugging Face cache (https://huggingface.co/docs/huggingface_hub/guides/manage-cache)
// holds one folder per repository:
//
//	models--<org>--<name>/
//	  refs/main               the commit that "main" points to
//	  blobs/<hash>            file contents
//	  snapshots/<commit>/...  the files of a commit, as links into blobs/
//	  .no_exist/<commit>/...  empty files: names the Hub said do not exist

// commitRE matches a git commit hash, the name of a snapshot.
var commitRE = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// DefaultHuggingFaceCache returns where huggingface_hub keeps its cache:
// $HF_HUB_CACHE, $HF_HOME/hub, or huggingface/hub in $XDG_CACHE_HOME or
// ~/.cache.
func DefaultHuggingFaceCache() string {
	if d := os.Getenv("HF_HUB_CACHE"); d != "" {
		return d
	}
	if d := os.Getenv("HF_HOME"); d != "" {
		return filepath.Join(d, "hub")
	}
	if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "huggingface", "hub")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "huggingface", "hub")
}

// repoName turns "models--org--name" into "org/name".
func repoName(dir string) string {
	n := strings.TrimPrefix(filepath.Base(dir), "models--")
	return strings.Replace(n, "--", "/", 1)
}

// scanHFRepo scans the snapshots of one repository of a Hugging Face cache,
// or only the snapshot named only.
func (sc *scan) scanHFRepo(repo, only string) {
	refs := sc.readRefs(repo)
	snapshots := filepath.Join(repo, "snapshots")
	entries, err := sc.readDir(snapshots)
	if err != nil {
		sc.errorf("%s", fileError(snapshots, err))
		return
	}
	for _, e := range entries {
		if !e.IsDir() || (only != "" && e.Name() != only) {
			continue
		}
		dir := filepath.Join(snapshots, e.Name())
		m := &Model{Store: StoreHuggingFace, Path: dir, Name: repoName(repo), Revision: e.Name(), Refs: refs[e.Name()]}
		sc.scanTree(m, dir)
		m.Missing = sc.noExist(filepath.Join(repo, ".no_exist", e.Name()))
		sc.report.Models = append(sc.report.Models, m)
	}
}

// readRefs maps each commit to the refs (main, pr/1, a tag) that point to
// it.
func (sc *scan) readRefs(repo string) map[string][]string {
	out := map[string][]string{}
	base := filepath.Join(repo, "refs")
	var visit func(rel string, depth int)
	visit = func(rel string, depth int) {
		entries, err := sc.readDir(filepath.Join(base, filepath.FromSlash(rel)))
		if err != nil {
			return
		}
		for _, e := range entries {
			name := path.Join(rel, e.Name())
			if e.IsDir() {
				if depth < 3 {
					visit(name, depth+1)
				}
				continue
			}
			b, _, err := sc.root.readFile(filepath.Join(base, filepath.FromSlash(name)), 256)
			if c := strings.TrimSpace(string(b)); err == nil && commitRE.MatchString(c) {
				out[c] = append(out[c], strings.TrimPrefix(name, "./"))
			}
		}
	}
	visit(".", 0)
	for _, r := range out {
		sort.Strings(r)
	}
	return out
}

// noExist lists the files that huggingface_hub recorded as absent from a
// revision.
func (sc *scan) noExist(dir string) []string {
	var out []string
	var visit func(rel string, depth int)
	visit = func(rel string, depth int) {
		entries, err := sc.readDir(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return
		}
		for _, e := range entries {
			name := path.Join(rel, e.Name())
			switch {
			case e.IsDir() && depth < maxModelDepth:
				visit(name, depth+1)
			case !e.IsDir() && len(out) < maxListed:
				out = append(out, strings.TrimPrefix(name, "./"))
			}
		}
	}
	visit(".", 0)
	sort.Strings(out)
	return out
}
