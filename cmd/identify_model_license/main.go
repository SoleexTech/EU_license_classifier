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

// The identify_model_license program finds open-weight AI models on disk
// and reports the evidence of their license: the license values that model
// cards and GGUF headers declare, and the license texts next to the
// weights, each identified when it is an SPDX license or OpenMDW. It reads
// Hugging Face caches and model folders, GGUF and safetensors files, and
// the Ollama model store. It never loads weights and never uses the
// network.
//
//	$ identify_model_license -huggingface
//	example-org/tiny-model @ 0123456789ab (main)
//	  declared   license: apache-2.0 → Apache-2.0, permissive (README.md)
//	  text       LICENSE: Apache-2.0, permissive, standard text
//	  files      model.safetensors
//	  result     identified
//
// For a custom model license of its catalogue it lists the conditions,
// each with the clause quoted from the model's own file. Given a company
// profile (-profile), it says for each condition whether it applies, does
// not apply or needs review. Each model also gets a flag for the license
// condition of the EU AI Act's open-source exemption.
//
// A model needs review when a label has no text, a label and a text
// disagree, a text is a custom license or a standard text with changes,
// a model is more permissive than its base model, a condition that limits
// the license applies or needs review, or a file could not be read. The
// result is input for a human review, not legal advice.
//
// The exit status is 0 when models were found and none needs review, 3
// when at least one needs review, 1 when no model was found or a path
// could not be read, and 2 for a usage error.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

var (
	jsonFname   = flag.String("json", "", "write the report as JSON to this file")
	huggingface = flag.Bool("huggingface", false, "also scan the Hugging Face cache ($HF_HUB_CACHE, $HF_HOME/hub or ~/.cache/huggingface/hub)")
	ollama      = flag.Bool("ollama", false, "also scan the Ollama model store ($OLLAMA_MODELS or the default for this system)")
	verifyBlobs = flag.Bool("verify_blobs", false, "check the SHA-256 of every Ollama model layer read (slow: layers are gigabytes); license layers are always checked")
	quiet       = flag.Bool("quiet", false, "print only models that need review, and the summary")
	profileFile = flag.String("profile", "", "read the company profile from this JSON file, and say which conditions apply")
)

// Exit statuses.
const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
	exitReview = 3
)

const disclaimer = "The result is input for a human review, not legal advice."

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: %s [flags] [path ...]

Finds open-weight AI models and reports the evidence of their license: the
values that model cards and GGUF headers declare, and the license texts next
to the weights. A path may be a Hugging Face cache, repository or snapshot,
an Ollama model store, a model folder or a folder of them, or a GGUF or
safetensors file. Weights are never loaded and nothing is fetched.

%s

Exit status: 0 when models were found and none needs review, 3 when at least
one needs review, 1 when no model was found or a path could not be read, 2
for a usage error.

Flags:
`, filepath.Base(os.Args[0]), disclaimer)
		flag.PrintDefaults()
	}
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("identify_model_license: ")
	flag.Parse()
	paths := flag.Args()
	if *huggingface {
		if d := modellicense.DefaultHuggingFaceCache(); d != "" {
			paths = append(paths, d)
		}
	}
	if *ollama {
		stores := modellicense.DefaultOllamaStores()
		if len(stores) == 0 {
			log.Print("no Ollama model store found")
		}
		paths = append(paths, stores...)
	}
	if len(paths) == 0 {
		flag.Usage()
		os.Exit(exitUsage)
	}

	var profile *modellicense.Profile
	if *profileFile != "" {
		b, err := os.ReadFile(*profileFile)
		if err == nil {
			profile, err = modellicense.ParseProfile(b)
		}
		if err != nil {
			log.Printf("%s: %v", *profileFile, err)
			os.Exit(exitUsage)
		}
	}

	s, err := modellicense.New(modellicense.Options{VerifyAllBlobs: *verifyBlobs, Profile: profile})
	if err != nil {
		log.Fatal(err)
	}
	report := s.Scan(paths...)
	writeText(os.Stdout, report, *quiet)

	if *jsonFname != "" {
		out, err := json.MarshalIndent(struct {
			Notice  string                `json:"notice"`
			Catalog []modellicense.Source `json:"catalog_sources"`
			Report  *modellicense.Report  `json:"report"`
		}{disclaimer, catalogSources(), report}, "", "  ")
		if err == nil {
			err = os.WriteFile(*jsonFname, append(out, '\n'), 0o644)
		}
		if err != nil {
			log.Fatalf("cannot write %s: %v", *jsonFname, err)
		}
	}
	os.Exit(exitStatus(report))
}

func exitStatus(r *modellicense.Report) int {
	if len(r.Errors) > 0 || len(r.Models) == 0 {
		return exitFailed
	}
	for _, m := range r.Models {
		if m.NeedsReview {
			return exitReview
		}
	}
	return exitOK
}

func catalogSources() []modellicense.Source {
	c, err := modellicense.LoadCatalog()
	if err != nil {
		return nil
	}
	return c.Sources
}

// display shortens a path for the text report: relative to the current
// folder when it is inside it, else with the home folder as "~".
func display(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

// writeText writes the report for a person.
func writeText(w io.Writer, r *modellicense.Report, quiet bool) {
	review := 0
	for _, m := range r.Models {
		if m.NeedsReview {
			review++
		}
		if quiet && !m.NeedsReview {
			continue
		}
		writeModel(w, m)
		fmt.Fprintln(w)
	}
	for _, e := range r.Errors {
		fmt.Fprintf(w, "error: %s\n", e)
	}
	fmt.Fprintf(w, "%d model(s): %d identified, %d need review. %s\n", len(r.Models), len(r.Models)-review, review, disclaimer)
	if len(r.Models) == 0 {
		return
	}
	if r.Profile == nil {
		fmt.Fprintln(w, "No company profile: conditions are listed, not evaluated (-profile FILE).")
	}
	fmt.Fprintln(w, "The AI Act flag reads the license only:")
	for _, s := range r.AIActReminders {
		fmt.Fprintf(w, "- %s\n", s)
	}
}

func writeModel(w io.Writer, m *modellicense.Model) {
	head := m.Name
	if m.Revision != "" {
		rev := m.Revision
		if len(rev) > 12 {
			rev = rev[:12]
		}
		head += " @ " + rev
		if len(m.Refs) > 0 {
			head += " (" + strings.Join(m.Refs, ", ") + ")"
		}
	}
	fmt.Fprintf(w, "%s\n", head)
	line := func(label, format string, args ...any) {
		fmt.Fprintf(w, "  %-10s %s\n", label, fmt.Sprintf(format, args...))
	}
	line("path", "%s (%s)", display(m.Path), m.Store)
	for _, d := range groupDeclared(m.Declared) {
		line("declared", "%s", d)
	}
	for _, t := range m.Texts {
		line("text", "%s", describeText(t))
	}
	if len(m.Files) > 0 {
		line("files", "%s", describeFiles(m.Files))
	}
	for _, b := range m.Lineage {
		if b.Source != "" {
			line("base", "%s", describeBase(b))
		}
	}
	writeConditions(w, m.Conditions)
	if f := m.AIAct; f != nil {
		line("AI Act", "license condition %s", strings.ReplaceAll(f.Flag, "-", " "))
		for _, r := range f.Reasons {
			more(w, "%s: %s; %s", strings.ReplaceAll(r.Flag, "-", " "), r.Reason, r.Basis)
		}
	}
	for _, f := range m.Findings {
		label := "note"
		if f.Review {
			label = "review"
		}
		line(label, "%s: %s", f.Code, f.Message)
	}
	if m.NeedsReview {
		line("result", "needs review")
	} else {
		line("result", "identified")
	}
}

// more continues the previous line of a model.
func more(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "  %-10s %s\n", "", fmt.Sprintf(format, args...))
}

func describeBase(b modellicense.BaseLicense) string {
	where := "found in this scan"
	if b.Source == "catalogue" {
		where = "its published license file"
	}
	return fmt.Sprintf("%s: %s (%s)", b.Model, strings.Join(b.Licenses, ", "), where)
}

// writeConditions lists the conditions, with a heading line for each
// license that sets them.
func writeConditions(w io.Writer, cs []modellicense.ModelCondition) {
	entry := ""
	for _, c := range cs {
		if c.Entry != entry {
			entry = c.Entry
			fmt.Fprintf(w, "  %-10s %s [%s], %s\n", "terms", c.Title, c.License, describeSource(c))
		}
		s := c.Type
		if c.Result != "" {
			s += ", " + strings.ReplaceAll(c.Result, "-", " ")
		}
		fmt.Fprintf(w, "  %-10s %s: %s\n", "condition", s, c.Summary)
		if c.Reason != "" {
			more(w, "why: %s", c.Reason)
		}
		if c.Quote != "" {
			more(w, "quote: \u201c%s\u201d", c.Quote)
		}
	}
}

func describeSource(c modellicense.ModelCondition) string {
	switch c.Source {
	case modellicense.SourceText:
		return "from " + c.From
	case modellicense.SourceSimilarText:
		return "from " + c.From + ", a text similar to it"
	case modellicense.SourcePolicy:
		return c.From + "; this copy has no file with it"
	case modellicense.SourceLabel:
		return "named by " + c.From + "; this copy has no text"
	case modellicense.SourceInherited:
		return "from the " + c.From + ": inherited, unconfirmed"
	}
	return c.From
}

// groupDeclared describes the declared values, one line per field and
// value, with the files that declare it.
func groupDeclared(ds []modellicense.Declared) []string {
	type key struct{ field, value string }
	var order []key
	files := map[key][]string{}
	meaning := map[key]*modellicense.Meaning{}
	for _, d := range ds {
		k := key{d.Field, d.Value}
		if _, ok := files[k]; !ok {
			order = append(order, k)
			meaning[k] = d.Meaning
		}
		files[k] = append(files[k], d.File)
	}
	var out []string
	for _, k := range order {
		s := fmt.Sprintf("%s: %s", k.field, k.value)
		if mn := meaning[k]; mn != nil {
			s += " → " + describeMeaning(*mn)
		}
		fs := files[k]
		if len(fs) > 3 {
			s += fmt.Sprintf(" (%s and %d more)", strings.Join(fs[:2], ", "), len(fs)-2)
		} else {
			s += " (" + strings.Join(fs, ", ") + ")"
		}
		out = append(out, s)
	}
	return out
}

func describeMeaning(mn modellicense.Meaning) string {
	switch mn.Kind {
	case modellicense.LabelLicense, modellicense.LabelExpression:
		if mn.License == "" {
			return fmt.Sprintf("%q, a Hub label for a license that is not on the SPDX list", mn.HubName)
		}
		s := mn.License
		if mn.Title != "" {
			s += fmt.Sprintf(" (%s, a custom license in the catalogue)", mn.Title)
		}
		if mn.Type != "" {
			s += ", " + string(mn.Type)
		}
		if mn.Deprecated {
			s += ", deprecated SPDX identifier"
		}
		return s
	case modellicense.LabelFamily:
		return fmt.Sprintf("%q, a family of licenses, not one license", mn.HubName)
	case modellicense.LabelLicenseName:
		if len(mn.Entries) == 1 && mn.Title != "" {
			return fmt.Sprintf("%s (%s, a custom license in the catalogue)", mn.License, mn.Title)
		}
		return fmt.Sprintf("a name model cards use for %d texts in the catalogue", len(mn.Entries))
	case modellicense.LabelOther:
		return "other: see license_name, license_link and the license file"
	case modellicense.LabelUnknown:
		return "unknown"
	}
	return "not a Hub label or SPDX expression"
}

func describeText(t modellicense.Text) string {
	s := t.File
	if t.Role != "license" || t.Covers != "" {
		var parts []string
		if t.Role != "license" {
			parts = append(parts, t.Role)
		}
		if t.Covers != "" {
			parts = append(parts, "for the "+t.Covers)
		}
		s += " [" + strings.Join(parts, ", ") + "]"
	}
	var names []string
	for _, m := range t.Matches {
		if m.Kind == "copyright" {
			continue
		}
		n := m.License
		if m.Type != "" {
			n += ", " + string(m.Type)
		}
		if m.Kind != "license" {
			n += ", " + m.Kind
		}
		if m.Confidence < 1 {
			n += fmt.Sprintf(", %.2f", m.Confidence)
		}
		names = append(names, n)
	}
	switch t.Result {
	case modellicense.ResultCatalogue:
		c := t.Catalogue
		s += ": " + c.Title
		if c.Version != "" {
			s += " (" + c.Version + ")"
		}
		s += " [" + c.License + "], "
		switch c.How {
		case modellicense.HowExact:
			return s + "exact copy"
		case modellicense.HowSameText:
			return s + "same text, other layout"
		}
		var vals []string
		for _, v := range c.Slots {
			vals = append(vals, fmt.Sprintf("%s %q", v.Name, v.Value))
		}
		return s + "template with " + strings.Join(vals, ", ")
	case modellicense.ResultSimilar:
		sim := t.Similar[0]
		return fmt.Sprintf("%s: similar to %s [%s], %d of %d sentences", s, sim.Title, sim.License, sim.Matched, sim.Sentences)
	case modellicense.ResultStandard:
		return s + ": " + strings.Join(names, "; ") + ", standard text"
	case modellicense.ResultChanged:
		return s + ": " + strings.Join(names, "; ") + ", with changes"
	case modellicense.ResultNoticeOnly:
		return s + ": notice of " + strings.Join(names, "; ")
	case modellicense.ResultNotRead:
		return s + ": not read"
	}
	return s + ": " + t.Result
}

// describeFiles lists the weight files, grouped by format when there are
// many.
func describeFiles(fs []modellicense.ModelFile) string {
	if len(fs) <= 4 {
		var names []string
		for _, f := range fs {
			names = append(names, f.File)
		}
		return strings.Join(names, ", ")
	}
	count := map[string]int{}
	for _, f := range fs {
		count[f.Format]++
	}
	var formats []string
	for f := range count {
		formats = append(formats, f)
	}
	sort.Strings(formats)
	var parts []string
	for _, f := range formats {
		parts = append(parts, fmt.Sprintf("%d %s", count[f], f))
	}
	return strings.Join(parts, ", ")
}
