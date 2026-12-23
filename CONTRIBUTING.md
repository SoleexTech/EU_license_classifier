# Contributing

Thanks for helping improve `EU_license_classifier`. The most valuable
contributions are usually not code but **evidence**: a real file a scanner
gets wrong, or an authoritative source it is missing.

The repository holds three scanners: software licenses, cryptography and
model licenses. [docs/architecture.md](docs/architecture.md#the-three-scanners)
shows where the code and the data of each one live.

## Ways to contribute

| You have… | Do this |
| --- | --- |
| A file whose license is classified wrongly, or not at all | Open a **Misclassification** issue with the file (or the relevant excerpt) and the licence you expected. |
| A licence that should be recognised | Open a **License request** issue with its SPDX identifier and a link to its official text. |
| Go or Python code whose cryptography is reported wrongly, or missed | Open a **Bug report** issue with the smallest file that shows it and the output of `identify_cryptography -json`. |
| A model whose license is read wrongly, or a model license that is not in the catalogue | Open a **Bug report** issue with the model's name and revision, a link to the publisher's own copy of the license, and the output of `identify_model_license -json`. Do not paste the text of a custom model license. |
| A fix, a new licence text or a new catalogue entry | Open a pull request (see below). |
| A security problem | Follow [SECURITY.md](SECURITY.md); do not open a public issue. |

## Development setup

You need Go 1.22 or newer. Python 3.9+ is only needed for the scripts in
`scripts/`.

```bash
git clone https://github.com/SoleexTech/EU_license_classifier.git
```

```bash
cd EU_license_classifier && go test ./...
```

Before opening a pull request, run:

```bash
gofmt -l . && go vet ./... && go test ./...
```

`gofmt -l .` must print nothing. CI runs it with Go 1.22 and with the latest
Go release, and the two do not always align a table the same way. When they
disagree, arrange the code so that both format it alike. To run the `gofmt`
of another release, for example Go 1.27.4:

```bash
"$(GOTOOLCHAIN=go1.27.4 go env GOROOT)/bin/gofmt" -l .
```

CI runs the same commands, and these checks of the generated data and of the
BOMs (the full list is in [CLAUDE.md](CLAUDE.md#before-you-push)):

```bash
go -C scripts/cryptography run . -check
```

```bash
go -C scripts/modellicense run . -check
```

When a test fails, `go test -v ./...` shows what each test checked: every
scenario and corpus text is a subtest that logs the matches found and the
ones expected, and the `identify_license` tests log each command and its
output. `scripts/ci/test_report.py` turns `go test -json` output into a log and
a Markdown summary, as CI does for its job summary and its `test-log-go-*`
artifact:

```bash
go test -json ./... | python3 scripts/ci/test_report.py - --log test.log --summary summary.md
```

The banner and diagrams in `.github/assets/` are generated: change
`scripts/brand/build_brand_assets.py` (colours, labels, numbers) and run it, rather
than editing the SVGs. It needs `pip install -r scripts/brand/requirements.txt`,
stops with an error if a label would not fit its box, and CI runs it with
`--check`. The Soleex mark in `scripts/brand/` belongs to Soleex BV and is not
under the Apache-2.0 license; see [scripts/brand](scripts/brand/README.md).

## Pull requests

- **One concern per pull request.** A corpus addition and an engine change
  are reviewed differently; keep them apart.
- **Every behaviour change comes with a test.** For detection changes this is
  usually a scenario in `corpus/testdata/scenarios/` (see
  [docs/corpus.md](docs/corpus.md#writing-a-regression-scenario)).
- **Corpus changes must stay traceable.** New texts need an authoritative
  source and an entry in `corpus/provenance.json`; see
  [docs/corpus.md](docs/corpus.md#adding-a-license). Do not copy licence texts
  from arbitrary repositories.
- **Do not weaken the self-match guard** to make a test pass. If
  `TestCorpusSelfMatch` fails, two corpus texts are competing; explain the
  case in the pull request.
- **Change the generator, not its output.** `cryptography/catalog/*.json`,
  `modellicense/catalog.json`, `licensetype/licenses.json` and the images
  are generated. The table in
  [docs/architecture.md](docs/architecture.md#where-to-change-what) says
  which file to edit for each.
- **Cryptography facts come from the documentation of the library.** A new
  mapping in `scripts/cryptography/mapping.json` (Go) or
  `scripts/cryptography/languages/` (Python) names what the documentation
  says, and a notice quotes its sentences; see
  [docs/cryptography.md](docs/cryptography.md). To add a language, follow
  [docs/architecture.md](docs/architecture.md#adding-a-language-to-the-cryptography-scanner).
- **Never commit the text of a custom model license** (Llama, Gemma, Qwen
  and the like). Their publishers do not allow copying the text on its own.
  A catalogue entry pins the publisher's copy by URL and SHA-256 and holds
  hashes; tests use texts written for the purpose. See
  [docs/model-licenses.md](docs/model-licenses.md).
- **Keep upstream attribution.** Files that came from google/licenseclassifier
  keep their Google copyright header. New files carry an Apache-2.0 header
  (see `corpus/corpus_test.go` for an example).
- Update `CHANGELOG.md` under *Unreleased* for anything a user would notice.

## Commit messages

Write a short imperative subject line ("Add CeCILL French originals"),
then a body that explains why, especially for corpus changes: what was
misclassified before and what is reported now.

Keep commit messages and pull requests to a summary of the change. Session
links, chat transcripts, prompts and personal data stay out of them; see the
privacy rules in [CLAUDE.md](CLAUDE.md), which also apply to AI coding
assistants.

## Licensing of contributions

By contributing you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE), as stated in section 5 of that license.
Licence texts you add remain under the terms of their authors; you are only
asserting that they come from the source you recorded.

## Legal scope

This project identifies licence texts, cryptography in code and the terms a
model comes with. Its output is input for a human review, not legal advice.
Issues and pull requests that ask it to give legal conclusions ("may I use X
in Y?") are out of scope for this repository; that is the job of the policy
stage and, ultimately, of a lawyer.
