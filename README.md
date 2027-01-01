<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.svg">
    <img alt="EU_license_classifier by Soleex BV: software licenses, cryptography and AI model licenses" src=".github/assets/banner-light.svg" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/SoleexTech/EU_license_classifier/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/SoleexTech/EU_license_classifier/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/SoleexTech/EU_license_classifier"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/SoleexTech/EU_license_classifier.svg"></a>
  <img alt="Source builds require Go 1.22 or newer" src="https://img.shields.io/badge/source_build-Go_1.22%2B-00ADD8?logo=go&logoColor=white">
  <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
  <a href="CHANGELOG.md"><img alt="Preview 0.1.1.dev26" src="https://img.shields.io/badge/preview-0.1.1.dev26-blue"></a>
</p>

<p align="center">
  <a href="#quick-start"><b>Quick start</b></a> ·
  <a href="#software-licenses"><b>Software licenses</b></a> ·
  <a href="#cryptography"><b>Cryptography</b></a> ·
  <a href="#model-licenses"><b>Model licenses</b></a> ·
  <a href="#go-library"><b>Go library</b></a> ·
  <a href="docs/README.md"><b>Documentation</b></a> ·
  <a href="docs/roadmap.md"><b>Roadmap</b></a>
</p>

**EU_license_classifier** scans a repository offline for software licenses,
cryptography and AI model licenses. Run `eu-classifier scan .` for one JSON
report with evidence and coverage gaps, or use the three scanners separately.

| | Scanner | It reads | It tells you |
| --- | --- | --- | --- |
| 📄 | [**Software licenses**](#software-licenses)<br>`identify_license` | Source files and license files | Which license texts, notices and SPDX tags they contain, where, how confident each match is, and the type of each license (permissive, copyleft, ...) |
| 🔐 | [**Cryptography**](#cryptography)<br>`identify_cryptography` | Go and Python source code | Which algorithms and protocols it uses, which of them are broken, insecure or deprecated, and which a quantum computer could break |
| 🤖 | [**Model licenses**](#model-licenses)<br>`identify_model_license` | Open-weight AI models on disk | Which license each model declares and ships, what that license requires, and which of its conditions apply to your company |

The license scanner is a maintained fork of the v2 engine of
[google/licenseclassifier](https://github.com/google/licenseclassifier), which
Google has archived. This fork adds the license texts that matter in Europe.
The cryptography and model license scanners were written for this project.

> [!IMPORTANT]
> **Not legal advice.** The scanners report what files contain: license
> texts, cryptographic algorithms, the terms of a model license. They do not
> decide whether you may use, combine or distribute anything. Treat their
> output as input for a human review.

## Quick start

### Scan a repository

**Linux x86-64 preview · Python and pip** — If you have the local wheel,
install it in a virtual environment. The wheel includes all four commands
and runs without Go. [Build instructions](docs/repository-scan.md#build-the-python-preview)
are available for maintainers. The preview is not published on PyPI.

```bash
python -m pip install --no-index ./eu_license_classifier_preview-0.1.1.dev26-py3-none-linux_x86_64.whl
eu-classifier scan ./project
```

**Source build · Go 1.22 or newer** — From this checkout, run

```bash
go build -o eu-classifier ./cmd/eu-classifier
./eu-classifier scan ./project
```

The [combined report](docs/repository-scan.md) groups matching algorithms
across Go and Python files and keeps each source location. Unsupported
source types can still supply license evidence. When cryptography coverage
is partial, the command keeps the findings and exits with status `5`.

### Individual commands

**1. Install** the scanners you need:

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_license@latest
```

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_cryptography@latest
```

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_model_license@latest
```

**2. Run** one:

| To find | Run |
| --- | --- |
| The licenses in a project | `identify_license -headers path/to/project` |
| The cryptography of a Go or Python project | `identify_cryptography -cbom cbom.json .` |
| The licenses of the AI models on this machine | `identify_model_license -huggingface -ollama` |

**3. Read the result.** Every scanner prints a report for a person, writes
the same results for a program with `-json FILE`, and sets an exit status
that a CI job can test:

| Exit status | Meaning |
| --- | --- |
| `0` | Something was found and everything could be read. For `identify_model_license`: models were found and none needs review |
| `1` | Nothing was found, or the report is not complete: a path or a file could not be read, or the report could not be written |
| `2` | Usage error, such as an unknown flag |
| `3` | Only `identify_model_license`: at least one model needs review |

With status 1, what was found is still printed. `-h` shows every flag of a
tool and its exact exit rules. To call the scanners from Go code, see the
[Go library](#go-library).

## At a glance

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/overview-dark.webp">
    <img alt="A 3D island with four stations on lit green rings, with robots at work. 1, License texts: a robot holds up a license text (full texts, notices, SPDX tags). 2, License types: a shield with a check (permissive to network copyleft). 3, Cryptography: a padlock with a key (algorithms, quantum risk). 4, Reports: a robot arm loads an approved parcel (JSON, CycloneDX CBOM)." src=".github/assets/overview-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/mindmap-dark.svg">
    <img alt="Mind map of EU_license_classifier. Software licenses (identify_license): license texts with a confidence of 0.8 to 1.0, notices and copyright lines in source files, SPDX tags parsed and checked, license type from permissive to network copyleft, network clauses. Cryptography (identify_cryptography): algorithms and protocols in Go and Python code; broken, insecure and deprecated ones quoted from the documentation; quantum risk (vulnerable, hybrid, resistant); 61 Go packages and 38 Python modules catalogued. Model licenses (identify_model_license): open-weight AI models on disk; Hugging Face, GGUF, safetensors and Ollama; 73 custom licenses identified by fingerprint; the conditions that apply to your company; the EU AI Act open-source flag. Use: three command-line tools, a Go library for each scanner, data embedded so it works offline, exit status for CI. Corpus: 346 licenses, 430 texts and 88 notices; EUPL-1.2 in all 23 EU languages; CeCILL B, C and 2.x, LiLiQ, Etalab; source and SHA-256 of every text. Output: SPDX ID, type, confidence and lines; text or JSON; CycloneDX CBOM and model BOM; 86 SPDX exceptions and typed expressions. Trust: 141 regression scenarios, 518 corpus self-matches, fuzz-tested parsers and file readers, measured on 700 real components. Pipeline: license detection covers stage 1 (tags) and stage 2 (text matching) of five." src=".github/assets/mindmap-light.svg" width="100%">
  </picture>
</p>

## Software licenses

`identify_license` reads files: a `LICENSE`, a source file with a license
header, a README. For each file it reports:

- the **license texts** in it, with the lines and the confidence of each
  match;
- the licenses that its **`SPDX-License-Identifier` tags** declare;
- the **type** of each license: permissive, copyleft and so on.

### What it knows

- **EUPL-1.2 in all 23 official languages**, taken from the Official Journal
  of the EU. Each match names the language it found.
- **The CeCILL family, told apart.** CeCILL-B (permissive), CeCILL-C (weak
  copyleft) and CeCILL 2.x (strong copyleft) are no longer confused.
- **European public-sector licences**: Etalab, Datenlizenz Deutschland,
  OGL-UK, NLOD, LiLiQ and the EU ports of Creative Commons.
- **The licenses everyone uses**, each with a test: all 47 licenses on
  choosealicense.com, from MIT and Apache-2.0 to GPL, AGPL and MPL, and the
  notices people put at the top of source files.
- **SPDX tags.** `SPDX-License-Identifier` tags are parsed as SPDX
  expressions (`AND`, `OR`, `WITH`, `+`) and checked against the SPDX
  License List and its exceptions.
- **License types.** Every match and every tag gets a type: permissive,
  weak, strong or network copyleft, public domain, source-available and
  more. The types come from the SPDX License List and ScanCode LicenseDB,
  with quoted evidence where a type was reviewed.
- **A traceable corpus.** Every text this fork added has its source URL and
  SHA-256 in [`corpus/provenance.json`](corpus/provenance.json). A weekly
  job checks the sources for changes.
- **Nothing to install besides the tool.** It is pure Go and the corpus is
  embedded in the binary: classifying needs no network access and no other
  program.

### Run it

```bash
identify_license -headers path/to/LICENSE path/to/src/
```

Take a project with a German EUPL-1.2 `LICENSE` file, a Java file that
carries the EUPL notice, and a C file with an SPDX tag. The report has one
line per match:

```text
/work/project/LICENSE EUPL-1.2 (type: weak-copyleft, network: true, variant: license.de.txt, confidence: 1, start: 1, end: 175)
/work/project/src/Main.java Copyright:Copyright (variant: , confidence: 1, start: 2, end: 2)
/work/project/src/Main.java EUPL-1.2 (type: weak-copyleft, network: true, variant: header.txt, confidence: 1, start: 4, end: 15)
/work/project/src/util.c Tag:GPL-2.0+ (type: strong-copyleft, variant: SPDX-License-Identifier, problem: GPL-2.0+ is deprecated; use GPL-2.0-or-later, confidence: 1, start: 1, end: 1)
```

How to read a line:

- It starts with the file, as an absolute path, and the name of the license.
- `type` is the [type of the license](#common-licenses-and-their-types).
  `network: true` means that its obligations also apply to use over a
  network.
- `variant` is the corpus text that matched. Here `license.de.txt` is the
  German text of the EUPL, and `header.txt` its notice for source files.
- `confidence` goes from 0.8 to 1. A match of 1 is exact, once case,
  punctuation, whitespace and copyright lines are set aside.
- `start` and `end` are the first and the last line of the match.
- `Tag:` marks an `SPDX-License-Identifier` tag. The type is that of the
  whole expression. `problem` names an identifier that is not on the SPDX
  list, or a deprecated one. A tag with other text joined to it
  (`MIT / GPL-2.0-only`, `MIT, Apache-2.0`) is reported whole, with the
  type `unknown` and the problem.
- `Copyright:` marks a copyright line.

What is read:

- Directories are scanned recursively.
- Files that look binary (images, fonts, archives) and files larger than
  16 MiB are skipped. Each one is named on standard error.
- Only regular files are read. A link to a directory, a named pipe or a
  device is passed over.

<details>
<summary><b>Flags</b></summary>

<br>

| Flag | Meaning |
| --- | --- |
| `-headers` | Also report license *headers* (short notices in source files). Off by default. |
| `-json out.json` | Also write the results as JSON. The file is written on every run, as an empty list when nothing is found. |
| `-include_text` | Include the matched text in the JSON output. |
| `-spdx_tags=false` | Do not report `SPDX-License-Identifier` tags. On by default. |
| `-binary` | Also classify files that look binary (a NUL byte in the first 8,000 bytes, as Git decides). Off by default: decoded as text, their bytes give accidental copyright matches. UTF-16 text that starts with a byte order mark is not binary: it is decoded and classified. |
| `-max_size BYTES` | Skip files larger than this (default 16 MiB; `0` for no limit). |
| `-ignore_paths_re 'vendor,node_modules,\.git'` | Comma-separated regular expressions of paths to skip. A directory is skipped when an expression matches its whole name; a file when one matches its whole absolute path (`.*\.min\.js`). An expression cannot contain a comma. |
| `-tasks N` | Number of files classified concurrently (default 1000). |
| `-timeout D` | Time limit for the whole run (default 24h). When it passes, what was found is printed and the exit status is 1. |

`identify_license -h` lists every flag.

The exit status is 0 when something was found and everything could be read.
It is 2 for a usage error. It is 1 when nothing was found, when a path or a
file could not be read, when the time limit passed, or when the report
could not be written to standard output. What was found is still printed
and written.

</details>

### Reading the results

The Go library and the `-json` output give each match these fields:

| Field | Meaning |
| --- | --- |
| `Name` | SPDX license identifier, e.g. `EUPL-1.2`, `CECILL-B`. Texts that are not on the SPDX list have a `LicenseRef-` name, e.g. `LicenseRef-Android-SDK`. `Copyright` for a copyright line. |
| `MatchType` | `License` (full text), `Header` (a short notice that points to a license), `Copyright`, `Supplement` (text that appears next to a license, such as a preface), or, in `identify_license`, `Tag` for an `SPDX-License-Identifier` tag. |
| `Variant` | The corpus file that matched. For EUPL-1.2 this is the **language**: `license.fr.txt` is the French text, `license.txt` the English one. |
| `Confidence` | 0.8 to 1.0. 1.0 is an exact match after normalisation (case, punctuation, whitespace and copyright lines are ignored). |
| `StartLine`, `EndLine` | 1-based line range of the match in the input. |

More to know:

- **A file can hold several matches.** A dual-licensed `LICENSE` file
  returns both `EUPL-1.2` and `MIT`.
- **More fields in the JSON.** `identify_license -json` adds `Type` and
  `Network` to each match. A tag also has `Licenses` (the identifiers in
  the expression) and `Problems`.
- **A tag and a text that differ.** A tag is what the author declares. A
  text match is evidence of what the file contains. Where the two disagree,
  a person needs to look at the file.

How the kinds of evidence compare across a whole product is measured in
[docs/reliability.md](docs/reliability.md).

### How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/flow-dark.svg">
    <img alt="How a scan works: your files and directories are read and binary files skipped; then SPDX-License-Identifier tags are parsed, checked and typed (stage 1), and license texts are matched: tokenise, frequency filter, q-gram search, score, resolve overlaps (stage 2). The results give the SPDX ID, type, confidence and line range of every match, printed as text or written as JSON, for the next stages: curation, EU policy, SBOM." src=".github/assets/flow-light.svg" width="100%">
  </picture>
</p>

Every file is read twice, independently:

- **Its tags.** Each `SPDX-License-Identifier:` line is parsed as an SPDX
  expression. Every identifier is checked against the SPDX License List,
  and the expression as a whole gets a type.
- **Its text.** The text is tokenised: case, punctuation, whitespace and
  copyright lines do not matter. It is compared with the 518 license and
  notice texts of the corpus. Every region that matches one of them with a
  confidence of at least 0.8 is reported.

Both are reported side by side, so a file whose tag and text disagree stands
out. [docs/engine.md](docs/engine.md) explains each step of the matching.

#### Where it fits

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/pipeline-dark.svg">
    <img alt="The five-stage license-compliance pipeline: 1, tags and REUSE; 2, text matching; 3, curation; 4, EU policy; 5, SBOM and reports. EU_license_classifier covers the SPDX tags of stage 1 and all of stage 2; the other stages are planned." src=".github/assets/pipeline-light.svg" width="100%">
  </picture>
</p>

EU_license_classifier is the **detection** part of a five-stage
license-compliance pipeline. It does not read package manifests, evaluate
license compatibility or write SBOMs. Those are other stages.
[docs/architecture.md](docs/architecture.md) describes each of them and the
rules for wiring them together.

### Why this fork

The upstream engine is accurate and fast, but its corpus was built for
Google's needs. For EU work it gave answers that change a compliance
decision:

| Input | Upstream v2 | This fork |
| --- | --- | --- |
| EUPL-1.2 full text | ❌ `EUPL-1.0` · 0.86 | ✅ `EUPL-1.2` · 1.00 |
| EUPL-1.2 in German, French, Greek, … | ❌ no match | ✅ `EUPL-1.2` · 1.00, variant `license.de.txt`, … |
| CeCILL-B (permissive) | ❌ `CECILL-2.1` · 0.81, strong copyleft | ✅ `CECILL-B` · 1.00 |
| CeCILL-C (weak copyleft) | ❌ `CECILL-2.1` · 0.84, strong copyleft | ✅ `CECILL-C` · 1.00 |
| "Licensed under the EUPL, Version 1.2 …" notice in a source file | ❌ no match | ✅ `EUPL-1.2` header · 1.00 |
| Etalab 2.0, Datenlizenz Deutschland, OGL-UK, NLOD, LiLiQ | ❌ no match | ✅ detected · 1.00 |

Each of these cases is a regression test in
[`corpus/testdata/scenarios/`](corpus/testdata/scenarios). A second test,
`TestCorpusSelfMatch`, checks that each of the 518 license and header texts
in the corpus is recognised as itself.

### How reliable is it?

We measured it on the full dependency trees of two real products: 545 npm
packages and 155 Go modules. The results were compared with the package
metadata and with a second, independent detector
([google/licensecheck](https://github.com/google/licensecheck), the one
behind pkg.go.dev):

| Evidence | Result |
| --- | --- |
| License files | All 689 components with a license file recognised; 704 matches, every one at confidence 0.91 or more |
| Second detector | Same licenses for 681 of 689 components (98.8 %). Of the 8 differences, 7 are references such as "waived via CC0", which this classifier does not count by design, and 1 is a naming difference |
| Package metadata | npm's `license` field agrees with the files for 527 of 545 packages (97 %) |
| SPDX tags | 1,433 tag lines, all well formed |
| Needs a person | About 4 % of components: 25 of 545 npm packages, 4 of 155 Go modules |

[docs/reliability.md](docs/reliability.md) explains every disagreement and
the three detection defects the measurement found, all fixed. It also shows
how to use the results in a software supply chain: what can be accepted
automatically and what needs a review.

### Common licenses and their types

The licenses that make up most of open source are all in the corpus. Each
has a regression scenario built from its
[choosealicense.com](https://choosealicense.com/appendix/) template. Their
types:

| Type | Licenses |
| --- | --- |
| **Public domain** | `CC0-1.0`, `Unlicense`, `WTFPL` |
| **Permissive** | `MIT`, `MIT-0`, `Apache-2.0`, `BSD-2-Clause`, `BSD-3-Clause`, `BSD-3-Clause-Clear`, `BSD-4-Clause`, `BSD-2-Clause-Patent`, `0BSD`, `ISC`, `Zlib`, `BSL-1.0`, `PostgreSQL`, `NCSA`, `UPL-1.0`, `AFL-3.0`, `MS-PL`, `ECL-2.0`, `BlueOak-1.0.0`, `MulanPSL-2.0`, `CC-BY-4.0`, `CERN-OHL-P-2.0` |
| **Weak copyleft** | `LGPL-2.1`, `LGPL-3.0`, `MPL-2.0`, `EPL-1.0`, `EPL-2.0`, `EUPL-1.1`†, `EUPL-1.2`†, `MS-RL`, `Artistic-2.0`, `CC-BY-SA-4.0`, `OFL-1.1`, `GFDL-1.3`, `CERN-OHL-W-2.0` |
| **Strong copyleft** | `GPL-2.0`, `GPL-3.0`, `CECILL-2.1`, `CERN-OHL-S-2.0`, `ODbL-1.0`, `LPPL-1.3c`, `Vim` |
| **Network copyleft** | `AGPL-3.0`, `OSL-3.0` |

† With a network clause: offering the software over a network counts as
distribution.

Every other identifier on the SPDX License List has a type too, and so does
every `LicenseRef-` text in the corpus. Source-available licenses
(`BUSL-1.1`, `SSPL-1.0`, `Elastic-2.0`) and non-commercial ones
(`CC-BY-NC-4.0`, `PolyForm-Noncommercial-1.0.0`) are recognised and typed as
such. [docs/license-types.md](docs/license-types.md) explains each type,
where it comes from, and where the sources (ScanCode LicenseDB and GitHub's
choosealicense.com) disagree.

### EU coverage

These are the texts this fork added. Each can be traced to its source
through [`corpus/provenance.json`](corpus/provenance.json):

| Group | Licenses |
| --- | --- |
| **EUPL** | `EUPL-1.2` in 23 languages: bg, cs, da, de, el, en, es, et, fi, fr, hr, hu, it, lt, lv, mt, nl, pl, pt, ro, sk, sl, sv. Long-form notice headers for `EUPL-1.1` and `EUPL-1.2`. (`EUPL-1.0` and `EUPL-1.1` in English were already present.) |
| **CeCILL** | `CECILL-1.0` (French), `CECILL-1.1`, `CECILL-2.0`, `CECILL-B`, `CECILL-C`, and the French text of `CECILL-2.1`. (`CECILL-2.1` in English was already present.) |
| **EUPL-1.2 compatibility appendix** | `LiLiQ-R-1.1`, `LiLiQ-Rplus-1.1` (and `LiLiQ-P-1.1`), `CECILL-2.0`. The other licences in the appendix were already in the corpus. |
| **Other European software licences** | `D-FSL-1.0` (German), `EUDatagrid`, `TU-Berlin-1.0`, `TU-Berlin-2.0` |
| **Public-sector data and content** | `etalab-2.0`, `DL-DE-BY-2.0`, `DL-DE-ZERO-2.0`, `OGL-UK-1.0`, `OGL-UK-2.0`, `OGL-UK-3.0`, `NLOD-1.0`, `NLOD-2.0`, `LAL-1.2`, `LAL-1.3`, `ODbL-1.0`, `ODC-By-1.0`, `PDDL-1.0` |
| **Creative Commons EU ports** | `CC-BY-3.0-AT`, `CC-BY-3.0-DE`, `CC-BY-3.0-NL`, `CC-BY-NC-3.0-DE`, `CC-BY-NC-ND-3.0-DE`, `CC-BY-NC-SA-2.0-DE`, `CC-BY-NC-SA-2.0-FR`, `CC-BY-NC-SA-3.0-DE`, `CC-BY-ND-3.0-DE`, `CC-BY-SA-3.0-AT`, `CC-BY-SA-3.0-DE` |
| **AI models** | `OpenMDW-1.0` (SPDX) and `LicenseRef-OpenMDW-1.1` (from its publisher), the open licenses written for model weights; see [docs/model-licenses.md](docs/model-licenses.md) |

The full corpus holds 346 licenses (430 texts), 45 header families (88
texts) and 24 supplements (37 texts).
[docs/eu-licensing-notes.md](docs/eu-licensing-notes.md) explains what
"Licensed under the EUPL" means and what the official compatibility
appendix says.

### Limits

The matcher is tuned for precision: it reports a license only when most of
its text is present. These gaps are known and tracked in the
[roadmap](docs/roadmap.md):

- **REUSE metadata is not read.** `SPDX-License-Identifier` tags are read.
  `REUSE.toml` and `.reuse/dep5`, which declare the license of files that
  cannot carry a tag, are not yet.
- **The classifier knows texts, not scope.** It does not know which files a
  license file covers (`LICENSE.docs`), which files end up in a product, or
  what a prebuilt binary bundles. [docs/reliability.md](docs/reliability.md)
  shows how much this matters and how to supply the scope.
- **Very short statements are not detected.** A bare "Licensed under the
  EUPL", "MIT © Example" or a link to a license is a handful of words.
  Text matching cannot tell them apart from prose. By the EUPL guidelines
  the first one means *EUPL-1.2-or-later*.
- **`-only` and `-or-later` are not told apart in text matches.** GPL, LGPL
  and AGPL texts are reported with the deprecated IDs `GPL-2.0`, `GPL-3.0`,
  `LGPL-2.1` and so on. A tag says which one applies.
- **An exception is part of the name in a text match.** A GPL text with the
  Classpath exception is reported as `GPL-2.0-with-classpath-exception`. A
  tag would carry the SPDX expression
  `GPL-2.0-only WITH Classpath-exception-2.0`.
- **EUPL notices are matched in English only.** Full EUPL texts are matched
  in all 23 languages.
- **Most CeCILL French originals are missing.** Only CeCILL 1.0 and 2.1 are
  in the corpus in French: the official source currently serves an
  incomplete TLS certificate chain.
- **Copyright holders are not extracted.** Copyright lines are located, but
  the holder is not parsed out. A line counts as a notice when it has a
  year, a `(c)` or `©` mark, or one of the forms "Copyright The X Authors",
  "Copyright Contributors to X" and `SPDX-FileCopyrightText:`. A bare
  "Copyright Example Inc." does not, because it cannot be told apart from
  license text such as "Copyright Holder means ...".

## Cryptography

`identify_cryptography` lists the cryptography a program uses. It reads
**Go** and **Python** source code. You can then see what is weak today and
what a quantum computer could break.

### What it reports

- **Algorithms and protocols**, with the parameters the code shows:
  `AES-256-GCM`, `RSA-PSS-SHA-256`, `ECDSA-P-384`, TLS cipher suites with
  their IANA identifiers, SSH algorithms with their SSH names.
- **Status**: broken, insecure or deprecated. A status is set only where
  the documentation of the library says so, and the sentence is quoted.
- **Quantum risk**: vulnerable, hybrid or resistant.
- **A bill of materials**: a CycloneDX cryptography BOM (CBOM), version 1.7
  or 1.6, besides text and JSON.

In each language it reads the uses of the official cryptography libraries:

| Language | Libraries |
| --- | --- |
| Go | The standard library's `crypto/...` packages and `golang.org/x/crypto`, 61 packages in all |
| Python | The standard library (`hashlib`, `hmac`, `secrets`, `ssl`, `os.urandom`) and the [`cryptography`](https://cryptography.io/) package, 38 modules in all |

It reads the code as text. Nothing is compiled and nothing is run. A
project written in both languages gets one report.

### Run it

```bash
identify_cryptography -cbom cbom.json .
```

You can try it on the example sources of this repository, which has a
folder for each language:

```bash
cd cryptography/testdata && identify_cryptography .
```

Part of its report:

```text
go/aead.go:19:15 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)
go/legacy.go:17:9 MD5 (hash, status: broken, symbol: crypto/md5.Sum)
go/protocols.go:21:3 TLS without certificate verification (protocol: tls, status: insecure, symbol: crypto/tls.Config.InsecureSkipVerify)
go/pubkey.go:21:13 RSA-2048 (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)
go/pubkey.go:31:2 ML-KEM-768 (kem, quantum: resistant, symbol: crypto/mlkem.GenerateKey768)
python/ciphers.py:19:14 AES-256-GCM (ae, mode: gcm, symbol: cryptography.hazmat.primitives.ciphers.Cipher)
python/hashes.py:14:5 MD5 (hash, status: insecure, symbol: hashlib.md5, usedforsecurity: false)
python/postquantum.py:22:14 ML-DSA-65 (signature, quantum: resistant, symbol: cryptography.hazmat.primitives.asymmetric.mldsa.MLDSA65PrivateKey)
python/protocols.py:23:27 TLS without certificate verification (protocol: tls, status: insecure, symbol: ssl.CERT_NONE)
python/pubkey.py:11:13 RSA-2048 (pke, quantum: vulnerable, symbol: cryptography.hazmat.primitives.asymmetric.rsa.generate_private_key)
...

Notices from the documentation:
  broken: MD5
    MD5 is cryptographically broken and should not be used for secure applications. (crypto/md5)
  insecure: MD5, SHA-1
    Some algorithms have known hash collision weaknesses (including MD5 and SHA1). (hashlib)
  insecure: TLS without certificate verification
    In this mode, TLS is susceptible to machine-in-the-middle attacks unless custom verification is used. (crypto/tls.Config.InsecureSkipVerify)
  ...

175 uses of 92 algorithms and 13 protocols in 6 Go files and 7 Python files.
Assets: 5 broken, 14 insecure, 11 deprecated, 25 quantum-vulnerable, 5 quantum-hybrid, 6 quantum-resistant.
```

How to read it:

- Each line is one use: the file, the line and the column, then the
  algorithm or protocol.
- In brackets come its kind (`ae` is authenticated encryption, `pke`
  public-key encryption, `kem` key encapsulation), its parameters, its
  status and quantum risk if it has one, and the identifier that was used.
- The notices quote the documentation for every status. Each library has
  its own words: MD5 is `broken` for Go and `insecure` for Python, so it is
  listed once for each.
- The output never names a file by its absolute path, so a report does not
  record where the scan ran.

<details>
<summary><b>Flags</b></summary>

<br>

| Flag | Meaning |
| --- | --- |
| `-cbom FILE` | Write a CycloneDX CBOM. |
| `-cbom_spec 1.6` | The CycloneDX version of that file: `1.7` (the default) or `1.6`. |
| `-name NAME` | The name of the scanned software in the CBOM. The default is the name of the first directory given. |
| `-json FILE` | Write the assets, with every place each is used. |
| `-tests` | Also scan test files: `_test.go`, and for Python `test_*.py`, `*_test.py`, `conftest.py` and the folders `tests` and `test`. |
| `-quiet` | Print only the summary. |
| `-max_size BYTES` | Do not scan files larger than this (default 16 MiB; `0` for no limit). |
| `-ignore_paths_re LIST` | Comma-separated regular expressions of paths to skip. A directory is skipped when an expression matches its whole name (`vendor`); a file when one matches its whole absolute path (`.*_gen\.go`). |

The exit status is 0 when cryptography was found. It is 2 for a usage
error. It is 1 when nothing was found, when something could not be scanned
(the report is then not complete), or when the report could not be written
to standard output.

</details>

### Limits

- **Go and Python only.** Coverage follows the [cryptography catalogue](docs/cryptography.md#limits).
  Strict scans name the Python files that import another known library for
  cryptography, such as PyCryptodome or PyJWT. Unknown libraries, other Go
  libraries, cgo and assembly can go undetected.
- **One file at a time, without type information.** A key size that comes
  from another file is not followed. The asset then keeps its general name,
  such as `AES`.
- **A status is the library's.** It is set only where the documentation of
  that library gives one. No status does not mean "approved".

[docs/cryptography.md](docs/cryptography.md) explains how the scanner works,
its sources and all its limits.

## Model licenses

`identify_model_license` finds the open-weight AI models stored on a machine.
For each one it says which license it is under and what that license asks of
you.

### What it reports

- **Label and text, side by side.** Every license a model declares (model
  card, GGUF header) and every license text it ships. SPDX and OpenMDW texts
  are identified with the corpus.
- **Custom model licenses.** 73 license and use policy texts (Llama, Gemma,
  Qwen, Tencent, Kimi, MiniMax and more) are identified from fingerprints.
  The catalogue holds hashes, never the texts.
- **Conditions.** User and revenue thresholds, hosting gates, EU exclusions,
  use policies, attribution and naming duties. Each comes with the clause
  quoted from the model's own file. With a company profile, each condition
  applies, does not apply or needs review.
- **EU AI Act.** A flag for the license condition of the open-source
  exemption, with its reasons.
- **A bill of materials**: a CycloneDX BOM (1.7 or 1.6) with one
  `machine-learning-model` component per model, besides text and JSON.

It reads Hugging Face caches, model folders, GGUF and safetensors files and
the Ollama store. It reads headers and small text files only:

- Weights are never loaded.
- PyTorch files are never opened.
- Nothing is fetched from the network.
- Only `-verify_blobs` reads an Ollama model layer in full, once, to check
  its digest. Nothing of it is parsed.

### Run it

```bash
identify_model_license -huggingface -ollama ~/models
```

```bash
identify_model_license -profile company.json -bom models.cdx.json ~/models
```

You can try it on the example models of this repository, with the example
profile of a company in the Netherlands:

```bash
identify_model_license -profile modellicense/testdata/profile.json modellicense/testdata/models
```

Part of its report:

```text
example-llama-finetune
  path       modellicense/testdata/models/example-llama-finetune (folder)
  declared   license: llama3.1 → LicenseRef-scancode-llama-3.1-license-2024 (Llama 3.1 Community License Agreement, a custom license in the catalogue) (README.md)
  files      model.safetensors
  base       meta-llama/Llama-3.1-8B-Instruct: LicenseRef-scancode-llama-3.1-license-2024 (its published license file)
  terms      Llama 3.1 Community License Agreement [LicenseRef-scancode-llama-3.1-license-2024], named by license: llama3.1 (README.md); this copy has no text
  condition  user-threshold, does not apply: If the licensee's products had more than 700 million monthly active users in the month before the Llama 3.1 release, ...
             why: 50,000 monthly active users, threshold 700,000,000
  condition  use-policy, applies: Use must follow the Llama 3.1 Acceptable Use Policy, which the license incorporates by reference.
  ...
  AI Act     license condition likely not met
             likely not met: a user threshold (Llama 3.1 Community License Agreement); Guidelines para 83
             ...
  review     label-without-text: README.md declares "llama3.1" (README.md), but this copy has no license file; a label does not show the terms
  note       base-model: derived from meta-llama/Llama-3.1-8B-Instruct; its license may also apply
  result     needs review

example-mit
  path       modellicense/testdata/models/example-mit (folder)
  declared   license: mit → MIT, permissive (README.md)
  text       LICENSE: MIT, permissive, standard text
  AI Act     license condition likely met
             likely met: MIT, a permissive license; Art. 53(2); recital 102; Guidelines paras 78, 80 and 82
  result     identified

...
3 model(s): 1 identified, 2 need review. The result is input for a human review, not legal advice.
```

How to read it:

- **declared** is a license value from the model card or a GGUF header, and
  what it names.
- **text** is a license file and what it holds. A custom model license is
  identified as an exact copy, the same text in another layout, a template
  with its model name filled in, or a text similar to one (a changed copy).
- **base** is a base model whose license is known, from this scan or from
  the catalogue.
- **terms** and **condition** list a custom license and its conditions.
  With `-profile`, each condition has a result and the facts it rests on
  (`why`).
- **AI Act** is the flag for the license condition of the open-source
  exemption, with its reasons.
- **review** is a finding that needs a person. **note** is a finding that
  does not.
- **result** is `identified` only when no finding needs review.

<details>
<summary><b>Flags</b></summary>

<br>

| Flag | Meaning |
| --- | --- |
| `-huggingface` | Also scan the default Hugging Face cache. |
| `-ollama` | Also scan the default Ollama store. |
| `-profile FILE` | Read your company's facts from a small JSON file (place of business, users, revenue, whether you host or redistribute models) and say which conditions apply. |
| `-json FILE` | Write the whole report. |
| `-bom FILE` | Write a CycloneDX bill of materials of the models. |
| `-bom_spec 1.6` | The CycloneDX version of that file: `1.7` (the default) or `1.6`. |
| `-quiet` | Print only the models that need review, and the summary. |
| `-verify_blobs` | Check the SHA-256 of every Ollama model layer that is read. Slow: layers are gigabytes. License layers are always checked. |

A path may be a cache, a model folder, a folder of models, or a GGUF or
safetensors file.

The exit status is 0 when models were found and none needs review, and 3
when at least one needs review. It is 1 when no model was found, a path
could not be read, or the report could not be written to standard output.
It is 2 for a usage error or a profile that cannot be read.

</details>

### What needs a person

The scanner sends a model to review when it finds:

- a custom model license, or a changed copy of one;
- a license text it does not identify;
- a label with no license text, or labels that disagree;
- a use policy in the place of the license;
- a fine-tune whose base model is under other terms, or under a license
  that is not fully known.

What the scanner does not know is never reported as fine.

### Limits

- **Only the texts of the catalogue.** A custom license that is not in the
  catalogue is "unidentified" and needs review.
- **Conditions are summaries.** Each one was read by hand from the published
  text. The clause quoted from the model's own file is what counts.
- **Facts outside the files.** Users, revenue, hosting and place of use come
  from the profile. Without it, the scanner can only list the conditions.

[docs/model-licenses.md](docs/model-licenses.md) covers usage, every
finding, the catalogue, the conditions, the AI Act flag and all the limits.

## Go library

| Scanner | Package | What it does |
| --- | --- | --- |
| Software licenses | [`classifier`](classifier) | The matching engine: tokenises a text and finds the license texts in it |
| | [`corpus`](corpus) | The license texts, embedded; `corpus.DefaultClassifier()` is ready to use |
| | [`spdx`](spdx) | SPDX expressions and `SPDX-License-Identifier` tags |
| | [`licensetype`](licensetype) | The type of each license: permissive, copyleft, network clause, ... |
| Cryptography | [`cryptography`](cryptography) | Finds the algorithms and protocols in Go and Python source, and writes the CBOM |
| Model licenses | [`modellicense`](modellicense) | Finds models on disk, identifies their license texts, evaluates the conditions, and writes the BOM |

The import path of each is
`github.com/SoleexTech/EU_license_classifier/<package>`.

```go
package main

import (
	"fmt"
	"os"

	"github.com/SoleexTech/EU_license_classifier/corpus"
)

func main() {
	// Loads the embedded corpus (License, Header and Supplement texts).
	c, err := corpus.DefaultClassifier()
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

`corpus.DefaultClassifier()` uses a confidence threshold of 0.8: matches
below it are never returned. For another threshold or your own corpus, create
a classifier with `classifier.NewClassifier(threshold)` and load texts with
`LoadLicenses(dir)` or `AddContent(category, name, variant, text)`.

To know what kind of license a match is, look its name up in the
`licensetype` package:

```go
import "github.com/SoleexTech/EU_license_classifier/licensetype"

l, _ := licensetype.Lookup(m.Name)
fmt.Println(l.Type, l.Network) // for EUPL-1.2: weak-copyleft true
```

To read the `SPDX-License-Identifier` tags of a file, and to parse, check
and type an SPDX expression, use the `spdx` package:

```go
import "github.com/SoleexTech/EU_license_classifier/spdx"

tags, err := spdx.ScanTags(f) // one Tag per tag line, REUSE-IgnoreStart/End honoured
for _, t := range tags {
	fmt.Println(t.Line, t.Expression, t.Problems)
}

e, err := spdx.Parse("GPL-2.0-only WITH Classpath-exception-2.0 OR mit")
e, problems := e.Check() // canonical case ("MIT"); unknown and deprecated identifiers
t, network := e.Type()   // permissive false: OR lets the licensee choose MIT
```

To list the cryptography of a source file, use the `cryptography` package.
The extension of the file says which language it is:

```go
import "github.com/SoleexTech/EU_license_classifier/cryptography"

s, err := cryptography.New()
findings, err := s.ScanFile("server.go")         // one Finding per use; "app.py" works too
for _, a := range cryptography.Group(findings) { // one Asset per algorithm
	fmt.Println(a.Name, a.Status, a.Quantum, len(a.Occurrences))
}
```

To scan models and read what was found, use the `modellicense` package:

```go
import "github.com/SoleexTech/EU_license_classifier/modellicense"

s, err := modellicense.New(modellicense.Options{}) // Options.Profile: your company's facts
report := s.Scan(modellicense.DefaultHuggingFaceCache())
for _, m := range report.Models {
	fmt.Println(m.Name, m.NeedsReview, m.AIAct.Flag)
}
```

## Development

```bash
go test ./...
```

The suite takes about half a minute. It includes `TestCorpusSelfMatch`,
which classifies every text in the corpus and fails if one is reported as a
different license.

The tests log what they check. Each scenario and each corpus text is a
subtest that logs the matches it found and the ones expected, and the
command-line tests log each command they run and its output. To read the
log:

```bash
go test -v ./...
```

To write the log and a summary with the number of scenarios and corpus
texts that passed:

```bash
go test -json ./... | python3 scripts/ci/test_report.py - --log test.log --summary summary.md
```

CI writes the same summary to the job summary of each run and keeps the log
as the `test-log-go-<version>` artifact for 30 days.

### Checking the generated data

The data files are generated from published sources. Each generator has a
check that builds its file again and compares it with the committed one:

```bash
python3 scripts/corpus/fetch_corpus.py --check              # the texts this fork added
python3 scripts/licensetype/build_license_types.py --check  # licensetype/licenses.json
go -C scripts/cryptography run . -check                     # cryptography/catalog/*.json
go -C scripts/modellicense run . -check                     # modellicense/catalog.json
python3 scripts/brand/build_brand_assets.py --check         # the README images
```

The first four need network access. They download their sources again:

- the license texts, from raw.githubusercontent.com and
  publications.europa.eu;
- the SPDX License List, ScanCode LicenseDB and choosealicense.com data;
- the Go release and the `golang.org/x/crypto` version that the Go
  cryptography catalogue is pinned to, and the pages of the Python
  documentation, pinned by URL and SHA-256;
- the model license texts from their publishers, pinned by URL and SHA-256.

The model license check also verifies that each published copy is
identified as its own entry, that changed copies need review, and that the
clause of every condition is in every copy.

To check a CBOM of `identify_cryptography` or a model BOM of
`identify_model_license` against the CycloneDX schemas:

```bash
pip install -r scripts/cyclonedx/requirements.txt
python3 scripts/cyclonedx/validate_bom.py cbom.json models.cdx.json
```

The banner, the diagrams and the footer of this README are generated in the
Soleex BV style. After a change to the generator, such as a new number,
rebuild the images. The script needs three Python packages, and the fonts
it uses are in [scripts/brand](scripts/brand/README.md):

```bash
pip install -r scripts/brand/requirements.txt
python3 scripts/brand/build_brand_assets.py
```

[docs/corpus.md](docs/corpus.md) explains how to add a license, a language
version or a regression scenario. The pull request rules are in
[CONTRIBUTING.md](CONTRIBUTING.md).

### Repository layout

Each scanner has its library packages at the top level, its command in
`cmd/`, and the generator of its data in `scripts/`:

| | Software licenses | Cryptography | Model licenses |
| --- | --- | --- | --- |
| **Library** | `classifier/`, `corpus/`, `spdx/`, `licensetype/` | `cryptography/` | `modellicense/` |
| **Command**, in `cmd/` | `identify_license/` | `identify_cryptography/` | `identify_model_license/` |
| **Data**, in the library | the texts in `corpus/`, and `licenses.json` in `licensetype/` | `catalog/`, one file for each language | `catalog.json` |
| **Generator**, in `scripts/` | `corpus/`, `licensetype/` | `cryptography/` | `modellicense/` |
| **Document** | [engine](docs/engine.md), [corpus](docs/corpus.md), [license types](docs/license-types.md) | [cryptography](docs/cryptography.md) | [model licenses](docs/model-licenses.md) |

<details>
<summary><b>The whole tree</b></summary>

<br>

```text
.
├── classifier/                 software licenses: the matching engine
├── corpus/                     software licenses: the license texts, embedded in the binary
│   ├── License/<SPDX-ID>/      full texts, one file per variant or language
│   ├── Header/<SPDX-ID>/       short notices put at the top of source files
│   ├── Supplement/<SPDX-ID>/   text that appears next to a license, such as a preamble
│   ├── provenance.json         source URL and SHA-256 of every text this fork added
│   └── testdata/scenarios/     regression cases: an input and the licenses it must report
├── spdx/                       software licenses: SPDX expressions and tags
├── licensetype/                software licenses: license types (licenses.json)
├── cryptography/               cryptography: the scanner and the CBOM
│   ├── catalog/                what each identifier means: go.json, python.json
│   └── testdata/<language>/    example files of each language, with the findings they must give
├── modellicense/               model licenses: the scanner and the model BOM (catalog.json)
├── cmd/
│   ├── identify_license/       the software license command
│   ├── identify_cryptography/  the cryptography command
│   └── identify_model_license/ the model license command
├── internal/                   code that only this module uses
│   ├── backend/, results/      identify_license: the file scanner and its results
│   ├── cyclonedx/              the shared BOM document and the official schemas
│   ├── printable/              makes text from scanned files safe to print
│   └── modelfixture/           tiny model stores for the model license tests
├── scripts/                    generators and checks; not part of the Go build
│   ├── corpus/                 fetch_corpus.py: downloads and checks the added texts
│   ├── licensetype/            build_license_types.py: builds licensetype/licenses.json
│   ├── cryptography/           builds cryptography/catalog/ from the Go and Python documentation
│   ├── modellicense/           builds modellicense/catalog.json from pinned license texts
│   ├── cyclonedx/              validate_bom.py: checks a BOM against the schemas
│   ├── evaluation/             the measurement behind docs/reliability.md
│   ├── ci/                     test_report.py: test log and summary from go test -json
│   └── brand/                  the README images: generator, fonts and the Soleex mark
├── docs/                       one document per scanner and topic; start at docs/README.md
└── .github/                    CI, the weekly source check, issue templates, README images
```

</details>

[docs/architecture.md](docs/architecture.md#where-the-code-is) says what is
in each file of the larger packages.

## Documentation

| | Document | What it covers |
| --- | --- | --- |
| 🧭 | [Architecture](docs/architecture.md) | How the three scanners and their packages are organised; the five-stage license pipeline, what this repository owns, integration rules |
| 📚 | [Corpus guide](docs/corpus.md) | Corpus layout, naming, provenance, adding licenses and scenarios |
| 🏷️ | [License types](docs/license-types.md) | Permissive, copyleft and other types; the most common licenses; where sources disagree |
| 🔐 | [Cryptography](docs/cryptography.md) | `identify_cryptography`: algorithms and protocols in Go and Python code, statuses from the documentation of each library, quantum risk, CycloneDX CBOM |
| 🤖 | [Model licenses](docs/model-licenses.md) | `identify_model_license`: license evidence of AI models on disk, the catalogue of custom model licenses, their conditions, the company profile and the AI Act flag |
| 📊 | [Reliability](docs/reliability.md) | How reliable detection is across a whole product: 700 npm packages and Go modules, every disagreement explained |
| 🗂️ | [Repository scans](docs/repository-scan.md) | `eu-classifier scan`: one report for a repository, from all three scanners; its JSON Schema and exit statuses |
| 🚦 | [Strict scans](docs/strict-scans.md) | `-strict`: tell a scan that found nothing from a scan that could not read everything; the diagnostic codes |
| 🇪🇺 | [EU licensing notes](docs/eu-licensing-notes.md) | EUPL versions, the official compatibility appendix, CeCILL variants |
| 🗺️ | [Roadmap](docs/roadmap.md) | Known gaps and planned work |
| ⚙️ | [Matching engine](docs/engine.md) | How a match is found: q-grams, search sets, scoring |

## License and attribution

The code is licensed under the [Apache License 2.0](LICENSE). It is derived
from google/licenseclassifier v2, Copyright Google Inc.; see [NOTICE](NOTICE)
for attribution and a summary of changes. This project is not affiliated with
or endorsed by Google.

License texts in `corpus/` remain subject to the terms of their authors. The
EU texts added by this fork come from the
[SPDX License List](https://spdx.org/licenses/) and the
[Official Journal of the European Union](https://eur-lex.europa.eu/legal-content/EN/TXT/?uri=CELEX:32017D0863)
(© European Union, https://eur-lex.europa.eu, reused under Commission Decision
2011/833/EU).

The license types in `licensetype/` use data from the
[ScanCode LicenseDB](https://scancode-licensedb.aboutcode.org/) (© nexB Inc.
and others, CC-BY-4.0) and [choosealicense.com](https://choosealicense.com/)
(© GitHub, Inc. and contributors, MIT).

---

<p align="center">
  <sub>Maintained by <b>Soleex BV</b> · <a href="docs/README.md">Documentation</a> · <a href="CONTRIBUTING.md">Contributing</a> · <a href="SECURITY.md">Security</a> · <a href="CHANGELOG.md">Changelog</a></sub>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/footer-dark.webp">
  <img alt="Nine Soleex robots in a row on a dark platform with lit green rings: a robot arm, a robot dog, a one-wheeled robot, a round floor robot, a humanoid, a hovering cube robot, a robot on tracks, a delivery robot and a drone. © 2026 Soleex BV, Apache-2.0, open source." src=".github/assets/footer-light.webp" width="100%">
</picture>
