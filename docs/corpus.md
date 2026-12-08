<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Corpus guide</sub>

# The license corpus

The classifier can only recognise texts that are in its corpus. This document
explains how the corpus is organised, where its texts come from, and how to
add to it without breaking existing matches.

## Layout

```text
corpus/
├── License/<SPDX-ID>/<variant>.txt     full license texts
├── Header/<SPDX-ID>/<variant>.txt      short notices placed at the top of source files
├── Supplement/<SPDX-ID>/<variant>.txt  fragments that accompany a license (preambles, addenda)
├── provenance.json                     source and SHA-256 of every text added by this fork
├── corpus.go                           embeds License, Header and Supplement; DefaultClassifier()
├── corpus_test.go                      self-match, provenance and identifier checks
├── scenarios_test.go                   runs every regression scenario
└── testdata/scenarios/                 the regression scenarios
```

- **Category** (`License`, `Header`, `Supplement`) becomes `Match.MatchType`.
- **Directory name** is the SPDX identifier and becomes `Match.Name`. Use the
  exact identifier and case from the [SPDX License List](https://spdx.org/licenses/)
  (for example `etalab-2.0` is lower case). For a licence that is not on the
  SPDX list, use a `LicenseRef-` prefix.
- **File name** is the variant and becomes `Match.Variant`. A licence can have
  several variants: different layouts that appear in the wild, or different
  languages.

Language versions use `license.<ISO 639-1>.txt`, for example
`License/EUPL-1.2/license.de.txt`. The English text, or the only text, is
`license.txt`. Header templates use `header.txt`; additional header layouts
use short names such as `a.txt`, `b.txt`.

Only `.txt` files three levels deep are loaded, so `provenance.json` and this
kind of documentation are never mistaken for license texts.

## How matching uses the corpus

Texts are tokenised and normalised (case, punctuation, whitespace, list
markers and copyright lines are ignored), so a corpus file does not need to
match the formatting of the files you scan. A match is reported when a
contiguous region of the input matches a corpus text with at least 80%
confidence. See [engine.md](engine.md) for details.

Two consequences matter when you add texts:

1. **Near-identical texts compete.** EUPL-1.1 and EUPL-1.2, or CeCILL-2.0 and
   CeCILL-2.1, differ in only a few places. The engine reports the better
   match, so both must be in the corpus for either to be reported correctly.
   Before this fork added EUPL-1.2, its text was reported as EUPL-1.0.
2. **Short texts are fragile.** A notice of a few lines matches only if most
   of its words are present. Add each common layout of a header as its own
   variant.
3. **A license built on another needs its own text.** FSL-1.1-MIT ends with
   the whole MIT License, and MS-LPL is MS-PL with a limit to Windows. Until
   their own texts were added, they were reported as MIT (1.0) and MS-PL
   (0.99), licenses without those limits. MIT-feh, an MIT variant that asks
   for an acknowledgment, was reported as JSON (0.85), a license with a use
   restriction ("The Software shall be used for Good, not Evil") that
   MIT-feh does not have. When you add a license, classify the SPDX texts
   of the licenses built on it: one that is reported under the new name
   needs a text of its own.

## Names inherited from upstream

google/licenseclassifier used its own names for about a third of its texts.
This fork reports SPDX identifiers instead, so the classifier's output can be
used in SPDX documents and looked up in `licensetype`:

- 30 texts are SPDX licenses that upstream named differently. They were found
  by classifying each text against the whole SPDX License List and comparing
  the two word by word; they differ at most in a title or copyright line.
  `PIL` differs in more: it names Secret Labs AB in place of the copyright
  holder and leaves out a few words, which the markup of the SPDX `MIT-CMU`
  text allows; SPDX lists Pillow's LICENSE among the references of
  `MIT-CMU`.

  <details>
  <summary>Renamed directories</summary>

  | Upstream name | SPDX identifier |
  | --- | --- |
  | `ANTLR` | `ANTLR-PD` |
  | `Apache-2.0-Modified` | `Pixar` |
  | `Bitstream` | `Bitstream-Vera` |
  | `BSD-0-Clause` | `0BSD` |
  | `BSD-2-Clause-Flex` | `BSD-3-Clause-flex` |
  | `BSD-3-Clause-OpenMPI` | `BSD-3-Clause-Open-MPI` |
  | `Business-Source-License-1.1` | `BUSL-1.1` |
  | `bzip2` | `bzip2-1.0.6` |
  | `CERN-OHL-v1.2` | `CERN-OHL-1.2` |
  | `CERN-OHL-WR-v2` | `CERN-OHL-W-2.0` |
  | `CLIPS` | `Clips` |
  | `cURL` | `curl` |
  | `Entenssa` | `Minpack` |
  | `GenericIntel` | `Intel-ACPI` |
  | `GNU-All-permissive-Copying-License` | `FSFAP-no-warranty-disclaimer` |
  | `InnerNet` | `Inner-Net-2.0` |
  | `JasPer` | `JasPer-2.0` |
  | `JTidy` | `HTMLTIDY` |
  | `Khronos` | `MIT-Khronos-old` |
  | `LZMA` | `LZMA-SDK-9.22` |
  | `NCBI` | `NCBI-PD` |
  | `OpenLDAP` | `OLDAP-2.8` |
  | `pffft` | `NCL` |
  | `PIL` | `MIT-CMU` (variant `pil.txt`) |
  | `Python-2.0-complete` | `Python-2.0` (variant `complete.txt`) |
  | `RSA` | `RSA-MD` |
  | `tcl_tk` | `TCL` |
  | `UFL-1.0` | `Ubuntu-font-1.0` |
  | `WordNet-3.0` | `WordNet` |
  | `X11-Lucent` | `dtoa` |

  </details>

- 57 texts are not on the SPDX list. They keep their name with the
  `LicenseRef-` prefix that SPDX requires (`Android-SDK` →
  `LicenseRef-Android-SDK`; underscores became hyphens, as in
  `LicenseRef-unicode-org`).
- Texts that bundle an exception (`GPL-2.0-with-classpath-exception`,
  `Apache-with-LLVM-Exception`, ...) keep their names until the classifier
  reports SPDX `WITH` expressions ([roadmap](roadmap.md)).

`TestCorpusIdentifiers` fails if a directory name is none of these.

## Provenance

Every text this fork added is listed in `corpus/provenance.json` with its
source URL and SHA-256. The texts inherited from google/licenseclassifier are
not listed there: upstream did not record where each one came from. Where an
inherited text has a typo that its publisher's text does not, it is
corrected: the prefaces of CC-BY-NC-4.0, CC-BY-NC-SA-4.0, CC-BY-ND-4.0 and
CC-BY-NC-ND-4.0 read "More_considerations", the SPDX texts "More
considerations".

Current sources:

| Source | Used for |
| --- | --- |
| [SPDX License List data](https://github.com/spdx/license-list-data), tag `v3.29.0` | All added texts except those below. Some are excerpts, cut from the SPDX text between two recorded sentences: the short GPL-family headers (`Header/*/short.txt`) are the notice in the appendix of the SPDX text, the `Header/*/grant.txt` variants only its first paragraph (the grant, without the warranty disclaimer), and `License/BUSL-1.1/terms.txt` the BUSL terms without the Parameters block, as HashiCorp and IBM publish them. The `Header/*/only.txt` notices of GPL-2.0, GPL-3.0 and AGPL-3.0 are the `standardLicenseHeader` of the `-only` identifier in the SPDX JSON data, from "This program is free software" on. `License/{NCL,hdparm,Bitstream-Vera,Info-ZIP}/spdx.txt` are the SPDX texts, next to inherited texts with another layout. |
| [Official Journal of the EU, OJ L 128, 19.5.2017](https://eur-lex.europa.eu/legal-content/EN/TXT/?uri=CELEX:32017D0863), via the EU Publications Office | EUPL-1.2 in the 22 non-English languages |
| [choosealicense.com](https://github.com/github/choosealicense.com) (MIT) | The French CeCILL 2.1 text (`License/CECILL-2.1/license.fr.txt`), because cecill.info cannot be reached with TLS certificate verification |
| [OpenMDW](https://github.com/OpenMDW/OpenMDW), at a pinned commit | `License/LicenseRef-OpenMDW-1.1/license.txt`. OpenMDW-1.1 is not on SPDX License List 3.29.0; its publisher makes the text "available for use, modification and redistribution without restriction". Other model licenses do not allow copying their text and are not in the corpus ([model-licenses.md](model-licenses.md#which-texts-the-binary-holds)) |
| Hand-written | `Header/EUPL-1.1/header.txt`, `Header/EUPL-1.2/header.txt` (the long-form notice widely used by EUPL projects, modelled on the Apache-2.0 notice); `Header/Apache-2.0/openssl.txt` (the Apache-2.0 notice of OpenSSL 3 source files); `Header/MIT/license-file.txt` (the one-line MIT notice of Meta's projects, which points to the LICENSE file) |

`scripts/corpus/fetch_corpus.py` downloads every managed text from these sources
and rewrites the files and the manifest. With `--check` it writes nothing:
it compares upstream, and the committed files, with the recorded checksums.
The scheduled [corpus drift workflow](../.github/workflows/corpus-drift.yml)
runs that. `TestProvenanceManifest` compares the committed files with the
recorded checksums too, without the network, so a text edited by hand fails
`go test`.

## Adding a license

1. **Find an authoritative text.** Prefer, in order: the official publication
   (for EU acts, the Official Journal), the licence steward's site, the SPDX
   License List. Avoid copies from random repositories.
2. **Add it** as `corpus/License/<SPDX-ID>/license.txt`. If it comes from SPDX
   or the Official Journal, add the identifier to `SPDX_IDS` (or the language
   to `EUPL_LANGUAGES`) in `scripts/corpus/fetch_corpus.py` and run the script.
   A text that is not on the SPDX list goes in `PUBLISHER`, with the
   publisher's URL at a pinned commit, but only if the publisher allows
   copying the text itself. Otherwise add the file by hand and add an entry
   to `HAND_WRITTEN` so it is recorded in `provenance.json`.
3. **Add header variants** under `corpus/Header/<SPDX-ID>/` if the licence is
   commonly applied through a short notice in source files.
4. **Run the tests:**

   ```bash
   go test ./...
   ```

   `TestCorpusSelfMatch` classifies every corpus text and fails if any is
   reported as a different licence or below 0.99 confidence. If your new text
   steals matches from an existing one (or the other way round), you will see
   it here. Do not silence a failure by adding to `knownAmbiguities` unless the
   two texts really are near-identical and the correct one still wins.
5. **Give it a type.** Run `python3 scripts/licensetype/build_license_types.py` so that
   `licensetype` has an entry for the new name; `TestCorpusIdentifiers` fails
   until it does. For a `LicenseRef-` text, add it to one of the tables at the
   top of the script (see [license-types.md](license-types.md)).
6. **Add a scenario** (below) that shows the licence being detected in a
   realistic file.
7. **Update the coverage table** in the README if the licence is EU-relevant.

## Adding a language version

Language versions are variants of the same licence: put them next to the
English text as `license.<lang>.txt`. They must be official translations. For
the EUPL, only the versions published in the Official Journal are used.

## Writing a regression scenario

A scenario is a file in `corpus/testdata/scenarios/` containing a description, the expected
licences and the input:

```text
CeCILL-B (permissive) inside a C block comment. Must not be reported as CECILL-2.1 or CECILL-C.
EXPECTED:CECILL-B
/*
 * CeCILL-B FREE SOFTWARE LICENSE AGREEMENT
 ...
```

- Everything before `EXPECTED:` is a free-text description.
- `EXPECTED:` is followed by the **alphabetically sorted**, comma-separated
  set of names that must be reported (`Copyright` included when the input has
  a copyright line), or nothing if no match is expected.
- Everything after that line is the input.

Make inputs realistic: re-wrapped lines, comment markers, a copyright line on
top, a truncated appendix, two licences in one file. Scenarios added by this
fork are named `eu-*`; the numeric names come from upstream.

`TestMatchScenarios` runs them all.
