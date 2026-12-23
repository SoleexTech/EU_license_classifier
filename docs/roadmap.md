<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Roadmap</sub>

# Roadmap

The software license milestones follow the [pipeline](architecture.md).
The scanner milestones cover source analysis, distribution and model
licenses. Checked items are complete on the main branch. Work under review
stays open until it lands there.

| Milestone | Scope | Status |
| --- | --- | --- |
| [M0 · Fork and EU corpus](#m0-fork-and-eu-corpus) | this repository | ✅ Done |
| [M1 · Detection gaps](#m1-detection-gaps-in-this-repository) | this repository | 🚧 Next |
| [M2 · Statements and tags](#m2-statements-and-tags-pipeline-stage-1) | pipeline stage 1 | 🚧 Tags done |
| [M3 · Curation](#m3-curation-pipeline-stage-3) | pipeline stage 3 | 📋 Planned |
| [M4 · EU compatibility and policy](#m4-eu-compatibility-and-policy-pipeline-stage-4) | pipeline stage 4 | 📋 Planned |
| [M5 · Reporting](#m5-reporting-pipeline-stage-5) | pipeline stage 5 | 📋 Planned |
| [C1 · Cryptography inventory](#c1-cryptography-inventory) | this repository | Go on main, Python in review |
| [L1 · Model licenses](#l1-model-licenses) | existing on-disk inventory | ✅ Done |
| [Python release plan](#python-release-plan) | accuracy, model artifacts and packages | Proposed for review |
| [R1 · Mixed repository scans](#r1-mixed-repository-scans) | shared CLI and evidence | In review |
| [D1 · Distribution](#d1-distribution) | installations without Go | Linux preview in review |
| [E1 · Package inventory](#e1-package-inventory) | components and dependencies | Planned |

## Review checkpoint

The Python reader, mixed repository scans and Linux wheel are under review.
Mark the corresponding C1, R1 and D1 items complete after the changes land
on main and the checks below pass there. The [design overview](https://github.com/SoleexTech/EU_license_classifier/blob/b11530d/docs/astra-review.md)
describes the longer-term proposal.

## Python release plan

[PR #2](https://github.com/SoleexTech/EU_license_classifier/pull/2) is the
review baseline. The [dev18 snapshot](https://github.com/SoleexTech/EU_license_classifier/commit/b323f4f01a3b402ecfc4dc41627087ebfa005a9b)
supports mixed Go and Python scans and an offline Linux x86-64 CLI wheel.
The following versions are proposed targets. Only built previews belong in
[preview history](../scripts/preview_versions.txt).

| Target | Scope | Acceptance criteria |
| --- | --- | --- |
| `0.1.1.dev24` | Python source accuracy and coverage | [Source analysis](#source-analysis) |
| `0.1.1.dev25` | Python alias handling and report schema v2 | [Source analysis](#source-analysis) |
| `0.1.1.dev26` | Python alias swaps, loop aliases and context arguments | [Language regression tests](language-testing.md) |
| `0.1.1.dev27` | Local model artifact identification | [Model evidence](#model-evidence) |
| `0.1.1` | Initial stable Python CLI | [Release checks](#release-checks) on main |
| `0.1.2` | Python project metadata and dependency licenses | [Package inventory](#e1-package-inventory) |
| `0.1.3` | Model references in Python and broader cryptography coverage | Resolve literal references and verify each new library against fixtures |
| `0.2.0` | Additional ecosystems | Start with Rust and Cargo, then C and C++ with OpenSSL |

Keep the compiled Go engine. Language readers identify source references,
package readers identify components and versions, and the shared evaluator
decides which license evidence applies. Adding a reader should reuse the
report schema, diagnostics and CycloneDX exporters. End users should be
able to install a supported wheel without Go.

### Source analysis

- [x] **Completed in dev25.** Preserve imports through direct
  `contextlib.nullcontext` calls, follow flat tuple assignments by position,
  and distinguish nonempty list loops from possibly empty loops. Validate
  [schema v2](repository-scan.md) and reject mismatched report versions.

- [x] **Completed in dev24.** After `import hashlib as h`, the call in
  `for h in [Helper()]: h.md5(data)` must produce no `hashlib.md5`
  finding. Test tuple assignment and `with ... as h` too. A later explicit
  reimport must restore the real MD5 finding with the correct location.
- [x] Distinguish an `ssl.SSLContext` annotation from a TLS operation.
  Preserve an MD5 inventory entry for `hashlib.md5(data, usedforsecurity=False)`
  and record the caller's stated purpose. The flag alone cannot establish
  that the usage is safe.
- [x] Make coverage limits visible. For a recognized but unsupported call
  such as PyCryptodome's `AES.new(key, AES.MODE_GCM)`, report the gap and
  preserve supported findings from the same file. Test strict partial
  coverage alongside a real SHA-256 call. Document what `complete` covers.
- [ ] **0.1.3.** Start with PyCryptodome. Once supported, the same AES
  fixture should yield AES-GCM with its source location. Add PyNaCl,
  Argon2, bcrypt, pyOpenSSL, X.509 and TLS cases incrementally. For each
  library, pin the catalogue source and test aliases, unrelated names,
  malformed inputs and ambiguous calls. Track [current limits](cryptography.md#limits).

### Model evidence

- [ ] **First priority, dev27.** An ordinary `cache.bin` must not identify
  a PyTorch model. Preserve generic pickle and Joblib files as unverified
  candidates when appropriate. Require corroborating evidence to name a
  framework. The `weight.bin` of a Core ML model and an OpenVINO
  `openvino_model.bin` are not pickles: do not report them as PyTorch
  files. Never unpickle files or execute project code.
- [ ] Keep a valid safetensors model and its own card together. A nested
  helper's MIT license must remain visible without clearing unlicensed
  weights. Check the review flag and both CycloneDX versions.
- [ ] **0.1.3.** Record `AutoModel.from_pretrained("org/example")` as an
  external reference with a source location. Record literal paths in
  `torch.load("model.pt")` and `joblib.load("model.joblib")` separately
  from verified files. A dynamic identifier stays unresolved. A reference
  alone must never establish presence, redistribution or license terms.

### Release checks

- [x] Run both [language checks](language-testing.md#4-run-both-checks-from-the-repository-root).
  The five dev25 regressions run in the default suite from dev26.

- [ ] Run the [wheel tests](../scripts/check_preview_wheel.py) in a fresh
  environment and upgrade from the previous preview with Go absent from
  PATH. Verify standalone and combined scans agree on review decisions, retain diagnostic
  paths and distinguish empty, partial and failed scans.
- [ ] Re-run a pinned [KServe sample](https://github.com/kserve/kserve/tree/56c0154a6eb955e7da2eb8f79685827224eee1e6)
  with and without tests. The dev18 sample with tests included 897 Go and
  783 Python files. Compare source locations, evidence and repeated JSON.
  Explain changed counts when artifact classification improves. Removing
  the software root license must leave unrelated model decisions unchanged.
- [ ] Validate the [JSON contract](repository-scan.md#report-contract)
  and CycloneDX 1.6 and 1.7. Include positive controls so dropping every
  license or algorithm fails the tests.

## M0: Fork and EU corpus

- [x] Promote the v2 engine to the main module, drop v1 and Google-specific
  tooling.
- [x] EUPL-1.2 in 23 languages, CeCILL 1.0/1.1/2.0/B/C, LiLiQ, national
  open-data licences, EU Creative Commons ports (59 texts with provenance).
- [x] Corpus self-match guard and EU regression scenarios.
- [x] Reproducible corpus download with checksum drift check.
- [x] SPDX identifiers for every corpus name: 29 inherited names renamed to
  their SPDX identifier, 58 given the `LicenseRef-` prefix.
- [x] The most common licenses: all 47 licenses on choosealicense.com are in
  the corpus and have a regression scenario (`common-*-license`), plus
  common source-file notices (`common-header-*`).
- [x] License types: the `licensetype` package gives every SPDX identifier
  and corpus name a type (permissive, weak/strong/network copyleft, public
  domain, ...) from the SPDX License List, ScanCode LicenseDB and
  choosealicense.com, with quoted evidence for reviewed values
  ([license-types.md](license-types.md)).

## M1: Detection gaps in this repository

- [ ] **Map GPL-family variants to current SPDX identifiers.** Header and
  license matches are reported as `GPL-2.0`, `GPL-3.0`, `LGPL-2.1`,
  `LGPL-3.0`, `AGPL-3.0`, deprecated since SPDX 3.0. Each header template
  already says whether it is "version 2 only" or "version 2 or any later
  version"; record that per variant and report `GPL-2.0-only` /
  `GPL-2.0-or-later` etc. Full license texts alone cannot tell the two apart
  and should be reported as such (for example by a separate field).
  *Done when:* the `GPL-2.0/e.txt` header is reported as `GPL-2.0-only` and
  `GPL-2.0/a.txt` as `GPL-2.0-or-later`.
- [x] **Add common short GPL header layouts.** The "or (at your option) any
  later version" header without the closing "You should have received a
  copy…" paragraph is now detected for GPL-2.0, GPL-3.0, LGPL-2.1 and
  AGPL-3.0 (`Header/*/short.txt`, scenarios `common-header-*-short-c`).
- [x] **End-to-end check on real projects.** `identify_license` was run on
  26 LICENSE files of widely used projects (Go, Kubernetes, Linux, CPython,
  Terraform, MongoDB, …) and on 9 of their source files. Fixed from it:
  BUSL-1.1 as HashiCorp and IBM publish it (the terms without the Parameters
  block), the GPL-family grant paragraph on its own, the Apache-2.0 notice of
  OpenSSL 3, Meta's one-line MIT notice, Latin-1 and Windows-1252 files,
  copyright notices without a year, copyright notices in files that have no
  license, and the CLI's handling of bad arguments. The command now has
  end-to-end tests (`cmd/identify_license/main_test.go`).
- [x] **Reliability on aggregated products.** Measured on 545 npm packages
  and the 155 Go modules of a CLI binary against package metadata and
  google/licensecheck ([reliability.md](reliability.md)). Fixed from it:
  accidental copyright matches in binary files (now skipped), the CPython
  license stack (`Python-2.0.1` added), and a long CC-BY-4.0 text reported
  as CC-BY-NC-ND-4.0 (alignment drift in `fuseRanges`).
- [ ] **Component view in `identify_license`.** Group results by package
  root and separate license files from other files, as
  `scripts/evaluation/evaluate_aggregate.py` does. *Done when:* the CLI prints one line
  per npm package or Go module with its license files' licenses and the
  licenses found elsewhere in it.
- [ ] **License scope from file names.** `LICENSE.docs` (documentation),
  font licenses in `COPYING`: report what a license file covers when its
  name or text says so. Found in `opencontainers/go-digest`.
- [ ] **CC 4.0 prefaces without their title.** The six
  `Supplement/CC-*-4.0/preface.txt` files hold the same preface, each under
  the title of its license. Under its title, the preface is reported with
  that license only. Without a title, it is reported under all six names.
  *Done when:* a preface without its title is reported once, next to the
  license match.
- [ ] **EUPL notice headers in all EU languages.** Full texts are matched in
  23 languages, the short notice only in English. Needs an authoritative
  source for the translated notices. *Done when:* a German, French and Italian
  EUPL notice each produce an `EUPL-1.2` header match.
- [ ] **CeCILL French originals.** CeCILL 2.1 has its French text, from
  choosealicense.com. Add the French texts of CeCILL 1.1, 2.0, B and C as
  `license.fr.txt`. Blocked: the official source (cecill.info) serves an
  incomplete TLS certificate chain (the "GEANT TLS RSA 1" intermediate is
  missing), so strict clients cannot download from it. Retry, or source from
  another official publisher.
- [x] **Expose `MatchType` and `Variant` in the CLI's JSON output.** Done,
  with `Licenses` and `Problems` for tags.
- [ ] **Copyright holder extraction.** Copyright lines are located but the
  holder is not parsed out. *Done when:* `Copyright (c) 2026 Example GmbH`
  yields the holder `Example GmbH` and the year.
- [ ] **Fix: `LoadLicenses` panics on a directory path with a trailing
  slash.** `c.LoadLicenses("corpus/")` indexes past the end of the path
  segments (pre-existing upstream bug). Use `filepath.Rel` and check the
  segment count. *Good first issue.*
- [x] **Repository layout.** One folder per package, the command in
  `cmd/`, its internals in `internal/`, scenarios in
  `corpus/testdata/scenarios/`, and scripts grouped by job.
- [x] **First release.** `v0.1.0` is tagged, so the module can be installed
  with a version.
- [ ] **Housekeeping.** Replace deprecated `io/ioutil` and update
  dependencies.

## M2: Statements and tags (pipeline stage 1)

- [x] Read `SPDX-License-Identifier` tags: package `spdx` and
  `identify_license` (`Tag:` matches, `-spdx_tags`). `REUSE-IgnoreStart` and
  `REUSE-IgnoreEnd` are honoured. `SPDX-FileCopyrightText` lines are reported
  as copyright notices.
- [ ] Read REUSE metadata (`REUSE.toml`, legacy `.reuse/dep5`), which gives
  the license of files that cannot carry a tag. The REUSE tool is
  GPL-licensed: run it as a subprocess (`reuse lint --json`,
  `reuse spdx`), do not import it.
- [ ] Detect short licence statements that text matching cannot, in
  particular "Licensed under the EUPL" (→ `EUPL-1.2+`, see
  [eu-licensing-notes.md](eu-licensing-notes.md)). Scenario
  `eu-eupl-bare-mention` currently documents that it is not detected.
- [x] Parse SPDX expressions with a real parser, keeping `AND`, `OR`,
  `WITH`, `+`, `-only`, `-or-later`, `LicenseRef-`, `DocumentRef-` and
  `AdditionRef-`; check identifiers and exceptions against the SPDX License
  List; give every expression a type (`spdx.Expression.Type`). Package `spdx`,
  fuzz-tested. github/go-spdx was not used: its expression tree is not
  exported and it validates against its own copy of the license list (see
  [architecture.md](architecture.md#stage-1-tags-and-reuse)).

## M3: Curation (pipeline stage 3)

- [ ] SHA-256 keyed result cache:
  `(file_sha256, detected_spdx, curated_spdx, curation_reason)`.
- [ ] Human overrides that persist across scans.
- [ ] Optional second-opinion deep scan (ScanCode, Apache-2.0) for files the
  fast path cannot classify, run as an isolated worker.

## M4: EU compatibility and policy (pipeline stage 4)

- [ ] Encode the EUPL-1.2 appendix as data, from the official text (see the
  table in [eu-licensing-notes.md](eu-licensing-notes.md)). Note that
  `EPL-2.0` is **not** in it.
- [ ] Directed compatibility graph `inbound → outbound`; never symmetric.
- [ ] `deployment_context` input (`internal`, `distributed_binary`,
  `distributed_source`, `saas_network`) with network-copyleft rules for the
  EUPL and AGPL. The `licensetype` network flag says which licenses need
  them.
- [ ] OSADL matrix and checklists, refreshed when
  `alltimestamps.json` reports newer data; flict (GPL) as a subprocess only.

## M5: Reporting (pipeline stage 5)

- [ ] SPDX 2.3 / 3.0 JSON and CycloneDX JSON output.
- [ ] Attribution `NOTICE` bundle generation.
- [ ] Audit trail; CC-BY-4.0 attribution for OSADL data (ScanCode's is in
  [NOTICE](../NOTICE) already); a
  "not legal advice" statement on every report.

## C1: Cryptography inventory

What a program encrypts with, next to what it is licensed under: both end up
in a product's bill of materials. See [cryptography.md](cryptography.md).

- [x] `identify_cryptography` and the `cryptography` package: every use of the
  official Go cryptography packages (`crypto/...`, `golang.org/x/crypto`)
  with its primitive, parameters, quantum risk and the notices of the Go
  documentation; CycloneDX 1.6 and 1.7 CBOM that validates against the
  official schemas.
- [x] A catalogue generated from the Go documentation and checked against
  the CycloneDX schemas and registry, with a CI check that it is current.
- [ ] **Python reader (in review).** Check the standard library and
  `cryptography` catalogue against their pinned sources. Verify that two
  functions using the same alias for SHA-256 and MD5 retain the right
  algorithm and line in either order. In formatted strings, detect calls
  in ordinary fields, ignore escaped braces and flag unsupported fields
  in strict mode. A relative import or a direct reassignment in the same
  block must hide the old import. A later explicit import restores it.
- [ ] **Additional readers (proposed order).** Try Rust with Cargo first,
  then C and C++ with OpenSSL. Follow with JavaScript and TypeScript
  (Node.js and Web Crypto), Java and Kotlin (JCA), and C# (.NET).
  Each reader needs pinned official sources, a trial on real code and
  positive, negative, ambiguous and malformed fixtures. Check Rust aliases
  and flag unresolved build conditions in C and C++. See
  [adding a reader](architecture.md#adding-a-language-to-the-cryptography-scanner).
- [ ] Follow parameters across functions and files with type information
  (`go/types`), so that a key size or hash passed in from elsewhere is
  resolved. Verify: the jwt and go-jose signatures in
  [cryptography.md](cryptography.md#tried-on-real-code) are reported with their hash.
- [ ] Report Go's defaults where the code leaves them (TLS versions, cipher
  suites and groups of a `tls.Config` without them), for the Go version in
  `go.mod`.
- [ ] Certificates and keys in files (PEM, DER): algorithm, key size,
  signature algorithm and validity, as CycloneDX `certificate` and
  `related-crypto-material` assets.
- [ ] Merge the CBOM into the license SBOM of [M5](#m5-reporting-pipeline-stage-5).

## R1: Mixed repository scans

- [ ] **Unified command (in review).** Run [`eu-classifier scan`](repository-scan.md)
  on Go and Python files using SHA-256 and a TypeScript file carrying an MIT
  tag. Expect one asset with two locations, the MIT declaration and partial
  cryptography coverage. An absent model inventory should show `no_input`.
- [ ] **Evidence quality (in review).** Check the three individual commands
  with [`-strict`](strict-scans.md). Preserve useful findings when a file
  fails. Distinguish a readable file with no findings from a read failure.
  Report `MIT / GPL-2.0-only` as invalid. An unknown territory must never
  clear a model condition.
- [ ] **Report contract (in review).** Match `eu-classifier schema` to the
  [versioned JSON Schema](../cmd/eu-classifier/report.schema.json). Run
  [the schema checks](../scripts/check_scan_schema.py) on real outputs.
  Reject an asset without locations and a partial scan labeled complete.
  Verify repeatable JSON and validate both individual CycloneDX exports
  against versions 1.6 and 1.7. The product SBOM remains part of [M5](#m5-reporting-pipeline-stage-5).

## D1: Distribution

- [ ] **Linux x86-64 preview (in review).** Build the [Python wheel](../scripts/build_preview_wheel.py).
  Run the [offline installation test](../scripts/check_preview_wheel.py)
  in a fresh environment without Go on PATH. Verify all four commands,
  including partial results when a file cannot be scanned.
- [ ] **Release packaging.** Publish standalone binaries and corresponding
  wheels for tested Linux, macOS and Windows targets. Verify checksums,
  license notices and installation on each target before advertising it.
  Include Linux ARM64 and test each advertised Python version in CI.
- [ ] **Later distribution work.** Prepare PyPI publication after the
  supported wheel matrix passes. Track an importable Python API and npm
  packaging separately from the CLI preview.

## E1: Package inventory

- [ ] **Python first, 0.1.2.** Read `pyproject.toml`, `requirements.txt`
  and static `setup.cfg` metadata. For `[project]` with
  `license = "Apache-2.0"` and `dependencies = ["requests==2.32.3"]`,
  report Apache-2.0 as the project's declaration and Requests as a pinned
  requirement. Keep its license unknown until package evidence is available.
- [ ] Read `uv.lock`, `poetry.lock` and `Pipfile.lock`. Keep declared,
  locked and installed versions distinct. Preserve markers and unresolved
  ranges. Read installed package metadata from `*.dist-info/METADATA`
  and license files from `*.dist-info/licenses/` when available. Never
  run `setup.py`, import the package or install dependencies during a scan.
- [ ] Test two nested projects using different versions of the same
  dependency. Keep the evidence for each version separate. A malformed
  lockfile must produce a diagnostic while preserving readable declarations.
- [ ] Identify component roots and dependency versions from Python, Go,
  npm and Cargo manifests and lockfiles. Preserve unresolved ranges.
  Verify that nested packages keep separate evidence and that checksums
  alone never establish which dependencies shipped.
- [ ] Bind declared licenses and scanned evidence to the same component
  and version. For a package declaring MIT with GPL text, retain both
  observations and flag the conflict. Mark missing source as unverified.
  Keep discovery offline and avoid executing project code.

## L1: Model licenses

The license of open-weight AI models on disk, and what it requires. See the
design in [model-licenses.md](model-licenses.md).

- [x] Design, with the license terms checked against the publishers' own
  texts and the Commission's AI Act Guidelines.
- [x] Evidence: `identify_model_license` and the `modellicense` package read
  the Hugging Face cache, model folders, GGUF, safetensors and the Ollama
  store; the Hub label map in `modellicense/catalog.json`; OpenMDW-1.0 and
  1.1 in the corpus. *Done when:* a scan of a test cache lists every label
  and license file, and identifies Apache-2.0, MIT and OpenMDW texts
  (`TestScanHuggingFaceCache`).
- [x] Catalogue: 73 custom model license and use policy texts in
  `scripts/modellicense`, kept as fingerprints (hashes of each copy, of its
  words, of template parts and of sentences); exact, same-text, template
  and near-copy matching; the sources checked on every push and weekly.
  *Done when:* each real text is identified as its own entry, and every
  near-copy test case is "needs review" (the generator's self-check and its
  216 near copies).
- [x] Conditions: 325 conditions of 13 types for the 73 texts, in
  `scripts/modellicense/conditions.json`, each found in every published
  copy; the company profile (`-profile`); lineage (inherited licenses, a
  fine-tune more permissive than its base); the AI Act flag. *Done when:*
  the failure cases in [model-licenses.md](model-licenses.md#tests) give the
  expected results (`TestFailureCases`, `TestFailureCasesRealCatalogue`).
- [x] CycloneDX: `-bom` writes one `machine-learning-model` component per
  model, with declared and concluded licenses, base models as pedigree
  ancestors, files as evidence and the conditions, the AI Act flag and the
  findings as properties. *Done when:* the BOM validates against the
  CycloneDX 1.6 and 1.7 schemas (CI, on the example models in
  `modellicense/testdata`).
