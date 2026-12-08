<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.svg">
    <img alt="EU_license_classifier by Soleex BV: software licenses, cryptography and AI model licenses" src=".github/assets/banner-light.svg" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/SoleexTech/EU_license_classifier/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/SoleexTech/EU_license_classifier/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/SoleexTech/EU_license_classifier"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/SoleexTech/EU_license_classifier.svg"></a>
  <img alt="Go 1.22 or newer" src="https://img.shields.io/badge/go-1.22%2B-00ADD8?logo=go&logoColor=white">
  <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
  <a href="CHANGELOG.md"><img alt="Release: v0.1.0" src="https://img.shields.io/badge/release-v0.1.0-2ecc71"></a>
</p>

<p align="center">
  <a href="#software-licenses"><b>Software licenses</b></a> ·
  <a href="#cryptography"><b>Cryptography</b></a> ·
  <a href="#model-licenses"><b>Model licenses</b></a> ·
  <a href="#quick-start"><b>Quick start</b></a> ·
  <a href="docs/README.md"><b>Documentation</b></a> ·
  <a href="docs/roadmap.md"><b>Roadmap</b></a>
</p>

**EU_license_classifier** is three scanners in one Go module. Each is a
command-line tool and a Go library. Each works offline and writes text or
JSON.

| | Scanner | What it tells you | Command |
| --- | --- | --- | --- |
| 📄 | [**Software licenses**](#software-licenses) | Which license texts, notices and `SPDX-License-Identifier` tags a file contains, where, how confident the match is, and what type of license it is (permissive, copyleft, ...) | `identify_license` |
| 🔐 | [**Cryptography**](#cryptography) | Which algorithms and protocols a Go program uses, with their parameters, which of them are broken, insecure or deprecated, and which a quantum computer could break | `identify_cryptography` |
| 🤖 | [**Open-weight model licenses**](#model-licenses) | Which license each AI model on disk declares and ships, what that license requires, and which of its conditions apply to your company | `identify_model_license` |

The license scanner is a maintained fork of the v2 engine of
[google/licenseclassifier](https://github.com/google/licenseclassifier), which
Google has archived, extended with the license texts that matter in Europe.
The cryptography and model license scanners were written for this project.

> [!IMPORTANT]
> **Not legal advice.** The scanners report what files contain: license
> texts, cryptographic algorithms, the terms of a model license. They do not
> decide whether you may use, combine or distribute anything. Treat their
> output as input for a human review.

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
    <img alt="Mind map of EU_license_classifier. Software licenses (identify_license): license texts with a confidence of 0.8 to 1.0, notices and copyright lines in source files, SPDX tags parsed and checked, license type from permissive to network copyleft, network clauses. Cryptography (identify_cryptography): algorithms and protocols in Go code; broken, insecure and deprecated ones quoted from the Go documentation; quantum risk (vulnerable, hybrid, resistant); 61 official Go packages catalogued. Model licenses (identify_model_license): open-weight AI models on disk; Hugging Face, GGUF, safetensors and Ollama; 73 custom licenses identified by fingerprint; the conditions that apply to your company; the EU AI Act open-source flag. Use: three command-line tools, a Go library for each scanner, data embedded so it works offline, exit status for CI. Corpus: 346 licenses, 430 texts and 88 notices; EUPL-1.2 in all 23 EU languages; CeCILL B, C and 2.x, LiLiQ, Etalab; source and SHA-256 of every text. Output: SPDX ID, type, confidence and lines; text or JSON; CycloneDX CBOM and model BOM; 86 SPDX exceptions and typed expressions. Trust: 141 regression scenarios, 518 corpus self-matches, fuzz-tested parsers and file readers, measured on 700 real components. Pipeline: license detection covers stage 1 (tags) and stage 2 (text matching) of five." src=".github/assets/mindmap-light.svg" width="100%">
  </picture>
</p>

## Quick start

Requires Go 1.22 or newer. Install the scanners you need:

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_license@latest
```

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_cryptography@latest
```

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_model_license@latest
```

| To find | Run | Details |
| --- | --- | --- |
| The licenses in a project | `identify_license -headers path/to/project` | [Software licenses](#software-licenses) |
| The cryptography of a Go program | `identify_cryptography -cbom cbom.json ./...` | [Cryptography](#cryptography) |
| The licenses of the AI models on this machine | `identify_model_license -huggingface -ollama` | [Model licenses](#model-licenses) |

All three print a report, write JSON with `-json FILE`, and set an exit
status that a CI job can check. To use them from Go code, see the
[Go library](#go-library).

## Software licenses

`identify_license` reads files (a `LICENSE`, a source file with a license
header, a README) and tells you **which license texts they contain, where,
and how confident the match is**, and which licenses their
`SPDX-License-Identifier` tags declare.

- **EUPL-1.2 in all 23 official languages**, taken from the Official Journal
  of the EU. Each match names the language it found.
- **The CeCILL family told apart.** CeCILL-B (permissive), CeCILL-C (weak
  copyleft) and CeCILL 2.x (strong copyleft) are no longer confused.
- **European public-sector licences**: Etalab, Datenlizenz Deutschland,
  OGL-UK, NLOD, LiLiQ and the EU ports of Creative Commons.
- **The licenses everyone uses**, tested: all 47 licenses on
  choosealicense.com, from MIT and Apache-2.0 to GPL, AGPL and MPL, plus the
  notices people put at the top of source files.
- **SPDX tags read and checked.** `SPDX-License-Identifier` tags are parsed
  as SPDX expressions (`AND`, `OR`, `WITH`, `+`) and checked against the SPDX
  License List and its exceptions.
- **License types.** Every match and every tag gets a type (permissive,
  weak, strong or network copyleft, public domain, source-available, ...)
  from the SPDX License List and ScanCode LicenseDB, with quoted evidence
  where the type was reviewed.
- **A traceable corpus.** Every text this fork added has its source URL and
  SHA-256 in [`corpus/provenance.json`](corpus/provenance.json), and a weekly
  job checks the sources for changes.
- **Self-contained.** Pure Go, with the corpus embedded in the binary:
  classifying needs no network access and no external tools.

### Command line

```bash
identify_license -headers path/to/LICENSE path/to/src/
```

For a project with a German EUPL-1.2 `LICENSE` file, a Java source file
that carries the EUPL notice, and a C file with an SPDX tag:

```text
/work/project/LICENSE EUPL-1.2 (type: weak-copyleft, network: true, variant: license.de.txt, confidence: 1, start: 1, end: 324)
/work/project/src/Main.java Copyright:Copyright (variant: , confidence: 1, start: 2, end: 2)
/work/project/src/Main.java EUPL-1.2 (type: weak-copyleft, network: true, variant: header.txt, confidence: 1, start: 4, end: 15)
/work/project/src/util.c Tag:GPL-2.0+ (type: strong-copyleft, variant: SPDX-License-Identifier, problem: GPL-2.0+ is deprecated; use GPL-2.0-or-later, confidence: 1, start: 1, end: 1)
```

Directories are scanned recursively, and paths are printed in absolute form.
A tag is reported as `Tag:` and its expression, with the type of the
expression as a whole and any problem with it: an identifier that is not on
the SPDX list, or a deprecated one. Files that look binary (images, fonts,
archives) and files larger than 16 MiB are skipped, and each is named on
standard error. Only regular files are read: a link to a directory, a named
pipe or a device is passed over.

<details>
<summary><b>Useful flags</b></summary>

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

`identify_license -h` lists every flag. The exit status is 0 when something
was found and everything could be read. It is 1 when nothing was found, when
a path or a file could not be read, when the time limit passed (what was
found is still printed and written), or when the report could not be written
to standard output. It is 2 for a usage error.

</details>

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

Each of these cases is a regression test in [`corpus/testdata/scenarios/`](corpus/testdata/scenarios), and
`TestCorpusSelfMatch` checks that every one of the 518 license and header
texts in the corpus is recognised as itself.

### How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/flow-dark.svg">
    <img alt="How a scan works: your files and directories are read and binary files skipped; then SPDX-License-Identifier tags are parsed, checked and typed (stage 1), and license texts are matched: tokenise, frequency filter, q-gram search, score, resolve overlaps (stage 2). The results give the SPDX ID, type, confidence and line range of every match, printed as text or written as JSON, for the next stages: curation, EU policy, SBOM." src=".github/assets/flow-light.svg" width="100%">
  </picture>
</p>

Every file is read twice, independently:

- **Its tags.** Each `SPDX-License-Identifier:` line is parsed as an SPDX
  expression, every identifier is checked against the SPDX License List, and
  the expression as a whole gets a type. A tag is what the author declares.
- **Its text.** The text is tokenised (case, punctuation, whitespace and
  copyright lines do not matter), compared with the 518 license and notice
  texts of the corpus, and every region that matches one of them with a
  confidence of at least 0.8 is reported. A text match is evidence of what
  the file contains.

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
license compatibility or write SBOMs; those are other stages, and
[docs/architecture.md](docs/architecture.md) describes each of them and the
rules for wiring them together.

### How reliable is it?

Measured on the full dependency trees of two real products, 545 npm packages
and 155 Go modules, against the package metadata and a second, independent
detector ([google/licensecheck](https://github.com/google/licensecheck), the
one behind pkg.go.dev):

| Evidence | Result |
| --- | --- |
| License files | All 689 components with a license file recognised; 704 matches, every one at confidence 0.91 or more |
| Second detector | Same licenses for 681 of 689 components (98.8 %). Of the 8 differences, 7 are references such as "waived via CC0", which this classifier does not count by design, and 1 is a naming difference |
| Package metadata | npm's `license` field agrees with the files for 527 of 545 packages (97 %) |
| SPDX tags | 1,433 tag lines, all well formed |
| Needs a person | About 4 % of components: 25 of 545 npm packages, 4 of 155 Go modules |

[docs/reliability.md](docs/reliability.md) explains every disagreement, the
three detection defects the measurement found (all fixed), and how to use
the results in a software supply chain: what can be accepted automatically
and what needs a review.

### Reading the results

| Field | Meaning |
| --- | --- |
| `Name` | SPDX license identifier, e.g. `EUPL-1.2`, `CECILL-B`. Texts that are not on the SPDX list have a `LicenseRef-` name, e.g. `LicenseRef-Android-SDK`. `Copyright` for a copyright line. |
| `MatchType` | `License` (full text), `Header` (a short notice that points to a license), `Copyright`, `Supplement` (text that appears next to a license, such as a preface), or, in `identify_license`, `Tag` for an `SPDX-License-Identifier` tag. |
| `Variant` | The corpus file that matched. For EUPL-1.2 this is the **language**: `license.fr.txt` is the French text, `license.txt` the English one. |
| `Confidence` | 0.8 to 1.0. 1.0 is an exact match after normalisation (case, punctuation, whitespace and copyright lines are ignored). |
| `StartLine`, `EndLine` | 1-based line range of the match in the input. |

A file can contain several matches: a dual-licensed `LICENSE` file returns
both `EUPL-1.2` and `MIT`.

The command-line tool also prints the license **type** (see below) and
`network: true` when the license's obligations also apply to use over a
network. Its `-json` output has the same fields as `Type` and `Network`, and,
for a tag, `Licenses` (the identifiers in the expression) and `Problems`.

Where a file has both a tag and a text match and they differ, the file needs
a person to look at it. How the different kinds of evidence compare across a
whole product is measured in [docs/reliability.md](docs/reliability.md).

### Common licenses and their types

The licenses that make up most of open source are all in the corpus, and
each has a regression scenario built from its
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

Beyond these, every identifier on the SPDX License List has a type, and so
does every `LicenseRef-` text in the corpus. Source-available licenses
(`BUSL-1.1`, `SSPL-1.0`, `Elastic-2.0`) and non-commercial ones
(`CC-BY-NC-4.0`, `PolyForm-Noncommercial-1.0.0`) are recognised and typed as
such. [docs/license-types.md](docs/license-types.md) explains each type,
where it comes from, and where the sources (ScanCode LicenseDB and GitHub's
choosealicense.com) disagree.

### EU coverage

Texts added by this fork, each traceable to its source through
[`corpus/provenance.json`](corpus/provenance.json):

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
texts) and 24 supplements. What "Licensed under the EUPL" means, and the
official compatibility appendix, are explained in
[docs/eu-licensing-notes.md](docs/eu-licensing-notes.md).

### Known limitations

The matcher is tuned for precision: it reports a license only when most of
its text is present. These gaps are known and tracked in the
[roadmap](docs/roadmap.md):

- **REUSE metadata is not read.** `SPDX-License-Identifier` tags are, but
  `REUSE.toml` and `.reuse/dep5`, which declare the license of files that
  cannot carry a tag, are not yet.
- **The classifier knows texts, not scope.** It does not know which files a
  license file covers (`LICENSE.docs`), which files end up in a product, or
  what a prebuilt binary bundles. [docs/reliability.md](docs/reliability.md)
  shows how much this matters and how to supply the scope.
- **Very short statements are not detected.** A bare "Licensed under the
  EUPL", "MIT © Example" or a link to a license is a handful of words that
  text matching cannot tell apart from prose. Per the EUPL guidelines the
  first means *EUPL-1.2-or-later*.
- **`-only` and `-or-later` are not distinguished in text matches.** GPL,
  LGPL and AGPL texts are reported with the deprecated IDs `GPL-2.0`,
  `GPL-3.0`, `LGPL-2.1`, …; a tag says which applies.
- **Exceptions are part of the name in text matches.** A GPL text with the
  Classpath exception is reported as `GPL-2.0-with-classpath-exception`, not
  as the SPDX expression `GPL-2.0-only WITH Classpath-exception-2.0` that a
  tag would carry.
- **EUPL notices are matched in English only.** Full EUPL texts are matched
  in all 23 languages.
- **CeCILL French originals are missing** except for CeCILL 1.0 and 2.1:
  the official source currently serves an incomplete TLS certificate chain.
- **Copyright holders are not extracted.** Copyright lines are located, but
  the holder is not parsed out. A line is taken for a notice when it has a
  year, a `(c)` or `©` mark, or one of the forms "Copyright The X Authors",
  "Copyright Contributors to X" and `SPDX-FileCopyrightText:`; a bare
  "Copyright Example Inc." is not, because it cannot be told apart from
  license text such as "Copyright Holder means ...".

The limits of the other two scanners are in their documents:
[cryptography](docs/cryptography.md#limits) and
[model licenses](docs/model-licenses.md#limits).

## Cryptography

`identify_cryptography` lists the cryptography a Go program uses, so that
you can find what is weak today and what a quantum computer could break.

- **What it reads.** Go source code: the uses of the standard library's
  `crypto/...` packages and of `golang.org/x/crypto` (61 packages
  catalogued). It reads the code as text, without running or compiling it.
- **What it reports.** Each algorithm or protocol with the parameters the
  code shows: `AES-256-GCM`, `RSA-PSS-SHA-256`, `ECDSA-P-384`, TLS cipher
  suites with their IANA identifiers, SSH algorithms with their SSH names.
- **Status.** Broken, insecure or deprecated, only where the Go
  documentation says so, with the sentence quoted.
- **Quantum risk.** Vulnerable, hybrid or resistant.
- **Output.** Text, JSON, and a CycloneDX cryptography bill of materials
  (CBOM), version 1.7 or 1.6.

```bash
identify_cryptography -cbom cbom.json ./...
```

```text
seal.go:19:15 AES-256-GCM (ae, mode: gcm, symbol: crypto/cipher.NewGCM)
keys.go:21:13 RSA-2048 (pke, quantum: vulnerable, symbol: crypto/rsa.GenerateKey)
legacy.go:17:9 MD5 (hash, status: broken, symbol: crypto/md5.Sum)
client.go:21:3 TLS without certificate verification (protocol: tls, status: insecure, symbol: crypto/tls.Config.InsecureSkipVerify)
```

`-cbom` writes a CycloneDX 1.7 cryptography bill of materials (`-cbom_spec
1.6` for 1.6), and `-json` the assets with every place each is used. The
output never names a file by its absolute path, so a report does not record
where the scan ran. The exit status is 0 when cryptography was found, and 1
when nothing was found or something could not be scanned: the report is
then not complete. It is also 1 when the report could not be written to
standard output.

It reads Go code only, one file at a time and without type information: a
key size that comes from another file is not followed, and cryptography
from third-party libraries or cgo is not seen. A status is set only where
the Go documentation gives one, so no status does not mean "approved". How
it works, its sources and its limits:
[docs/cryptography.md](docs/cryptography.md).

## Model licenses

`identify_model_license` finds the open-weight AI models stored on a machine
and says which license each is under and what that license asks of you.

- **What it reads.** Hugging Face caches, model folders, GGUF and
  safetensors files and the Ollama store. It reads headers and small text
  files only: weights are never loaded, PyTorch files are never opened, and
  nothing is fetched. Only `-verify_blobs` reads an Ollama model layer in
  full, once, to check its digest; nothing of it is parsed.
- **Label and text.** Every license a model declares (model card, GGUF
  header) and every license text it ships, side by side. SPDX and OpenMDW
  texts are identified with the corpus.
- **Custom model licenses.** 73 license and use policy texts (Llama, Gemma,
  Qwen, Tencent, Kimi, MiniMax and more) are identified from fingerprints.
  The catalogue holds hashes, never the texts.
- **Conditions.** User and revenue thresholds, hosting gates, EU
  exclusions, use policies, attribution and naming duties, each with the
  clause quoted from the model's own file. With a company profile, each
  condition applies, does not apply or needs review.
- **EU AI Act.** A flag for the license condition of the open-source
  exemption, with its reasons.
- **Output.** Text, JSON, and a CycloneDX bill of materials (1.7 or 1.6)
  with one `machine-learning-model` component per model.
- **What needs a person.** A custom license, a changed copy, a text the
  scanner does not identify, a label with no text, labels that disagree, a
  use policy in the place of the license, and a fine-tune whose base model
  is under other terms or under a license that is not fully known. What the
  scanner does not know is never reported as fine.

```bash
identify_model_license -huggingface -ollama ~/models
```

```bash
identify_model_license -profile company.json -bom models.cdx.json ~/models
```

```text
llama-3.2-3b
  declared   license: llama3.2 → LicenseRef-scancode-llama-3.2-license-2024 (Llama 3.2 Community License Agreement, a custom license in the catalogue) (README.md)
  text       LICENSE.txt: Llama 3.2 Community License Agreement (2024-09-25, Hugging Face copy) [LicenseRef-scancode-llama-3.2-license-2024], exact copy
  text       USE_POLICY.md [use-policy]: Llama 3.2 Acceptable Use Policy [LicenseRef-Meta-Llama-3.2-AUP], exact copy
  terms      Llama 3.2 Community License Agreement [LicenseRef-scancode-llama-3.2-license-2024], from LICENSE.txt
  condition  user-threshold, does not apply: If the licensee's products had more than 700 million monthly active users in the month before the Llama 3.2 release, ...
             why: 50,000 monthly active users, threshold 700,000,000
  ...
  terms      Llama 3.2 Acceptable Use Policy [LicenseRef-Meta-Llama-3.2-AUP], from USE_POLICY.md
  condition  territory, needs review: Meta grants no rights to the multimodal Llama 3.2 models to individuals domiciled in, or companies with their principal place of business in, the EU; ...
             why: principal place of business NL is in EU; only for multimodal models or rights: check whether this model is one
  AI Act     license condition likely not met
             likely not met: a user threshold (Llama 3.2 Community License Agreement); Guidelines para 83
             ...
  review     custom-license: LICENSE.txt is the Llama 3.2 Community License Agreement (2024-09-25, Hugging Face copy), an exact copy: ...
  review     conditions-apply: with the profile, conditions that limit the license: territory needs review (Llama 3.2 Acceptable Use Policy)
  result     needs review
```

`-huggingface` and `-ollama` add the default Hugging Face cache and Ollama
store; any path may be a cache, a model folder or a GGUF or safetensors
file. A custom model license is identified as an exact copy, the same text
in another layout, a template with its model name filled in, or a text
similar to one (a changed copy). `-profile` reads a small JSON file with
your company's facts (place of business, users, revenue, whether you host
or redistribute models). `-bom` writes the CycloneDX bill of materials
(`-bom_spec 1.6` for 1.6). The exit status is 3 when a model needs review.
Usage, every finding, the catalogue, the conditions and the AI Act flag:
[docs/model-licenses.md](docs/model-licenses.md).

## Go library

| Scanner | Package | What it does |
| --- | --- | --- |
| Software licenses | [`classifier`](classifier) | The matching engine: tokenises a text and finds the license texts in it |
| | [`corpus`](corpus) | The license texts, embedded; `corpus.DefaultClassifier()` is ready to use |
| | [`spdx`](spdx) | SPDX expressions and `SPDX-License-Identifier` tags |
| | [`licensetype`](licensetype) | The type of each license: permissive, copyleft, network clause, ... |
| Cryptography | [`cryptography`](cryptography) | Finds the algorithms and protocols in Go source, and writes the CBOM |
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

To list the cryptography of a Go file, use the `cryptography` package:

```go
import "github.com/SoleexTech/EU_license_classifier/cryptography"

s, err := cryptography.New()
findings, err := s.ScanFile("server.go")         // one Finding per use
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

The suite runs in under 20 seconds. It includes `TestCorpusSelfMatch`, which
classifies every text in the corpus and fails if any is reported as a
different license.

The tests log what they check: each scenario and corpus text is a subtest
that logs the matches it found and the ones expected, and the
`identify_license` tests log each command they run and its output. To read
the log, and a summary with the number of scenarios and corpus texts that
passed:

```bash
go test -v ./...
```

```bash
go test -json ./... | python3 scripts/ci/test_report.py - --log test.log --summary summary.md
```

CI writes the same summary to the job summary of each run and keeps the log
as the `test-log-go-<version>` artifact for 30 days.

To re-download the texts this fork added and compare them, and the committed
files, with the recorded checksums, and to rebuild the license-type data and
compare it with the committed file (both need access to
raw.githubusercontent.com; the first also to publications.europa.eu):

```bash
python3 scripts/corpus/fetch_corpus.py --check
```

```bash
python3 scripts/licensetype/build_license_types.py --check
```

The cryptography catalogue is generated from the Go documentation by a
separate Go module that fetches the Go release it is pinned to. To check
that it is up to date:

```bash
go -C scripts/cryptography run . -check
```

The model license catalogue (the Hugging Face Hub's license labels, and the
fingerprints and conditions of 73 custom model license texts) is built the
same way, from copies pinned by commit and SHA-256. It also checks that each
copy is identified as its own entry, that changed copies need review, and
that the clause of every condition is in every copy:

```bash
go -C scripts/modellicense run . -check
```

A CBOM of `identify_cryptography` or a model BOM of
`identify_model_license` is checked against the CycloneDX schemas with:

```bash
pip install -r scripts/cyclonedx/requirements.txt
python3 scripts/cyclonedx/validate_bom.py cbom.json models.cdx.json
```

The banner, the diagrams and the footer of this README are SVGs generated
in the Soleex BV style from the numbers above; after changing them, rebuild
the images (CI checks that they are up to date). The script needs three
Python packages, and the fonts it uses are in [scripts/brand](scripts/brand/README.md):

```bash
pip install -r scripts/brand/requirements.txt
python3 scripts/brand/build_brand_assets.py
```

Adding a license, a language version or a regression scenario is explained
in [docs/corpus.md](docs/corpus.md); the pull request rules are in
[CONTRIBUTING.md](CONTRIBUTING.md).

### Repository layout

Each scanner has its library packages at the top level, its command in
`cmd/`, and the generator of its data in `scripts/`:

| Scanner | Library | Command | Data and its generator | Document |
| --- | --- | --- | --- | --- |
| Software licenses | `classifier/`, `corpus/`, `spdx/`, `licensetype/` | `cmd/identify_license/` | `corpus/` texts and `provenance.json` (`scripts/corpus/`), `licensetype/licenses.json` (`scripts/licensetype/`) | [engine](docs/engine.md), [corpus](docs/corpus.md), [license types](docs/license-types.md) |
| Cryptography | `cryptography/` | `cmd/identify_cryptography/` | `cryptography/catalog.json` (`scripts/cryptography/`) | [cryptography](docs/cryptography.md) |
| Model licenses | `modellicense/` | `cmd/identify_model_license/` | `modellicense/catalog.json` (`scripts/modellicense/`) | [model licenses](docs/model-licenses.md) |

```text
.
├── classifier/               software licenses: the matching engine (package classifier)
├── corpus/                   software licenses: the license texts, embedded in the binary (package corpus)
│   ├── License/<SPDX-ID>/    full texts, one file per variant or language
│   ├── Header/<SPDX-ID>/     short notices put at the top of source files
│   ├── Supplement/<SPDX-ID>/ text that appears next to a license, such as a preamble
│   ├── provenance.json       source URL and SHA-256 of every text this fork added
│   └── testdata/scenarios/   regression cases: an input and the licenses it must report
├── spdx/                     software licenses: SPDX expressions and SPDX-License-Identifier tags (package spdx)
├── licensetype/              software licenses: license types, data in licenses.json (package licensetype)
├── cryptography/             cryptography: the scanner for Go code and the CBOM; catalogue in catalog.json (package cryptography)
├── modellicense/             model licenses: readers, identification, conditions, AI Act flag and BOM; catalogue in catalog.json (package modellicense)
├── cmd/
│   ├── identify_license/     the software license command-line tool
│   ├── identify_cryptography/  the cryptography command-line tool
│   └── identify_model_license/ the model license command-line tool
├── internal/                 code only the commands, the BOM writers and the tests use
│   ├── backend/, results/    identify_license: the concurrent file scanner and its result format
│   ├── cyclonedx/            the CycloneDX document that the CBOM and the model BOM share; the official schemas in schemas/
│   └── modelfixture/         model license tests: tiny model stores built in a temporary folder
├── scripts/                  tools that are not part of the Go build, one folder per job
│   ├── corpus/               fetch_corpus.py: re-downloads the added texts and checks them
│   ├── licensetype/          build_license_types.py: builds licensetype/licenses.json
│   ├── evaluation/           evaluate_aggregate.py and lcref/: the reliability measurement
│   ├── cryptography/         builds cryptography/catalog.json from the Go documentation
│   ├── modellicense/         builds modellicense/catalog.json from pinned copies of the texts
│   ├── cyclonedx/            validate_bom.py: checks a CBOM or a model BOM against the CycloneDX schemas
│   ├── ci/                   test_report.py: test log and summary from go test -json
│   └── brand/                build_brand_assets.py, fonts and mark: the README images
├── docs/                     one document per scanner and topic; start at docs/README.md
└── .github/                  CI, the weekly source drift check, issue templates, README images
```

## Documentation

| | Document | What it covers |
| --- | --- | --- |
| 🧭 | [Architecture](docs/architecture.md) | How the three scanners and their packages are organised; the five-stage license pipeline, what this repository owns, integration rules |
| 📚 | [Corpus guide](docs/corpus.md) | Corpus layout, naming, provenance, adding licenses and scenarios |
| 🏷️ | [License types](docs/license-types.md) | Permissive, copyleft and other types; the most common licenses; where sources disagree |
| 🔐 | [Cryptography](docs/cryptography.md) | `identify_cryptography`: algorithms and protocols in Go code, statuses from the Go documentation, quantum risk, CycloneDX CBOM |
| 🤖 | [Model licenses](docs/model-licenses.md) | `identify_model_license`: license evidence of AI models on disk, the catalogue of custom model licenses, their conditions, the company profile and the AI Act flag |
| 📊 | [Reliability](docs/reliability.md) | How reliable detection is across a whole product: 700 npm packages and Go modules, every disagreement explained |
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
