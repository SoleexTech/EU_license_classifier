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

// This program writes modellicense/catalog.json, the data that
// identify_model_license uses to read the licenses a model declares.
//
// It reads sources.json, which pins every source to a URL and a SHA-256,
// downloads each source (with TLS certificate checks), checks its SHA-256,
// and builds the catalogue. The catalogue holds:
//
//   - the Hugging Face Hub's list of license labels, each mapped to the
//     license it stands for: a label that is an SPDX identifier in lower
//     case ("apache-2.0") maps to it, an alias in sources.json maps a label
//     by hand and says why, an entry maps the labels it lists ("llama3.1"),
//     and every other label maps to nothing;
//   - the entries: one per version of a custom model license or use
//     policy, kept as a fingerprint (hashes, never the text), with its
//     ScanCode LicenseDB key where ScanCode holds the same terms, and the
//     conditions its text sets, from conditions.json.
//
// Before writing, it checks that each published copy is identified as its
// own entry, that changed copies need review, and that the anchor of every
// condition is found once, inside one sentence, in every copy. A changed source fails
// the run: review the new file, then update its URL and SHA-256 in
// sources.json.
//
// It is a separate module, so that it is not part of the Go build. Run it
// from the repository root:
//
//	go -C scripts/modellicense run .          # rewrite the catalogue
//	go -C scripts/modellicense run . -check   # compare instead
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/licensetype"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

var (
	sourcesPath    = flag.String("sources", "sources.json", "hand-written list of sources")
	conditionsPath = flag.String("conditions", "conditions.json", "hand-written conditions of each entry")
	outPath        = flag.String("out", "../../modellicense/catalog.json", "catalogue to write")
	corpusDir      = flag.String("corpus", "../../corpus", "the corpus, whose SPDX sentences a custom license may share")
	check          = flag.Bool("check", false, "compare the catalogue with -out instead of writing it")
	cacheDir       = flag.String("cache", "", "keep downloads in this folder between runs (for development; -check ignores it)")
)

type alias struct {
	Label   string `json:"label"`
	License string `json:"license"`
	Reason  string `json:"reason"`
}

type sources struct {
	HubLabels struct {
		Title   string  `json:"title"`
		URL     string  `json:"url"`
		SHA256  string  `json:"sha256"`
		License string  `json:"license"`
		Aliases []alias `json:"aliases"`
	} `json:"hub_labels"`
	ScanCode scanCodeSource `json:"scancode"`
	Entries  []sourceEntry  `json:"entries"`
}

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "modellicense:", err)
		os.Exit(1)
	}
}

func run() error {
	raw, err := os.ReadFile(*sourcesPath)
	if err != nil {
		return err
	}
	var src sources
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&src); err != nil {
		return fmt.Errorf("%s: %v", *sourcesPath, err)
	}

	h := src.HubLabels
	page, err := download(h.URL, h.SHA256)
	if err != nil {
		return err
	}
	labels, err := hubLabels(string(page), h.Aliases)
	if err != nil {
		return fmt.Errorf("%s: %v", h.URL, err)
	}
	entries, texts, err := buildEntries(src.Entries, src.ScanCode, *corpusDir)
	if err != nil {
		return err
	}
	if err := linkLabels(labels, entries); err != nil {
		return err
	}
	if err := addConditions(*conditionsPath, entries, texts); err != nil {
		return err
	}
	cat := modellicense.Catalog{
		GeneratedBy: "scripts/modellicense",
		Sources: []modellicense.Source{
			{ID: "hub-labels", Title: h.Title, URL: h.URL, SHA256: h.SHA256, License: h.License},
			{ID: "scancode", Title: src.ScanCode.Title, URL: src.ScanCode.URL, License: src.ScanCode.License},
		},
		HubLabels: labels,
		Entries:   entries,
	}
	if err := selfCheck(&cat, texts); err != nil {
		return err
	}
	near, err := nearCopyCheck(&cat, texts)
	if err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, summary(entries))
	fmt.Fprintf(os.Stderr, "near copies, each needing review: %d similar to a catalogue entry, %d changed standard texts\n",
		near[modellicense.ResultSimilar], near[modellicense.ResultChanged]+near[modellicense.ResultUnidentified])
	out, err := json.MarshalIndent(cat, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')

	if *check {
		old, err := os.ReadFile(*outPath)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, out) {
			return fmt.Errorf("%s is out of date; run go -C scripts/modellicense run . and review the diff", *outPath)
		}
		fmt.Fprintf(os.Stderr, "%s matches its sources (%d Hub labels, %d entries, each identified as itself)\n", *outPath, len(labels), len(entries))
		return nil
	}
	if err := os.WriteFile(*outPath, out, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d Hub labels, %d entries, each identified as itself)\n", *outPath, len(labels), len(entries))
	return nil
}

// download fetches url and checks its SHA-256.
func download(url, want string) ([]byte, error) {
	b, err := fetch(url)
	if err != nil {
		return nil, err
	}
	if got := sha256Hex(b); got != want {
		return nil, fmt.Errorf("%s: SHA-256 is %s, sources.json says %q; review the new file, then update sources.json", url, got, want)
	}
	return b, nil
}

var client = &http.Client{Timeout: 60 * time.Second}

// fetch downloads url. The default transport checks TLS certificates and
// honours HTTPS_PROXY. With -cache (and without -check), a download is
// kept and reused.
func fetch(url string) ([]byte, error) {
	var cached string
	if *cacheDir != "" && !*check {
		cached = filepath.Join(*cacheDir, sha256Hex([]byte(url)))
		if b, err := os.ReadFile(cached); err == nil {
			return b, nil
		}
	}
	var b []byte
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		if b, err = get(url); err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	if cached != "" {
		if err := os.MkdirAll(*cacheDir, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(cached, b, 0o644); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func get(url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 16<<20 {
		return nil, fmt.Errorf("%s: larger than 16 MiB", url)
	}
	return b, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

var (
	// A row of the Hub's table: | Fullname | `label` | <!-- info or license: URL -->
	rowRE  = regexp.MustCompile("^\\|\\s*(.+?)\\s*\\|\\s*`([^`]+)`\\s*\\|\\s*(.*)$")
	linkRE = regexp.MustCompile(`license:\s*(https://\S+)`)
)

// hubLabels reads the table between the "region licenses" comments of the
// Hub's licenses page.
func hubLabels(page string, aliases []alias) ([]modellicense.HubLabel, error) {
	_, rest, ok := strings.Cut(page, "<!-- region licenses -->")
	if !ok {
		return nil, errors.New(`no "region licenses" comment`)
	}
	region, _, ok := strings.Cut(rest, "<!-- endregion -->")
	if !ok {
		return nil, errors.New(`no "endregion" comment`)
	}
	byAlias := map[string]alias{}
	for _, a := range aliases {
		if l, ok := licensetype.Lookup(a.License); !ok || l.ID != a.License {
			return nil, fmt.Errorf("alias %s: %s has no licensetype entry", a.Label, a.License)
		}
		if a.Reason == "" {
			return nil, fmt.Errorf("alias %s: no reason", a.Label)
		}
		byAlias[a.Label] = a
	}

	var labels []modellicense.HubLabel
	seen := map[string]bool{}
	for _, line := range strings.Split(region, "\n") {
		m := rowRE.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		name := strings.ReplaceAll(m[1], `\*`, "*")
		h := modellicense.HubLabel{Label: m[2], Name: name, Kind: modellicense.LabelLicense}
		if seen[h.Label] {
			return nil, fmt.Errorf("label %s is listed twice", h.Label)
		}
		seen[h.Label] = true
		if l := linkRE.FindStringSubmatch(m[3]); l != nil {
			h.Link = strings.TrimSuffix(l[1], "-->")
		}
		switch {
		case h.Label == "other":
			h.Kind = modellicense.LabelOther
		case h.Label == "unknown":
			h.Kind = modellicense.LabelUnknown
		case strings.HasSuffix(strings.ToLower(name), " family"):
			h.Kind = modellicense.LabelFamily
		}
		if a, ok := byAlias[h.Label]; ok {
			h.License, h.Basis = a.License, a.Reason
			delete(byAlias, h.Label)
		} else if l, ok := licensetype.Lookup(h.Label); ok && l.SPDX && strings.EqualFold(l.ID, h.Label) && h.Kind == modellicense.LabelLicense {
			h.License, h.Basis, h.Deprecated = l.ID, "spdx-id", l.Deprecated
		}
		labels = append(labels, h)
	}
	for label := range byAlias {
		return nil, fmt.Errorf("alias %s is not a Hub label", label)
	}
	if len(labels) < 50 {
		return nil, fmt.Errorf("found only %d labels; has the page's layout changed?", len(labels))
	}
	return labels, nil
}
