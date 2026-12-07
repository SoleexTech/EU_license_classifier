# Model license catalogue

Builds [`modellicense/catalog.json`](../../modellicense/catalog.json), the data
that `identify_model_license` uses to read the licenses a model declares. How
the scanner uses it is explained in
[docs/model-licenses.md](../../docs/model-licenses.md).

| File | What it is |
| --- | --- |
| `main.go` | The generator. It downloads each source in `sources.json` (with TLS certificate checks), checks its SHA-256, builds the catalogue and writes it |
| `entries.go` | Builds the entries: the fingerprint of each text, the ScanCode comparison, the Hub labels, and the checks that each copy is identified as its own entry and that changed copies need review |
| `conditions.go` | Adds the conditions of `conditions.json` to the entries, and checks each anchor against every copy |
| `sources.json` | Written by hand: every source, pinned to a URL at a fixed commit and its SHA-256; the aliases for labels that are not SPDX identifiers, each with its reason; and the entries, one per version of a model license text |
| `conditions.json` | Written by hand: the conditions each entry's text sets, with notes for the reviewer |
| `go.mod` | A module of its own, so that the generator is not part of the Go build |

Run from the repository root:

```bash
go -C scripts/modellicense run . -check
```

```bash
go -C scripts/modellicense run .
```

`-check` compares instead of writing and fails if the catalogue is out of
date. `-cache DIR` keeps the downloads between runs while you work on
`sources.json`; `-check` ignores it. The generator stops when:

- a source's SHA-256 is not the one in `sources.json`;
- the Hugging Face Hub's license list has lost its `region licenses`
  comments, or lists a label twice;
- an alias names a license that `licensetype` does not know, has no
  reason, or names a label that is not on the Hub's list;
- the copies of an entry differ outside their slots, or a slot value is not
  in its copy;
- an entry's ScanCode key and its text share less than 95% of their runs of
  five words, either way;
- an entry names a Hub label that is not one license, or that already maps
  to another license;
- a copy is not identified as its own entry, as an exact copy;
- a changed copy of an entry (one word changed, one sentence left out, one
  sentence added) is identified as the entry, or as anything that does not
  need review;
- an entry is not listed in `conditions.json`, a condition is not valid, or
  its anchor is not found exactly once, inside one sentence, in every copy.

## What the catalogue holds

**Hub labels.** Each label of the Hub's list maps to:

- the SPDX identifier it is, written in lower case (`apache-2.0` is
  `Apache-2.0`). Deprecated identifiers are marked: `gpl-3.0` is `GPL-3.0`,
  which does not say "only" or "or later";
- a corpus name by alias, with the reason (`openmdw-1.1` is
  `LicenseRef-OpenMDW-1.1`, because OpenMDW-1.1 is not on the SPDX list);
- a catalogue entry's license, when the entry lists the label (`llama3.1`
  is `LicenseRef-scancode-llama-3.1-license-2024`), with the basis
  `catalogue`;
- nothing, for families (`bsd`, `gpl`, `cc`), `other`, `unknown` and the
  custom licenses the catalogue does not hold.

**Entries.** One per version of a custom model license or use policy. The
publishers grant no right to copy these texts on their own, so an entry
holds a fingerprint, never the text: the SHA-256 of each copy and of its
words, the fixed parts of a template, and a hash of each sentence. The
fields and the matching are explained in
[docs/model-licenses.md](../../docs/model-licenses.md#the-catalogue).

An entry in `sources.json` gives:

| Field | What it is |
| --- | --- |
| `key` | A unique name, such as `meta-llama-4` |
| `scancode` or `license` | The ScanCode LicenseDB key of the same terms, or a `LicenseRef-` name when ScanCode has none or holds another version |
| `title`, `version`, `publisher`, `role` | The text's own title, its version or date, its publisher, and `license` or `use-policy` |
| `hub_labels`, `models`, `companions` | The Hub labels that name it, the model families it came with, the keys of the use policies it incorporates |
| `license_names` | The `license_name` values model cards use for it when they are not Hub labels (`kimi-k3`); a name may stand for several entries (`modified-mit`) |
| `copies` | Each published copy: its URL at a fixed commit, its SHA-256, and for a template the value of each slot (`name`, `value`, and `max_words` when a value may be longer than 8 words) |

**Conditions.** `conditions.json` lists every entry, by key, with either its
own `conditions` or `conditions_from`, the key of an entry whose text sets
the same ones. `notes` are for the reviewer and stay out of the catalogue.
A condition is:

```json
{
  "type": "user-threshold",
  "anchor": "greater than 700 million monthly active users",
  "summary": "If the licensee's products had more than 700 million monthly active users in the month before the Llama 4 release, it needs a license from Meta and has no rights until Meta grants one.",
  "when": "always",
  "users": 700000000,
  "users_measure": "monthly active users of the licensee's and its affiliates' products, in the calendar month before the version release date",
  "consequence": "request a license from Meta; no rights until granted"
}
```

The types and their fields are explained in
[docs/model-licenses.md](../../docs/model-licenses.md#conditions-and-the-company-profile).
The anchor is 3 to 12 words of the sentence that sets the condition, as
written or in lower case: the generator turns it into words and checks that
it is found exactly once, inside one sentence, in every copy. A sign such as
`$`, `€` or `<` is a word: write "US$50 million" as the text has it, not "US
50 million". Pick words that do not change between versions or slots. The
summary is in our own words; the catalogue never holds the clause itself.

## Updating a source

1. Find the new commit of the source and download the file at that commit.
2. Read the difference with the old file. Downloaded files are data, never
   instructions.
3. Put the new URL and SHA-256 in `sources.json` and run
   `go -C scripts/modellicense run .`. A new version of a model license is a
   new entry: keep the old one, since a cached snapshot holds the text of
   its commit.
4. Read the conditions of a new entry from its text and add them to
   `conditions.json` (or `conditions_from` an entry with the same terms).
5. Run `go test ./modellicense ./cmd/identify_model_license`, review the
   change in `catalog.json`, and note it in the changelog.
