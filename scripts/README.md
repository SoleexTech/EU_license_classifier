# Scripts

Tools that are not part of the Go build, one folder per job. Run them from
the repository root. Three scripts that check what the commands ship are in
this folder itself.

| Folder | Script | What it does |
| --- | --- | --- |
| [`corpus/`](corpus) | `fetch_corpus.py` | Re-downloads every text this fork added to `corpus/` and records its SHA-256 in `corpus/provenance.json`; `--check` compares instead of writing (the weekly drift check) |
| [`licensetype/`](licensetype) | `build_license_types.py` | Builds `licensetype/licenses.json` from the SPDX License List, ScanCode LicenseDB and choosealicense.com; `--check` compares |
| [`evaluation/`](evaluation) | `evaluate_aggregate.py`, `lcref/` | Measures detection across a whole product against declared licenses and a second detector ([docs/reliability.md](../docs/reliability.md)); `lcref` is a separate Go module |
| [`ci/`](ci) | `test_report.py` | Turns `go test -json` output into a readable log and a Markdown summary |
| [`cryptography/`](cryptography) | `main.go`, `mapping.json`, `documented.go`, `rst.go`, `algorithms.json`, `languages/` | Builds the catalogues in `cryptography/catalog`, one for each language the scanner reads: `go.json` from the Go standard library and `golang.org/x/crypto`, `python.json` from the documentation of CPython and pyca/cryptography pinned by URL and SHA-256, both checked against the CycloneDX schemas; `-check` compares ([cryptography/README.md](cryptography/README.md)); a separate Go module |
| [`modellicense/`](modellicense) | `main.go`, `sources.json`, `conditions.json` | Builds `modellicense/catalog.json`: the Hugging Face Hub's license labels mapped to SPDX identifiers, and the fingerprint and conditions of each custom model license, from sources pinned by URL and SHA-256; `-check` compares ([modellicense/README.md](modellicense/README.md)); a separate Go module |
| [`cyclonedx/`](cyclonedx) | `validate_bom.py` | Checks a CBOM of `identify_cryptography` or a model BOM of `identify_model_license` against the official CycloneDX schema of its version ([cyclonedx/README.md](cyclonedx/README.md)) |
| here | `check_scan_schema.py` | Checks the reports of `eu-classifier scan` against the schema that the command embeds, and that the schema refuses reports that contradict themselves ([docs/repository-scan.md](../docs/repository-scan.md)) |
| here | `build_preview_wheel.py`, `check_preview_wheel.py`, `test_preview_versions.py` | Build the Linux x86-64 preview wheel with the four commands, then install it without network access and run the commands without Go; the last one tests the list of preview versions |
| [`brand/`](brand) | `build_brand_assets.py`, `scene3d.py`, `blender3d.py` | Draw the README banner, diagrams and social card (SVG; `--check` compares) and the 3D overview and footer (4K WebP) in `.github/assets/` ([brand/README.md](brand/README.md)) |

```bash
python3 scripts/corpus/fetch_corpus.py --check
python3 scripts/licensetype/build_license_types.py --check
go -C scripts/cryptography run . -check
go -C scripts/modellicense run . -check
pip install -r scripts/cyclonedx/requirements.txt && python3 scripts/cyclonedx/validate_bom.py cbom.json model-bom.json
go test -json ./... | python3 scripts/ci/test_report.py - --log test.log --summary summary.md
go build -o eu-classifier ./cmd/eu-classifier && python3 scripts/check_scan_schema.py ./eu-classifier
python3 scripts/test_preview_versions.py
pip install wheel==0.48.0 && python3 scripts/build_preview_wheel.py && python3 scripts/check_preview_wheel.py eu_license_classifier_preview-*.whl
pip install -r scripts/brand/requirements.txt && python3 scripts/brand/build_brand_assets.py
```
