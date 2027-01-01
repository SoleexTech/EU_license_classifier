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

package cryptography

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/<language>.expected.txt from the scanner's output")

// schemaDir holds the official CycloneDX schemas. They are shared with the
// model BOM, so they live next to the shared BOM types, not in testdata.
const schemaDir = "../internal/cyclonedx/schemas"

// A license header that touches the package clause becomes the
// documentation of the package.
func TestPackageDocumentation(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	documented := 0
	for _, name := range names {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if file.Doc == nil {
			continue
		}
		documented++
		if strings.Contains(file.Doc.Text(), "Licensed under") {
			t.Errorf("%s: the license header is part of the package documentation", name)
		}
	}
	if documented != 1 {
		t.Errorf("%d files document the package, want 1", documented)
	}
}

func newScanner(t *testing.T) *Scanner {
	t.Helper()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// scan scans one source file, given without its package clause.
func scan(t *testing.T, src string) []Finding {
	t.Helper()
	fs, err := newScanner(t).ScanSource("x.go", []byte("package x\n\n"+src))
	if err != nil {
		t.Fatalf("scan: %v\n%s", err, src)
	}
	for _, f := range fs {
		t.Logf("%d:%d %s (%s, %s) status=%q symbol=%s", f.Line, f.Column, f.Name, f.AssetType, f.Primitive, f.Status, f.Symbol)
	}
	return fs
}

func names(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

func TestCatalog(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"go", "golang.org/x/crypto", "cyclonedx"} {
		if c.Sources[k] == "" {
			t.Errorf("catalogue sources have no %q", k)
		}
	}
	t.Logf("catalogue: %d packages from %v", len(c.Packages), c.Sources)
	enums := schemaEnums(t)
	check := func(where string, s *Spec) {
		if s == nil {
			return
		}
		if s.Name == "" {
			t.Errorf("%s: no name", where)
		}
		if s.AssetType == "" || s.AssetType == "algorithm" {
			if !enums["primitive"][s.Primitive] {
				t.Errorf("%s: primitive %q", where, s.Primitive)
			}
		} else if s.Protocol == nil || !enums["protocol"][s.Protocol.Type] {
			t.Errorf("%s: protocol %+v", where, s.Protocol)
		}
		if s.Mode != "" && !enums["mode"][s.Mode] {
			t.Errorf("%s: mode %q", where, s.Mode)
		}
		if s.Padding != "" && !enums["padding"][s.Padding] {
			t.Errorf("%s: padding %q", where, s.Padding)
		}
		for _, f := range s.Functions {
			if !enums["function"][f] {
				t.Errorf("%s: function %q", where, f)
			}
		}
		if s.Family != "" && !strings.Contains(s.Family, "{") && !enums["family"][s.Family] {
			t.Errorf("%s: family %q", where, s.Family)
		}
		if s.Curve != "" && !strings.Contains(s.Curve, "{") && !enums["curve"][s.Curve] {
			t.Errorf("%s: curve %q", where, s.Curve)
		}
		for _, n := range s.Notices {
			if Severity(n.Status) == 0 || n.Text == "" || n.Source == "" {
				t.Errorf("%s: notice %+v", where, n)
			}
		}
		if s.Quantum == "vulnerable" && (s.NISTQuantumLevel == nil || *s.NISTQuantumLevel != 0) {
			t.Errorf("%s: quantum-vulnerable without NIST quantum security level 0", where)
		}
	}
	for path, p := range c.Packages {
		if p.Name == "" || (p.Module != "std" && p.Module != "golang.org/x/crypto") {
			t.Errorf("%s: name %q, module %q", path, p.Name, p.Module)
		}
		check(path+" default", p.Default)
		for name, s := range p.Symbols {
			check(path+"."+name, s)
		}
		for name, s := range p.Fields {
			check(path+"."+name, s)
		}
	}
	// The catalogues of the other languages hold the same kind of values.
	for id, lc := range c.Languages {
		for module, m := range lc.Modules {
			if lc.Sources[m.Source] == "" {
				t.Errorf("%s: %s: source %q is not in the sources", id, module, m.Source)
			}
			for name, s := range m.Symbols {
				check(id+": "+module+"."+name, s)
			}
		}
		for table, specs := range lc.Names {
			for name, s := range specs {
				check(id+": name "+table+"/"+name, s)
				if name != strings.ToLower(name) || len(s.Args)+len(s.Keywords)+len(s.Tables) > 0 {
					t.Errorf("%s: name %s/%s: a name is in lower case and has no arguments", id, table, name)
				}
			}
		}
	}
}

// schemaEnums reads the values the catalogue may use from the CycloneDX
// schemas in testdata.
func schemaEnums(t *testing.T) map[string]map[string]bool {
	t.Helper()
	read := func(path string) map[string]any {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	enum := func(m map[string]any, path ...string) map[string]bool {
		var cur any = m
		for _, p := range path {
			cur = cur.(map[string]any)[p]
		}
		out := map[string]bool{}
		for _, v := range cur.(map[string]any)["enum"].([]any) {
			out[v.(string)] = true
		}
		return out
	}
	alg := []string{"definitions", "cryptoProperties", "properties", "algorithmProperties", "properties"}
	out := map[string]map[string]bool{}
	for _, v := range []string{"1.6", "1.7"} {
		s := read(filepath.Join(schemaDir, v, "bom-"+v+".schema.json"))
		for name, path := range map[string][]string{
			"primitive": append(append([]string(nil), alg...), "primitive"),
			"mode":      append(append([]string(nil), alg...), "mode"),
			"padding":   append(append([]string(nil), alg...), "padding"),
			"function":  append(append([]string(nil), alg...), "cryptoFunctions", "items"),
			"protocol":  {"definitions", "cryptoProperties", "properties", "protocolProperties", "properties", "type"},
		} {
			e := enum(s, path...)
			if out[name] == nil {
				out[name] = e
				continue
			}
			for k := range out[name] {
				if !e[k] { // keep the values both versions allow
					delete(out[name], k)
				}
			}
		}
	}
	defs := read(filepath.Join(schemaDir, "1.7", "cryptography-defs.schema.json"))
	out["family"] = enum(defs, "definitions", "algorithmFamiliesEnum")
	out["curve"] = enum(defs, "definitions", "ellipticCurvesEnum")
	return out
}

// fixtureCase is one finding a fixture is there for.
type fixtureCase struct {
	path               string
	line               int
	name, status, mode string
}

// fixtureCases spells out, for each language, the cases its fixtures are
// there for. A language without cases fails TestFixtures: a new language
// comes with its fixtures, its expected findings and its cases.
var fixtureCases = map[string][]fixtureCase{
	"go": {
		{"aead.go", 19, "AES-256-GCM", "", "gcm"},             // key := make([]byte, 32)
		{"aead.go", 29, "AES-128-GCM", "", "gcm"},             // []byte("0123456789abcdef")
		{"aead.go", 36, "AES-GCM", "", "gcm"},                 // key size unknown
		{"legacy.go", 17, "MD5", "broken", ""},                // crypto/md5 package documentation
		{"legacy.go", 23, "3DES-CBC", "broken", "cbc"},        // the mode inherits DES's notice
		{"legacy.go", 32, "AES-192-CFB", "deprecated", "cfb"}, // var k [24]byte; k[:]
		{"pubkey.go", 21, "RSA-2048", "", ""},                 // const rsaBits = 2048
		{"pubkey.go", 24, "RSA-PKCS1-1.5-SHA-1", "broken", ""},
		{"pubkey.go", 27, "ECDSA-P-256", "", ""},
		{"pubkey.go", 32, "ML-DSA-65", "", ""},
		{"pubkey.go", 35, "DSA-2048", "deprecated", ""},
		{"kdf.go", 20, "HMAC-SHA-512", "", ""},     // hash returned by a function literal
		{"kdf.go", 28, "PBKDF2-SHA-3-256", "", ""}, // golang.org/x/crypto/pbkdf2: hash is the last argument
		{"protocols.go", 17, "TLS_RSA_WITH_RC4_128_SHA", "insecure", ""},
		{"protocols.go", 23, "TLS without certificate verification", "insecure", ""}, // cfg.InsecureSkipVerify = true
		{"protocols.go", 33, "SSH without host key verification", "insecure", ""},
		{"names.go", 16, "AES", "", ""}, // import alias
	},
	"python": {
		{"hashes.py", 14, "MD5", "insecure", ""},     // the warning of the hashlib page
		{"hashes.py", 16, "SHA-256", "", ""},         // hashlib.new(ALGORITHM): a name in a constant
		{"hashes.py", 17, "Hash", "", ""},            // the name is a parameter
		{"hashes.py", 18, "SHA-1", "insecure", ""},   // from hashlib import sha1 as legacy_sha1
		{"hashes.py", 26, "HMAC-SHA-384", "", ""},    // digestmod="sha384"
		{"hashes.py", 29, "HMAC-SHA-3-512", "", ""},  // a lambda that returns the hash
		{"hashes.py", 35, "MD5", "insecure", ""},     // hashes.Hash(hashes.MD5())
		{"ciphers.py", 19, "AES-256-GCM", "", "gcm"}, // key = os.urandom(32)
		{"ciphers.py", 25, "AES-128-CBC", "", "cbc"}, // secrets.token_bytes(16), mode=
		{"ciphers.py", 30, "AES-192-CTR", "", "ctr"}, // os.urandom(KEY_BYTES - 8)
		{"ciphers.py", 34, "AES-CTR", "", "ctr"},     // the key is a parameter
		{"ciphers.py", 38, "AES-256-ECB", "insecure", "ecb"},
		{"ciphers.py", 42, "3DES-CBC", "deprecated", "cbc"},   // the mode inherits the notice of Triple DES
		{"ciphers.py", 46, "Blowfish-CFB", "insecure", "cfb"}, // from the decrepit module
		{"ciphers.py", 50, "RC4", "insecure", ""},             // a stream cipher: mode=None
		{"ciphers.py", 58, "AES-CBC", "", "cbc"},              // the cipher and the mode are in variables
		{"ciphers.py", 63, "AES-256-GCM", "", "gcm"},          // key = AESGCM.generate_key(bit_length=256)
		{"ciphers.py", 70, "CMAC-AES", "", ""},
		{"ciphers.py", 79, "Cobblestone-128", "", ""},
		{"ciphers.py", 86, "AES-256-CFB8", "deprecated", "cfb"}, // the notice of the decrepit modes
		{"pubkey.py", 11, "RSA-2048", "", ""},                   // key_size=2048
		{"pubkey.py", 12, "RSA-4096", "", ""},                   // RSA_BITS = 4096
		{"pubkey.py", 13, "RSA", "", ""},                        // the size is a parameter
		{"pubkey.py", 20, "RSA-PKCS1-1.5", "deprecated", ""},
		{"pubkey.py", 21, "RSA-OAEP-SHA-256", "", ""},
		{"pubkey.py", 27, "EC-P-384", "", ""},                     // curve=ec.SECP384R1()
		{"pubkey.py", 28, "EC-brainpoolP256r1", "deprecated", ""}, // the key inherits the notice of its curve
		{"pubkey.py", 35, "ECDSA-SHA-1", "insecure", ""},          // the signature inherits the notice of its hash
		{"pubkey.py", 43, "DSA-2048", "deprecated", ""},           // the notice of the module
		{"kdf.py", 13, "PBKDF2-SHA-256", "", ""},                  // the hash is given by name
		{"kdf.py", 21, "PBKDF2-SHA-512", "", ""},                  // algorithm=hashes.SHA512()
		{"kdf.py", 22, "HKDF-SHA-256", "", ""},
		{"protocols.py", 13, "TLS 1.0", "deprecated", ""}, // ssl.SSLContext(ssl.PROTOCOL_TLSv1)
		{"protocols.py", 14, "SSL 3.0", "insecure", ""},
		{"protocols.py", 23, "TLS without certificate verification", "insecure", ""},
		{"names.py", 22, "SHA-512", "", ""},        // import a.b.c, used by its full name
		{"names.py", 23, "RSA-3072", "", ""},       // import ... as rsa_keys
		{"names.py", 24, "AES-128-CBC", "", "cbc"}, // KEY = b"0123456789abcdef"
		{"names.py", 30, "RSA", "", ""},            // bits is assigned twice
		{"postquantum.py", 14, "ML-KEM-768", "", ""},
		{"postquantum.py", 20, "ML-DSA-87", "", ""},        // a type hint
		{"postquantum.py", 28, "DHKEM-Curve25519", "", ""}, // the KEM of an HPKE suite
		{"postquantum.py", 33, "ML-KEM-1024", "", ""},
		{"postquantum.py", 38, "MLKEM768-X25519", "", ""}, // kem=KEM.MLKEM768_X25519
		{"postquantum.py", 44, "MLDSA44-Ed25519", "", ""}, // the SSH key of two algorithms
	},
}

// TestFixtures scans the fixtures of every language, the files in
// testdata/<language>, and compares every finding with
// testdata/<language>.expected.txt. Run with -update to rewrite those files
// after a deliberate change, and review the difference.
func TestFixtures(t *testing.T) {
	s := newScanner(t)
	for _, lang := range Languages() {
		t.Run(lang.ID, func(t *testing.T) {
			dir := filepath.Join("testdata", lang.ID)
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("language %s has no fixtures: %v", lang.ID, err)
			}
			var b strings.Builder
			var all []Finding
			files := 0
			for _, e := range entries {
				path := filepath.Join(dir, e.Name())
				if l, ok := LanguageOf(path); !ok || l.ID != lang.ID {
					t.Errorf("%s is not a %s file: the fixtures of a language are in a folder of their own", path, lang.Name)
					continue
				}
				files++
				fs, err := s.ScanFile(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, x := range fs {
					if x.Language != lang.ID {
						t.Errorf("%s: finding with language %q, want %q", path, x.Language, lang.ID)
					}
					x.Path = e.Name()
					fmt.Fprintln(&b, describe(x))
					all = append(all, x)
				}
			}
			if files == 0 || len(all) == 0 {
				t.Fatalf("language %s: %d fixture files with %d findings", lang.ID, files, len(all))
			}
			got := b.String()
			t.Logf("%d findings in %d files:\n%s", len(all), files, got)
			golden := filepath.Join("testdata", lang.ID+".expected.txt")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("findings differ from %s (run go test ./cryptography -run TestFixtures -update and review the diff)", golden)
			}

			// The cases each fixture is there for, spelled out.
			cases := fixtureCases[lang.ID]
			if len(cases) == 0 {
				t.Errorf("fixtureCases has no case for %s", lang.ID)
			}
			for _, c := range cases {
				var found *Finding
				for i := range all {
					if all[i].Path == c.path && all[i].Line == c.line && (found == nil || all[i].Name == c.name) {
						found = &all[i]
					}
				}
				if found == nil {
					t.Errorf("no finding at %s:%d", c.path, c.line)
					continue
				}
				if found.Name != c.name || found.Status != c.status || found.Mode != c.mode {
					t.Errorf("%s:%d: got %s (status %q, mode %q), want %s (status %q, mode %q)", c.path, c.line, found.Name, found.Status, found.Mode, c.name, c.status, c.mode)
				}
			}
			for _, f := range all {
				if f.Path == "names.go" && strings.Contains(f.Symbol, "sha1") {
					t.Errorf("names.go: a variable named sha1 was reported as crypto/sha1: %+v", f)
				}
				if strings.Contains(f.Symbol, "crypto/subtle") {
					t.Errorf("crypto/subtle is excluded but was reported: %+v", f)
				}
				if f.Path == "names.py" && f.Line > 38 {
					t.Errorf("names.py: text that is not cryptography was reported: %+v", f)
				}
			}
		})
	}
}

// describe writes a finding on one line for testdata/<language>.expected.txt.
func describe(f Finding) string {
	parts := []string{f.AssetType}
	add := func(k, v string) {
		if v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	add("primitive", f.Primitive)
	add("family", f.Family)
	add("param", f.Param)
	add("mode", f.Mode)
	add("padding", f.Padding)
	add("curve", f.Curve)
	add("functions", strings.Join(f.Functions, "+"))
	add("identifier", f.Identifier)
	add("quantum", f.Quantum)
	if f.NISTQuantumLevel != nil {
		add("nist-level", fmt.Sprint(*f.NISTQuantumLevel))
	}
	if p := f.Protocol; p != nil {
		add("protocol", p.Type)
		add("version", p.Version)
		if p.CipherSuite != nil {
			add("suite", strings.Join(p.CipherSuite.Identifiers, ","))
		}
	}
	add("status", f.Status)
	var sources []string
	for _, n := range f.Notices {
		sources = append(sources, n.Status+"@"+n.Source)
	}
	add("notices", strings.Join(sources, "+"))
	return fmt.Sprintf("%s:%d:%d %s [%s] %s", f.Path, f.Line, f.Column, f.Name, strings.Join(parts, " "), f.Symbol)
}

// TestArguments covers how the scanner reads the arguments of a call.
func TestArguments(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"key size from arithmetic", `import "crypto/rsa"
func f() { rsa.GenerateKey(nil, 2*1024) }`, []string{"RSA-2048"}},
		{"key size from a conversion and a variable", `import "crypto/rsa"
func f() { bits := int(3072); rsa.GenerateKey(nil, bits) }`, []string{"RSA-3072"}},
		{"key size the file does not show", `import "crypto/rsa"
func f(bits int) { rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"AES key of an invalid size is ignored", `import "crypto/aes"
func f() { aes.NewCipher(make([]byte, 20)) }`, []string{"AES"}},
		{"AES key from a slice of an array", `import "crypto/aes"
func f(k [64]byte) { aes.NewCipher(k[:16]) }`, []string{"AES-128"}},
		{"AES key from an array literal", `import "crypto/aes"
func f() { aes.NewCipher([32]byte{}[:]) }`, []string{"AES-256"}},
		{"AES key from a composite literal", `import "crypto/aes"
func f() { aes.NewCipher([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}) }`, []string{"AES-128"}},
		{"hash as a method value of crypto.Hash", `import ("crypto"; "crypto/hmac")
func f(k []byte) { hmac.New(crypto.SHA384.New, k) }`, []string{"HMAC-SHA-384"}},
		{"hash from a variable", `import ("crypto/hmac"; "crypto/sha256")
func f(k []byte) { h := sha256.New224; hmac.New(h, k) }`, []string{"HMAC-SHA-224"}},
		{"generic instantiation", `import ("crypto/hkdf"; "crypto/sha512"; "hash")
func f(s []byte) { hkdf.Key[func() hash.Hash](sha512.New, s, nil, "", 32) }`, []string{"HKDF-SHA-512"}},
		{"curve of a key", `import ("crypto/ecdsa"; "crypto/elliptic"; "crypto/rand")
func f() { ecdsa.GenerateKey(elliptic.P384(), rand.Reader) }`, []string{"ECDSA-P-384", "CSPRNG"}},
		{"curve the file does not show", `import "crypto/ecdsa"
func f(c any) { ecdsa.GenerateKey(c, nil) }`, []string{"ECDSA"}},
		{"block cipher declared in another statement", `import ("crypto/cipher"; "crypto/des")
func f(k, iv []byte) { var b, _ = des.NewCipher(k); cipher.NewCTR(b, iv) }`, []string{"DES-CTR"}},
		{"block cipher as a function value", `import ("crypto/aes"; "golang.org/x/crypto/xts")
func f(k []byte) { xts.NewCipher(aes.NewCipher, k) }`, []string{"AES-XTS"}},
		{"block cipher the file does not show", `import "crypto/cipher"
func f(b cipher.Block) { cipher.NewGCM(b) }`, []string{"GCM"}},
		{"variant", `import "crypto/x509"
func f() { x509.EncryptPEMBlock(nil, "", nil, nil, x509.PEMCipherAES256) }`, []string{"AES-256-CBC"}},
		{"a variable named like a package", `import "crypto/md5"
func f() { md5 := struct{ Sum func() }{}; md5.Sum() }
var _ = md5.Size`, []string{"MD5"}},
		{"dot import", `import . "crypto/sha256"
func f() { _ = Sum256(nil) }`, []string{"SHA-256"}},
		{"identifier that names no algorithm", `import "crypto/hmac"
func f(a, b []byte) bool { return hmac.Equal(a, b) }`, nil},
		{"package that is not catalogued", `import "crypto/subtle"
func f(a, b []byte) int { return subtle.ConstantTimeCompare(a, b) }`, nil},
		{"field set to another value", `import "crypto/tls"
var c = tls.Config{InsecureSkipVerify: false}`, []string{"TLS"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := names(scan(t, c.src))
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestChangedVariables checks that the scanner does not name a key size, a
// key length or a hash from a variable whose value can change. Naming the
// value of the declaration could report a stronger algorithm than the
// program uses.
func TestChangedVariables(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"key size assigned again", `import "crypto/rsa"
func f() { bits := 4096; bits = 1024; rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"key size assigned again after the call", `import "crypto/rsa"
func f() { bits := 4096; rsa.GenerateKey(nil, bits); bits = 1024; _ = bits }`, []string{"RSA"}},
		{"key size changed with an operator", `import "crypto/rsa"
func f() { bits := 4096; bits /= 4; rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"key size incremented", `import "crypto/rsa"
func f() { bits := 2047; bits++; rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"key size changed by a loop", `import "crypto/rsa"
func f() { for bits := 1024; bits <= 4096; bits *= 2 { rsa.GenerateKey(nil, bits) } }`, []string{"RSA"}},
		{"key size set by a range statement", `import "crypto/rsa"
func f(sizes []int) { bits := 4096; for _, bits = range sizes { rsa.GenerateKey(nil, bits) } }`, []string{"RSA"}},
		{"key size whose address is taken", `import "crypto/rsa"
func f(set func(*int)) { bits := 4096; set(&bits); rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"key size assigned again in a := statement", `import "crypto/rsa"
func f() { bits, a := 4096, 1; bits, b := 1024, 2; _, _ = a, b; rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"key size computed from a variable that changes", `import "crypto/rsa"
func f() { n := 2; n = 1; bits := n * 2048; rsa.GenerateKey(nil, bits) }`, []string{"RSA"}},
		{"key assigned again", `import "crypto/aes"
func f(short bool) { key := make([]byte, 32); if short { key = make([]byte, 16) }; aes.NewCipher(key) }`, []string{"AES"}},
		// The hashes are reported where they are named: SHA-1 is not hidden.
		{"hash assigned again", `import ("crypto/hmac"; "crypto/sha1"; "crypto/sha256")
func f(k []byte, old bool) { h := sha256.New; if old { h = sha1.New }; hmac.New(h, k) }`, []string{"SHA-256", "SHA-1", "HMAC"}},

		// What still gives a value.
		{"a variable declared again in an inner block is another variable", `import "crypto/rsa"
func f() { bits := 4096; { bits := 1024; rsa.GenerateKey(nil, bits) }; _ = bits }`, []string{"RSA-1024"}},
		{"a constant", `import "crypto/rsa"
const bits = 3072
func f() { rsa.GenerateKey(nil, bits) }`, []string{"RSA-3072"}},
		{"an array keeps its length when it is assigned again", `import "crypto/aes"
func f() { var k [32]byte; k = [32]byte{1}; aes.NewCipher(k[:]) }`, []string{"AES-256"}},
		{"key size with an underscore", `import "crypto/rsa"
func f() { rsa.GenerateKey(nil, 2_048) }`, []string{"RSA-2048"}},
		{"key size in hexadecimal", `import "crypto/rsa"
func f() { rsa.GenerateKey(nil, 0x800) }`, []string{"RSA-2048"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := names(scan(t, c.src))
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestFoldedArguments checks when a hash or a cipher that is the argument of
// another call is reported by itself. It is part of the other finding
// (HMAC-SHA-1) when the program does nothing else with it. A variable that
// is also used in another way is reported too: folding it would hide that
// use, and with it the notices of a broken algorithm.
func TestFoldedArguments(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"hash named in the call", `import ("crypto/hmac"; "crypto/sha1")
func f(k []byte) { hmac.New(sha1.New, k) }`, []string{"HMAC-SHA-1"}},
		{"hash in a variable that is only an argument", `import ("crypto/hmac"; "crypto/sha1")
func f(k []byte) { h := sha1.New; hmac.New(h, k); hmac.New(h, k) }`, []string{"HMAC-SHA-1", "HMAC-SHA-1"}},
		{"hash in a variable that is also called", `import ("crypto/hmac"; "crypto/sha1")
func f(k, m []byte) []byte { h := sha1.New; hmac.New(h, k); d := h(); d.Write(m); return d.Sum(nil) }`, []string{"SHA-1", "HMAC-SHA-1"}},
		{"cipher in a variable that is only an argument", `import ("crypto/aes"; "crypto/cipher")
func f(iv []byte) { b, _ := aes.NewCipher(make([]byte, 32)); cipher.NewCBCEncrypter(b, iv) }`, []string{"AES-256-CBC"}},
		{"cipher in a variable that is also used directly", `import ("crypto/aes"; "crypto/cipher")
func f(iv, buf []byte) { b, _ := aes.NewCipher(make([]byte, 32)); cipher.NewCBCEncrypter(b, iv); b.Encrypt(buf, buf) }`, []string{"AES-256", "AES-256-CBC"}},
		{"cipher passed through a second variable", `import ("crypto/aes"; "crypto/cipher")
func f(iv []byte) { b, _ := aes.NewCipher(make([]byte, 16)); c := b; cipher.NewCTR(c, iv) }`, []string{"AES-128-CTR"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fs := scan(t, c.src)
			got := names(fs)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("got %q, want %q", got, c.want)
			}
			for _, f := range fs {
				if f.Name == "SHA-1" && f.Status != StatusBroken {
					t.Errorf("SHA-1 has status %q, want %q", f.Status, StatusBroken)
				}
			}
		})
	}
}

// TestFields covers the struct field the catalogue reports:
// crypto/tls.Config.InsecureSkipVerify set to true.
func TestFields(t *testing.T) {
	const noVerify = "TLS without certificate verification"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		// In a composite literal.
		{"true", `import "crypto/tls"
var c = tls.Config{InsecureSkipVerify: true}`, []string{"TLS", noVerify}},
		{"true in parentheses", `import "crypto/tls"
var c = &tls.Config{InsecureSkipVerify: (true)}`, []string{"TLS", noVerify}},
		{"a constant of the file", `import "crypto/tls"
const skip = true
var c = tls.Config{InsecureSkipVerify: skip}`, []string{"TLS", noVerify}},
		{"a constant equal to another constant", `import "crypto/tls"
const (
	yes  = true
	skip = (yes)
)
var c = tls.Config{InsecureSkipVerify: skip}`, []string{"TLS", noVerify}},
		{"false", `import "crypto/tls"
var c = tls.Config{InsecureSkipVerify: false}`, []string{"TLS"}},
		{"a constant that is false", `import "crypto/tls"
const skip = false
var c = tls.Config{InsecureSkipVerify: skip}`, []string{"TLS"}},
		{"a variable is not followed", `import "crypto/tls"
var skip = true
var c = tls.Config{InsecureSkipVerify: skip}`, []string{"TLS"}},
		{"a parameter is not followed", `import "crypto/tls"
func f(skip bool) *tls.Config { return &tls.Config{InsecureSkipVerify: skip} }`, []string{"TLS", "TLS"}},
		{"elements of a slice", `import "crypto/tls"
var cs = []tls.Config{{InsecureSkipVerify: true}, {InsecureSkipVerify: false}, {InsecureSkipVerify: true}}`, []string{"TLS", noVerify, noVerify}},
		{"elements of a slice of pointers", `import "crypto/tls"
var cs = []*tls.Config{{InsecureSkipVerify: true}}`, []string{"TLS", noVerify}},
		{"elements of an array", `import "crypto/tls"
var cs = [...]tls.Config{{InsecureSkipVerify: true}}`, []string{"TLS", noVerify}},
		{"values of a map", `import "crypto/tls"
var cs = map[string]*tls.Config{"test": {InsecureSkipVerify: true}}`, []string{"TLS", noVerify}},
		{"elements of a slice of slices", `import "crypto/tls"
var cs = [][]tls.Config{{{InsecureSkipVerify: true}}}`, []string{"TLS", noVerify}},
		{"a literal of another type", `import "crypto/tls"
type options struct{ InsecureSkipVerify bool }
var o = []options{{InsecureSkipVerify: true}}
var _ tls.Config`, []string{"TLS"}},

		// In an assignment.
		{"assigned to a parameter", `import "crypto/tls"
func f(c *tls.Config) { c.InsecureSkipVerify = true }`, []string{"TLS", noVerify}},
		{"assigned to a variable made with a literal", `import "crypto/tls"
func f() { c := &tls.Config{}; c.InsecureSkipVerify = true }`, []string{"TLS", noVerify}},
		{"assigned to a variable made with new", `import "crypto/tls"
func f() { c := new(tls.Config); c.InsecureSkipVerify = (true) }`, []string{"TLS", noVerify}},
		{"assigned to a declared variable", `import "crypto/tls"
func f() { var c tls.Config; c.InsecureSkipVerify = true }`, []string{"TLS", noVerify}},
		{"assigned false", `import "crypto/tls"
func f(c *tls.Config) { c.InsecureSkipVerify = false }`, []string{"TLS"}},
		{"assigned to a type declared from tls.Config", `import "crypto/tls"
type config tls.Config
func f(c *config) { c.InsecureSkipVerify = true }`, []string{"TLS", noVerify}},
		{"assigned to a type that embeds tls.Config", `import "crypto/tls"
type options struct {
	*tls.Config
	name string
}
func f(o options) { o.InsecureSkipVerify = true }`, []string{"TLS", noVerify}},
		// The type of the value is not written in the file. The file
		// imports crypto/tls, so the field is taken to be its field.
		{"assigned to a value of an unknown type", `import "crypto/tls"
func f() { c := tls.Client(nil, nil).ConnectionState; _ = c; d := defaults(); d.InsecureSkipVerify = true }`, []string{"TLS", noVerify}},
		// A field of the same name in a type of the program is not the
		// field of crypto/tls.
		{"own type as a parameter", `import "crypto/tls"
type options struct{ InsecureSkipVerify bool }
func f(o *options) { o.InsecureSkipVerify = true }
var _ tls.Config`, []string{"TLS"}},
		{"own type made with a literal", `import "crypto/tls"
type options struct{ InsecureSkipVerify bool }
func f() { o := &options{}; o.InsecureSkipVerify = true }
var _ tls.Config`, []string{"TLS"}},
		{"own type as a declared variable", `import "crypto/tls"
type options struct{ InsecureSkipVerify bool }
func f() { var o options; o.InsecureSkipVerify = true }
var _ tls.Config`, []string{"TLS"}},
		{"a type of another package", `import ("crypto/tls"; "example.com/client")
func f(o *client.Options) { o.InsecureSkipVerify = true }
var _ tls.Config`, []string{"TLS"}},
		// A limit: without the import, the scanner does not know that the
		// field can be the one of crypto/tls.
		{"a file that does not import crypto/tls", `import "example.com/client"
func f() { c := client.TLS(); c.InsecureSkipVerify = true }`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			fs := scan(t, c.src)
			got := names(fs)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("got %q, want %q", got, c.want)
			}
			for _, f := range fs {
				if f.Name != noVerify {
					continue
				}
				if f.Symbol != "crypto/tls.Config.InsecureSkipVerify" || f.Status != StatusInsecure {
					t.Errorf("symbol %q, status %q", f.Symbol, f.Status)
				}
			}
		})
	}
}

// TestImportsWithoutAName covers a limit of the scanner. A dot import and a
// blank import give the scanner no package name to look for, so each is
// reported once, at the import, as the default of its package. The uses are
// not reported one by one.
func TestImportsWithoutAName(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"dot import", `import . "crypto/md5"
func f(b []byte) { _ = Sum(b); _ = New() }`, []string{"MD5"}},
		{"blank import", `import _ "crypto/sha512"`, []string{"SHA-512"}},
		{"a package without a default", `import . "crypto/cipher"
func f(b Block) { NewGCM(b) }`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			fs := scan(t, c.src)
			if got := names(fs); strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("got %q, want %q", got, c.want)
			}
			for _, f := range fs {
				if f.Line != 3 || strings.Contains(strings.TrimPrefix(f.Symbol, "crypto/"), ".") {
					t.Errorf("reported at line %d with symbol %q, want the import at line 3", f.Line, f.Symbol)
				}
			}
		})
	}
}

// TestLineDirective checks that a finding gives the place in the file that
// was scanned. A //line comment, as generated code has, must not move it to
// another file.
func TestLineDirective(t *testing.T) {
	fs := scan(t, `import "crypto/md5"

//line generated.y:100
var _ = md5.New`)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1", len(fs))
	}
	if f := fs[0]; f.Path != "x.go" || f.Line != 6 || f.Column != 9 {
		t.Errorf("found at %s:%d:%d, want x.go:6:9", f.Path, f.Line, f.Column)
	}
}

// TestSeverity checks that Statuses is in the order Severity gives.
func TestSeverity(t *testing.T) {
	for i, s := range Statuses {
		if Severity(s) == 0 {
			t.Errorf("Severity(%q) is 0", s)
		}
		if i > 0 && Severity(Statuses[i-1]) <= Severity(s) {
			t.Errorf("%q is not more severe than %q", Statuses[i-1], s)
		}
	}
	for _, s := range []string{"", "unknown"} {
		if Severity(s) != 0 {
			t.Errorf("Severity(%q) is %d, want 0", s, Severity(s))
		}
	}
}

// TestCatalogField checks the lookup of a reported struct field with and
// without the name of its type.
func TestCatalogField(t *testing.T) {
	c := newScanner(t).Catalog()
	const symbol = "crypto/tls.Config.InsecureSkipVerify"
	for _, typeName := range []string{"Config", ""} {
		if spec, got := c.Field("crypto/tls", typeName, "InsecureSkipVerify"); spec == nil || got != symbol {
			t.Errorf("Field with type %q: spec %v, symbol %q", typeName, spec, got)
		}
	}
	for _, q := range [][3]string{
		{"crypto/tls", "Certificate", "InsecureSkipVerify"}, // another type
		{"crypto/tls", "", "ServerName"},                    // a field that is not reported
		{"crypto/sha256", "", "InsecureSkipVerify"},         // a package without fields
		{"example.com/client", "", "InsecureSkipVerify"},    // not in the catalogue
	} {
		if spec, got := c.Field(q[0], q[1], q[2]); spec != nil || got != "" {
			t.Errorf("Field(%q, %q, %q): spec %v, symbol %q, want none", q[0], q[1], q[2], spec, got)
		}
	}
}

func TestInheritedNotices(t *testing.T) {
	fs := scan(t, `import ("crypto/cipher"; "crypto/des"; "crypto/hmac"; "crypto/sha1"; "crypto/rsa"; "crypto")
func f(k, iv []byte) {
	b, _ := des.NewTripleDESCipher(k)
	cipher.NewOFB(b, iv)
	hmac.New(sha1.New, k)
	rsa.VerifyPKCS1v15(nil, crypto.SHA1, nil, nil)
}`)
	want := map[string][]string{
		// The mode is deprecated in crypto/cipher and DES is broken.
		"3DES-OFB": {"broken@crypto/des", "deprecated@crypto/cipher.NewOFB"},
		// HMAC does not depend on the collision resistance that SHA-1
		// lacks, so HMAC-SHA-1 does not take SHA-1's notice.
		"HMAC-SHA-1": nil,
		// A signature does.
		"RSA-PKCS1-1.5-SHA-1": {"broken@crypto/sha1"},
	}
	if len(fs) != len(want) {
		t.Fatalf("got %d findings, want %d", len(fs), len(want))
	}
	for _, f := range fs {
		var got []string
		for _, n := range f.Notices {
			got = append(got, n.Status+"@"+n.Source)
		}
		if strings.Join(got, ",") != strings.Join(want[f.Name], ",") {
			t.Errorf("%s: notices %q, want %q", f.Name, got, want[f.Name])
		}
	}
}

func TestInvalidSource(t *testing.T) {
	if _, err := newScanner(t).ScanSource("bad.go", []byte("package x\nfunc {")); err == nil {
		t.Error("no error for invalid Go")
	}
}

func TestGroup(t *testing.T) {
	fs := scan(t, `import ("crypto/aes"; "crypto/cipher"; "golang.org/x/crypto/ssh")
func f(iv []byte) {
	k := make([]byte, 16)
	b, _ := aes.NewCipher(k)
	cipher.NewCBCEncrypter(b, iv)
	cipher.NewCBCDecrypter(b, iv)
	_ = ssh.InsecureCipherAES128CBC
}`)
	assets := Group(fs)
	if len(assets) != 2 {
		t.Fatalf("got %d assets, want 2: %+v", len(assets), assets)
	}
	for _, a := range assets {
		switch a.Identifier {
		case "": // encrypt and decrypt are one asset
			if a.Name != "AES-128-CBC" || strings.Join(a.Functions, ",") != "decrypt,encrypt" || len(a.Occurrences) != 2 {
				t.Errorf("crypto/cipher asset: %+v", a)
			}
		case "aes128-cbc": // the same algorithm with another notice is not
			if a.Name != "AES-128-CBC" || a.Status != "insecure" || len(a.Occurrences) != 1 {
				t.Errorf("SSH asset: %+v", a)
			}
		default:
			t.Errorf("unexpected asset %+v", a)
		}
	}
}

// TestPostQuantumAssets checks that a project in Go and Python has one asset
// for each post-quantum or hybrid algorithm, and for each part of HPKE, with
// the places of both languages.
func TestPostQuantumAssets(t *testing.T) {
	findings := append(scan(t, `import ("crypto/ecdh"; "crypto/hpke"; "crypto/mldsa"; "crypto/mlkem")
func f() {
	mlkem.GenerateKey768()
	mlkem.GenerateKey1024()
	mldsa.GenerateKey(mldsa.MLDSA44())
	mldsa.GenerateKey(mldsa.MLDSA65())
	mldsa.GenerateKey(mldsa.MLDSA87())
	hpke.NewSender(nil, hpke.HKDFSHA256(), hpke.AES128GCM(), nil)
	hpke.DHKEM(ecdh.X25519())
	hpke.DHKEM(ecdh.P256())
	hpke.DHKEM(ecdh.P384())
	hpke.DHKEM(ecdh.P521())
	hpke.MLKEM768X25519()
	hpke.MLKEM1024P384()
	hpke.HKDFSHA384()
	hpke.HKDFSHA512()
	hpke.SHAKE128()
	hpke.SHAKE256()
	hpke.AES256GCM()
	hpke.ChaCha20Poly1305()
}`), scanPython(t, `from cryptography.hazmat.primitives.asymmetric import mldsa, mlkem
from cryptography.hazmat.primitives.hpke import AEAD, KDF, KEM, Suite

mlkem.MLKEM768PrivateKey.generate()
mlkem.MLKEM1024PrivateKey.generate()
mldsa.MLDSA44PrivateKey.generate()
mldsa.MLDSA65PrivateKey.generate()
mldsa.MLDSA87PrivateKey.generate()
Suite(KEM.X25519, KDF.HKDF_SHA256, AEAD.AES_128_GCM)
Suite(KEM.P256, KDF.HKDF_SHA384, AEAD.AES_256_GCM)
Suite(KEM.P384, KDF.HKDF_SHA512, AEAD.CHACHA20_POLY1305)
SUITES = [KEM.P521, KEM.MLKEM768_X25519, KEM.MLKEM1024_P384, KDF.SHAKE128, KDF.SHAKE256]
`)...)
	want := strings.Fields(`AES-128-GCM AES-256-GCM ChaCha20-Poly1305
		DHKEM-Curve25519 DHKEM-P-256 DHKEM-P-384 DHKEM-P-521
		HKDF-SHA-256 HKDF-SHA-384 HKDF-SHA-512 HPKE
		ML-DSA-44 ML-DSA-65 ML-DSA-87 ML-KEM-1024 ML-KEM-768
		MLKEM1024-P384 MLKEM768-X25519 SHAKE128 SHAKE256`)
	var got []string
	for _, a := range Group(findings) {
		got = append(got, a.Name)
		languages := map[string]bool{}
		for _, o := range a.Occurrences {
			languages[o.Language] = true
		}
		if len(languages) != 2 {
			t.Errorf("%s is an asset of %v only: %+v", a.Name, languages, a.Properties)
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("assets\n%v, want\n%v", got, want)
	}
}

func TestCBOM(t *testing.T) {
	s := newScanner(t)
	var fs []Finding
	files, _ := filepath.Glob(filepath.Join("testdata", "src", "*.go"))
	for _, f := range files {
		x, err := s.ScanFile(f)
		if err != nil {
			t.Fatal(err)
		}
		fs = append(fs, x...)
	}
	assets := Group(fs)
	enums := schemaEnums(t)
	for _, version := range []string{"1.7", "1.6"} {
		t.Run(version, func(t *testing.T) {
			out, err := CBOM(assets, CBOMOptions{
				SpecVersion:  version,
				SerialNumber: "urn:uuid:3e671687-395b-41f5-a30f-a58921a69b79",
				Timestamp:    time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
				ToolName:     "identify_cryptography",
				ToolVersion:  "test",
				Component:    "Fixture App",
				Catalog:      s.Catalog().Sources,
			})
			if err != nil {
				t.Fatal(err)
			}
			again, _ := CBOM(assets, CBOMOptions{SpecVersion: version, SerialNumber: "urn:uuid:3e671687-395b-41f5-a30f-a58921a69b79", Timestamp: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), ToolName: "identify_cryptography", ToolVersion: "test", Component: "Fixture App", Catalog: s.Catalog().Sources})
			if string(out) != string(again) {
				t.Error("the same assets and options give different BOMs")
			}
			var bom struct {
				SpecVersion string `json:"specVersion"`
				Schema      string `json:"$schema"`
				Metadata    struct {
					Component struct {
						BOMRef string `json:"bom-ref"`
					} `json:"component"`
				} `json:"metadata"`
				Components []struct {
					Type             string `json:"type"`
					BOMRef           string `json:"bom-ref"`
					Name             string `json:"name"`
					CryptoProperties struct {
						AssetType           string         `json:"assetType"`
						AlgorithmProperties map[string]any `json:"algorithmProperties"`
						ProtocolProperties  map[string]any `json:"protocolProperties"`
					} `json:"cryptoProperties"`
					Evidence struct {
						Occurrences []map[string]any `json:"occurrences"`
					} `json:"evidence"`
				} `json:"components"`
				Dependencies []struct {
					Ref      string   `json:"ref"`
					Provides []string `json:"provides"`
				} `json:"dependencies"`
			}
			if err := json.Unmarshal(out, &bom); err != nil {
				t.Fatal(err)
			}
			if bom.SpecVersion != version || !strings.HasSuffix(bom.Schema, "bom-"+version+".schema.json") {
				t.Errorf("specVersion %q, $schema %q", bom.SpecVersion, bom.Schema)
			}
			if len(bom.Components) != len(assets) {
				t.Errorf("%d components for %d assets", len(bom.Components), len(assets))
			}
			refs := map[string]bool{}
			for _, c := range bom.Components {
				if c.Type != "cryptographic-asset" || refs[c.BOMRef] || c.BOMRef == "" {
					t.Errorf("component %s: type %q, bom-ref %q (duplicate: %v)", c.Name, c.Type, c.BOMRef, refs[c.BOMRef])
				}
				refs[c.BOMRef] = true
				if len(c.Evidence.Occurrences) == 0 {
					t.Errorf("component %s has no occurrence", c.Name)
				}
				ap := c.CryptoProperties.AlgorithmProperties
				switch c.CryptoProperties.AssetType {
				case "algorithm":
					if p, _ := ap["primitive"].(string); !enums["primitive"][p] {
						t.Errorf("component %s: primitive %q", c.Name, p)
					}
					_, family := ap["algorithmFamily"]
					_, ellipticCurve := ap["ellipticCurve"]
					_, curve := ap["curve"]
					if version == "1.6" && (family || ellipticCurve) {
						t.Errorf("component %s: 1.6 has no algorithmFamily or ellipticCurve: %v", c.Name, ap)
					}
					if version == "1.7" && curve {
						t.Errorf("component %s: 1.7 uses ellipticCurve, not curve: %v", c.Name, ap)
					}
				case "protocol":
					if p, _ := c.CryptoProperties.ProtocolProperties["type"].(string); !enums["protocol"][p] {
						t.Errorf("component %s: protocol type %q", c.Name, p)
					}
				default:
					t.Errorf("component %s: asset type %q", c.Name, c.CryptoProperties.AssetType)
				}
			}
			if len(bom.Dependencies) != 1 || bom.Dependencies[0].Ref != bom.Metadata.Component.BOMRef || len(bom.Dependencies[0].Provides) != len(assets) {
				t.Errorf("dependencies: %+v", bom.Dependencies)
			}
			for _, r := range bom.Dependencies[0].Provides {
				if !refs[r] {
					t.Errorf("provides unknown ref %s", r)
				}
			}
		})
	}
	if _, err := CBOM(assets, CBOMOptions{SpecVersion: "1.5"}); err == nil {
		t.Error("no error for CycloneDX 1.5")
	}
}
