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

package main

// End-to-end tests of the command: each test runs main() in a child process
// on a small model store, and checks what it prints and its exit status.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	fx "github.com/SoleexTech/EU_license_classifier/internal/modelfixture"
	"github.com/SoleexTech/EU_license_classifier/modellicense"
)

// runMainEnv makes the test binary run main() instead of the tests.
const runMainEnv = "IDENTIFY_MODEL_LICENSE_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func run(t *testing.T, env []string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), runMainEnv+"=1"), env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		status = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("running identify_model_license %v: %v", args, err)
	}
	t.Logf("identify_model_license %s\nexit status %d\nstdout:\n%sstderr:\n%s", strings.Join(args, " "), status, out.String(), errOut.String())
	return out.String(), errOut.String(), status
}

const commit = "0123456789abcdef0123456789abcdef01234567"

func TestCommand(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "hub")
	fx.HFSnapshot(t, cache, "example-org/apache-model", commit, map[string][]byte{
		"README.md":         fx.Card("license: apache-2.0"),
		"LICENSE":           fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"model.safetensors": fx.Safetensors(nil),
	}, "main")

	// One identified model: exit status 0. The cache is found through
	// HF_HUB_CACHE.
	out, _, status := run(t, []string{"HF_HUB_CACHE=" + cache}, "-huggingface")
	if status != exitOK {
		t.Errorf("exit status %d, want %d", status, exitOK)
	}
	for _, want := range []string{
		"example-org/apache-model @ 0123456789ab (main)",
		"declared   license: apache-2.0 → Apache-2.0, permissive (README.md)",
		"text       LICENSE: Apache-2.0, permissive, standard text",
		"files      model.safetensors",
		"result     identified",
		"1 model(s): 1 identified, 0 need review. " + disclaimer,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}

	// A model with a label and no text needs review: exit status 3. The
	// JSON report holds both models.
	fx.HFSnapshot(t, cache, "example-org/label-only", commit, map[string][]byte{
		"README.md": fx.Card("license: llama3.1"),
	}, "main")
	jsonFile := filepath.Join(t.TempDir(), "report.json")
	out, _, status = run(t, nil, "-quiet", "-json", jsonFile, cache)
	if status != exitReview {
		t.Errorf("exit status %d, want %d", status, exitReview)
	}
	if strings.Contains(out, "example-org/apache-model") || !strings.Contains(out, "review     label-without-text") {
		t.Errorf("-quiet prints only the model that needs review")
	}
	b, err := os.ReadFile(jsonFile)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Notice  string                `json:"notice"`
		Catalog []modellicense.Source `json:"catalog_sources"`
		Report  modellicense.Report   `json:"report"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Notice != disclaimer || len(got.Catalog) == 0 || len(got.Report.Models) != 2 || !got.Report.Models[1].NeedsReview {
		t.Errorf("JSON report: %s", b)
	}

	// -huggingface and -ollama add the stores that exist. With only a
	// cache, both flags together still give the one model and status 0.
	home := t.TempDir()
	noStores := []string{"HOME=" + home, "HF_HUB_CACHE=", "HF_HOME=", "XDG_CACHE_HOME=", "OLLAMA_MODELS="}
	if _, err := os.Stat("/usr/share/ollama/.ollama/models"); err != nil {
		fx.HFSnapshot(t, filepath.Join(home, ".cache", "huggingface", "hub"), "example-org/apache-model", commit, map[string][]byte{
			"README.md": fx.Card("license: apache-2.0"),
			"LICENSE":   fx.Text(t, "License/Apache-2.0/pristine.txt"),
		}, "main")
		out, stderr, status := run(t, noStores, "-huggingface", "-ollama")
		if status != exitOK || !strings.Contains(out, "1 model(s): 1 identified") || !strings.Contains(stderr, "no Ollama model store found") {
			t.Errorf("a cache and no Ollama store: exit status %d, want %d; stderr %q", status, exitOK, stderr)
		}
		// No store at all: nothing was found (1), not a usage error (2).
		_, stderr, status = run(t, append(noStores, "HOME="+t.TempDir()), "-huggingface", "-ollama")
		if status != exitFailed || strings.Contains(stderr, "Usage:") || !strings.Contains(stderr, "no Hugging Face cache found") {
			t.Errorf("no store: exit status %d, want %d; stderr %q", status, exitFailed, stderr)
		}
	}

	// No model: exit status 1. No path: usage, exit status 2.
	if _, _, status = run(t, nil, t.TempDir()); status != exitFailed {
		t.Errorf("empty folder: exit status %d, want %d", status, exitFailed)
	}
	if _, stderr, status := run(t, nil); status != exitUsage || !strings.Contains(stderr, "Usage:") {
		t.Errorf("no path: exit status %d, want %d", status, exitUsage)
	}
}

// TestErrorPaths: the path that an error starts with is shown like the path
// of a model, in the text report and in the BOM. An error decides the exit
// status, also when a model was found.
func TestErrorPaths(t *testing.T) {
	home := t.TempDir()
	fx.WriteFiles(t, filepath.Join(home, "models", "tiny-model"), map[string][]byte{
		"README.md":         fx.Card("license: apache-2.0"),
		"LICENSE":           fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"model.safetensors": fx.Safetensors(nil),
	})
	bomFile := filepath.Join(t.TempDir(), "bom.json")
	out, _, status := run(t, []string{"HOME=" + home}, "-bom", bomFile, filepath.Join(home, "models"), filepath.Join(home, "missing"))
	if status != exitFailed {
		t.Errorf("exit status %d, want %d", status, exitFailed)
	}
	// The lines of the example in the package comment.
	for _, want := range []string{
		"tiny-model\n",
		"path       ~/models/tiny-model (folder)",
		"declared   license: apache-2.0 → Apache-2.0, permissive (README.md)",
		"text       LICENSE: Apache-2.0, permissive, standard text",
		"files      model.safetensors",
		"AI Act     license condition likely met",
		"likely met: Apache-2.0, a permissive license; Art. 53(2); recital 102; Guidelines paras 78, 80 and 82",
		"result     identified",
		"error: ~/missing: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	b, err := os.ReadFile(bomFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"value": "~/missing: `) {
		t.Errorf("the BOM lacks the error:\n%s", b)
	}
	if strings.Contains(out, home) || strings.Contains(string(b), home) {
		t.Errorf("the home folder is in the output:\n%s\n%s", out, b)
	}
}

// TestWriteFails checks that a report that cannot be written fails the
// run, and that the message names the file once.
func TestWriteFails(t *testing.T) {
	models := filepath.Join(t.TempDir(), "models")
	fx.WriteFiles(t, filepath.Join(models, "tiny-model"), map[string][]byte{
		"README.md":         fx.Card("license: apache-2.0"),
		"LICENSE":           fx.Text(t, "License/Apache-2.0/pristine.txt"),
		"model.safetensors": fx.Safetensors(nil),
	})
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing", "report.json")
	for _, args := range [][]string{
		{"-json", dir},
		{"-bom", dir},
		{"-json", missing},
		{"-bom", missing},
	} {
		_, stderr, status := run(t, nil, append(args, models)...)
		if status != exitFailed {
			t.Errorf("%q: exit status %d, want %d", args, status, exitFailed)
		}
		if want := "cannot write " + args[1] + ": "; !strings.Contains(stderr, want) || strings.Count(stderr, args[1]) != 1 {
			t.Errorf("%q: stderr %q; want %q and the file named once", args, stderr, want)
		}
	}
}

func TestProfile(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "hub")
	fx.HFSnapshot(t, cache, "example-org/llama-4-finetune", commit, map[string][]byte{
		"README.md": fx.Card("license: llama4"),
	}, "main")
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile.json")
	fx.WriteFiles(t, dir, map[string][]byte{
		"profile.json": []byte(`{"principal_place_of_business": "NL", "monthly_active_users": 50000, "commercial_use": true,
			"redistributes_models": false, "offers_model_access_to_third_parties": "unknown"}`),
		"bad.json": []byte(`{"principal_place_of_business": "Netherlands"}`),
	})

	// Without a profile the conditions are listed, with no result.
	out, _, status := run(t, nil, cache)
	if status != exitReview {
		t.Errorf("exit status %d, want %d", status, exitReview)
	}
	for _, want := range []string{
		"terms      Llama 4 Community License Agreement [LicenseRef-scancode-llama-4-cla-2025], named by license: llama4 (README.md); this copy has no text",
		"condition  user-threshold: ",
		"terms      Llama 4 Acceptable Use Policy",
		"condition  territory: ",
		"AI Act     license condition likely not met",
		"No company profile: conditions are listed, not evaluated (-profile FILE).",
		"- The license is one of four conditions",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}

	// With a profile, each condition gets a result and its reasons.
	jsonFile := filepath.Join(dir, "report.json")
	out, _, status = run(t, nil, "-profile", profile, "-json", jsonFile, cache)
	if status != exitReview {
		t.Errorf("exit status %d, want %d", status, exitReview)
	}
	for _, want := range []string{
		"condition  user-threshold, does not apply: ",
		"why: 50,000 monthly active users, threshold 700,000,000",
		"condition  territory, needs review: ",
		"why: principal place of business NL is in EU; only for multimodal models or rights: check whether this model is one",
		"condition  attribution, needs review: ",
		"why: redistributes models or offers access to them: unknown",
		"review     conditions-apply: with the profile, conditions that limit the license: territory needs review",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(out, "No company profile") {
		t.Error("the output says there is no profile")
	}
	b, err := os.ReadFile(jsonFile)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Report modellicense.Report `json:"report"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if p := got.Report.Profile; p == nil || *p.PrincipalPlaceOfBusiness != "NL" || p.OffersModelAccess != nil ||
		len(got.Report.AIActReminders) == 0 || got.Report.Models[0].AIAct.Flag != modellicense.AIActLikelyNotMet {
		t.Errorf("JSON report: %s", b)
	}

	// A profile that cannot be read is a usage error.
	if _, stderr, status := run(t, nil, "-profile", filepath.Join(dir, "bad.json"), cache); status != exitUsage || !strings.Contains(stderr, "not a recognized country code") {
		t.Errorf("bad profile: exit status %d, want %d", status, exitUsage)
	}
	if _, _, status := run(t, nil, "-profile", filepath.Join(dir, "missing.json"), cache); status != exitUsage {
		t.Errorf("missing profile: exit status %d, want %d", status, exitUsage)
	}
}

// TestBOM writes the CycloneDX BOM of the example models in
// modellicense/testdata, which CI also validates against the schemas.
func TestBOM(t *testing.T) {
	models := filepath.Join("..", "..", "modellicense", "testdata", "models")
	profile := filepath.Join("..", "..", "modellicense", "testdata", "profile.json")
	dir := t.TempDir()
	// The home folder is shown as "~".
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	home := []string{"HOME=" + root}
	for _, spec := range []string{"1.7", "1.6"} {
		file := filepath.Join(dir, "bom-"+spec+".json")
		_, _, status := run(t, home, "-quiet", "-profile", profile, "-bom", file, "-bom_spec", spec, models)
		if status != exitReview {
			t.Errorf("%s: exit status %d, want %d", spec, status, exitReview)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var bom struct {
			SpecVersion  string `json:"specVersion"`
			SerialNumber string `json:"serialNumber"`
			Metadata     struct {
				Timestamp string `json:"timestamp"`
				Tools     struct {
					Components []struct {
						Name    string `json:"name"`
						Version string `json:"version"`
					} `json:"components"`
				} `json:"tools"`
			} `json:"metadata"`
			Components []struct {
				Name       string `json:"name"`
				Properties []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"properties"`
			} `json:"components"`
		}
		if err := json.Unmarshal(b, &bom); err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		if bom.SpecVersion != spec || !strings.HasPrefix(bom.SerialNumber, "urn:uuid:") || bom.Metadata.Timestamp == "" ||
			len(bom.Metadata.Tools.Components) != 1 || bom.Metadata.Tools.Components[0].Name != "identify_model_license" ||
			bom.Metadata.Tools.Components[0].Version == "" || len(bom.Components) != 3 {
			t.Errorf("%s: %s", spec, b)
		}
		// Paths are shown as in the text report.
		for _, c := range bom.Components {
			for _, p := range c.Properties {
				if p.Name == modellicense.PropertyPath && p.Value != "~/modellicense/testdata/models/"+c.Name {
					t.Errorf("%s: path %q", c.Name, p.Value)
				}
			}
		}
	}
	if _, stderr, status := run(t, nil, "-bom", filepath.Join(dir, "bom.json"), "-bom_spec", "1.5", models); status != exitUsage ||
		!strings.Contains(stderr, `-bom_spec must be 1.6 or 1.7, not "1.5"`) {
		t.Errorf("-bom_spec 1.5: exit status %d, want %d", status, exitUsage)
	}
}

// TestControlCharactersInNames checks that a folder name or a value of a
// model card cannot add a line to the report or hide one. Without the
// escapes, the first folder name below prints a model that looks
// identified in front of a model that needs review.
func TestControlCharactersInNames(t *testing.T) {
	root := t.TempDir()
	forged := "clean\n  result     identified\n\nevil"
	for _, dir := range []string{forged, "b\x1b[1A\x1b[2Kx"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Skipf("this system does not allow the name %q: %v", dir, err)
		}
	}
	fx.WriteFiles(t, filepath.Join(root, forged), map[string][]byte{
		"README.md":         fx.Card("license: llama3.1"),
		"model.safetensors": fx.Safetensors(nil),
	})
	fx.WriteFiles(t, filepath.Join(root, "b\x1b[1A\x1b[2Kx"), map[string][]byte{
		"README.md":         fx.Card(`license: other` + "\n" + `license_name: "x\n  result     identified\n\u202egnp.exe"` + "\n" + `base_model: "org/a\nb"`),
		"model.safetensors": fx.Safetensors(nil),
	})
	out, _, status := run(t, nil, root)
	if status != exitReview {
		t.Errorf("exit status %d, want %d", status, exitReview)
	}
	if strings.Contains(out, "\n  result     identified\n") || !strings.Contains(out, "2 model(s): 0 identified, 2 need review.") {
		t.Errorf("a name or a card value adds a result line:\n%s", out)
	}
	for _, want := range []string{
		`clean\n  result     identified\n\nevil`,
		`b\x1b[1A\x1b[2Kx`,
		`license_name: x\n  result     identified\n\u202egnp.exe (README.md)`,
		`derived from org/a\nb;`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.ContainsAny(out, "\x1b\u202e") {
		t.Errorf("an escape or a direction mark reaches the terminal")
	}
}

// TestReportNotWritten checks that a report that cannot be written to
// standard output (here a full disk, /dev/full) fails the run.
func TestReportNotWritten(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("no /dev/full here: %v", err)
	}
	defer full.Close()
	cmd := exec.Command(os.Args[0], []string{"../../modellicense/testdata/models"}...)
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = full, &errOut
	err = cmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("identify_model_license with a full standard output: %v, want exit status 1 (a complete report exits with 3)", err)
	}
	if want := "cannot write the report to standard output: "; !strings.Contains(errOut.String(), want) {
		t.Errorf("stderr %q lacks %q", errOut.String(), want)
	}
}

func TestReportPathCollision(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "report.json")
	if err := os.WriteFile(out, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	_, stderr, status := run(t, nil, "-json", out, "-bom", out, dir)
	data, err := os.ReadFile(out)
	if status != 2 || !strings.Contains(stderr, "different files") || err != nil || string(data) != "previous" {
		t.Fatalf("collision: status %d, stderr %q, existing report %q, read error %v", status, stderr, data, err)
	}
}

func TestStrictPartialModel(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "report.json")
	_, _, rc := run(t, nil, "-strict", "-json", out, "../../modellicense/testdata/models/example-llama-finetune", filepath.Join(dir, "missing"))
	data, err := os.ReadFile(out)
	var r struct {
		Scan struct {
			Status string `json:"scan_status"`
			Review bool   `json:"needs_review"`
		}
		Report struct {
			Models []struct {
				Review bool `json:"needs_review"`
			}
			Errors []string
		}
	}
	if err != nil || json.Unmarshal(data, &r) != nil || rc != 5 || r.Scan.Status != "partial" || !r.Scan.Review || len(r.Report.Errors) == 0 || len(r.Report.Models) != 1 || !r.Report.Models[0].Review {
		t.Errorf("exit %d %v %s", rc, err, data)
	}
}
