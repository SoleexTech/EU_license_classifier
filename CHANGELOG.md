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
- `assets/provenance.json` and `scripts/fetch_eu_corpus.py` to trace and
  re-download every added text.
- `TestCorpusSelfMatch`, `TestProvenanceManifest` and 12 EU regression
  scenarios.
- Documentation (`docs/`, with an index page and Mermaid diagrams), a README
  banner with light and dark variants, CI, a weekly corpus drift check, issue
  and pull request templates, and an `.editorconfig` that leaves corpus texts
  untouched.

### Removed

- The v1 classifier, `stringclassifier`, `serializer`, the v1 `licenses/`
  corpus and its `license_serializer` tool.
- `license_type.go`, Google's internal license categories (for example AGPL
  marked "FORBIDDEN"). License policy belongs in the rule engine, as
  directed, EU-aware rules.
- Upstream GitHub workflows that checked out google/licenseclassifier.
