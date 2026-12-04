# Security policy

## Reporting a vulnerability

Please report security issues privately through GitHub:
**Security → Report a vulnerability** on this repository
(GitHub private vulnerability reporting). Do not open a public issue.

Include what you found, how to reproduce it, and the impact you expect.

## Scope

Relevant reports include, for example:

- inputs that crash the classifier or make it use unbounded memory or time
  (it is meant to process untrusted files);
- path handling problems in the `identify_license` tool;
- tampering risks in how corpus data is fetched (`scripts/corpus/fetch_corpus.py`).

A wrong classification is not a security issue: please open a
"Misclassification" issue instead.
