# Security policy

## Reporting a vulnerability

Please report security issues privately through GitHub:
**Security → Report a vulnerability** on this repository
(GitHub private vulnerability reporting). Do not open a public issue.

Include what you found, how to reproduce it, and the impact you expect.

## Scope

All three scanners are meant to process untrusted files. Relevant reports
include, for example:

- inputs that crash a scanner or make it use unbounded memory or time: a
  license text, a Go source file, a model card, a GGUF or safetensors
  header, or a file of an Ollama or Hugging Face store;
- path handling problems in `identify_license`, `identify_cryptography` or
  `identify_model_license`, such as a link or a manifest that makes a tool
  read a file outside the folder it was given;
- anything that makes a scanner run or change the files it reads (they are
  read-only by design);
- tampering risks in how data is fetched and pinned (`scripts/corpus`,
  `scripts/licensetype`, `scripts/cryptography`, `scripts/modellicense`).

A wrong classification is not a security issue: please open a
"Misclassification" issue instead.
