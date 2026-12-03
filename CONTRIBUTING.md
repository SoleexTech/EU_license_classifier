# Contributing

Thanks for helping improve `license_classifier`. The most valuable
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

You need Go 1.22 or newer. Python 3.9+ is only needed for
`scripts/fetch_eu_corpus.py`.

```bash
git clone https://github.com/SoleexTech/license_classifier.git
```

```bash
cd license_classifier && go test ./...
```

Before opening a pull request, run:

```bash
gofmt -l . && go vet ./... && go test ./...
```

`gofmt -l .` must print nothing. CI runs the same commands.

## Pull requests

- **One concern per pull request.** A corpus addition and an engine change
  are reviewed differently; keep them apart.
- **Every behaviour change comes with a test.** For detection changes this is
  usually a scenario in `scenarios/` (see
  [docs/corpus.md](docs/corpus.md#writing-a-regression-scenario)).
- **Corpus changes must stay traceable.** New texts need an authoritative
  source and an entry in `assets/provenance.json`; see
  [docs/corpus.md](docs/corpus.md#adding-a-license). Do not copy licence texts
  from arbitrary repositories.
- **Do not weaken the self-match guard** to make a test pass. If
  `TestCorpusSelfMatch` fails, two corpus texts are competing; explain the
  case in the pull request.
- **Keep upstream attribution.** Files that came from google/licenseclassifier
  keep their Google copyright header. New files carry an Apache-2.0 header
  (see `corpus_test.go` for an example).
- Update `CHANGELOG.md` under *Unreleased* for anything a user would notice.

## Commit messages

Write a short imperative subject line ("Add CeCILL French originals"),
then a body that explains why, especially for corpus changes: what was
misclassified before and what is reported now.

## Licensing of contributions

By contributing you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE), as stated in section 5 of that license.
Licence texts you add remain under the terms of their authors; you are only
asserting that they come from the source you recorded.

## Legal scope

This project identifies licence texts. Issues and pull requests that ask it
to give legal conclusions ("may I use X in Y?") are out of scope for this
repository; that is the job of the policy stage and, ultimately, of a lawyer.
