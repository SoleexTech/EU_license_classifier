<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Cryptography</sub>

# Cryptography inventory

`identify_cryptography` reads source code and reports **which cryptography it
uses**: each algorithm and protocol, where it is used, what kind of
cryptography it is (cipher, hash, signature, key exchange, ...), its
parameters where the code shows them (key size, mode, padding, curve), whether
a quantum computer could break it, and what the documentation of the library
says about its security. It can write the result as a **CycloneDX
cryptography bill of materials (CBOM)**.

It reads these languages, and in each one the official cryptography
libraries:

| Language | Files | Libraries |
| --- | --- | --- |
| Go | `.go` | The standard library's `crypto/...` packages and [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) |
| Python | `.py`, `.pyw` | The standard library (`hashlib`, `hmac`, `secrets`, `ssl`, `os.urandom`) and [`cryptography`](https://cryptography.io/), the package of the Python Cryptographic Authority |

A project written in both gets one report.

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_cryptography@latest
identify_cryptography -cbom cbom.json .
```

```text
go/aead.go:19:15 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)
go/pubkey.go:21:13 RSA-2048 (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)
go/pubkey.go:24:2 RSA-PKCS1-1.5-SHA-1 (signature, padding: pkcs1v15, quantum: vulnerable, status: broken, symbol: crypto/rsa.SignPKCS1v15)
go/legacy.go:17:9 MD5 (hash, status: broken, symbol: crypto/md5.Sum)
go/protocols.go:21:3 TLS without certificate verification (protocol: tls, status: insecure, symbol: crypto/tls.Config.InsecureSkipVerify)
python/ciphers.py:19:14 AES-256-GCM (ae, mode: gcm, symbol: cryptography.hazmat.primitives.ciphers.Cipher)
python/hashes.py:14:5 MD5 (hash, status: insecure, symbol: hashlib.md5, usedforsecurity: false)
python/protocols.py:23:27 TLS without certificate verification (protocol: tls, status: insecure, symbol: ssl.CERT_NONE)

Notices from the documentation:
  broken: MD5
    MD5 is cryptographically broken and should not be used for secure applications. (crypto/md5)
  ...

175 uses of 92 algorithms and 13 protocols in 6 Go files and 7 Python files.
Assets: 5 broken, 14 insecure, 11 deprecated, 25 quantum-vulnerable, 5 quantum-hybrid, 6 quantum-resistant.
```

This is the report of the scanner's own examples, in
[`cryptography/testdata`](../cryptography/testdata). Each line is one use: the
position, the algorithm or protocol, its CycloneDX primitive (`ae` is
authenticated encryption, `pke` public-key encryption), the details the code
shows, and the identifier that names it.

- [Running it](#running-it)
- [What it detects](#what-it-detects)
- [Python](#python)
- [Where the knowledge comes from](#where-the-knowledge-comes-from)
- [Status: broken, insecure, deprecated](#status-broken-insecure-deprecated)
- [Quantum: vulnerable, hybrid, resistant](#quantum-vulnerable-hybrid-resistant)
- [The CBOM](#the-cbom)
- [Tried on real code](#tried-on-real-code)
- [Limits](#limits)
- [Updating the catalogue](#updating-the-catalogue)

## Running it

```text
identify_cryptography [flags] <file or directory> ...
```

Directories are scanned recursively, with or without a trailing `/...`.

| Flag | What it does |
| --- | --- |
| `-cbom FILE` | Write a CycloneDX CBOM (see [The CBOM](#the-cbom)) |
| `-cbom_spec 1.6` | The CycloneDX version of that file: `1.7` (the default) or `1.6` |
| `-name NAME` | The name of the scanned software in the CBOM. The default is the name of the first directory given |
| `-json FILE` | Write the assets, with every place each is used, in the scanner's own format |
| `-tests` | Also scan test files: `_test.go` files, and for Python `test_*.py`, `*_test.py`, `conftest.py` and the files in a directory named `tests` or `test` |
| `-quiet` | Print only the summary |
| `-max_size BYTES` | Do not scan files larger than this (the default is 16 MiB; `0` means no limit). Such a file is named on standard error |
| `-ignore_paths_re LIST` | Skip paths. The list is regular expressions separated by commas, so an expression cannot contain a comma. A directory is skipped when an expression matches its whole name (`vendor`), a file when one matches its whole absolute path (`.*_gen\.go`) |

### What is scanned

Every file of the languages above under the paths given. A script without an
extension, such as `bin/deploy`, is read as Python when its first line says
so (`#!/usr/bin/env python3`). These are skipped:

- test files, unless `-tests` is given;
- directories whose name starts with `.` (`.git`, `.venv`);
- Go files in a directory named `testdata` or whose name starts with `_`,
  as the `go` command skips them. Python has no such rule, so its files
  there are scanned;
- what `-ignore_paths_re` matches.

A file or directory named on the command line is always scanned, whatever
its name. Vendored code is scanned: it is part of the program. So is a
Python virtual environment in a directory such as `venv`: leave it out with
`-ignore_paths_re venv`.

A symbolic link given on the command line is followed. Inside a directory, a
link to a directory is not followed, and a link to a file is read. When a
link with the name of one language leads to a file of another, the file says
the language: `alias.py` that leads to `real.go` is read as Go. Inside a
directory, such a link is passed over when its file is in that directory
too. The file is then read under its own name, by the usual rules.
For links followed during a directory scan, the target language's exclusions
apply to both names. Only the basename of a target outside the tree is
checked. An explicit link without an extension can still select a parser
from its target.

Only regular files are read: a named pipe or a device with a `.go` name is
passed over, so it cannot block the scan. A file that several paths lead to
is scanned once. When a path leads to no file of these languages, a note on
standard error says so.

### How files are named

The output never names a file by its absolute path: a report does not
record where the scan ran. This holds for the text output, the JSON and the
CBOM. Error messages name a file the same way, and a path of the command
line as it was typed.

- A file in the current directory or below it is named relative to it:
  `internal/seal.go`.
- Any other file is named from the path given. Scanning `/src/app` names its
  files `app/main.go`. A file given by itself is named by its base name.

Two directories of the same name, both outside the current directory, give
the same names. Run the scan from a directory above both to tell them apart.

### Exit status

| Status | Meaning |
| --- | --- |
| 0 | Cryptography was found |
| 1 | Nothing was found, or something could not be scanned: a path that cannot be read, a file that does not parse, or a file larger than `-max_size`. Also when the report could not be written to standard output (a full disk) |
| 2 | Usage error: no path, an unknown flag, or a flag value that is not valid |

A path that cannot be read and a file that does not parse are reported on
standard error. A Go file does not parse when it is not valid Go for the Go
release the tool was built with; nothing of that file is reported. A Python
file is read as a list of words and symbols, not parsed, so one with a
syntax error is still scanned. The other paths and files are still scanned.
Their results are printed and written, `-json` and `-cbom` included, and the
exit status is 1. So a status of 1 with output means: the report is not
complete.

## What it detects

Every use of an identifier of the official cryptography libraries of the
language. This section is about Go; [Python](#python) has its own. In both,
the same algorithm gets the same name: `AES-256-GCM` is `AES-256-GCM`
whatever the language.

In Go, the libraries are the standard library's `crypto/...` packages (25)
and [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) (36
packages). A use is a call (`aes.NewCipher(key)`), a reference
(`crypto.SHA256`, `tls.TLS_RSA_WITH_RC4_128_SHA`) or a type
(`*rsa.PrivateKey`). An import that names no identifier, such as
`import _ "crypto/sha512"`, is reported once, at the import.

| Kind | Examples |
| --- | --- |
| Block and stream ciphers, modes | AES-128/192/256, 3DES, DES, RC4, ChaCha20, Blowfish; GCM, CBC, CTR, CFB, OFB, XTS |
| Authenticated encryption | AES-GCM, ChaCha20-Poly1305, XChaCha20-Poly1305, NaCl secretbox and box |
| Hashes and MACs | MD5, SHA-1, SHA-2, SHA-3, SHAKE, BLAKE2, RIPEMD-160, HMAC-*hash* |
| Key derivation and passwords | HKDF, PBKDF2, Argon2, scrypt, bcrypt |
| Public-key | RSA (PKCS #1 v1.5, PSS, OAEP), ECDSA, Ed25519, X25519, ECDH, DSA |
| Post-quantum | ML-KEM-768/1024, ML-DSA-44/65/87, and the hybrid key exchanges of TLS (X25519MLKEM768) and SSH (mlkem768x25519-sha256) |
| Protocols | TLS: versions, cipher suites with their IANA identifiers, key-exchange groups; SSH: ciphers, MACs, key exchanges and key algorithms with their SSH names |
| Insecure configuration | `tls.Config{InsecureSkipVerify: true}` (also as an assignment, see [below](#insecureskipverify)), `ssh.InsecureIgnoreHostKey()` |

### Parameters from the arguments

The name of a package or function rarely says everything: `aes.NewCipher`
is AES-128, -192 or -256 depending on the key, and `cipher.NewGCM` is
AES-GCM only if its block is AES. The scanner reads the arguments of each
call, in the same file:

| The code | Reported |
| --- | --- |
| `key := make([]byte, 32)` … `aes.NewCipher(key)` … `cipher.NewGCM(block)` | `AES-256-GCM` (one finding: the cipher is part of the mode) |
| `aes.NewCipher([]byte("0123456789abcdef"))`, `var k [24]byte` … `aes.NewCipher(k[:])` | `AES-128`, `AES-192` |
| `const bits = 2048` … `rsa.GenerateKey(rand.Reader, bits)` | `RSA-2048` |
| `rsa.SignPSS(rand.Reader, key, crypto.SHA256, digest, nil)` | `RSA-PSS-SHA-256` |
| `hmac.New(sha512.New, key)`, `hmac.New(crypto.SHA384.New, key)` | `HMAC-SHA-512`, `HMAC-SHA-384` |
| `pbkdf2.Key(pw, salt, 4096, 32, sha3.New256)` | `PBKDF2-SHA-3-256` |
| `ecdsa.GenerateKey(elliptic.P384(), rand.Reader)` | `ECDSA-P-384` |
| `x509.EncryptPEMBlock(rand.Reader, typ, der, pw, x509.PEMCipherAES256)` | `AES-256-CBC` |

A value is followed through constants, variables, conversions, arithmetic
(`2*1024`), slices, array types and function literals that return a single
value. When the file does not show it (a parameter of the function, a struct
field), the name stays general: `RSA`, `AES-GCM`, or `GCM` when even the block
cipher is unknown.

A variable is read from its declaration, and only when nothing else in the
file can change it. When it is assigned again anywhere in the file (`=`,
`+=`, `++`, a `range` loop), or its address is taken, the scanner cannot tell
which value reaches the call. The name then stays general too. Naming the
first value could report a stronger key or hash than the program uses:

```go
bits := 4096
if legacy {
	bits = 1024
}
rsa.GenerateKey(rand.Reader, bits) // reported as RSA, not as RSA-4096
```

A cipher or a hash that is only the argument of another call is part of that
finding: `AES-256-GCM`, not `AES-256` and `GCM`. When its variable is also
used in another way (`block.BlockSize()`, or calling the hash by itself), it
is reported by itself as well, so that no use is hidden:

```go
h := sha1.New
mac := hmac.New(h, key) // HMAC-SHA-1
sum := h()              // and SHA-1, with its "broken" notice
```

Import names are resolved as Go resolves them: an alias
(`stdaes "crypto/aes"`) is followed, and a local variable that shadows a
package name is not mistaken for the package. A dot import
(`import . "crypto/md5"`) and a blank import give the scanner no package name
to look for. Each is reported once, at the import, with the general name of
its package (see [Limits](#limits)).

### InsecureSkipVerify

`InsecureSkipVerify` of `crypto/tls.Config` is reported when the file sets
it to `true`:

- in a literal: `tls.Config{InsecureSkipVerify: true}`, also for the
  elements of a slice, an array or a map
  (`[]*tls.Config{{InsecureSkipVerify: true}}`);
- in an assignment: `config.InsecureSkipVerify = true`.

`true` may be in parentheses, or be a constant declared in the same file. A
variable, a parameter or the result of a call is not followed: the value is
not known, and nothing is reported.

The scanner does not check types. For an assignment it looks at how the
variable is declared in the file:

| The variable is | Reported |
| --- | --- |
| a `tls.Config` or a `*tls.Config`: a parameter, `var c tls.Config`, `c := &tls.Config{}`, `c := new(tls.Config)` | yes |
| of a type of the file that is declared from `tls.Config` or embeds it | yes |
| of a type the file does not show, such as the result of a call | yes, when the file imports `crypto/tls`. The field can then belong to another type: the scanner cannot tell |
| of another type, such as a struct of the program with a field of the same name | no |

An assignment in a file that does not import `crypto/tls` is not reported.

## Python

The scanner reports every use of a catalogued name of these modules:

| Library | Modules |
| --- | --- |
| The standard library | `hashlib`, `hmac`, `secrets`, `ssl`, and `os.urandom` and `os.getrandom` |
| [`cryptography`](https://cryptography.io/) | `cryptography.fernet` and `cryptography.cobblestone`, and under `cryptography.hazmat`: the hashes, HMAC, CMAC and Poly1305, the ciphers with their modes, the AEAD ciphers, key wrapping, the key derivation functions, the asymmetric algorithms (RSA, DSA, Diffie-Hellman, elliptic curves, Ed25519, Ed448, X25519, X448, ML-KEM, ML-DSA), HPKE with the parts of its suites, the SSH key that combines ML-DSA-44 and Ed25519, and the `decrepit` ciphers and modes |

That is 38 modules and 214 names. A use is a call
(`hashlib.sha256(data)`), a reference (`ssl.TLSVersion.TLSv1_2`,
`hashes.SHA256` in a table) or a type hint (`key: rsa.RSAPrivateKey`). An
import statement is not a use.

| The code | Reported |
| --- | --- |
| `import hashlib` … `hashlib.sha256(data)` | `SHA-256` |
| `from hashlib import md5 as m` … `m(data)` | `MD5`, with its notice |
| `hashlib.new("sha3_256")`, `hmac.new(key, msg, "sha384")` | `SHA-3-256`, `HMAC-SHA-384` |
| `hmac.new(key, msg, hashlib.sha256)` | `HMAC-SHA-256` |
| `key = os.urandom(32)` … `Cipher(algorithms.AES(key), modes.GCM(nonce))` | `AES-256-GCM` (one finding: the cipher is part of the mode) |
| `AESGCM(AESGCM.generate_key(bit_length=256))` | `AES-256-GCM` |
| `key = os.urandom(64)` … `Cipher(algorithms.AES(key), modes.XTS(tweak))` | `AES-256-XTS` (an XTS key is two AES keys: 64 bytes are AES-256, 32 bytes are AES-128) |
| `rsa.generate_private_key(public_exponent=65537, key_size=2048)` | `RSA-2048` |
| `ec.generate_private_key(ec.SECP384R1())` | `EC-P-384` |
| `ec.ECDSA(hashes.SHA256())` | `ECDSA-SHA-256` |
| `PBKDF2HMAC(algorithm=hashes.SHA256(), length=32, salt=salt, iterations=600000)` | `PBKDF2-SHA-256` |
| `ssl.create_default_context()`, `ssl.TLSVersion.TLSv1_2` | `TLS`, `TLS 1.2` |
| `context.verify_mode = ssl.CERT_NONE` | `TLS without certificate verification`, with its notice |

**Names.** A name is what the file imports under it: `import hashlib`,
`import hashlib as h`, `from hashlib import md5 as m`, and the modules of a
package (`from cryptography.hazmat.primitives import hashes`). An import
inside a function belongs to that function. Two functions may use the same
alias for different algorithms. A later import replaces an earlier one of
the same block. Imports of one name in different blocks are alternatives:
the branches of a `try` or an `if` statement. The scanner cannot tell which
branch ran. It reads the name as the catalogued module:

```python
try:
    from hashlib import md5
except ImportError:
    from md5 import md5    # md5(data) is still reported as MD5
```

When two alternatives are in the catalogue, the use takes the nearest one
before it. With `-strict`, such a name also gets a
`CRYPTOGRAPHY_AMBIGUOUS_SYMBOL` diagnostic. A name is not a use:

- where the file binds it: `SSLContext = None`, a loop variable, a
  parameter of a `lambda`, a name in a `case` pattern, the keyword of an
  argument (`configure(md5=False)`);
- inside a function that has a parameter or a variable of that name
  (`def digest(data, md5): ...`).

**Arguments.** They are read by position and by keyword, as the documented
signature names them. A value is followed to a variable that its scope
assigns exactly once. The scope is the function, the class or the file. A
parameter, a loop variable, a name assigned twice and a name declared
`global` have no value the scanner can rely on, and the asset keeps its
general name:

```python
def make(bits):
    return rsa.generate_private_key(65537, bits)  # reported as RSA
```

So does an asset whose argument is a choice (`a if strong else b`,
`digest or hashlib.sha256`). Each algorithm in the choice is reported by
itself: `hmac.new(key, msg, hashlib.sha256 if strong else hashlib.md5)` is
`HMAC`, `SHA-256` and `MD5`.

The length of a key is read from a string of bytes written in the file, from
`os.urandom(32)` and `secrets.token_bytes(32)`, and from a call that
generates a key of a known size.

**Folding.** As in Go, a cipher or a hash that is only the argument of
another call is part of that finding, and is reported by itself as well
when its variable is used in another way.

**Test files** are `test_*.py`, `*_test.py`, `conftest.py` and every file in
a directory named `tests` or `test`: the conventions of `unittest` and
pytest. They are scanned with `-tests` only.

See [Limits](#limits) for what the Python reader does not see.

## Where the knowledge comes from

Only from official sources, pinned to a version and checked by a program:

| What | Source | Version |
| --- | --- | --- |
| Which identifiers exist, their documentation, the notices quoted | Go standard library, read with `go/doc` | go1.27.4 |
| The same for the extended packages | [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) | v0.59.0 |
| TLS cipher suites: IANA identifier, TLS versions, insecure or not | `crypto/tls.CipherSuites()` and `crypto/tls.InsecureCipherSuites()` | go1.27.4 |
| SSH algorithm names and which are insecure | the constants of `golang.org/x/crypto/ssh` and `ssh.InsecureAlgorithms()` | v0.59.0 |
| Python: which names exist, their parameters, the notices quoted | The documentation of [CPython](https://github.com/python/cpython/tree/v3.15.3/Doc/library), the pages of `hashlib`, `hmac`, `os`, `secrets` and `ssl`, and the contents of its chapter on cryptography | v3.15.3 |
| The same for the `cryptography` package | The documentation of [pyca/cryptography](https://github.com/pyca/cryptography/tree/51.0.1/docs), 29 pages | 51.0.1 |
| Field names and allowed values (primitive, mode, padding, function, protocol type) | CycloneDX JSON schemas | 1.6.1 and 1.7 |
| Algorithm families and elliptic-curve identifiers | CycloneDX 1.7 cryptography registry (`cryptography-defs.schema.json`) | 1.7 |

All of it is compiled into the catalogues in
[`cryptography/catalog`](../cryptography/catalog), one file for each language
(`go.json`, `python.json`). They are embedded in the binary: scanning needs
no network access.

**Go.** What is written by hand is
[`scripts/cryptography/mapping.json`](../scripts/cryptography/mapping.json):
which algorithm each identifier names (that `aes.NewCipher` is AES and
`cipher.NewGCM` is the GCM mode), and the few notices the generator does not
find by itself (see [Status](#status-broken-insecure-deprecated)). The
generator refuses to write the catalogue unless:

- every public package of `crypto/...` and `golang.org/x/crypto/...` is mapped
  or excluded with a reason (`crypto/subtle`, for instance, names no
  algorithm);
- every mapped identifier exists in that version;
- every value is allowed by both CycloneDX schemas or by the registry;
- every TLS cipher suite constant is in the lists `crypto/tls` returns. The
  suites are generated from those lists; the mapping must not name them;
- every SSH algorithm constant is mapped, and its identifier equals the
  constant's value;
- every notice written in the mapping has a status (`broken`, `insecure` or
  `deprecated`) and a quote, and the quote is one or more whole sentences of
  the documentation: of the identifier or its package, or of the struct field.

**Python.** The documentation is read from the publishers' repositories at
a release tag. Each page is pinned by its URL, which holds the version, and
by its SHA-256; the catalogue records both. What is written by hand is
[`scripts/cryptography/languages/python.json`](../scripts/cryptography/languages/python.json),
which says for each documented name which algorithm it is, and
[`algorithms.json`](../scripts/cryptography/algorithms.json), which
describes each algorithm once. The generator reads the pages and refuses to
write the catalogue unless:

- every page has the SHA-256 recorded for it;
- every page that the tables of contents of the documentation lead to is
  read, or left out with a reason;
- every module the pages document is mapped, or excluded with a reason;
- every name a mapped module declares is mapped, or left out on purpose. The
  same holds for each member of a list of algorithms, such as `KEM.X25519`;
- every mapped name is declared by the documentation, and every parameter
  the mapping names is in its documented signature;
- every value is allowed by both CycloneDX schemas or by the registry;
- every notice has a status and a quote, and the quote is one or more whole
  sentences of the documentation of that name or of its module.

So a page or a name the next release adds stops the generator until someone
decides what it is.

The CycloneDX schemas used for these checks are in
[`internal/cyclonedx/schemas`](../internal/cyclonedx/schemas), copied
from [CycloneDX/specification](https://github.com/CycloneDX/specification)
at tags 1.6.1 and 1.7.

## Status: broken, insecure, deprecated

The scanner does not have opinions of its own about which algorithms are
weak. A status is set only when the documentation of the library says so,
and the sentence is quoted with its source in the output and in the CBOM.

In Go:

| Status | When | Example |
| --- | --- | --- |
| `broken` | The package or identifier documentation says it "is cryptographically broken" | `crypto/md5`, `crypto/sha1`, `crypto/des`, `crypto/rc4`, `tls.VersionSSL30` |
| `insecure` | `tls.InsecureCipherSuites()` or `ssh.InsecureAlgorithms()` lists it, or the mapping quotes the sentence of the documentation that warns against it | `TLS_RSA_WITH_RC4_128_SHA`, SSH `aes128-cbc`, `InsecureSkipVerify: true`, `ssh.InsecureIgnoreHostKey` |
| `deprecated` | A `Deprecated:` paragraph, or the mapping quotes the sentence of the documentation that says so | `crypto/dsa`, `cipher.NewCFBEncrypter`, `x509.EncryptPEMBlock`, `golang.org/x/crypto/blowfish`; quoted: `golang.org/x/crypto/otr` |

The generator finds most notices by itself: the first sentence of a
`Deprecated:` paragraph, the sentence with "is cryptographically broken",
and the two lists. Three notices are written in the mapping, because the
documentation warns in other words: `InsecureSkipVerify`,
`ssh.InsecureIgnoreHostKey` and `golang.org/x/crypto/otr`. Each quotes whole
sentences, and the generator checks that the documentation has them.

When an asset has several notices the worst one is its status (broken, then
insecure, then deprecated). A notice carries over where the weakness does:
3DES-OFB has both DES's "broken" and the OFB mode's "deprecated", and a
signature with SHA-1 (`RSA-PKCS1-1.5-SHA-1`, `x509.SHA1WithRSA`) takes
SHA-1's notice. HMAC-SHA-1 and RSA-OAEP-SHA-1 do not, because they do not
rely on the collision resistance that SHA-1 lacks; the catalogue says for
each algorithm which of its inputs it inherits from.

In Python, the generator finds no notice by itself. Each one is written in
the mapping with the sentences it quotes, and checked against the pages:

| Status | When | Example |
| --- | --- | --- |
| `insecure` | The documentation states a weakness: collisions, attacks, weak keys, or a check that is turned off | `hashlib.md5` and `hashlib.sha1` ("known hash collision weaknesses"), `hashes.MD5`, `hashes.SHA1`, `modes.ECB`, `algorithms.ARC4`, `ssl.CERT_NONE`, `ssl.PROTOCOL_SSLv3` |
| `deprecated` | The documentation says deprecated, legacy, discouraged or not recommended, without stating a weakness | `padding.PKCS1v15`, `algorithms.TripleDES`, the `dsa` and `dh` modules, the Brainpool curves, `ssl.PROTOCOL_TLSv1`, `ssl.TLSVersion.TLSv1_1` |

Neither Python documentation calls an algorithm broken, so no Python asset
has that status.

**The status is the library's.** The Go documentation says that MD5 "is
cryptographically broken"; the Python documentation says that it has "known
hash collision weaknesses". So MD5 is `broken` in Go code and `insecure` in
Python code, each with the sentence of its own documentation. In a project
with both languages these are two assets named `MD5`. An algorithm without a
notice is one asset, with the places of both languages.

No status is not a clean bill of health. Go does not deprecate TLS 1.0 and
1.1, for instance (RFC 8996 does), so `TLS 1.0` is reported without one in
Go code. The status answers "what does the documentation of this library say
about this", nothing more.

## Quantum: vulnerable, hybrid, resistant

| Value | Meaning | `nistQuantumSecurityLevel` |
| --- | --- | --- |
| `vulnerable` | Classical public-key cryptography, based on factoring or discrete logarithms (RSA, DSA, ECDSA, Ed25519, ECDH, X25519): a large enough quantum computer running Shor's algorithm breaks it | 0 |
| `hybrid` | A classical and a post-quantum algorithm combined, in a key exchange (X25519MLKEM768, mlkem768x25519-sha256) or a signature (ssh-mldsa44-ed25519): secure if either holds | the post-quantum part's |
| `resistant` | A NIST post-quantum standard: ML-KEM (FIPS 203), ML-DSA (FIPS 204) | ML-KEM-768: 3, ML-KEM-1024: 5, ML-DSA-44: 2, ML-DSA-65: 3, ML-DSA-87: 5 |

`nistQuantumSecurityLevel` is the CycloneDX field for the NIST security
category; CycloneDX defines 0 as "none of the categories are met". Symmetric
algorithms and hashes get no quantum value: Grover's algorithm weakens them
but does not break them, and how much margin is enough is a policy question.

The quantum value is the input for a migration plan; the deadlines are not in
this tool. See NIST IR 8547,
[*Transition to Post-Quantum Cryptography Standards*](https://csrc.nist.gov/pubs/ir/8547/ipd),
and the EU's
[*Coordinated Implementation Roadmap for the transition to Post-Quantum Cryptography*](https://digital-strategy.ec.europa.eu/en/library/coordinated-implementation-roadmap-transition-post-quantum-cryptography).

## The CBOM

`-cbom cbom.json` writes a CycloneDX 1.7 BOM; `-cbom_spec 1.6` writes 1.6
for tools that do not read 1.7 yet. Both validate against the official
schemas (CI checks this on every change).

Each asset becomes one component of type `cryptographic-asset`:

| CycloneDX field | Value |
| --- | --- |
| `name` | `AES-256-GCM`, `RSA-PSS-SHA-256`, `TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256`, … |
| `cryptoProperties.assetType` | `algorithm` or `protocol` |
| `algorithmProperties.primitive`, `mode`, `padding`, `cryptoFunctions` | from the catalogue and the code (`encrypt`, `decrypt`, `sign`, `keygen`, …) |
| `algorithmProperties.parameterSetIdentifier` | key size or parameter set: `256`, `2048`, `768`, `65` |
| `algorithmProperties.algorithmFamily`, `ellipticCurve` (1.7) | registry identifiers: `AES`, `ML-KEM`, `nist/P-256`, `other/Curve25519` |
| `algorithmProperties.curve` (1.6) | the same curve identifier |
| `algorithmProperties.nistQuantumSecurityLevel` | see [Quantum](#quantum-vulnerable-hybrid-resistant) |
| `protocolProperties.type`, `version`, `cipherSuites` | `tls`, `1.2`, the suite with its IANA identifiers (`0xC0`, `0x2F`). SSL 3.0 has the type `tls`, because CycloneDX has no type for SSL, and the version `SSL 3.0` |
| `evidence.occurrences` | every use: `location` (the file, [named as in the text output](#how-files-are-named)), `line`, `offset` (the column in the line, in bytes, counted from 0) and `symbol` (the identifier: `crypto/rsa.GenerateKey`, `hashlib.sha256`) |

What CycloneDX has no field for goes in properties named `soleex:cryptography:*`:
`status`, each `notice` (status, quoted sentence, source), `quantum`, the
protocol's own `identifier` (`aes256-gcm@openssh.com`) and `tls-versions`
(for a cipher suite that several TLS versions support: `version` holds one
only). The metadata records the scanned software as the BOM's component
(which `provides` every asset), the tool, and the catalogue's sources.

The same algorithm used with different notices or identifiers is a separate
asset: AES-128-CBC in `crypto/cipher` and SSH's `aes128-cbc`, which SSH
lists as insecure, are two components. So are MD5 in Go code and MD5 in
Python code, and SHA-1 from `hashlib` and from the `cryptography` package:
each has the notice of its own documentation. The `bom-ref` of an asset is
derived from its properties and its notices, so it stays the same from one
scan to the next. A new version of the catalogue can change it: when a
notice is reworded, the asset gets a new `bom-ref`.

To check a BOM against the schemas:

```bash
pip install -r scripts/cyclonedx/requirements.txt
python3 scripts/cyclonedx/validate_bom.py cbom.json
```

### Other output

`-json assets.json` writes the assets with every occurrence, each with its
`language`, and the sources of the catalogues of the languages scanned, in
the scanner's own format. In Go, the [`cryptography`](../cryptography)
package does the same: `Scanner.ScanFile` and `ScanSource` return findings
(the file's extension says which language it is), `Group` merges them into
assets, and `CBOM` writes the BOM. `Languages` lists the languages.

## Tried on real code

### Go

Four modules that use a lot of cryptography, scanned in December 2026 and
the asset lists reviewed by hand:

| Module | Go files | Uses | Assets | What the review found |
| --- | ---: | ---: | ---: | --- |
| `github.com/golang-jwt/jwt/v5` v5.4.0 | 27 | 81 | 12 | HMAC, RSA PKCS #1 v1.5 and PSS, ECDSA, Ed25519; `x509.DecryptPEMBlock` reported as deprecated. The hash of each signing method is a struct field, so the signatures are reported without it |
| `github.com/go-jose/go-jose/v4` v4.1.9 | 44 | 248 | 30 | RSA-OAEP-SHA-1 and -SHA-256, ECDSA-P-256/384/521, ML-DSA-44/65/87, PBKDF2; `rsa.EncryptPKCS1v15` deprecated; SHA-1 broken. The AES-CBC of JWE builds the block in another function, so it is reported as `CBC` |
| `github.com/minio/minio-go/v7` v7.4.1 | 107 | 27 | 9 | MD5 and SHA-1 (broken), HMAC-SHA-1 and -SHA-256 (S3 signatures), Argon2id, TLS 1.2 |
| `golang.org/x/crypto` v0.59.0, `ssh/...` | 33 | 348 | 66 | Every SSH algorithm by its SSH name, `ssh-rsa` insecure, ML-KEM-768, the deprecated `elliptic.Marshal` |

The asset lists, and 28 occurrences picked at random and compared with their
source lines, showed no wrong name and nothing reported that is not a use of
the cryptography packages. Where the scanner fell short it was on
parameters: a key size, hash or block cipher passed in from another function
leaves the asset with its general name. An algorithm a library builds itself
from primitives is reported as those primitives: go-jose's AES key wrap
appears as `AES`.

### Python

Five packages, scanned in January 2027 from their wheels on PyPI, without
test files:

| Package | Python files | Uses | Assets | What the review found |
| --- | ---: | ---: | ---: | --- |
| `PyJWT` 2.15.1 | 12 | 90 | 16 | RSA, elliptic curves, Ed25519 and Ed448 keys, mostly in type hints; ECDSA, RSA-PSS, and `padding.PKCS1v15` reported as deprecated. The hash of each signing method is an attribute, so the signatures are reported without it |
| `Authlib` 1.9.11 | 215 | 95 | 30 | AES-GCM, AES-CBC, AES key wrap, ChaCha20-Poly1305, ConcatKDF-SHA-256, RSA-OAEP-SHA-1 and -SHA-256, ECDH, X25519, X448; SHA-1 insecure, from `hashlib` and from `cryptography` as two assets |
| `minio` 7.2.20 | 26 | 5 | 4 | MD5 (insecure), SHA-256, HMAC-SHA-256, `os.urandom`. Its encryption uses PyCryptodome and `argon2`, which the scanner does not read |
| `paramiko` 5.1.0 | 42 | 118 | 24 | The SSH cipher table as its parts: AES with CTR and CBC, 3DES (deprecated), AES-GCM; MD5 and SHA-1 (insecure), RSA, ECDSA, Ed25519, X25519, and ML-KEM-768 for the hybrid key exchange |
| `urllib3` 2.8.0 | 36 | 21 | 11 | TLS contexts and versions; `ssl.CERT_NONE` insecure; `PROTOCOL_TLSv1` and the other version constants deprecated |

The lines of these packages that mention one of the modules and gave no
finding were listed by the name they mention, and each kind was checked.
They were comments, strings, imports, names that are no algorithm
(`hmac.compare_digest`, `ssl.SSLError`), arguments folded into the finding
of their call, and symmetric padding, which is not catalogued. 36 findings
picked at random were compared with their source lines. Two were wrong:
`SSLContext = None` and `PROTOCOL_TLS = 2`, where urllib3 assigns a name it
also imports, were reported as uses. The reader now leaves out a name where
the file binds it, which removed three findings; the numbers above are from
after that fix.

The whole standard library of CPython 3.13 with the packages installed next
to it (5364 files) was scanned in under five seconds, without an error.

## Limits

- **Go and Python only.** Cryptography from C code through cgo, or from
  assembly, is not seen. A program that implements an algorithm itself is
  not detected either.
- **Two libraries for each language.** For Go these are the standard library
  and `golang.org/x/crypto`, for Python the standard library and
  `pyca/cryptography`. Other libraries are not read.
  - For Python, a strict scan says so. It names each file that imports one of
    more than 50 other libraries for cryptography, such as PyCryptodome,
    PyNaCl, PyJWT, bcrypt and Paramiko (`CRYPTOGRAPHY_UNSUPPORTED_LIBRARY`).
    The list is `unread` in
    [languages/python.json](../scripts/cryptography/languages/python.json).
  - It goes by the name of the import. A module of your own that is called
    `jwt` is named too.
  - A library that is not on the list goes unnoticed. The list leaves out
    libraries that only use cryptography inside, such as Requests. Scan the
    source of those.
  - For calls of `Crypto.Cipher.AES.new` and `Cryptodome.Cipher.AES.new` it
    also gives the line, including aliases. It infers no mode or key size.
  - For Go, a strict scan does not name other libraries.
- **One file at a time, without types.** Parameters are followed within a
  file. A key size, hash or block cipher that comes from another function,
  another file, a struct field, an attribute or a configuration file is
  not, and the asset keeps its general name. So does one that comes from a
  variable that is assigned more than once. A method on a returned value
  (`ecdh.X25519().GenerateKey(...)`, `private_key.sign(...)`) is not linked
  to the algorithm.
- **Python: part of the two libraries.** Not catalogued: `cryptography.x509`,
  the loading and serialization of keys with the encryption of a key file,
  symmetric padding (`primitives.padding`), one-time passwords
  (`twofactor`), and the names of `ssl` other than contexts, protocol
  versions and `CERT_NONE`. The page on the `decrepit` ciphers leaves out
  two that the module has, `Camellia` and `RC2`, so a use of these two from
  that module is not seen. `context.check_hostname = False` is not reported.
  `ssl._create_unverified_context` is not in the documentation, so it is not
  in the catalogue.
- **Python formatted strings.** The reader scans the replacement fields of
  a formatted string, such as `f"{hashlib.sha256(data).hexdigest()}"`, with
  their conversion (`!r`) and their format (`:>10`, `:{width}`). Literal
  text and doubled braces are not code. Three kinds of field are not read:
  one that spans more than one line, one longer than 4096 bytes, and one
  more than four fields deep. With `-strict`, the file then gets a
  `SOURCE_UNSUPPORTED_EXPRESSION` diagnostic.
- **Python: very large files.** The reader follows calls inside calls to a
  depth of 500, and looks at the 16 nearest imports of one name in one
  scope. No real code comes near these bounds. They keep a hostile file
  from stalling a scan.
- **Python: names the file does not show.** A relative import
  (`from . import hashes`) hides an outer import of that name. The reader
  does not inspect the local module. A simple reassignment (`h = other`) hides
  the import after the right-hand side through the end of that block,
  including nested statements. After a conditional block the original
  import is possible again. That is so even when the import is in that
  block: a use after the block is then still reported. A wrapper such as
  `h = wrap(h)` can retain the import. The label of a keyword argument
  cannot: `h = Local(h=1)` hides it.
  Flat tuple and list assignments read the original module bindings before
  replacing targets, including in `h, s = s, h`. Computed or starred
  sequences may be ambiguous.
  `with nullcontext(h) as h` preserves the import when the manager
  resolves to `contextlib.nullcontext`, including a trailing comma or
  the `enter_result` keyword. For an unknown wrapper passing
  the name through, strict mode reports uncertainty and keeps possible uses.
  A single-element list such as `[backup]` can transfer an imported
  module to the loop target. A nonempty literal list of replacements hides it
  after the loop. With a possibly empty iterable the original import is
  still possible. A later explicit import restores the
  binding. After `del h`, `h = k = other` or `h += 1`, a use of the name
  can still be reported. The
  rule goes by the place in the file: a function written above the
  reassignment is still read with the import, although it may run later.
  In both cases the reader reports a use rather than miss one.
  The reader does not resolve
  star imports (`from hashlib import *`) or names built when the program
  runs (`getattr(hashlib, name)`). `exec` and changes made through
  `globals()` are not seen.
- **Python hash purpose.** Per-occurrence JSON records literal
  `usedforsecurity=True` or `False` on direct `hashlib` calls. Missing
  or computed values are omitted. MD5 retains its notice in either case.
- **Python type hints.** A reference to `ssl.SSLContext` in a parameter,
  return or variable annotation alone no longer produces a TLS finding.
  Constructors, default-value calls and factory references still count.
- **Dot and blank imports are reported once.** After
  `import . "crypto/sha256"` the scanner cannot tell `Sum224` from a name of
  the program. It reports the import with the general name of the package
  (`SHA-256`, also when the program calls `Sum224`), and not each use. A
  package without a general name (`crypto`, `crypto/cipher`, `crypto/x509`)
  is then not reported at all.
- **`InsecureSkipVerify` is reported only when the file shows `true`.** A
  value that comes from a variable or a parameter is not followed, and an
  assignment in a file that does not import `crypto/tls` is not seen (see
  [above](#insecureskipverify)).
- **Code that is present, not code that runs.** Every use in the scanned
  files is reported, including code that is never called. Build tags are not
  evaluated.
- **Defaults are not reported.** A `tls.Config` without `CipherSuites`
  uses Go's default suites, which depend on the Go version; the scanner
  reports the explicit settings only.
- **The random number generator is reported at every use** of
  `crypto/rand` (`CSPRNG`), which is noisy in key-generation code.
- **Certificates and keys in files** (PEM, DER, keystores) are not read; the
  scanner reads source code only.
- **Statuses are those of each library's documentation.** See
  [above](#status-broken-insecure-deprecated): no status does not mean
  "approved", and the same algorithm can have another status in another
  language.

## Updating the catalogue

The catalogues are generated by
[`scripts/cryptography`](../scripts/cryptography/README.md), a separate Go
module, because it needs the latest Go and `golang.org/x/crypto` while the
main module needs neither. Its `toolchain` line makes the `go` command fetch
the pinned Go release.

```bash
go -C scripts/cryptography run . -check   # does each catalogue match its sources?
go -C scripts/cryptography run .          # rewrite them
```

To move to a new Go or `golang.org/x/crypto` release, change `pinnedGo` in
`main.go` and the versions in `go.mod`, run the generator, and map whatever
it reports as new. To move to a new Python or `cryptography` release,
change the version and the URL in `languages/python.json`; the generator
names each page that changed and each new name. CI runs `-check` on every
change.

How to add a language is in
[architecture.md](architecture.md#adding-a-language-to-the-cryptography-scanner).
