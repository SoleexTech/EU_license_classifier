<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Architecture</sub>

# Architecture

This document describes the license-compliance pipeline that
`EU_license_classifier` is part of, what this repository is responsible for, and
the rules for integrating it with other components.

## Goals of the pipeline

1. **Detect licenses and copyrights** in source repositories, packages and
   their transitive dependencies: deterministically from SPDX/REUSE tags where
   they exist, and by text matching where they do not.
2. **Evaluate EU-specific rules**: directional compatibility under the EUPL,
   network/SaaS copyleft triggers, national European licences such as CeCILL,
   and licence texts in any official EU language.
3. **Produce audit-ready output** for EU Cyber Resilience Act (CRA)
   documentation: SPDX and CycloneDX SBOMs, attribution `NOTICE` bundles and
   an audit trail.

## The five stages

```mermaid
flowchart TD
    input[/"Repository, archive, lockfiles"/]
    s1["<b>1. Tags & REUSE lint</b><br/>SPDX-License-Identifier tags: this repository<br/>REUSE.toml, .reuse/dep5: planned"]
    s2["<b>2. Text matching</b><br/>EU_license_classifier (this repository): fast path<br/>deep scanner, e.g. ScanCode: second opinion"]
    s3["<b>3. Hash cache & curation</b><br/>SHA-256 keyed results, human overrides"]
    s4["<b>4. EU compatibility & policy</b><br/>directed rules, EUPL appendix,<br/>deployment context, OSADL data"]
    s5["<b>5. Reporting</b><br/>SPDX JSON, CycloneDX JSON,<br/>NOTICE bundle, audit trail"]
    input --> s1
    s1 -- "untagged or partially tagged files" --> s2
    s2 -- "matches, line ranges, confidence" --> s3
    s3 -- "verified SPDX expressions" --> s4
    s4 --> s5
    classDef here fill:#fef3c7,stroke:#d97706,stroke-width:2px,color:#1e1b4b
    class s1,s2 here
```

The highlighted stages are this repository: the tag part of stage 1 and all
of stage 2.

### Stage 1: tags and REUSE

Reads `SPDX-License-Identifier` and `SPDX-FileCopyrightText` tags and REUSE
metadata. A tag is an explicit statement by the author and wins over text
matching. Files without a reliable tag continue to stage 2.

The tag part of this stage is in this repository: the `spdx` package reads
`SPDX-License-Identifier` tags (honouring `REUSE-IgnoreStart`/`End`), parses
the SPDX expression in each with a real parser, checks every identifier and
exception against the SPDX License List version that `licensetype` uses, and
gives the expression a type. `identify_license` reports tags next to its text
matches. REUSE metadata files (`REUSE.toml`, `.reuse/dep5`) are not read yet.

[github/go-spdx](https://github.com/github/go-spdx) was considered for the
parser. Its expression tree is not exported, so a caller cannot walk the
terms of `A AND (B OR C)` to type them, and it validates against the license
list it embeds, which can differ from the one the types come from. The
`spdx` package is small (a recursive-descent parser), fuzz-tested, and uses
the same list as the rest of this repository.

### Stage 2: text matching (this repository)

Finds license texts, license headers and copyright lines in the content of a
file and reports, for each, the SPDX identifier, the line range and a
confidence between 0.8 and 1.0.

`EU_license_classifier` is the fast path: it is in-process, has no runtime
dependencies, loads its corpus in under a second (about 0.8 s) and classifies a typical
file in milliseconds. It is tuned for precision: it reports a license only
when a substantial part of its text is present, so a variable called
`GPL_PATTERNS` or a sentence mentioning "the GPL" does not produce a finding.
The cost is recall on very short or unusual notices, which is why a deep
scanner remains useful as a second opinion for files the fast path cannot
classify.

What stage 2 does **not** do: decide what a match means legally, read
package manifests, resolve dependencies, or know which files a license file
covers and which end up in a product.
[reliability.md](reliability.md) measures what that means for a product and
how the evaluation script supplies the missing scope. It does say what
*kind* of license each match is (permissive, weak or strong copyleft, ...),
through the `licensetype` package; turning that into a decision is stage 4.

### Stage 3: hash cache and curation

Stores results keyed by the SHA-256 of the file content together with any
human override:

```text
(file_sha256, detected_spdx, curated_spdx, curation_reason)
```

A file that has been reviewed once is not reviewed again, and an override
survives re-scans. This is what keeps false positives from deep scanners
manageable.

### Stage 4: EU compatibility and policy

Evaluates the curated results against the project's outbound license and its
deployment context. Key rules:

- **Compatibility is directed.** The question is always "can a component
  under licence A be part of a work distributed under licence B?", an edge
  `A → B`. It is never symmetric. For example an EUPL-1.2 component may be
  distributed as part of a GPL-3.0 combined work under the EUPL compatibility
  clause, but a GPL-3.0 component cannot be absorbed into a work distributed
  under the EUPL-1.2.
- **Deployment context is an input**, one of `internal`,
  `distributed_binary`, `distributed_source`, `saas_network`. The EUPL, like
  the AGPL, treats making the software available over a network as a
  communication to the public, so modified EUPL or AGPL code in
  `saas_network` mode triggers source-disclosure obligations.
- **Licence data is versioned and sourced.** The EUPL compatibility list is
  the appendix of the official text (see
  [eu-licensing-notes.md](eu-licensing-notes.md)); obligation and
  compatibility data such as the OSADL matrix is refreshed from upstream
  rather than hard-coded.

### Stage 5: reporting

Produces SPDX and CycloneDX SBOMs, attribution `NOTICE` bundles and an audit
trail, with the required attribution for third-party datasets and a clear
statement that the output is a technical indicator, not legal advice.

## Integration rules

- **Copyleft boundary.** Tools licensed under the GPL (for example
  `reuse-tool`, `flict`, FOSSology) are run as separate processes or services
  and spoken to through their command-line JSON output or HTTP APIs. They are
  never linked or imported into code distributed under a permissive licence or
  the EUPL. `EU_license_classifier` itself is Apache-2.0 and may be linked
  directly.
- **Source over metadata.** Package manifests (`package.json`,
  `pyproject.toml`, `pom.xml`, `Cargo.toml`) are a hint, not the truth.
  Findings come from the files that are actually shipped and are bound to
  exact package versions.
- **Proper SPDX expression handling.** Expressions such as
  `GPL-2.0-or-later OR MIT` or `Apache-2.0 WITH LLVM-exception` are parsed
  with a real SPDX expression parser, never matched by substring.

## What this repository provides to the other stages

| Consumer | What it gets |
| --- | --- |
| Stage 1 orchestration | `spdx.ScanTags(io.Reader)` for the tags of a file; `spdx.Parse`, `Expression.Check` and `Expression.Type` for an expression from any source (a tag, a manifest, a curation) |
| Stage 2 orchestration | `corpus.DefaultClassifier()` and `Classifier.MatchFrom(io.Reader)`; or the `identify_license` CLI with `-json` output, which also reports tags |
| Stage 3 | Per-file matches with SPDX ID, variant, confidence and line range, to store against the file hash |
| Stage 4 | SPDX identifiers that distinguish the licences the rules depend on (EUPL 1.0/1.1/1.2, CeCILL 2.0/2.1/B/C, LiLiQ R/R+), and the `licensetype` package: the type of each licence and whether it has a network clause, as sourced input for the rules ([license-types.md](license-types.md)) |
| Stage 5 | Matched line ranges and texts for attribution bundles |

The mapping from this repository's results to the pipeline's file-level
record:

| File-level record field | Source in `EU_license_classifier` |
| --- | --- |
| `detection_method` | A text match. The draft schema calls this `scancode_text`; a neutral name such as `text_match` covers both scanners. A tag: `spdx_tag` |
| `raw_spdx_expression` | `Match.Name` (one identifier per match; combine matches with `AND`); for a tag, `Tag.Expression.String()` after `Check()` |
| `confidence_score` | `Match.Confidence` |
| `matched_lines` | `[Match.StartLine, Match.EndLine]` |
| `copyright_holders` | Not yet: only the line of a `Copyright` match is located (see [roadmap](roadmap.md)) |
