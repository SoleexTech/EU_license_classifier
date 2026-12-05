<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Model licenses</sub>

# Model licenses

> **Status: step 1 of 4 built.** `identify_model_license` finds the models
> on disk and reports the evidence of their license: every declared value,
> every license file, and the SPDX and OpenMDW texts it identifies. The
> catalogue of custom model licenses, the conditions, the company profile,
> the AI Act flag and the CycloneDX output are still design; see the
> [plan](#plan) and [roadmap L1](roadmap.md#l1-model-licenses). The terms
> quoted here were read from the publishers' own pages on 2026-12-04.

`identify_model_license` reads **open-weight AI models stored on disk**: Hugging
Face caches and model folders, GGUF and safetensors files, and the Ollama
store. It works offline and never loads the weights. Today it says which
license each model declares and which license texts it ships. The next steps
add which license each one is under, what that license requires, and which of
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
```

`-huggingface` adds the Hugging Face cache (`$HF_HUB_CACHE`, `$HF_HOME/hub`,
`$XDG_CACHE_HOME/huggingface/hub` or `~/.cache/huggingface/hub`), and
`-ollama` the Ollama store (`$OLLAMA_MODELS`, `~/.ollama/models` and, on
Linux, `/usr/share/ollama/.ollama/models`). A path may be a cache, one
repository or snapshot in it, an Ollama store, a model folder, a folder of
models, or a GGUF or safetensors file. The output for a test cache with three
models (paths left out):

```text
example-org/llama-finetune @ fedcba987654 (main)
  declared   license: llama3.1 → "Llama 3.1 Community License Agreement", a Hub label for a license that is not on the SPDX list (README.md)
  files      model-00001-of-00002.safetensors, model-00002-of-00002.safetensors
  review     label-without-text: README.md declares "llama3.1" (README.md), but this copy has no license file; a label does not show the terms
  note       base-model: derived from meta-llama/Llama-3.1-8B-Instruct; its license may also apply
  result     needs review

example-org/tiny-model-GGUF @ 89abcdef0123 (main)
  declared   license: other → other: see license_name, license_link and the license file (README.md)
  declared   license_name: example-community (README.md)
  declared   general.license: mit → MIT, permissive (tiny-model-Q4_K_M.gguf)
  text       LICENSE: MIT, permissive, with changes
  files      tiny-model-Q4_K_M.gguf
  review     labels-disagree: the declared licenses differ: "other" (README.md), "mit" (tiny-model-Q4_K_M.gguf)
  review     changed-text: LICENSE is MIT text with changes (best match 1.00) and 26 words the match does not explain, from "Our only change: if the Software is used in a product with more than 1,000": additional terms need review
  note       base-model: derived from example-org/tiny-model; its license may also apply
  result     needs review

example-org/tiny-model @ 0123456789ab (main)
  declared   license: apache-2.0 → Apache-2.0, permissive (README.md)
  text       LICENSE: Apache-2.0, permissive, standard text
  files      model.safetensors
  result     identified

3 model(s): 1 identified, 2 need review. The result is input for a human review, not legal advice.
```

Each model lists:

- **declared**: each license value of the model card (`license`,
  `license_name`, `license_link`) and of GGUF headers (`general.license`),
  with what the value means: an SPDX license, a Hub label for a license that
  is not on the SPDX list, `other`, or an unknown value.
- **text**: each license, notice or policy file, and what it holds: a
  standard text, a standard text with changes (the first words the match
  does not explain are quoted), a notice only, or a text the scanner does
  not hold.
- **files**: the weight files, with the GGUF and safetensors headers in the
  JSON report. PyTorch files (`.bin`, `.pt`, `.pth`, `.ckpt`, `.pkl`) are
  listed and never opened.
- **review** and **note**: the findings. A model is **identified** only when
  no finding needs review.

| Finding | Needs review | Meaning |
| --- | --- | --- |
| `no-license` | yes | No license value and no license file |
| `label-without-text` | yes | A license value, but no license file in this copy |
| `labels-disagree` | yes | The model card and the GGUF headers declare different licenses |
| `label-text-mismatch` | yes | The value names one license, the files hold the standard text of another |
| `unidentified-text` | yes | A license or policy file the scanner does not hold in full: today, every custom model license (a `NOTICE` file is only a note) |
| `changed-text` | yes | A standard text with changes or additional terms, such as a "modified MIT" license |
| `notice-only` | yes | A license file that holds only a notice, such as the Apache-2.0 notice |
| `file-not-read` | yes | A license, card or weight file could not be read |
| `eu-gate` | yes | The card sets `extra_gated_eu_disallowed`: the Hub refuses access from the EU |
| `text-without-label` | no | License files, but no declared value |
| `license-absent-upstream` | no | huggingface_hub recorded that the repository has no `LICENSE` at this commit |
| `gated` | no | Access on the Hub needs details or consent |
| `pickle-files` | no | PyTorch files are present; they were not opened |
| `base-model` | no | The model names the models it was derived from |

`-json FILE` writes the whole report: every value, text (with its SHA-256,
matches and line numbers), file header and finding, and the catalogue
sources. `-quiet` prints only the models that need review. The exit status
is 0 when models were found and none needs review, 3 when at least one needs
review, 1 when no model was found or a path could not be read, and 2 for a
usage error.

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
reports every label next to it. It never picks one silently.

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
| Use of outputs | No using outputs to train or improve other models (xAI, Stability, Tencent); Llama 3.0 only: no improving other large language models |
| Remote restriction or update | The publisher may restrict use "remotely or otherwise" (Gemma, DeepSeek License 1.0) or update the terms (NVIDIA Open Model License, Stability and Falcon policies) |

## What it reads

The scanner finds models in four kinds of place, and never follows a network
reference:

| Place | What it reads |
| --- | --- |
| Hugging Face cache (`$HF_HUB_CACHE`, `$HF_HOME/hub`, `~/.cache/huggingface/hub`) | Each `models--<org>--<name>/snapshots/<commit>/` folder: the model card, license files and model files. `refs/` gives the commit; `.no_exist/<commit>/LICENSE` records that the publisher has no LICENSE file |
| A model folder | The same files, without a commit |
| GGUF files | The header: `general.license`, `general.license.name`, `general.license.link`, `general.name`, `general.source.*` and `general.base_model.*` ([GGUF spec](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md)) |
| Ollama store (`$OLLAMA_MODELS` or the default per system) | Manifests, each license layer (`application/vnd.ollama.image.license`, plain text) and the model layer's GGUF header ([layer types](https://github.com/ollama/ollama/blob/main/manifest/layer.go)) |

In each model it collects every piece of evidence:

- **The model card** (`README.md` front matter): `license`, `license_name`,
  `license_link`, `base_model`, `base_model_relation` and the `extra_gated_*`
  fields ([model card spec](https://github.com/huggingface/hub-docs/blob/main/modelcard.md)).
- **License files**: `LICENSE*`, `LICENCE*`, `COPYING*`, `NOTICE*`,
  `USE_POLICY*`, `LICENSE-MODEL*`, `LICENSE-CODE*` and similar. Each is
  assigned by its name and what it says it covers: DeepSeek-V3 holds MIT for
  its code and the DeepSeek License for its weights.
- **safetensors headers**: the 8-byte length and the JSON header. The
  `__metadata__` map has no license key, but it is recorded
  ([format](https://github.com/huggingface/safetensors/blob/main/README.md)).
- **PyTorch checkpoints** (`.bin`, `.pt`, `.pth`, `.ckpt`, `.pkl`): reported
  as present, never opened. Unpickling runs code.

Hub labels are not SPDX identifiers. `apache-2.0` maps to `Apache-2.0`, but
`llama3.1`, `gemma` and `other` map to nothing. llama.cpp copies the Hub value
into `general.license` unchanged, so GGUF files carry the same values. The
catalogue maps each of the Hub's 83 labels to a license where there is one,
and the report shows the raw value. A value that is not a Hub label is read
as an SPDX expression.

## How a license is identified

Every text (a license file, a policy file, an Ollama license layer) goes
through the same steps, in order. The first step that answers wins, and the
others are kept as evidence. Steps 5 and 6 are built; steps 1 to 4 come with
the catalogue ([plan](#plan) step 2).

1. **Exact copy.** The SHA-256 of the bytes is in the catalogue.
2. **Same text, other layout.** The SHA-256 of the normalised text is in the
   catalogue. Normalising makes the text NFC, folds case, joins lines, and
   drops punctuation and blank space. It covers CRLF line ends, a missing
   final newline and trailing spaces, which separate many copies of the same
   text.
3. **Template.** The text's paragraphs match a catalogue entry in order, and
   only the entry's *slots* differ. A slot is a paragraph that changes per
   model by design: the repository list in a Tencent license, the name a
   Kimi or MiniMax product must display. The report gives the slot values
   from the scanned file, for example `display: "Kimi K2"`.
4. **Near copy.** Most paragraphs match an entry, some do not. The report
   says "similar to X: 41 of 44 paragraphs match" and shows the paragraphs
   that differ, from the scanned file. This is always **needs review**.
5. **Standard text.** The classifier matches a text it holds in full: an SPDX
   license or OpenMDW, with a confidence of at least 0.99. If the file has
   words the match does not explain beyond a short title and copyright
   lines, the report says "Apache-2.0 text with changes", quotes the first
   of those words, and marks it **needs review**. This catches
   MiniMax M2's "MIT License" with a display duty, and Tencent's Hy License
   1.0, which copies most of Apache-2.0 and says "This License is not the
   Apache License, Version 2.0".
6. **Unknown.** Nothing matches: **needs review**, never "allowed".

Steps 1 to 4 run before step 5, because a custom text built on Apache-2.0 or
MIT would otherwise be reported as the standard license.

Paragraph matching uses SHA-256 of each normalised paragraph. It works for any
script: the classifier splits words on spaces, which suits English, but the
glm-4 and GLM-5.3 files hold Chinese and English in one file.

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
these, the catalogue holds only:

- the raw and normalised SHA-256 of each version,
- the SHA-256 of each normalised paragraph, and which ones are slots,
- short quotes of the clauses that set conditions, one sentence each,
- the publisher's URL.

The policy is recorded per text in the catalogue's `sources`, with its basis.
The cost: a copy that differs in more than its slots is only "similar"
(step 4), never identified. The full text is always in the user's own model
folder, and the report quotes it from there.

### Lineage

A fine-tune, a merge or a quantised file often has no license of its own. The
scanner reads `base_model` from the card and `general.base_model.*` from GGUF
files, and today notes that the base model's license may also apply. From
step 3, when a model has no license text, it reports the base model's license
as **inherited (unconfirmed)**. When a model declares a more permissive
license than its base (for example MIT on a Llama fine-tune), it flags the
pair for review.

## The catalogue

`modellicense/catalog.json` is generated by `scripts/modellicense` from a
hand-written `sources.json`, as `cryptography/catalog.json` is:

```bash
go -C scripts/modellicense run .          # rewrite the catalogue
go -C scripts/modellicense run . -check   # compare instead (CI runs this)
```

Today it holds the Hub's list of license labels, from the Hub documentation
at a pinned commit, each mapped to its SPDX identifier where it has one. A
label is mapped by hand only in `sources.json`, with the reason. From step 2,
each entry of the catalogue is one version of one text:

| Field | Example |
| --- | --- |
| `id` | `LicenseRef-scancode-llama-4-license-2025` |
| `title`, `version_line` | "Llama 4 Community License Agreement", "Llama 4 Version Effective Date: April 5, 2025" |
| `publisher`, `url`, `fetched` | Meta, the license page, 2026-12-04 |
| `sha256`, `normalized_sha256`, `paragraphs`, `slots` | identification |
| `embed` | `full` or `fingerprint`, with its basis |
| `hub_labels` | `license_name: llama4` |
| `models` | the families it covers, for the report only |
| `companions` | the use policy it incorporates, with its own entry |
| `conditions` | see [below](#conditions-and-the-company-profile) |

**Identifiers.** Where ScanCode's LicenseDB has a key for the same terms, the
entry uses `LicenseRef-scancode-<key>`, so results line up with ScanCode-based
tools. Otherwise it uses `LicenseRef-<Publisher>-<Name>-<Version>`. A version
is keyed on the text's hash, never on its date line: Grok 2's two texts share
one date line, and Llama 4's user clause measures on a "version release date"
the text never defines.

**The generator** downloads each URL (with TLS checks, no workarounds),
checks its SHA-256 against `sources.json`, and writes the catalogue. From
step 2 it also checks that every quote is in the text and computes the
hashes and paragraphs. Texts
that may be copied are written to `corpus/` with their provenance.

**Checks.** In every CI run, a Go test checks the catalogue's structure:
unique identifiers, a quote for every condition, every Hub label mapped once.
A weekly job, like the corpus drift check, downloads every source again. A
changed hash fails the job; the maintainer then adds the new version as a new
entry. Old versions stay, because a cached snapshot holds the text of its
commit.

**First entries.** About 60 texts, from the verified list in the research:

| Publisher | Texts |
| --- | --- |
| Meta | Llama 3, 3.1, 3.2, 3.3 and 4 licenses and their use policies (3.2, 3.3 and 4 carry the EU clause; the live 3.2 page and the GitHub copy are two variants); Muse Model License |
| Google | Gemma Terms of Use (2026-04-01); Prohibited Use Policy (2024-02-21) |
| NVIDIA | Open Model License (2024-06-14 and 2025-10-24); Nemotron Open Model License; Open Model Agreement (2026); OpenMDW-1.1 (full text) |
| Stability AI | Community License (two variants); Acceptable Use Policy (2026-09-30) |
| TII | TII Falcon License (December 2024); Falcon 2 11B; Falcon 180B; Falcon Mamba |
| xAI | Grok 2 texts of 2025-08-23 (with and without the cap) and 2025-11-04 |
| Mistral | Research License; Non-Production License; modified MIT (Devstral 2, Medium 3.5); Ecosystem Open-Weight License |
| Alibaba | Tongyi Qianwen (2023); Qwen License and Qwen Research License (2024); Qwen3.8-Max License; Qwen Community License 1.0 |
| DeepSeek | DeepSeek License 1.0 |
| Tencent | Community license template; Hy License 1.0 |
| Moonshot | Modified MIT template (Kimi K2 to K2.7); Kimi K3 and K3.1-Pro |
| MiniMax | Modified MIT (M2; M2.1); Model License (M2.5); non-commercial (M2.7, two versions); Community License (M3); H3 and H3-Image Community Licenses |
| Z.ai | glm-4 license; GLM-5.3 License |
| LG, NAVER, Baidu, Apple | EXAONE 1.2-NC; K-EXAONE; HyperCLOVA X SEED; ERNIE 5.5 Flash Base v1.0; Apple AMLR |

## Conditions and the company profile

Each condition in the catalogue has a type, its values and a quote:

| Type | Values |
| --- | --- |
| `commercial-use` | allowed, non-commercial, research-only, evaluation-only |
| `user-threshold` | number, what counts (licensee and affiliates), when it is measured (the month before release, at any time), consequence (ask for a license, no rights) |
| `revenue-threshold` | amount, currency, whose revenue (group, product, employer), window (a year, any 12 months, the last month, at any time), consequence (terminates, separate license, authorisation) |
| `hosting-gate` | trigger (model as a service with "meaningful control", AI work assistant, hosting use, any API access), threshold if any, window, consequence (separate agreement, notify and sign, security review), exemptions (internal use, built-in product features) |
| `territory` | regions, test (domicile or place of business; place of use), scope (all models, multimodal only, outputs, derivatives), end-user exemption |
| `use-policy` | the policy entry, whether it is incorporated, how it passes downstream |
| `attribution` | the notice or display text, where it goes, when it applies |
| `naming` | the prefix, what it covers |
| `output-use` | what the outputs may not be used for |
| `remote-restriction`, `update` | the clause |
| `governing-law` | the law and the courts or arbitration |

A text that contradicts itself gets both quotes. xAI's license bans some uses
of outputs and says it imposes no restrictions on outputs. The scanner shows
both and does not choose.

**The company profile** is an optional JSON file with the facts a file cannot
show. Any field can be left out or set to `"unknown"`:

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

Numbers count the company and its affiliates, as most licenses do. Each
condition then gets one of three results: **applies**, **does not apply**, or
**needs review** (a field is unknown, or the clause depends on facts the
profile does not hold). There is no "compliant" result. Without a profile,
the report lists the conditions without results.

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
| Apache-2.0, MIT, BSD or OpenMDW on the weights; attribution or same-terms conditions | likely met | Art. 53(2); recital 102; paras 78, 80, 82 |
| Non-commercial, research-only, evaluation-only; ban on distribution; user threshold | likely not met | Para 83 |
| Revenue threshold, hosting gate, separate commercial license | likely not met | Paras 83 ("separate commercial licences for specific use cases") and 86; applying them to these gates is a reading |
| Fee, dual licensing, paid-only hosting; personal data beyond model security | likely not met | Recital 103; paras 85 to 87 |
| Territorial exclusion | likely not met | Para 79 (access for "anyone", no discrimination "on the basis of their country of origin"); a reading |
| Use policy limited to unlawful or high-risk uses | needs review | Para 84 allows proportionate, objective "safety-oriented terms" |
| Other use restrictions (outputs, competitors); display duty; remote restriction or update; unknown text | needs review | Not named in the Guidelines |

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

## Output

Text by default and JSON with `-json` ([built](#using-it)); conditions from
step 3 and CycloneDX with `-bom FILE` from step 4. A text report for one model
once conditions are in (layout only, not real output):

```text
models--meta-llama--Llama-4-Scout-17B-16E-Instruct @ <commit>
  declared   license: other, license_name: llama4 (README.md)
  identified Llama 4 Community License Agreement, exact copy (LICENSE)
  policy     Llama 4 Acceptable Use Policy, exact copy (USE_POLICY.md)
  conditions
    territory    applies: no rights to multimodal models for a company with
                 its principal place of business in the EU (profile: NL)
                 "...are not being granted to you if you are ... a company with
                 a principal place of business in, the European Union"
    users        does not apply: above 700M monthly active users (profile: 50,000)
    naming       derived model names must begin with "Llama"
    attribution  display "Built with Llama"
  AI Act license flag: likely not met (user threshold, territory)
```

The CycloneDX output (1.7, or 1.6 with `-bom_spec 1.6`) has one
`machine-learning-model` component per model. Its licenses list the declared
label (`acknowledgement: declared`) and, only when a text was identified, the
identified license (`acknowledgement: concluded`). Licenses that are not on
the SPDX list are written as `LicenseRef-` expressions, because `license.id`
must be an SPDX identifier
([schema](https://github.com/CycloneDX/specification/blob/master/schema/bom-1.7.schema.json)).
Files go in `evidence`, base models in `pedigree.ancestors`, and conditions
and flags in `soleex:model-license:*` properties. The BOM is written with
hand-made structs, like the cryptography BOM, and CI validates it against the
official schemas.

## Safety of the readers

Model files are untrusted input.

- Read headers and small files only: never the tensor data.
- Hard limits on the GGUF header (number of keys, string and array lengths,
  total bytes), the safetensors header and every text file.
- Follow symlinks only inside the folder being scanned (the Hugging Face
  cache is made of them).
- Check that each Ollama license blob's SHA-256 matches its name before
  trusting it. The model layer, gigabytes long, is checked only with
  `-verify_blobs`; only its GGUF header is read.
- Never unpickle, never execute, never use the network.
- Fuzz tests for the GGUF, safetensors and front-matter readers.

## Tests

- **Readers.** Tests build tiny GGUF and safetensors files, Hugging Face
  caches and Ollama stores in a temporary folder
  (`internal/modelfixture`). No weights are committed.
  `TestScanHuggingFaceCache` scans a test cache of nine models and checks
  every label, file and finding.
- **Identification.** The custom texts are not in the repository, so these
  tests use synthetic license texts written for the purpose. They cover each
  step: exact copy, CRLF copy, template slots, a near copy with a changed
  clause, Apache-2.0 plus extra terms, and an unknown text.
- **Real texts.** The weekly job downloads the real texts and checks that
  each one is identified as its own entry.
- **Failure cases from the research.** A label with no text, a label that
  disagrees with the text (MiniMax-M2.5, Xiaomi MiMo), a derivative more
  permissive than its base, Hub values in `general.license`, an EU-excluding
  model without the `extra_gated_eu_disallowed` flag (Llama 4).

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

- **Custom texts are not identified yet.** Until the catalogue (step 2),
  every custom model license is reported as a text the scanner does not
  hold, and the model needs review.
- **Facts outside the files.** Users, revenue, hosting and place of use come
  from the profile. Without it, the scanner can only list conditions.
- **Policies change at a URL.** Llama's and Gemma's policies live on web
  pages. A cached snapshot holds the policy file of its commit; the live page
  may differ. The live Llama 3.2 policy and its GitHub copy already differ.
- **Gated texts.** Some files are behind a Hugging Face log-in. The scanner
  reads what is on disk; the catalogue holds only texts read without a
  log-in.
- **Not legal advice.** The result is input for a human review. It quotes
  clauses and applies stated thresholds; it does not interpret terms such as
  "monthly active users", which Llama does not define.

## Plan

| Step | Scope | Done when |
| --- | --- | --- |
| ✅ 1 · Evidence | Readers for the Hugging Face cache, folders, GGUF, safetensors, Ollama; Hub label map; SPDX and OpenMDW identification; text and JSON output | A scan of a test cache lists every label and file, and identifies Apache-2.0, MIT and OpenMDW texts |
| 2 · Catalogue | `scripts/modellicense`, the hash and paragraph matcher, the first entries, the weekly check | Each real text is identified as its own entry, and every near-copy test case is "needs review" |
| 3 · Conditions | Condition types, the company profile, lineage, the AI Act flag | The failure cases in [Tests](#tests) give the expected results |
| 4 · CycloneDX | `machine-learning-model` components, declared and concluded licenses | The BOM validates against the CycloneDX 1.6 and 1.7 schemas |
