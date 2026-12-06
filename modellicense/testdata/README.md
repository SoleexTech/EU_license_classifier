# Example models

Small model folders for the tests of `modellicense` and
`identify_model_license`. CI writes their CycloneDX BOMs and validates them
against the official schemas.

| Folder | What it shows |
| --- | --- |
| `models/example-mit` | A card that declares `mit`, and an MIT text: identified |
| `models/example-llama-finetune` | A card that declares `llama3.1` and a Llama 3.1 base model, with no license text: the label's conditions, and a base model whose license the catalogue knows |
| `models/example-own-terms` | `license: other` with a `license_name`, and terms written for these tests: unidentified |

`profile.json` is the example company profile of
[docs/model-licenses.md](../../docs/model-licenses.md#conditions-and-the-company-profile).

The MIT text is the corpus copy (`corpus/License/MIT/pristine.txt`) with a
title and a copyright line. No custom model license text is here: the
Llama fine-tune names its license without shipping it, and the own terms
were written for the purpose. `model.safetensors` is a header with no
tensors.
