# Cryptography catalogue

Builds [`cryptography/catalog.json`](../../cryptography/catalog.json), the
catalogue that tells the cryptography scanner which algorithm each identifier of the
official Go cryptography packages names. How the scanner uses it is explained
in [docs/cryptography.md](../../docs/cryptography.md).

| File | What it is |
| --- | --- |
| `main.go` | The generator. It reads the documentation of the Go standard library (`pinnedGo`) and of `golang.org/x/crypto` (the version in `go.mod`) with `go/doc`, combines it with `mapping.json`, checks the result and writes the catalogue |
| `mapping.json` | Written by hand: which algorithm each package and identifier names, which arguments carry a parameter (key size, hash, curve, block cipher), the notices the generator does not find by itself, and which packages are excluded and why |
| `go.mod` | A module of its own, so that the main module needs neither the latest Go nor `golang.org/x/crypto`. Its `toolchain` line makes the `go` command fetch the pinned Go release |
| `validate_cbom.py` | Checks a CycloneDX BOM against the official 1.6.1 or 1.7 schema in [`cryptography/testdata/cyclonedx`](../../cryptography/testdata/cyclonedx) |
| `requirements.txt` | The Python packages `validate_cbom.py` needs |

Run from the repository root:

```bash
go -C scripts/cryptography run . -check
```

```bash
go -C scripts/cryptography run .
```

```bash
pip install -r scripts/cryptography/requirements.txt
python3 scripts/cryptography/validate_cbom.py cbom.json
```

`-check` compares instead of writing and fails if the catalogue is out of
date. The generator stops, listing every problem, when:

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
- an entry inherits notices from an argument that is not a hash or a block
  cipher;
- a notice written in `mapping.json` does not pass the checks below.

## Notices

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

## Moving to a new release

1. Change `pinnedGo` in `main.go`, and the `toolchain` line and the
   `golang.org/x/crypto` version in `go.mod` (`go get golang.org/x/crypto@vX`).
2. Run `go -C scripts/cryptography run .` and map every new package or
   identifier it reports.
3. Run `go test ./cryptography ./cmd/identify_cryptography`, review the change in
   `catalog.json`, and note it in the changelog.
