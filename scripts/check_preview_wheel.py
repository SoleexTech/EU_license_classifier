"""Install a local Linux preview wheel and test the four installed commands."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import venv

from packaging.version import Version

from build_preview_wheel import COMMANDS

ROOT = Path(__file__).resolve().parents[1]


def check_versions(history, released):
    if len(history) < 2:
        raise ValueError("An upgrade requires two preview versions")
    versions = [Version(value) for value in history]
    for version in versions:
        if version.dev is None or str(version) != f"{version.base_version}.dev{version.dev}":
            raise ValueError(f"Expected a development version, got {version}")
    for old, new in zip(versions, versions[1:]):
        if new <= old or new.dev <= old.dev:
            raise ValueError(f"Preview must advance from {old}, got {new}")
    latest = versions[-1]
    # Recording a release must not invalidate its last preview. Once a
    # later preview exists it can target only the following patch.
    following = (released.major, released.minor, released.micro + 1)
    if latest.release not in (released.release, following):
        raise ValueError(f"Expected the current or next patch of {released}, got {latest}")
    return latest


def previous_fixture(work, version):
    """Provide an installed version for CI without publishing old binaries.
    Its commands are placeholders, which the upgrade must replace."""
    stage = work / "fixture"
    info = stage / f"eu_license_classifier_preview-{version}.dist-info"
    info.mkdir(parents=True)
    scripts = stage / f"eu_license_classifier_preview-{version}.data" / "scripts"
    scripts.mkdir(parents=True)
    for name in COMMANDS:
        (scripts / name).write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
    (info / "METADATA").write_text(
        f"Metadata-Version: 2.1\nName: eu-license-classifier-preview\nVersion: {version}\n",
        encoding="utf-8")
    (info / "WHEEL").write_text(
        "Wheel-Version: 1.0\nRoot-Is-Purelib: false\nTag: py3-none-linux_x86_64\n",
        encoding="utf-8")
    subprocess.run([sys.executable, "-m", "wheel", "pack", stage], cwd=work, check=True)
    return next(work.glob("*.whl"))


def check(wheel, work, previous=None):
    history = (ROOT / "scripts/preview_versions.txt").read_text(encoding="utf-8").splitlines()
    changelog = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8")
    released = max(map(Version, re.findall(r"^## \[(\d+\.\d+\.\d+)\]", changelog, re.M)))
    version = check_versions(history, released)
    expected = f"eu_license_classifier_preview-{version}-py3-none-linux_x86_64.whl"
    if wheel.name != expected:
        raise ValueError(f"Expected {expected}, got {wheel.name}")
    for doc in ("README.md", "docs/repository-scan.md"):
        if expected not in (ROOT / doc).read_text(encoding="utf-8"):
            raise ValueError(f"Update the wheel filename in {doc}")

    if f"/badge/preview-{version}-" not in (ROOT / "README.md").read_text(encoding="utf-8"):
        raise ValueError("Update the preview badge in README.md")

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

    def install(target, artifact, want):
        python = target / "bin/python"
        run(sys.executable, "-m", "pip", "--python", python,
            "install", "--no-index", "--no-deps", "--upgrade", artifact)
        installed = run(python, "-c", "from importlib.metadata import version; "
                        "print(version('eu-license-classifier-preview'))").strip()
        if installed != str(want):
            raise AssertionError(f"Installed {installed}, expected {want}")

    fresh = work / "fresh"
    venv.create(fresh, with_pip=False)
    install(fresh, wheel, version)
    install(prefix, previous or previous_fixture(work, history[-2]), history[-2])
    if not all((prefix / "bin" / name).is_file() for name in COMMANDS):
        raise AssertionError("The previous version installed no commands")
    install(prefix, wheel, version)
    for name in COMMANDS:
        if (prefix / "bin" / name).read_bytes() != (fresh / "bin" / name).read_bytes():
            raise AssertionError(f"Upgrade kept the previous {name}")
    project = work / "project"
    project.mkdir()
    app = project / "app.py"
    app.write_text("""# SPDX-License-Identifier: MIT
import hashlib as h
h.sha256()
if custom:
    h = Local()
    h.md5()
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
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("wheel", type=Path)
    parser.add_argument("previous", type=Path, nargs="?")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        check(args.wheel.resolve(), Path(tmp), args.previous and args.previous.resolve())
