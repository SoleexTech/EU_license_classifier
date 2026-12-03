<sub>[license_classifier](../README.md) › [Documentation](README.md) › Roadmap</sub>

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
| [M2 · Statements and tags](#m2-statements-and-tags-pipeline-stage-1) | pipeline stage 1 | 📋 Planned |
| [M3 · Curation](#m3-curation-pipeline-stage-3) | pipeline stage 3 | 📋 Planned |
| [M4 · EU compatibility and policy](#m4-eu-compatibility-and-policy-pipeline-stage-4) | pipeline stage 4 | 📋 Planned |
| [M5 · Reporting](#m5-reporting-pipeline-stage-5) | pipeline stage 5 | 📋 Planned |

## M0: Fork and EU corpus

- [x] Promote the v2 engine to the module root, drop v1 and Google-specific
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
  end-to-end tests (`tools/identify_license/identify_license_test.go`).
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
- [ ] **Expose `MatchType` and `Variant` in the CLI's JSON output.** The text
  output shows the variant (and so the EUPL language) but the `-json` output
  drops it.
- [ ] **Copyright holder extraction.** Copyright lines are located but the
  holder is not parsed out. *Done when:* `Copyright (c) 2026 Example GmbH`
  yields the holder `Example GmbH` and the year.
- [ ] **Fix: `LoadLicenses` panics on a directory path with a trailing
  slash.** `c.LoadLicenses("assets/")` indexes past the end of the path
  segments (pre-existing upstream bug). Use `filepath.Rel` and check the
  segment count. *Good first issue.*
- [ ] **Housekeeping.** Replace deprecated `io/ioutil`, update dependencies,
  tag `v0.1.0` so the module can be installed with a version.

## M2: Statements and tags (pipeline stage 1)

- [ ] Read `SPDX-License-Identifier` and `SPDX-FileCopyrightText` tags and
  REUSE metadata (`REUSE.toml`, legacy `.reuse/dep5`). The REUSE tool is
  GPL-licensed: run it as a subprocess (`reuse lint --json`,
  `reuse spdx`), do not import it.
- [ ] Detect short licence statements that text matching cannot, in
  particular "Licensed under the EUPL" (→ `EUPL-1.2+`, see
  [eu-licensing-notes.md](eu-licensing-notes.md)). Scenario
  `eu-eupl-bare-mention` currently documents that it is not detected.
- [ ] Parse SPDX expressions with a real parser (for Go,
  [github/go-spdx](https://github.com/github/go-spdx)); keep `AND`, `OR`,
  `WITH`, `+`, `-only`, `-or-later`.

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
