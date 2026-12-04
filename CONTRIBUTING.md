# Contributing

Thanks for helping improve `EU_license_classifier`. The most valuable
contributions are usually not code but **evidence**: a real file the
classifier gets wrong, or an authoritative licence text it is missing.

## Ways to contribute

| You have… | Do this |
| --- | --- |
| A file that is classified wrongly, or not at all | Open a **Misclassification** issue with the file (or the relevant excerpt) and the licence you expected. |
| A licence that should be recognised | Open a **License request** issue with its SPDX identifier and a link to its official text. |
| A fix or a new licence text | Open a pull request (see below). |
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

`gofmt -l .` must print nothing. CI runs the same commands.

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

This project identifies licence texts. Issues and pull requests that ask it
to give legal conclusions ("may I use X in Y?") are out of scope for this
repository; that is the job of the policy stage and, ultimately, of a lawyer.
