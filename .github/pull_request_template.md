## What and why

<!-- What does this change, and what problem does it solve? Link the issue if there is one. -->

## How it was tested

<!-- For detection changes: which scenario(s) show the new behaviour? What was reported before, and what is reported now? -->

## Checklist

- [ ] `gofmt -l .` prints nothing and `go vet ./...` and `go test ./...` pass
- [ ] Behaviour changes have a test (usually a scenario in `corpus/testdata/scenarios/`)
- [ ] New corpus texts come from an authoritative source and are recorded in `corpus/provenance.json`
- [ ] `TestCorpusSelfMatch` passes without new entries in `knownAmbiguities` (or the pull request explains why one is needed)
- [ ] `CHANGELOG.md` is updated under *Unreleased* for user-visible changes
- [ ] Docs are updated (README coverage table, `docs/`) if needed
