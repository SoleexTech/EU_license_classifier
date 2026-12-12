# Astra review — mixed-language scanning and distribution

**Proposal for maintainers.** Based on [Python development commit 426f7dc](https://github.com/SoleexTech/EU_license_classifier/commit/426f7dc8d239f3a5ed3d8364b9edb2cfb166c8ed). This document adds no executable changes.

## Decision

Keep the offline Go engine. Ship compiled tools so a Python user can install them without Go. Let a user select a repository once, then show what each scanner examined, what it found and what still needs review.

## What works today

- The [license scanner](engine.md) reads text and SPDX tags across source languages. A Python file and a TypeScript file with valid tags produced the expected licenses.
- The [cryptography scanner](cryptography.md) on this branch reads Go and Python. A mixed fixture with one SHA-256 reference in each language produced one asset and two source locations. JavaScript cryptography is outside this branch's coverage.
- The [model scanner](model-licenses.md) reports model-specific evidence and review flags. Keep these separate from software license findings.

A separate local preview bundled the three commands in a Linux x86-64 wheel. Offline installation and execution succeeded with Go absent from PATH. The preview also tested strict diagnostics. Neither the wheel nor the strict implementation is included here. The unified command and Python API below are design goals.

## Separate language readers from package discovery

A language reader answers which symbols a source file references. An ecosystem reader answers which components a project declares or resolves. For example, Python imports can identify a call to hashlib. A Python lockfile can identify a dependency version. Neither proves which files shipped.

| Source reader | Package evidence | First acceptance case |
| --- | --- | --- |
| Go | go.mod and go.sum | Keep module requirements separate from checksum records |
| Python | pyproject.toml, requirements.txt, uv.lock | Preserve version ranges when no exact version is known |
| Rust | Cargo.toml and Cargo.lock | Resolve crate aliases without assuming optional features are active |
| C and C++ | Conan, vcpkg and build metadata | Mark unresolved conditional compilation as uncertain |
| JavaScript and TypeScript | package.json and npm, Yarn or pnpm lockfiles | Distinguish node:crypto from a local module named crypto |

## Proposed flow

1. Discover files once. Record exclusions and nested package roots. Apply each scanner's own test and directory rules.
2. Route each file to every applicable scanner. A Python file can carry both a license tag and a cryptography reference. An unsupported cryptography language can still contain valid license evidence.
3. Keep imports, scope resolution and syntax recovery in the language reader. Share asset grouping, diagnostics and reporting. Evaluate additional parsers against offline builds, grammar licenses and fixture results.
4. Link evidence to components by package root, version and source path. Keep declared and detected licenses separate. Report conflicts and missing source explicitly. Do not execute project code or install dependencies during a scan.
5. Produce one JSON report with per-scanner coverage, component identities and source locations. Retain the individual commands and CycloneDX exports.

## Acceptance tests before rollout

| Input | Required result |
| --- | --- |
| Go and Python both use SHA-256, JavaScript also present | One SHA-256 asset, two locations, partial cryptography coverage until JavaScript is supported |
| Two functions import SHA-256 and MD5 under the same alias | Correct algorithm at each line in either function order |
| Python comprehension shadows hashlib | No standard library attribution inside the comprehension. A real call afterwards still counts |
| Executable f-string field versus escaped braces | Resolve the call or flag incomplete coverage. Literal braces yield no finding |
| SPDX declaration MIT / GPL-2.0-only | Preserve the invalid declaration for review. No verified MIT-only result |
| Manifest declares MIT, shipped license text matches GPL | Keep both observations and flag the conflict |
| Successful file plus an unreadable input | Keep valid findings and mark the report partial, including in saved output |
| Valid empty scan versus parse failure | Distinct machine-readable outcomes, even when both result lists are empty |

Run each reader against positive, negative, malformed and ambiguous fixtures. Assert exact paths, symbols, positions and unexpected findings. Repeat mixed scans to check deterministic results. Validate CycloneDX 1.6 and 1.7 exports. Track precision and recall on independently labeled projects before setting release thresholds.

## Delivery sequence

1. Fix Python scope handling and evidence validation. Gate the merge on regression tests. Preserve legacy consumers while introducing an opt-in strict output contract.
2. Add a unified CLI. The proposed command is `eu-classifier scan . --strict --json report.json`. Distinguish complete, partial and failed scans from the separate question of whether review is needed.
3. Publish standalone binaries and platform-specific Python wheels from the same tagged build. Test installation with no Go toolchain and no network on each supported OS and architecture. Include license notices and checksums. A later Python wrapper can invoke the bundled command and read its JSON.
4. Use Rust and Cargo to test reuse, then add C and C++ with explicit build-context limits. Keep ecosystem discovery independently testable.

A successful process exit does not establish license compatibility or cryptographic safety. Preserve evidence for human review.
