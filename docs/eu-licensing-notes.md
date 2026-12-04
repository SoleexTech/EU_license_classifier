<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › EU licensing notes</sub>

# EU licensing notes

Background on European licences that the classifier, and the rule engine
built on top of it, need to get right. Quotes are from the official texts in
the corpus; each section gives its source.

> [!NOTE]
> This is technical background for building and testing the tool, not legal
> advice.

## EUPL: which text is authoritative

The EUPL v1.2 was adopted by Commission Implementing Decision (EU) 2017/863
of 18 May 2017 and published in the Official Journal, OJ L 128, 19.5.2017,
p. 59, in 23 languages (Irish was not published). All language versions are
equal:

> All linguistic versions of this Licence, approved by the European
> Commission, have identical value. Parties can take advantage of the
> linguistic version of their choice. *(EUPL-1.2, Article 13)*

The corpus therefore holds all 23 versions under `assets/License/EUPL-1.2/`
(`license.txt` for English, `license.<lang>.txt` for the others), and a match
on any of them is reported as `EUPL-1.2`. The `Variant` field says which
language matched.

Source: [OJ L 128, 19.5.2017 (CELEX 32017D0863)](https://eur-lex.europa.eu/legal-content/EN/TXT/?uri=CELEX:32017D0863).

## EUPL: versions and "or later"

The EUPL has its own upgrade rule in the copyleft clause:

> Copyleft clause: If the Licensee distributes or communicates copies of the
> Original Works or Derivative Works, this Distribution or Communication will
> be done under the terms of this Licence or of a later version of this
> Licence unless the Original Work is expressly distributed only under this
> version of the Licence — for example by communicating 'EUPL v. 1.2 only'.
> *(EUPL-1.2, Article 5)*

The official guidance on the Interoperable Europe portal adds that writing
just "Licensed under the EUPL" means the current version and

> is therefore equivalent to licensing under the EUPL-1.2-or-later.

Consequences for the pipeline:

- SPDX has only `EUPL-1.0`, `EUPL-1.1` and `EUPL-1.2`; there are no `-only` or
  `-or-later` identifiers. "or later" is written with the `+` operator:
  `EUPL-1.2+`.
- A bare "Licensed under the EUPL" should be recorded as `EUPL-1.2+`. It is
  too short for text matching and is a job for the tag and statement stage
  (scenario `eu-eupl-bare-mention` documents that this repository does not
  detect it).
- Software licensed "under the EUPL v.1.1" is **not** automatically upgraded:
  per the same guidance, since v1.1 new versions apply automatically only to
  v1.0 software, software without an explicit version, or software that says
  later versions apply.

Source: [How to use the EUPL](https://interoperable-europe.ec.europa.eu/collection/eupl/how-use-eupl).

## EUPL: network use counts as distribution

The EUPL defines distribution broadly enough to include SaaS:

> 'Distribution' or 'Communication': any act of selling, giving, lending,
> renting, distributing, communicating, transmitting, or otherwise making
> available, online or offline, copies of the Work or providing access to its
> essential functionalities at the disposal of any other natural or legal
> person. *(EUPL-1.2, Article 1)*

So the copyleft clause applies when modified EUPL software is offered over a
network, as with the AGPL and unlike the GPL. The rule engine must take the
deployment context (`saas_network`) into account.

## EUPL-1.2 compatible licences (official appendix)

Article 5 lets a combined work containing EUPL code be distributed under a
"Compatible Licence":

> Compatibility clause: If the Licensee Distributes or Communicates Derivative
> Works or copies thereof based upon both the Work and another work licensed
> under a Compatible Licence, this Distribution or Communication can be done
> under the terms of this Compatible Licence. For the sake of this clause,
> 'Compatible Licence' refers to the licences listed in the appendix attached
> to this Licence. *(EUPL-1.2, Article 5)*

The appendix as published in the Official Journal, with SPDX identifiers:

| Appendix entry | SPDX identifiers | In corpus |
| --- | --- | --- |
| GNU GPL v. 2, v. 3 | `GPL-2.0-only`, `GPL-2.0-or-later`, `GPL-3.0-only`, `GPL-3.0-or-later` | yes (as `GPL-2.0`, `GPL-3.0`) |
| GNU AGPL v. 3 | `AGPL-3.0-only`, `AGPL-3.0-or-later` | yes (as `AGPL-3.0`) |
| OSL v. 2.1, v. 3.0 | `OSL-2.1`, `OSL-3.0` | yes |
| EPL v. 1.0 | `EPL-1.0` | yes |
| CeCILL v. 2.0, v. 2.1 | `CECILL-2.0`, `CECILL-2.1` | yes (2.0 added by this fork) |
| MPL v. 2 | `MPL-2.0` | yes |
| GNU LGPL v. 2.1, v. 3 | `LGPL-2.1-only`, `LGPL-2.1-or-later`, `LGPL-3.0-only`, `LGPL-3.0-or-later` | yes (as `LGPL-2.1`, `LGPL-3.0`) |
| CC BY-SA v. 3.0 Unported, *for works other than software* | `CC-BY-SA-3.0` | yes |
| EUPL v. 1.1, v. 1.2 | `EUPL-1.1`, `EUPL-1.2` | yes (1.2 added by this fork) |
| LiLiQ-R, LiLiQ-R+ | `LiLiQ-R-1.1`, `LiLiQ-Rplus-1.1` | yes (added by this fork) |

Points that are easy to get wrong:

- **EPL-2.0 is not in the appendix.** Only EPL v. 1.0 is listed. The
  Commission "may update this Appendix to later versions of the above
  licences", but the guidance is explicit that this does not happen by
  itself: "List enlargement is not automatic (the list doesn't provide 'blank
  check' to 'or later' versions)". Treat EPL-2.0 as not listed unless an
  updated appendix is published.
- **CC BY-SA 3.0 is listed only for works other than software.**
- **Secondary pages are not always consistent with the OJ.** The
  "How to use the EUPL" page on the portal gives a shorter summary that lists
  the Common Public Licence v1.0 and leaves out CC BY-SA 3.0 and the EUPL
  itself. Use the appendix of the official text as the data source.
- **Compatibility is one-way.** The appendix lets EUPL code go *into* a work
  distributed under GPL-3.0 (for example). It does not let GPL code go into a
  work distributed under the EUPL.
- **Using a compatible licence is not relicensing.** The Commission's
  guidance: "The original code will stay covered by the EUPL. It is the
  combined work only that could be, when needed, covered by the compatible
  licence." It also states that "the simple action of 'linking' does not
  merge functional codes and in such case the various linked parts will keep
  their primary licences", citing Directive 2009/24/EC. Whether a given
  integration is linking or merging is a question for the rule engine and,
  in the end, for a lawyer.

## CeCILL variants

The CeCILL family was written by the French research organisations CEA, CNRS
and Inria. The variants have very different obligations, which is why
confusing them is a serious error (upstream reported CeCILL-B and CeCILL-C as
CeCILL-2.1):

| SPDX ID | Character | `licensetype` |
| --- | --- | --- |
| `CECILL-1.0`, `CECILL-1.1`, `CECILL-2.0`, `CECILL-2.1` | Strong copyleft, designed to be GPL-compatible. Only modules that run in a separate address space may be under another licence. 2.0 and 2.1 are in the EUPL-1.2 appendix. | `strong-copyleft` |
| `CECILL-C` | Weak, component-level copyleft, comparable to the LGPL. | `weak-copyleft` |
| `CECILL-B` | Permissive with a strong attribution requirement, comparable to BSD. | `permissive` |

ScanCode LicenseDB lists CeCILL 1.1, 2.0 and 2.1 as Copyleft Limited and
CeCILL-C as Copyleft; the types above were set after reading the texts, and
[license-types.md](license-types.md#where-the-sources-disagree) quotes the
clauses.

From version 2.0 on, the French and English texts have equal value. The
corpus has the French text of CeCILL 1.0 (from SPDX) and of CeCILL 2.1 (the
official text as republished on choosealicense.com, because cecill.info
cannot be reached with TLS certificate verification). The French originals
of the other versions are on the [roadmap](roadmap.md).

## Public-sector data licences

European administrations often publish data and documentation under national
open-data licences rather than software licences. They appear in repositories
that ship datasets, and the corpus now includes them: `etalab-2.0` (France),
`DL-DE-BY-2.0` and `DL-DE-ZERO-2.0` (Germany), `OGL-UK-1.0/2.0/3.0`
(United Kingdom), `NLOD-1.0/2.0` (Norway), plus the Open Data Commons licences
`ODbL-1.0`, `ODC-By-1.0` and `PDDL-1.0` that many EU portals use.
