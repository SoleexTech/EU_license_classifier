<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Architecture</sub>

# Architecture

This document has two parts:

1. [The three scanners](#the-three-scanners): how the code of this
   repository is organised.
2. [The license pipeline](#the-license-pipeline): the license-compliance
   pipeline that the software license scanner is part of, what this
   repository is responsible for, and the rules for integrating it with
   other components.

## The three scanners

The module holds three scanners. Each one answers a different question, has
its own command and its own Go package, and can be used without the others.

| Scanner | Question | Input | Command | Packages | Document |
| --- | --- | --- | --- | --- | --- |
| Software licenses | Which license is this text, and what type is it? | Source files, license files | `identify_license` | `classifier`, `corpus`, `spdx`, `licensetype` | [engine](engine.md), [corpus](corpus.md), [license types](license-types.md) |
| Cryptography | Which cryptography does this code use, and is it still safe? | Go and Python source code | `identify_cryptography` | `cryptography` | [cryptography](cryptography.md) |
| Model licenses | Under which terms may this open-weight model be used? | Model folders, GGUF and safetensors files, the Hugging Face cache, the Ollama store | `identify_model_license` | `modellicense` | [model licenses](model-licenses.md) |

### What they share

All three follow the same rules:

- **Offline.** The data a scanner needs is embedded in the binary with
  `go:embed`. Nothing is fetched at run time.
- **Sourced data.** Each data file is built by a generator in `scripts/`
  from published sources, and records where every value came from. CI
  rebuilds the catalogues on every change and fails when they differ from
  the committed files. A weekly job downloads the sources of the corpus,
  the license types and the model license catalogue again.
- **Read only.** A scanner reads the files it is given. It never runs them
  and never changes them.
- **Evidence, not a verdict.** Every finding says where it was found (file
  and line, or file and field). The output is input for a human review, not
  legal advice.
- **The same output styles.** Text for a person, `-json` for a program, and
  an exit status that a CI job can test.

### How the packages depend on each other

```mermaid
flowchart TD
    subgraph commands["cmd/"]
        il["identify_license"]
        ic["identify_cryptography"]
        im["identify_model_license"]
    end
    subgraph licenses["Software licenses"]
        classifier["classifier<br/>matching engine"]
        corpus["corpus<br/>license texts"]
        spdx["spdx<br/>expressions and tags"]
        licensetype["licensetype<br/>license types"]
    end
    subgraph internal["internal/"]
        backend["backend, results<br/>concurrent file scanner"]
        cyclonedx["cyclonedx<br/>BOM document"]
        printable["printable<br/>text safe to print"]
    end
    cryptography["cryptography<br/>source code scanner, CBOM"]
    modellicense["modellicense<br/>readers, catalogue,<br/>conditions, model BOM"]

    il --> backend
    backend --> classifier & corpus & spdx & licensetype
    corpus --> classifier
    spdx --> licensetype
    ic --> cryptography
    im --> modellicense
    modellicense --> classifier & corpus & spdx & licensetype
    cryptography --> cyclonedx
    modellicense --> cyclonedx
    il & ic & im --> printable
```

Three things follow from this picture:

- **`classifier` knows nothing about this fork.** It is the matching engine
  from the upstream project. It does not import any other package of the
  module, so upstream fixes can be merged without conflicts.
- **`cryptography` stands alone.** It uses only the Go standard library
  (`go/parser` and `go/ast` for Go code, its own reader for the other
  languages) and the shared BOM document. A program that only needs the
  cryptography scanner does not load the license corpus.
- **`modellicense` builds on the software license scanner.** Many models
  carry an ordinary license (Apache-2.0, MIT, a Creative Commons license),
  so it uses `corpus` and `classifier` to recognise those texts, `spdx` to
  read license expressions, and `licensetype` to say what type they are. Its
  own catalogue covers the custom model licenses that SPDX does not list.

### Where the code is

Each package is one folder, with no packages inside it. The larger packages
split their work over files like this.

**Software licenses**

| File | What is in it |
| --- | --- |
| `classifier/classifier.go` | The API (`Classifier`, `Match`, `Results`) and the last step of a match: choosing between matches that overlap |
| `classifier/tokenizer.go` | Text to tokens. Copyright notices are taken out here and reported as matches of their own |
| `classifier/document.go` | A tokenised text with its index, and the dictionary of words |
| `classifier/frequencies.go` | The frequency filter, which rules out most of the corpus cheaply |
| `classifier/searchset.go` | q-grams and search sets, which find where a corpus text may be |
| `classifier/diff.go`, `scoring.go` | The word-by-word comparison of a candidate, and its confidence |
| `classifier/trace.go` | Tracing of the steps, for debugging |
| `corpus/corpus.go` | The embedded texts and `DefaultClassifier()` |
| `spdx/expression.go`, `tags.go` | SPDX expressions (parse, check, type) and the tags in a file |
| `licensetype/licensetype.go` | The type of a license or an exception, read from `licenses.json` |
| `internal/backend`, `internal/results` | What `identify_license` runs: files classified concurrently, and the result format |

**Cryptography**

The package has one part that is the same for every language, and one
reader for each language. A file name says which part it belongs to: `go_*`
is the Go reader, `source_*` the reader of the other languages.

| File | What is in it |
| --- | --- |
| `cryptography/model.go` | What a scan reports: `Finding`, `Occurrence`, `Properties`, `Notice` |
| `cryptography/scanner.go` | The `Scanner`: it gives a file to the reader of its language |
| `cryptography/language.go` | The list of languages: the extensions of each, its reader, which files are tests and which directories its tools skip |
| `cryptography/catalog.go` | The embedded catalogues: what each identifier means, by language |
| `cryptography/resolve.go` | Fills in the name and the properties of a finding from the arguments a reader found: key size, hash, curve, block cipher |
| `cryptography/asset.go` | Groups the findings into one `Asset` per algorithm |
| `cryptography/cbom.go` | The CycloneDX CBOM |
| `cryptography/go_scan.go`, `go_values.go` | The Go reader: it parses a file with `go/parser`, and reads the values the code shows, such as a key size, without running it |
| `cryptography/source_lexer.go` | Splits a file of another language into words, numbers, strings and symbols |
| `cryptography/source_reader.go` | The reader of the other languages: it finds the uses, reads the arguments and follows values, on those words and symbols |
| `cryptography/source_python.go` | What is specific to Python: imports, assignments, scopes, test files |
| `cryptography/catalog/<language>.json` | The generated catalogue of each language |
| `cryptography/testdata/<language>/`, `<language>.expected.txt` | Example files of each language, written for the tests, and the findings they must give |

**Model licenses** (all in `modellicense/`)

| Files | What is in them |
| --- | --- |
| `scan.go`, `huggingface.go`, `ollama.go` | Finding models: folders, the Hugging Face cache, the Ollama store |
| `fsys.go`, `fsys_unix.go`, `fsys_other.go` | Opening files safely: a link is followed only inside the scanned folder |
| `gguf.go`, `safetensors.go`, `card.go` | Reading file headers and model cards |
| `labels.go` | What a declared license value names |
| `identify.go`, `standard.go` | Identifying a license text, and comparing it with the standard text word for word |
| `catalog.go`, `fingerprint.go`, `match.go` | The catalogue of custom licenses, and matching a text to it by fingerprint |
| `fingerprint_build.go` | Computing fingerprints. Only the generator and the tests use it |
| `conditions.go`, `anchor.go` | The conditions of a license, and the clause that sets each one |
| `profile.go`, `evaluate.go` | The company profile, and evaluating a condition against it |
| `assess.go` | Which licenses apply to a model, the license of its base model, and the AI Act flag |
| `findings.go`, `describe.go` | What needs review, and the wording of the report |
| `bom.go` | The CycloneDX model BOM |

**Shared** (in `internal/`)

| Package | What is in it |
| --- | --- |
| `cyclonedx` | The BOM document that both BOM writers share, and the official schemas |
| `printable` | Makes file names and values from scanned files safe to print: control characters are escaped |
| `modelfixture` | Tiny model stores that the model license tests build |

Each command is one `main.go` in `cmd/`: flags, the text report and the exit
status. Tests sit next to the code they test, and files that only build on
some systems end in `_unix` or `_other`.

### Where to change what

| To change | Edit | Then run |
| --- | --- | --- |
| A license text, or add a license | The lists at the top of `scripts/corpus/fetch_corpus.py` | The script, then `go test ./corpus/...` |
| The type of a license | The tables in `scripts/licensetype/build_license_types.py` | The script, then `go test ./licensetype/...` |
| What a Go identifier means in cryptography | `scripts/cryptography/mapping.json` | `go -C scripts/cryptography run .` |
| What a Python name means in cryptography | `scripts/cryptography/languages/python.json`, and `algorithms.json` for an algorithm that is not described yet | `go -C scripts/cryptography run .` |
| How Python code is read | `cryptography/source_python.go`, or `source_reader.go` for what every language shares | `go test ./cryptography ./cmd/identify_cryptography` |
| A model license entry or its conditions | `scripts/modellicense/sources.json` and `conditions.json` | `go -C scripts/modellicense run .` |
| A field that both BOMs write | `internal/cyclonedx` | `go test ./...`, then validate both BOMs ([CONTRIBUTING.md](../CONTRIBUTING.md)) |
| A README image | `scripts/brand/build_brand_assets.py` | The script |

Never edit a generated file by hand: the next run of its generator
overwrites the change.

### Adding a language to the cryptography scanner

Follow the [end-to-end language test procedure](language-testing.md) alongside
the reader implementation.

| Step | What | Where |
| --- | --- | --- |
| 1 | **The catalogue.** Pin the official documentation of the language's cryptography libraries by URL and SHA-256, and say which algorithm each documented name is. The generator writes the catalogue and checks every name and every quoted notice against the pages | `scripts/cryptography/languages/<language>.json`, and `algorithms.json` for algorithms not described yet ([how](../scripts/cryptography/README.md#adding-a-language)) |
| 2 | **The reader.** Say how the language imports names, how it assigns variables, and which files are tests. The words-and-symbols reader does the rest | `cryptography/source_<language>.go`: a `dialect` and a `Language` |
| 3 | **The registration.** Add the `Language` to the list, and embed the catalogue | `languages` in `cryptography/language.go`; `documentedCatalogs` in `cryptography/catalog.go` |
| 4 | **The examples.** Write example files that use each kind of cryptography, and the cases they must show. Run `go test ./cryptography -update` once to record the findings, and review them line by line | `cryptography/testdata/<language>/`, `<language>.expected.txt`, and `fixtureCases` in `cryptography/cryptography_test.go` |
| 5 | **Combined CLI.** Register the positive, test and malformed fixtures | `languageCases` in [language_e2e_test.go](../cmd/eu-classifier/language_e2e_test.go) |

The tests cover the new language at several levels:

- `TestLanguages` fails when a language has no catalogue, no pinned
  documents or no reader, or when two languages claim one extension.
- `TestFixtures` runs the examples of every language and compares them with
  the expected findings. It fails when a language has no examples.
- `TestEachLanguage`, in `cmd/identify_cryptography`, runs the command on
  the examples of each language: the text report, the JSON, and the CBOM for
  CycloneDX 1.6 and 1.7. `TestAllLanguages` scans all of them in one run and
  expects the sum.
- CI validates the CBOM of all the examples against the CycloneDX schemas.

Then document the language in [cryptography.md](cryptography.md): what it
reads, where the facts come from, and its limits. Try it on real code and
review the findings by hand before you call it done.

A language that needs a real parser, as Go has one in its standard library,
gets `<language>_scan.go` in place of step 2. Everything else is the same.

## The license pipeline

The rest of this document is about software licenses only.

### Goals of the pipeline

1. **Detect licenses and copyrights** in source repositories, packages and
   their transitive dependencies: deterministically from SPDX/REUSE tags where
   they exist, and by text matching where they do not.
2. **Evaluate EU-specific rules**: directional compatibility under the EUPL,
   network/SaaS copyleft triggers, national European licences such as CeCILL,
   and licence texts in any official EU language.
3. **Produce audit-ready output** for EU Cyber Resilience Act (CRA)
   documentation: SPDX and CycloneDX SBOMs, attribution `NOTICE` bundles and
   an audit trail.

### The five stages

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

#### Stage 1: tags and REUSE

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

#### Stage 2: text matching (this repository)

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

#### Stage 3: hash cache and curation

Stores results keyed by the SHA-256 of the file content together with any
human override:

```text
(file_sha256, detected_spdx, curated_spdx, curation_reason)
```

A file that has been reviewed once is not reviewed again, and an override
survives re-scans. This is what keeps false positives from deep scanners
manageable.

#### Stage 4: EU compatibility and policy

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

#### Stage 5: reporting

Produces SPDX and CycloneDX SBOMs, attribution `NOTICE` bundles and an audit
trail, with the required attribution for third-party datasets and a clear
statement that the output is a technical indicator, not legal advice.

### Integration rules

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

### What this repository provides to the other stages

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
