# CycloneDX schemas

Unmodified copies of the official CycloneDX JSON schemas, from
[CycloneDX/specification](https://github.com/CycloneDX/specification),
Copyright (c) OWASP Foundation, licensed under the Apache License 2.0.

They are used by the tests of `cryptography`, by the catalogue generator in
[`scripts/cryptography`](../../../scripts/cryptography/README.md) and by
[`scripts/cyclonedx/validate_bom.py`](../../../scripts/cyclonedx/README.md), which CI runs on the BOMs of
`identify_cryptography` and `identify_model_license`. Nothing reads them at
run time.

| File | Source (`https://raw.githubusercontent.com/CycloneDX/specification/…`) | SHA-256 |
| --- | --- | --- |
| `1.6/bom-1.6.schema.json` | `1.6.1/schema/bom-1.6.schema.json` | `efc54d749e32a6e16abd19394b80b4c67d846e12c782e04505130375f94ea541` |
| `1.6/spdx.schema.json` | `1.6.1/schema/spdx.schema.json` | `c41917196639055e9f9670811bac23ef777732144f3ff5a2f39686f61580dbe6` |
| `1.6/jsf-0.82.schema.json` | `1.6.1/schema/jsf-0.82.schema.json` | `8bae002c25e723db7ee1f26afde680ae1a2b1a8f6b4b4b0fd65dc3becb090aae` |
| `1.7/bom-1.7.schema.json` | `1.7/schema/bom-1.7.schema.json` | `df472ef4aaf593904c479293723a1a5c191d6672715c93b3c0b5c318f3914221` |
| `1.7/cryptography-defs.schema.json` | `1.7/schema/cryptography-defs.schema.json` | `018ea7f78b5208ec647cfd10f669cc9c26aba6aceb79c4da7f9c0ef4c99b60de` |
| `1.7/spdx.schema.json` | `1.7/schema/spdx.schema.json` | `54a6288292bc6c90b0d3952f5f939f17436fa76704ffe68a46e5b78539c7cc1b` |
| `1.7/jsf-0.82.schema.json` | `1.7/schema/jsf-0.82.schema.json` | `8bae002c25e723db7ee1f26afde680ae1a2b1a8f6b4b4b0fd65dc3becb090aae` |

`1.6.1` and `1.7` are tags of that repository. To check the copies:

```bash
cd internal/cyclonedx/schemas && sha256sum -c <<'EOF'
efc54d749e32a6e16abd19394b80b4c67d846e12c782e04505130375f94ea541  1.6/bom-1.6.schema.json
df472ef4aaf593904c479293723a1a5c191d6672715c93b3c0b5c318f3914221  1.7/bom-1.7.schema.json
018ea7f78b5208ec647cfd10f669cc9c26aba6aceb79c4da7f9c0ef4c99b60de  1.7/cryptography-defs.schema.json
EOF
```
