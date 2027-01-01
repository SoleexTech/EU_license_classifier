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
// on a small project tree, and checks what it prints and its exit status.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runMainEnv makes the test binary run main() instead of the tests, so the
// tests exercise the real flag parsing, output and exit status.
const runMainEnv = "IDENTIFY_CRYPTOGRAPHY_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// identifyCryptography runs the command in dir with args and returns its output
// and exit status.
func identifyCryptography(t *testing.T, dir string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		status = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("running identify_cryptography %v: %v", args, err)
	}
	t.Logf("identify_cryptography %s\nexit status %d\nstdout:\n%sstderr:\n%s", strings.Join(args, " "), status, out.String(), errOut.String())
	return out.String(), errOut.String(), status
}

// project writes files (path → Go code after the package clause) under a
// new directory named app and returns that directory.
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "app")
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		pkg := filepath.Base(filepath.Dir(path))
		if err := os.WriteFile(path, []byte("package "+pkg+"\n\n"+body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// app is a small project with cryptography in places the command scans
// and in places it skips.
var app = map[string]string{
	"main.go": `import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
)

func seal(plain []byte) []byte {
	key := make([]byte, 32)
	b, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(b)
	return g.Seal(nil, make([]byte, 12), plain, nil)
}

func sum(b []byte) [16]byte { return md5.Sum(b) }`,
	"main_test.go":              `import "crypto/sha1"` + "\n\nvar _ = sha1.New",
	"vendor/example.com/v/v.go": `import "crypto/rc4"` + "\n\nvar _ = rc4.NewCipher",
	"testdata/t.go":             `import "crypto/des"` + "\n\nvar _ = des.NewCipher",
	".git/g.go":                 `import "crypto/des"` + "\n\nvar _ = des.NewCipher",
	"_old/o.go":                 `import "crypto/des"` + "\n\nvar _ = des.NewCipher",
	"gen/keys_gen.go":           `import "crypto/rsa"` + "\n\nvar _ = rsa.GenerateKey",
}

func TestText(t *testing.T) {
	dir := project(t, app)
	out, _, status := identifyCryptography(t, dir, ".")
	if status != 0 {
		t.Errorf("exit status %d, want 0", status)
	}
	for _, want := range []string{
		"main.go:12:10 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)\n",
		"main.go:16:38 MD5 (hash, status: broken, symbol: crypto/md5.Sum)\n",
		"vendor/example.com/v/v.go:5:9 RC4 (stream-cipher, status: broken, symbol: crypto/rc4.NewCipher)\n",
		"gen/keys_gen.go:5:9 RSA (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)\n",
		"\nNotices from the Go documentation:\n  broken: MD5\n    MD5 is cryptographically broken and should not be used for secure applications. (crypto/md5)\n",
		"\n4 uses of 4 algorithms and 0 protocols in 3 Go files.\nAssets: 2 broken, 1 quantum-vulnerable.\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output has no %q", want)
		}
	}
	for _, skipped := range []string{"main_test.go", "testdata", ".git", "_old", "DES"} {
		if strings.Contains(out, skipped) {
			t.Errorf("output names %q, which should be skipped", skipped)
		}
	}
	if strings.Contains(out, dir) {
		t.Error("output has absolute paths; paths inside the current directory should be relative")
	}
}

func TestArguments(t *testing.T) {
	dir := project(t, app)
	for _, c := range []struct {
		name    string
		args    []string
		summary string
		has     []string
		hasNot  []string
	}{
		{"go command pattern", []string{"./..."}, "4 uses of 4 algorithms and 0 protocols in 3 Go files.", nil, nil},
		{"test files", []string{"-tests", "."}, "5 uses of 5 algorithms and 0 protocols in 4 Go files.", []string{"main_test.go:5:9 SHA-1"}, nil},
		{"file named on the command line", []string{"testdata/t.go"}, "1 use of 1 algorithm and 0 protocols in 1 Go file.", []string{"testdata/t.go:5:9 DES"}, nil},
		{"ignored paths", []string{"-ignore_paths_re", `vendor,.*_gen\.go`, "."}, "2 uses of 2 algorithms and 0 protocols in 1 Go file.", nil, []string{"RC4", "RSA"}},
		{"quiet", []string{"-quiet", "."}, "4 uses of 4 algorithms and 0 protocols in 3 Go files.", nil, []string{"main.go:", "Notices"}},
		// A file is scanned once, however many arguments lead to it.
		{"arguments that overlap", []string{".", "./...", "main.go", "gen"}, "4 uses of 4 algorithms and 0 protocols in 3 Go files.", nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, _, status := identifyCryptography(t, dir, c.args...)
			if status != 0 {
				t.Errorf("exit status %d, want 0", status)
			}
			if !strings.Contains(out, c.summary) {
				t.Errorf("output has no %q", c.summary)
			}
			for _, s := range c.has {
				if !strings.Contains(out, s) {
					t.Errorf("output has no %q", s)
				}
			}
			for _, s := range c.hasNot {
				if strings.Contains(out, s) {
					t.Errorf("output has %q", s)
				}
			}
		})
	}
}

func TestJSONAndCBOM(t *testing.T) {
	dir := project(t, app)
	out := t.TempDir()
	assetsFile, cbom17, cbom16, cbomPattern := filepath.Join(out, "assets.json"), filepath.Join(out, "cbom.json"), filepath.Join(out, "cbom16.json"), filepath.Join(out, "cbom-pattern.json")
	if _, _, status := identifyCryptography(t, dir, "-quiet", "-json", assetsFile, "-cbom", cbom17, "."); status != 0 {
		t.Fatalf("exit status %d, want 0", status)
	}
	if _, _, status := identifyCryptography(t, dir, "-quiet", "-cbom", cbom16, "-cbom_spec", "1.6", "-name", "Example App", "."); status != 0 {
		t.Fatalf("exit status %d, want 0", status)
	}
	if _, _, status := identifyCryptography(t, dir, "-quiet", "-cbom", cbomPattern, "./..."); status != 0 {
		t.Fatalf("exit status %d, want 0", status)
	}

	var assets struct {
		Catalog map[string]string `json:"catalog"`
		Assets  []struct {
			Name        string `json:"name"`
			Status      string `json:"status"`
			Occurrences []struct {
				Path string `json:"path"`
				Line int    `json:"line"`
			} `json:"occurrences"`
		} `json:"assets"`
	}
	readJSON(t, assetsFile, &assets)
	if assets.Catalog["go"] == "" || assets.Catalog["golang.org/x/crypto"] == "" {
		t.Errorf("catalog sources: %v", assets.Catalog)
	}
	byName := map[string]int{}
	for i, a := range assets.Assets {
		byName[a.Name] = i
	}
	if i, ok := byName["MD5"]; !ok || assets.Assets[i].Status != "broken" || assets.Assets[i].Occurrences[0].Path != "main.go" || assets.Assets[i].Occurrences[0].Line != 16 {
		t.Errorf("MD5 asset missing or wrong: %+v", assets.Assets)
	}

	type bom struct {
		SpecVersion  string `json:"specVersion"`
		SerialNumber string `json:"serialNumber"`
		Metadata     struct {
			Timestamp string `json:"timestamp"`
			Component struct {
				Name string `json:"name"`
			} `json:"component"`
			Tools struct {
				Components []struct {
					Name string `json:"name"`
				} `json:"components"`
			} `json:"tools"`
		} `json:"metadata"`
		Components []struct {
			Name             string `json:"name"`
			CryptoProperties struct {
				AlgorithmProperties map[string]any `json:"algorithmProperties"`
			} `json:"cryptoProperties"`
		} `json:"components"`
	}
	for _, c := range []struct {
		file, version, component string
	}{
		{cbom17, "1.7", "app"}, // the name of the directory given
		{cbom16, "1.6", "Example App"},
		{cbomPattern, "1.7", "app"}, // "./..." names the directory too, not "..."
	} {
		var b bom
		readJSON(t, c.file, &b)
		if b.SpecVersion != c.version || !strings.HasPrefix(b.SerialNumber, "urn:uuid:") || b.Metadata.Timestamp == "" {
			t.Errorf("%s: specVersion %q, serial number %q, timestamp %q", c.file, b.SpecVersion, b.SerialNumber, b.Metadata.Timestamp)
		}
		if b.Metadata.Component.Name != c.component {
			t.Errorf("%s: component %q, want %q", c.file, b.Metadata.Component.Name, c.component)
		}
		if len(b.Metadata.Tools.Components) != 1 || b.Metadata.Tools.Components[0].Name != "identify_cryptography" {
			t.Errorf("%s: tools %+v", c.file, b.Metadata.Tools)
		}
		if len(b.Components) != len(assets.Assets) {
			t.Errorf("%s: %d components for %d assets", c.file, len(b.Components), len(assets.Assets))
		}
		for _, comp := range b.Components {
			if comp.Name == "AES-256-GCM" {
				_, family := comp.CryptoProperties.AlgorithmProperties["algorithmFamily"]
				if family != (c.version == "1.7") {
					t.Errorf("%s: AES-256-GCM algorithm properties %v", c.file, comp.CryptoProperties.AlgorithmProperties)
				}
			}
		}
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestExitStatus(t *testing.T) {
	noCrypto := project(t, map[string]string{"main.go": `import "fmt"` + "\n\nfunc main() { fmt.Println() }"})
	broken := project(t, map[string]string{
		"main.go": `import "crypto/sha256"` + "\n\nvar _ = sha256.Sum256",
		"bad.go":  "func {",
	})
	for _, c := range []struct {
		name   string
		dir    string
		args   []string
		status int
		stderr string
	}{
		{"no cryptography", noCrypto, []string{"."}, 1, ""},
		{"a file does not parse", broken, []string{"."}, 1, "cannot scan bad.go"},
		{"missing path", noCrypto, []string{"missing"}, 1, "cannot read input"},
		{"no arguments", noCrypto, nil, 2, "Usage"},
		{"unknown CycloneDX version", noCrypto, []string{"-cbom_spec", "1.5", "."}, 2, "-cbom_spec must be 1.6 or 1.7"},
		{"unbalanced filter groups", noCrypto, []string{"-ignore_paths_re", "a)|(b", "."}, 2, "invalid -ignore_paths_re"},
		{"invalid regular expression", noCrypto, []string{"-ignore_paths_re", "(", "."}, 2, "invalid -ignore_paths_re"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, errOut, status := identifyCryptography(t, c.dir, c.args...)
			if status != c.status {
				t.Errorf("exit status %d, want %d", status, c.status)
			}
			if !strings.Contains(errOut, c.stderr) {
				t.Errorf("stderr has no %q", c.stderr)
			}
			if c.name == "a file does not parse" && !strings.Contains(out, "SHA-256") {
				t.Error("the files that parse were not reported")
			}
		})
	}
}

// TestUnreadablePath checks that a path that cannot be read is reported, and
// that the other paths are still scanned, printed and written.
func TestUnreadablePath(t *testing.T) {
	dir := project(t, app)
	out := t.TempDir()
	assetsFile, cbomFile := filepath.Join(out, "assets.json"), filepath.Join(out, "cbom.json")
	stdout, stderr, status := identifyCryptography(t, dir, "-json", assetsFile, "-cbom", cbomFile, "missing", ".")
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	if !strings.Contains(stderr, "cannot read input: missing: ") {
		t.Errorf("stderr does not name the missing path: %q", stderr)
	}
	if strings.Contains(stderr, dir) {
		t.Errorf("stderr has an absolute path: %q", stderr)
	}
	for _, want := range []string{
		"main.go:16:38 MD5 (hash, status: broken, symbol: crypto/md5.Sum)\n",
		"4 uses of 4 algorithms and 0 protocols in 3 Go files.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output has no %q", want)
		}
	}
	for _, file := range []string{assetsFile, cbomFile} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"MD5"`) {
			t.Errorf("%s has no MD5", filepath.Base(file))
		}
	}
}

// TestNoSourceFile checks the note for an argument that leads to no file of
// a language the scanner reads.
func TestNoSourceFile(t *testing.T) {
	dir := project(t, app)
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "notes.txt"), []byte("notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, status := identifyCryptography(t, dir, "-quiet", "docs", "gen")
	if status != 0 {
		t.Errorf("exit status %d, want 0", status)
	}
	if !strings.Contains(stderr, "no source file to scan in docs\n") {
		t.Errorf("stderr has no note about docs: %q", stderr)
	}
	if strings.Contains(stderr, "gen") {
		t.Errorf("stderr has a note about gen, which has a Go file: %q", stderr)
	}
}

// TestNothingScanned checks the reports of a scan that read no file: they
// are written, and they cite no documentation.
func TestNothingScanned(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, status := identifyCryptography(t, dir, "-quiet", "-json", "scan.json", "-cbom", "cbom.json", ".")
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	for _, name := range []string{"scan.json", "cbom.json"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, cited := range []string{"go1.", "cpython", "pyca", "golang.org/x/crypto"} {
			if strings.Contains(string(data), cited) {
				t.Errorf("%s cites %q, and no file was scanned:\n%s", name, cited, data)
			}
		}
	}
}

// TestOutsideCurrentDirectory checks the names of files that are not in the
// current directory: they start with the name of the directory given, and no
// output has an absolute path.
func TestOutsideCurrentDirectory(t *testing.T) {
	dir := project(t, map[string]string{
		"main.go":    app["main.go"],
		"sub/sub.go": `import "crypto/sha256"` + "\n\nvar _ = sha256.Sum256",
		"bad.go":     "func {",
	})
	parent := filepath.Dir(dir)
	elsewhere := t.TempDir()
	assetsFile, cbomFile := filepath.Join(elsewhere, "assets.json"), filepath.Join(elsewhere, "cbom.json")

	stdout, stderr, status := identifyCryptography(t, elsewhere, "-json", assetsFile, "-cbom", cbomFile, dir)
	if status != 1 { // bad.go does not parse
		t.Errorf("exit status %d, want 1", status)
	}
	for _, want := range []string{
		"app/main.go:12:10 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)\n",
		"app/sub/sub.go:5:9 SHA-256 (hash, symbol: crypto/sha256.Sum256)\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output has no %q", want)
		}
	}
	if !strings.Contains(stderr, "cannot scan app/bad.go:3:") {
		t.Errorf("stderr does not name app/bad.go: %q", stderr)
	}

	var assets struct {
		Assets []struct {
			Occurrences []struct {
				Path string `json:"path"`
			} `json:"occurrences"`
		} `json:"assets"`
	}
	readJSON(t, assetsFile, &assets)
	var bom struct {
		Components []struct {
			Evidence struct {
				Occurrences []struct {
					Location string `json:"location"`
				} `json:"occurrences"`
			} `json:"evidence"`
		} `json:"components"`
	}
	readJSON(t, cbomFile, &bom)
	var paths []string
	for _, a := range assets.Assets {
		for _, o := range a.Occurrences {
			paths = append(paths, o.Path)
		}
	}
	for _, c := range bom.Components {
		for _, o := range c.Evidence.Occurrences {
			paths = append(paths, o.Location)
		}
	}
	if len(paths) != 6 { // three uses, in the JSON and in the CBOM
		t.Errorf("%d paths in the JSON and the CBOM, want 6: %v", len(paths), paths)
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, "app/") {
			t.Errorf("path %q does not start with app/", p)
		}
	}

	// Nothing the command printed or wrote says where the project is.
	written := stdout + stderr
	for _, file := range []string{assetsFile, cbomFile} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		written += string(b)
	}
	places := []string{parent}
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		places = append(places, resolved)
	}
	for _, place := range places {
		if strings.Contains(written, place) {
			t.Errorf("the output names the directory %s", place)
		}
	}

	// A file given by itself is named by its base name.
	stdout, _, _ = identifyCryptography(t, elsewhere, filepath.Join(dir, "sub", "sub.go"))
	if want := "sub.go:5:9 SHA-256 (hash, symbol: crypto/sha256.Sum256)\n"; !strings.HasPrefix(stdout, want) {
		t.Errorf("output does not start with %q", want)
	}
}

// TestSymbolicLinks checks that a link given on the command line is
// followed, that a link to a directory inside a scanned directory is not,
// and that a file a link leads to is scanned once.
func TestSymbolicLinks(t *testing.T) {
	dir := project(t, app)
	parent := filepath.Dir(dir)
	other := project(t, map[string]string{"other.go": `import "crypto/des"` + "\n\nvar _ = des.NewCipher"})
	for link, target := range map[string]string{
		filepath.Join(parent, "link"):    dir,
		filepath.Join(dir, "elsewhere"):  other,
		filepath.Join(dir, "a.py"):       filepath.Join(dir, "main.go"),
		filepath.Join(dir, "zz_copy.go"): filepath.Join(dir, "main.go"),
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot make a symbolic link: %v", err)
		}
	}
	stdout, _, status := identifyCryptography(t, parent, "link")
	if status != 0 {
		t.Errorf("exit status %d, want 0", status)
	}
	for _, want := range []string{
		"link/main.go:12:10 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)\n",
		"4 uses of 4 algorithms and 0 protocols in 3 Go files.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output has no %q", want)
		}
	}
	for _, unwanted := range []string{"DES", "zz_copy.go"} {
		if strings.Contains(stdout, unwanted) {
			t.Errorf("output has %q", unwanted)
		}
	}

	// A link is read as the file it leads to, under the name of the link:
	// when it is named by itself, and when it leads to another directory,
	// whichever of the two directories comes first.
	stdout, stderr, status := identifyCryptography(t, dir, "-strict", "a.py")
	for _, want := range []string{"scan_status=complete analyzed=1 needs_review=false\n", "a.py:12:10 AES-256-GCM (", "in 1 Go file."} {
		if status != 0 || !strings.Contains(stderr+stdout, want) {
			t.Errorf("a.py: exit status %d, output has no %q", status, want)
		}
	}
	base := t.TempDir()
	for _, sub := range []string{"d1", "d2"} {
		if err := os.Mkdir(filepath.Join(base, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "d2", "x.py"), []byte("import hashlib\nhashlib.md5()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "d2", "x.py"), filepath.Join(base, "d1", "a.go")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][3]string{{"d1", "d2", "d1/a.go:2:1 MD5 ("}, {"d2", "d1", "d2/x.py:2:1 MD5 ("}} {
		stdout, _, status = identifyCryptography(t, base, tc[0], tc[1])
		if status != 0 || !strings.Contains(stdout, tc[2]) || !strings.Contains(stdout, "1 use of 1 algorithm and 0 protocols in 1 Python file.") {
			t.Errorf("%s %s: exit status %d, output has no %q", tc[0], tc[1], status, tc[2])
		}
	}
}

// TestSSL30 checks that SSL 3.0 is not shown as a version of TLS. CycloneDX
// has no protocol type for SSL, so the type stays "tls".
// TestSpecialFiles checks that only regular files are read. A named pipe
// with a .go name, or with no extension, would block the scan, and a link
// to /dev/zero would never end.
func TestSpecialFiles(t *testing.T) {
	dir := project(t, app)
	if err := os.Symlink(os.DevNull, filepath.Join(dir, "device.go")); err != nil {
		t.Skipf("cannot make a symbolic link: %v", err)
	}
	if _, err := os.Stat("/dev/zero"); err == nil {
		if err := os.Symlink("/dev/zero", filepath.Join(dir, "endless.go")); err != nil {
			t.Fatal(err)
		}
	}
	makePipe(t, filepath.Join(dir, "pipe.go"))
	makePipe(t, filepath.Join(dir, "pipe"))

	stdout, stderr, status := identifyCryptography(t, filepath.Dir(dir), filepath.Base(dir))
	if status != 0 {
		t.Errorf("exit status %d, want 0; stderr: %s", status, stderr)
	}
	if want := "4 uses of 4 algorithms and 0 protocols in 3 Go files."; !strings.Contains(stdout, want) {
		t.Errorf("output has no %q:\n%s", want, stdout)
	}
	for _, unwanted := range []string{"device.go", "endless.go", "pipe.go"} {
		if strings.Contains(stdout+stderr, unwanted) {
			t.Errorf("output names %s", unwanted)
		}
	}
}

// TestMaxSize checks that a file over -max_size is named and not scanned,
// that the other files are, and that 0 turns the limit off.
func TestMaxSize(t *testing.T) {
	dir := project(t, map[string]string{
		"small.go": `import "crypto/md5"` + "\n\nvar _ = md5.Sum",
		"large.go": `import "crypto/sha1"` + "\n\nvar _ = sha1.Sum\n\n// " + strings.Repeat("x", 2000),
	})
	parent, base := filepath.Dir(dir), filepath.Base(dir)

	stdout, stderr, status := identifyCryptography(t, parent, "-max_size", "1000", base)
	if status != 1 {
		t.Errorf("exit status %d, want 1: the report is not complete", status)
	}
	if !strings.Contains(stdout, "small.go:") || strings.Contains(stdout, "SHA-1") {
		t.Errorf("output:\n%s", stdout)
	}
	if want := "cannot scan " + base + "/large.go: the file is larger than 1000 bytes (-max_size)"; !strings.Contains(stderr, want) {
		t.Errorf("stderr has no %q:\n%s", want, stderr)
	}

	stdout, _, status = identifyCryptography(t, parent, "-max_size", "0", base)
	if status != 0 || !strings.Contains(stdout, "SHA-1") {
		t.Errorf("-max_size 0: exit status %d, output:\n%s", status, stdout)
	}
	if _, _, status = identifyCryptography(t, parent, "-max_size", "-1", base); status != 2 {
		t.Errorf("-max_size -1: exit status %d, want 2", status)
	}
}

func TestSSL30(t *testing.T) {
	dir := project(t, map[string]string{"main.go": `import "crypto/tls"` + "\n\nvar _ = tls.Config{MinVersion: tls.VersionSSL30}"})
	cbomFile := filepath.Join(t.TempDir(), "cbom.json")
	stdout, _, status := identifyCryptography(t, dir, "-cbom", cbomFile, ".")
	if status != 0 {
		t.Errorf("exit status %d, want 0", status)
	}
	if want := "SSL 3.0 (protocol: tls, status: broken, symbol: crypto/tls.VersionSSL30)\n"; !strings.Contains(stdout, want) {
		t.Errorf("output has no %q", want)
	}
	if strings.Contains(stdout, "tls 3.0") {
		t.Error(`output reads "tls 3.0"`)
	}
	var bom struct {
		Components []struct {
			Name             string `json:"name"`
			CryptoProperties struct {
				ProtocolProperties struct {
					Type    string `json:"type"`
					Version string `json:"version"`
				} `json:"protocolProperties"`
			} `json:"cryptoProperties"`
		} `json:"components"`
	}
	readJSON(t, cbomFile, &bom)
	found := false
	for _, c := range bom.Components {
		if c.Name != "SSL 3.0" {
			continue
		}
		found = true
		if pp := c.CryptoProperties.ProtocolProperties; pp.Type != "tls" || pp.Version != "SSL 3.0" {
			t.Errorf("SSL 3.0 protocol properties %+v", pp)
		}
	}
	if !found {
		t.Error("the CBOM has no SSL 3.0 component")
	}
}

// TestControlCharactersInNames checks that a file name cannot add a line
// to the output or hide one: a newline and a terminal escape sequence are
// printed as escapes.
func TestControlCharactersInNames(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"ok.go: no cryptography\nreal.go": "import \"crypto/md5\"\n\nvar _ = md5.New\n",
		"e\x1b[2Ks.go":                    "import \"crypto/des\"\n\nvar _ = des.NewCipher\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package x\n\n"+body), 0o644); err != nil {
			t.Skipf("this system does not allow the name %q: %v", name, err)
		}
	}
	stdout, stderr, status := identifyCryptography(t, dir, ".")
	if status != 0 {
		t.Fatalf("exit status %d, want 0; stderr:\n%s", status, stderr)
	}
	for _, want := range []string{
		`ok.go: no cryptography\nreal.go:5:9 MD5 (hash, status: broken, symbol: crypto/md5.New)`,
		`e\x1b[2Ks.go:5:9 DES (`,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(stdout, "\nreal.go") || strings.Contains(stdout+stderr, "\x1b") {
		t.Errorf("a file name adds or hides a line:\n%q", stdout)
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
	cmd := exec.Command(os.Args[0], fixtures)
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = full, &errOut
	err = cmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("identify_cryptography with a full standard output: %v, want exit status 1 (a complete report exits with 0)", err)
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
	_, stderr, status := identifyCryptography(t, dir, "-json", out, "-cbom", out, dir)
	data, err := os.ReadFile(out)
	if status != 2 || !strings.Contains(stderr, "different files") || err != nil || string(data) != "previous" {
		t.Fatalf("collision: status %d, stderr %q, existing report %q, read error %v", status, stderr, data, err)
	}
}

func TestStrictCoverage(t *testing.T) {
	dir := t.TempDir()
	for filename, body := range map[string]string{"ok.py": "import hashlib\nhashlib.sha256()", "bad.py": "import hashlib\nhashlib.md5(", "empty.go": "package p", "other.js": "const x = 1",
		"script": "#!/usr/bin/env python3\nimport hashlib\nhashlib.sha256()", "serve": "#!/usr/bin/env node\n", "token.py": "import jwt"} {
		if err := os.WriteFile(filepath.Join(dir, filename), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args          []string
		exit, assets  int
		status, issue string
	}{
		{[]string{"empty.go"}, 0, 0, "complete", ""},
		{[]string{"bad.py"}, 1, 0, "failed", "SOURCE_PARSE_ERROR"},
		{[]string{"ok.py", "bad.py"}, 5, 1, "partial", "SOURCE_PARSE_ERROR"},
		{[]string{"ok.py", "other.js"}, 5, 1, "partial", "UNSUPPORTED_LANGUAGE"},
		{[]string{"script"}, 0, 1, "complete", ""},
		{[]string{"ok.py", "serve"}, 5, 1, "partial", "UNSUPPORTED_LANGUAGE"},
		{[]string{"token.py"}, 5, 0, "partial", "CRYPTOGRAPHY_UNSUPPORTED_LIBRARY"},
		{[]string{"-max_size", "9223372036854775807", "ok.py"}, 0, 1, "complete", ""},
	} {
		path := filepath.Join(t.TempDir(), "out.json")
		_, _, rc := identifyCryptography(t, dir, append([]string{"-strict", "-json", path}, tc.args...)...)
		var r struct {
			Scan struct {
				Status      string `json:"scan_status"`
				Diagnostics []struct{ Code string }
			}
			Assets []struct{ Name string }
		}
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &r) != nil || rc != tc.exit || r.Scan.Status != tc.status || len(r.Assets) != tc.assets || tc.assets > 0 && r.Assets[0].Name != "SHA-256" || tc.issue != "" && (len(r.Scan.Diagnostics) != 1 || r.Scan.Diagnostics[0].Code != tc.issue) {
			t.Errorf("%v: exit %d %v %s", tc.args, rc, err, data)
		}
	}
}

// TestStrictPlaces checks where a strict diagnostic points: at the line of
// a Go syntax error, and at a file by the name the output shows, never by
// its absolute path.
func TestStrictPlaces(t *testing.T) {
	dir := t.TempDir()
	for filename, body := range map[string]string{"ok.py": "import hashlib\nhashlib.sha256()", "bad.go": "package p\nfunc (\n"} {
		if err := os.WriteFile(filepath.Join(dir, filename), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	want := "SOURCE_PARSE_ERROR bad.go:2 expected ')', found 'EOF'; file excluded\n"
	if err := os.Symlink("nowhere.py", filepath.Join(dir, "gone.py")); err == nil {
		want += "INPUT_UNREADABLE gone.py:0 no such file or directory\n"
	}
	// A file that cannot be opened may be a script.
	locked := filepath.Join(dir, "locked")
	if err := os.WriteFile(locked, []byte("#!/usr/bin/python3\n"), 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(locked); err == nil {
		f.Close() // this user can read a file without permission to
	} else {
		want += "INPUT_UNREADABLE locked:0 permission denied\n"
	}
	path := filepath.Join(t.TempDir(), "out.json")
	_, _, rc := identifyCryptography(t, dir, "-strict", "-json", path, ".")
	var r struct {
		Scan struct {
			Diagnostics []struct {
				Code, Path, Detail string
				Line               int
			}
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &r) != nil || rc != 5 {
		t.Fatalf("exit %d %v %s", rc, err, data)
	}
	got := ""
	for _, d := range r.Scan.Diagnostics {
		got += fmt.Sprintf("%s %s:%d %s\n", d.Code, d.Path, d.Line, d.Detail)
	}
	if got != want || strings.Contains(string(data), dir) {
		t.Errorf("diagnostics:\n%swant:\n%s", got, want)
	}
}

func TestLinkedSourceExclusions(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "src")
	for _, sub := range []string{"tests", "testdata"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ alias, target, algorithm string }{
		{"tests/code.go", "regular.py", "md5"},
		{"alias.go", "test_external.py", "sha1"},
		{"testdata/code.go", "production.py", "sha256"},
	} {
		target := filepath.Join(base, tc.target)
		if err := os.WriteFile(target, []byte("import hashlib\nhashlib."+tc.algorithm+"()\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, tc.alias)); err != nil {
			t.Skipf("cannot create symlinks: %v", err)
		}
	}
	if err := os.Symlink("production.py", filepath.Join(base, "no_extension")); err != nil {
		t.Fatal(err)
	}
	out, stderr, status := identifyCryptography(t, base, "-strict", "no_extension")
	if status != 0 || !strings.Contains(out, "no_extension:2:1 SHA-256 ") {
		t.Errorf("direct link: exit %d: %s%s", status, stderr, out)
	}
	for _, tests := range []bool{false, true} {
		out, errout, rc := identifyCryptography(t, base, "-strict", fmt.Sprintf("-tests=%t", tests), "src")
		want := 1
		if tests {
			want = 3
		}
		if rc != 0 || !strings.Contains(errout, fmt.Sprintf("scan_status=complete analyzed=%d ", want)) ||
			!strings.Contains(out, "src/testdata/code.go:2:1 SHA-256 ") ||
			strings.Contains(out, "src/tests/code.go:2:1 MD5 ") != tests ||
			strings.Contains(out, "src/alias.go:2:1 SHA-1 ") != tests {
			t.Errorf("tests=%t exit=%d: %s%s", tests, rc, errout, out)
		}
	}
}
