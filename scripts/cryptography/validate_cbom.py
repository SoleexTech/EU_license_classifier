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

"""Validate CycloneDX BOMs against the official JSON schemas.

CI runs it on the cryptography BOMs of identify_cryptography and the model
BOMs of identify_model_license. The schemas (CycloneDX 1.6.1 and 1.7, with the SPDX, JSF and cryptography
registry schemas they reference) are in cryptography/testdata/cyclonedx. Each
BOM is checked against the schema of its specVersion.

    pip install -r scripts/cryptography/requirements.txt
    python3 scripts/cryptography/validate_cbom.py cbom.json ...
"""

import argparse
import json
import pathlib
import sys

from jsonschema import Draft7Validator
from referencing import Registry, Resource
from referencing.jsonschema import DRAFT7

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCHEMAS = ROOT / "cryptography" / "testdata" / "cyclonedx"


def registry(version):
    resources = []
    for path in sorted((SCHEMAS / version).glob("*.schema.json")):
        schema = json.loads(path.read_text(encoding="utf-8"))
        resource = Resource.from_contents(schema, default_specification=DRAFT7)
        # The BOM schema refers to the others by file name.
        resources.append((path.name, resource))
        if "$id" in schema:
            resources.append((schema["$id"], resource))
    return Registry().with_resources(resources)


def validate(path):
    bom = json.loads(pathlib.Path(path).read_text(encoding="utf-8"))
    version = bom.get("specVersion")
    if version not in ("1.6", "1.7"):
        return [f"specVersion {version!r} is not 1.6 or 1.7"]
    schema = json.loads((SCHEMAS / version / f"bom-{version}.schema.json").read_text(encoding="utf-8"))
    validator = Draft7Validator(schema, registry=registry(version))
    return [
        f"{'/'.join(str(p) for p in error.absolute_path) or '(root)'}: {error.message}"
        for error in sorted(validator.iter_errors(bom), key=lambda e: list(e.absolute_path))
    ]


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("bom", nargs="+", help="CycloneDX JSON files")
    args = parser.parse_args()
    failed = False
    for path in args.bom:
        errors = validate(path)
        if errors:
            failed = True
            print(f"{path}: {len(errors)} schema error(s)")
            for e in errors[:50]:
                print("  " + e)
        else:
            print(f"{path}: valid")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
