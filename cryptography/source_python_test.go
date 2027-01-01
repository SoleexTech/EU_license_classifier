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
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// scanPython scans one Python file.
func scanPython(t *testing.T, src string) []Finding {
	t.Helper()
	fs, err := newScanner(t).ScanSource("x.py", []byte(src))
	if err != nil {
		t.Fatalf("scan: %v\n%s", err, src)
	}
	for _, f := range fs {
		if f.Language != pythonID || f.Path != "x.py" {
			t.Errorf("finding with language %q and path %q", f.Language, f.Path)
		}
		t.Logf("%d:%d %s (%s, %s) status=%q symbol=%s", f.Line, f.Column, f.Name, f.AssetType, f.Primitive, f.Status, f.Symbol)
	}
	return fs
}

func TestPythonImports(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"module", "import hashlib\nhashlib.sha256()", "SHA-256"},
		{"module alias", "import hashlib as h\nh.sha256()", "SHA-256"},
		{"several modules", "import os, hashlib as h, hmac\nh.md5()\nos.urandom(8)", "MD5 CSPRNG"},
		{"name", "from hashlib import sha256\nsha256()", "SHA-256"},
		{"name alias", "from hashlib import sha256 as s, md5 as m\ns()\nm()", "SHA-256 MD5"},
		{"names in parentheses", "from hashlib import (\n    sha256,\n    sha512 as big,\n)\nsha256()\nbig()", "SHA-256 SHA-512"},
		{"dotted module", "import cryptography.hazmat.primitives.hashes\ncryptography.hazmat.primitives.hashes.SHA256()", "SHA-256"},
		{"dotted module alias", "import cryptography.hazmat.primitives.hashes as hs\nhs.SHA256()", "SHA-256"},
		{"module from a package", "from cryptography.hazmat.primitives import hashes\nhashes.SHA256()", "SHA-256"},
		{"module from a package, alias", "from cryptography.hazmat.primitives import hashes as hs\nhs.SHA256()", "SHA-256"},
		{"package and the rest by name", "from cryptography import hazmat\nhazmat.primitives.hashes.SHA256()", "SHA-256"},
		{"class attribute", "import ssl\nssl.TLSVersion.TLSv1_3", "TLS 1.3"},
		{"class from a module", "from ssl import TLSVersion\nTLSVersion.TLSv1_3", "TLS 1.3"},
		{"class method", "from cryptography.fernet import Fernet\nFernet.generate_key()", "Fernet"},
		{"import in a function", "def f():\n    import hashlib\n    return hashlib.sha256()", "SHA-256"},
		{"import after a semicolon", "import os; import hashlib\nhashlib.sha256()", "SHA-256"},
		{"line continued with a backslash", "from hashlib import sha256, \\\n    md5\nmd5()", "MD5"},

		// What must not be reported.
		{"the import itself", "import hashlib\nfrom hashlib import md5\nfrom cryptography.fernet import Fernet", ""},
		{"relative import", "from . import hashlib\nhashlib.md5()", ""},
		{"relative module", "from .hashlib import md5\nmd5()", ""},
		{"star import", "from hashlib import *\nmd5()", ""},
		{"no import", "hashlib.md5()", ""},
		{"another module", "import zlib\nzlib.md5()", ""},
		{"a module of that name inside a package", "from mypackage import hashlib\nhashlib.md5()", ""},
		{"attribute of another object", "import hashlib\nself.hashlib.md5()\nobj.sha256()", ""},
		{"name of the module that is not catalogued", "import hashlib\nhashlib.algorithms_available\nhashlib", ""},
		{"comment", "import hashlib\n# hashlib.md5()", ""},
		{"string", "import hashlib\nx = 'hashlib.md5()'\ny = \"hashlib.md5()\"", ""},
		{"docstring", "import hashlib\n\"\"\"\nhashlib.md5()\n\"\"\"\n'''\nhashlib.sha1()\n'''", ""},
		{"raw and byte strings", "import hashlib\nx = rb'hashlib.md5()'\ny = R\"hashlib.md5()\"", ""},
		{"text of an f-string", "import hashlib\nx = f'hashlib.md5() {1}'", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.Join(names(scanPython(t, c.src)), " "); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPythonArguments(t *testing.T) {
	const imports = `import hashlib, hmac, os, secrets, ssl
from cryptography.hazmat.primitives import hashes, cmac
from cryptography.hazmat.primitives.asymmetric import ec, padding, rsa
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
`
	for _, c := range []struct{ name, src, want string }{
		// Integers.
		{"keyword", "rsa.generate_private_key(public_exponent=65537, key_size=2048)", "RSA-2048"},
		{"position", "rsa.generate_private_key(65537, 3072)", "RSA-3072"},
		{"keywords in another order", "rsa.generate_private_key(key_size=4096, public_exponent=65537)", "RSA-4096"},
		{"digits with underscores", "rsa.generate_private_key(65537, 2_048)", "RSA-2048"},
		{"constant", "BITS = 2048\nrsa.generate_private_key(65537, BITS)", "RSA-2048"},
		{"annotated constant", "BITS: int = 2048\nrsa.generate_private_key(65537, BITS)", "RSA-2048"},
		{"arithmetic", "rsa.generate_private_key(65537, 1024 * 2)", "RSA-2048"},
		{"shift", "rsa.generate_private_key(65537, 1 << 11)", "RSA-2048"},
		{"in parentheses", "rsa.generate_private_key(65537, (2048))", "RSA-2048"},
		{"not known", "rsa.generate_private_key(65537, size)", "RSA"},
		{"a call", "rsa.generate_private_key(65537, size())", "RSA"},
		{"unpacked arguments", "rsa.generate_private_key(*args)", "RSA"},
		{"position after unpacked arguments", "rsa.generate_private_key(*args, 2048)", "RSA"},
		{"unpacked keywords", "rsa.generate_private_key(**options)", "RSA"},
		{"no call", "generate = rsa.generate_private_key", "RSA"},

		// Key lengths.
		{"bytes literal", "AESGCM(b'0123456789abcdef')", "AES-128-GCM"},
		{"bytes literal with escapes", `AESGCM(b'\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f')`, "AES-128-GCM"},
		{"four escaped bytes are not sixteen", `AESGCM(b'\x00\x01\x02\x03')`, "AES-GCM"},
		{"raw bytes literal", `AESGCM(rb'\x00\x01\x02\x03')`, "AES-128-GCM"},
		{"os.urandom", "AESGCM(os.urandom(32))", "AES-256-GCM CSPRNG"},
		{"secrets.token_bytes with a keyword", "AESGCM(secrets.token_bytes(nbytes=24))", "AES-192-GCM CSPRNG"},
		{"token_bytes without a size", "AESGCM(secrets.token_bytes())", "AES-GCM CSPRNG"},
		{"key in a variable", "key = os.urandom(16)\nAESGCM(key)", "CSPRNG AES-128-GCM"},
		{"generated key", "key = AESGCM.generate_key(bit_length=128)\nAESGCM(key)", "AES-128-GCM AES-128-GCM"},
		{"a size AES does not have", "AESGCM(os.urandom(20))", "AES-GCM CSPRNG"},
		{"hex text is not the key", "AESGCM(secrets.token_hex(16))", "AES-GCM CSPRNG"},
		{"f-string", "AESGCM(f'{x}0123456789abcde')", "AES-GCM"},

		// Hashes: an identifier or a name.
		{"hash constructor", "hmac.new(k, m, hashlib.sha256)", "HMAC-SHA-256"},
		{"hash name", "hmac.new(k, m, 'sha512')", "HMAC-SHA-512"},
		{"hash name in upper case", "hmac.new(k, m, 'SHA512')", "HMAC-SHA-512"},
		{"hash name in a constant", "DIGEST = 'sha1'\nhmac.new(k, m, DIGEST)", "HMAC-SHA-1"},
		{"hash keyword", "hmac.new(k, digestmod=hashlib.sha3_256, msg=m)", "HMAC-SHA-3-256"},
		{"hash not known", "hmac.new(k, m, digest)", "HMAC"},
		{"hash name not known", "hmac.new(k, m, 'whirlpool')", "HMAC"},
		{"hash missing", "hmac.new(k)", "HMAC"},
		{"new with a name", "hashlib.new('sha224')", "SHA-224"},
		{"new with a name keyword", "hashlib.new(name='blake2s')", "BLAKE2s"},
		{"new without a known name", "hashlib.new(algorithm)", "Hash"},
		{"class as the hash", "hashes.Hash(hashes.SHA3_256())", "SHA-3-256"},

		// Ciphers and modes.
		{"cipher and mode", "Cipher(algorithms.AES(os.urandom(32)), modes.CBC(iv))", "AES-256-CBC CSPRNG"},
		{"keywords", "Cipher(mode=modes.CTR(n), algorithm=algorithms.AES256(k))", "AES-256-CTR"},
		{"mode not known", "Cipher(algorithms.AES128(k), mode)", "AES-128"},
		{"cipher not known", "Cipher(algorithm, modes.GCM(iv))", "GCM"},
		{"neither known", "Cipher(algorithm, mode)", "Cipher"},
		{"mode alone", "m = modes.CBC(iv)", "CBC"},
		{"cipher alone", "a = algorithms.AES(key)", "AES"},
		{"block cipher of a MAC", "cmac.CMAC(algorithms.AES256(k))", "CMAC-AES-256"},
		{"a mode is not a block cipher", "cmac.CMAC(modes.CBC(iv))", "CMAC CBC"},

		// Curves, and the variant of a protocol.
		{"curve", "ec.generate_private_key(ec.SECP521R1())", "EC-P-521"},
		{"curve class without a call", "ec.generate_private_key(ec.SECP256R1)", "EC-P-256"},
		{"curve not known", "ec.generate_private_key(curve)", "EC"},
		{"protocol", "ssl.SSLContext(ssl.PROTOCOL_TLSv1_2)", "TLS 1.2"},
		{"protocol not known", "ssl.SSLContext(protocol)", "TLS"},

		// Arguments on several lines, with comments between them.
		{"several lines", "rsa.generate_private_key(\n    public_exponent=65537,  # the usual one\n    key_size=2048,\n)", "RSA-2048"},
		{"nested brackets", "hmac.new(keys[0], data[1:], hashlib.sha256)", "HMAC-SHA-256"},
		{"strings with commas and brackets", "hmac.new(b'a,b)', ')(,', 'sha256')", "HMAC-SHA-256"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.Join(names(scanPython(t, imports+c.src)), " "); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestPythonVariables covers what the reader takes for the value of a
// variable: the value of the one assignment in its scope.
func TestPythonVariables(t *testing.T) {
	const imports = "import os\nfrom cryptography.hazmat.primitives.asymmetric import rsa\nfrom cryptography.hazmat.primitives.ciphers.aead import AESGCM\n"
	for _, c := range []struct{ name, src, want string }{
		{"assigned once", "bits = 2048\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"assigned twice", "bits = 2048\nbits = 4096\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"assigned twice, after the use", "bits = 2048\nrsa.generate_private_key(65537, bits)\nbits = 4096", "RSA"},
		{"assigned in a branch too", "bits = 2048\nif weak:\n    bits = 1024\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"assigned after a colon", "bits = 2048\nif weak: bits = 1024\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"augmented", "bits = 2048\nbits *= 2\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"walrus", "bits = 2048\nif (bits := pick()):\n    pass\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"tuple assignment", "bits = 2048\nbits, other = 1024, 1\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"chained assignment", "bits = 2048\nother = bits = 1024\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"loop variable", "bits = 2048\nfor bits in sizes:\n    rsa.generate_private_key(65537, bits)", "RSA"},
		{"comprehension variable", "bits = 2048\n[rsa.generate_private_key(65537, bits) for bits in sizes]", "RSA"},
		{"with target", "bits = 2048\nwith open(f) as bits:\n    rsa.generate_private_key(65537, bits)", "RSA"},
		{"deleted", "bits = 2048\ndel bits\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"attribute of that name", "bits = 2048\nself.bits = 1024\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"keyword of that name", "bits = 2048\nf(bits=1024)\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"comparison", "bits = 2048\nif bits == 1024:\n    pass\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"through another variable", "base = 1024\nbits = base * 2\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"a variable that names itself", "bits = bits\nrsa.generate_private_key(65537, bits)", "RSA"},

		// Scopes.
		{"parameter", "def f(bits):\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"parameter with the name of a constant", "bits = 2048\ndef f(bits):\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"parameter with a default", "def f(bits=2048):\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"constant of the file, used in a function", "BITS = 2048\ndef f():\n    return rsa.generate_private_key(65537, BITS)", "RSA-2048"},
		{"same name in two functions", "def a():\n    bits = 2048\n    return rsa.generate_private_key(65537, bits)\ndef b():\n    bits = 4096\n    return rsa.generate_private_key(65537, bits)", "RSA-2048 RSA-4096"},
		{"local variable hides the constant", "bits = 2048\ndef f():\n    bits = 4096\n    return rsa.generate_private_key(65537, bits)", "RSA-4096"},
		{"local variable assigned twice hides the constant", "bits = 2048\ndef f(x):\n    bits = 4096\n    bits = x\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"variable of the enclosing function", "def f():\n    bits = 3072\n    def g():\n        return rsa.generate_private_key(65537, bits)\n    return g", "RSA-3072"},
		{"global", "bits = 2048\ndef weaken():\n    global bits\n    bits = 1024\ndef f():\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"nonlocal", "def f():\n    bits = 2048\n    def weaken():\n        nonlocal bits\n        bits = 1024\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"method", "class K:\n    def make(self):\n        bits = 2048\n        return rsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"after the function ends", "def f():\n    bits = 4096\nbits = 2048\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"function on one line", "bits = 2048\ndef f(bits): return rsa.generate_private_key(65537, bits)", "RSA"},
		{"async function", "async def f(bits):\n    return rsa.generate_private_key(65537, bits)", "RSA"},
		{"lambda parameter", "bits = 2048\nmake = lambda bits: rsa.generate_private_key(65537, bits)", "RSA"},
		{"key of another function", "def a():\n    key = os.urandom(16)\n    return key\ndef b(key):\n    return AESGCM(key)", "CSPRNG AES-GCM"},

		// A class: its names are not those of its methods.
		{"class attribute is not seen in a method", "bits = 2048\nclass K:\n    bits = 1024\n    def make(self):\n        return rsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"class attribute, used in the class", "class K:\n    bits = 3072\n    key = rsa.generate_private_key(65537, bits)", "RSA-3072"},
		{"class attribute assigned after the use", "bits = 2048\nclass K:\n    key = rsa.generate_private_key(65537, bits)\n    bits = 1024", "RSA"},
		{"class in a function", "def f():\n    bits = 2048\n    class K:\n        bits = 1024\n        def make(self):\n            return rsa.generate_private_key(65537, bits)\n    return K", "RSA-2048"},

		// Other statements that bind a name.
		{"imported after the assignment", "bits = 2048\nfrom settings import bits\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"imported under that name", "bits = 2048\nimport settings as bits\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"star import after the assignment", "bits = 2048\nfrom settings import *\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"star import before the assignment", "from settings import *\nbits = 2048\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"star import in a function", "bits = 2048\ndef f():\n    from settings import *\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"tuple in parentheses", "bits = 2048\n(bits, other) = pick()\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"list of targets", "bits = 2048\n[bits, other] = pick()\nrsa.generate_private_key(65537, bits)", "RSA"},
		{"with targets in parentheses", "bits = 2048\nwith open(f) as (bits, other):\n    rsa.generate_private_key(65537, bits)", "RSA"},
		{"case pattern", "bits = 2048\nmatch config:\n    case {'bits': bits}:\n        rsa.generate_private_key(65537, bits)", "RSA"},
		{"case pattern with a class", "bits = 2048\nmatch config:\n    case Config(size=bits):\n        rsa.generate_private_key(65537, bits)", "RSA"},
		{"a variable named case", "bits = 2048\ncase = pick()\ncase.check(bits)\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"annotated attribute", "bits = 2048\nself.bits: int = 1024\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"annotated variable", "bits: int = 2048\nrsa.generate_private_key(65537, bits)", "RSA-2048"},
		{"subscript of that name", "bits = 2048\nsizes[bits] = 1\nrsa.generate_private_key(65537, bits)", "RSA"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.Join(names(scanPython(t, imports+c.src)), " "); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestPythonFolded covers which identifiers are reported as part of the
// call they are an argument of.
// TestPythonNames checks where an imported name is a use and where it is a
// name of the program.
func TestPythonTargetShadows(t *testing.T) {
	for _, body := range []string{
		"for h in [Helper()]: h.md5(data)",
		"for _, h in pairs: h.md5(data)",
		"with manager() as h: h.md5(data)",
		"with manager() as (_, h): h.md5(data)",
		"h, other = pair; h.md5(data)",
		"(other, h) = pair; h.md5(data)",
		"[other, h] = pair; h.md5(data)",
	} {
		t.Run(body, func(t *testing.T) {
			fs := scanPython(t, "import hashlib as h\n"+body+"\nimport hashlib as h\nh.md5(data)")
			if len(fs) != 1 || fs[0].Symbol != "hashlib.md5" || fs[0].Line != 4 || fs[0].Column != 1 {
				t.Fatalf("%v", fs)
			}
		})
	}
}

func TestPythonImportOwnership(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"pass through", "from contextlib import nullcontext\nwith nullcontext(h) as h:\n    h.md5(data)\nh.sha256(data)", "MD5 SHA-256"},
		{"qualified", "import contextlib as ctx\nwith ctx.nullcontext(h) as h: h.md5(data)", "MD5"},
		{"different object", "from contextlib import nullcontext\nwith nullcontext(Local()) as h: h.md5(data)", ""},
		{"separate contexts", "with first(h) as x, second() as h: h.md5(data)", ""},
		{"tuple transfer", "h, saved = Local(), h\nh.md5(data)\nsaved.sha256(data)", "SHA-256"},
		{"swap restores on dedent", "import ssl as s\nif enabled:\n    h, s = s, h\n    h.SSLContext()\n    s.sha256()\nh.md5()\ns.SSLContext()", "TLS SHA-256 MD5 TLS"},
		{"swapped names no stale meaning", "import ssl as s\nh, s = s, h\nh.md5()\ns.SSLContext()", ""},
		{"second swap", "import ssl as s\nh, s = s, h\nh, s = s, h\nh.md5()\ns.SSLContext()", "MD5 TLS"},
		{"single alias loop", "import ssl as s\nfor h in [s,]: h.SSLContext()\nh.SSLContext()\nh.md5()", "TLS TLS"},
		{"loop uses replacement", "import hashlib as backup\nbackup = Local()\nfor h in [backup]: h.md5()\nh.sha256()", ""},
		{"copy lifetime", "saved.md5(data)\nh, saved = Local(), h\nsaved.sha256(data)\nsaved = Local()\nsaved.md5(data)", "SHA-256"},
		{"copy in branch", "if ok:\n    h, saved = Local(), h\n    saved.sha256(data)\nelse:\n    saved.md5(data)\nh.sha1(data)", "SHA-256 SHA-1"},
		{"tuple RHS uses original", "h, saved = h.sha256(data), h\nsaved.md5(data)", "SHA-256 MD5"},
		{"starred may keep original", "h, *other = unpack(h)\nh.sha256(data)", "SHA-256"},
		{"tuple reverse", "(saved, h) = (h, Local(x,y))\nh.md5(data)\nsaved.sha1(data)", "SHA-1"},
		{"list transfer", "[h, saved] = [Local(), h]\nh.md5(data)", ""},
		{"keep position", "h, other = h, Local()\nh.md5(data)", "MD5"},
		{"literal loop", "for h in [Local()]: pass\nh.md5(data)", ""},
		{"iterable uses import", "for h in [h.sha256(data)]: pass\nh.md5(data)", "SHA-256"},
		{"empty list", "for h in []: pass\nh.sha256(data)", "SHA-256"},
		{"possibly empty", "for h in items: pass\nh.sha256(data)", "SHA-256"},
		{"comprehension may be empty", "for h in [Local() for x in xs]: pass\nh.sha256(data)", "SHA-256"},
		{"reimport", "for h in [Local()]: pass\nimport hashlib as h\nh.md5(data)", "MD5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := scanPython(t, "import hashlib as h\n"+tc.body)
			if got := strings.Join(names(fs), " "); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPythonContextCoverage(t *testing.T) {
	s := newScanner(t)
	fs, issues := s.InspectSource("app.py", []byte("import hashlib as h\nwith wrap(h) as h: h.md5(data)"))
	if len(issues) != 1 || issues[0].Code != "CRYPTOGRAPHY_AMBIGUOUS_SYMBOL" || issues[0].Line != 2 || len(fs) != 1 || fs[0].Name != "MD5" {
		t.Fatalf("%v %v", fs, issues)
	}
	fs, issues = s.InspectSource("app.py", []byte("from Crypto.Cipher import AES\nfrom contextlib import nullcontext as keep\nwith keep(AES) as AES: AES.new(key, AES.MODE_GCM)"))
	if got := codes(issues); len(fs) != 0 || got != "CRYPTOGRAPHY_UNSUPPORTED_LIBRARY:1 CRYPTOGRAPHY_UNSUPPORTED_CALL:3" {
		t.Fatalf("%v %s", fs, got)
	}
}

func TestPythonHashPurpose(t *testing.T) {
	fs := scanPython(t, "from hashlib import md5 as digest\ndigest(data, usedforsecurity=False)\ndigest(data, usedforsecurity=(True))\ndigest(data)\ndigest(data, usedforsecurity=setting)\ndigest(data, usedforsecurity='False')")
	if len(fs) != 5 {
		t.Fatal(fs)
	}
	for i, f := range fs {
		if f.Name != "MD5" || f.Status != "insecure" || len(f.Notices) == 0 || f.Line != i+2 {
			t.Fatal(f)
		}
		if i < 2 {
			if f.UsedForSecurity == nil || *f.UsedForSecurity != (i == 1) {
				t.Fatalf("literal on line %d", f.Line)
			}
		} else if f.UsedForSecurity != nil {
			t.Fatalf("invented purpose on line %d", f.Line)
		}
	}
}

// codes lists the issues of a file as "CODE:line", in their order.
func codes(issues []SourceIssue) string {
	var out []string
	for _, i := range issues {
		out = append(out, i.Code+":"+strconv.Itoa(i.Line))
	}
	return strings.Join(out, " ")
}

func TestPythonUnsupportedAES(t *testing.T) {
	s := newScanner(t)
	const library, call = "CRYPTOGRAPHY_UNSUPPORTED_LIBRARY:1", " CRYPTOGRAPHY_UNSUPPORTED_CALL:2"
	for _, tc := range []struct{ src, want string }{
		{"from Crypto.Cipher import AES\nAES.new(key, AES.MODE_GCM)", library + call},
		{"import Cryptodome.Cipher.AES as a\na.new(k, mode)", library + call},
		{"from Crypto.Cipher.AES import new as build\nbuild(k, mode)", library + call},
		{"import Crypto.Cipher.AES\nCrypto.Cipher.AES.new(k, mode)", library + call},
		{"from local import AES\nAES.new(k, mode)", ""},
		{"from Crypto.Cipher import AES\nAES=Helper()\nAES.new(k, mode)", library},
		{"from Crypto.Cipher import AES\nf=AES.new", library},
	} {
		fs, issues := s.InspectSource("app.py", []byte(tc.src))
		if got := codes(issues); len(fs) != 0 || got != tc.want {
			t.Errorf("%s: %v %q, want %q", tc.src, fs, got, tc.want)
		}
	}
}

// TestPythonUnreadLibraries checks that a strict scan names each library
// for cryptography that the catalogue does not cover, once for a file, at
// its first import.
func TestPythonUnreadLibraries(t *testing.T) {
	s := newScanner(t)
	for _, tc := range []struct{ src, want string }{
		{"import jwt", "jwt (PyJWT):1"},
		{"import os, nacl.signing as signing", "nacl (PyNaCl):1"},
		{"from jose import *", "jose (python-jose):1"},
		{"def f():\n    from nacl.public import Box, PrivateKey\nimport nacl\nimport jwt", "nacl (PyNaCl):2 jwt (PyJWT):4"},
		{"try:\n    import Crypto\nexcept ImportError:\n    import Cryptodome", "Crypto (PyCryptodome or PyCrypto):2 Cryptodome (PyCryptodomex):4"},
		// A module of the project itself, a name that only starts like a
		// library, and an attribute.
		{"from . import jwt\nfrom .jwt import decode\nfrom app.jwt import encode", ""},
		{"import jwt_tools, requests\nself.jwt.decode(token)", ""},
		{"import hashlib, cryptography.hazmat.primitives.hashes", ""},
	} {
		_, issues := s.InspectSource("app.py", []byte(tc.src))
		var got []string
		for _, i := range issues {
			library, ok := strings.CutSuffix(i.Detail, " is outside the Python catalogue")
			if i.Code != "CRYPTOGRAPHY_UNSUPPORTED_LIBRARY" || !ok {
				t.Errorf("%s: %v", tc.src, i)
			}
			got = append(got, library+":"+strconv.Itoa(i.Line))
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s: %q, want %q", tc.src, got, tc.want)
		}
	}
	// The default scan reports findings only.
	if fs, err := s.ScanSource("app.py", []byte("import jwt, hashlib\nhashlib.md5()")); err != nil || len(fs) != 1 {
		t.Errorf("default scan: %v %v", fs, err)
	}
}

func TestPythonNames(t *testing.T) {
	const imports = "import hashlib\nimport ssl\nfrom hashlib import md5, sha256\n"
	for _, c := range []struct{ name, src, want string }{
		// A token that binds the name is no use.
		{"assigned", "md5 = None", ""},
		{"assigned in a branch", "try:\n    from ssl import SSLContext\nexcept ImportError:\n    SSLContext = None", ""},
		{"assigned in a branch, and used", "try:\n    from ssl import SSLContext\nexcept ImportError:\n    SSLContext = None\ncontext = SSLContext()", "TLS"},
		{"assigned after a colon", "if legacy: md5 = None", ""},
		{"chained assignment", "first = md5 = None", ""},
		{"tuple assignment", "md5, other = None, None", ""},
		{"annotated", "md5: object = None", ""},
		{"augmented", "md5 += 1", ""},
		{"keyword of an argument", "configure(md5=False, sha256=True)", ""},
		{"loop iterable", "for hashlib in [hashlib.sha256()]: hashlib.md5()", "SHA-256"},
		{"loop may be empty", "for hashlib in items:\n    hashlib.md5()\nhashlib.sha1()", "SHA-1"},
		{"loop passes module", "for hashlib in [hashlib]: hashlib.md5()", "MD5"},
		{"with alias in later context", "with obj() as hashlib, hashlib.md5(): pass", ""},
		{"tuple keeps module", "hashlib, other = hashlib, x\nhashlib.md5()", "MD5"},
		{"tuple RHS", "other, hashlib = hashlib.sha256(), obj\nhashlib.md5()", "SHA-256"},
		{"subscript target", "items[hashlib.md5()] = 1\nhashlib.sha256()", "MD5 SHA-256"},
		{"nested type", "def f(c: list[ssl.SSLContext] = ssl.SSLContext()): pass", "TLS"},
		{"context factory", "factory = ssl.SSLContext", "TLS"},
		{"actual context", "ctx: ssl.SSLContext = ssl.SSLContext()", "TLS"},
		{"keyword after a use", "configure(md5(b''), md5=False)", "MD5"},
		{"loop variable", "for md5 in items:\n    pass", ""},
		{"comprehension variable", "[1 for md5 in items]", ""},
		{"function of that name", "def md5(data):\n    return data", ""},
		{"class of that name", "class md5:\n    pass", ""},
		{"with target", "with open(f) as md5:\n    pass", ""},
		{"deleted", "del md5", ""},
		{"declared global", "def f():\n    global md5", ""},
		{"attribute of the module assigned", "ssl.SSLContext = Patched", ""},
		{"attribute of the module assigned after a colon", "if patch: ssl.SSLContext = Patched", ""},
		{"attribute of the module assigned from another", "ssl.SSLContext = hashlib.sha1", "SHA-1"},

		// The value of an assignment is a use.
		{"value", "digest = md5", "MD5"},
		{"value of the same name", "md5 = md5", "MD5"},
		{"default of a parameter", "def f(digest=md5):\n    pass", "MD5"},
		{"value of a keyword", "configure(digest=md5)", "MD5"},
		{"comparison", "if digest == md5:\n    pass", "MD5"},
		{"subscript", "table[md5] = 1", "MD5"},
		{"annotation", "context: ssl.SSLContext = make()", ""},
		{"annotation by an imported name", "from ssl import SSLContext\ncontext: SSLContext = make()", ""},
		{"annotation of an attribute", "from ssl import SSLContext\nself.context: SSLContext = context", ""},
		{"annotation after a colon", "from ssl import SSLContext\nif tls: context: SSLContext = make()", ""},
		{"annotation, and the target of that name", "from ssl import SSLContext\nSSLContext: SSLContext = None", ""},

		// A function with a variable of that name does not use the import.
		{"parameter", "def f(md5):\n    return md5(b'')", ""},
		{"parameter, and a use outside", "def f(md5):\n    return md5(b'')\nmd5(b'')", "MD5"},
		{"parameter of a method", "class K:\n    def f(self, sha256):\n        return sha256(b'')", ""},
		{"parameter with a default", "def f(md5=None):\n    return md5(b'')", ""},
		{"keyword-only parameter", "def f(*, md5):\n    return md5(b'')", ""},
		{"local variable", "def f():\n    md5 = pick()\n    return md5(b'')", ""},
		{"local variable, used before", "def f():\n    md5(b'')\n    md5 = pick()", ""},
		{"loop variable of a function", "def f():\n    for md5 in items:\n        md5(b'')", ""},
		{"function inside that function", "def f(md5):\n    def g():\n        return md5(b'')\n    return g", ""},
		{"module name as a parameter", "def f(hashlib):\n    return hashlib.md5(b'')", ""},
		{"another function", "def f(md5):\n    pass\ndef g():\n    return md5(b'')", "MD5"},
		{"parameter of another name", "def f(data):\n    return md5(data)", "MD5"},
		{"imported in the function", "def f():\n    try:\n        from hashlib import sha1\n    except ImportError:\n        sha1 = None\n    return sha1(b'')", "SHA-1"},
		{"declared global and assigned", "def f():\n    global md5\n    md5 = md5 or pick()\n    return md5(b'')", "MD5 MD5"},

		// A class and the file bind a name from the assignment on, so a
		// use can be the import.
		{"class attribute of that name", "class K:\n    sha256 = staticmethod(sha256)\n    def f(self):\n        return sha256(b'')", "SHA-256 SHA-256"},
		{"assigned in the file, and used", "md5 = wrap(md5)\nmd5(b'')", "MD5 MD5"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.Join(names(scanPython(t, imports+c.src)), " "); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPythonFolded(t *testing.T) {
	const imports = "import hashlib, hmac\nfrom cryptography.hazmat.primitives import hashes\nfrom cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes\n"
	for _, c := range []struct{ name, src, want string }{
		{"written in the call", "hmac.new(k, m, hashlib.sha256)", "HMAC-SHA-256"},
		{"in a variable used once", "h = hashlib.sha256\nhmac.new(k, m, h)", "HMAC-SHA-256"},
		{"in a variable used twice as an argument", "h = hashlib.sha256\nhmac.new(k, m, h)\nhmac.new(k2, m, h)", "HMAC-SHA-256 HMAC-SHA-256"},
		{"in a variable also used otherwise", "h = hashlib.sha256\nhmac.new(k, m, h)\nh(data)", "SHA-256 HMAC-SHA-256"},
		{"in a variable that is returned", "def f():\n    h = hashlib.sha256\n    hmac.new(k, m, h)\n    return h", "SHA-256 HMAC-SHA-256"},
		{"through two variables", "a = hashlib.sha256\nb = a\nhmac.new(k, m, b)", "HMAC-SHA-256"},
		{"cipher and mode in variables", "a = algorithms.AES256(k)\nm = modes.GCM(iv)\nCipher(a, m)", "AES-256-GCM"},
		{"used on its own too", "hashlib.sha256(data)\nhmac.new(k, m, hashlib.sha256)", "SHA-256 HMAC-SHA-256"},
		{"not the argument the call reads", "hmac.new(hashlib.sha256(k).digest(), m, 'sha1')", "HMAC-SHA-1 SHA-256"},
		{"argument of a call the catalogue does not know", "sign(m, hashes.SHA256())", "SHA-256"},
		{"use before the assignment line", "def f():\n    return hmac.new(k, m, h)\nh = hashlib.sha256", "HMAC-SHA-256"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.Join(names(scanPython(t, imports+c.src)), " "); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestPythonNotices checks that the weakness of an argument reaches the
// result where the catalogue says so, and nowhere else.
func TestPythonNotices(t *testing.T) {
	const imports = "import hashlib, hmac, ssl\nfrom cryptography.hazmat.primitives import hashes\nfrom cryptography.hazmat.primitives.asymmetric import ec\nfrom cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes\nfrom cryptography.hazmat.decrepit.ciphers.algorithms import TripleDES, CAST5\n"
	for _, c := range []struct{ name, src, wantName, wantStatus string }{
		{"mode of a weak cipher", "Cipher(TripleDES(k), modes.CBC(iv))", "3DES-CBC", "deprecated"},
		{"weak mode of a good cipher", "Cipher(algorithms.AES256(k), modes.ECB())", "AES-256-ECB", "insecure"},
		{"good mode of a good cipher", "Cipher(algorithms.AES256(k), modes.GCM(iv))", "AES-256-GCM", ""},
		{"notice of the module", "Cipher(CAST5(k), modes.CBC(iv))", "CAST5-CBC", "deprecated"},
		{"signature with a weak hash", "ec.ECDSA(hashes.SHA1())", "ECDSA-SHA-1", "insecure"},
		{"signature with a good hash", "ec.ECDSA(hashes.SHA256())", "ECDSA-SHA-256", ""},
		{"key on a discouraged curve", "ec.generate_private_key(ec.BrainpoolP384R1())", "EC-brainpoolP384r1", "deprecated"},
		{"key on a small curve", "ec.generate_private_key(ec.SECP192R1())", "EC-P-192", "deprecated"},
		{"HMAC does not inherit", "hmac.new(k, m, hashlib.md5)", "HMAC-MD5", ""},
		{"hash by name", "hashlib.new('md5')", "MD5", "insecure"},
		{"protocol of a context", "ssl.SSLContext(ssl.PROTOCOL_SSLv3)", "SSL 3.0", "insecure"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fs := scanPython(t, imports+c.src)
			if len(fs) != 1 || fs[0].Name != c.wantName || fs[0].Status != c.wantStatus {
				t.Fatalf("got %v, want one finding %s with status %q", names(fs), c.wantName, c.wantStatus)
			}
			for _, n := range fs[0].Notices {
				if n.Text == "" || n.Source == "" || Severity(n.Status) == 0 {
					t.Errorf("notice %+v", n)
				}
			}
		})
	}
}

func TestPythonPositions(t *testing.T) {
	src := "import hashlib\n\n\ndef f(data):\n    return (hashlib.sha256(data),\n            hashlib.\\\n            md5(data))\n"
	fs := scanPython(t, src)
	if len(fs) != 2 {
		t.Fatalf("got %d findings, want 2", len(fs))
	}
	for i, want := range []string{"5:13 hashlib.sha256", "6:13 hashlib.md5"} {
		if got := fmt.Sprintf("%d:%d %s", fs[i].Line, fs[i].Column, fs[i].Symbol); got != want {
			t.Errorf("finding %d at %s, want %s", i, got, want)
		}
	}
}

// TestPythonOddSource scans text that is not good Python. The reader must
// not fail and must not take long; what it reports matters less.
func TestPythonOddSource(t *testing.T) {
	deep := strings.Repeat("(", 5000) + "hashlib.md5" + strings.Repeat(")", 5000)
	chain := "import hashlib\nx0 = hashlib.md5\n"
	for i := 1; i < 3000; i++ {
		chain += fmt.Sprintf("x%d = x%d\n", i, i-1)
	}
	for _, c := range []struct{ name, src, want string }{
		{"empty", "", ""},
		{"only a comment", "# nothing", ""},
		{"byte order mark", "\ufeffimport hashlib\nhashlib.md5()", "MD5"},
		{"carriage returns", "import hashlib\r\nhashlib.md5()\r\nhashlib.sha1()\r\n", "MD5 SHA-1"},
		{"old Mac line ends", "import hashlib\rhashlib.md5()\r", "MD5"},
		{"tabs", "import hashlib\ndef f():\n\treturn hashlib.md5()", "MD5"},
		{"form feed", "import hashlib\n\x0chashlib.md5()", "MD5"},
		{"no line end", "import hashlib\nhashlib.md5()", "MD5"},
		{"string not closed", "import hashlib\nx = 'abc\nhashlib.md5()", "MD5"},
		{"docstring not closed", "import hashlib\n'''\nhashlib.md5()", ""},
		{"bracket not closed", "import hashlib\nx = (1, 2\nhashlib.md5(", "MD5"},
		{"bracket closed twice", "import hashlib\nhashlib.md5())))\nhashlib.sha1()", "MD5 SHA-1"},
		{"mixed brackets", "import hashlib\nhashlib.md5(]\nhashlib.sha1({)}", "MD5 SHA-1"},
		{"import cut short", "import\nfrom\nfrom x import\nimport hashlib as\nimport hashlib\nhashlib.md5()", "MD5"},
		{"dots", "import hashlib\nhashlib..md5\nhashlib.\n.md5", ""},
		{"null bytes", "import hashlib\nhashlib.md5()\x00\x00hashlib.sha1()", "MD5 SHA-1"},
		{"not UTF-8", "import hashlib\nx = '\xff\xfe'\nhashlib.md5()", "MD5"},
		{"deep brackets", "import hashlib\n" + deep, "MD5"},
		{"long chain of variables", chain + "import hmac\nhmac.new(k, m, x2999)", "MD5 HMAC"},
		{"assignment in a cycle", "import hmac\na = b\nb = a\nhmac.new(k, m, a)", "HMAC"},
		{"keyword without a value", "import hmac\nhmac.new(k, m, digestmod=)", "HMAC"},
		{"Python 2 print", "import hashlib\nprint hashlib.md5('x').hexdigest()", "MD5"},
		{"type hints", "import ssl\ndef f(c: ssl.SSLContext) -> ssl.SSLContext: ...", ""},
		{"match statement", "import hashlib\nmatch name:\n    case 'a':\n        hashlib.md5()", "MD5"},
		{"decorator", "import hashlib\n@cache\ndef f():\n    return hashlib.md5()", "MD5"},
		{"multiple formatted fields", "import hashlib\nx = f\"{d['a']} {hashlib.md5()}\"", "MD5"},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			got := strings.Join(names(scanPython(t, c.src)), " ")
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
	// A large file: the time must grow with the size, not faster.
	var b strings.Builder
	b.WriteString("import hashlib, hmac\n")
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&b, "def f%d(k, m):\n    h = hashlib.sha256\n    return hmac.new(k, m, h)\n", i)
	}
	start := time.Now()
	fs, err := newScanner(t).ScanSource("big.py", []byte(b.String()))
	if err != nil || len(fs) != 20000 {
		t.Fatalf("large file: %d findings, error %v; want 20000 findings", len(fs), err)
	}
	t.Logf("large file: %d bytes, %d findings in %v", b.Len(), len(fs), time.Since(start))
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("large file took %v", d)
	}
}

func TestScopedImports(t *testing.T) {
	a := "def f():\n    from hashlib import sha256 as digest\n    return digest(b'abc')\n"
	b := "def g():\n    from hashlib import md5 as digest\n    return digest(b'abc')\n"
	for _, tc := range []struct {
		src string
		md5 int
	}{{a + b, 1}, {b + a, 0}} {
		fs := scanPython(t, tc.src)
		if len(fs) != 2 || fs[0].Line != 3 || fs[1].Line != 6 || fs[tc.md5].Symbol != "hashlib.md5" || fs[tc.md5].Status != "insecure" || fs[1-tc.md5].Symbol != "hashlib.sha256" || fs[1-tc.md5].Status != "" {
			t.Errorf("incorrect import resolution: %+v", fs)
		}
	}
	for _, src := range []string{
		"import hashlib as h\ndef f():\n    import other as h\n    h.md5()\nh.sha256()",
		"import hashlib\n[hashlib.md5() for hashlib in custom]\nhashlib.sha256()",
		"import hashlib\n[x for hashlib in [hashlib.sha256()] if hashlib.md5()]",
	} {
		if got := strings.Join(names(scanPython(t, src)), " "); got != "SHA-256" {
			t.Errorf("got %s for %s", got, src)
		}
	}
}

func TestInspectPartialPython(t *testing.T) {
	for _, tc := range []struct{ src, issue string }{
		{"import hashlib\nhashlib.md5(", "SOURCE_PARSE_ERROR"},
		// A format is text, not code.
		{"import hashlib\nx=f\"{value:hashlib.md5()}\"", ""},
		// A field that spans lines is not read.
		{"import hashlib\nx=f\"\"\"{\nhashlib.md5()\n}\"\"\"", "SOURCE_UNSUPPORTED_EXPRESSION"},
		{"import hashlib\nx=f\"{{hashlib.md5()}}\"", ""},
		{"import hashlib as h\nimport other as h\nh.md5()", "CRYPTOGRAPHY_AMBIGUOUS_SYMBOL"},
	} {
		fs, issues := newScanner(t).InspectSource("x.py", []byte(tc.src))
		if len(fs) != 0 || tc.issue == "" && len(issues) > 0 || tc.issue != "" && (len(issues) != 1 || issues[0].Code != tc.issue) {
			t.Errorf("%q: %+v %+v", tc.src, fs, issues)
		}
	}
}

func TestFormattedPythonEvidence(t *testing.T) {
	const src = `def f():
    import hashlib as h
    return f"{{h.md5()}} {h.md5(b'abc').hexdigest()} {h.sha256()}"
`
	fs, issues := newScanner(t).InspectSource("mixed.py", []byte(src))
	if len(issues) != 0 || len(fs) != 2 {
		t.Fatalf("findings=%+v issues=%+v", fs, issues)
	}
	line := strings.Split(src, "\n")[2]
	for i, want := range []struct{ expr, symbol, status string }{{"h.md5(b", "hashlib.md5", "insecure"}, {"h.sha256", "hashlib.sha256", ""}} {
		f := fs[i]
		if f.Line != 3 || f.Column != strings.Index(line, want.expr)+1 || f.Symbol != want.symbol || f.Status != want.status {
			t.Errorf("unexpected occurrence: %+v", f)
		}
	}
}

// TestImportAlternatives checks the imports that give one name two
// meanings in one scope: the branches of a try or an if statement are
// alternatives, and an import replaces the earlier ones of its block.
func TestImportAlternatives(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"fallback to a module outside the catalogue",
			"try:\n    from hashlib import md5\nexcept ImportError:\n    from md5 import md5\nmd5(b'x')", "MD5"},
		{"fallback from a module outside the catalogue",
			"try:\n    from md5 import md5\nexcept ImportError:\n    from hashlib import md5\nmd5(b'x')", "MD5"},
		{"two catalogued modules",
			"try:\n    from cryptography.hazmat.decrepit.ciphers.algorithms import ARC4\nexcept ImportError:\n" +
				"    from cryptography.hazmat.primitives.ciphers.algorithms import ARC4\nARC4(key)", "RC4"},
		{"branches of an if statement",
			"if legacy:\n    from hashlib import md5 as digest\nelse:\n    from other import digest\ndigest(b'x')", "MD5"},
		{"body on the line of try", "try: import hashlib\nexcept ImportError: hashlib = None\nhashlib.md5()", "MD5"},
		{"body on the line of if", "import sys\nif sys.version_info > (3,): from hashlib import md5\nmd5(b'x')", "MD5"},
		{"body on the line of def", "def f(): import hashlib; return hashlib.md5()\ndef g(): return hashlib.sha1()", "MD5"},
		{"import after a semicolon in the body of try",
			"try: ok = True; import hashlib as h\nexcept ImportError: ok = False; h = None\nh.md5()", "MD5"},
		{"assignment after a semicolon in the body of if", "import hashlib as h\nif legacy: pass; h = None\nh.md5()", "MD5"},
		{"import after a semicolon in the body of if", "import hashlib as h\nif legacy: pass; import oldlib as h\nh.md5()", "MD5"},
		{"assignment after a semicolon in the block", "import hashlib as h\nx = 1; h = None\nh.md5()", ""},
		{"relative import hides outer module", "import hashlib\ndef f():\n    from . import hashlib\n    return hashlib.md5()\nhashlib.sha256()", "SHA-256"},
		{"relative alias hides outer function", "from hashlib import md5\ndef f():\n    from ...local import (digest as md5,)\n    return md5()", ""},
		{"assignment after use", "def f():\n    import hashlib as h\n    h = h.sha256()\n    return h.md5()", "SHA-256"},
		{"reimport after assignment", "import hashlib as h\nh: object = other\nh.md5()\nimport hashlib as h\nh.sha256()", "SHA-256"},
		{"conditional assignment", "import hashlib as h\nif custom:\n    h = other\nh.md5()", "MD5"},
		{"local method in branch", "import hashlib as h\nclass Local:\n    def md5(self): return 'local'\nif True:\n    h = Local()\n    h.md5()", ""},
		{"nested branch and sibling", "import hashlib as h\nif custom:\n    h = other\n    if debug:\n        h.md5()\nelse:\n    h.sha256()\nh.sha1()", "SHA-256 SHA-1"},
		{"inline assignment and use", "import hashlib as h\nif custom: h = other; h.md5()\nh.sha256()", "SHA-256"},
		{"conditional RHS and reimport", "import hashlib as h\nif custom:\n    h = h.sha256()\n    h.md5()\n    import hashlib as h\n    h.sha1()", "SHA-256 SHA-1"},
		{"identity assignment", "import hashlib as h\nh = h\nh.md5()", "MD5"},
		{"wrapper keeps the import", "import hashlib as h\nh = wrap(h)\nh.md5()", "MD5"},
		{"keyword label is no read", "import hashlib as h\nh = Local(h=1)\nh.md5()", ""},
		{"keyword value is a read", "import hashlib as h\nh = wrap(h=h)\nh.md5()", "MD5"},
		{"comparison is a read", "import hashlib as h\nh = h == other or h\nh.md5()", "MD5"},
		{"replaced in its block", "import hashlib as h\nimport other as h\nh.md5()", ""},
		{"use between two imports", "from hashlib import md5 as h\nh()\nfrom hashlib import sha256 as h\nh()", "MD5 SHA-256"},
		{"function that runs later", "def f():\n    return h()\nfrom hashlib import md5 as h\nfrom hashlib import sha256 as h", "SHA-256"},
		{"global", "def setup():\n    global hashlib\n    import hashlib\ndef use():\n    return hashlib.md5()", "MD5"},
	} {
		if got := strings.Join(names(scanPython(t, tc.src)), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	// With issues: a name with two meanings is one issue, with its line,
	// when a meaning is in the catalogue.
	for _, tc := range []struct {
		src  string
		line int
	}{
		{"try:\n    from hashlib import md5\nexcept ImportError:\n    from md5 import md5\nmd5(b'x')", 4},
		{"try:\n    import simplejson as json\nexcept ImportError:\n    import json\nimport hashlib\nhashlib.md5()", 0},
	} {
		fs, issues := newScanner(t).InspectSource("x.py", []byte(tc.src))
		if len(fs) != 1 || fs[0].Name != "MD5" {
			t.Errorf("%q: findings %+v, want MD5", tc.src, fs)
		}
		if tc.line == 0 && len(issues) != 0 || tc.line != 0 && (len(issues) != 1 || issues[0].Code != "CRYPTOGRAPHY_AMBIGUOUS_SYMBOL" ||
			issues[0].Line != tc.line || !strings.Contains(issues[0].Detail, `"md5"`)) {
			t.Errorf("%q: issues %+v, want line %d", tc.src, issues, tc.line)
		}
	}
}

// TestPythonHiddenNames checks the names that a lambda, a case pattern and
// a loop bind: they are not what the file imported under the same name.
func TestPythonHiddenNames(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"lambda parameter", "from hashlib import sha1\nkey = lambda sha1: sha1.date", ""},
		{"after a lambda", "from hashlib import sha1\nkey = sorted(xs, key=lambda sha1: sha1.date), sha1()", "SHA-1"},
		{"lambda default", "from hashlib import sha1\nf = lambda h=sha1: h()", "SHA-1"},
		{"case capture", "from hashlib import md5\ndef pick(m):\n    match m:\n        case {'sum': md5}:\n            return md5", ""},
		{"case value", "import hashlib\nmatch m:\n    case hashlib.md5:\n        pass", "MD5"},
		{"case guard", "import hashlib\nmatch m:\n    case x if x == hashlib.md5(b'').digest():\n        pass", "MD5"},
		{"tuple target of a comprehension", "import hashlib\nx = [hashlib.md5() for (i, hashlib) in enumerate(c)]", ""},
		{"tuple target of a loop", "import hashlib\ndef f(pairs):\n    for (i, hashlib) in pairs:\n        hashlib.md5()", ""},
		{"subscript in a target", "import hashlib\nfor x[hashlib.md5(b'').digest()] in ys:\n    pass", "MD5"},
	} {
		if got := strings.Join(names(scanPython(t, tc.src)), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestPythonChoices checks that an argument which chooses between two
// algorithms names neither of them in the result of the call.
func TestPythonChoices(t *testing.T) {
	const pyca = "from cryptography.hazmat.primitives import hashes\nfrom cryptography.hazmat.primitives.asymmetric import ec\n" +
		"from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes\n"
	for _, tc := range []struct{ name, src, want string }{
		{"conditional argument", "import hmac, hashlib\nhmac.new(k, m, hashlib.sha256 if x else hashlib.md5)", "HMAC SHA-256 MD5"},
		{"conditional in a variable", pyca + "algorithm = hashes.SHA256() if strong else hashes.SHA1()\nkey.sign(data, ec.ECDSA(algorithm))", "SHA-256 SHA-1 ECDSA"},
		{"conditional mode", pyca + "mode = modes.GCM(iv) if aead else modes.ECB()\nCipher(algorithms.AES(key), mode)", "GCM ECB AES"},
		{"or", "import hmac, hashlib\nhmac.new(k, m, digestmod or hashlib.sha256)", "HMAC SHA-256"},
		{"choice of a name", "import hmac, hashlib\nhmac.new(k, m, hashlib.new('sha256' if x else 'md5'))", "HMAC-Hash"},
		{"no choice", "import hmac, hashlib\nhmac.new(k, m, hashlib.sha256)", "HMAC-SHA-256"},
	} {
		if got := strings.Join(names(scanPython(t, tc.src)), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestFormattedFields checks the replacement fields of formatted strings:
// the expression of a field is code, its conversion and its format are
// not, and a doubled brace is text.
func TestFormattedFields(t *testing.T) {
	for _, tc := range []struct{ src, want, issue string }{
		{`x = f"{n:>5} {hashlib.md5(d).hexdigest()}"`, "MD5", ""},
		{`print(f"{total:.2f} {total!r} {when:%Y-%m-%d %H:%M}")`, "", ""},
		{`x = f"{a != b} {hashlib.md5(d).hexdigest()!r:>{width}}"`, "MD5", ""},
		{`x = f"{hashlib.md5(d).hexdigest() = !s:>40}"`, "MD5", ""},
		{`x = f"{x:{'>'}{hashlib.md5(d).digest_size}}"`, "MD5", ""},
		{`x = f'{f"{hashlib.md5(d).hexdigest()}"}'`, "MD5", ""},
		{`x = f"{d["key"]} {hashlib.md5(d).hexdigest()}"`, "MD5", ""},
		{`x = f"{'}'}{hashlib.md5(d).hexdigest()}"`, "MD5", ""},
		{`x = f"{value:hashlib.md5()}"`, "", ""},
		// A backslash does not escape a brace.
		{`x = rf"\{{hashlib.md5(d).hexdigest()}}"`, "", ""},
		{`x = f"\{{hashlib.md5(d).hexdigest()}}"`, "", ""},
		{`x = f"\{hashlib.md5(d).hexdigest()}"`, "MD5", ""},
		{"x = rf'\\{{([^}}]+)\\}}'\nh = hashlib.md5(b'x')", "MD5", ""},
		// Not read: more fields inside fields than maxFieldLevel (the
		// innermost ones are still found), and a field on more than one
		// line.
		{`x = f"{a:{b:{c:{d:{e:{hashlib.md5()}}}}}}"`, "MD5", "SOURCE_UNSUPPORTED_EXPRESSION"},
		{"x = f\"\"\"{\nhashlib.md5()\n}\"\"\"", "", "SOURCE_UNSUPPORTED_EXPRESSION"},
	} {
		fs, issues := newScanner(t).InspectSource("x.py", []byte("import hashlib\n"+tc.src))
		got := strings.Join(names(fs), " ")
		if got != tc.want || tc.issue == "" && len(issues) != 0 || tc.issue != "" && (len(issues) != 1 || issues[0].Code != tc.issue) {
			t.Errorf("%s: got %q and %+v, want %q and %q", tc.src, got, issues, tc.want, tc.issue)
		}
	}
	// The position is that of the call in the file.
	fs := scanPython(t, "import hashlib\nx = f\"{n:>5} {hashlib.md5(d).hexdigest()!r}\"")
	if len(fs) != 1 || fs[0].Line != 2 || fs[0].Column != 15 {
		t.Errorf("position: %+v, want 2:15", fs)
	}
}

// TestPythonHostileSource checks that the time grows with the size of the
// file, not faster, for input made up to be slow, and that calls nested
// very deep do not exhaust the stack.
func TestPythonHostileSource(t *testing.T) {
	const n = 40000
	clauses := "[x " + strings.Repeat("for a in b ", n) + "]"
	for _, tc := range []struct{ name, src, want string }{
		{"fields that are none", strings.Repeat(`f"{" `, n) + "\nhashlib.md5()", "MD5"},
		{"nested calls", "x = " + strings.Repeat("hashlib.new(", 5*n) + strings.Repeat(")", 5*n), "hashlib.new"},
		{"del", strings.Repeat("del ", n), ""},
		{"global", strings.Repeat("global ", n), ""},
		{"lambda", strings.Repeat("lambda ", n), ""},
		{"clauses of a comprehension", clauses, ""},
		{"imports of one name", strings.Repeat("import a as h; import hashlib as h; ", n/4) + strings.Repeat("h.md5(); ", n), "MD5"},
		{"string continued over a carriage return", "HELP = \"Do not call \\\r\nhashlib.md5(data) in new code.\"\r\n", ""},
	} {
		start := time.Now()
		fs, err := newScanner(t).ScanSource("x.py", []byte("import hashlib\n"+tc.src))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := ""
		if len(fs) > 0 {
			got = fs[0].Name
			if tc.want == "hashlib.new" {
				got = fs[0].Symbol
			}
		}
		if got != tc.want {
			t.Errorf("%s: got %q (%d findings), want %q", tc.name, got, len(fs), tc.want)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s took %v", tc.name, d)
		} else {
			t.Logf("%s: %d bytes in %v", tc.name, len(tc.src), d)
		}
	}
}

// TestDoubleKey checks the key size of a mode whose key is two keys of its
// block cipher. The documentation of pyca/cryptography says of XTS: "AES
// XTS keys are double length." A key of 32 bytes is AES-128, not AES-256.
func TestDoubleKey(t *testing.T) {
	const head = "import os\nfrom cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes\n"
	for _, tc := range []struct{ name, src, want string }{
		{"a key of 256 bits", "key = os.urandom(32)\nCipher(algorithms.AES(key), modes.XTS(tweak))", "CSPRNG AES-128-XTS"},
		{"a key of 512 bits", "key = os.urandom(64)\nCipher(algorithms.AES(key), modes.XTS(tweak))", "CSPRNG AES-256-XTS"},
		{"the cipher in a variable", "key = os.urandom(64)\ncipher = algorithms.AES(key)\nCipher(cipher, modes.XTS(tweak))", "CSPRNG AES-256-XTS"},
		// XTS takes no AES-192, and a key of 128 bits is no XTS key.
		{"a key of 384 bits", "key = os.urandom(48)\nCipher(algorithms.AES(key), modes.XTS(tweak))", "CSPRNG AES-XTS"},
		{"a key of 128 bits", "key = os.urandom(16)\nCipher(algorithms.AES(key), modes.XTS(tweak))", "CSPRNG AES-XTS"},
		{"a key the file does not show", "Cipher(algorithms.AES(key), modes.XTS(tweak))", "AES-XTS"},
		// Every other mode has the key of its cipher.
		{"another mode", "key = os.urandom(32)\nCipher(algorithms.AES(key), modes.CBC(iv))", "CSPRNG AES-256-CBC"},
		{"another mode, 512 bits", "key = os.urandom(64)\nCipher(algorithms.AES(key), modes.CBC(iv))", "CSPRNG AES-CBC"},
	} {
		if got := strings.Join(names(scanPython(t, head+tc.src)), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRepeatedImportConflicts(t *testing.T) {
	// Unrelated conflicts must not use up the diagnostic budget. A later
	// catalogued import makes the first conflict of the name relevant.
	var src strings.Builder
	for i := 0; i <= maxConflicts; i++ {
		fmt.Fprintf(&src, "import a as x%d\nimport b as x%d\n", i, i)
	}
	src.WriteString("import a as h\nimport b as h\nimport hashlib as h\nh.sha256()")
	found, issues := newScanner(t).InspectSource("app.py", []byte(src.String()))
	if len(found) != 1 || found[0].Name != "SHA-256" || len(issues) != 1 ||
		issues[0].Code != "CRYPTOGRAPHY_AMBIGUOUS_SYMBOL" || issues[0].Line != 2*(maxConflicts+1)+2 {
		t.Fatalf("findings=%+v issues=%+v", found, issues)
	}
}

func TestImportConflictLimit(t *testing.T) {
	for _, n := range []int{maxConflicts - 1, maxConflicts, maxConflicts + 1} {
		var src strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&src, "import hashlib as h%d\nimport other as h%d\n", i, i)
		}
		_, issues := newScanner(t).InspectSource("app.py", []byte(src.String()))
		if len(issues) != min(n, maxConflicts) {
			t.Fatalf("%d conflicting aliases: got %d diagnostics", n, len(issues))
		}
		for i, issue := range issues {
			if issue.Code != "CRYPTOGRAPHY_AMBIGUOUS_SYMBOL" || issue.Line != 2*(i+1) {
				t.Fatalf("issue %d: %+v", i, issue)
			}
		}
	}
}

func BenchmarkPythonInspection(b *testing.B) {
	scanner, err := New()
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct{ name, src string }{
		{"small", "import hashlib\nhashlib.sha256()\n"},
		{"unrelated", "import os\nprint(os.getcwd())\n"},
		{"repeatedAlias", strings.Repeat("import a as h\nimport b as h\n", 512)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			src := []byte(tc.src)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				scanner.InspectSource("app.py", src)
			}
		})
	}
}
