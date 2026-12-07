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
	"io/fs"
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
		sc.failed(snapshots, err)
		return
	}
	for _, e := range entries {
		// A snapshot is a folder. One that is a link is listed only when it
		// leads to a folder inside the repository (readDir checks).
		link := e.Type()&os.ModeSymlink != 0
		if (!e.IsDir() && !link) || (only != "" && e.Name() != only) {
			continue
		}
		dir := filepath.Join(snapshots, e.Name())
		files, err := sc.readDir(dir)
		if err != nil {
			if !link || !errors.Is(err, errNotFolder) {
				sc.failed(dir, err)
			}
			continue
		}
		if !sc.once(StoreHuggingFace, dir, e.Name()) {
			continue
		}
		m := &Model{Store: StoreHuggingFace, Path: sc.shown(dir), Name: repoName(repo), Revision: e.Name(), Refs: refs[e.Name()]}
		sc.report.Models = append(sc.report.Models, m)
		sc.scanTree(m, dir, files, false, 0)
		sc.noExist(m, filepath.Join(repo, ".no_exist", e.Name()))
	}
}

// readRefs maps each commit to the refs (main, pr/1, a tag) that point to
// it. A repository without refs/ is usual: a snapshot can be downloaded by
// its commit.
func (sc *scan) readRefs(repo string) map[string][]string {
	out := map[string][]string{}
	base := filepath.Join(repo, "refs")
	sc.walkFolders(base, nil, maxRefDepth, func(rel string, entries []os.DirEntry) bool {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := path.Join(rel, e.Name())
			b, _, err := sc.root.readFile(filepath.Join(base, filepath.FromSlash(name)), maxRefFile)
			if c := strings.TrimSpace(string(b)); err == nil && commitRE.MatchString(c) {
				out[c] = append(out[c], name)
			}
		}
		return true
	}, func(rel string, err error) {
		if rel != "." || !errors.Is(err, fs.ErrNotExist) {
			sc.failed(filepath.Join(base, filepath.FromSlash(rel)), err)
		}
	})
	for _, r := range out {
		sort.Strings(r)
	}
	return out
}

// noExist sets m.Missing: the files that huggingface_hub recorded as absent
// from the revision, in dir (.no_exist/<commit>). Most revisions have no
// such folder.
//
// dir is built from names, not taken from a listing, so it may be a link to
// any folder. readDir refuses one that leaves the repository; the model
// then gets a finding, and no name from outside is reported.
func (sc *scan) noExist(m *Model, dir string) {
	var more leftOut
	sc.walkFolders(dir, nil, maxModelDepth, func(rel string, entries []os.DirEntry) bool {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if name := path.Join(rel, e.Name()); len(m.Missing) < maxListed {
				m.Missing = append(m.Missing, name)
			} else {
				more.add(name)
			}
		}
		return true
	}, func(rel string, err error) {
		if rel == "." && errors.Is(err, fs.ErrNotExist) {
			return
		}
		notRead(m, "%s", fileError(path.Join(".no_exist", m.Revision, rel), err))
	})
	sort.Strings(m.Missing)
	if more.count > 0 {
		notRead(m, ".no_exist names more than %d files as absent from the repository: %d are not listed, the first is %s", maxListed, more.count, more.first)
	}
}
