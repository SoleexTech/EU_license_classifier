# CycloneDX validator

`validate_bom.py` checks a bill of materials against the official CycloneDX
JSON schema of its `specVersion` (1.6 or 1.7). It reads both kinds of BOM
this repository writes: the cryptography BOM (CBOM) of
`identify_cryptography` and the model BOM of `identify_model_license`.

| File | What it is |
| --- | --- |
| `validate_bom.py` | The validator. It prints `valid` or the schema errors of each file and exits with status 1 if any file is not valid |
| `requirements.txt` | The Python packages it needs, pinned |

The schemas are unmodified copies in
[`internal/cyclonedx/schemas`](../../internal/cyclonedx/schemas/README.md),
with their sources and SHA-256. The validator reads nothing from the network.

Run from the repository root:

```bash
pip install -r scripts/cyclonedx/requirements.txt
```

```bash
python3 scripts/cyclonedx/validate_bom.py cbom.json model-bom.json
```

CI runs it on the BOMs both tools write for their test data, in both
CycloneDX versions.
