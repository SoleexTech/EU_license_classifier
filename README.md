# license_classifier — EU-aware license text classifier

[![CI](https://github.com/SoleexTech/license_classifier/actions/workflows/ci.yml/badge.svg)](https://github.com/SoleexTech/license_classifier/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/SoleexTech/license_classifier.svg)](https://pkg.go.dev/github.com/SoleexTech/license_classifier)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

`license_classifier` reads a file (a `LICENSE`, a source file with a license
header, a README) and tells you **which license texts it contains, where, and
how confident the match is**. It is a fast, dependency-free Go library and
command-line tool.

It is a maintained fork of the v2 engine of
[google/licenseclassifier](https://github.com/google/licenseclassifier), which
Google has archived. This fork adds the license texts that matter in Europe
and that the upstream corpus was missing or got wrong: the **EUPL-1.2 in all
23 official EU languages**, the **CeCILL family**, the licences named in the
EUPL compatibility appendix, and the open-data licences used by European
public administrations.

> **Not legal advice.** This tool reports which license *texts* appear in a
> file. It does not decide whether you may use, combine or distribute the
> software. Treat its output as a technical indicator for a human review.

---

## Contents

- [Why this fork exists](#why-this-fork-exists)
- [Where it fits](#where-it-fits)
- [Quick start](#quick-start)
- [Reading the results](#reading-the-results)
- [EU coverage](#eu-coverage)
- [Known limitations](#known-limitations)
- [Repository layout](#repository-layout)
- [Development](#development)
- [Documentation](#documentation)
- [License and attribution](#license-and-attribution)

## Why this fork exists

The upstream engine is accurate and fast, but its corpus was built for
Google's needs. For EU work it produced answers that are wrong in ways that
change a compliance decision:

| Input | upstream v2 | this fork |
| --- | --- | --- |
| EUPL-1.2 full text | `EUPL-1.0` (0.86) | `EUPL-1.2` (1.00) |
| EUPL-1.2 in German, French, Greek, … | nothing | `EUPL-1.2`, variant `license.de.txt`, … (1.00) |
| CeCILL-B (permissive) | `CECILL-2.1` (0.81), strong copyleft | `CECILL-B` (1.00) |
| CeCILL-C (weak copyleft) | `CECILL-2.1` (0.84), strong copyleft | `CECILL-C` (1.00) |
| "Licensed under the EUPL, Version 1.2 …" notice in a source file | nothing | `EUPL-1.2` header (1.00) |
| Etalab 2.0, Datenlizenz Deutschland, OGL-UK, NLOD, LiLiQ | nothing | detected (1.00) |

Every one of these cases is now a regression test (see [`scenarios/`](scenarios)).

## Where it fits

This repository is one component of a larger license-compliance pipeline. It
is the **fast, in-process text matcher**: given text, it finds license texts
in it. It deliberately does not resolve dependencies, read package manifests,
evaluate compatibility or produce SBOMs.

```text
 Repository / archive / lockfiles
            │
            ▼
 1. Tags & REUSE        SPDX-License-Identifier, REUSE.toml      (not this repo)
            │  files without a reliable tag
            ▼
 2. Text matching   ◀── license_classifier (this repo, fast path)
                        + a deep scanner for hard cases           (e.g. ScanCode)
            │  matches with line ranges and confidence
            ▼
 3. Hash cache & curation   human overrides keyed by file SHA-256 (not this repo)
            │
            ▼
 4. EU compatibility & policy   directed rules, EUPL appendix,
                                deployment context, OSADL data    (not this repo)
            │
            ▼
 5. Reporting   SPDX / CycloneDX SBOM, NOTICE bundle, audit trail  (not this repo)
```

See [docs/architecture.md](docs/architecture.md) for each stage's
responsibilities and the rules that govern how components are integrated.

## Quick start

Requires Go 1.22 or newer.

### Command line

```bash
go install github.com/SoleexTech/license_classifier/tools/identify_license@latest
```

```bash
identify_license -headers path/to/LICENSE path/to/src/
```

Example output for a project with a German EUPL-1.2 `LICENSE` file and a Java
source file carrying the EUPL notice:

```text
LICENSE EUPL-1.2 (variant: license.de.txt, confidence: 1, start: 1, end: 324)
src/Main.java Copyright:Copyright (variant: , confidence: 1, start: 2, end: 2)
src/Main.java EUPL-1.2 (variant: header.txt, confidence: 1, start: 4, end: 15)
```

Useful flags:

| Flag | Meaning |
| --- | --- |
| `-headers` | Also report license *headers* (short notices in source files). Off by default. |
| `-json out.json` | Also write the results as JSON. |
| `-include_text` | Include the matched text in the JSON output. |
| `-ignore_paths_re 'vendor/,\.git/'` | Comma-separated regular expressions of paths to skip. |
| `-tasks N` | Number of files classified concurrently (default 1000). |

Directories are scanned recursively.

### Library

```go
package main

import (
	"fmt"
	"os"

	"github.com/SoleexTech/license_classifier/assets"
)

func main() {
	// Loads the embedded corpus (License, Header and Supplement texts).
	c, err := assets.DefaultClassifier()
	if err != nil {
		panic(err)
	}

	f, err := os.Open("LICENSE")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	res, err := c.MatchFrom(f)
	if err != nil {
		panic(err)
	}
	for _, m := range res.Matches {
		fmt.Printf("%-9s %-12s %-16s %.2f lines %d-%d\n",
			m.MatchType, m.Name, m.Variant, m.Confidence, m.StartLine, m.EndLine)
	}
}
```

`assets.DefaultClassifier()` uses a confidence threshold of 0.8: matches
below it are never returned. To use another threshold or your own corpus,
create a classifier with `classifier.NewClassifier(threshold)` and load texts
with `LoadLicenses(dir)` or `AddContent(category, name, variant, text)`.

## Reading the results

Each match has:

| Field | Meaning |
| --- | --- |
| `Name` | SPDX license identifier, e.g. `EUPL-1.2`, `CECILL-B`. `Copyright` for a copyright line. |
| `MatchType` | `License` (full text), `Header` (a short notice that points to a license) or `Copyright`. |
| `Variant` | The corpus file that matched. For EUPL-1.2 this tells you the **language**: `license.fr.txt` is the French text, `license.txt` the English one. |
| `Confidence` | 0.8–1.0. 1.0 is an exact match after normalisation (case, punctuation, whitespace and copyright lines are ignored). |
| `StartLine`, `EndLine` | 1-based line range of the match in the input. |

A file can contain several matches, for example a dual-licensed `LICENSE`
file returns both `EUPL-1.2` and `MIT`.

## EU coverage

Texts added by this fork, all traceable to their source through
[`assets/provenance.json`](assets/provenance.json):

| Group | Licenses |
| --- | --- |
| **EUPL** | `EUPL-1.2` in 23 languages (bg, cs, da, de, el, en, es, et, fi, fr, hr, hu, it, lt, lv, mt, nl, pl, pt, ro, sk, sl, sv); long-form notice headers for `EUPL-1.1` and `EUPL-1.2`. `EUPL-1.0` and `EUPL-1.1` (English) were already present. |
| **CeCILL** | `CECILL-1.0` (French), `CECILL-1.1`, `CECILL-2.0`, `CECILL-B`, `CECILL-C`; `CECILL-2.1` was already present. |
| **EUPL-1.2 compatibility appendix** | `LiLiQ-R-1.1`, `LiLiQ-Rplus-1.1` (and `LiLiQ-P-1.1`), `CECILL-2.0`. All other licences in the appendix were already in the corpus. |
| **Other European software licences** | `D-FSL-1.0` (German), `EUDatagrid`, `TU-Berlin-1.0`, `TU-Berlin-2.0` |
| **Public-sector data and content** | `etalab-2.0`, `DL-DE-BY-2.0`, `DL-DE-ZERO-2.0`, `OGL-UK-1.0`, `OGL-UK-2.0`, `OGL-UK-3.0`, `NLOD-1.0`, `NLOD-2.0`, `LAL-1.2`, `LAL-1.3`, `ODbL-1.0`, `ODC-By-1.0`, `PDDL-1.0` |
| **Creative Commons EU ports** | `CC-BY-3.0-AT`, `CC-BY-3.0-DE`, `CC-BY-3.0-NL`, `CC-BY-NC-3.0-DE`, `CC-BY-NC-ND-3.0-DE`, `CC-BY-NC-SA-2.0-DE`, `CC-BY-NC-SA-2.0-FR`, `CC-BY-NC-SA-3.0-DE`, `CC-BY-ND-3.0-DE`, `CC-BY-SA-3.0-AT`, `CC-BY-SA-3.0-DE` |

The full corpus holds 303 licenses (380 texts), 45 header families and 24
supplements. Background on the EUPL itself (what "Licensed under the EUPL"
means, the official compatibility appendix) is in
[docs/eu-licensing-notes.md](docs/eu-licensing-notes.md).

## Known limitations

These are tracked in [docs/roadmap.md](docs/roadmap.md). The most important:

- **SPDX tags are not read.** `SPDX-License-Identifier: EUPL-1.2` is not
  detected; that belongs to stage 1 of the pipeline.
- **Very short statements are not detected.** A bare "Licensed under the
  EUPL" is a handful of words; text matching cannot tell it apart from prose.
  Per the EUPL guidelines it means *EUPL-1.2-or-later*.
- **`-only` and `-or-later` are not distinguished.** GPL, LGPL and AGPL
  headers are reported under the deprecated IDs `GPL-2.0`, `GPL-3.0`,
  `LGPL-2.1`, … The `Variant` field identifies the template, but the mapping to
  `GPL-2.0-only` / `GPL-2.0-or-later` is not done yet.
- **Some common GPL header styles are missed**, for example the
  "or (at your option) any later version" header without the closing
  "You should have received a copy…" paragraph.
- **EUPL notices are English-only.** Full EUPL texts are matched in 23
  languages, but the short notice header only in English.
- **CeCILL French originals are missing** (except CeCILL 1.0). The official
  source, cecill.info, currently serves an incomplete TLS certificate chain.
- **Copyright holders are not extracted.** Copyright lines are located, but
  the holder name is not parsed out.

## Repository layout

```text
.
├── classifier.go, document.go, ...   matching engine (package classifier)
├── assets/
│   ├── License/<SPDX-ID>/*.txt        full license texts, one file per variant/language
│   ├── Header/<SPDX-ID>/*.txt         short notices used in source-file headers
│   ├── Supplement/<SPDX-ID>/*.txt     fragments that appear next to a license
│   ├── provenance.json                source URL and SHA-256 of every text this fork added
│   └── embed.go                       embeds the corpus; assets.DefaultClassifier()
├── scenarios/                         end-to-end regression cases (input + expected licenses)
├── tools/identify_license/            command-line tool
├── scripts/fetch_eu_corpus.py         re-downloads the EU texts from their official sources
└── docs/                              architecture, corpus guide, EU notes, roadmap, engine internals
```

## Development

```bash
go test ./...
```

The test suite includes `TestCorpusSelfMatch`, which classifies every text in
the corpus and fails if any is reported as a different license. The whole
suite runs in under 20 seconds.

To re-download the EU texts and check them against the recorded checksums
(needs network access to raw.githubusercontent.com and
publications.europa.eu):

```bash
python3 scripts/fetch_eu_corpus.py --check
```

How to add a license, add a language version or write a regression scenario
is explained in [docs/corpus.md](docs/corpus.md). Contribution guidelines are
in [CONTRIBUTING.md](CONTRIBUTING.md).

## Documentation

| Document | What it covers |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | The five-stage pipeline, what this repository owns, integration rules |
| [docs/corpus.md](docs/corpus.md) | Corpus layout, naming, provenance, adding licenses and scenarios |
| [docs/eu-licensing-notes.md](docs/eu-licensing-notes.md) | EUPL versions, the official compatibility appendix, CeCILL variants |
| [docs/roadmap.md](docs/roadmap.md) | Known gaps and planned work |
| [docs/engine.md](docs/engine.md) | How the matching engine works (q-grams, search sets, scoring) |

## License and attribution

The code is licensed under the [Apache License 2.0](LICENSE). It is derived
from google/licenseclassifier v2, Copyright Google Inc.; see [NOTICE](NOTICE)
for attribution and a summary of changes. This project is not affiliated with
or endorsed by Google.

License texts in `assets/` remain subject to the terms of their respective
authors. The EU texts added by this fork come from the
[SPDX License List](https://spdx.org/licenses/) and the
[Official Journal of the European Union](https://eur-lex.europa.eu/legal-content/EN/TXT/?uri=CELEX:32017D0863)
(© European Union, https://eur-lex.europa.eu, reused under Commission Decision
2011/833/EU).
