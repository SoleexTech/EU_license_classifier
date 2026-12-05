<sub>[EU_license_classifier](../README.md) › Documentation</sub>

# Documentation

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../.github/assets/mindmap-dark.svg">
    <img alt="Mind map of EU_license_classifier: what it detects, what it finds about cryptography, what its corpus contains, how to use it, what a match means, what it outputs, how it is tested, and where it fits in the compliance pipeline." src="../.github/assets/mindmap-light.svg" width="100%">
  </picture>
</p>

| | Document | Read it when you want to… |
| --- | --- | --- |
| 🧭 | [Architecture](architecture.md) | understand the five-stage compliance pipeline, what this repository owns and how the stages are wired together |
| 📚 | [Corpus guide](corpus.md) | add a license, a language version or a regression scenario |
| 🏷️ | [License types](license-types.md) | know whether a license is permissive, weak, strong or network copyleft, which common licenses are detected, and where the sources disagree |
| 🔐 | [Cryptography](cryptography.md) | know which algorithms and protocols a Go program uses, which the Go documentation calls broken or insecure, which a quantum computer could break, and how to write a CycloneDX CBOM |
| 🤖 | [Model licenses](model-licenses.md) | find the license evidence of open-weight AI models on disk (Hugging Face cache, GGUF, safetensors, Ollama) with `identify_model_license`, identify 72 custom model license texts from their fingerprints, list their conditions (user and revenue thresholds, hosting gates, EU exclusions), see which apply to your company, and read the AI Act open-source flag |
| 📊 | [Reliability](reliability.md) | know how far the results can be trusted across a whole product: 700 npm packages and Go modules compared with their metadata and a second detector, every disagreement explained, and what to automate and what to review |
| 🇪🇺 | [EU licensing notes](eu-licensing-notes.md) | know which EUPL text is authoritative, what "or later" means, and what the official compatibility appendix says |
| 🗺️ | [Roadmap](roadmap.md) | see the known gaps and what is planned next |
| ⚙️ | [Matching engine](engine.md) | understand why a text did or did not match |

## Where to start

- **Using the classifier**: the [quick start](../README.md#quick-start) in the
  README, then [Reading the results](../README.md#reading-the-results).
- **A file is classified wrongly**: [engine.md](engine.md) explains how
  matching works; [corpus.md](corpus.md) explains how to add the missing text
  and a scenario that proves the fix.
- **Is this license permissive or copyleft?**
  [license-types.md](license-types.md) and the `licensetype` package.
- **Building a license inventory for a product** (dependencies, SBOM):
  [reliability.md](reliability.md) for what each kind of evidence is worth
  and which components need a person.
- **Which cryptography does this Go program use?**
  [cryptography.md](cryptography.md) and the `identify_cryptography` command.
- **Which license is this AI model under, and what does it require?**
  [model-licenses.md](model-licenses.md) and the `identify_model_license`
  command (the evidence, the catalogue and the conditions are built; the
  CycloneDX output is designed).
- **Building the policy or reporting stage**:
  [architecture.md](architecture.md), then
  [license-types.md](license-types.md) for the type of each license and
  [eu-licensing-notes.md](eu-licensing-notes.md) for the EUPL rules the policy
  stage has to encode.

Project-level documents live in the repository root:
[CONTRIBUTING.md](../CONTRIBUTING.md), [SECURITY.md](../SECURITY.md),
[CHANGELOG.md](../CHANGELOG.md) and [NOTICE](../NOTICE).
