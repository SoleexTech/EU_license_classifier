# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `identify_cryptography`, a command that reports the cryptography a Go program
  uses, and the `cryptography` package behind it. Each use of an algorithm or
  protocol of the standard library's `crypto/...` packages or of
  `golang.org/x/crypto` is reported with its CycloneDX primitive, the
  parameters the code shows (key size, mode, padding, curve, hash; for
  example `AES-256-GCM`, `RSA-PSS-SHA-256`, `ECDSA-P-384`), whether a quantum
  computer could break it, and any notice the Go documentation gives it
  (broken, insecure or deprecated), quoted with its source. TLS cipher suites
  carry their IANA identifiers and SSH algorithms their SSH names; insecure
  settings (`InsecureSkipVerify: true`, `ssh.InsecureIgnoreHostKey`) are
  reported. See [docs/cryptography.md](docs/cryptography.md).
- `identify_cryptography -cbom` writes a CycloneDX 1.7 (or, with `-cbom_spec 1.6`,
  1.6) cryptography bill of materials, which validates against the official
  schemas; `-json` writes the assets in the scanner's own format.
- `cryptography/catalog.json`, the catalogue of 61 official Go cryptography
  packages (go1.27.4 and `golang.org/x/crypto` v0.59.0), generated and
  checked by `scripts/cryptography` against the Go documentation and the
  CycloneDX 1.6.1 and 1.7 schemas and cryptography registry. CI checks that
  the catalogue is up to date and that the CBOM validates.
- `docs/model-licenses.md`: the design of `identify_model_license`, a
  scanner for the licenses of open-weight AI models on disk (Hugging Face
  cache, GGUF, safetensors, Ollama), their conditions and the AI Act
  open-source flag, with the terms checked against the publishers' own texts.
- `identify_model_license` and the `modellicense` package, step 1 of that
  design: they find models in Hugging Face caches, model folders, GGUF and
  safetensors files and the Ollama store, and report the license values of
  model cards and GGUF headers next to the license, notice and use-policy
  texts, each identified with the corpus. A label without a text, a label
  that disagrees with the text, a custom license, a standard text with
  additional terms ("modified MIT"), a notice without the license and a
  file that cannot be read all need review; the exit status says so.
  Weights are never loaded, PyTorch files are never opened, links are
  followed only inside the scanned folder, Ollama license layers are checked
  against their digest, and the GGUF, safetensors and model card readers are
  fuzz-tested.
- `modellicense/catalog.json`: the Hugging Face Hub's 83 license labels, each
  mapped to the SPDX identifier it stands for where there is one, generated
  by `scripts/modellicense` from the Hub's documentation pinned by commit and
  SHA-256. CI checks that it is up to date.
- The model license catalogue, step 2 of that design: 72 custom model
  license and use policy texts from 16 publishers (Meta, Google, NVIDIA,
  Stability AI, xAI, Mistral AI, Alibaba Cloud, DeepSeek, Tencent, Moonshot
  AI, MiniMax, Z.ai, LG, NAVER, Baidu, Apple), from 107 copies pinned by
  commit and SHA-256. The catalogue holds fingerprints, never the texts:
  the SHA-256 of each copy and of its words, the fixed parts of templates
  (texts that change only in a model name, year, date or links) and a hash
  of each sentence. `identify_model_license` reports a license file as an
  exact copy, the same text in another layout, a template with its slot
  values, or a text similar to an entry with the sentences that differ;
  new findings `custom-license`, `similar-text` (both need review) and
  `use-policy-not-included`. Hub labels such as `llama3.1` and `gemma` now
  map to their entry. Entries use ScanCode LicenseDB keys
  (`LicenseRef-scancode-<key>`) where ScanCode holds the same terms, checked
  against its text. The generator checks that every copy is identified as
  its own entry and that 216 changed copies all need review; CI runs it on
  every push and in the weekly drift job.
- Model license conditions, step 3 of that design: 321 conditions of 13
  types (commercial use, user and revenue thresholds, hosting gates,
  territories, use policies, outputs, distribution, attribution, naming,
  remote restriction, updates, governing law) for the 72 texts, written in
  `scripts/modellicense/conditions.json` with a summary and a short anchor.
  The generator checks that each anchor is found once, inside one sentence,
  in every published copy; the report quotes the clause from the model's own
  file, and a clause changed in a near copy needs review. `-profile FILE`
  reads a company profile (place of business, places of use, users, revenue,
  commercial use, hosting, redistribution, training on outputs) and gives
  each condition a result: applies, does not apply or needs review. Lineage:
  a model with no license of its own reports its base model's license and
  conditions as inherited, unconfirmed, from the same scan or from the
  catalogue's copy of the base repository's license; a model more permissive
  than its base needs review. Each model gets a flag for the license
  condition of the AI Act's open-source exemption, with its reasons and the
  Guidelines it reads, and every report repeats what the flag does not
  cover. `license_name` values that model cards use for one text (`kimi-k3`,
  `qwen`) map to it, and a name used for other texts (`modified-mit` on a
  MiniMax Model License) is a `label-text-mismatch`. New findings
  `more-permissive-than-base`, `conditions-apply` (both need review) and
  `inherited-license`.
- `identify_model_license -bom FILE`, step 4 of that design: a CycloneDX 1.7
  (or, with `-bom_spec 1.6`, 1.6) bill of materials with one
  `machine-learning-model` component per model. Its licenses are the declared
  values and, when every license text was identified in full, the concluded
  license, as SPDX expressions with `LicenseRef-` names for custom licenses;
  Hugging Face models get a `pkg:huggingface` package URL; base models are
  pedigree ancestors with their licenses; the files read are evidence; the
  identified texts, conditions, AI Act flag and findings are
  `soleex:model-license:*` properties, and the notice, catalogue sources and
  profile are metadata. CI validates the BOMs of example models against the
  official CycloneDX schemas.
- `OpenMDW-1.0` (SPDX) and `LicenseRef-OpenMDW-1.1` (from its publisher,
  pinned by commit) in the corpus, the open licenses written for model
  weights, with regression scenarios.
- `CLAUDE.md`: the rules for working on the repository (privacy, commit
  messages, sources, checks before pushing), for people and AI assistants.

### Changed

- The README's overview and footer are 3D pictures at 4K: the four stations
  (license texts, license types, cryptography, reports) on a lit island, and
  the Soleex robots in a row. `scripts/brand/blender3d.py` path traces them
  in Blender's Cycles from the Soleex 3D kit and the scenes of
  `scripts/brand/scene3d.py`; the binary-wordmark footer is gone.
- The mind map has two new cards, Cryptography and Output.

## [0.1.0] - 2026-12-04

First release of the Soleex BV fork of google/licenseclassifier v2, as
`github.com/SoleexTech/EU_license_classifier`.

### Changed

- The v2 engine is now package `classifier` of the module
  `github.com/SoleexTech/EU_license_classifier`: imports of
  `github.com/google/licenseclassifier/v2` change to
  `github.com/SoleexTech/EU_license_classifier/classifier`, and of
  `.../v2/assets` to `.../corpus`. The API is unchanged.
- Repository layout: one folder per package (`classifier/`, `corpus/`,
  `spdx/`, `licensetype/`), the command in `cmd/identify_license/` (it was in
  `tools/`), the code only the command uses in `internal/`, the regression
  scenarios in `corpus/testdata/scenarios/`, and the Python tools in
  `scripts/`, one folder per job (`corpus/`, `licensetype/`, `evaluation/`,
  `ci/`, `brand/`). Install the command with
  `go install github.com/SoleexTech/EU_license_classifier/cmd/identify_license@latest`.
- Minimum Go version is 1.22.
- Every corpus name is an SPDX identifier or a `LicenseRef-` name. 29 texts
  that upstream named differently now report their SPDX identifier (for
  example `BSD-0-Clause` → `0BSD`, `cURL` → `curl`,
  `Business-Source-License-1.1` → `BUSL-1.1`); 58 texts that are not on the
  SPDX list report `LicenseRef-<name>`. The full table is in
  [docs/corpus.md](docs/corpus.md#names-inherited-from-upstream).
- `identify_license` prints the license type and, where it applies,
  `network: true` for each match; its JSON output has `Type` and `Network`
  fields, and `MatchType` and `Variant`.
- `identify_license` skips files that look binary (a NUL byte in the first
  8,000 bytes, as Git decides); `-binary` classifies them too. Decoded as
  text, archives, images and fonts gave accidental copyright matches: 1,439
  of them in the two dependency trees of
  [docs/reliability.md](docs/reliability.md).

### Added

- EUPL-1.2 in all 23 official EU languages. The English text used to be
  reported as `EUPL-1.0`.
- CeCILL 1.0, 1.1, 2.0, B and C. CeCILL-B and CeCILL-C used to be reported
  as `CECILL-2.1`.
- LiLiQ-P/R/R+ 1.1, D-FSL-1.0, EUDatagrid, TU-Berlin 1.0/2.0.
- Public-sector data licences: etalab-2.0, DL-DE-BY-2.0, DL-DE-ZERO-2.0,
  OGL-UK-1.0/2.0/3.0, NLOD-1.0/2.0, LAL-1.2/1.3, ODbL-1.0, ODC-By-1.0,
  PDDL-1.0, and 11 EU-jurisdiction Creative Commons ports.
- Header templates for the long-form EUPL-1.1 and EUPL-1.2 notice.
- Widely used licenses that were missing: MIT-0, BlueOak-1.0.0, BSD-1-Clause,
  BSD-2-Clause-Views, ECL-2.0, HPND, MIT-CMU, NTP, PSF-2.0, Unicode-3.0,
  libpng-2.0, MulanPSL-2.0, CERN-OHL-P-2.0, CERN-OHL-S-2.0, GFDL-1.2,
  GFDL-1.3, CDLA-Permissive-2.0, CDLA-Sharing-1.0, Hippocratic-2.1,
  PolyForm-Noncommercial-1.0.0 and PolyForm-Small-Business-1.0.0.
- Short GPL-2.0, GPL-3.0, LGPL-2.1 and AGPL-3.0 notices (the "or (at your
  option) any later version" paragraph on its own), and the French text of
  CeCILL 2.1.
- Notices and texts seen in real projects: the first paragraph of the GPL-2.0,
  GPL-3.0, LGPL-2.1 and AGPL-3.0 notice on its own (`grant.txt`), the
  Apache-2.0 notice of OpenSSL 3 source files, the one-line MIT notice of
  Meta's projects that points to the LICENSE file, and the BUSL-1.1 terms
  without the Parameters block, as HashiCorp and IBM publish them.
- 69 `common-*` scenarios: the choosealicense.com template of each of its 47
  licenses, 17 source-file notices in comment syntax, a BUSL-1.1 license with
  its own Parameters, a file with only a copyright notice, a file with only
  SPDX tags, CPython's LICENSE file and a one-line CC-BY-4.0 notice.
- Package `licensetype`: the type of every SPDX identifier and corpus name
  (public domain, permissive, weak, strong or network copyleft,
  source-available, non-commercial, ...), whether the license has a network
  clause, OSI and FSF status, and GitHub's permissions, conditions and
  limitations. Built by `scripts/licensetype/build_license_types.py` from the SPDX License
  List, ScanCode LicenseDB and choosealicense.com; reviewed values quote the
  license text. See [docs/license-types.md](docs/license-types.md).
- Package `spdx`: reads `SPDX-License-Identifier` tags (`ScanTags`,
  honouring `REUSE-IgnoreStart`/`End`), parses SPDX license expressions with
  `AND`, `OR`, `WITH`, `+`, `LicenseRef-`, `DocumentRef-` and `AdditionRef-`
  (`Parse`), checks identifiers and exceptions against the SPDX License List
  and names the replacement of deprecated ones (`Check`), and gives an
  expression a type (`Type`). Fuzz-tested.
- `identify_license` reports tags as `Tag:` matches with the expression's
  type and problems (`-spdx_tags=false` turns this off); in JSON, with
  `Licenses` and `Problems`.
- `licensetype` covers the 86 SPDX license exceptions (`LookupException`,
  `Exceptions`), and `Type.Order` sorts types from least to most
  restrictive.
- `Python-2.0.1`, the license stack in CPython's LICENSE file, which many
  Python ports ship. It was reported as four separate licenses, one of them
  wrong.
- [docs/reliability.md](docs/reliability.md): the classifier run on 545 npm
  packages and the 155 Go modules of a CLI, compared with package metadata
  and google/licensecheck, with every disagreement explained and guidance
  for building a product's license inventory. `scripts/evaluation/evaluate_aggregate.py`
  and `scripts/evaluation/lcref` reproduce it.
- Test logs: each scenario and corpus text is a subtest that logs its
  matches, and the `identify_license` tests log their commands and output.
  `scripts/ci/test_report.py` turns `go test -json` into a log and a summary;
  CI writes the summary to the job summary and keeps the log as an
  artifact.
- `corpus/provenance.json` and `scripts/corpus/fetch_corpus.py` to trace and
  re-download every added text.
- `TestCorpusSelfMatch`, `TestProvenanceManifest`, `TestCorpusIdentifiers`,
  `TestCopyrightNotices` and 13 EU regression scenarios.
- End-to-end tests of `identify_license`: output, `-headers`,
  `-ignore_paths_re`, JSON with license types, and exit statuses.
- Documentation (`docs/`, with an index page and Mermaid diagrams), CI, a
  weekly drift check of the corpus and of the license-type data, issue and
  pull request templates, and an `.editorconfig` that leaves corpus texts
  untouched.
- README visuals in the Soleex BV brand, following its website: Geist and
  Geist Mono type, titles ending on a green full stop, the hero's chrome
  title over a green bar, clay pills, the ecosystem's sphere hub and circuit
  traces, and the SOLEEX wordmark in Orbitron written in 0s and 1s, a few
  of them scattered in green. Each image has a dark and a light variant
  that follows the reader's GitHub theme: the banner, a mind map of the
  project, a diagram of how a scan works, one of the five-stage pipeline,
  the footer, and a social card.
  `scripts/brand/build_brand_assets.py` draws the text as glyph outlines, so the
  images look the same everywhere, checks that every label fits its box, and
  CI fails when the images are out of date.

### Fixed

- `identify_license` ignored errors in its arguments: one path that did not
  exist, or an invalid `-ignore_paths_re`, made it scan nothing and print
  only "Couldn't classify license(s)". It now stops with `cannot read input:`
  and the reason. Without arguments it prints its usage. The exit status is 0
  when something was found, 1 when nothing was found or the input could not
  be read, and 2 for a usage error.
- Copyright notices in a file without any license text were dropped, because
  the classifier stopped early when no license came close.
- Files in Latin-1 or Windows-1252, common for older French and German
  license texts, were not matched: their accented letters were not valid
  UTF-8. Bytes that are not valid UTF-8 are now read as Windows-1252.
- Copyright notices without a year after "Copyright" were not reported:
  `Copyright (c) Meta Platforms, Inc.`, `© Example GmbH`, `(C) Copyright IBM
  Corp. 2012`, `Copyright (C)2004 …`, `Copyright The Kubernetes Authors`,
  `Copyright Contributors to …` and REUSE `SPDX-FileCopyrightText:` lines.
  Placeholders in license texts, such as `Copyright (C) <year> <name of
  author>`, are still part of the text. The upstream scenario
  `159389429_17` now expects its copyright notice.
- The README example for `-ignore_paths_re` did not skip anything.
- A long license text whose layout differs from the corpus could lose its
  match to a sibling license: the CC-BY-4.0 legal code on one line, in
  TypeScript's third-party notices, was reported as CC-BY-NC-ND-4.0, a
  non-commercial license. The candidate search compared each run of
  matching words with the start of the region found so far, so a text that
  drifts by a few dozen words lost its late runs; it now compares with the
  line between the region's two ends. Scenario `common-cc-by-4.0-one-line`.

### Removed

- The v1 classifier, `stringclassifier`, `serializer`, the v1 `licenses/`
  corpus and its `license_serializer` tool.
- `license_type.go`, Google's internal license categories (for example AGPL
  marked "FORBIDDEN"), which mixed license types with Google's policy. The
  `licensetype` package replaces it with sourced types that make no policy
  decision; policy belongs in the rule engine, as directed, EU-aware rules.
- Upstream GitHub workflows that checked out google/licenseclassifier.

[Unreleased]: https://github.com/SoleexTech/EU_license_classifier/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/SoleexTech/EU_license_classifier/releases/tag/v0.1.0
