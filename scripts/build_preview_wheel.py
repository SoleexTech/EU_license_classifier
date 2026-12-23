"""Build the offline Linux x86-64 preview with Go and python -m wheel."""
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
NAME = "eu_license_classifier_preview"
VERSION = (ROOT / "scripts/preview_versions.txt").read_text(encoding="utf-8").splitlines()[-1]
TARGET = f"{NAME}-{VERSION}"
COMMANDS = ("eu-classifier", "identify_license", "identify_cryptography",
            "identify_model_license")


def go(*args):
    env = dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0")
    return subprocess.check_output(["go", *args], cwd=ROOT, env=env, text=True).strip()


def build(stage):
    scripts = stage / f"{TARGET}.data" / "scripts"
    scripts.mkdir(parents=True)
    metadata = stage / f"{TARGET}.dist-info"
    licenses = metadata / "licenses"
    licenses.mkdir(parents=True)
    for name in COMMANDS:
        go("build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w",
           "-o", str(scripts / name), f"./cmd/{name}")
    for name in ("NOTICE", "LICENSE"):
        shutil.copyfile(ROOT / name, licenses / name)
    shutil.copyfile(Path(go("env", "GOROOT")) / "LICENSE", licenses / "go-LICENSE")
    # A dependency's files are named by its whole module path
    # (go.yaml.in_yaml_v3@v3.0.6-LICENSE): the last part alone says little
    # and is not unique.
    modules = go("list", "-buildvcs=false", "-deps", "-f",
                 "{{if .Module}}{{if not .Module.Main}}"
                 "{{.Module.Path}}@{{.Module.Version}}\t{{.Module.Dir}}{{end}}{{end}}",
                 *(f"./cmd/{name}" for name in COMMANDS))
    for line in sorted(set(modules.splitlines()) - {""}):
        module, directory = line.split("\t")
        notices = [p for p in Path(directory).iterdir() if p.is_file()
                   and ("LICENSE" in p.name or p.name == "NOTICE")]
        if not any("LICENSE" in p.name for p in notices):
            raise RuntimeError(f"Missing dependency license in {module}")
        for path in notices:
            shutil.copyfile(path, licenses / f"{module.replace('/', '_')}-{path.name}")
    for doc in ("docs/strict-scans.md", "docs/repository-scan.md",
                "cmd/eu-classifier/report.schema.json"):
        shutil.copyfile(ROOT / doc, metadata / Path(doc).name)
    (metadata / "WHEEL").write_text(
        "Wheel-Version: 1.0\nGenerator: preview\nRoot-Is-Purelib: false\n"
        "Tag: py3-none-linux_x86_64\n", encoding="utf-8")
    # The expression names the license of this project. The texts of what
    # the commands are built with are the license files.
    files = "".join(f"License-File: {p.name}\n" for p in sorted(licenses.iterdir()))
    (metadata / "METADATA").write_text(
        f"Metadata-Version: 2.4\nName: {NAME.replace('_', '-')}\nVersion: {VERSION}\n"
        "Summary: Offline repository scanners for Linux x86-64\n"
        f"License-Expression: Apache-2.0\n{files}", encoding="utf-8")


def pack_environment():
    """Date the files in the wheel by the last commit, unless the caller set
    SOURCE_DATE_EPOCH: two builds of one commit then give the same wheel."""
    env = dict(os.environ)
    if "SOURCE_DATE_EPOCH" not in env:
        done = subprocess.run(["git", "log", "-1", "--format=%ct"], cwd=ROOT,
                              capture_output=True, text=True)
        if done.returncode == 0 and done.stdout.strip():
            env["SOURCE_DATE_EPOCH"] = done.stdout.strip()
    return env


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        build(Path(tmp).resolve())
        subprocess.run([sys.executable, "-m", "wheel", "pack", tmp], check=True,
                       env=pack_environment())
