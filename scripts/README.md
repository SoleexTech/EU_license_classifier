# Scripts

Tools that are not part of the Go build, one folder per job. Run them from
the repository root.

| Folder | Script | What it does |
| --- | --- | --- |
| [`corpus/`](corpus) | `fetch_corpus.py` | Re-downloads every text this fork added to `corpus/` and records its SHA-256 in `corpus/provenance.json`; `--check` compares instead of writing (the weekly drift check) |
| [`licensetype/`](licensetype) | `build_license_types.py` | Builds `licensetype/licenses.json` from the SPDX License List, ScanCode LicenseDB and choosealicense.com; `--check` compares |
| [`evaluation/`](evaluation) | `evaluate_aggregate.py`, `lcref/` | Measures detection across a whole product against declared licenses and a second detector ([docs/reliability.md](../docs/reliability.md)); `lcref` is a separate Go module |
| [`ci/`](ci) | `test_report.py` | Turns `go test -json` output into a readable log and a Markdown summary |
| [`cryptocatalog/`](cryptocatalog) | `main.go`, `validate_cbom.py` | Builds `cryptoscan/catalog.json` from the Go standard library, `golang.org/x/crypto` and the CycloneDX schemas; `-check` compares. `validate_cbom.py` checks a CBOM against the CycloneDX schema ([cryptocatalog/README.md](cryptocatalog/README.md)); `main.go` is a separate Go module |
| [`brand/`](brand) | `build_brand_assets.py` | Draws the README banner, diagrams, footer and social card in `.github/assets/`; `--check` compares ([brand/README.md](brand/README.md)) |

```bash
python3 scripts/corpus/fetch_corpus.py --check
python3 scripts/licensetype/build_license_types.py --check
go -C scripts/cryptocatalog run . -check
go test -json ./... | python3 scripts/ci/test_report.py - --log test.log --summary summary.md
pip install -r scripts/brand/requirements.txt && python3 scripts/brand/build_brand_assets.py
```
