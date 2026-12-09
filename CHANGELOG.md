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
  reported. A parameter is named only when the code fixes it: a key size from
  a variable that is assigned again stays general (`RSA`, not `RSA-4096`).
  The output never names a file by its absolute path. Only regular files up
  to `-max_size` (16 MiB) are read, and a path that cannot be read is
  reported while the others are still scanned (exit status 1). See
  [docs/cryptography.md](docs/cryptography.md).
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
- The model license catalogue, step 2 of that design: 73 custom model
  license and use policy texts from 16 publishers (Meta, Google, NVIDIA,
  Stability AI, xAI, Mistral AI, Alibaba Cloud, DeepSeek, Tencent, Moonshot
  AI, MiniMax, Z.ai, LG, NAVER, Baidu, Apple), from 110 copies pinned by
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
- Model license conditions, step 3 of that design: 325 conditions of 13
  types (commercial use, user and revenue thresholds, hosting gates,
  territories, use policies, outputs, distribution, attribution, naming,
  remote restriction, updates, governing law) for the 73 texts, written in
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
- `internal/cyclonedx`: the CycloneDX document that the cryptography BOM and
  the model BOM both write, in one place.
- The README, [docs/architecture.md](docs/architecture.md) and the
  contributor guide present the three scanners side by side: what each
  reads, what it reports, and which folders belong to it.
- 21 SPDX licenses whose text was reported under another name: FSL-1.1-MIT,
  FSL-1.1-ALv2, BSD-3-Clause-No-Nuclear-License,
  BSD-3-Clause-No-Nuclear-License-2014, BSD-3-Clause-No-Nuclear-Warranty,
  BSD-3-Clause-No-Military-License, MS-LPL, NPOSL-3.0, UCL-1.0, TGPPL-1.0,
  HPND-export-US, HPND-export2-US, HPND-export-US-modify, PPL, FSFAP,
  Spencer-94, MIT-feh, MIT-advertising, OpenSSL-standalone, SMLNJ and GD.
  The corpus also has the `-only` notices of GPL-2.0, GPL-3.0 and AGPL-3.0
  from the SPDX License List, and the SPDX texts of NCL, hdparm,
  Bitstream-Vera and Info-ZIP next to the inherited ones. All come from the
  pinned SPDX release, with their SHA-256 in `corpus/provenance.json`.
- 11 regression scenarios, among them GPL-3.0-only and AGPL-3.0-only notices,
  FSL-1.1-MIT with its notice filled in, MS-LPL, an Autoconf macro under
  FSFAP and NTP with its notice and name filled in.

### Changed

- `identify_license` goes on after a path or a file it cannot read: the
  problem is named on standard error, the other paths are scanned, the
  results are printed and written, and the exit status is 1. It used to stop
  without results. `-timeout` works the same way: it is the limit for the
  whole run, and what was found is printed.
- `identify_license` reads regular files only. In a directory, a link to a
  file is read; a link to a directory, a link that leads nowhere, a named
  pipe, a socket and a device are skipped and named on standard error, so a
  scan cannot hang or go round in circles. A path given twice is scanned
  once.
- `identify_license -max_size BYTES` (default 16 MiB, `0` for no limit):
  larger files are skipped and named on standard error.
- `identify_license -json` writes its file on every run, as an empty list
  when nothing is found.
- `identify_license` exits with status 2 for a wrong flag value: an
  `-ignore_paths_re` expression that does not compile (it was 1), `-tasks`
  below 1 (it hung or panicked) and a negative `-max_size`.
- The type of `X WITH E` takes the exception into account only when `X` is
  copyleft, because an exception can relax copyleft and nothing else:
  `BUSL-1.1 WITH LLVM-exception` is source available (it was permissive) and
  `CC-BY-NC-4.0 WITH Classpath-exception-2.0` is non-commercial (it was weak
  copyleft).
- `licensetype.Lookup` tries the identifier as written before it drops a
  trailing `+`, so `GPL-2.0+` returns the entry of that deprecated
  identifier. `Lookup` and `All` return copies.
- `scripts/corpus/fetch_corpus.py --check` also compares the committed files
  with the recorded checksums, and so does `go test` (`TestProvenanceManifest`).
- The README's overview and footer are 3D pictures at 4K: the four stations
  (license texts, license types, cryptography, reports) on a lit island, and
  the Soleex robots in a row. `scripts/brand/blender3d.py` path traces them
  in Blender's Cycles from the Soleex 3D kit and the scenes of
  `scripts/brand/scene3d.py`; the binary-wordmark footer is gone.
- The mind map has two new cards, Cryptography and Output.
- The README is reorganised for reading. The quick start comes first and
  ends with one table of the exit statuses. Each scanner has the same parts:
  what it reports, how to run it, how to read the report, its flags and its
  limits. The sample reports of `identify_cryptography` and
  `identify_model_license` come from the example files of the repository, so
  anyone can reproduce them. `docs/architecture.md` says what is in each
  file of the larger packages.
- `identify_model_license`, reviewed before its first release. What it does
  not know is never reported as fine:
  - A license file is standard text only when it matches the corpus text
    word for word. A copyright line, "All rights reserved", a title made of
    the license's name, list numbers and filled-in placeholders are
    forgiven; any other word, also one in a title or a copyright line,
    gives "with changes", which needs review. A file with only a license's
    title or preface is `notice-only`. The usual BSD-3-Clause, ISC and NTP
    files now read as standard text.
  - Signs such as `$`, `€` and `©` count as words, so a catalogue copy that
    differs only in them is similar, not the same text.
  - New findings `use-policy-as-license` and `base-license-unknown`;
    `more-permissive-than-base` also covers a base model under other terms.
    A license text that is not identified keeps the license from being
    concluded, and the AI Act flag then needs review.
  - Profile: `commercial_use: false` next to a research-only license, a
    number exactly at a threshold and an empty `places_of_use` need review;
    GB and UK, GR and EL are read as the same country.
  - Every limit of the readers gives a `file-not-read` finding: more than 64
    texts, 1,024 weight files or 256 Ollama layers in a model, an Ollama
    manifest that is not read, a folder that cannot be listed. More than
    20,000 files and folders under one path gives one error and stops that
    path.
  - A file is opened without following a link put in its place and without
    waiting for a pipe, and a file that changes while it is opened is
    refused. A pipe, a socket or a device named like a license file is
    reported as not read, not taken for a missing license.
  - `-huggingface` and `-ollama` skip a store that is not there. Datasets
    and Spaces of a Hugging Face cache are skipped, and an Ollama store
    reached by two names is scanned once.
  - The BOM keeps a declared SPDX expression whole and writes other names
    as named licenses. The JSON report gains `clause`, `via`, `unknown` and
    `alternatives`.
  - Go API: the package variable `AIActReminders` is gone (each report has
    its own copy) and `(*GGUF).String` is now `StringValue`.
- The PIL license text inherited from google/licenseclassifier is a variant
  of `MIT-CMU` (`License/MIT-CMU/pil.txt`), no longer `LicenseRef-PIL`. The
  SPDX `MIT-CMU` text allows its wording and lists Pillow's LICENSE among
  its references; Pillow declares `MIT-CMU` too.
- The CycloneDX schemas moved to `internal/cyclonedx/schemas` and the BOM
  validator to `scripts/cyclonedx/validate_bom.py`, because the cryptography
  BOM and the model BOM both use them.

### Fixed

- A scan could end in a panic (a send on a closed channel) when many files
  were classified at once, and `classifier.Match` was not safe to call from
  several goroutines: the diff step wrote into the shared corpus text.
- UTF-16 files that start with a byte order mark were skipped as binary.
  They are decoded and classified.
- A line longer than 4 MiB stopped the tag scan of a file, and
  `-include_text` failed on lines longer than 64 KiB.
- An SPDX tag with deeply nested parentheses could overflow the stack. An
  expression nested more than 32 levels, or longer than 4,096 bytes, is now a
  problem on the tag, and the long one is cut in the output.
- A tag in a comment that ends in `-#}`, `-%>` or `--]]` kept a trailing
  hyphen and did not parse.
- `-ignore_paths_re 'vendor|vendor_old'` skipped only names that matched the
  first alternative as a whole. Each expression now has to match the whole
  name or path.
- `-trace_phases` and `-trace_licenses` printed nothing. They print to
  standard error.
- Matches that are equal in file, lines and name were printed in a varying
  order.
- The GitHub rule lists (permissions, conditions, limitations) of 47
  licenses in `licensetype/licenses.json` held the wrong items: the list
  reader of the generator ran past the end of each list. Nothing else in the
  file changed.
- `classifier.LoadLicenses` read the wrong path parts when the directory was
  given as `corpus/` or `./corpus`.
- An input that ended in the middle of a UTF-8 character made the tokenizer
  read bytes left over in its buffer.
- A file or folder name, a model card value or a GGUF string with a newline,
  a terminal escape sequence or a bidirectional control could add or hide
  lines in the text output of the three commands. Such characters are now
  escaped (`\n`, `\x1b`, `\u202e`) in the text report and in error
  messages. JSON and CycloneDX output were not affected.
- `identify_model_license` skipped a license kept as a document
  (`LICENSE.pdf`, `.html`, `.htm`, `.docx`, `.doc`, `.odt`, `.rtf`), and a
  model whose only license file was a PDF was reported as having no license
  file. The file is now listed as not read, which needs review.
- The NVIDIA Open Model License of 2025-10-24, in the layout of the Cosmos
  repositories (wrapped lines, a source line and a copyright line), was
  reported only as similar to the catalogued text. It is a catalogue entry
  of its own, with the same conditions.
- When the report could not be written to standard output (a full disk),
  the three commands ended with the exit status of a complete report. They
  now say so on standard error and exit with status 1; the `-json`, `-cbom`
  and `-bom` files are still written.
- `identify_model_license` listed a model once for each path that reached
  it (`models models/llama`, the same folder twice, a link to it), which
  counted it twice in the summary and the BOM. It is listed once.
- The CC-BY-NC-4.0, CC-BY-NC-SA-4.0, CC-BY-ND-4.0 and CC-BY-NC-ND-4.0 legal
  code, as published with its preface, was reported with `Supplement:`
  matches of CC-BY-4.0 and CC-BY-SA-4.0, and `identify_model_license` called
  it a text with changes that needs review. The prefaces of those four
  licenses, inherited from google/licenseclassifier, had a typo
  ("More_considerations"); they now match the SPDX texts. A finding names a
  text by its license matches, not by its supplements.
- `license_name: nvidia-open-model-license`, the name NVIDIA's own model
  cards give the NVIDIA Open Model License Agreement, was reported as a name
  the catalogue does not know. It now names the two catalogue entries of
  that license.
- `identify_model_license` read a model card's front matter only up to
  256 KiB. Embedding models keep their benchmark results there
  (`intfloat/multilingual-e5-small`: 486 KB), so their license was not read
  and the model was reported with no license declared. The front matter may
  now be as long as the card (1 MiB). When a card cannot be read, the
  `no-license` finding says so instead of saying that no license is
  declared.
- `identify_license` and `identify_model_license` could lose a match when
  the machine was busy. The diff library stops after one second of
  wall-clock time and returns a rougher diff, and with up to 1,000 files
  classified at once (`-tasks`) a diff could wait that long for its turn.
  In scans of a few thousand files, a match such as Ruby's `COPYING` (0.976)
  was missing now and then, or HPND-sell-variant came out as HPND. The
  limit is now a day, and the results no longer depend on the load.
- GPL-3.0-only and AGPL-3.0-only notices ("version 3" without "or later")
  were reported as GPL-2.0: the GNU notice that names no version took the
  version for a small change. A text that names another major version of a
  GNU license than the corpus text no longer matches it.
- A license whose first sentence is on its copyright line, after "All rights
  reserved." (the SPDX texts have one line per paragraph), lost that
  sentence: BSD-3-Clause-LBNL was reported as BSD-3-Clause. The notice is
  still reported, and the text after it is kept.
- A short license inside the last line of a longer one was reported next to
  it (c-ares in NTP, 0BSD in ISC).
- A placeholder notice of a corpus text ("Copyright (c) <year> <copyright
  holders>") counted against every file with a real notice, so NTP with its
  notice filled in was reported as c-ares only. Placeholder notices are left
  out of the corpus texts and the files alike, which also raises the
  confidence of many BSD texts.
- A copyright notice inside a license whose corpus text has a placeholder
  there (between the title and the text of NCSA, in the filled-in appendix
  of Apache-2.0) was not reported. It is now; a license's own notice, such
  as the Free Software Foundation's in the GPL, still is not.
- `License/Spencer-86/revised.txt`, inherited from upstream, was the
  Spencer-94 text, so Spencer-94 was reported as Spencer-86. It is removed.
- `identify_model_license` counted a line with two copyright notices
  ("Copyright (C) 2000-2008 … Copyright (C) 2004-2008 …", as the SPDX text
  of MIT-advertising has it) as additional words. Each notice on the line is
  now checked on its own.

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
