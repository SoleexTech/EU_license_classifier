<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Reliability</sub>

# Reliability on an aggregated product

How far can the licenses of a whole product be trusted when they come from
this classifier? A product is an aggregate: hundreds of third-party
components, each with its own license files, metadata, bundled code and
test data. This document measures what the classifier finds in two real
dependency trees, compares it with the package metadata and with a second,
independent detector, and explains every disagreement.

The numbers come from `scripts/evaluation/evaluate_aggregate.py`, which anyone can
re-run ([Reproducing](#reproducing)). This is a technical measurement, not
legal advice.

## In short

- **License files are read correctly.** All 689 components that have a
  license file at their root were recognised; 704 license matches, all with
  a confidence of 0.91 or more (619 of them 0.99 or more). With the fixes
  this evaluation led to ([below](#defects-found-and-fixed)), no license file
  was given a license that is not in it. google/licensecheck, the detector behind pkg.go.dev, found the same
  licenses in 681 of the 689 (98.8 %); the 8 differences are references
  ("waived via CC0", a logo under CC-BY-SA-4.0) that licensecheck counts and
  this classifier, by design, does not, and one naming difference.
- **Metadata is a good hint, not the truth.** The npm `license` field agreed
  with the license texts for 527 of 545 packages (97 %). It left out bundled
  code under another license (3 packages), named a near variant (1), offered
  a choice the files do not contain (2), and for 11 packages there is no
  license file to check it against. One of those is a prebuilt native
  library that bundles 28 libraries under a dozen licenses, which its
  metadata sums up as `LGPL-3.0-or-later`.
- **SPDX tags were always well formed** (1,433 tag lines, none with an
  unknown or deprecated identifier), and in 3 components they showed code
  under a license other than the component's own, including vendored MIT
  code compiled into a binary.
- **Scope matters as much as detection.** Most licenses found outside the
  license files are in bundled code, notices and test data. In the Go
  product only 16 % of the files end up in the binary; knowing which ones
  turns "MPL-2.0 somewhere in this module" into "MPL-2.0 in four files that
  are not shipped".
- **About 4 % of components need a human look**: 25 of 545 npm packages and
  4 of 155 Go modules. Everything else is consistent across sources and can
  be accepted automatically.
- **A second check found seven more defects**
  ([below](#every-spdx-text-debians-license-stanzas-and-a-busy-machine)).
  258 of the 259 SPDX licenses in the corpus are now reported under their
  own identifier (231 before), and a busy machine no longer loses a match
  now and then in a large scan.

## What the classifier sees in a product

The classifier reads files. It does not know what a component is, which
files a license file covers, which files are shipped, or what a binary
contains. For a product, four kinds of evidence exist, and the classifier
provides the first three:

```mermaid
flowchart LR
    tags["<b>SPDX tags</b><br/>in source files<br/><i>explicit, per file</i>"]
    files["<b>License files</b><br/>LICENSE, COPYING, …<br/><i>the component's license</i>"]
    other["<b>Texts in other files</b><br/>bundled code, notices,<br/>test data"]
    meta["<b>Declared metadata</b><br/>package.json, pom.xml, …<br/><i>a hint</i>"]
    tags --> c(("component<br/>license"))
    files --> c
    other --> c
    meta -.-> c
```

`identify_license` reports tags (`Tag:`), license texts and headers, and
copyright notices per file. `scripts/evaluation/evaluate_aggregate.py` groups them by
component, separates the root license files from the other files, compares
them with the declared metadata and with google/licensecheck, and, given the
list of shipped files, separates shipped from not shipped.

## Method

| | npm product | Go product |
| --- | --- | --- |
| What | the `node_modules` of a typical web application | every module compiled into a CLI binary |
| Contents | express 4.22.3, react 18.3.1, react-dom 18.3.1, axios 1.22.0, lodash 4.18.1, dayjs 1.11.23, pg 8.23.1, jsonwebtoken 9.0.3, winston 3.19.0, sharp 0.33.5; dev: webpack 5.113.0, webpack-cli 5.1.4, typescript 5.9.3, eslint 8.57.1, jest 29.7.0 | GitHub CLI (`gh`) v2.106.0 and its dependencies |
| Components | 545 packages (npm 10.9.9, `--ignore-scripts`) | 155 modules (`go list -deps ./cmd/gh`, Go 1.27.4) |
| Files | 10,865 | 21,841, of which 3,405 (16 %) compiled into `gh` |
| Scan time | about 20 s | about 35 s |

Measured on 3 December 2026 with this repository (corpus of 324 licenses,
SPDX License List 3.29.0) on a 4-core machine.

For each component four sources are compared:

| Source | What it is | Available |
| --- | --- | --- |
| **declared** | the `license` field of `package.json` | npm only; Go modules declare nothing |
| **identify_license** | license texts and headers this classifier finds in the component's root license files (`LICENSE`, `LICENSE.md`, `COPYING`, `LICENSE-MIT`, `MIT-LICENSE.txt`, …) | both |
| **licensecheck** | the same files read by [google/licensecheck](https://github.com/google/licensecheck) v0.3.1 (`scripts/evaluation/lcref`) | both |
| **tags** | `SPDX-License-Identifier` tags anywhere in the component | both |

Identifiers are compared without `+`, `-only` and `-or-later`, since a
license text cannot say which of them applies.

The **concluded** license of a component is the declared expression when the
license texts found are consistent with it, otherwise the texts found (all
of them apply, so they are joined with AND), otherwise the declared
expression. Its type comes from the `licensetype` package and the rules of
`spdx.Expression.Type` (OR takes the least restrictive choice, AND the most
restrictive).

## Results

### License files

| | npm | Go |
| --- | ---: | ---: |
| Components | 545 | 155 |
| With a license file at the root | 534 (98 %) | 155 (100 %) |
| License file recognised by identify_license | 534 (100 %) | 155 (100 %) |
| Same licenses as licensecheck | 526 of 534 | 155 of 155 |
| licensecheck found more (references, see below) | 7 | 0 |
| Different licenses | 1 (argparse, see below) | 0 |

Every license file was recognised. The confidence of the 704 matches in
license files is at least 0.911; 696 are 0.95 or more. The lowest are an
Apache-2.0 notice that projects put under the MIT text in one LICENSE file
(0.929, as in `gopkg.in/yaml.v3`) and texts with a few words changed
(`uri-js`, 0.911).

### Declared metadata against the license files (npm)

| declared vs identify_license | Packages |
| --- | ---: |
| same licenses | 527 (97 %) |
| identify_license found more licenses | 3 |
| identify_license found fewer licenses | 2 |
| different licenses | 2 |
| no license file to compare with | 11 |

All 545 declared values are valid SPDX expressions. Validity is not
accuracy: the differences are explained below.

### SPDX tags

| | npm | Go |
| --- | ---: | ---: |
| Components with tags | 3 (1 %) | 31 (20 %) |
| … in shipped files | — | 27 (17 %) |
| Tag lines | 39 | 1,394 |
| Tags with an unknown or deprecated identifier | 0 | 0 |
| Components where a tag names a license the license files do not | 1 | 2 |

The three components where tags and license files differ are all real:
`sharp` (Apache-2.0) has TypeScript definitions tagged MIT;
`github.com/go-openapi/runtime` (Apache-2.0) vendors the MIT-licensed
`denco` router, whose files are tagged MIT and compiled into `gh`; and
`github.com/alecthomas/chroma/v2` has two test-data files tagged
`GPL-2.0-or-later OR MIT`, which are not shipped.

### Licenses outside the license files

Licenses found in other files: notices, bundled or vendored code, README
files, test data. In the Go product, the last column counts the files that
are compiled into `gh`.

| License | Type | npm files | Go files | Go files shipped |
| --- | --- | ---: | ---: | ---: |
| Apache-2.0 | permissive | 5 | 2,745 | 549 |
| MIT | permissive | 476 | 65 | 28 |
| BSD-2-Clause | permissive | 81 | — | — |
| BSD-3-Clause | permissive | 5 | 78 | 15 |
| ISC | permissive | 4 | 18 | 7 |
| BSD-2-Clause-Views | permissive | 4 | — | — |
| CC-BY-4.0 | permissive | 1 | — | — |
| Unicode-DFS-2016, W3C-20150513 | permissive | 1 each | — | — |
| dtoa, 0BSD, PSF-2.0 | permissive | — | 2, 1, 1 | 0 |
| MPL-2.0 | weak copyleft | — | 4 | 0 |
| OFL-1.1 | weak copyleft | — | 1 | 1 |

The Apache-2.0 count in Go is mostly the license header at the top of each
source file. The 4 MPL-2.0 files are .NET and Java ports in
`github.com/cyberphone/json-canonicalization` that the Go binary does not
contain. The OFL-1.1 file is the Liberation Mono font, embedded as a Go
string in chroma's SVG formatter, which `gh` does contain.

### Inventory by license type

| Type | npm | Go |
| --- | --- | --- |
| public domain | 2 (`MIT OR CC0-1.0`: the licensee may choose CC0) | — |
| permissive | 542 | 152 |
| weak copyleft | 1 (`@img/sharp-libvips-linux-x64`, see below) | 3: `github.com/hashicorp/go-version` (MPL-2.0), `github.com/alecthomas/chroma/v2` (MIT AND OFL-1.1), `github.com/opencontainers/go-digest` (Apache-2.0 AND CC-BY-SA-4.0, see below) |
| anything more restrictive | 0 | 0 |

## Every disagreement, explained

Each case was checked by reading the files.

| Component | Sources say | Cause | Correct reading |
| --- | --- | --- | --- |
| `lodash@4.18.1` and 5 `lodash.*` packages | licensecheck adds CC0-1.0 | The LICENSE says "Copyright and related rights for sample code are waived via CC0", about code samples in the documentation | MIT for the package. The CC0 statement is a reference to a license, not a license text, and covers nothing in the package |
| `glob@7.2.3` | licensecheck adds CC-BY-SA-4.0 | The LICENSE says the glob logo is "licensed under a Creative Commons Attribution-ShareAlike 4.0 International License" | ISC. The logo is not in the package |
| `argparse@2.0.1` | declared Python-2.0; identify_license Python-2.0.1; licensecheck HPND | The LICENSE is CPython's: the PSF, BeOpen, CNRI and CWI agreements. licensecheck recognises only the CWI part | Python-2.0.1 is the current text of the stack that Python-2.0 names, so the two agree. Before this evaluation the classifier reported four pieces and called the CWI part `LicenseRef-MIT-Lucent` ([fixed](#defects-found-and-fixed)) |
| `uri-js@4.4.1` | declared BSD-2-Clause; both detectors BSD-2-Clause-Views | The text has the "views and conclusions … should not be interpreted as representing official policies" sentence | BSD-2-Clause-Views. The metadata names the near variant; the obligations are the same |
| `type-fest@0.20.2`, `@0.21.3` | declared `(MIT OR CC0-1.0)`; texts MIT | The package ships only the MIT text | MIT, which the declared choice allows |
| `@bcoe/v8-coverage@0.2.3` | declared MIT; texts ISC and MIT | `LICENSE.md` is MIT and `LICENSE.txt` is ISC | Both texts ship. The metadata is incomplete |
| `doctrine@3.0.0` | declared Apache-2.0; texts add BSD-2-Clause | `LICENSE.esprima` covers bundled Esprima code | Apache-2.0 AND BSD-2-Clause. The metadata is incomplete |
| `fs.realpath@1.0.0` | declared ISC; texts add MIT | The LICENSE includes the Node.js MIT license for the bundled `realpath` code | ISC AND MIT. The metadata is incomplete |
| 8 packages without a license file (`agent-base`, `https-proxy-agent`, `jest-pnp-resolver`, `pgpass`, `esrecurse`, `imurmurhash`, `cookie-signature`, `pg-types`) | declared only | The license text is in the README | identify_license finds it there (MIT, or BSD-2-Clause for `esrecurse`), as a match outside the license files |
| `natural-compare@1.4.0`, `keyv@4.5.4` | declared MIT | No license text anywhere; the README only names the license ("MIT © Jared Wray") | MIT by declaration only. The notice that MIT requires has to be produced from the declaration |
| `@img/sharp-libvips-linux-x64@1.0.4` | declared LGPL-3.0-or-later | A prebuilt `libvips-cpp.so` that bundles 28 libraries. Only a README table lists their licenses: LGPL-3.0 (libvips, glib, pango, …), MPL-2.0 (cairo), MIT, BSD-2/3-Clause, Apache-2.0, zlib, IJG, libpng, FreeType, and the AOM patent license | No file scanner can see this: the binary holds no license texts. Use the publisher's list or an SBOM from its build |
| `github.com/opencontainers/go-digest@v1.0.0` | texts Apache-2.0 and CC-BY-SA-4.0 | `LICENSE.docs` licenses the documentation under CC-BY-SA-4.0 | Apache-2.0 for the compiled code. The evaluator joins every root license file with AND, which overstates this module |
| `github.com/alecthomas/chroma/v2@v2.27.0` | texts MIT and OFL-1.1 | `COPYING` includes the SIL Open Font License for the embedded Liberation Mono font | MIT AND OFL-1.1, and the font is in the `gh` binary. OFL-1.1 allows bundling with software; the font itself stays under OFL |

## Defects found and fixed

The evaluation found three defects in this repository. Each is fixed and has
a regression test.

1. **Binary files gave accidental copyright matches.** In compressed
   archives, images and fonts, the byte 0xA9 (`©` in Windows-1252) followed
   by four digits reads as a copyright notice. 564 binary files in the two
   trees produced 1,439 such matches. `identify_license` now skips files with
   a NUL byte in their first 8,000 bytes, which is Git's test for binary
   files. UTF-16 text that starts with a byte order mark is decoded first and
   is not skipped. `-binary` turns the skip off. The skip also hides 16
   genuine license headers, all in one generated protobuf descriptor
   (`.bin`); the `.proto` files it was built from carry the same headers.
   Test: `TestBinaryFiles`.
2. **The CPython license was reported in pieces.** The corpus had the
   older SPDX `Python-2.0` text but not `Python-2.0.1`, the stack in
   CPython's current LICENSE file, which many Python ports ship. The file
   was reported as PSF-2.0, `LicenseRef-BeOpen`, CNRI-Python-GPL-Compatible
   and a wrong `LicenseRef-MIT-Lucent` at 0.86. `Python-2.0.1` is now in the
   corpus, from the pinned SPDX release, and the same file is one
   `Python-2.0.1` match at 0.999. Scenario: `common-python-2.0.1-license`.
3. **A long text whose layout differs could lose its own match to a sibling
   license.** TypeScript's `ThirdPartyNoticeText.txt` has the CC-BY-4.0
   legal code on a single 13,885-character line. It was reported as
   **CC-BY-NC-ND-4.0**, a non-commercial license, at 0.886. The cause was
   in the search for candidate ranges (`fuseRanges` in `searchset.go`): a
   short run of matching words counted only if it lined up with the *start*
   of the range found so far. This text drifts by 37 words over 2,115, so
   the short runs late in the text were dropped and CC-BY-4.0 never
   reached scoring. A run inside a range is now compared with the line
   between the range's two ends. CC-BY-4.0 is found at 0.964. Across all
   32,706 files of both trees, the only other change is two more MIT texts
   found in a source map. Speed is unchanged. Scenario:
   `common-cc-by-4.0-one-line`.

The second and third defects would each have reached a compliance report
as a wrong answer, and the third in the costly direction: a permissive
dependency flagged as non-commercial.

## Every SPDX text, Debian's license stanzas and a busy machine

A second check, on 8 December 2026, read three other kinds of input with
`identify_license`:

- every text of the SPDX License List 3.29.0, 708 licenses and 86
  exceptions, each of which should be reported under its own identifier when
  the corpus has it;
- the 1,213 license stanzas of the Debian `copyright` files on a
  development machine, each with the name Debian gives it;
- 1,025 distinct license, copyright and notice files of installed packages
  on the same machine.

| Check | Before | After |
| --- | --- | --- |
| SPDX texts in the corpus that are reported under their own identifier | 231 of 259 | 258 of 259 |
| Debian stanzas whose declared license is found | 612 of 1,139 | 632 of 1,139 |
| Debian stanzas reported under another name | 242 | 226 |

The SPDX text left is MPL-2.0-no-copyleft-exception, whose text is the
MPL-2.0 text. 74 Debian stanzas name no license that can be compared
("public-domain", "other"). The defects found, each fixed with a regression
test or scenario:

1. **Results depended on the load.** The diff library stops a diff after one
   second of wall-clock time and returns a rougher one. `identify_license`
   classifies up to 1,000 files at once (`-tasks`), so a diff that needs a
   millisecond could wait longer than that for its turn. In a scan of a few
   thousand files, one or two matches were lost now and then: Ruby's
   `COPYING` at 0.976, an MPL-1.1 text, HPND-sell-variant reported as HPND.
   Two runs over the same files did not agree. The limit is now a day,
   which keeps the library's shortcut and is never reached; five such runs
   agree. Test: `TestMatchWaitingForTheProcessor`.
2. **Licenses built on another were reported as that other license.** 21
   SPDX licenses had no text of their own, and their text matched another
   license, most often the one they are built on: FSL-1.1-MIT as MIT (1.0),
   MS-LPL as MS-PL (0.99), the three BSD-3-Clause-No-Nuclear variants as
   BSD-3-Clause (1.0), HPND-export-US as c-ares (1.0), PPL as CC-BY-NC-3.0,
   NPOSL-3.0 and UCL-1.0 as OSL-3.0, and MIT-feh and MIT-advertising as
   JSON, which has a use restriction they do not have. Their SPDX texts are
   now in the corpus.
3. **GPL-3.0-only and AGPL-3.0-only notices were reported as GPL-2.0.** The
   GNU notice that names no version took ", version 3" for a small change.
   The `-only` notices of the SPDX License List are now in the corpus, and
   a text that names another major version of a GNU license than the corpus
   text is no longer a match for it.
4. **A license that starts on its copyright line lost its first words.** The
   SPDX texts have one line per paragraph, and the BSD-3-Clause-LBNL grant
   starts after "All rights reserved." on the notice line. The whole line
   was dropped as a notice, and the text was reported as BSD-3-Clause. The
   text after the notice is now kept.
5. **A short license inside a longer one was reported too.** NTP ends with
   the c-ares notice, on the last line of the SPDX text, and c-ares was
   reported next to NTP. The corpus text of ISC gave 0BSD the same way.
6. **A placeholder notice counted against a file with a real one.** The NTP
   text begins "Copyright (c) (CopyrightHoldersName) …". A file has its own
   notice there, so those words were missing, and NTP with its notice filled
   in was reported as c-ares only. Placeholder notices are now left out on
   both sides. This also raises the confidence of many BSD texts, and names
   three files better (BSD-1-Clause instead of uthash, BSD-4-Clause instead
   of BSD-4-Clause-UC, PSF-2.0 instead of Python-2.0).
7. **The licensor's notice inside a license was not reported.** A notice
   between the title and the text of NCSA, or in the filled-in appendix of
   Apache-2.0, was taken for part of the license. It is reported now; the
   GPL's own Free Software Foundation notice still is not.

## Known limits

These remain, and they are why the guidance below keeps a human in the
loop.

- **References are not licenses.** "Licensed under the MIT license", "MIT
  © Jared Wray" or a URL to a license are too short to tell apart from
  prose, so text matching does not report them. licensecheck does report
  some. In this evaluation no reference covered shipped code, but in general
  a component with no license file and only a reference needs a person.
- **The classifier knows texts, not scope.** It cannot tell that
  `LICENSE.docs` covers documentation, that a font in `COPYING` is shipped,
  or that a test file is not. The shipped-file list from the build gives the
  scope for compiled languages. For npm, which files a bundler keeps is not
  known here, so every file in a package counts.
- **Binaries are opaque.** A prebuilt library or executable contains no
  license texts to find. Its licenses come from its publisher's notice or
  SBOM.
- **A Creative Commons 4.0 preface without its title has six names.** The
  general preface ("Creative Commons Corporation is not a law firm …") is
  the same for all six CC 4.0 licenses. Only the title above it
  ("Attribution-NonCommercial 4.0 International") names the license. With
  the title, the preface is a `Supplement:` match of that license. Without
  it, there are six `Supplement:` matches, one for each CC 4.0 license.
  Supplement matches are context, not licenses: the license match on the
  same file is the one to use.
- **`-only` and `-or-later`** are not distinguished by full license texts
  ([roadmap](roadmap.md)). A tag or a header says which applies.
- **A GNU notice that names no version** ("as published by the Free
  Software Foundation." and nothing more) is reported as GPL-2.0, the name
  upstream filed it under. Such a notice allows any version.
- **535 SPDX licenses and exceptions have no text in the corpus.** 452 of
  their texts give no match at all. 83 are reported under a related name:
  most are the `-only` and `-or-later` forms and the GFDL variants, which
  share a text, but a few are licenses with a clause of their own. Words
  outside the matched lines do not lower the confidence: the Intel license
  is reported as BSD-3-Clause at 0.981, and its export clause is not
  mentioned. The line range of a match shows which lines it covers.

## Using the results in a supply chain

What the measurements suggest for a product's license inventory:

1. **Rank the evidence**, per file and then per component:
   1. an SPDX tag in a shipped file: the author's explicit, machine-checked
      statement (stage 1 of the [pipeline](architecture.md));
   2. license texts in the component's license files, which the classifier
      reads accurately;
   3. license texts in other shipped files: bundled and vendored code,
      notices;
   4. declared metadata: a hint for packages with no files to check, never
      enough on its own.
2. **Accept automatically** when all available sources agree and every type
   is acceptable for the product. That was 96 % of the components here.
3. **Send to a person** (stage 3, curation, with the decision stored against
   the file hash):
   - a component with no recognised license file and no tag;
   - metadata that disagrees with the texts;
   - two texts in one license file, or several license files;
   - a license that is not permissive or public domain in a *shipped* file;
   - a tag whose identifier is unknown or deprecated (none here);
   - any prebuilt binary, which needs its publisher's notice or SBOM.
4. **Decide on types, in context** (stage 4): OFL-1.1 for a bundled font,
   MPL-2.0 for unmodified files and LGPL for a dynamically linked library
   are usually fine to distribute, but each brings obligations. The
   `licensetype` package gives the type; the rule engine, with the
   deployment context, makes the call.
5. **Keep the license texts and notices** that attribution licenses
   require. 11 npm packages ship no license file, so their notice has to be
   built from the README or the declaration.

A second detector is worth running on the cases sent to a person, not on
everything: on license files the two detectors agreed on 98.8 % of
components, and every difference was explained by the files.

## Reproducing

Requirements: Go, Python 3, and npm for the npm product. Nothing from the
products is executed: npm runs with `--ignore-scripts`, and the evaluation
reads `package.json` as JSON. `-max_size 0` makes `identify_license` scan
files of any size, as it did when the numbers above were measured; without
it, files over 16 MiB are skipped.

```bash
go build -o identify_license ./cmd/identify_license
(cd scripts/evaluation/lcref && go build -o lcref .)
```

npm product, in an empty directory with the `package.json` above:

```bash
npm install --ignore-scripts
./identify_license -headers -max_size 0 -json npm-scan.json node_modules > npm-scan.txt
scripts/evaluation/evaluate_aggregate.py npm node_modules --list-components | scripts/evaluation/lcref/lcref > npm-ref.jsonl
scripts/evaluation/evaluate_aggregate.py npm node_modules --scan npm-scan.json --reference npm-ref.jsonl \
    --report npm-report.md --records npm-records.json
```

Go product, in a checkout of the program (here `gh` at v2.106.0):

```bash
go list -deps -f '{{with .Module}}{{.Path}}@{{.Version}}{{"\t"}}{{.Dir}}{{end}}' ./cmd/gh | sort -u > modules.tsv
go list -deps -f '{{if .Module}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}' ./cmd/gh > shipped.txt
cut -f2 modules.tsv | xargs ./identify_license -headers -max_size 0 -json go-scan.json > go-scan.txt
scripts/evaluation/evaluate_aggregate.py go modules.tsv --list-components | scripts/evaluation/lcref/lcref > go-ref.jsonl
scripts/evaluation/evaluate_aggregate.py go modules.tsv --scan go-scan.json --reference go-ref.jsonl \
    --shipped shipped.txt --report go-report.md --records go-records.json
```

The report has the tables above. The records file has one JSON object per
component, with the evidence behind each number: license files, matches and
confidence, tags with file and line, licenses found outside the license
files, and whether each file is shipped.

Package versions move: a fresh install will give slightly different numbers.
The method and the kinds of disagreement are what carry over.

## Next steps

- A component view in `identify_license` itself (group by package root,
  separate license files from other files), so that the evaluation script
  is not needed for an inventory.
- Read the license scope of file names (`LICENSE.docs`, `LICENSE.fonts`)
  and REUSE metadata (`REUSE.toml`), which states the license of files that
  cannot carry a tag.
- SBOM output (SPDX, CycloneDX) per component, with the evidence kept
  ([roadmap](roadmap.md), M5).
