# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

First release of the SoleexTech fork of google/licenseclassifier v2.

### Changed

- The v2 classifier is now the module root:
  `github.com/SoleexTech/license_classifier` (package `classifier`). Imports of
  `github.com/google/licenseclassifier/v2` change to this path; the API is
  unchanged.
- Minimum Go version is 1.22.
- Every corpus name is an SPDX identifier or a `LicenseRef-` name. 29 texts
  that upstream named differently now report their SPDX identifier (for
  example `BSD-0-Clause` → `0BSD`, `cURL` → `curl`,
  `Business-Source-License-1.1` → `BUSL-1.1`); 58 texts that are not on the
  SPDX list report `LicenseRef-<name>`. The full table is in
  [docs/corpus.md](docs/corpus.md#names-inherited-from-upstream).
- `identify_license` prints the license type and, where it applies,
  `network: true` for each match; its JSON output has `Type` and `Network`
  fields.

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
- 67 `common-*` scenarios: the choosealicense.com template of each of its 47
  licenses, 17 source-file notices in comment syntax, a BUSL-1.1 license with
  its own Parameters, a file with only a copyright notice, and a file with
  only SPDX tags.
- Package `licensetype`: the type of every SPDX identifier and corpus name
  (public domain, permissive, weak, strong or network copyleft,
  source-available, non-commercial, ...), whether the license has a network
  clause, OSI and FSF status, and GitHub's permissions, conditions and
  limitations. Built by `scripts/build_license_types.py` from the SPDX License
  List, ScanCode LicenseDB and choosealicense.com; reviewed values quote the
  license text. See [docs/license-types.md](docs/license-types.md).
- `assets/provenance.json` and `scripts/fetch_corpus.py` to trace and
  re-download every added text.
- `TestCorpusSelfMatch`, `TestProvenanceManifest`, `TestCorpusIdentifiers`,
  `TestCopyrightNotices` and 13 EU regression scenarios.
- End-to-end tests of `identify_license`: output, `-headers`,
  `-ignore_paths_re`, JSON with license types, and exit statuses.
- Documentation (`docs/`, with an index page and Mermaid diagrams), a README
  banner with light and dark variants, CI, a weekly drift check of the corpus
  and of the license-type data, issue
  and pull request templates, and an `.editorconfig` that leaves corpus texts
  untouched.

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

### Removed

- The v1 classifier, `stringclassifier`, `serializer`, the v1 `licenses/`
  corpus and its `license_serializer` tool.
- `license_type.go`, Google's internal license categories (for example AGPL
  marked "FORBIDDEN"), which mixed license types with Google's policy. The
  `licensetype` package replaces it with sourced types that make no policy
  decision; policy belongs in the rule engine, as directed, EU-aware rules.
- Upstream GitHub workflows that checked out google/licenseclassifier.
