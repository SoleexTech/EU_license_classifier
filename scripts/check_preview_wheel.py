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
for h in [Helper()]: h.md5(data)
with manager() as h: h.md5(data)
import hashlib as h
(h, other) = pair
h.md5(data)
import hashlib as h
import ssl
def typed(ctx: ssl.SSLContext) -> ssl.SSLContext: return ctx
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
    if complete["schema_version"] != 2:
        raise AssertionError("unexpected combined report version")
    if complete["scan_status"] != "complete" or complete["models"]["scan"]["scan_status"] != "no_input":
        raise AssertionError(complete)
    for name, source, codes in [
        ("client.ts", "export const x = 1;", ["UNSUPPORTED_LANGUAGE"]),
        ("broken.py", "import hashlib\nhashlib.md5(", ["SOURCE_PARSE_ERROR"]),
        ("unsupported.py", "from Crypto.Cipher import AES\nAES.new(key, AES.MODE_GCM)",
         ["CRYPTOGRAPHY_UNSUPPORTED_LIBRARY", "CRYPTOGRAPHY_UNSUPPORTED_CALL"]),
    ]:
        path = project / name
        path.write_text(source, encoding="utf-8")
        partial = scan(5)
        issues = partial["cryptography"]["scan"]["diagnostics"]
        if partial["scan_status"] != "partial" or not partial["needs_review"] or [
                (i["path"], i["code"]) for i in issues] != [(name, code) for code in codes]:
            raise AssertionError(partial)
        path.unlink()

    app.write_text("""from contextlib import nullcontext
import hashlib as h
with nullcontext(h) as h:
    h.md5(data, usedforsecurity=False)
h, saved = Local(), h
h.md5(data)
saved.sha256(data)
""", encoding="utf-8")
    report = json.loads(run("eu-classifier", "scan", project))
    uses = [(o["line"], o["symbol"], o.get("usedforsecurity"))
            for asset in report["cryptography"]["assets"]
            for o in asset["occurrences"] if o["path"] == "app.py"]
    if sorted(uses) != [(4, "hashlib.md5", False), (7, "hashlib.sha256", None)]:
        raise AssertionError(uses)

    check_license_types(run, work)
    check_mixed_keys(run, work)
    check_model_discovery(run, work)


def check_model_discovery(run, work):
    fixtures = ROOT / "modellicense/testdata/models"
    project = work / "mixed-models"
    nested = project / "models/local"
    nested.mkdir(parents=True)
    (project / "app.py").write_text("import hashlib\n", encoding="utf-8")
    (project / "main.go").write_text("package p\n", encoding="utf-8")
    (project / "README.md").write_text("# Application\n", encoding="utf-8")
    (project / "LICENSE").write_bytes((fixtures / "example-mit/LICENSE").read_bytes())
    weights = (fixtures / "example-llama-finetune/model.safetensors").read_bytes()
    (nested / "model.safetensors").write_bytes(weights)
    out = work / "inventory.json"

    def inventories(project):
        run("identify_model_license", "-strict", "-json", out, project, expected=3)
        yield json.loads(out.read_bytes())["report"]["models"]
        yield json.loads(run("eu-classifier", "scan", project, expected=3))["models"]["report"]["models"]

    for extra in (None, "cache.bin", "model_index.json"):
        if extra:
            (project / extra).write_bytes(b"{}")
        for models in inventories(project):
            model, = [m for m in models if m["name"] == "local"]
            if (model.get("texts") or not model["needs_review"]
                    or [f["file"] for f in model["files"]] != ["model.safetensors"]):
                raise AssertionError(models)
        if extra:
            (project / extra).unlink()

    # A card declaration plus an empty or corrupt index is not a pipeline.
    readme = project / "README.md"
    readme.write_bytes(b"---\nlicense: mit\n---\n")
    index = project / "model_index.json"
    for content in (b"{}", b"invalid"):
        index.write_bytes(content)
        for models in inventories(project):
            root, child = models
            if (root["files"] or child["name"] != "local" or child["texts"]
                    or not child["needs_review"] or len(child["files"]) != 1):
                raise AssertionError(models)
    index.unlink()
    readme.unlink()

    # Direct weights can have nested terms without any README.
    standalone = work / "nested-terms"
    (standalone / "licenses").mkdir(parents=True)
    (standalone / "model.safetensors").write_bytes(weights)
    (standalone / "LICENSE").write_bytes((project / "LICENSE").read_bytes())
    (standalone / "licenses/LICENSE").write_bytes(b"Custom model terms. No commercial use.")
    for models in inventories(standalone):
        model, = models
        if ([t["file"] for t in model["texts"]] != ["LICENSE", "licenses/LICENSE"]
                or not model["needs_review"]
                or not any(f["code"] == "unidentified-text" for f in model["findings"])):
            raise AssertionError(model)

    check_model_license_scope(run, work, weights, (project / "LICENSE").read_bytes())

    deep = project.joinpath(*(["sub"] * 64), "deep_artifact")
    deep.mkdir(parents=True)
    (deep / "model.safetensors").write_bytes(weights)
    report = json.loads(run("eu-classifier", "scan", project, expected=5))
    scan = report["models"]["scan"]
    issue, = scan["diagnostics"]
    if (report["scan_status"] != "partial" or scan["analyzed"] != 1
            or issue["code"] != "MODEL_SCAN_ERROR" or deep.relative_to(project).as_posix() not in issue["detail"]
            or "depth limit 64" not in issue["detail"]
            or str(work) in issue["detail"]):
        raise AssertionError(scan)

    # Isolate unreadable cards from any weights, including the depth fixture.
    project = work / "card-only"
    project.mkdir()
    (project / "LICENSE").write_bytes((fixtures / "example-mit/LICENSE").read_bytes())
    for card in (b"---\nlicense: [mit\n---\n", b"x" * (1024 * 1024 + 1)):
        (project / "README.md").write_bytes(card)
        for models in inventories(project):
            model, = models
            warning, = [f for f in model["findings"] if f["code"] == "file-not-read"]
            if "README.md" not in warning["message"] or not model["needs_review"]:
                raise AssertionError(model)

    app = work / "python-only"
    source = app.joinpath(*(["pkg"] * 9), "app.py")
    source.parent.mkdir(parents=True)
    source.write_text("import hashlib\nhashlib.sha256()\n", encoding="utf-8")
    report = json.loads(run("eu-classifier", "scan", app))
    if (report["scan_status"] != "complete" or report["models"]["scan"]["scan_status"] != "no_input"
            or report["cryptography"]["analyzed_by_language"].get("python") != 1):
        raise AssertionError(report)


def check_model_license_scope(run, work, weights, mit):
    ambiguous = (
        "LICENSE-model-server", "LICENSE-NOT-FOR-WEIGHTS", "LICENSE-MODEL.bak",
        "README-model-license.txt", "WEIGHTS-LICENSE.txt.old", "license-modeling.txt",
        "LICENSE-MODEL-CODE", "LICENSE", "CODESTRAL_MODEL_LICENSE",
    )
    explicit = ("LICENSE-MODEL", "WEIGHTS-LICENSE.txt", "MoDeL_LiCeNcE.MD", "COPYING.weights")
    root = work / "license-scope"
    expected = {}
    for language in ("go", "python", "mixed"):
        for number, filename in enumerate(ambiguous + explicit):
            project = root / f"{language}-{number:02}"
            helper = project / "tools/model-server"
            helper.mkdir(parents=True)
            (project / "model.safetensors").write_bytes(weights)
            (helper / filename).write_bytes(mit)
            if language != "python":
                (helper / "main.go").write_bytes(b"// SPDX-License-Identifier: MIT\npackage main\n")
            if language != "go":
                (helper / "helper.py").write_bytes(b"# SPDX-License-Identifier: MIT\n")
            expected[project.name] = (f"tools/model-server/{filename}", filename in ambiguous)

    # Batch the cases, but verify each decision independently of the exit code.
    out = work / "scope.json"
    run("identify_model_license", "-strict", "-json", out, root, expected=3)
    combined = json.loads(run("eu-classifier", "scan", root, expected=3))["models"]
    for result in (json.loads(out.read_bytes()), combined):
        models = result["report"]["models"]
        if len(models) != len(expected) or {m["name"] for m in models} != set(expected):
            raise AssertionError([m["name"] for m in models])
        for model in models:
            path, review = expected[model["name"]]
            text, = model["texts"]
            if (text["file"] != path or text["result"] != "standard"
                    or model["needs_review"] != review
                    or model["ai_act"]["flag"] != ("needs-review" if review else "likely-met")):
                raise AssertionError(model)
            if review and not any(f["code"] == "no-license" and path in f["message"]
                                  for f in model["findings"]):
                raise AssertionError(model)

    # Check individual exit codes and exported evidence for both outcomes.
    for filename, status in (("LICENSE-model-server", 3), ("LICENSE-MODEL", 0)):
        project, = [root / name for name, (path, _) in expected.items()
                    if name.startswith("mixed-") and Path(path).name == filename]
        run("eu-classifier", "scan", project, expected=status)
        for spec in ("1.6", "1.7"):
            bom = work / f"{filename}-{spec}.json"
            run("identify_model_license", "-strict", "-bom_spec", spec,
                "-bom", bom, project, expected=status)
            document = json.loads(bom.read_bytes())
            component, = document["components"]
            paths = [o["location"] for o in component["evidence"]["occurrences"]]
            want = [] if status else [{"expression": "MIT", "acknowledgement": "concluded"}]
            if (document["specVersion"] != spec or component.get("licenses", []) != want
                    or f"tools/model-server/{filename}" not in paths):
                raise AssertionError(component)


def check_license_types(run, work):
    """Compare installed commands to the source catalogue and mixed-expression rules."""
    data = json.loads((ROOT / "licensetype/licenses.json").read_text(encoding="utf-8"))
    cases = []
    for item in data["licenses"]:
        name = item["id"]
        unlisted = not item.get("spdx") and not name.startswith("LicenseRef-")
        review = unlisted or item.get("deprecated", False) or item["type"] == "unknown"
        cases.append((name, item["type"], item.get("network", False), review))
    for item in data["exceptions"]:
        kind = item["type"]
        # An exception of unknown effect leaves GPL's base type intact.
        cases.append(("GPL-2.0-only WITH " + item["id"],
                      "strong-copyleft" if kind == "unknown" else kind,
                      False, kind == "unknown" or item.get("deprecated", False)))
    mixed = "GPL-2.0+ OR LicenseRef-Own"
    cases.extend([
        ("EUPL-1.2 OR MPL-2.0", "weak-copyleft", False, False),
        ("MPL-2.0 OR EUPL-1.2", "weak-copyleft", False, False),
        ("(MIT OR GPL-2.0-only) AND EUPL-1.2", "weak-copyleft", True, False),
        ("AGPL-3.0-only AND MIT", "network-copyleft", True, False),
        ("AGPL-3.0-only WITH Classpath-exception-2.0", "weak-copyleft", True, False),
        ("SSPL-1.0 WITH Classpath-exception-2.0", "source-available", True, False),
        ("MIT OR LicenseRef-Own", "permissive", False, True),
        ("MIT AND LicenseRef-Own", "unknown", False, True),
        ("GPL-2.0-only WITH AdditionRef-Custom", "strong-copyleft", False, True),
        ("MIT-", "unknown", False, True),
        (mixed, "strong-copyleft", False, True),
    ])
    folder = work / "licenses"
    folder.mkdir()
    invalid = ["MIT | | GPL-2.0-only", "MIT / / GPL-2.0-only", "MIT /", "MIT, ||"]
    tags = [case[0] for case in cases] + invalid
    (folder / "tags.py").write_text("".join(f"# SPDX-License-Identifier: {tag}\n" for tag in tags),
                                    encoding="utf-8")
    out = work / "licenses.json"
    run("identify_license", "-strict", "-json", out, folder, expected=3)
    single = json.loads(out.read_text(encoding="utf-8"))
    combined = json.loads(run("eu-classifier", "scan", folder, expected=3))["licenses"]
    expected = [(line, name, kind, network) for line, (name, kind, network, _) in enumerate(cases, 1)]
    issues = [(line, "SPDX_REVIEW") for line, case in enumerate(cases, 1) if case[3]]
    issues.extend((line, "SPDX_INVALID_EXPRESSION") for line in range(len(cases) + 1, len(tags) + 1))
    for report in (single, combined):
        finding, = report["findings"]
        mixed_match, = [m for m in finding["Classifications"] if m["Name"] == mixed]
        problems = mixed_match.get("Problems")
        if problems != ["GPL-2.0+ is deprecated; use GPL-2.0-or-later",
                        "unknown license type for LicenseRef-Own"]:
            raise AssertionError(problems)
        actual = [(m["StartLine"], m["Name"], m["Type"], m.get("Network", False))
                  for m in finding["Classifications"]]
        diagnostics = [(d["line"], d["code"]) for d in report["scan"]["diagnostics"]]
        for got, want in ((actual, expected), (sorted(diagnostics), issues)):
            if len(got) != len(want):
                raise AssertionError((len(got), len(want)))
            for value, target in zip(got, want):
                if value != target:
                    raise AssertionError((value, target))

    # A clean Markdown table must succeed independently of the review cases.
    (folder / "tags.py").unlink()
    (folder / "README.md").write_text(
        "File | SPDX-License-Identifier: Apache-2.0 |\n--- | --- |\nsrc | SPDX-License-Identifier: MIT |\n"
        "| src | License: SPDX-License-Identifier: MIT |\n"
        "**src** | SPDX-License-Identifier: MIT |\n", encoding="utf-8")
    run("identify_license", "-strict", "-json", out, folder)
    for report in (json.loads(out.read_text(encoding="utf-8")),
                   json.loads(run("eu-classifier", "scan", folder))["licenses"]):
        finding, = report["findings"]
        rows = [(m["Name"], m["Type"], m["StartLine"]) for m in finding["Classifications"]]
        if rows != [("Apache-2.0", "permissive", 1)] + [("MIT", "permissive", line) for line in (3, 4, 5)]:
            raise AssertionError(rows)

    # A heading starts a new block even when the pipe count matches the table.
    (folder / "README.md").write_text(
        "A | B | C\n--- | --- | ---\nx | y | z\n# SPDX-License-Identifier: MIT || GPL-2.0-only\n",
        encoding="utf-8")
    run("identify_license", "-strict", "-json", out, folder, expected=3)
    for report in (json.loads(out.read_text(encoding="utf-8")),
                   json.loads(run("eu-classifier", "scan", folder, expected=3))["licenses"]):
        issues = [(d["line"], d["code"]) for d in report["scan"]["diagnostics"]]
        if report["findings"] or issues != [(4, "SPDX_INVALID_EXPRESSION")]:
            raise AssertionError(report)

    # Keep source comments separate from Markdown so a warning in one
    # fixture cannot mask the wrong exit status in the other.
    (folder / "README.md").unlink()
    (folder / "app.py").write_text(
        "# Generated | SPDX-License-Identifier: MIT || GPL-2.0-only\n"
        "flags = 1 | 2  # SPDX-License-Identifier: MIT || GPL-2.0-only\n", encoding="utf-8")
    (folder / "main.go").write_text(
        "// Generated | SPDX-License-Identifier: MIT || GPL-2.0-only\npackage main\n"
        "const flags = 1 | 2 // SPDX-License-Identifier: MIT || GPL-2.0-only\n", encoding="utf-8")
    run("identify_license", "-strict", "-json", out, folder, expected=3)
    for report in (json.loads(out.read_text(encoding="utf-8")),
                   json.loads(run("eu-classifier", "scan", folder, expected=3))["licenses"]):
        issues = sorted((Path(d["path"]).name, d["line"], d["code"]) for d in report["scan"]["diagnostics"])
        expected = [("app.py", 1), ("app.py", 2), ("main.go", 1), ("main.go", 3)]
        if report["findings"] or issues != [(name, line, "SPDX_INVALID_EXPRESSION") for name, line in expected]:
            raise AssertionError(report)


def check_mixed_keys(run, work):
    """Both languages should contribute to a single key-size-specific asset."""
    folder = work / "keys"
    folder.mkdir()
    (folder / "client.py").write_text(
        "from cryptography.hazmat.primitives.asymmetric import rsa\n"
        "key = rsa.generate_private_key(65537, 2048)\n", encoding="utf-8")
    (folder / "server.go").write_text(
        'package keys\nimport "crypto/rsa"\nimport "crypto/rand"\n'
        'var key, err = rsa.GenerateKey(rand.Reader, 2048)\n', encoding="utf-8")
    report = json.loads(run("eu-classifier", "scan", folder))["cryptography"]
    if report["analyzed_by_language"] != {"python": 1, "go": 1}:
        raise AssertionError(report)
    out = work / "crypto.json"
    run("identify_cryptography", "-strict", "-json", out, folder)
    for result in (report, json.loads(out.read_text(encoding="utf-8"))):
        rsa, = [a for a in result["assets"] if a["name"] == "RSA-2048"]
        locations = [(o["language"], Path(o["path"]).name, o["line"], o["symbol"]) for o in rsa["occurrences"]]
        if locations != [
            ("python", "client.py", 2, "cryptography.hazmat.primitives.asymmetric.rsa.generate_private_key"),
            ("go", "server.go", 4, "crypto/rsa.GenerateKey"),
        ]:
            raise AssertionError(locations)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("wheel", type=Path)
    parser.add_argument("previous", type=Path, nargs="?")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        check(args.wheel.resolve(), Path(tmp), args.previous and args.previous.resolve())
