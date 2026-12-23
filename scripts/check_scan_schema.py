"""Check the embedded repository report schema against real scanner output."""
from copy import deepcopy
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
exe = Path(sys.argv[1]).resolve()
schema = subprocess.check_output([exe, "schema"])
if schema != (ROOT / "cmd/eu-classifier/report.schema.json").read_bytes():
    raise RuntimeError("embedded schema differs from source")
Draft202012Validator.check_schema(json.loads(schema))
validator = Draft202012Validator(json.loads(schema))


def scan(folder, expected):
    run = subprocess.run([exe, "scan", folder], capture_output=True)
    if run.returncode != expected:
        raise RuntimeError((run.returncode, run.stderr))
    report = json.loads(run.stdout)
    validator.validate(report)
    return report


def reject(report):
    if validator.is_valid(report):
        raise AssertionError("contradictory report accepted")


with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    scan(root, 1)
    py = root / "app.py"
    py.write_text("# SPDX-License-Identifier: MIT OR\n", encoding="utf-8")
    scan(root, 3)
    py.write_text("# SPDX-License-Identifier: GPL-2.0+\n", encoding="utf-8")
    review = scan(root, 3)
    if review["licenses"]["findings"][0]["Classifications"][0]["Type"] != "strong-copyleft":
        raise AssertionError("a deprecated tag is not a finding")
    py.write_text("# SPDX-License-Identifier: MIT\nimport hashlib\nhashlib.sha256()\n", encoding="utf-8")
    (root / "main.go").write_text('package p\nimport "crypto/sha256"\nvar f = sha256.Sum256\n', encoding="utf-8")
    complete = scan(root, 0)
    if complete["schema_version"] != 2:
        raise AssertionError("expected repository schema v2")
    reject(dict(complete, schema_version=1))
    if complete != scan(root, 0):
        raise AssertionError("unstable mixed scan")
    bad = deepcopy(complete)
    bad["cryptography"]["assets"][0]["occurrences"] = []
    reject(bad)
    bad = deepcopy(complete)
    del bad["licenses"]["findings"][0]["Classifications"][0]["Confidence"]
    reject(bad)
    (root / "app.js").write_text("require('node:crypto')", encoding="utf-8")
    partial = scan(root, 5)
    reject(dict(partial, scan_status="complete"))
    reject(dict(partial, needs_review=False))
    partial["cryptography"]["scan"]["diagnostics"] = []
    reject(partial)
    py.write_text("import hashlib\nhashlib.md5(data, usedforsecurity=False)\n", encoding="utf-8")
    flagged = scan(root, 5)
    reject(dict(flagged, schema_version=1))
    md5 = next(a for a in flagged["cryptography"]["assets"] if a["name"] == "MD5")
    occurrence, = md5["occurrences"]
    if occurrence.get("usedforsecurity") is not False or md5["status"] != "insecure":
        raise AssertionError(md5)
    occurrence["usedforsecurity"] = "False"
    reject(flagged)

unknown = scan(ROOT / "corpus/License/LicenseRef-Xcode", 3)["licenses"]
match, = unknown["findings"][0]["Classifications"]
if (match["Name"], match["Type"]) != ("LicenseRef-Xcode", "unknown") or [
        issue["code"] for issue in unknown["scan"]["diagnostics"]] != ["LICENSE_TYPE_UNKNOWN"]:
    raise AssertionError(unknown)

scan(ROOT / "modellicense/testdata/models", 3)
print("Validated complete, failed, review, partial and model reports and rejected invalid examples.")
