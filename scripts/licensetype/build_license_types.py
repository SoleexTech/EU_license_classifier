#!/usr/bin/env python3
# Copyright 2026 Soleex BV
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""Build licensetype/licenses.json: what kind of license each identifier names.

Every SPDX license identifier, and every LicenseRef- name in the corpus, gets
a type such as permissive, weak-copyleft or network-copyleft. Every SPDX
license exception gets the type ScanCode gives the exception, which describes
a license combined with it ("GPL-2.0-only WITH Classpath-exception-2.0"). The data comes
from published sources; this script only combines them, by the rules below,
and records where each value came from.

Sources
  * SPDX License List data (SPDX_TAG): names, OSI approval, FSF libre status,
    deprecation, and the list of license exceptions.
  * ScanCode LicenseDB (aboutcode-org/scancode-licensedb, CC-BY-4.0): the
    license category (Permissive, Copyleft, Copyleft Limited, ...), mapped to
    a type by CATEGORY_TYPE. This is the default for every license.
  * choosealicense.com (github/choosealicense.com, MIT): GitHub's
    permissions, conditions and limitations for the licenses it lists. They
    are recorded as a second opinion; where they disagree with the type, the
    disagreement is written into the license's notes.
  * Tables in this file, for what the sources leave open:
      NETWORK              licences whose copyleft also covers use over a
                           network, with the clause quoted;
      REVIEWED             types that differ from ScanCode, or corpus
                           LicenseRef- texts ScanCode does not list, each with
                           quotations from the text;
      LICENSEREF_SCANCODE  corpus LicenseRef- texts that are a ScanCode entry;
      LICENSEREF_SPDX      corpus LicenseRef- texts made of SPDX texts;
      WITH_EXCEPTION       licence-with-exception names, typed by ScanCode's
                           category for the exception.
    The build fails if a quotation is not found in its text; the Go tests
    check the same quotations against the corpus.

Usage
  scripts/licensetype/build_license_types.py           download and (re)write the file
  scripts/licensetype/build_license_types.py --check   rebuild and compare with the
                                           committed file; exit 1 on drift
  --cache DIR                              keep downloads in DIR between runs

Only the Python standard library is used. Outbound HTTPS honours the
HTTPS_PROXY environment variable.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "licensetype" / "licenses.json"
CORPUS = ROOT / "corpus"

# SPDX is pinned to a tag. The ScanCode index and choosealicense.com are read
# from a branch, so two builds on different days can differ. --check and the
# weekly drift workflow report that; the SHA-256 values written to
# licenses.json say which copies a build used.
#
# SPDX_TAG and CHOOSEALICENSE_URL are also in scripts/corpus/fetch_corpus.py.
# Keep them the same in both files: the corpus texts and the license list
# must come from one release.
SPDX_TAG = "v3.29.0"
SPDX_LIST_URL = f"https://raw.githubusercontent.com/spdx/license-list-data/{SPDX_TAG}/json/licenses.json"
SPDX_EXCEPTIONS_URL = f"https://raw.githubusercontent.com/spdx/license-list-data/{SPDX_TAG}/json/exceptions.json"
SPDX_TEXT_URL = f"https://raw.githubusercontent.com/spdx/license-list-data/{SPDX_TAG}/text/{{id}}.txt"
SCANCODE_INDEX_URL = "https://raw.githubusercontent.com/aboutcode-org/scancode-licensedb/main/docs/index.json"
CHOOSEALICENSE_URL = "https://raw.githubusercontent.com/github/choosealicense.com/gh-pages/_licenses/{key}.txt"

# ScanCode LicenseDB category -> type.
CATEGORY_TYPE = {
    "Public Domain": "public-domain",
    "Permissive": "permissive",
    "Copyleft Limited": "weak-copyleft",
    "Copyleft": "strong-copyleft",
    "Source-available": "source-available",
    "Non-Commercial": "non-commercial",
    "Free Restricted": "free-restricted",
    "Proprietary Free": "proprietary-free",
    "Commercial": "commercial",
    "Patent License": "patent-license",
    "CLA": "cla",
    "Unstated License": "unknown",
}

# The words choosealicense.com uses for its rules (_data/rules.yml), by list.
# The build fails on any other word, so a mistake in reading the front matter
# cannot reach licenses.json.
GITHUB_RULES = {
    "permissions": {"commercial-use", "modifications", "distribution", "private-use", "patent-use"},
    "conditions": {"include-copyright", "include-copyright--source", "document-changes", "disclose-source",
                   "network-use-disclose", "same-license", "same-license--file", "same-license--library"},
    "limitations": {"trademark-use", "liability", "patent-use", "warranty"},
}

# The licenses GitHub's choosealicense.com describes (file names in _licenses/).
CHOOSEALICENSE_KEYS = """
0bsd afl-3.0 agpl-3.0 apache-2.0 artistic-2.0 blueoak-1.0.0 bsd-2-clause-patent
bsd-2-clause bsd-3-clause-clear bsd-3-clause bsd-4-clause bsl-1.0 cc-by-4.0
cc-by-sa-4.0 cc0-1.0 cecill-2.1 cern-ohl-p-2.0 cern-ohl-s-2.0 cern-ohl-w-2.0
ecl-2.0 epl-1.0 epl-2.0 eupl-1.1 eupl-1.2 gfdl-1.3 gpl-2.0 gpl-3.0 isc lgpl-2.1
lgpl-3.0 lppl-1.3c mit-0 mit mpl-2.0 ms-pl ms-rl mulanpsl-2.0 ncsa odbl-1.0
ofl-1.1 osl-3.0 postgresql unlicense upl-1.0 vim wtfpl zlib
""".split()

# Licences whose copyleft obligations are also triggered by making the
# software available over a network. id -> quotation from its text.
# A strong-copyleft licence with such a clause becomes network-copyleft; for
# other types the "network" flag is set and the type is kept.
_AGPL1 = "intended to interact with users through a computer network"
_AGPL3 = "interacting with it remotely through a computer network"
_OSL = 'the term "External Deployment" means the use'
_EUPL = "providing access to its essential functionalities"
NETWORK = {
    "AGPL-1.0": _AGPL1, "AGPL-1.0-only": _AGPL1, "AGPL-1.0-or-later": _AGPL1,
    "AGPL-3.0": _AGPL3, "AGPL-3.0-only": _AGPL3, "AGPL-3.0-or-later": _AGPL3,
    "APSL-2.0": "to provide a service, including but not limited to delivery of content, through electronic communication with a client other than You",
    "CPAL-1.0": "Network Use",
    "EUPL-1.1": _EUPL, "EUPL-1.2": _EUPL,
    "NPOSL-3.0": _OSL,
    "OSL-1.0": _OSL, "OSL-1.1": _OSL, "OSL-2.0": _OSL, "OSL-2.1": _OSL, "OSL-3.0": _OSL,
    "RPSL-1.0": '"Externally Deploy" means to Deploy the Covered Code in any way that may be accessed or used by anyone other than You',
    "SSPL-1.0": "available to third parties as a service",
}

# Reviewed types: where the licence text contradicts ScanCode, or where the
# text is a corpus LicenseRef- with no ScanCode entry. The whole text was
# read; the quotations are the decisive passages and must appear in it.
# id -> (type, [quotations], reason)
_CECILL2 = (
    "strong-copyleft",
    ["the resulting Modified Software become subject to all the provisions of this Agreement",
     "External Module: means any or all Modules, not derived from the Software, so that this Module and the Software run in separate address spaces"],
    "only External Modules, which run in a separate address space, may use another licence; code linked "
    "into the same address space is covered, as with the GPL. ScanCode lists Copyleft Limited.",
)
_PD = "the text puts the code in the public domain."
_GRANT = "a short permissive grant (use, copy, modify, distribute) with notice and disclaimer conditions only."
_BSD = "BSD-style redistribution conditions only."
_PROPRIETARY = "proprietary terms; use and distribution need a separate agreement or purchase."
REVIEWED = {
    "CECILL-1.1": (
        "strong-copyleft",
        ["the terms and conditions for the redistribution of the Modified Software shall then be subject to all the provisions hereof",
         "this module and the Software are in two different executable forms that are run in separate address spaces"],
        "only Dynamic Modules, which run in a separate address space, may use another licence; the same "
        "boundary as the External Modules of CeCILL 2.x. ScanCode lists Copyleft Limited.",
    ),
    "CECILL-2.0": _CECILL2,
    "CECILL-2.1": _CECILL2,
    "CECILL-C": (
        "weak-copyleft",
        ["Derivative Software may be distributed under a license agreement other than this Agreement"],
        "combinations with Related Modules (Derivative Software) may use another licence; only the CeCILL-C "
        "code itself stays under CeCILL-C, as with the LGPL. ScanCode lists Copyleft.",
    ),
    "LicenseRef-BabelstoneIDS": ("public-domain", ["This file is not copyrighted, and may be used freely for any purpose"], _PD),
    "LicenseRef-Rijndael-3.0": ("public-domain", ["This code is hereby placed in the public domain"], _PD),
    "LicenseRef-SPL-SQRT-FLOOR": ("public-domain", ["Those routines are public domain"], _PD),
    "LicenseRef-SQLite": ("public-domain", ["The source code for SQLite is in the public domain"], _PD),
    "LicenseRef-USGovernment": ("public-domain", ["This is a U.S. Government work in the public domain"], _PD),
    "LicenseRef-VMAC": ("public-domain", ["This implementation is herby placed in the public domain"], _PD),
    "LicenseRef-XZ": ("public-domain", ["All these files have been put into the public domain"], _PD),
    "LicenseRef-aopalliance": ("public-domain", ["all the source code provided by AOP Alliance is Public Domain"], _PD),
    "LicenseRef-getopt": ("public-domain", ["are hereby placed in the public domain without restrictions"], _PD),
    "LicenseRef-nacl": ("public-domain", ["All of the NaCl software is in the public domain"], _PD),
    "LicenseRef-re2c": ("public-domain", ["re2c is in the public domain"], _PD),
    "LicenseRef-BeOpen": ("permissive", ["BeOpen hereby grants Licensee a non-exclusive, royalty-free, world-wide license to reproduce, analyze, test, perform and/or display publicly, prepare derivative works, distribute"],
                          "the BeOpen part of the Python 2.0 licence stack; ScanCode lists Python-2.0 as Permissive."),
    "LicenseRef-C-Ares": ("permissive", ["Permission to use, copy, modify, and distribute this software and its documentation for any purpose and without fee is hereby granted"], _GRANT),
    "LicenseRef-MIT-Lucent": ("permissive", ["Permission to use, copy, modify, and distribute this software and its documentation for any purpose and without fee is hereby granted"], _GRANT),
    "LicenseRef-PPP": ("permissive", ["Permission to use, copy, modify, and distribute this program for any purpose and without fee is hereby granted"], _GRANT),
    "LicenseRef-dso": ("permissive", ["Permission is granted to freely use, copy, modify, and redistribute this software"], _GRANT),
    "LicenseRef-GD-Graphic-Library": ("permissive", ["Permission has been granted to copy, distribute and modify gd in any context without fee, including a commercial application"], _GRANT),
    "LicenseRef-iccjpeg": ("permissive", ["You can use this software for whatever you want"], "the Independent JPEG Group terms; ScanCode lists IJG as Permissive."),
    "LicenseRef-unicode-org": ("permissive", ["Unicode, Inc. hereby grants the right to freely use the information"], _GRANT),
    "LicenseRef-TPM-2": ("permissive", ["copyright license to reproduce, create derivative works, distribute, display and perform the Source Code and derivative works thereof"], _BSD),
    "LicenseRef-uthash": ("permissive", ["Redistribution and use in source and binary forms, with or without modification, are permitted"], _BSD),
    "LicenseRef-Oracle-Open-Symphony": ("permissive", ["Redistribution and use in source and binary forms, with or without modification, are permitted"], _BSD),
    "LicenseRef-OpenMDW-1.1": ("permissive", ["permission is hereby granted, free of charge, to deal in the Model Materials without restriction"],
                               "the grant of OpenMDW-1.0, which ScanCode lists as Permissive; version 1.1 also ends the rights of "
                               "a licensee who sues over copyright, not only over patents. ScanCode has no entry for 1.1."),
    "LicenseRef-Nordic-binary": ("free-restricted", ["must only be used with a Nordic Semiconductor ASA integrated circuit"],
                                 "BSD-style, but use is limited to Nordic Semiconductor hardware."),
    "LicenseRef-Facebook-Examples": ("non-commercial", ["for non-commercial testing and evaluation purposes only"], "use is limited to non-commercial testing and evaluation."),
    "LicenseRef-Cloud-Pre-GA": ("commercial", ["Google Confidential & Proprietary"], _PROPRIETARY),
    "LicenseRef-IDA": ("commercial", ["are licensed, not sold, to you by Hex-Rays SA"], _PROPRIETARY),
    "LicenseRef-Tensilica": ("commercial", ["confidential proprietary information of Tensilica Inc."], _PROPRIETARY),
    "LicenseRef-Waymo1P": ("commercial", ["pursuant to the terms and conditions of a separate, written license agreement executed between you and Waymo"], _PROPRIETARY),
}

# Corpus LicenseRef- texts that are the same as a ScanCode LicenseDB entry:
# word-level similarity of the two texts (difflib ratio over lower-cased
# words) when this table was made. LicenseRef name -> (ScanCode key, similarity)
LICENSEREF_SCANCODE = {
    "LicenseRef-AdColony-SDK": ("adcolony-tos-2022", 0.985),
    "LicenseRef-Android-SDK": ("android-sdk-2009", 0.999),
    "LicenseRef-Atmel": ("atmel-microcontroller", 0.957),
    "LicenseRef-Autodesk-3D-Studio-File-Toolkit": ("autodesk-3d-sft-3.0", 1.0),
    "LicenseRef-BCL": ("oracle-bcl-javase-platform-javafx-2013", 1.0),
    "LicenseRef-BLAS": ("blas-2017", 1.0),
    "LicenseRef-Boost-original": ("boost-original", 0.895),
    "LicenseRef-BSD-FatFs": ("fatfs", 1.0),
    "LicenseRef-BSD-No-Other-Rights": ("dmtf-2017", 0.998),
    "LicenseRef-BSD-Rice": ("ricebsd", 0.998),
    "LicenseRef-Commons-Clause": ("commons-clause", 0.94),
    "LicenseRef-DBAD": ("dbad-1.1", 1.0),
    "LicenseRef-Facebook-2-Clause": ("facebook-nuclide", 0.94),
    "LicenseRef-Facebook-3-Clause": ("facebook-nuclide", 1.0),
    "LicenseRef-GUST-Font-License": ("gust-font-1.0", 1.0),
    "LicenseRef-Lattice-Semiconductor": ("lattice-osl-2017", 1.0),
    "LicenseRef-Lil-1.0": ("lil-1", 0.974),
    "LicenseRef-MTK": ("mediatek-proprietary-2008", 0.996),
    "LicenseRef-Open-Game-License-1.0a": ("ogl-1.0a", 0.989),
    "LicenseRef-SendMail": ("sendmail", 1.0),
    "LicenseRef-geant4": ("geant4-sl-1.0", 0.963),
    "LicenseRef-takuya-ooura": ("takuya-ooura", 1.0),
    "LicenseRef-wxWindows-3.1": ("wxwindows", 0.982),
}

# Corpus LicenseRef- texts made of SPDX texts that this classifier matches
# at confidence 1.00. LicenseRef name -> SPDX IDs; they must share a type.
LICENSEREF_SPDX = {
    "LicenseRef-PNG": ["libpng-2.0", "libpng-1.6.35"],
}

# A licence combined with an exception: name -> (base SPDX ID, ScanCode key of
# the exception). ScanCode categorises exceptions by their effect on the
# combination (the Classpath exception is Copyleft Limited, the LLVM exception
# Permissive), so the type follows the exception's category.
WITH_EXCEPTION = {
    "Apache-with-LLVM-Exception": ("Apache-2.0", "llvm-exception"),
    "Apache-with-Runtime-Exception": ("Apache-2.0", "apple-runtime-library-exception"),
    "GPL-2.0-with-autoconf-exception": ("GPL-2.0", "autoconf-exception-2.0"),
    "GPL-2.0-with-bison-exception": ("GPL-2.0", "bison-exception-2.2"),
    "GPL-2.0-with-classpath-exception": ("GPL-2.0", "classpath-exception-2.0"),
    "GPL-2.0-with-font-exception": ("GPL-2.0", "font-exception-gpl"),
    "GPL-2.0-with-GCC-exception": ("GPL-2.0", "gcc-linking-exception-2.0"),
    "GPL-3.0-with-autoconf-exception": ("GPL-3.0", "autoconf-exception-3.0"),
    "GPL-3.0-with-bison-exception": ("GPL-3.0", "bison-exception-2.2"),
    "GPL-3.0-with-GCC-exception": ("GPL-3.0", "gcc-exception-3.1"),
    "eCos-2.0": ("GPL-2.0", "ecos-exception-2.0"),
    "wxWindows": ("LGPL-2.0-or-later", "wxwindows-exception-3.1"),
}


SOURCE_NAME = {
    "scancode": "ScanCode LicenseDB",
    "scancode-exception": "ScanCode LicenseDB's category for the exception",
    "reviewed": "the reviewed text",
    "spdx-parts": "the SPDX texts it consists of",
    "none": "no source",
}

CACHE: Path | None = None


def http_get(url: str) -> bytes:
    """GET url, retrying when rate-limited; with --cache, keep a copy."""
    cached = CACHE / url.split("://", 1)[1] if CACHE else None
    if cached and cached.is_file():
        return cached.read_bytes()
    req = urllib.request.Request(url, headers={"User-Agent": "EU_license_classifier-build"})
    for attempt in range(6):
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                body = r.read()
            break
        except urllib.error.HTTPError as e:
            if e.code not in (429, 500, 502, 503, 504) or attempt == 5:
                raise
            delay = int(e.headers.get("Retry-After") or 0) or 2 ** (attempt + 2)
            print(f"{url}: HTTP {e.code}, retrying in {delay}s", file=sys.stderr)
            time.sleep(delay)
    if cached:
        cached.parent.mkdir(parents=True, exist_ok=True)
        cached.write_bytes(body)
    return body


def norm(s: str) -> str:
    """Lower-case, typographic quotes folded, whitespace collapsed."""
    s = s.replace("“", '"').replace("”", '"').replace("’", "'")
    return " ".join(s.split()).lower()


def corpus_names() -> list[str]:
    names = set()
    for cat in ("License", "Header", "Supplement"):
        names.update(p.name for p in (CORPUS / cat).iterdir() if p.is_dir())
    return sorted(names)


def corpus_text(name: str) -> str | None:
    files = sorted((CORPUS / "License" / name).glob("*.txt")) if (CORPUS / "License" / name).is_dir() else []
    return "\n".join(f.read_text(encoding="utf-8", errors="replace") for f in files) or None


def front_matter_list(front: str, key: str) -> list[str]:
    """Return the items of the block list "key:" in choosealicense front matter.

    This is not a YAML parser: it reads "key:" on its own line and the
    "  - item" lines after it; "key: []" gives no items. Do not use the
    DOTALL flag: with it "." runs over line ends and the list swallows the
    keys that follow.
    """
    m = re.search(rf"(?m)^{re.escape(key)}:[ \t]*\n((?:[ \t]+-[ \t]+\S.*\n)*)", front)
    return [line.strip()[1:].strip() for line in m.group(1).splitlines()] if m else []


def github_rules() -> tuple[dict[str, dict], str]:
    rules, digest = {}, hashlib.sha256()
    for key in CHOOSEALICENSE_KEYS:
        url = CHOOSEALICENSE_URL.format(key=key)
        raw = http_get(url)
        digest.update(raw)
        text = raw.decode("utf-8")
        front, sep, _ = text.partition("\n---\n")
        if not text.startswith("---\n") or not sep:
            raise SystemExit(f"{url}: no front matter")
        front += "\n"
        spdx = re.search(r"(?m)^spdx-id:\s*(\S+)", front)
        if not spdx:
            raise SystemExit(f"{url}: no spdx-id in the front matter")
        lists = {k: front_matter_list(front, k) for k in GITHUB_RULES}
        for k, items in lists.items():
            unknown = [i for i in items if i not in GITHUB_RULES[k]]
            if unknown:
                raise SystemExit(f"{url}: {k} has items that are not choosealicense rules: {unknown}")
        both = sorted(set(lists["permissions"]) & (set(lists["conditions"]) | set(lists["limitations"])))
        if both or not lists["permissions"]:
            raise SystemExit(f"{url}: permissions were not read as a list of their own (also in another list: {both})")
        rules[spdx.group(1)] = lists
    return rules, digest.hexdigest()


def build() -> dict:
    print("Downloading sources...", file=sys.stderr)
    spdx = json.loads(http_get(SPDX_LIST_URL))["licenses"]
    spdx_exceptions = json.loads(http_get(SPDX_EXCEPTIONS_URL))["exceptions"]
    index_raw = http_get(SCANCODE_INDEX_URL)
    index = json.loads(index_raw)
    gh, gh_digest = github_rules()

    by_spdx: dict[str, dict] = {}
    for e in index:  # primary SPDX keys first, then other keys
        if e["spdx_license_key"] and not e["is_deprecated"]:
            by_spdx.setdefault(e["spdx_license_key"], e)
    for e in index:
        for k in e.get("other_spdx_license_keys") or []:
            by_spdx.setdefault(k, e)
    # SPDX matches identifiers without regard to case.
    by_spdx_lower = {k.lower(): e for k, e in by_spdx.items()}
    by_key = {e["license_key"]: e for e in index}

    texts: dict[str, str] = {}

    def text_of(lic_id: str) -> str:
        if lic_id not in texts:
            local = corpus_text(lic_id)
            texts[lic_id] = local if local is not None else http_get(SPDX_TEXT_URL.format(id=lic_id)).decode("utf-8", "replace")
        return texts[lic_id]

    def verified(lic_id: str, quote: str) -> dict:
        if norm(quote) not in norm(text_of(lic_id)):
            raise SystemExit(f"{lic_id}: quotation not found in its text: {quote!r}")
        return {"quote": quote}

    entries: dict[str, dict] = {}

    def from_scancode(entry: dict, e: dict | None) -> None:
        if e:
            entry["category"] = e["category"]
            entry["scancode_key"] = e["license_key"]
            entry["type"] = CATEGORY_TYPE[e["category"]]
            entry["type_source"] = "scancode"
        else:
            entry["type"] = "unknown"
            entry["type_source"] = "none"

    for lic in spdx:
        i = lic["licenseId"]
        entry = {"id": i, "name": lic["name"], "spdx": True}
        if lic.get("isOsiApproved"):
            entry["osi_approved"] = True
        if lic.get("isFsfLibre"):
            entry["fsf_libre"] = True
        if lic.get("isDeprecatedLicenseId"):
            entry["deprecated"] = True
        from_scancode(entry, by_spdx.get(i))
        entries[i] = entry

    for name in corpus_names():
        if name not in entries:
            entries[name] = {"id": name, "type": "unknown", "type_source": "none"}

    for name, (base, exc_key) in WITH_EXCEPTION.items():
        entry, exc = entries[name], by_key[exc_key]
        entry.update({"category": exc["category"], "scancode_key": exc_key,
                      "type": CATEGORY_TYPE[exc["category"]], "type_source": "scancode-exception"})
        entry.setdefault("notes", []).append(
            f"{base} WITH {exc['spdx_license_key']}. ScanCode lists the exception as "
            f"{exc['category']}; {base} alone is {entries[base]['type']}.")

    for name, (key, similarity) in LICENSEREF_SCANCODE.items():
        entry = entries[name]
        from_scancode(entry, by_key[key])
        entry["notes"] = [f"Same text as ScanCode LicenseDB entry {key} (word similarity {similarity})."]

    for name, parts in LICENSEREF_SPDX.items():
        types = {entries[p]["type"] for p in parts}
        if len(types) != 1:
            raise SystemExit(f"{name}: parts {parts} have different types {types}")
        entry = entries[name]
        entry.update({"type": types.pop(), "type_source": "spdx-parts"})
        entry["notes"] = [f"Consists of the SPDX texts {' and '.join(parts)}, which share this type."]

    for i, (typ, quotes, reason) in REVIEWED.items():
        entry = entries[i]
        entry["type"] = typ
        entry["type_source"] = "reviewed"
        entry.setdefault("notes", []).append(f"Type reviewed: {reason[0].upper()}{reason[1:]}")
        entry.setdefault("evidence", []).extend({"claim": "type", **verified(i, q)} for q in quotes)

    for i, quote in NETWORK.items():
        entry = entries[i]
        entry["network"] = True
        entry.setdefault("evidence", []).append({"claim": "network", **verified(i, quote)})
        if entry["type"] == "strong-copyleft":
            entry["type"] = "network-copyleft"

    for i, rules in gh.items():
        entry = entries[i]
        entry["github"] = rules
        conds = rules["conditions"]
        if "same-license" in conds:
            theirs = "strong"
        elif any(c.startswith("same-license--") for c in conds):
            theirs = "weak"
        else:
            theirs = "none"
        ours = {"strong-copyleft": "strong", "network-copyleft": "strong", "weak-copyleft": "weak"}.get(entry["type"], "none")
        if theirs != ours:
            entry.setdefault("notes", []).append(
                f"GitHub's conditions ({', '.join(c for c in conds if c.startswith('same-license')) or 'none about the licence of changes'}) "
                f"describe {'no' if theirs == 'none' else theirs} copyleft; the type here follows {SOURCE_NAME[entry['type_source']]}.")
        if ("network-use-disclose" in conds) != bool(entry.get("network")):
            entry.setdefault("notes", []).append(
                "GitHub lists network-use-disclose, but no clause about use over a network is recorded here."
                if "network-use-disclose" in conds else
                "GitHub does not list network-use-disclose; the network clause is quoted in the evidence.")

    for e in entries.values():
        if e.get("evidence"):
            for ev in e["evidence"]:
                ev["text"] = f"License/{e['id']}" if corpus_text(e["id"]) is not None else f"SPDX {SPDX_TAG} text/{e['id']}.txt"

    exceptions = []
    for exc in spdx_exceptions:
        i = exc["licenseExceptionId"]
        entry = {"id": i, "name": exc["name"]}
        if exc.get("isDeprecatedLicenseId"):
            entry["deprecated"] = True
        e = by_spdx.get(i) or by_spdx_lower.get(i.lower())
        if e and not e.get("is_exception"):
            e = None
        from_scancode(entry, e)
        exceptions.append(entry)

    return {
        "generated_by": "scripts/licensetype/build_license_types.py",
        "sources": {
            "spdx_license_list": {"url": SPDX_LIST_URL, "exceptions_url": SPDX_EXCEPTIONS_URL, "tag": SPDX_TAG},
            "scancode_licensedb": {"url": SCANCODE_INDEX_URL, "sha256": hashlib.sha256(index_raw).hexdigest(),
                                   "license": "CC-BY-4.0", "attribution": "ScanCode LicenseDB (https://scancode-licensedb.aboutcode.org/), Copyright (c) nexB Inc. and others"},
            "choosealicense": {"url": CHOOSEALICENSE_URL.format(key="<key>"), "sha256": gh_digest,
                               "license": "MIT", "attribution": "choosealicense.com, Copyright (c) GitHub, Inc. and contributors"},
        },
        "licenses": sorted(entries.values(), key=lambda e: e["id"].lower()),
        "exceptions": sorted(exceptions, key=lambda e: e["id"].lower()),
    }


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true", help="compare a fresh build with the committed file")
    ap.add_argument("--cache", type=Path, metavar="DIR", help="keep downloads in DIR and reuse them on later runs")
    args = ap.parse_args()
    global CACHE
    CACHE = args.cache
    built = build()
    data = json.dumps(built, indent=2, ensure_ascii=False) + "\n"
    if args.check:
        # The sources change for reasons that do not matter here (a new
        # ScanCode entry, a reworded description); only the data matters.
        old = json.loads(OUT.read_text(encoding="utf-8"))
        committed = {f"{k}:{e['id']}": e for k in ("licenses", "exceptions") for e in old.get(k, [])}
        fresh = {f"{k}:{e['id']}": e for k in ("licenses", "exceptions") for e in built[k]}
        drift = sorted(i for i in committed.keys() | fresh.keys() if committed.get(i) != fresh.get(i))
        for i in drift:
            print(f"DRIFT {i}:\n  committed {json.dumps(committed.get(i))}\n  fresh     {json.dumps(fresh.get(i))}", file=sys.stderr)
        if drift:
            print(f"{len(drift)} entries differ; run scripts/licensetype/build_license_types.py and review the diff", file=sys.stderr)
            return 1
        print(f"{OUT.relative_to(ROOT)} is up to date", file=sys.stderr)
        return 0
    OUT.parent.mkdir(exist_ok=True)
    OUT.write_text(data, encoding="utf-8")
    counts: dict[str, int] = {}
    for e in json.loads(data)["licenses"]:
        counts[e["type"]] = counts.get(e["type"], 0) + 1
    print(f"Wrote {OUT.relative_to(ROOT)}: " + ", ".join(f"{k} {v}" for k, v in sorted(counts.items())), file=sys.stderr)
    exc_counts: dict[str, int] = {}
    for e in built["exceptions"]:
        exc_counts[e["type"]] = exc_counts.get(e["type"], 0) + 1
    print(f"  {len(built['exceptions'])} exceptions: " + ", ".join(f"{k} {v}" for k, v in sorted(exc_counts.items())), file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
