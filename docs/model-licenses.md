<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Model licenses</sub>

# Model licenses

> **Status: built (steps 1 to 4 of the [plan](#plan)).**
> `identify_model_license` finds the models on disk and reports the evidence
> of their license: every declared value, every license file, the SPDX and
> OpenMDW texts it identifies, and the 73 custom model license and use policy
> texts of its catalogue. It lists the conditions of each custom text, says
> which apply to a company profile, flags each license for the EU AI Act, and
> writes it all as a CycloneDX bill of materials. See
> [roadmap L1](roadmap.md#l1-model-licenses). The terms quoted here were read
> from the publishers' own pages on 2026-12-04.

`identify_model_license` reads **open-weight AI models stored on disk**: Hugging
Face caches and model folders, GGUF and safetensors files, and the Ollama
store. It works offline and never loads the weights. It says which license
each model declares, which license texts it ships, which version of which
custom model license each text is, what that license requires, and which of
its conditions apply to your company.

Its output is input for a human review, not legal advice. A file cannot show
how many users you have, what you earn, or whether you host the model for
others. The scanner asks you for those facts, quotes the clause, and leaves
the decision to a person.

- [Using it](#using-it)
- [Why the text, not the label](#why-the-text-not-the-label)
- [What a model license can require](#what-a-model-license-can-require)
- [What it reads](#what-it-reads)
- [How a license is identified](#how-a-license-is-identified)
- [The catalogue](#the-catalogue)
- [Conditions and the company profile](#conditions-and-the-company-profile)
- [The EU AI Act flag](#the-eu-ai-act-flag)
- [Output](#output)
- [Safety of the readers](#safety-of-the-readers)
- [Tests](#tests)
- [Language and dependencies](#language-and-dependencies)
- [Limits](#limits)
- [Plan](#plan)

## Using it

```bash
go install github.com/SoleexTech/EU_license_classifier/cmd/identify_model_license@latest
```

```bash
identify_model_license -huggingface -ollama ~/models
identify_model_license -profile company.json -huggingface
identify_model_license -profile company.json -bom models.cdx.json ~/models
```

`-huggingface` adds the Hugging Face cache (`$HF_HUB_CACHE`, `$HF_HOME/hub`,
`$XDG_CACHE_HOME/huggingface/hub` or `~/.cache/huggingface/hub`), and
`-ollama` the Ollama store (`$OLLAMA_MODELS`, `~/.ollama/models` and, on
Linux, `/usr/share/ollama/.ollama/models`). A store that is not there is
skipped with a note on standard error, so `-huggingface -ollama` works on a
machine that has only one of them; with neither and no other path, nothing
is scanned and the exit status is 1. A path may be a cache, one
repository or snapshot in it, an Ollama store, a model folder, a folder of
models, or a GGUF or safetensors file. The output for a test cache with three
models (paths left out):

```text
example-org/llama-finetune @ fedcba987654 (main)
  declared   license: llama3.1 → LicenseRef-scancode-llama-3.1-license-2024 (Llama 3.1 Community License Agreement, a custom license in the catalogue) (README.md)
  files      model-00001-of-00002.safetensors, model-00002-of-00002.safetensors
  base       meta-llama/Llama-3.1-8B-Instruct: LicenseRef-scancode-llama-3.1-license-2024 (its published license file)
  terms      Llama 3.1 Community License Agreement [LicenseRef-scancode-llama-3.1-license-2024], named by license: llama3.1 (README.md); this copy has no text
  condition  user-threshold: If the licensee's products had more than 700 million monthly active users in the month before the Llama 3.1 release, it needs a license from Meta and has no rights until Meta grants one.
  condition  use-policy: Use must follow the Llama 3.1 Acceptable Use Policy, which the license incorporates by reference.
  condition  attribution: Whoever distributes or makes available the model, a derivative, or a product or service that contains them must show "Built with Llama" on a related website, interface or documentation.
  condition  naming: An AI model created, trained or improved with Llama 3.1 or its outputs, and then distributed or made available, must have a name that begins with "Llama".
  condition  governing-law: California law governs the license, and California courts have exclusive jurisdiction.
  AI Act     license condition likely not met
             likely not met: a user threshold (Llama 3.1 Community License Agreement); Guidelines para 83
             needs review: a use policy (Llama 3.1 Community License Agreement); Guidelines para 84 allows proportionate, objective safety-oriented terms
             needs review: a naming duty (Llama 3.1 Community License Agreement); not named in the Guidelines
  review     label-without-text: README.md declares "llama3.1" (README.md), but this copy has no license file; a label does not show the terms
  note       base-model: derived from meta-llama/Llama-3.1-8B-Instruct; its license may also apply
  result     needs review

example-org/tiny-model-GGUF @ 89abcdef0123 (main)
  declared   license: other → other: see license_name, license_link and the license file (README.md)
  declared   license_name: example-community (README.md)
  declared   general.license: mit → MIT, permissive (tiny-model-Q4_K_M.gguf)
  text       LICENSE: MIT, permissive, with changes
  files      tiny-model-Q4_K_M.gguf
  base       example-org/tiny-model: Apache-2.0 (found in this scan)
  AI Act     license condition needs review
             needs review: a license text that is not identified in full; not named in the Guidelines
             needs review: the declared licenses differ from each other (see labels-disagree); Guidelines paras 78 to 82
  review     labels-disagree: the declared licenses differ: "other" (README.md), "mit" (tiny-model-Q4_K_M.gguf)
  review     changed-text: LICENSE is MIT text with changes (best match 1.00) and 28 words the match does not explain, from "Our only change: if the Software is used in a product with more than 1,000": additional terms need review
  note       base-model: derived from example-org/tiny-model; its license may also apply
  result     needs review

example-org/tiny-model @ 0123456789ab (main)
  declared   license: apache-2.0 → Apache-2.0, permissive (README.md)
  text       LICENSE: Apache-2.0, permissive, standard text
  files      model.safetensors
  AI Act     license condition likely met
             likely met: Apache-2.0, a permissive license; Art. 53(2); recital 102; Guidelines paras 78, 80 and 82
  result     identified

3 model(s): 1 identified, 2 need review. The result is input for a human review, not legal advice.
No company profile: conditions are listed, not evaluated (-profile FILE).
The AI Act flag reads the license only:
- The license is one of four conditions of the AI Act's open-source exemption (Art. 53(2) and 54(6)). […]
```

The report ends with the four reminders of the [AI Act flag](#the-eu-ai-act-flag),
shortened here. `-profile FILE` reads the facts about your company
([below](#conditions-and-the-company-profile)) and gives each condition a
result. Two models that ship a custom model license, with the real texts
from the publishers and the example profile of a company in the Netherlands
(paths left out, and the quotes but one; the Qwen text has one changed
number):

```text
llama-3.2-3b
  declared   license: llama3.2 → LicenseRef-scancode-llama-3.2-license-2024 (Llama 3.2 Community License Agreement, a custom license in the catalogue) (README.md)
  text       LICENSE.txt: Llama 3.2 Community License Agreement (2024-09-25, Hugging Face copy) [LicenseRef-scancode-llama-3.2-license-2024], exact copy
  text       USE_POLICY.md [use-policy]: Llama 3.2 Acceptable Use Policy [LicenseRef-Meta-Llama-3.2-AUP], exact copy
  terms      Llama 3.2 Community License Agreement [LicenseRef-scancode-llama-3.2-license-2024], from LICENSE.txt
  condition  user-threshold, does not apply: If the licensee's products had more than 700 million monthly active users in the month before the Llama 3.2 release, it needs a license from Meta and has no rights until Meta grants one.
             why: 50,000 monthly active users, threshold 700,000,000
  condition  use-policy, applies: Use must follow the Llama 3.2 Acceptable Use Policy, which the license incorporates by reference.
  condition  attribution, does not apply: Whoever distributes or makes available the model, a derivative, or a product or service that contains them must show "Built with Llama" on a related website, interface or documentation.
             why: redistributes models or offers access to them: no
  condition  naming, does not apply: An AI model created, trained or improved with Llama 3.2 or its outputs, and then distributed or made available, must have a name that begins with "Llama".
             why: redistributes models or offers access to them: no
  condition  governing-law, applies: California law governs the license, and California courts have exclusive jurisdiction.
  terms      Llama 3.2 Acceptable Use Policy [LicenseRef-Meta-Llama-3.2-AUP], from USE_POLICY.md
  condition  territory, needs review: Meta grants no rights to the multimodal Llama 3.2 models to individuals domiciled in, or companies with their principal place of business in, the EU; end users of a product built on them are not affected.
             why: principal place of business NL is in EU; only for multimodal models or rights: check whether this model is one
             quote: “With respect to any multimodal models included in Llama 3.2, the rights granted under Section 1(a) of the Llama 3.2 Community License Agreement are not being granted to you if you are an individual domiciled in, or a company with a principal place of business in, the European Union”
  AI Act     license condition likely not met
             likely not met: a user threshold (Llama 3.2 Community License Agreement); Guidelines para 83
             needs review: a use policy (Llama 3.2 Community License Agreement); Guidelines para 84 allows proportionate, objective safety-oriented terms
             needs review: a naming duty (Llama 3.2 Community License Agreement); not named in the Guidelines
             likely not met: a territorial exclusion (Llama 3.2 Acceptable Use Policy); Guidelines para 79 (access for "anyone"); a reading
  review     custom-license: LICENSE.txt is the Llama 3.2 Community License Agreement (2024-09-25, Hugging Face copy), an exact copy: a custom model license; its conditions need review
  review     conditions-apply: with the profile, conditions that limit the license: territory needs review (Llama 3.2 Acceptable Use Policy)
  result     needs review

qwen-fork
  declared   license: other → other: see license_name, license_link and the license file (README.md)
  text       LICENSE: similar to Qwen License Agreement [LicenseRef-scancode-qwen-2024], 42 of 43 sentences
  terms      Qwen License Agreement [LicenseRef-scancode-qwen-2024], from LICENSE, a text similar to it
  condition  user-threshold, needs review: A licensee that uses the materials commercially in a product or service with more than 100 million monthly active users must request a license from Alibaba Cloud and has no rights until it is granted.
             why: the clause is not in this copy as published; it may have changed; commercial use: yes; 50,000 monthly active users, threshold 100,000,000
  condition  attribution, does not apply: Anyone who builds, trains, fine-tunes or improves an AI model with the materials or their outputs and then distributes or offers that model must name Qwen ("Built with Qwen" or "Improved using Qwen") in its documentation.
             why: redistributes models or offers access to them: no
  condition  governing-law, applies: Chinese law governs the agreement, and the People's Courts in Hangzhou City have exclusive jurisdiction.
  AI Act     license condition likely not met
             likely not met: a user threshold (Qwen License Agreement); Guidelines para 83
             needs review: a license text that is not identified in full; not named in the Guidelines
  review     similar-text: LICENSE is similar to the Qwen License Agreement (42 of its 43 sentences) but is not a published copy; 1 sentence(s) differ, from "4. Restrictions If you are commercially using the Materials, and your product or service has more than 10 million monthly active users, you shall request a license from us": the changes need review
  review     conditions-apply: with the profile, conditions that limit the license: user-threshold needs review (Qwen License Agreement)
  result     needs review

2 model(s): 0 identified, 2 need review. The result is input for a human review, not legal advice.
```

The Llama 3.2 model is text-only, but a file does not say so; the EU clause
covers multimodal models, so it needs review. In the Qwen text the threshold
sentence is not the published one, so its condition needs review whatever
the profile says.

Each model lists:

- **declared**: each license value of the model card (`license`,
  `license_name`, `license_link`) and of GGUF headers (`general.license`),
  with what the value means: an SPDX license, a Hub label for a license that
  is not on the SPDX list, `other`, or an unknown value.
- **text**: each license, notice or policy file, and what it holds: a
  catalogue entry (an exact copy, the same text in another layout, or a
  template with its slot values), a text similar to an entry, a standard
  text, a standard text with changes (the first words the match does not
  explain are quoted), a notice only, or a text the scanner does not hold.
- **files**: the weight files, with the GGUF and safetensors headers in the
  JSON report. PyTorch files (`.bin`, `.pt`, `.pth`, `.ckpt`, `.pkl`) are
  listed and never opened.
- **base**: each base model whose license is known, from this scan or from
  the catalogue ([lineage](#lineage)).
- **terms** and **condition**: each custom license or policy, where it comes
  from, and its conditions: the type, the result for the profile, a summary,
  why (the facts the result rests on) and the clause quoted from the model's
  own file.
- **AI Act**: the flag for the license condition of the open-source
  exemption, with its reasons ([below](#the-eu-ai-act-flag)).
- **review** and **note**: the findings. A model is **identified** only when
  no finding needs review.

| Finding | Needs review | Meaning |
| --- | --- | --- |
| `no-license` | yes | No license of the model is known: no license value and no license file, or only code licenses, use policies or nested standard texts with unclear scope. When the model card could not be read, the finding says so: the card may declare a license |
| `label-without-text` | yes | A license value, but no license file of the model in this copy |
| `labels-disagree` | yes | The model card and the GGUF headers declare different licenses |
| `label-text-mismatch` | yes | The value names one license, the files hold another; or a `license_name` that model cards use for other texts (`modified-mit` on a MiniMax Model License) |
| `custom-license` | yes | A license file is a custom model license of the catalogue; its conditions are listed and need review |
| `use-policy-as-license` | yes | A file named as the license (`LICENSE`) holds a use policy of the catalogue; the license itself is not in it |
| `more-permissive-than-base` | yes | The base model is under a license that the model does not carry, and that license is a custom license, is not an open-source license, or is a copyleft license while the model's own licenses are all permissive ([lineage](#lineage)) |
| `base-license-unknown` | yes | The base model is in this scan and its license is not fully known: one of its license texts is not identified in full, or its copies in the scan carry different licenses |
| `conditions-apply` | yes | With a profile: a condition that limits the license (commercial use, a threshold, hosting, a territory) applies or needs review |
| `similar-text` | yes | A text holds most of a catalogue entry's sentences but is not a published copy: a changed text, or a version the catalogue does not hold |
| `unidentified-text` | yes | A license or policy file that is neither in the catalogue nor a standard text, or an empty license file (a `NOTICE` file is only a note) |
| `changed-text` | yes | A standard text with changes or additional terms, such as a "modified MIT" license that is not in the catalogue |
| `notice-only` | yes | A license file that holds only a notice, such as the Apache-2.0 notice |
| `file-not-read` | yes | A license, card or weight file could not be read |
| `eu-gate` | yes | The card sets `extra_gated_eu_disallowed`: the Hub refuses access from the EU |
| `text-without-label` | no | License files, but no declared value |
| `license-absent-upstream` | no | huggingface_hub recorded that the repository has no `LICENSE` at this commit |
| `use-policy-not-included` | no | The license incorporates a use policy of the catalogue, and this copy has no file with it |
| `gated` | no | Access on the Hub needs details or consent |
| `pickle-files` | no | PyTorch files are present; they were not opened |
| `base-model` | no | The model names the models it was derived from |
| `inherited-license` | no | The model has no license of its own; its base model's license and conditions are reported, unconfirmed |

`-json FILE` writes the whole report: every value, text (with its SHA-256,
matches and line numbers), file header and finding, the lineage, the
conditions with their quotes and results, the AI Act flag with its reasons,
the profile, the reminders and the catalogue sources. `-bom FILE` writes a
CycloneDX bill of materials ([Output](#output)). `-quiet` prints only the
models that need review. The exit status is 0 when models were found
and none needs review, 3 when at least one needs review, 1 when no model was
found, a path could not be read or the report could not be written to
standard output, and 2 for a usage error or a profile that cannot be read.
A model reached by two of the paths given (a folder and its parent, the same
folder twice) is reported once.

## Why the text, not the label

Labels on model hubs are often missing, wrong or out of date:

- About 70% of the 2.9 million models on Hugging Face declare no license
  ([RedMonk, May 2026](https://redmonk.com/sogrady/2026/05/12/hugging-face-licensing/)).
- Of 4,077 models with a permissive label (MIT, Apache-2.0, BSD-3-Clause) in
  audited supply chains, 95.8% do not ship the license text
  ([arXiv 2602.08816](https://arxiv.org/abs/2602.08816)).
- Of 274,104 parent and child pairs of models, 24% have different
  licenses ([arXiv 2502.04484](https://arxiv.org/abs/2502.04484)).
- Every license category with obligations survives in under 7% of
  dataset-to-application chains; 37.5% of fully labelled chains contain a
  "laundered" step ([arXiv 2607.20300](https://arxiv.org/abs/2607.20300)).

Model licenses also change from one release to the next, inside one family.
Gemma 1 to 3n use the Gemma Terms of Use, Gemma 4 uses Apache-2.0. Qwen3.8 has
three licenses for three models. Grok 2 shipped two texts with different terms
under the same "Last Updated" line. So the scanner identifies the **text** and
reports every label next to it. When a label stands for several texts that
set different terms, it reports them all and picks none.

## What a model license can require

Only one model license is on the SPDX License List: OpenMDW-1.0, since list
3.28.0 ([SPDX data](https://github.com/spdx/license-list-data/blob/v3.29.0/json/licenses.json)).
The rest are custom texts. They share a small set of conditions:

| Condition | Examples |
| --- | --- |
| Not for commercial use | Mistral Research License, EXAONE 1.2-NC, Apple AMLR, CC-BY-NC-4.0 (Cohere Command A) |
| User threshold | Llama 3 to 4: above 700M monthly active users, ask Meta ([Llama 4](https://www.llama.com/llama4/license/)). Tencent: 100M, or 1M for 3D and world models. HyperCLOVA X SEED: 10M |
| Revenue threshold | Stability AI Community: above US$1M annual revenue, "at any time", the license terminates ([Stability](https://stability.ai/community-license-agreement)). Devstral 2: above US$20M monthly revenue, no rights |
| Hosting gate | A separate agreement for "model as a service" businesses: Kimi K3 (US$20M over 12 months), Muse Spark Open (US$20M), Qwen3.8-Max (US$50M), Tencent Hy4 (US$50M), GLM-5.3 (security review above US$10B), Mistral Large 4 and Qwen Community 1.0 (no threshold) |
| Territory | Llama 3.2, 3.3 and 4 grant no rights to multimodal models to companies with their principal place of business in the EU ([Llama 4 policy](https://www.llama.com/llama4/use-policy/)). Tencent's community licenses (2024 to April 2026) and ERNIE 5.5 Flash Base do not apply in the EU, UK and South Korea. MiniMax H3 excludes the EU, UK, Korea and USA |
| Use policy | An acceptable-use policy, incorporated by reference or passed on to every downstream user "as an enforceable provision" (Gemma, Falcon, DeepSeek License 1.0, Tencent) |
| Attribution | "Built with Llama", "Built with Qwen", "Powered by ERNIE"; display the model name in the product above a threshold (Kimi K2, MiniMax M2) |
| Naming | Derived models must start with "Llama", "EXAONE", "K-EXAONE" or "HyperCLOVA X" |
| Use of outputs | No using outputs to train or improve other models (xAI, Stability, Tencent); Llama 2 and 3 only: no improving other large language models |
| Remote restriction or update | The publisher may restrict use "remotely or otherwise" (Gemma, DeepSeek License 1.0) or update the terms (NVIDIA Open Model License, Stability and Falcon policies) |

## What it reads

The scanner finds models in four kinds of place, and never follows a network
reference:

| Place | What it reads |
| --- | --- |
| Hugging Face cache (`$HF_HUB_CACHE`, `$HF_HOME/hub`, `~/.cache/huggingface/hub`) | Each `models--<org>--<name>/snapshots/<commit>/` folder: the model card, license files and model files. `refs/` gives the commit; `.no_exist/<commit>/LICENSE` records that the publisher has no LICENSE file |
| A model folder | Weight files in separate directories are independent by default. Only named pipeline components or recognized exports can share the parent license. A child with its own README or terms stays independent. A Hugging Face snapshot remains a single inventory unit. |
| GGUF files | The header: `general.license`, `general.license.name`, `general.license.link`, `general.name`, `general.source.*` and `general.base_model.*` ([GGUF spec](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md)) |
| Ollama store (`$OLLAMA_MODELS` or the default per system) | Manifests, each license layer (`application/vnd.ollama.image.license`, plain text) and the model layer's GGUF header ([layer types](https://github.com/ollama/ollama/blob/main/manifest/layer.go)) |

A path may be written in any way: `.` inside a snapshot, a repository or its
`snapshots` folder is read like the same folder written in full. A dataset
or a Space of a Hugging Face cache is not a model: it is skipped, and it is
an error when it is the path that was asked for.

A software README and license alone do not identify a model. A weight
extension identifies a candidate in its own directory. For example, a
`cache.bin` next to an application license cannot transfer that license
to `models/local/model.safetensors`. A plain folder with weights can still have terms
in `licenses/LICENSE`, even without a README. The scanner records these
documents with the nearest model. A child model keeps its own weights
and terms.

Without a `model_index.json`, a model can include exports in three direct
child folders. The parent card must declare a license or base model, and
the parent must contain a `.safetensors`, `.gguf`, `.onnx` or
`pytorch_model.bin` file. In `onnx/` all detected weights must be
`.onnx` files, and in `gguf/` they must be `.gguf` files. In `openvino/`
only `openvino_model.bin` and `openvino_model_qint8_quantized.bin`
qualify. A license that the header of a
grouped GGUF file declares is still compared with the card. A child with
its own README or terms stays independent, as do deeper folders such as
`onnx/other/`. If an index exists, only its named components can join
the parent, even when the index is empty or unreadable.

An ONNX-only download can have a declared card and no weights at the
root. With no pipeline index, the card can cover a direct `onnx/` folder
containing only ONNX weights. A child README or terms still prevent
grouping. The same layout in a Hugging Face snapshot keeps its existing
snapshot identity.

For Sentence Transformers, a declared card and a root `modules.json`
can identify a direct child such as `2_Dense/` or `0_StaticEmbedding/`.
The entry must name that folder in `path`. The scanner checks the exact
class against supported [Sentence Transformers exports](https://github.com/huggingface/sentence-transformers/blob/v5.1.2/sentence_transformers/models/__init__.py),
including `sentence_transformers.models.Dense` and
`sentence_transformers.models.StaticEmbedding`. Unknown classes cannot
establish ownership. A pipeline index takes precedence.
The scanner never imports the module.

A Core ML `.mlpackage` with `Data/com.apple.CoreML/model.mlmodel`
groups that file and its adjacent `weights/weight.bin` under the package.
A compiled Core ML model, a `.mlmodelc` folder with `coremldata.bin`,
groups its `analytics/coremldata.bin` and `weights/weight.bin` in the
same way. Each still needs license evidence. Unrecognized layouts and
other weight names do not gain coverage from this rule. If
`weights/other.bin` appears beside `weights/weight.bin`, only the
recognized file stays with the bundle. A child README or terms still
take precedence.

A nested standard license such as `tools/helper/LICENSE` can belong to
a software dependency. The report keeps the match and path. When it is
the only evidence, the weights still need review. An explicit filename
such as `terms/LICENSE-MODEL` or `terms/WEIGHTS-LICENSE.txt` indicates
model scope. A model card that declares the same license still needs
its own supporting text.

The filename rule is conservative. For a standard text, the entire
stem must pair `license` or `licence` with `model`, `models`, `weight`
or `weights`, in either order. `COPYING` can also come first.
Use one space, hyphen, underscore or period between the words.
Matching ignores case and allows a single `.txt`, `.md`, `.markdown`
or `.rst` suffix. The data extension `.model` remains excluded.

A generic `LICENSE` beside the weights still counts. A name with extra
words such as `LICENSE-model-server`, `LICENSE-NOT-FOR-WEIGHTS` or
`CODESTRAL_MODEL_LICENSE` cannot establish model scope on its own,
even beside the weights. These files stay in the evidence. A filename
that identifies code or software takes precedence over a model hint.
This check cannot establish what the author intended. A license layer named by an Ollama manifest has explicit scope.
Custom and unidentified terms retain their existing review checks.

For a pipeline, `model_index.json` must be a JSON object with a nonempty
`_class_name`. The folder must also hold a card that declares a license or
base model, or a license, notice or policy text: an index alone does not
make a model. Only direct component folders named by a pair of nonempty library and
class strings can share the pipeline license. For example,
`{"_class_name":"ExamplePipeline","unet":["diffusers","UNet2DModel"]}`
can group weights in `unet/`. Weights in `unet/other/` stay independent.
A component with its own README or terms also stays independent. The
scanner never treats index keys as paths or loads the named libraries.
Empty, malformed, unreadable or oversized indexes (over 1 MiB) leave
child weights independent.

Both commands retain a `file-not-read` finding when a card is malformed
or exceeds 1 MiB and the folder contains weights, terms or an index.

In each model it collects every piece of evidence:

- **The model card**: the front matter of the `README.md` at the top of the
  model folder: `license`, `license_name`, `license_link`, `base_model`,
  `base_model_relation` and the `extra_gated_*` fields
  ([model card spec](https://github.com/huggingface/hub-docs/blob/main/modelcard.md)).
  The block is found as the Hub's own library finds it: blank lines may
  come before the first `---`, and only a line `---` ends it. A value given
  as a YAML alias is not read.
- **License files**, by name, in the model folder and four folders down: a
  name that holds `license` or `licence` (`LICENSE`, `LICENSE-MODEL`,
  `MODEL_LICENSE.txt`), starts with `copying` or `notice`, or names a use
  policy (`USE_POLICY`, `acceptable_use`, `prohibited_use`), in upper or
  lower case. Each is assigned by its name and what it says it covers:
  DeepSeek-V3 holds MIT for its code and the DeepSeek License for its
  weights. Files that are code or data by their extension are left out
  (`.py`, `.json`, `.yaml`, images, archives and the like). A document the
  scanner cannot read (`.pdf`, `.html`, `.htm`, `.docx`, `.doc`, `.odt`,
  `.rtf`) is listed as not read, which needs review: some publishers ship
  the license only as `LICENSE.pdf`.
- **safetensors headers**: the 8-byte length and the JSON header. The
  entries are counted; the `__metadata__` map has no license key, but its
  first 256 entries are recorded
  ([format](https://github.com/huggingface/safetensors/blob/main/README.md)).
- **PyTorch checkpoints** (`.bin`, `.pt`, `.pth`, `.ckpt`, `.pkl`,
  `.pickle`): reported as present, never opened. Unpickling runs code.
- **Other weight files** (`.onnx`, `.h5`, `.msgpack`, `.tflite`, `.mlmodel`,
  `.npz`, `.keras`, `.pb`, `.nemo`, `.llamafile`): listed only.

At most 64 texts and 1,024 weight files are read for one model, the files
named `LICENSE*`, `LICENCE*` and `COPYING*` of each folder first. When a
model has more, a `file-not-read` finding says how many were left out.

Hub labels are not SPDX identifiers. `apache-2.0` maps to `Apache-2.0`, but
`llama3.1`, `gemma` and `other` map to nothing. llama.cpp copies the Hub value
into `general.license` unchanged, so GGUF files carry the same values. The
catalogue maps each of the Hub's 83 labels to a license where there is one,
and the report shows the raw value. A value that is not a Hub label is read
as an SPDX expression.

## How a license is identified

Every text (a license file, a policy file, an Ollama license layer) goes
through the same steps, in order. Steps 1 to 3 end the search when they
answer. So does step 4, but only with "standard text": any other result of
step 4 goes on to step 5.

1. **Exact copy.** The SHA-256 of the bytes is the SHA-256 of a published
   copy in the catalogue.
2. **Same text, other layout.** The SHA-256 of the text's *words* is in the
   catalogue. A word is a run of letters, decimal digits and combining
   marks, in lower case. Each Chinese or Japanese character is a word on
   its own. So is each sign that can change what a clause says: a currency
   sign, a mathematical sign, another symbol, a number that is not a decimal
   digit (`$`, `€`, `<`, `+`, `©`, `½`, a circled letter); a run of one sign
   counts once. Punctuation, quotes, line ends and blank space are dropped,
   so CRLF line ends, wrapping, a missing final newline, curly quotes and
   most Markdown do not change the words. "$50 million", "€50 million" and
   "<50 million" are three different texts. The percent sign is punctuation
   in Unicode and is dropped: "5%" and "5" are the same word.
3. **Template.** The text has the fixed words of a catalogue entry, in
   order, and only the entry's *slots* differ. A slot is a part of the text
   that changes per model by design: the model name, the year, the date, the
   list of download links. Each slot holds up to 8 words, or up to 64 where
   the source says so (a list of links). The report gives the slot values
   from the scanned file, for example `model "K2.9"`.
4. **Standard text.** The classifier names the texts the file resembles
   (an SPDX license or OpenMDW) and the lines they are on. It does not
   decide: its confidence allows changed words (0.99 is one word of MIT, 15
   of Apache-2.0). The scanner then compares the words of the file with the
   words of each named text, one by one. The result is "standard text" only
   when at least one full license text is there and every difference is one
   of these:
   - a placeholder in brackets filled in with a year or a name (`[yyyy]
     [name of copyright owner]`, `<year> <copyright holders>`, `the
     <organization>`), of at most ten words;
   - a copyright line, or "All rights reserved", added or left out;
   - a title made of the words of the license's name or identifier ("MIT
     License", "BSD 3-Clause License"), of at most ten words;
   - the numbers of list items ("1.", "a)") and ruled lines ("=====").

   Any other difference gives "MIT text with changes": a word of the license
   changed or left out, or words in the file that no named text explains,
   on a line of their own or inside a line of the license. The report
   counts those words, quotes the first lines that hold them, and marks the
   text **needs review**. This catches a "modified MIT" or a license
   derived from Apache-2.0 that is not in the catalogue. A file that holds
   only a short notice or the title of a license, without its text, is
   "notice only", which also needs review.
5. **Near copy.** Unless step 4 gave "standard text", the text's sentences
   are compared with the catalogue's. If it holds at least half of an
   entry's own sentences (those in no SPDX text), the report says "similar
   to X, 42 of 43 sentences" and quotes the first sentences that no similar
   entry holds, from the scanned file. This replaces the result of step 4,
   and is always **needs review**: a changed copy, or a version the
   catalogue does not hold.
6. **Unknown.** Nothing matches: **needs review**, never "allowed".

Steps 1 to 3 run before step 4, because a custom text built on Apache-2.0 or
MIT would otherwise be reported as the standard license. MiniMax M2's "MIT
License" with a display duty and Tencent's Hy License 1.0, which copies most
of Apache-2.0 and says "This License is not the Apache License, Version
2.0", are catalogue entries.

A sentence ends at `.`, `!`, `?`, `;` or `:` followed by a space, at a
Chinese or Japanese stop, or at a blank line; a piece shorter than four
words ("1.", "(a)", a heading) joins the next sentence. The rules work for
any script: the classifier splits words on spaces, which suits English, but
the glm-4 and GLM-5.3 files hold Chinese and English in one file. The
words are not put in Unicode normal form (NFC): every published copy in the
catalogue is already in NFC, and a copy with decomposed accents would be
only similar. Markdown that is made of signs changes the words too: a copy
with `>` quote marks or a `|` table is similar to its entry, not the same
text.

### Which texts the binary holds

The binary holds in full only texts that may be copied: SPDX-listed texts,
OpenMDW-1.0 among them, and OpenMDW-1.1 (as `LicenseRef-OpenMDW-1.1`, since
it is not on the SPDX list yet), whose publisher says the text "is made
available for use, modification and redistribution without restriction"
([OpenMDW](https://github.com/OpenMDW/OpenMDW)). Both are in `corpus/` with
their source in `corpus/provenance.json`.

The custom model licenses (Llama, Gemma, Qwen, Tencent, Kimi, MiniMax,
NVIDIA's own licenses, Mistral and the rest) require that their text travel
with the model. None of them grants a right to copy the text on its own. For
these, the catalogue holds a fingerprint (`"embed": "fingerprint"`, with its
basis), never the text:

- the SHA-256 of each published copy and of its words,
- for a template, the SHA-256 of each fixed part and the name and length of
  each slot,
- a 64-bit hash of each sentence, split into the entry's own sentences and
  those it shares with an SPDX text,
- the URL of each published copy, at a fixed commit where the host has one.

The cost: a copy that differs in more than its slots is only "similar"
(step 5), never identified. The full text is always in the user's own model
folder, and the report quotes each clause from there. For each condition the
catalogue holds only an anchor of 3 to 12 words, to find the clause, and a
summary in our own words.

### Lineage

A fine-tune, a merge or a quantised file often has no license of its own. The
scanner reads `base_model` from the card and `general.base_model.*` from GGUF
files, and looks for the base model's license:

- in the same scan, when a Hugging Face model (`org/name`) or a model folder
  (the name of the folder) has the declared name. Upper and lower case do
  not matter;
- up the chain, when that model has no license of its own: its own base
  models are asked in the same way, and the report names them;
- else in the catalogue, when it holds the published license file of the base
  model's Hugging Face repository (`meta-llama/Llama-3.1-8B-Instruct`, for
  example). When the repository has published several licenses, the report
  says "one of" and picks none.

The license of a base model found in the scan is sometimes not fully known.
One of its license texts is not identified in full, or the scan holds
several copies of it (two snapshots of one repository, two folders of one
name) under different licenses, and the scanner cannot tell which copy the
model was made from. The report then gives every license it found ("one of"
for copies that differ), and the finding `base-license-unknown` asks for
review.

A model inherits only when it has no license at all: no identified text, no
declared license, and no text that is not identified. The report then gives
the base model's license and conditions as **inherited, unconfirmed**. A
text of its own that is not identified stops the inheritance: the scanner
does not know what it says.

A model with a license of its own may still be bound by its base model's
license. The finding `more-permissive-than-base` asks for review when the
base model is under a license that the model does not carry, and that
license is:

- a custom license of the catalogue (MIT or MPL-2.0 on a Llama fine-tune);
- or not an open-source license (CC-BY-NC-4.0);
- or a copyleft license, while the model's own licenses are all permissive
  (MIT on a GPL-3.0 base).

A weak-copyleft license on a strong-copyleft base is not flagged: both are
open-source licenses, and the scanner cannot tell their duties apart.

## The catalogue

`modellicense/catalog.json` is generated by `scripts/modellicense` from a
hand-written `sources.json`, as the catalogues in `cryptography/catalog` are:

```bash
go -C scripts/modellicense run .          # rewrite the catalogue
go -C scripts/modellicense run . -check   # compare instead (CI runs this)
```

It holds two things:

- **The Hub's list of license labels**, from the Hub documentation at a
  pinned commit, each mapped to its SPDX identifier where it has one. A label
  is mapped by hand only in `sources.json`, with the reason. Nine labels
  (`llama2` to `llama4`, `gemma`, `grok2-community`, `apple-amlr`) map to a
  catalogue entry, with the basis `catalogue`.
- **The entries**: one per version of a custom model license or use policy.

| Field | Example |
| --- | --- |
| `key` | `meta-llama-4`, unique |
| `license` | `LicenseRef-scancode-llama-4-cla-2025`, the identifier reported |
| `title`, `version` | "Llama 4 Community License Agreement", "2025-04-05" |
| `publisher`, `role` | Meta, `license` or `use-policy` |
| `hub_labels` | `llama4`: the Hub labels that name this license |
| `license_names` | `kimi-k3`: the `license_name` values model cards use for this text, when they are not Hub labels |
| `models` | the families it was published with, for the report only |
| `companions` | the use policies it incorporates, each an entry of its own |
| `embed`, `basis` | `fingerprint`, and why the text is not held |
| `copies` | each published copy: its URL at a fixed commit, SHA-256, SHA-256 of its words, and slot values for a template |
| `template` | the fixed parts (number of words and SHA-256) and the slots (name and longest value) |
| `sentences`, `shared_sentences` | the sentence hashes: those in no SPDX text, and those that are (a "modified MIT" shares most of MIT's) |
| `scancode` | the ScanCode LicenseDB text compared, its category and the share of words both ways |
| `conditions` | the conditions the text sets; see [below](#conditions-and-the-company-profile) |

**Identifiers.** Where ScanCode's LicenseDB has a key for the same terms, the
entry uses `LicenseRef-scancode-<key>`, so results line up with ScanCode-based
tools. The generator downloads ScanCode's text at a pinned commit and
accepts the key only when each text shares at least 95% of the other's runs
of five words; list numbers are ignored. ScanCode's names are not always the
texts' own: its `llama-4-license-2025` is the Llama 4 Acceptable Use Policy,
and the license is `llama-4-cla-2025`. Otherwise, and for versions that
ScanCode does not hold (Tencent Hunyuan 3D 2.0 as revised, Gemma Terms of
Use of 2026-04-01, NVIDIA Open Model License of 2025-10-24), the entry uses
`LicenseRef-<Publisher>-<Name>`. Versions of one license share their
identifier; each version is its own entry, keyed on the text's hash, never
on its date line: Grok 2's two texts share one date line, and Llama 4's
user clause measures on a "version release date" the text never defines.

**The generator** downloads each copy (with TLS checks, no workarounds),
checks its SHA-256 against `sources.json`, and builds each entry. It stops
when:

- the copies of one entry have different words outside their slots, or a
  slot value is not in its copy;
- a ScanCode key shares less than 95% of the text, either way;
- an entry names a Hub label that already maps to another license;
- a copy is not identified as its own entry, as an exact copy;
- a near copy of an entry is identified as the entry, or as anything that
  does not need review. For each entry it changes one word, leaves out one
  sentence and adds one sentence, in memory only: 216 near copies, all
  "needs review";
- an entry is not in `conditions.json`, a condition is not valid, or its
  anchor is not found exactly once, within one sentence, in every published
  copy.

**Checks.** In every CI run, `go -C scripts/modellicense run . -check`
downloads every source again and compares the result with `catalog.json`,
and a Go test checks the catalogue's structure: unique keys and hashes,
`LicenseRef-` identifiers, a pinned copy with a SHA-256 for every entry, Hub
labels that map to a license entry, the ScanCode shares, and a valid list of
conditions for every license. The weekly
drift job runs the same check. All copies but four are pinned to a commit on
GitHub or Hugging Face; Google (`gemma.ai`) and Mistral (`mistral.ai`) serve
their texts at a URL without a version. A changed hash fails the job; the
maintainer then adds the new version as a new entry. Old versions stay,
because a cached snapshot holds the text of its commit.

**First entries.** 73 texts (65 licenses and 8 use policies) from 110
published copies, 11 of them templates:

| Publisher | Texts |
| --- | --- |
| Meta | Llama 2, 3, 3.1, 3.2, 3.3 and 4 licenses (GitHub and Hugging Face copies where they differ) and their acceptable use policies; Muse Model License (Muse Spark Open); Muse Glimmer Usage Policy |
| Google | Gemma Terms of Use (2026-04-01); Gemma Prohibited Use Policy (2024-02-21) |
| NVIDIA | Open Model License (2025-10-24, in two layouts) |
| Stability AI | Community License of 2024-07-05 (two texts: sections numbered 1 to 5, and I to V) |
| xAI | Grok 2 Community License, both texts of 2025-08-23; xAI Community License (2025-11-04) |
| Mistral AI | Research License 0.1; Non-Production License 0.1; Modified MIT (template); Ecosystem Open-Weight License |
| Alibaba Cloud | Tongyi Qianwen License and Research License (2023); Qwen License and Qwen Research License (2024); Qwen3.8-Max License; Qwen Community License 1.0 |
| DeepSeek | DeepSeek License 1.0 |
| Tencent | Hunyuan Community License (five texts, two of them templates); Hunyuan Image 3.0; Hunyuan 3D 2.0, 2.1 and Omni; HY Community License (Hy3 preview, HY-MT1.5, HY-Motion 1.0, HY-World 2.0); Hy License 1.0 |
| Moonshot AI | Modified MIT (template: Kimi K2 to K2.7); Kimi K3 License (template) |
| MiniMax | MIT with a display term (M2, and a template); Model License (2025-01-15 and M2.5); Non-Commercial License (M2.7, two texts); Community License (template); H3 and H3-Image Community Licenses |
| Z.ai | glm-4 license; GLM-5.3 License (two texts) |
| LG, NAVER, Baidu, Apple | EXAONE 1.1-NC and 1.2-NC; K-EXAONE; HyperCLOVA X SEED (2025 and a per-model template); ERNIE 5.5 Flash Base 1.0; Apple AMLR (template) |

Not in the catalogue yet:

- TII's Falcon licenses: the Falcon3 and Falcon-H1 repositories hold no
  license file; the texts are on a web page.
- NVIDIA's Nemotron Open Model License and Open Model Agreement, and
  Stability AI's Acceptable Use Policy: published as web pages or PDF only.
- The Llama 3.2 and 4 use policies as Hugging Face copies, and the Muse Spark
  usage policy: behind a Hugging Face log-in.
- Earlier revisions of these texts, such as the NVIDIA Open Model License of
  2024-06-14: a scan reports them as similar to the current one when most of
  their sentences are the same.

## Conditions and the company profile

Each entry of the catalogue lists its **conditions**: the terms that limit
who may use the model, or for what, and the duties that come with it. They
are read by hand from the published text and written in
`scripts/modellicense/conditions.json`: 325 conditions for the 73 texts.

| Type | What it records |
| --- | --- |
| `commercial-use` | Only non-commercial use, research or evaluation (`use`) |
| `user-threshold` | A number of monthly active users (`users`), above which another license is needed or no rights are granted |
| `revenue-threshold` | An amount (`revenue`), its `currency` and its `window` (`year` or `month`) |
| `hosting-gate` | A separate agreement to offer the model to others as a service, with a threshold if any, and the exemptions (internal use, built-in product features) |
| `territory` | The `regions` (`EU`, `UK` or country codes), the `test` (`place-of-business` or `place-of-use`) and the `scope` (`all`, `multimodal`) |
| `use-policy` | The policy (an entry, or the license's own list) and whether it must be passed on |
| `output-use` | Limits on using outputs, such as training other models |
| `distribution` | Duties or limits for passing the model on, or for offering it to others |
| `attribution` | A notice or display duty (`notice`), with a threshold if any |
| `naming` | The name prefix of derived models (`prefix`) |
| `remote-restriction`, `update` | The publisher may restrict use remotely, or change the terms |
| `governing-law` | The law, and the courts or arbitration |

Each condition also has:

- `when`: the activity it concerns: `always`, `commercial-use`,
  `redistribution`, `third-party-access`, `redistribution-or-access` or
  `training-on-outputs`;
- `summary`: what it requires, in our own words;
- `anchor`: 3 to 12 words of the sentence that sets it. The generator checks
  that the anchor is found exactly once, within one sentence, in every
  published copy.

The catalogue holds the anchors and summaries, never the clauses. The scanner
finds the anchor in the model's own file and quotes the whole sentence from
there. In a text that is only similar to an entry, a condition needs review
when its sentence is not the published one, or when its anchor is not found.
The JSON report marks such a condition with `clause`: `changed` or
`missing`.

A text that contradicts itself gets both conditions. xAI's license bans some
uses of outputs and says it imposes no restrictions on outputs. The scanner
shows both and does not choose.

**Where the conditions come from**, in this order:

1. a license or policy file of the model;
2. a use policy that the license incorporates, when this copy has no file
   with it;
3. a declared value (`license: llama4`, `general.license: llama3.1`, or a
   `license_name` such as `kimi-k3`), only when no file of the model says
   what its license is: a label never wins over a text. A use-policy file
   alone does not say it, so the label is still read. A license file that is
   not identified is not replaced by the label either: the file may say
   something else;
4. the base model, when the model has no license at all
   ([lineage](#lineage)). An inherited condition keeps what the base model's
   own copy shows: a clause that is changed or missing there needs review
   here too.

A declared value may stand for several texts of the catalogue. When they all
set the same terms (the GitHub and Hugging Face copies of a Llama license),
the value gives those conditions. When they do not, no file says which text
applies: the value gives no conditions, the report says how many texts it
names, and the AI Act flag needs review. `modified-mit` names three texts
(Moonshot AI's and two of MiniMax's), and `grok2-community` names two.

**The company profile** is an optional JSON file with the facts a file cannot
show. Any field can be left out or set to `"unknown"`. An empty
`places_of_use` list is unknown too; a list with places in it is taken as
complete. A field name the profile does not have is an error, and so is
anything after the JSON object:

```json
{
  "principal_place_of_business": "NL",
  "places_of_use": ["EU"],
  "monthly_active_users": 50000,
  "annual_revenue_usd": 3000000,
  "offers_model_access_to_third_parties": false,
  "uses_outputs_to_train_models": false,
  "redistributes_models": false,
  "commercial_use": true
}
```

Numbers count the company and its affiliates, as most licenses do. The
scanner compares them with the threshold as they are. Whose users or revenue
a clause counts (the company, its group, one product) is in the summary, and
is for the reviewer. Country codes are ISO 3166 codes (`GB` and `UK` are the
same, and so are `GR` and `EL`); `EU` covers the 27 member states. Each
condition then gets one of three results:

- **applies**: the profile has the activity, a figure is above the threshold
  (users or revenue: either is enough), and the company is in the region;
- **does not apply**: the profile shows that one of these is not the case;
- **needs review**: a fact is unknown, or the clause depends on more than
  the profile holds:
  - a figure at exactly the threshold: one clause says "more than", another
    "or more", and the catalogue records only the figure;
  - a monthly revenue threshold when the annual revenue is not below it;
  - a threshold in another currency;
  - a territory clause that covers only some models;
  - a place given as `EU` against a clause that names one member state;
  - a license for research or evaluation only, when `commercial_use` is
    false: a company's own use may still be outside it;
  - a clause that this copy, or the base model's copy, does not hold as
    published.

There is no "compliant" result. Without a profile, the report lists the
conditions without results. With one, a model gets the `conditions-apply`
finding when a condition that limits the license (commercial use, a
threshold, hosting, a territory) applies or needs review. For an inherited
condition the finding says "inherited, unconfirmed".

Most hosting gates turn on one question: does the company give third parties
access to the model? The profile asks it directly.

## The EU AI Act flag

General-purpose AI models released under a free and open-source license are
exempt from some AI Act duties (Art. 53(2) and 54(6)). The license is one of
four conditions. The scanner can only read the license, so it prints one flag
for it, with the reasons, and the reminders below. The flags are readings of
the Commission's Guidelines C(2025) 5045 for review, not legal conclusions;
the Guidelines are not binding either (para 9)
([Guidelines PDF](https://ai-act-service-desk.ec.europa.eu/sites/default/files/2025-07/guidelines_on_the_scope_of_the_obligations_for_generalpurpose_ai_models_established_by_regulation_1cx2atxgq79us4n3x8jfgyy1qlm_118340-3.pdf)).

| License feature | Flag | Basis |
| --- | --- | --- |
| Apache-2.0, MIT, BSD or OpenMDW on the weights; any permissive, public-domain or copyleft SPDX license | likely met | Art. 53(2); recital 102; paras 78, 80, 82 |
| Non-commercial, research-only, evaluation-only; user threshold | likely not met | Para 83 |
| Revenue threshold, hosting gate | likely not met | Paras 83 ("separate commercial licences for specific use cases") and 86; applying them to these gates is a reading |
| Territorial exclusion | likely not met | Para 79 (access for "anyone", no discrimination "on the basis of their country of origin"); a reading |
| Use policy | needs review | Para 84 allows proportionate, objective "safety-oriented terms" |
| Limits on outputs or on distribution; naming duty; display duty above a threshold; remote restriction or update | needs review | Not named in the Guidelines; para 83 where distribution is banned |
| A custom license with no feature that reads "likely not met"; a declared value that names several texts with different terms | needs review | Paras 78 to 82: check access, use, modification and distribution |
| A standard license of another type (source-available, free with restrictions, proprietary, unknown) | needs review | Paras 78 to 82 |
| A base model under other terms, or whose license is not fully known; a label and a text, or two labels, that name different licenses; a license file that holds a use policy | needs review | Paras 78 to 82; the reason names the finding |
| A license or policy text that is not identified in full | needs review | Not named in the Guidelines |
| No license | needs review | Art. 53(2) |
| Plain attribution; governing law | no effect | Recital 102 for attribution; a choice of law limits no use, a reading |

Any "likely not met" wins, then "needs review"; the flag is "likely met"
only when every reason says so. What the scanner does not know never gives
"likely met": an MIT text next to a label that names another license needs
review. Inherited conditions count. Each reason that comes from the base
model ends with "inherited from the base model, unconfirmed". A fee, dual
licensing, paid-only hosting or personal data beyond model security also
point to monetisation (recital 103; paras 85 to 87); a license file rarely
shows them, so the reminders ask the reviewer to check.

Every report repeats:

- The license is one of four conditions. A reviewer must also check that the
  weights, the architecture and the usage information are public, that the
  model is not monetised, and that it is not a systemic-risk model.
- The copyright policy and the summary of training content apply in every
  case ([template FAQ](https://digital-strategy.ec.europa.eu/en/faqs/template-general-purpose-ai-model-providers-summarise-their-training-content)).
- Someone who fine-tunes a model becomes its provider only after a
  significant change. The Guidelines' indicator is more than a third of the
  original training compute (paras 62 to 64), and the duties then cover only
  the change (para 68).
- The flags are readings of the Guidelines for a human review, not legal
  conclusions.

## Output

Text by default, JSON with `-json FILE` ([examples](#using-it)), and
CycloneDX with `-bom FILE`: version 1.7, or 1.6 with `-bom_spec 1.6` for
tools that do not read 1.7 yet. Each model is one `machine-learning-model`
component:

| Field | What it holds |
| --- | --- |
| `name`, `version` | The model's name and, in a Hugging Face cache, the commit of the snapshot |
| `purl` | `pkg:huggingface/org/name@commit` for a model of a Hugging Face cache whose name has an organisation ([purl type](https://github.com/package-url/purl-spec/blob/main/types/huggingface-definition.json)) |
| `licenses` | The concluded license, then the declared ones ([below](#licenses-in-the-bom)) |
| `pedigree.ancestors` | The base models, each with its licenses when this scan or the catalogue knows them ([below](#licenses-in-the-bom)) |
| `evidence.occurrences` | The files read: the model card, the license, notice and policy texts, the weight files, by their path in the model folder |
| `properties` | What CycloneDX has no field for, named `soleex:model-license:*` |

The fine-tune of the [first example](#using-it), with the
[example profile](#conditions-and-the-company-profile) (shortened):

```json
{
  "type": "machine-learning-model",
  "bom-ref": "model/example-org-llama-finetune@5c1895e2",
  "name": "example-org/llama-finetune",
  "version": "fedcba9876543210fedcba9876543210fedcba98",
  "licenses": [
    { "expression": "LicenseRef-scancode-llama-3.1-license-2024", "acknowledgement": "declared" }
  ],
  "purl": "pkg:huggingface/example-org/llama-finetune@fedcba9876543210fedcba9876543210fedcba98",
  "pedigree": {
    "ancestors": [
      {
        "type": "machine-learning-model",
        "name": "meta-llama/Llama-3.1-8B-Instruct",
        "licenses": [{ "expression": "LicenseRef-scancode-llama-3.1-license-2024" }],
        "properties": [{ "name": "soleex:model-license:license-source", "value": "catalogue" }]
      }
    ]
  },
  "evidence": {
    "occurrences": [
      { "location": "README.md", "additionalContext": "model card" },
      { "location": "model-00001-of-00002.safetensors", "additionalContext": "weights, safetensors" }
    ]
  },
  "properties": [
    { "name": "soleex:model-license:condition", "value": "user-threshold (does-not-apply): If the licensee's products had more than 700 million monthly active users [...] Why: 50,000 monthly active users, threshold 700,000,000" },
    { "name": "soleex:model-license:ai-act", "value": "likely-not-met" },
    { "name": "soleex:model-license:finding", "value": "label-without-text (needs review): README.md declares \"llama3.1\" (README.md), but this copy has no license file; a label does not show the terms" },
    { "name": "soleex:model-license:needs-review", "value": "true" }
  ]
}
```

### Licenses in the BOM

A license with `acknowledgement: declared` is a value of the model card or
of a GGUF header. A license with `acknowledgement: concluded` is the license
of the model's own license texts, and is given only when every one of them
was identified in full: a published text of the catalogue, or a standard
SPDX or OpenMDW text. A standard license in a file for the code only
(`LICENSE-CODE`), a standard license with unclear model scope,
and use policies are left out of the conclusion. Their files remain in
the evidence. A similar or changed text, a
notice or an unidentified text leaves nothing concluded, also when it is a
use policy or a file for the code: the scanner does not know what it says.
Several texts are joined with `AND`. "Concluded" means identified by the
scanner, for a review; it is not a legal conclusion. It stays when a label
names another license: the label is listed as declared, and a finding
reports the difference.

Licenses are written as SPDX expressions. A license that is not on the SPDX
list has its `LicenseRef-` name, such as
`LicenseRef-scancode-llama-3.1-license-2024`, because `license.id` must be an
SPDX identifier
([schema](https://github.com/CycloneDX/specification/blob/1.7/schema/bom-1.7.schema.json)).
A declared expression such as `Apache-2.0 OR MIT` is kept whole. A declared
name with no identifier, such as a `license_name` the catalogue does not
know, is a named license. When one of several licenses that all apply is not
an SPDX expression, each of them is written as a named license: an
expression must not hold a word that is not an identifier. The labels
`other` and `unknown` and license links name no license and are left out.

A base model lists its licenses in the same way, without an acknowledgement.
Sometimes the scanner knows several licenses and not which one the base
model carried: the catalogue holds several licenses that its repository has
published, or its copies in the scan are under different licenses. CycloneDX
can say "one of" only with `OR`, which reads as a choice the licensee may
make. So such a base model has no `licenses`, and its `license-source`
property names the alternatives.

A 1.6 license choice holds one expression or a list of named licenses, not
both. A 1.6 BOM therefore lists the concluded license; or else the declared
one when there is only one; or else the declared values when all of them
are names. Every declared value is in the properties in both versions.

### Properties

| Property | On | Value |
| --- | --- | --- |
| `notice` | the BOM | "The result is input for a human review, not legal advice." |
| `catalog:<id>` | the BOM | A source of the catalogue, with its URL and SHA-256 |
| `profile:<field>` | the BOM | Each fact of the company profile |
| `ai-act-reminder` | the BOM | The four reminders of the [AI Act flag](#the-eu-ai-act-flag) |
| `error` | the BOM | A path that could not be read, and why |
| `store`, `path`, `ref` | a model | Where the model was found, and its Hugging Face refs (`main`, a tag) |
| `declared` | a model | Each declared value and what it names, as in the text report |
| `text` | a model | Each license, notice or policy file, what it was identified as, and its SHA-256 |
| `condition` | a model | Each condition: type, result, summary, the license, where it comes from, and why |
| `ai-act`, `ai-act-reason` | a model | The AI Act flag and its reasons |
| `finding` | a model | Each finding, marked "needs review" when it needs one |
| `needs-review` | a model | `true` or `false` |
| `license-source` | a base model | `scan` or `catalogue`, as in [lineage](#lineage). Then, where it applies: the alternatives (`catalogue: one of A, B`), the models up the chain, and what is not known of the license |

Each name starts with `soleex:model-license:`. The clauses quoted from the
model's own files are in the JSON report, not in the BOM. Paths are shown as
in the text report: relative to the current folder, or with the home folder
as `~`. The path that an error starts with is shown in the same way.

The BOM is written with hand-made structs, like the
[cryptography BOM](cryptography.md). CI writes the 1.6 and 1.7 BOMs of the
example models in `modellicense/testdata` and validates them against the
official CycloneDX schemas. To check a BOM yourself:

```bash
pip install -r scripts/cyclonedx/requirements.txt
python3 scripts/cyclonedx/validate_bom.py models.cdx.json
```

## Safety of the readers

Model files, manifests and folder layouts are untrusted input.

- Parse headers and small files only: tensor data is never parsed.
- Never unpickle, never execute, never use the network.
- Check that each Ollama license blob and manifest blob matches its SHA-256
  digest before using it. A model layer, gigabytes long, is checked only
  with `-verify_blobs`: the whole layer is then read once to hash it.
  Without it only the layer's GGUF header is read, and the report notes
  that the digest was not checked.
- Follow links only inside the folder being scanned (the Hugging Face cache
  is made of them). Every file and every folder is resolved before it is
  opened and refused when it leads outside: a linked `LICENSE`, and also a
  linked `.no_exist/<commit>`, `refs` or snapshot folder. Pipes and devices
  are never opened.
- Fuzz tests for the GGUF, safetensors and front-matter readers.

Every count and length is checked against a limit before it is used:

| What | Limit |
| --- | --- |
| A license, notice or policy text, a model card (front matter included), an Ollama manifest | 1 MiB each |
| A GGUF header | 64 MiB parsed, 65,536 keys, arrays nested 4 deep. Kept of the `general.*` keys: 64 KiB of a string, 64 items of an array, and 4,096 values and 4 MiB for the file |
| A safetensors header | 100 MB, the format's own limit. It is read as a stream; 256 metadata entries of 4 KiB are kept |
| One model | 64 texts, 1,024 weight files, folders 4 deep |
| One Ollama model | 16 manifests in a manifest list, 256 different layers; each blob is read once per scan |
| One path given to the scanner | 20,000 files and folders listed; models looked for 64 folders deep |

What a limit leaves out is said in the report. A file over its limit, a
GGUF header over one of its limits, a model with more texts, weight files
or layers than are read, and a folder of a model that cannot be listed
each give a `file-not-read` finding, which needs review. What belongs to
no model (an Ollama manifest that is too large, a folder outside a model)
gives an error. A path with more than 20,000 files and folders gives one
error, and the scan of that path stops there. At the discovery limit the report
names the first visible child skipped at each boundary. In plain folders,
discovery continues past the four-level evidence limit. Terms found beyond
that limit are reported as skipped unless a new model scope has begun. A leaf at the limit is
complete. Hidden folders and directory links are excluded from discovery.

The check of a path and the opening of the file are two steps. The scanner
opens without waiting for a pipe and, on Unix systems, without following a
link in the last part of the path. It then checks what it opened, resolves
the path once more, and refuses a file that changed in between. That
narrows the gap; it does not close it, until the Go version of this module
has `os.Root`. Scan only folders that no untrusted process is writing to at
that moment.

## Tests

- **Readers.** Tests build tiny GGUF and safetensors files, Hugging Face
  caches and Ollama stores in a temporary folder
  (`internal/modelfixture`). No weights are committed.
  `TestScanHuggingFaceCache` scans a test cache of nine models and checks
  every label, file and finding. The tests in `scan_shapes_test.go` cover
  relative paths, models inside models, links out of a repository and
  every limit of the table above; `fsys_test.go` covers a file swapped for
  a link or a pipe while it is opened.
- **Standard texts.** `TestIdentifyEveryCorpusLicense` checks that each of
  the corpus licenses reads as standard text. `TestIdentifyUsualFiles`
  covers the files people write (a BSD-3-Clause file with its copyright
  line, the filled-in Apache-2.0 appendix), and `TestIdentifyAddedTerms`
  and `TestCopyrightLine` cover terms hidden in a title, a copyright line
  or a list item.
- **Identification.** The custom texts are not in the repository, so these
  tests use synthetic license texts written for the purpose. They cover each
  step: exact copy, CRLF and re-wrapped copies, template slots (nested slots
  and long lists of links among them), a near copy with a changed clause,
  Apache-2.0 plus extra terms, and an unknown text. `TestCatalog` checks
  every entry of the embedded catalogue.
- **Real texts.** The generator, run in CI on every push and weekly,
  downloads the real texts and checks that each copy is identified as its
  own entry, and that 216 near copies (a word changed, a sentence left out,
  a sentence added, for every entry) all need review. The changed texts
  exist only in memory.
- **Conditions.** `TestConditionCheck`, `TestEvaluate` and
  `TestParseProfile` cover each rule; `TestClauses` covers anchors, quotes
  and clauses changed in a near copy. `TestCatalog` checks that every
  license entry has valid conditions, and the generator checks every anchor
  against every published copy.
- **The model's own license.** `TestOwnLicense` covers which file gives the
  license: a text for the code, a use policy, an empty file, a text that is
  not identified, and a label next to each of them. `TestLabelOfSeveralTexts`
  covers a label that stands for several texts.
- **Lineage.** `TestBaseUnderOtherTerms`, `TestBaseLicenseUnknown`,
  `TestInheritedConditions` and `TestLineageLookup` cover base models: a base
  under other terms, a base license that is not fully known, inherited
  conditions, folder names, copies that differ, chains and loops.
- **Failure cases from the research.** `TestFailureCases` (synthetic texts)
  and `TestFailureCasesRealCatalogue` (labels and SPDX texts only) give the
  expected results:
  - a label with no text gets the label's conditions, without quotes, and
    needs review;
  - a `license_name` that model cards use for other texts (`modified-mit` on
    a MiniMax Model License) and an MIT label on an Apache-2.0 text (Xiaomi
    MiMo) get `label-text-mismatch`;
  - an MIT fine-tune of Llama 3.1 gets `more-permissive-than-base`, from the
    catalogue's copy of the base model's license;
  - `general.license: llama3.1` in a GGUF header gives the Llama 3.1
    conditions;
  - a Llama 4 card without `extra_gated_eu_disallowed` still gets the EU
    clause of the Llama 4 policy: for a company in the Netherlands it needs
    review, and the AI Act flag is "likely not met".
- **CycloneDX.** `TestBOM` scans the example models in
  `modellicense/testdata/models` and two models of a test cache, and checks
  the 1.6 and 1.7 BOMs field by field. `TestBOMLicenses` covers when a
  license is concluded or declared, and what a 1.6 BOM can hold.
  `TestLicenseItems` and `TestAncestorLicenses` cover expressions, license
  names and a base model under one of several licenses. CI
  validates the BOMs of the example models against the official schemas. The
  examples hold an MIT text and texts written for the purpose; no custom
  model license text.

## Language and dependencies

Go, in this repository, as one offline binary. Every input format is small
and documented, and Syft shows that header-only model reading works in pure
Go ([Syft](https://github.com/anchore/syft)). The classifier, the `spdx`
package, the `licensetype` package and the CycloneDX pattern already exist
here.

The only new dependency is `go.yaml.in/yaml/v3`, for model-card front matter.
GGUF and safetensors readers are written here on `encoding/binary` and
`encoding/json`. Python stays in CI, for schema validation. If data-science
teams ask for `pip install`, a Python package can ship the same binary.

## Limits

- **Only the texts of the catalogue.** A custom license that is not in the
  catalogue, or a copy changed beyond its slots, is "similar" or
  "unidentified", and needs review. The catalogue grows by hand, one pinned
  text at a time.
- **Conditions are summaries.** Each condition is read by hand from the
  published text and summarised in our words; the clause quoted from the
  model's own file is what counts. A text that is not in the catalogue has
  no conditions.
- **What a file does not show.** Whether a model is multimodal (Llama's EU
  clause) and a month's revenue: these give "needs review". Whose users or
  revenue a clause counts (the company, its group, one product) does not:
  the scanner compares the profile's figures with the threshold as they
  are. The summary says what the clause counts; read it.
- **Thresholds are figures.** The catalogue records the figure of a
  threshold, not whether the clause says "more than" or "or more". At
  exactly the figure the result is "needs review".
- **Facts outside the files.** Users, revenue, hosting and place of use come
  from the profile. Without it, the scanner can only list conditions.
- **A copyright line is not read.** A line that starts as a copyright line
  ("Copyright (c) 2026 ...") is not counted as additional text when what
  follows the year looks like a name: at most ten words, none of them a
  word of license terms such as "use", "commercial", "only" or "not". A
  short restriction written like a name would pass.
- **Two forms of one license in one file.** The corpus holds some licenses
  in more than one published form. A file that mixes two of them (the
  wording of one BSD-3-Clause form with the disclaimer of another) is
  reported "with changes", which needs review.
- **License files that are not text.** A license kept only as a PDF or an
  HTML file is not read.
- **A file named for the code.** A standard license in a file such as
  `LICENSE-CODE` is read as the license of the code, by the name of the file
  alone. When it is the only license file, the report says that no license
  of the model was found.
- **Lineage is by name.** A base model is found in the scan by the name the
  model declares, or in the catalogue by its Hugging Face repository. The
  scanner does not check that the copy on disk is the one the model was made
  from, and a base model it does not find gives no finding beyond the
  `base-model` note.
- **Policies change at a URL.** Llama's and Gemma's policies live on web
  pages. A cached snapshot holds the policy file of its commit; the live page
  may differ. The live Llama 3.2 policy and its GitHub copy already differ.
- **Gated texts.** Some files are behind a Hugging Face log-in. The scanner
  reads what is on disk; the catalogue holds only texts read without a
  log-in.
- **Conditions in a BOM are text.** CycloneDX has no field for license
  conditions or the AI Act, so they are properties; other tools show them
  as plain text.
- **Not legal advice.** The result is input for a human review. It quotes
  clauses and applies stated thresholds; it does not interpret terms such as
  "monthly active users", which Llama does not define.

## Plan

| Step | Scope | Done when |
| --- | --- | --- |
| ✅ 1 · Evidence | Readers for the Hugging Face cache, folders, GGUF, safetensors, Ollama; Hub label map; SPDX and OpenMDW identification; text and JSON output | A scan of a test cache lists every label and file, and identifies Apache-2.0, MIT and OpenMDW texts |
| ✅ 2 · Catalogue | `scripts/modellicense`, the hash, template and sentence matcher, 73 first entries, the per-push and weekly check | Each real text is identified as its own entry, and every near-copy test case is "needs review" |
| ✅ 3 · Conditions | Condition types, the company profile, lineage, the AI Act flag | The failure cases in [Tests](#tests) give the expected results |
| ✅ 4 · CycloneDX | `machine-learning-model` components, declared and concluded licenses | The BOM validates against the CycloneDX 1.6 and 1.7 schemas |
