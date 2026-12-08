<sub>[EU_license_classifier](../README.md) › [Documentation](README.md) › Matching engine</sub>

# Matching engine

The matching engine is a fork of the v2 classifier of
[google/licenseclassifier](https://github.com/google/licenseclassifier). The
package comment of [`classifier`](../classifier/document.go) lists what the
fork changed. This page is adapted from the upstream v2 README.

## How a match is found

```mermaid
flowchart LR
    t["1 · Tokenise"] --> f{"2 · Frequency<br/>filter"}
    f -- "may reach the threshold" --> q["3 · q-gram<br/>search sets"]
    f -. "cannot match" .-> x(["skipped"])
    q --> s["4 · Diff and<br/>score"]
    s --> o["5 · Resolve<br/>overlaps"]
```

1. The input is tokenised into lower-case words; punctuation, list markers,
   whitespace and copyright lines are dropped, so formatting does not matter.
   A copyright line is reported as a `Copyright` match. When license text
   follows "All rights reserved." on the same line, as in the SPDX texts
   that have one line per paragraph, that text is kept. A placeholder notice
   ("Copyright (c) <year> <copyright holders>") is dropped too, from the
   corpus texts and from the input alike, and is not reported: a file with
   its own notice in that place matches in full.
2. **Frequency filter.** For every corpus document, the engine computes the
   share of the document's distinct words that occur in the input at least as
   often as in the document. Documents below the confidence threshold (0.8 by
   default) cannot match and are dropped cheaply.
3. **Search sets.** For the documents that survive, q-grams (runs of *q*
   tokens; *q* = threshold / (1 − threshold), so 4 at 0.8) of the input are looked up in
   the document's q-grams to find candidate regions, allowing for inserted
   or missing tokens. Runs of matching q-grams are fused into a region,
   longest first. A run joins a region when its alignment (target position
   minus document position) is close to what the region expects there: on
   the line between the region's two ends, so that a long text with a few
   dozen extra or missing words spread over it still adds up to one region.
   Comparing with the region's start alone dropped the short runs late in
   such a text, and a sibling license could win
   ([reliability.md](reliability.md#defects-found-and-fixed)).
4. **Scoring.** Each candidate region is diffed against the document text and
   scored; only regions scoring at or above the threshold are kept. Some
   changes are never accepted, whatever the score: a version of the license
   that the document does not name ("version 3" against the GPL-2.0 text, or
   against the GNU notice that names no version), or a change to the name of
   a license ("Lesser" in a GPL text). The diff has no practical time limit,
   so a busy machine gives the same result as an idle one.
5. **Overlap resolution.** When matches overlap, the one with the higher
   confidence wins; when one licence contains another (NPL contains MPL), the
   one that explains more tokens wins. Exactly equal scores are both kept so
   the caller can see the ambiguity. A match whose words lie inside a better
   one is dropped, even when the two share only a line (the c-ares notice
   that ends NTP). A copyright line within a license match is the license's
   own notice (the Free Software Foundation's in the GPL) and is dropped,
   unless the corpus text has no notice of its own there: then it is the
   licensor's notice, and it is reported.

Every returned match has a confidence at or above the threshold, and all
matches in the input are returned, licenses, headers and copyright lines
alike. Filter on `Match.MatchType` if you only want some of them.

## Glossary

- corpus dictionary - contains all the unique tokens stored in the corpus of
documents to match. Any tokens in the target document that aren't in the corpus
dictionary are mapped to an invalid value.

- document - an internal-only data type that contains sequenced token information
for a source or target content for matching.

- source content - a body of text that can be matched by the scanner.

- target content - the argument to Match that is scanned for matches with source
content.

- indexed document - an internal-only data type that maps a document to the
corpus dictionary, resulting in a compressed representation suitable for fast
text searching and mapping operations. an indexed document is necessarily
tightly coupled to its corpus.

- frequency table - a lookup table holding per-token counts of the number of
times a token appears in content. used for fast filtering of target content
against different source contents.

- q-gram - a substring of content of length q tokens used to efficiently match
ranges of text. For background on the q-gram algorithms used, please see
[Indexing Methods for Approximate String Matching](https://users.dcc.uchile.cl/~gnavarro/ps/deb01.pdf)

- searchset - a data structure that uses q-grams to identify ranges of text in
the target that correspond to a range of text in the source. The searchset
algorithms compensate for the allowable error in matching text exactly, dealing
with additional or missing tokens.
