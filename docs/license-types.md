<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › License types</sub>

# License types

The classifier says *which* license a text is. The `licensetype` package says
*what kind* of license that is: permissive, weak or strong copyleft, public
domain, source-available and so on, and whether its obligations also apply
when the software is offered over a network. Every SPDX identifier and every
name in the corpus has an entry, so any `Match.Name` can be looked up.

```go
import "github.com/SoleexTech/EU_license_classifier/licensetype"

l, _ := licensetype.Lookup("EUPL-1.2")
fmt.Println(l.Type, l.Network) // weak-copyleft true
fmt.Println(licensetype.Of("GPL-2.0+")) // strong-copyleft
```

The `identify_license` command prints the type next to each match, and its
JSON output has `Type` and `Network` fields.

> [!IMPORTANT]
> A type describes the license text. It is not a decision about whether a
> dependency may be used: that depends on how the code is combined and
> distributed, and on your organisation's rules. The policy stage of the
> [pipeline](architecture.md) turns types into decisions.

## The types

| Type | What it means | Examples |
| --- | --- | --- |
| `public-domain` | No copyright is claimed, or it is waived. | `CC0-1.0`, `Unlicense` |
| `permissive` | Use, change and redistribute under any terms, keeping the notices. | `MIT`, `BSD-3-Clause`, `Apache-2.0` |
| `weak-copyleft` | Changes to the licensed files or library stay under the license; larger works that use it can be under other terms. | `LGPL-2.1`, `MPL-2.0`, `EPL-2.0`, `EUPL-1.2`, `CECILL-C` |
| `strong-copyleft` | Works based on the code, including programs linked with it, are distributed under the same license. | `GPL-2.0`, `GPL-3.0`, `CECILL-2.1` |
| `network-copyleft` | Strong copyleft whose obligations also apply when users interact with the software over a network. | `AGPL-3.0`, `OSL-3.0` |
| `source-available` | The source can be read, but use is restricted, often against offering it as a competing service. | `BUSL-1.1`, `SSPL-1.0`, `Elastic-2.0` |
| `non-commercial` | Commercial use is not allowed. | `CC-BY-NC-4.0`, `PolyForm-Noncommercial-1.0.0` |
| `free-restricted` | Permissive in form, with a restriction on field of use or hardware. | `LicenseRef-Nordic-binary` |
| `proprietary-free` | Proprietary terms without a fee, such as SDK licenses. | `LicenseRef-Android-SDK` |
| `commercial` | Proprietary terms under a commercial agreement. | `LicenseRef-IDA` |
| `patent-license` | A patent grant only. | |
| `cla` | A contributor license agreement. | |
| `unknown` | No source gives a type and none was reviewed. | `LicenseRef-Xcode` |

The **network** flag is separate from the type. It is set when the text
extends its obligations to use over a network, and the clause is quoted in the
entry's evidence. A strong-copyleft license with such a clause has the type
`network-copyleft`; weak-copyleft licenses (`EUPL-1.1`, `EUPL-1.2`,
`APSL-2.0`, `RPSL-1.0`) and `SSPL-1.0` keep their type and set the flag.
`GPL-3.0` and `LGPL-3.0` do not: they say that mere interaction with a user
over a network is not conveying.

## The most common licenses

These are the 47 licenses that GitHub describes on
[choosealicense.com](https://choosealicense.com/appendix/), which is a fair
list of what turns up in open source projects. Each one is detected from its
full text: the `corpus/testdata/scenarios/common-*-license` regression scenarios hold the
choosealicense template of every one of them. A ✓ under *Header notice* means
that the short notice placed at the top of source files is detected too
(`corpus/testdata/scenarios/common-header-*`).

✎ marks a type that was changed after review, and ⚠️ a license where GitHub's
conditions and the type disagree; both are explained
[below](#where-the-sources-disagree).

| License | Type | Network | OSI | FSF | GitHub's copyleft conditions | Header notice |
| --- | --- | :---: | :---: | :---: | --- | :---: |
| `CC0-1.0` | public-domain |  |  | ✓ | — |  |
| `Unlicense` | public-domain |  | ✓ | ✓ | — |  |
| `WTFPL` | public-domain |  |  | ✓ | — |  |
| `0BSD` | permissive |  | ✓ |  | — |  |
| `AFL-3.0` | permissive |  | ✓ | ✓ | — | ✓ |
| `Apache-2.0` | permissive |  | ✓ | ✓ | — | ✓ |
| `BlueOak-1.0.0` | permissive |  | ✓ |  | — |  |
| `BSD-2-Clause` | permissive |  | ✓ | ✓ | — |  |
| `BSD-2-Clause-Patent` | permissive |  | ✓ |  | — |  |
| `BSD-3-Clause` | permissive |  | ✓ | ✓ | — | ✓ |
| `BSD-3-Clause-Clear` | permissive |  |  | ✓ | — |  |
| `BSD-4-Clause` | permissive |  |  | ✓ | — |  |
| `BSL-1.0` | permissive |  | ✓ | ✓ | — |  |
| `CC-BY-4.0` | permissive |  |  | ✓ | — |  |
| `CERN-OHL-P-2.0` | permissive |  | ✓ |  | — |  |
| `ECL-2.0` | permissive |  | ✓ | ✓ | — |  |
| `ISC` | permissive |  | ✓ | ✓ | — |  |
| `MIT` | permissive |  | ✓ | ✓ | — | ✓ |
| `MIT-0` | permissive |  | ✓ |  | — |  |
| `MS-PL` | permissive |  | ✓ | ✓ | — |  |
| `MulanPSL-2.0` | permissive |  | ✓ |  | — |  |
| `NCSA` | permissive |  | ✓ | ✓ | — |  |
| `PostgreSQL` | permissive |  | ✓ |  | — |  |
| `UPL-1.0` | permissive |  | ✓ | ✓ | — |  |
| `Zlib` | permissive |  | ✓ | ✓ | — |  |
| `Artistic-2.0` | weak-copyleft ⚠️ |  | ✓ | ✓ | — |  |
| `CC-BY-SA-4.0` | weak-copyleft ⚠️ |  |  | ✓ | `same-license` |  |
| `CERN-OHL-W-2.0` | weak-copyleft |  | ✓ |  | `same-license--library` |  |
| `EPL-1.0` | weak-copyleft ⚠️ |  | ✓ | ✓ | `same-license` |  |
| `EPL-2.0` | weak-copyleft ⚠️ |  | ✓ | ✓ | `same-license` |  |
| `EUPL-1.1` | weak-copyleft ⚠️ | yes | ✓ | ✓ | `network-use-disclose`, `same-license` | ✓ |
| `EUPL-1.2` | weak-copyleft ⚠️ | yes | ✓ | ✓ | `network-use-disclose`, `same-license` | ✓ |
| `GFDL-1.3` | weak-copyleft ⚠️ |  |  | ✓ | `same-license` |  |
| `LGPL-2.1` | weak-copyleft |  | ✓ | ✓ | `same-license--library` | ✓ |
| `LGPL-3.0` | weak-copyleft |  | ✓ | ✓ | `same-license--library` | ✓ |
| `MPL-2.0` | weak-copyleft |  | ✓ | ✓ | `same-license--file` | ✓ |
| `MS-RL` | weak-copyleft |  | ✓ | ✓ | `same-license--file` |  |
| `OFL-1.1` | weak-copyleft ⚠️ |  | ✓ | ✓ | `same-license` |  |
| `CECILL-2.1` | strong-copyleft ✎ ⚠️ |  | ✓ |  | `network-use-disclose`, `same-license` |  |
| `CERN-OHL-S-2.0` | strong-copyleft |  | ✓ |  | `same-license` |  |
| `GPL-2.0` | strong-copyleft |  | ✓ | ✓ | `same-license` | ✓ |
| `GPL-3.0` | strong-copyleft |  | ✓ | ✓ | `same-license` | ✓ |
| `LPPL-1.3c` | strong-copyleft ⚠️ |  | ✓ |  | — |  |
| `ODbL-1.0` | strong-copyleft |  |  | ✓ | `same-license` |  |
| `Vim` | strong-copyleft |  |  | ✓ | `same-license` |  |
| `AGPL-3.0` | network-copyleft | yes | ✓ | ✓ | `network-use-disclose`, `same-license` | ✓ |
| `OSL-3.0` | network-copyleft | yes | ✓ | ✓ | `network-use-disclose`, `same-license` | ✓ |

OSI and FSF approval come from the SPDX License List. `GPL-2.0`, `GPL-3.0`,
`LGPL-2.1`, `LGPL-3.0` and `AGPL-3.0` are the identifiers the classifier
reports for these texts: a license text alone cannot say whether a project
chose "only" or "or later", so the deprecated SPDX identifiers that leave
this open are kept. The entries for `GPL-2.0-only`, `GPL-2.0-or-later` and
the other current identifiers exist as well and have the same types.

## Exceptions and expressions

SPDX license exceptions (`Classpath-exception-2.0`, `LLVM-exception`,
`GCC-exception-3.1`, …) have a type too. All 86 on the SPDX exceptions list
are in `licenses.json`, typed from the ScanCode category of the exception:
71 are weak copyleft (most exceptions turn a strong copyleft license into a
weaker one: Classpath, GCC, Autoconf), 9 permissive (`LLVM-exception`), 4
strong copyleft, 2 unknown.

```go
x, _ := licensetype.LookupException("classpath-exception-2.0") // case-insensitive
fmt.Println(x.ID, x.Type)                                      // Classpath-exception-2.0 weak-copyleft
```

An SPDX expression gets one type for sorting and triage, from
`spdx.Expression.Type` (see the [`spdx` package](../spdx/expression.go)):

| Expression | Type | Why |
| --- | --- | --- |
| `GPL-2.0-only WITH Classpath-exception-2.0` | weak copyleft | `X WITH E`, when `X` is copyleft, has the less restrictive of the two: an exception can relax copyleft |
| `BUSL-1.1 WITH LLVM-exception` | source available | for any other `X` the exception changes nothing: it cannot lift a restriction or make an unknown license known |
| `MIT OR GPL-3.0-or-later` | permissive | `A OR B` has the less restrictive choice, which the licensee may make |
| `MIT AND MPL-2.0` | weak copyleft | `A AND B` has the more restrictive one, since both apply |
| `AGPL-3.0-only AND MIT` | network copyleft, network clause | a network clause in any term of an AND applies |
| `LicenseRef-Acme` | unknown | the author's own license; unknown sorts as the most restrictive |

Restrictiveness is the order of `licensetype.Types`, from public domain to
unknown (`Type.Order`). The summary is not a compliance decision: an OR
still has to be chosen and the choice recorded, and an AND carries the
obligations of every term.

## Where the type comes from

1. **ScanCode LicenseDB.** Most types are a mapping of the
   [ScanCode LicenseDB](https://scancode-licensedb.aboutcode.org/) category of
   the license. ScanCode assigns a category to every license it knows, which
   includes every identifier on the SPDX list:

   | ScanCode category | Type |
   | --- | --- |
   | Public Domain | `public-domain` |
   | Permissive | `permissive` |
   | Copyleft Limited | `weak-copyleft` |
   | Copyleft | `strong-copyleft`, or `network-copyleft` with a network clause |
   | Source-available | `source-available` |
   | Non-Commercial | `non-commercial` |
   | Free Restricted | `free-restricted` |
   | Proprietary Free | `proprietary-free` |
   | Commercial | `commercial` |
   | Patent License | `patent-license` |
   | CLA | `cla` |
   | Unstated License | `unknown` |

2. **License with an exception.** Names such as
   `GPL-2.0-with-classpath-exception` take ScanCode's category for the
   *exception*, which describes its effect on the combination. The Classpath,
   GCC, Autoconf, Bison, font and eCos exceptions are Copyleft Limited, so GPL
   with one of them is `weak-copyleft`; the LLVM and Swift runtime exceptions
   are Permissive, like Apache-2.0 itself. The note on each entry names the
   exception and the type of the base license.

3. **Corpus `LicenseRef-` texts.** 23 of them are the same text as a ScanCode
   entry (word similarity of 0.89 or more, recorded in the notes) and take its
   category. `LicenseRef-PNG` is the two libpng texts on the SPDX list, which
   are both permissive.

4. **Review.** 33 entries were typed by reading the text. Each has the
   quotations the type rests on, and both the build script and
   `TestEvidenceIsInTheCorpus` check that the quotations are still in the
   text. They are the CeCILL licenses below, and corpus `LicenseRef-` texts
   that ScanCode does not list: eleven public-domain dedications, short
   permissive grants, and a few proprietary terms.

5. **Network clauses** are listed in the build script with a quotation from
   each license, checked in the same way.

What is left is `unknown`: `any-OSI` and `any-OSI-perl-modules` (which name no
license), and 13 corpus texts that are SDK or website terms with no source
and no clear type, such as `LicenseRef-Xcode` and `LicenseRef-Windows-SDK-10`.
Treat them as needing legal review.

## Where the sources disagree

The license type follows ScanCode except where the text says otherwise.
GitHub's conditions are kept in each entry, under `github`, as a second
opinion, and every disagreement is written into the entry's notes.

**CeCILL** (reviewed).
- ScanCode lists `CECILL-1.1`, `CECILL-2.0` and `CECILL-2.1` as Copyleft
  Limited. Their texts let only modules that run in a *separate address
  space* (Dynamic Modules in 1.1, External Modules in 2.x) be distributed
  under another license, while modified software becomes "subject to all the
  provisions of this Agreement". That is the boundary the GPL draws, so they
  are `strong-copyleft`.
- ScanCode lists `CECILL-C` as Copyleft, but its text says "Derivative
  Software may be distributed under a license agreement other than this
  Agreement", as long as the CeCILL-C code itself stays under CeCILL-C, as
  with the LGPL. It is `weak-copyleft`.
- GitHub lists `network-use-disclose` for CECILL-2.1, but the text has no
  clause about use over a network, so the flag is not set.

**EUPL.** ScanCode lists `EUPL-1.1` and `EUPL-1.2` as Copyleft Limited;
GitHub lists `same-license`, which reads as strong copyleft. The type
follows ScanCode. The compatibility clause in Article 5 is why the copyleft
is not strong in the GPL sense: a derivative work based on both the EUPL work
and a work under a compatible licence can be distributed "under the terms of
this Compatible Licence", and the appendix lists weak-copyleft licences such
as the LGPL, MPL-2.0 and EPL-1.0 as well as the GPL. Both sources agree on
the network clause ("providing access to its essential functionalities").
See [EU licensing notes](eu-licensing-notes.md) for what this means in
practice.

**Other weak copyleft that GitHub lists as `same-license`.** `EPL-1.0`,
`EPL-2.0`, `CC-BY-SA-4.0`, `GFDL-1.3` and `OFL-1.1` are Copyleft Limited in
ScanCode: the obligation covers the work and its modifications, not separate
works used with it. GitHub's conditions do not distinguish the two.

**No copyleft according to GitHub.** `Artistic-2.0` (Copyleft Limited in
ScanCode) and `LPPL-1.3c` (Copyleft) have no `same-license` condition on
choosealicense.com. Both require modified versions to be distributed under
conditions or names that keep them apart from the original, which ScanCode
counts as copyleft and GitHub does not.

## Updating the data

`licensetype/licenses.json` is generated; do not edit it by hand.

```bash
python3 scripts/licensetype/build_license_types.py
```

downloads the three sources, applies the tables at the top of the script and
writes the file. `--check` compares a fresh build with the committed file;
the weekly [corpus drift](../.github/workflows/corpus-drift.yml) workflow runs
it, so a changed ScanCode category shows up as a failed run.

To change a type, add an entry to `REVIEWED` in the script with the
quotations it rests on and a one-line reason, rebuild, and add the license to
`TestWellKnownTypes` if it is a common one. A new corpus `LicenseRef-` name
fails `TestCorpusIdentifiers` until the data is rebuilt.

## Sources and attribution

- [SPDX License List](https://github.com/spdx/license-list-data) v3.29.0:
  identifiers, names, OSI approval, FSF libre status, deprecation.
- [ScanCode LicenseDB](https://scancode-licensedb.aboutcode.org/),
  Copyright (c) nexB Inc. and others, CC-BY-4.0: license categories.
- [choosealicense.com](https://github.com/github/choosealicense.com),
  Copyright (c) GitHub, Inc. and contributors, MIT: permissions, conditions
  and limitations.

The attribution notices are in [NOTICE](../NOTICE).
