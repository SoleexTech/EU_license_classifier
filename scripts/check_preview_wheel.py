"""Install a local Linux preview wheel and test the four installed commands."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import venv

ROOT = Path(__file__).resolve().parents[1]


def check(wheel, work):
    prefix = work / "venv"
    venv.create(prefix, with_pip=False)
    # Only the installed commands and Python are on PATH, even on a Go builder.
    env = {"PATH": str(prefix / "bin"), "HOME": str(work), "PIP_CONFIG_FILE": os.devnull}

    def run(*args, expected=0):
        result = subprocess.run(args, cwd=work, env=env, capture_output=True, text=True)
        if result.returncode != expected:
            raise RuntimeError(f"{args} exited {result.returncode}, expected {expected}\n"
                               f"{result.stderr}\n{result.stdout}")
        return result.stdout

    run(sys.executable, "-m", "pip", "--python", prefix / "bin/python",
        "install", "--no-index", "--no-deps", wheel)
    project = work / "project"
    project.mkdir()
    app = project / "app.py"
    app.write_text("""# SPDX-License-Identifier: MIT
import hashlib as h
h.sha256()
def local():
    from . import h
    return h.md5()
h = other
h.md5()
""", encoding="utf-8")
    (project / "main.go").write_text(
        'package p\nimport "crypto/sha256"\nvar f = sha256.Sum256\n', encoding="utf-8")

    if "Tag:MIT " not in run("identify_license", "-strict", app):
        raise AssertionError("missing MIT declaration")
    cryptography = run("identify_cryptography", "-strict", app)
    if "app.py:3:1 SHA-256 " not in cryptography or "MD5" in cryptography:
        raise AssertionError(cryptography)
    model = ROOT / "modellicense/testdata/models/example-llama-finetune"
    if "LicenseRef-scancode-llama-3.1-license-2024" not in run(
            "identify_model_license", "-strict", model, expected=3):
        raise AssertionError("missing model license")

    def scan(expected):
        report = json.loads(run("eu-classifier", "scan", project, expected=expected))
        assets = report["cryptography"]["assets"]
        if [a["name"] for a in assets] != ["SHA-256"]:
            raise AssertionError(assets)
        locations = [(o["path"], o["line"], o["symbol"]) for o in assets[0]["occurrences"]]
        if locations != [("app.py", 3, "hashlib.sha256"), ("main.go", 3, "crypto/sha256.Sum256")]:
            raise AssertionError(locations)
        return report

    complete = scan(0)
    if complete["scan_status"] != "complete" or complete["models"]["scan"]["scan_status"] != "no_input":
        raise AssertionError(complete)
    for name, source, code in [
        ("client.ts", "export const x = 1;", "UNSUPPORTED_LANGUAGE"),
        ("broken.py", "import hashlib\nhashlib.md5(", "SOURCE_PARSE_ERROR"),
    ]:
        path = project / name
        path.write_text(source, encoding="utf-8")
        partial = scan(5)
        issues = partial["cryptography"]["scan"]["diagnostics"]
        if partial["scan_status"] != "partial" or not partial["needs_review"] or [
                (i["path"], i["code"]) for i in issues] != [(name, code)]:
            raise AssertionError(partial)
        path.unlink()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        check(Path(sys.argv[1]).resolve(), Path(tmp))
