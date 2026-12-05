# Model license catalogue

Builds [`modellicense/catalog.json`](../../modellicense/catalog.json), the data
that `identify_model_license` uses to read the licenses a model declares. How
the scanner uses it is explained in
[docs/model-licenses.md](../../docs/model-licenses.md).

| File | What it is |
| --- | --- |
| `main.go` | The generator. It downloads each source in `sources.json` (with TLS certificate checks), checks its SHA-256, builds the catalogue and writes it |
| `sources.json` | Written by hand: every source, pinned to a URL at a fixed commit and its SHA-256, and the aliases for labels that are not SPDX identifiers, each with its reason |
| `go.mod` | A module of its own, so that the generator is not part of the Go build |

Run from the repository root:

```bash
go -C scripts/modellicense run . -check
```

```bash
go -C scripts/modellicense run .
```

`-check` compares instead of writing and fails if the catalogue is out of
date. The generator stops when:

- a source's SHA-256 is not the one in `sources.json`;
- the Hugging Face Hub's license list has lost its `region licenses`
  comments, or lists a label twice;
- an alias names a license that `licensetype` does not know, has no
  reason, or names a label that is not on the Hub's list.

## What the catalogue holds

Step 1 of the [plan](../../docs/model-licenses.md#plan) needs only the Hub's
license labels. Each label maps to:

- the SPDX identifier it is, written in lower case (`apache-2.0` is
  `Apache-2.0`). Deprecated identifiers are marked: `gpl-3.0` is `GPL-3.0`,
  which does not say "only" or "or later";
- a corpus name by alias, with the reason (`openmdw-1.1` is
  `LicenseRef-OpenMDW-1.1`, because OpenMDW-1.1 is not on the SPDX list);
- nothing, for custom model licenses (`llama4`, `gemma`), families (`bsd`,
  `gpl`, `cc`), `other` and `unknown`.

From step 2 it also holds the model license texts, as hashes and quotes.

## Updating a source

1. Find the new commit of the source and download the file at that commit.
2. Read the difference with the old file.
3. Put the new URL and SHA-256 in `sources.json` and run
   `go -C scripts/modellicense run .`.
4. Run `go test ./modellicense ./cmd/identify_model_license`, review the
   change in `catalog.json`, and note it in the changelog.
