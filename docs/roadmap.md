<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Roadmap</sub>

# Roadmap

Known gaps and planned work, grouped into milestones. Items in the first two
milestones are about this repository; the later ones are the other stages of
the pipeline described in [architecture.md](architecture.md) and are listed
here so the whole plan lives in one place.

Each item says how to verify it is done. Where a failing input is known, it is
quoted so it can become a scenario.

| Milestone | Scope | Status |
| --- | --- | --- |
| [M0 · Fork and EU corpus](#m0-fork-and-eu-corpus) | this repository | ✅ Done |
| [M1 · Detection gaps](#m1-detection-gaps-in-this-repository) | this repository | 🚧 Next |
| [M2 · Statements and tags](#m2-statements-and-tags-pipeline-stage-1) | pipeline stage 1 | 🚧 Tags done |
| [M3 · Curation](#m3-curation-pipeline-stage-3) | pipeline stage 3 | 📋 Planned |
| [M4 · EU compatibility and policy](#m4-eu-compatibility-and-policy-pipeline-stage-4) | pipeline stage 4 | 📋 Planned |
| [M5 · Reporting](#m5-reporting-pipeline-stage-5) | pipeline stage 5 | 📋 Planned |
| [C1 · Cryptography inventory](#c1-cryptography-inventory) | this repository | 🚧 v1 done |
| [L1 · Model licenses](#l1-model-licenses) | this repository | ✅ Done |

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
- [x] A second language, Python: the standard library and the
  `cryptography` package, from a catalogue generated from their
  documentation, pinned by URL and SHA-256. The scanner has one part that
  every language shares and one reader for each language; the tests run the
  examples of each language, and of all of them together.
- [ ] More languages, one at a time, in this order: Java and Kotlin (JCA),
  JavaScript and TypeScript (Node.js `crypto`, Web Crypto), C and C++
  (OpenSSL), C# (.NET). Each needs official documentation that can be
  pinned, and a trial on real code. The steps are in
  [architecture.md](architecture.md#adding-a-language-to-the-cryptography-scanner).
- [ ] Packages that run the scanners without the Go toolchain: release
  binaries, and a Python and an npm package that carry them.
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
