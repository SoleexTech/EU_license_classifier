# Mixed-language repository scans

Run the compiled command from a directory outside the project. Python users can
install the Linux x86-64 preview wheel with `python -m pip install --no-index
./eu_license_classifier_preview-0.1.1.dev26-py3-none-linux_x86_64.whl`.
The wheel includes command-line executables. Go is needed only for a source build.

```sh
eu-classifier scan ./project --strict --json report.json
eu-classifier schema > report.schema.json
```

The scan uses strict checks by default. Omit `--json` to print JSON to stdout.

For Python, `complete` means the scanner finished its supported checks
without detecting a coverage gap. It cannot certify every dependency or
runtime call. A file that imports a library for cryptography that is not
read, such as PyCryptodome or PyJWT, produces
`CRYPTOGRAPHY_UNSUPPORTED_LIBRARY` and exit 5. A recognized PyCryptodome
`AES.new` call adds `CRYPTOGRAPHY_UNSUPPORTED_CALL`. Supported findings
remain in the report. An optional boolean `usedforsecurity` on each
`hashlib` occurrence records the literal keyword supplied by the caller.
It leaves the algorithm's warnings unchanged. Use the accompanying
schema when validating this preview's reports.
A named destination must be new: the command checks that before it scans.
Keep outputs outside the input directory
so later scans do not read previously exported evidence. Use `--tests` to
include test files in cryptography analysis.

## Architecture

```mermaid
flowchart TD
    Root[Repository] --> Discover[Regular files]
    Root --> Stores[Model folders and stores]
    Discover --> Text[License texts and SPDX]
    Discover --> Lang{Source language}
    Lang --> Go[Go parser]
    Lang --> Py[Python reader]
    Lang --> Gap[Unsupported source diagnostic]
    Go --> Group[Group algorithms and preserve locations]
    Py --> Group
    Stores --> Models[Model evidence and review flags]
    Text --> Report[Versioned repository report]
    Group --> Report
    Gap --> Report
    Models --> Report
    Report --> JSON[JSON and exit status]
```

A single file can supply license evidence and cryptography references. File
counts overlap. The model reader retains its own traversal and storage rules.
A package dependency graph, direct Python API, and Rust, C and C++ source
readers are future work.

## Report contract

[JSON Schema v2](../cmd/eu-classifier/report.schema.json) uses Draft 2020-12.
Starting with dev25, every combined report has `schema_version: 2`,
including reports without Python files. Update validators before upgrading
the CLI. Route archived v1 reports to their matching schema. Dev24 added
the optional `usedforsecurity` boolean while still emitting version 1,
so use the [dev24 schema](https://github.com/SoleexTech/EU_license_classifier/blob/7362a02b3f288b5684bdfae86506598c09559311/cmd/eu-classifier/report.schema.json)
for those reports. Older validators can reject this field.

The command embeds this schema for offline use. The outer envelope is versioned.
The schema checks the envelope, scanner states, core evidence fields and
source locations. It permits additional domain-specific model and algorithm
fields. It cannot prove the evidence is correct or recompute all counts.

| Exit | Report status | How to handle it |
| --- | --- | --- |
| 0 | complete | Read the findings. Check your own policy. |
| 1 | failed, or no report | No inputs analyzed, invalid root, or operational error. |
| 2 | no report | Correct the command arguments. |
| 3 | complete | Evidence needs review. |
| 5 | partial | Retain usable findings and review the coverage gaps. |

Each section has a `scan` object with `scan_status`, `analyzed`, `needs_review`
and `diagnostics`. A section with no eligible input has status `no_input` and
does not by itself block another scanner. When every section has no input the
overall scan fails. Missing input directories and output errors can prevent
report creation. Never read a previous report after a failed write.

License analysis checks text and headers. Cryptography analysis supports Go
and Python. Common unsupported source extensions raise a diagnostic. Discovery
is heuristic. Hidden subdirectories are excluded from the shared walk. So are
files that are not regular files, such as pipes and devices. Text and source
reads have a 16 MiB limit per file.

A symbolic link to a file of the scanned directory is read. A source file
that a link also leads to is read once. If a link and its target name
different supported languages, the directory scan uses the target's name
and its usual inclusion rules. For example, `a.go` pointing to `z.py`
leaves the Python reader responsible for `z.py`. A link that leads out of the
directory, or nowhere, is not followed: the report is about this directory.
Such a link is an `INPUT_UNREADABLE` diagnostic. A link to a directory
inside the scanned directory is not followed. Its files are scanned where
they are.

The standalone and combined scans use the same model inventory. A plain
README and a software license alone do not identify a model. A weight
filename alone cannot extend that license to nested weights. A pipeline
needs a valid [component entry](model-licenses.md) in `model_index.json`
to group weights in a named child directory, beside a card declaring a
license or base model or beside its own terms. Only models without an
index can group [recognized exports](model-licenses.md) in `onnx/`,
`openvino/` or `gguf/`. This includes ONNX-only downloads with a
declared card. The scanner also recognizes explicit Sentence Transformers
modules and the standard Core ML package and compiled model layouts.
An unreadable card alongside weights, terms or
an index stays visible for review.

A nested standard license such as `vendor/lib/LICENSE` stays in the
inventory. Without explicit model scope it cannot clear unlicensed
weights or become their concluded license in CycloneDX. This rule
applies across languages. For example, `LICENSE-model-server` stays
ambiguous, while `LICENSE-MODEL` explicitly names the model.

Discovery searches 64 levels below the root. Within a model, evidence
collection includes terms up to four levels down even without a card.
Discovery continues beyond that boundary. Skipping terms beyond the
evidence limit or a visible directory beyond the discovery limit produces
`MODEL_SCAN_ERROR` and makes coverage incomplete.

The report names every file by its path below the scanned directory. It does
not record where the scan ran. Review exported reports before sharing:
a diagnostic can quote text from a file.

See [strict evidence rules](strict-scans.md) for parsing limitations, including
formatted strings. Individual commands continue to provide specialized options
such as profiles and CycloneDX output.

## Build the Python preview

From the repository root, run `python -m pip install wheel` and then
`python scripts/build_preview_wheel.py`. The build machine needs Go.
It produces a Linux x86-64 wheel in the current directory. Move it outside
the scanned tree. The files in the wheel carry the date of the last commit,
or of `SOURCE_DATE_EPOCH` when it is set, so two builds of one commit with
the same Go release give the same file. Install it in a fresh Python environment to get all four
commands. No Go installation or network connection is needed at scan time.
The wheel provides command-line tools only. It is not a published PyPI release.

## Versioning

The next patch after `0.1.0` is `0.1.1`, followed by `0.1.2`. A development
wheel such as `0.1.1.dev26` sorts after `0.1.0` and before `0.1.1`.
For each new preview, append its version to
[the preview history](../scripts/preview_versions.txt) and update the
installation examples here and in the README. Keep the counter increasing
across patches. When a patch ships, the last preview stays in the history.
The next preview targets the following patch. Rebuilds of unchanged code
keep their version. Advance the counter before distributing changed code.

## Local verification

```sh
go test ./...
go build -o eu-classifier ./cmd/eu-classifier
python -m pip install -r scripts/cyclonedx/requirements.txt
python scripts/check_scan_schema.py ./eu-classifier
python -m pip install wheel==0.48.0
python scripts/build_preview_wheel.py
python scripts/check_preview_wheel.py eu_license_classifier_preview-*.whl
```

The validation script compares the embedded schema with its source, checks
real mixed-language and model reports, and rejects deliberately inconsistent
reports. Python dependencies for this check are unnecessary for normal scans.
The last script checks a fresh install and an upgrade from the previous
version. Pass the previous wheel as a second argument to test the real
artifact. Otherwise the upgrade uses a temporary wheel with placeholder
commands for that version. The script installs the wheels offline and runs
the four commands with no Go on the path. It checks both license reports
against the source catalogue, including exceptions paired with GPL-2.0-only,
mixed expressions, network obligations and review diagnostics.

### Reproduce the mixed-language checks

The offline wheel test uses small local examples. For a larger manual check,
use a clean directory for each of the following source snapshots. Copy files
with their original relative paths. No dependencies from either project
need to be installed.

- [Tink v1.7.0](https://github.com/tink-crypto/tink/tree/27b061bb9ed1af1a6f538410bff443290e427e66).
  Include the root `LICENSE` and every `.go` and `.py` file. With tests
  enabled, preview dev11 analyzed 345 Go files and 194 Python files. It
  identified Apache-2.0 in the license and all 539 source headers. All
  cryptography occurrences came from Go. A file count measures files read,
  not recognition of every API used by a project.
- [Boulder](https://github.com/letsencrypt/boulder/tree/68d322b22ccc1a65fc4a1a1bf7e60ec19c109e57).
  Include `start.py` and every `.go` and `.py` file under `test/`. With tests
  enabled, 59 Go files and 10 Python files are analyzed. The Go file in
  `testdata` remains excluded from cryptography analysis. Expect one
  RSA-2048 asset with occurrences in [Python](https://github.com/letsencrypt/boulder/blob/68d322b22ccc1a65fc4a1a1bf7e60ec19c109e57/test/chisel2.py#L47)
  and [Go](https://github.com/letsencrypt/boulder/blob/68d322b22ccc1a65fc4a1a1bf7e60ec19c109e57/test/integration/key_rollover_test.go#L35).

Run from outside each snapshot with a fresh output directory.

```sh
eu-classifier scan --tests ./snapshot > combined.json
identify_cryptography -strict -tests -json crypto.json ./snapshot
identify_license -strict -headers -json licenses.json ./snapshot
```

Compare paths relative to the snapshot root. Compare the license findings
and cryptography assets, including occurrence locations. Repeat without
the test flags to verify the default file selection.
