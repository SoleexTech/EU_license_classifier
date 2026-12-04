# Cryptography catalogue

Builds [`cryptography/catalog.json`](../../cryptography/catalog.json), the
catalogue that tells the cryptography scanner which algorithm each identifier of the
official Go cryptography packages names. How the scanner uses it is explained
in [docs/cryptography.md](../../docs/cryptography.md).

| File | What it is |
| --- | --- |
| `main.go` | The generator. It reads the documentation of the Go standard library (`pinnedGo`) and of `golang.org/x/crypto` (the version in `go.mod`) with `go/doc`, combines it with `mapping.json`, checks the result and writes the catalogue |
| `mapping.json` | Written by hand: which algorithm each package and identifier names, which arguments carry a parameter (key size, hash, curve, block cipher), and which packages are excluded and why |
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
- a TLS cipher suite or an SSH algorithm constant is not mapped, or an SSH
  identifier differs from the constant's value;
- a hand-written notice is not a sentence of the identifier's documentation.

## Moving to a new release

1. Change `pinnedGo` in `main.go`, and the `toolchain` line and the
   `golang.org/x/crypto` version in `go.mod` (`go get golang.org/x/crypto@vX`).
2. Run `go -C scripts/cryptography run .` and map every new package or
   identifier it reports.
3. Run `go test ./cryptography ./cmd/identify_cryptography`, review the change in
   `catalog.json`, and note it in the changelog.
