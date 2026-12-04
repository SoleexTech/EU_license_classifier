<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Cryptography</sub>

# Cryptography inventory

`identify_cryptography` reads Go source code and reports **which cryptography it
uses**: each algorithm and protocol, where it is used, what kind of
cryptography it is (cipher, hash, signature, key exchange, ...), its
parameters where the code shows them (key size, mode, padding, curve), whether
a quantum computer could break it, and what the Go documentation says about
its security. It can write the result as a **CycloneDX cryptography bill of
materials (CBOM)**.

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_cryptography@latest
identify_cryptography -cbom cbom.json ./...
```

```text
seal.go:19:15 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)
keys.go:21:13 RSA-2048 (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)
keys.go:24:2 RSA-PKCS1-1.5-SHA-1 (signature, padding: pkcs1v15, quantum: vulnerable, status: broken, symbol: crypto/rsa.SignPKCS1v15)
legacy.go:17:9 MD5 (hash, status: broken, symbol: crypto/md5.Sum)
client.go:21:3 TLS without certificate verification (protocol: tls, status: insecure, symbol: crypto/tls.Config.InsecureSkipVerify)

Notices from the Go documentation:
  broken: MD5
    MD5 is cryptographically broken and should not be used for secure applications. (crypto/md5)
  ...

60 uses of 35 algorithms and 8 protocols in 6 Go files.
Assets: 5 broken, 4 insecure, 3 deprecated, 9 quantum-vulnerable, 2 quantum-hybrid, 2 quantum-resistant.
```

Each line is one use: the position, the algorithm or protocol, its
CycloneDX primitive (`ae` is authenticated encryption, `pke` public-key
encryption), the details the code shows, and the Go identifier that names it.

- [What it detects](#what-it-detects)
- [Where the knowledge comes from](#where-the-knowledge-comes-from)
- [Status: broken, insecure, deprecated](#status-broken-insecure-deprecated)
- [Quantum: vulnerable, hybrid, resistant](#quantum-vulnerable-hybrid-resistant)
- [The CBOM](#the-cbom)
- [Tried on real code](#tried-on-real-code)
- [Limits](#limits)
- [Updating the catalogue](#updating-the-catalogue)

## What it detects

Every use of an identifier of the **official Go cryptography packages**: the
standard library's `crypto/...` packages (25) and
[`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) (36
packages). A use is a call (`aes.NewCipher(key)`), a reference
(`crypto.SHA256`, `tls.TLS_RSA_WITH_RC4_128_SHA`), a type
(`*rsa.PrivateKey`) or an import whose only purpose is a side effect
(`import _ "crypto/sha512"`).

| Kind | Examples |
| --- | --- |
| Block and stream ciphers, modes | AES-128/192/256, 3DES, DES, RC4, ChaCha20, Blowfish; GCM, CBC, CTR, CFB, OFB, XTS |
| Authenticated encryption | AES-GCM, ChaCha20-Poly1305, XChaCha20-Poly1305, NaCl secretbox and box |
| Hashes and MACs | MD5, SHA-1, SHA-2, SHA-3, SHAKE, BLAKE2, RIPEMD-160, HMAC-*hash* |
| Key derivation and passwords | HKDF, PBKDF2, Argon2, scrypt, bcrypt |
| Public-key | RSA (PKCS #1 v1.5, PSS, OAEP), ECDSA, Ed25519, X25519, ECDH, DSA |
| Post-quantum | ML-KEM-768/1024, ML-DSA-44/65/87, and the hybrid key exchanges of TLS (X25519MLKEM768) and SSH (mlkem768x25519-sha256) |
| Protocols | TLS: versions, cipher suites with their IANA identifiers, key-exchange groups; SSH: ciphers, MACs, key exchanges and key algorithms with their SSH names |
| Insecure configuration | `tls.Config{InsecureSkipVerify: true}` (also as an assignment), `ssh.InsecureIgnoreHostKey()` |

### Parameters from the arguments

The name of a package or function rarely says everything: `aes.NewCipher`
is AES-128, -192 or -256 depending on the key, and `cipher.NewGCM` is
AES-GCM only if its block is AES. The scanner reads the arguments of each
call, in the same file:

| The code | Reported |
| --- | --- |
| `key := make([]byte, 32)` … `aes.NewCipher(key)` … `cipher.NewGCM(block)` | `AES-256-GCM` (one asset: the cipher is folded into the mode) |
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

Import names are resolved as Go resolves them: an alias
(`stdaes "crypto/aes"`) is followed, a local variable that shadows a package
name is not mistaken for the package, and dot imports are read.

## Where the knowledge comes from

Only from official sources, pinned to a version and checked by a program:

| What | Source | Version |
| --- | --- | --- |
| Which identifiers exist, their documentation, the notices quoted | Go standard library, read with `go/doc` | go1.27.4 |
| The same for the extended packages | [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) | v0.59.0 |
| TLS cipher suites: IANA identifier, TLS versions, insecure or not | `crypto/tls.CipherSuites()` and `crypto/tls.InsecureCipherSuites()` | go1.27.4 |
| SSH algorithm names and which are insecure | the constants of `golang.org/x/crypto/ssh` and `ssh.InsecureAlgorithms()` | v0.59.0 |
| Field names and allowed values (primitive, mode, padding, function, protocol type) | CycloneDX JSON schemas | 1.6.1 and 1.7 |
| Algorithm families and elliptic-curve identifiers | CycloneDX 1.7 cryptography registry (`cryptography-defs.schema.json`) | 1.7 |

All of it is compiled into the catalogue
[`cryptography/catalog.json`](../cryptography/catalog.json), which is embedded in
the binary: scanning needs no network access. What is written by hand is
[`scripts/cryptography/mapping.json`](../scripts/cryptography/mapping.json):
which algorithm each identifier names (that `aes.NewCipher` is AES and
`cipher.NewGCM` is the GCM mode). The generator refuses to write the
catalogue unless:

- every public package of `crypto/...` and `golang.org/x/crypto/...` is mapped
  or excluded with a reason (`crypto/subtle`, for instance, names no
  algorithm);
- every mapped identifier exists in that version;
- every value is allowed by both CycloneDX schemas or by the registry;
- every TLS cipher suite and every SSH algorithm constant is mapped, and an
  SSH identifier equals the constant's value;
- every hand-written notice is a sentence that appears in the identifier's
  documentation.

The CycloneDX schemas used for these checks are in
[`cryptography/testdata/cyclonedx`](../cryptography/testdata/cyclonedx), copied
from [CycloneDX/specification](https://github.com/CycloneDX/specification)
at tags 1.6.1 and 1.7.

## Status: broken, insecure, deprecated

The scanner does not have opinions of its own about which algorithms are
weak. A status is set only when the Go documentation says so, and the
sentence is quoted with its source in the output and in the CBOM.

| Status | When | Example |
| --- | --- | --- |
| `broken` | The package or identifier documentation says it "is cryptographically broken" | `crypto/md5`, `crypto/sha1`, `crypto/des`, `crypto/rc4`, `tls.VersionSSL30` |
| `insecure` | `tls.InsecureCipherSuites()` or `ssh.InsecureAlgorithms()` lists it, or the documentation warns against it | `TLS_RSA_WITH_RC4_128_SHA`, SSH `aes128-cbc`, `InsecureSkipVerify: true`, `ssh.InsecureIgnoreHostKey` |
| `deprecated` | A `Deprecated:` paragraph | `crypto/dsa`, `cipher.NewCFBEncrypter`, `x509.EncryptPEMBlock`, `golang.org/x/crypto/blowfish` |

When an asset has several notices the worst one is its status (broken, then
insecure, then deprecated). A notice carries over where the weakness does:
3DES-OFB has both DES's "broken" and the OFB mode's "deprecated", and a
signature with SHA-1 (`RSA-PKCS1-1.5-SHA-1`, `x509.SHA1WithRSA`) takes
SHA-1's notice. HMAC-SHA-1 and RSA-OAEP-SHA-1 do not, because they do not
rely on the collision resistance that SHA-1 lacks; the catalogue says for
each algorithm which of its inputs it inherits from.

No status is not a clean bill of health. Go does not deprecate TLS 1.0 and
1.1, for instance (RFC 8996 does), so `TLS 1.0` is reported without one. The
status answers "what does the Go project say about this", nothing more.

## Quantum: vulnerable, hybrid, resistant

| Value | Meaning | `nistQuantumSecurityLevel` |
| --- | --- | --- |
| `vulnerable` | Classical public-key cryptography, based on factoring or discrete logarithms (RSA, DSA, ECDSA, Ed25519, ECDH, X25519): a large enough quantum computer running Shor's algorithm breaks it | 0 |
| `hybrid` | A classical and a post-quantum key exchange combined (X25519MLKEM768, mlkem768x25519-sha256): secure if either holds | the post-quantum part's |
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
| `protocolProperties.type`, `version`, `cipherSuites` | `tls`, `1.2`, the suite with its IANA identifiers (`0xC0`, `0x2F`) |
| `evidence.occurrences` | every use: file, line, offset and Go identifier |

What CycloneDX has no field for goes in properties named `soleex:cryptography:*`:
`status`, each `notice` (status, quoted sentence, source), `quantum`, the
protocol's own `identifier` (`aes256-gcm@openssh.com`) and `tls-versions`. The
metadata records the scanned software as the BOM's component (which
`provides` every asset), the tool, and the catalogue's sources.

The same algorithm used with different notices or identifiers is a separate
asset: AES-128-CBC in `crypto/cipher` and SSH's `aes128-cbc`, which SSH
lists as insecure, are two components. The `bom-ref` of an asset is derived
from its properties, so it stays the same from one scan to the next.

To check a BOM against the schemas:

```bash
pip install -r scripts/cryptography/requirements.txt
python3 scripts/cryptography/validate_cbom.py cbom.json
```

### Other output

`-json assets.json` writes the assets with every occurrence and the
catalogue's sources, in the scanner's own format. In Go, the
[`cryptography`](../cryptography) package does the same: `Scanner.ScanFile` and
`ScanSource` return findings, `Group` merges them into assets, and `CBOM`
writes the BOM.

## Tried on real code

Four modules that use a lot of cryptography, scanned in December 2026 and
the asset lists reviewed by hand:

| Module | Go files | Uses | Assets | What the review found |
| --- | ---: | ---: | ---: | --- |
| `github.com/golang-jwt/jwt/v5` v5.4.0 | 27 | 80 | 11 | HMAC, RSA PKCS #1 v1.5 and PSS, ECDSA, Ed25519; `x509.DecryptPEMBlock` reported as deprecated. The hash of each signing method is a struct field, so the signatures are reported without it |
| `github.com/go-jose/go-jose/v4` v4.1.9 | 44 | 247 | 30 | RSA-OAEP-SHA-1 and -SHA-256, ECDSA-P-256/384/521, ML-DSA-44/65/87, PBKDF2; `rsa.EncryptPKCS1v15` deprecated; SHA-1 broken. The AES-CBC of JWE builds the block in another function, so it is reported as `CBC` |
| `github.com/minio/minio-go/v7` v7.4.1 | 107 | 27 | 9 | MD5 and SHA-1 (broken), HMAC-SHA-1 and -SHA-256 (S3 signatures), Argon2id, TLS 1.2 |
| `golang.org/x/crypto` v0.59.0, `ssh/...` | 33 | 345 | 65 | Every SSH algorithm by its SSH name, `ssh-rsa` insecure, ML-KEM-768, the deprecated `elliptic.Marshal` |

The asset lists, and 28 occurrences picked at random and compared with their
source lines, showed no wrong name and nothing reported that is not a use of
the cryptography packages. Where the scanner fell short it was on
parameters: a key size, hash or block cipher passed in from another function
leaves the asset with its general name. An algorithm a library builds itself
from primitives is reported as those primitives: go-jose's AES key wrap
appears as `AES`.

## Limits

- **Go only, and only the official packages.** Cryptography from third-party
  Go libraries, from C code through cgo, or from assembly is not seen. A
  program that implements an algorithm itself is not detected either.
- **One file at a time, without types.** Parameters are followed within a
  file. A key size, hash or block cipher that comes from another function,
  another file, a struct field or a configuration file is not, and the asset
  keeps its general name. A method on a returned value
  (`ecdh.X25519().GenerateKey(...)`) is not linked to the algorithm.
- **Code that is present, not code that runs.** Every use in the scanned
  files is reported, including code that is never called. Build tags are not
  evaluated.
- **Defaults are not reported.** A `tls.Config` without `CipherSuites`
  uses Go's default suites, which depend on the Go version; the scanner
  reports the explicit settings only.
- **The random number generator is reported at every use** of
  `crypto/rand` (`CSPRNG`), which is noisy in key-generation code.
- **Certificates and keys in files** (PEM, DER, keystores) are not read; the
  scanner reads Go source code only.
- **Statuses are Go's.** See [above](#status-broken-insecure-deprecated):
  no status does not mean "approved".

## Updating the catalogue

The catalogue is generated by
[`scripts/cryptography`](../scripts/cryptography/README.md), a separate Go
module, because it needs the latest Go and `golang.org/x/crypto` while the
main module needs neither. Its `toolchain` line makes the `go` command fetch
the pinned Go release.

```bash
go -C scripts/cryptography run . -check   # does catalog.json match the sources?
go -C scripts/cryptography run .          # rewrite it
```

To move to a new Go or `golang.org/x/crypto` release, change `pinnedGo` in
`main.go` and the versions in `go.mod`, run the generator, and map whatever
it reports as new. CI runs `-check` on every change.
