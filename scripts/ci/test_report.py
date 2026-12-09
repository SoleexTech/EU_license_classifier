#!/usr/bin/env python3
# Copyright 2026 Soleex BV
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""Turn `go test -json` output into a readable log and a Markdown summary.

    go test -count=1 -json ./... > go-test.json
    scripts/ci/test_report.py go-test.json --log go-test.log --summary summary.md

The log has every package's output in order, with each test's log lines
(t.Log) under the test, as `go test -v` prints them. The summary counts the
tests of each package and, for the suites with one subtest per case
(scenarios, corpus self-match), how many cases passed; it lists every failure
with its output. CI appends it to the job summary and keeps the log as an
artifact.

The script prints a short report and exits 1 if any test or package failed,
or the input has no test results at all. Only the standard library is used.
"""

from __future__ import annotations

import argparse
import json
import sys
from collections import defaultdict
from pathlib import Path

# Suites with one subtest per case, counted on their own in the summary.
CASE_SUITES = {
    "TestMatchScenarios": "Scenarios (corpus/testdata/scenarios/)",
    "TestCorpusSelfMatch": "Corpus self-match (corpus/)",
}

MAX_FAILURE_LINES = 60


def counts(results: list[str]) -> str:
    """Say how many of the tests passed. A skipped test did not run, so it
    is not counted as passed; skipped tests are named on their own."""
    skipped = results.count("skip")
    text = f"{results.count('pass')} of {len(results)} passed"
    return text + (f", {skipped} skipped" if skipped else "")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("input", help="go test -json output, or - for standard input")
    ap.add_argument("--log", type=Path, help="write the readable log here")
    ap.add_argument("--summary", type=Path, help="append the Markdown summary here (for example $GITHUB_STEP_SUMMARY)")
    ap.add_argument("--title", default="Test report", help="heading of the summary")
    args = ap.parse_args()

    stream = sys.stdin if args.input == "-" else open(args.input, encoding="utf-8", errors="replace")
    order: list[str] = []                       # packages, in the order they appear
    output: dict[str, list[str]] = defaultdict(list)
    test_output: dict[tuple[str, str], list[str]] = defaultdict(list)
    result: dict[tuple[str, str], str] = {}     # (package, test) -> pass/fail/skip
    pkg_result: dict[str, tuple[str, float]] = {}
    stray: list[str] = []                       # lines that are not JSON, such as build errors
    with stream:
        for line in stream:
            try:
                ev = json.loads(line)
            except json.JSONDecodeError:
                stray.append(line.rstrip("\n"))
                continue
            pkg = ev.get("Package", "")
            if pkg and pkg not in order:
                order.append(pkg)
            test, action = ev.get("Test"), ev.get("Action")
            if action == "build-output":  # Go 1.24 and later report build errors as events
                stray.append(ev.get("Output", "").rstrip("\n"))
            elif action == "output":
                output[pkg].append(ev.get("Output", ""))
                if test:
                    test_output[(pkg, test)].append(ev.get("Output", ""))
            elif action in ("pass", "fail", "skip"):
                if test:
                    result[(pkg, test)] = action
                else:
                    pkg_result[pkg] = (action, ev.get("Elapsed", 0.0))

    if args.log:
        with args.log.open("w", encoding="utf-8") as f:
            for line in stray:
                f.write(line + "\n")
            for pkg in order:
                f.write(f"===== {pkg}\n")
                f.write("".join(output[pkg]))

    failures = sorted(k for k, v in result.items() if v == "fail")
    failed_pkgs = [p for p in order if pkg_result.get(p, ("", 0))[0] == "fail"]
    md = [f"### {args.title}", ""]
    md += ["| Package | Result | Tests | Subtests | Time |", "| --- | --- | ---: | ---: | ---: |"]
    for pkg in order:
        res, elapsed = pkg_result.get(pkg, ("?", 0.0))
        tests = [t for (p, t) in result if p == pkg]
        top = sum(1 for t in tests if "/" not in t)
        icon = {"pass": "✅ pass", "fail": "❌ fail", "skip": "⏭️ no tests"}.get(res, res)
        md.append(f"| `{pkg}` | {icon} | {top} | {len(tests) - top} | {elapsed:.1f} s |")
    md.append("")
    for suite, label in CASE_SUITES.items():
        cases = [v for (p, t), v in result.items() if t.startswith(suite + "/")]
        if cases:
            md.append(f"- **{label}:** {counts(cases)}")
    md.append(f"- **All tests and subtests:** {counts(list(result.values()))}")
    md.append("")
    if stray:
        md += ["<details><summary>Output that is not test results (build errors?)</summary>", "", "```text"]
        md += stray[:MAX_FAILURE_LINES] + ["```", "</details>", ""]
    for pkg, test in failures:
        # Report the innermost failing test; its parents fail with it.
        if any(p == pkg and t.startswith(test + "/") for p, t in failures):
            continue
        lines = "".join(test_output[(pkg, test)]).splitlines()
        md += [f"<details><summary>❌ <code>{test}</code> in <code>{pkg}</code></summary>", "", "```text"]
        md += lines[-MAX_FAILURE_LINES:] + ["```", "</details>", ""]
    summary = "\n".join(md) + "\n"
    if args.summary:
        with args.summary.open("a", encoding="utf-8") as f:
            f.write(summary)

    for pkg in order:
        res, elapsed = pkg_result.get(pkg, ("?", 0.0))
        print(f"{res:5} {pkg} ({elapsed:.1f} s)")
    for line in md:
        if line.startswith("- "):
            print(line.replace("**", ""))
    for pkg, test in failures:
        print(f"FAIL {pkg} {test}")
        if not any(p == pkg and t.startswith(test + "/") for p, t in failures):
            for line in "".join(test_output[(pkg, test)]).splitlines()[-MAX_FAILURE_LINES:]:
                print("    " + line)
    for line in stray:
        print(line)
    if not result and not pkg_result:
        print("no test results in the input", file=sys.stderr)
        return 1
    return 1 if failures or failed_pkgs else 0


if __name__ == "__main__":
    sys.exit(main())
