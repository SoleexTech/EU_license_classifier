# Reading strict scan results

Pass `-strict` to any of the three commands to separate scan failures from
empty results. Use the compiled binaries when consuming exit codes. The
`go run` wrapper can change the program's exit status.

```sh
go build -o identify_license ./cmd/identify_license
./identify_license -strict -json results.json src/
```

| Exit | scan.scan_status | Meaning |
| --- | --- | --- |
| 0 | complete | Analysis completed within scope. Findings may be empty. |
| 1 | failed, or no report | No eligible unit analyzed, or an operational error such as a failed write. |
| 2 | no report | Invalid arguments or profile. |
| 3 | complete | Review the evidence before making a decision. |
| 5 | partial | Some input was analyzed but coverage has gaps. |

An output failure overrides any scan status in an already written file.
Never reuse files from a previous run. For automatic decisions, check the
process exit, the current report, scan completeness and review flag. Then
apply your own policy to findings. Exit 0 alone does not establish license
compatibility or cryptographic safety.

## JSON and BOMs

The license command wraps its usual list in `findings`. Cryptography retains
`assets` and `catalog`. Model scans retain the full `report`, including
individual model review flags and errors. All three add a top-level `scan`
object. For example, an invalid SPDX declaration in an otherwise readable file
can yield the following result (diagnostic text abbreviated).

```json
{
  "scan": {
    "scan_status": "complete",
    "analyzed": 1,
    "needs_review": true,
    "diagnostics": [
      {"code":"SPDX_INVALID_EXPRESSION","path":"/src/a.c","line":1,"detail":"MIT OR ..."}
    ]
  },
  "findings": []
}
```

The count covers analyzed files for license and cryptography scans, and
discovered models for model scans. A partially interpreted file can count as
analyzed. Diagnostic codes are intended for machines. Detail text is for
people and can contain source data. The commands also print the summary
to standard error. CycloneDX metadata includes `soleex:scan:status`.
Use the JSON for the complete diagnostic list.

## Scope and limits

- License scans report a tag that cannot be read as
  `SPDX_INVALID_EXPRESSION`. It names no license, so it is not a finding.
  In Markdown, use a header and a matching divider row for tables without
  outer pipes. An isolated row needs both outer pipes. Otherwise a pipe
  after the tag remains part of the expression and can trigger review.
  A matching divider also lets the scanner read a tag in the header itself.
  At end of file or after a read error, an unconfirmed header keeps its
  original result. A blank line, a line without pipes or a new Markdown
  block such as a heading ends table recognition. This check covers common
  block markers and does not implement the full Markdown grammar.
  A tag that can be read stays a finding, with its licenses and its type.
  When something is wrong with it, `SPDX_REVIEW` asks for a review: a
  deprecated identifier (`GPL-2.0+`), an identifier that is not on the SPDX
  list, or a license or exception whose type is unknown. For example,
  `MIT OR LicenseRef-Own` retains the permissive option and asks for review
  of the other choice. For `GPL-2.0+ OR LicenseRef-Own`, the finding
  lists both the deprecated identifier and the unclassified alternative.
  An unclassified exception keeps the base type.
  A matched license text or header of unknown type stays in the findings
  with a `LICENSE_TYPE_UNKNOWN` diagnostic. Independent text matches remain
  available. File size exclusions use
  `INPUT_TOO_LARGE`. Binary files are outside default scope. Use `-binary`
  to include them. Timeouts use `SCAN_TIMEOUT`.
- Cryptography scans exclude Go parse failures and Python files with
  detected mismatched delimiters or unterminated strings using
  `SOURCE_PARSE_ERROR`. Python uses lexical analysis. A name that the
  imports of one scope give two meanings produces partial coverage via
  `CRYPTOGRAPHY_AMBIGUOUS_SYMBOL`, when one of the meanings is in the catalogue.
  A Python file that imports a library for cryptography that the scanner
  does not read, such as PyCryptodome or PyJWT, produces partial coverage via
  `CRYPTOGRAPHY_UNSUPPORTED_LIBRARY`. There is one diagnostic for each
  library in a file, at its first import. The
  [limits](cryptography.md#limits) say which libraries it knows.
  A resolved `Crypto.Cipher.AES.new` or `Cryptodome.Cipher.AES.new`
  call also produces `CRYPTOGRAPHY_UNSUPPORTED_CALL`.
  Supported calls in that file still appear in the report.
  A formatted string field that is not read produces partial coverage via
  `SOURCE_UNSUPPORTED_EXPRESSION`: a field on more than one line, longer
  than 4096 bytes or more than four fields deep. Other fields are scanned,
  with their conversion and format. See
  [Python limits](cryptography.md#limits). A reference does not prove
  execution.
  Explicit unsupported files and common unsupported source extensions found
  during traversal produce `UNSUPPORTED_LANGUAGE`. These include Jupyter
  notebooks (`.ipynb`) and Cython files (`.pyx`). A script without an
  extension counts as the language its first line names: a Python script is
  read, and a script for Node.js, Ruby or PHP gets the diagnostic. Extension
  detection is heuristic. The scanner goes by the extension as written:
  `APP.PY` and `MAIN.GO` are not read, and get this diagnostic. Hidden directories and
  `-ignore_paths_re` apply to these files.
  The test and directory rules of a language do not: such a file has no
  language that the scanner knows. So a JavaScript file in `testdata` or in
  `node_modules` is reported. A Python stub (`.pyi`) is not: it holds no
  code that runs.
  A Go file that cannot be parsed is named with the line of its first error.
  A file that cannot be read is named as the output shows it, without its
  absolute path.
- Model discovery and file errors produce `MODEL_SCAN_ERROR`,
  `MODEL_FILE_ERROR` or `MODEL_TEXT_ERROR`. A visible directory skipped at
  a depth limit yields `MODEL_SCAN_ERROR`. Model-specific review reasons
  remain in the model report. An unrecognized territory in a profile is
  a usage error. Direct evaluation with an unknown territory remains uncertain.
- `INPUT_UNREADABLE` identifies input errors. A file without an extension
  that cannot be opened is one too, because it may be a script. `NO_INPUT`
  marks an empty eligible set when no more specific diagnostic exists.

Without `-strict`, the existing JSON shapes and exit conventions remain.
SPDX extraction, region validation, import resolution and conflicting output
path checks also apply in legacy mode.
