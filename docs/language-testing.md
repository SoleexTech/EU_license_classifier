# End-to-end tests for language readers

Use this procedure for a new reader or a change to imports, name resolution,
diagnostics, source discovery, or report serialization. The Go test driver
builds the real CLI, writes fixtures to temporary directories and runs the
scanner with no tools on PATH. It never executes the fixture code.

## 1. Reproduce the change before editing the reader

Write a minimal valid example that should produce a finding and a similar
example that should produce none. Specify the canonical symbol, algorithm,
relative path, language, one-based line and column, exit status, review flag
and diagnostics. Run on the previous build. Keep the failing example with
the fix. A test that checks only the exit code misses silent omissions.

## 2. Register a language case

Follow the [reader guide](architecture.md#adding-a-language-to-the-cryptography-scanner).
In [languageCases](../cmd/eu-classifier/language_e2e_test.go), copy the Go or
Python entry and key it by the ID returned by `cryptography.Languages()`.
The default suite rejects missing and stale entries.

| Fixture | What to provide | What must happen |
| --- | --- | --- |
| positive | MIT SPDX header, one real SHA-256 reference through an alias, a local lookalike and a comment | Exactly one MIT finding of type permissive and one SHA-256 occurrence at the specified location |
| test | A file matching the language's test convention with another SHA-256 reference | Absent by default, present exactly once with `--tests` |
| broken | A file with a detectable syntax error and the expected line | Exit 5, partial, review required, one SOURCE_PARSE_ERROR for this file, valid evidence preserved |

For example, the Python case expects `hashlib.sha256` on line 3, column 1.
Moving the call by one line must break the test until its expectation is
reviewed. A language with different error semantics needs a documented
fixture and an explicit expectation for its diagnostic. Keep the shared
assertions for existing languages intact.

## 3. Exercise the language's binding rules

Pair each applicable positive with a negative. Use valid source except in
deliberate parser tests. Do not copy Python syntax into another language.

| Behavior | Positive control | Negative or failure control |
| --- | --- | --- |
| Names and scopes | Alias, nested scope, later reimport | Local parameter, unrelated same-named method, string or comment |
| Assignment | Copy, swap or pass the imported value through | Replace it with a local object. Check inside and after the block |
| Iteration | Imported alias in a known nonempty iterable | Empty iterable, optional branch, local replacement |
| Type information | Constructor call with arguments | Annotation or declaration without an operation |
| Unsupported library | Supported call in the same file | Recognized unsupported call leaves a precise gap and preserves the supported call |
| License and model boundaries | Explicit terms belonging to the artifact | Unrelated software license cannot clear unlicensed weights |

Test each reader in isolation, then alongside every existing reader. When
adding Rust, include renamed imports and local shadowing. For C and C++,
include declarations versus calls and conditional compilation. If a form
cannot be resolved, document its coverage limit and test the diagnostic.
These are planning examples, not current language support.

## 4. Run both checks from the repository root

```sh
go test -count=1 -v ./cmd/eu-classifier -run '^TestLanguageE2E$'
go test -count=1 -tags releasecheck -v ./cmd/eu-classifier -run '^TestLanguage(E2E|ReleaseRegressions)$'
```

The first runs in both existing GitHub CI jobs via `go test ./...`. It
also checks the mixed scan twice for identical JSON, source counts,
grouping, attribution and schema version. The second is a separate manual
pre-release check. A green default CI run does not imply it passed.

**Hold release while the second command fails.** The [dev25 cases](../cmd/eu-classifier/release_regression_test.go)
cover swapped imports, an existing tuple target, a loop over another alias,
and trailing-comma and keyword forms of `nullcontext`. They assert the
intended result. Move each case into the default suite in the same commit
as its fix. New reader tests belong in the default suite from the start.

For a quick check that the tests can fail, temporarily change one expected
column or remove a registered example in a disposable checkout. Confirm
the named subtest fails and discard the edit. Never generate expected
values from the candidate executable.

## 5. Verify the distributed artifact

Run the [offline wheel and schema checks](repository-scan.md) and the
[standalone and CycloneDX checks](architecture.md#adding-a-language-to-the-cryptography-scanner).
Use a fresh virtual environment and the previous real wheel for upgrades.
Test the installed executable with the same expectations as the source build.

```sh
EU_CLASSIFIER_E2E_BINARY="$VIRTUAL_ENV/bin/eu-classifier" \
  go test -count=1 -tags releasecheck ./cmd/eu-classifier -run '^TestLanguage(E2E|ReleaseRegressions)$'
```

The test driver needs Go. Users of the Linux wheel do not. For a schema
change, validate a complete and a partial report against the embedded
schema and reject a mismatched version.

## 6. Record the evidence in the PR

- Commit SHA, language, command, package version and fixture paths.
- Before and after findings with exact locations. Explain every added
  or removed occurrence on a [pinned mixed repository](roadmap.md#release-checks).
- Results with and without test files, repeated JSON, strict diagnostics,
  schema, CBOM, offline install and upgrade.
- Links to both CI jobs, manual release result and unresolved limitations.
  Keep real repository downloads out of the deterministic fixture tests.
