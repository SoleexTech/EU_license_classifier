# Cryptography catalogues

Builds the catalogues in [`cryptography/catalog`](../../cryptography/catalog):
one file for each language the cryptography scanner reads. A catalogue tells
the scanner which algorithm each identifier of that language's official
cryptography libraries names. How the scanner uses it is explained in
[docs/cryptography.md](../../docs/cryptography.md).

| Catalogue | Built from | Written by hand |
| --- | --- | --- |
| `go.json` | The documentation of the Go standard library and of `golang.org/x/crypto`, read with `go/doc` | `mapping.json` |
| `python.json` | The documentation pages of CPython and of pyca/cryptography, pinned by URL and SHA-256 | `languages/python.json`, `algorithms.json` |

| File | What it is |
| --- | --- |
| `main.go` | The generator, and what is specific to Go. It reads the documentation of the Go standard library (`pinnedGo`) and of `golang.org/x/crypto` (the version in `go.mod`), combines it with `mapping.json`, checks the result and writes `go.json` |
| `mapping.json` | Go, written by hand: which algorithm each package and identifier names, which arguments carry a parameter (key size, hash, curve, block cipher), the notices the generator does not find by itself, and which packages are excluded and why |
| `documented.go` | The part for every other language: it downloads the pinned pages, checks their SHA-256, reads them and combines them with the language's mapping |
| `rst.go` | Reads a reStructuredText page: the modules, the names each one declares with their parameters, and the text of each |
| `algorithms.json` | Written by hand: each algorithm described once (name, primitive, mode, padding, family, curve, quantum value), for every language but Go to refer to |
| `languages/python.json` | Python, written by hand: the pinned pages, and for each documented name the algorithm it is, the parameters that carry a key size, hash, curve or cipher, and the notices with the sentences they quote |
| `go.mod` | A module of its own, so that the main module needs neither the latest Go nor `golang.org/x/crypto`. Its `toolchain` line makes the `go` command fetch the pinned Go release |

Run from the repository root:

```bash
go -C scripts/cryptography run . -check
```

```bash
go -C scripts/cryptography run .
```

```bash
go -C scripts/cryptography test .
```

`-check` compares instead of writing and fails if a catalogue is out of
date. The pages of the documented languages are downloaded once and kept in
the user's cache directory; `-documents DIR` names another directory. A page
is used only when its SHA-256 is the one in the mapping, whether it comes
from the cache or from the network.

## Go

The generator stops, listing every problem, when:

- a public package of `crypto/...` or `golang.org/x/crypto/...` is neither
  mapped nor excluded;
- a mapped identifier does not exist in the pinned version;
- a primitive, mode, padding, function or protocol type is not allowed by
  both CycloneDX schemas, or a family or curve is not in the CycloneDX 1.7
  cryptography registry;
- a name has a placeholder (`{hash}`) that no argument fills;
- a TLS cipher suite constant is in neither list `crypto/tls` returns, or is
  mapped by hand (the suites are generated from those lists);
- an SSH algorithm constant is not mapped, or its identifier differs from the
  constant's value;
- an entry inherits notices from an argument that is not a hash, a block
  cipher or a curve;
- a notice written in `mapping.json` does not pass the checks below.

### Notices

Notices come from the documentation only. The generator finds these by
itself:

- the first sentence of a `Deprecated:` paragraph, of a package or of an
  identifier;
- the sentence of a package's documentation with "is cryptographically
  broken";
- the cipher suites `crypto/tls.InsecureCipherSuites()` lists;
- the algorithms `golang.org/x/crypto/ssh.InsecureAlgorithms()` lists.

For a constant or a variable it reads the comment of the declaration, the
comment above its line and the comment at the end of its line.

When the documentation warns in other words, write the notice in
`mapping.json` with `"status"` and `"quote"`. The generator refuses it
unless:

- both are there;
- the status is `broken`, `insecure` or `deprecated`;
- the quote is one or more whole sentences of the documentation. For an
  identifier that is its own documentation or its package's; for a package
  default, the package's; for a struct field, the field's.

`"statusFrom"` copies the notices of another package or identifier
(`"statusFrom": ["crypto/sha1"]`).

## Every other language

A language whose documentation is not Go documentation has a mapping in
`languages/<language>.json`:

```json
{
  "language": "python",
  "sources": {
    "cpython": {"version": "v3.15.3", "url": "https://raw.githubusercontent.com/python/cpython/v3.15.3/Doc/library/", "contents": "crypto.rst"},
    "pyca/cryptography": {"version": "51.0.1", "url": "https://raw.githubusercontent.com/pyca/cryptography/51.0.1/docs/", "contents": "index.rst"}
  },
  "documents": {
    "cpython": {"crypto.rst": "b7d45eb2...", "hashlib.rst": "5ade4bfe..."}
  },
  "omitted": {
    "pyca/cryptography": {"faq.rst": "about the project; names no algorithm"}
  },
  "excluded": {"cryptography.exceptions": "exceptions name no algorithm"},
  "unread": {"nacl": "PyNaCl"},
  "names": {"hash": {"module": "hashlib", "names": ["md5", "sha256"]}},
  "modules": {
    "hashlib": {
      "source": "cpython",
      "skipped": ["algorithms_available"],
      "symbols": {
        "new": {"is": "Hash", "functions": ["digest"], "params": {"variant": "name"}, "tables": {"variant": "hash"}},
        "md5": {"is": "MD5", "functions": ["digest"], "notices": [
          {"status": "insecure", "quote": "Some algorithms have known hash collision weaknesses (including MD5 and SHA1)."}
        ]}
      }
    }
  }
}
```

| Field | Meaning |
| --- | --- |
| `sources` | The official documentation: a version, a URL that holds that version, and in `contents` the page to start from. Its tables of contents (`toctree`), and those of the pages they list, lead to every page to decide on |
| `documents` | The pages read, by source, each with its SHA-256. A page that no table of contents lists can be read too: for CPython, `contents` is the chapter on cryptography, and `ssl` and `os` are in other chapters |
| `omitted` | The pages that a table of contents lists and that are not read, by source, each with the reason. The pages below such a page are left out with it |
| `excluded` | Documented modules that name no algorithm, each with the reason |
| `unread` | Other libraries for cryptography: the name a program imports, and its project on PyPI. A strict scan names the files that import one. List a library when its purpose is cryptography: hashing, encryption, signatures, keys, signed or encrypted tokens and messages, or SSH and TLS. Leave out one that only uses cryptography inside. Check the name in the files of the project's own package |
| `names` | Tables of the names a string argument can have (`hashlib.new("sha256")`). Each name is a mapped identifier of the module |
| `modules` | The mapped modules. `skipped` lists the documented names that name no algorithm. When an attribute of a class is mapped (`KEM.X25519`), each attribute of that class is mapped or skipped as well; `rest` gives one reason for all the names not mapped; `notices` holds for every identifier of the module |
| `is` | The algorithm, by its key in `algorithms.json` |
| `functions` | The CycloneDX functions of the identifier (`digest`, `encrypt`, `keygen`, ...) |
| `params` | Which parameter carries what: `bits` (a key size), `keyBytes` (a key, whose length gives the size), `hash`, `curve`, `block` (a block cipher), `mode`, `variant`, `length` (the call returns that many bytes). The value is the parameter's name in the documented signature; the generator works out its position |
| `tables` | The table of `names` to look a string argument up in |
| `bits` | The key sizes the algorithm allows, when the documentation lists them |
| `inherit` | The arguments whose notices carry over: `hash`, `block` or `curve` |
| `notices` | Each with a `status`, the `quote`, and `from` when the sentence is in the documentation of another name or module |
| `doubleKey` | For a mode of operation whose key is two keys of its block cipher (XTS): the sentences of the name's documentation that say so. `bits` then lists the cipher sizes the mode takes. The scanner halves the key size: a key of 256 bits is `AES-128-XTS` |

A quote must be one or more whole sentences of the text of the name itself,
or of the text of its module that belongs to no name. A sentence about
another name does not count: say where it is with `from`.

The generator stops, listing every problem, when:

- a page cannot be downloaded, or its SHA-256 is not the one recorded;
- the URL of a source does not hold its version;
- a page that a table of contents lists is neither read nor left out with a
  reason, or a page that is left out is read or not listed;
- a module the pages document is neither mapped nor excluded, or a mapped or
  excluded module is not documented;
- a name a mapped module declares is neither mapped nor skipped, or a mapped
  or skipped name is not declared;
- an `unread` library has no project, has a dot in its name, or is one that
  the pages document;
- an identifier names an algorithm that `algorithms.json` does not have, or
  a parameter that the documented signature does not have;
- an algorithm of `algorithms.json` is not used, or has the name of an
  algorithm of the Go catalogue with another primitive or asset type;
- a value is not allowed by the CycloneDX schemas or the registry, as for Go;
- a notice has no valid status, or its quote is not one or more whole
  sentences of the documentation.

No notice is found automatically for these languages: each one is stated in
the mapping, and checked. Use these words for the status:

- `insecure` when the documentation states a security weakness (weak,
  attacks, validation turned off);
- `deprecated` when it says deprecated, legacy, discouraged or not
  recommended without stating a weakness;
- `broken` only when the documentation says the algorithm is broken.

## Adding a language

1. Find the official documentation in a form that can be pinned: a tagged
   release in the publisher's repository. Write
   `languages/<language>.json` with the pages and their SHA-256.
2. Map every documented module and name, or leave it out with a reason, and
   do the same for every page. The generator lists what is missing. Describe an algorithm in
   `algorithms.json` only if it is not there yet.
3. Run the generator. It writes `cryptography/catalog/<language>.json`.
4. Add the reader of the language to the `cryptography` package
   ([docs/architecture.md](../../docs/architecture.md#adding-a-language-to-the-cryptography-scanner)).

## Moving to a new release

Go:

1. Change `pinnedGo` in `main.go`, and the `toolchain` line and the
   `golang.org/x/crypto` version in `go.mod` (`go get golang.org/x/crypto@vX`).
2. Run `go -C scripts/cryptography run .` and map every new package or
   identifier it reports.

Another language:

1. Change the version and the URL of the source in
   `languages/<language>.json`.
2. Run the generator. It names each page whose SHA-256 changed. Read what
   changed in the page, record the new SHA-256, and decide on every new page
   and name the generator reports.

Then run `go test ./cryptography ./cmd/identify_cryptography`, review the
change in the catalogue, and note it in the changelog.
