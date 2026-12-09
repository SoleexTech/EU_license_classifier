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

"""Fetch the license texts this fork added to the corpus from their sources.

The texts under corpus/License/ that this script manages are listed in
SPDX_IDS, EUPL_LANGUAGES, CHOOSEALICENSE and PUBLISHER below. Each one is
downloaded, written into corpus/, and recorded with its SHA-256 in
corpus/provenance.json, so that every byte this fork added can be traced back
to where it came from.

Sources
  * SPDX License List data, pinned to a release tag (SPDX_TAG).
  * EUPL v1.2 in the 22 non-English official languages, from the Official
    Journal of the EU (Commission Implementing Decision (EU) 2017/863,
    OJ L 128, 19.5.2017), served by the EU Publications Office (Cellar).
    The English text comes from SPDX, whose EUPL-1.2 text is taken from the
    same publication.
  * choosealicense.com (github/choosealicense.com), only for texts whose
    official publisher cannot be reached; see CHOOSEALICENSE.
  * The publisher's repository, pinned to a commit, for texts that are not
    on the SPDX License List and whose publisher allows copying the text
    itself; see PUBLISHER.

Usage
  scripts/corpus/fetch_corpus.py           download and (re)write the files
  scripts/corpus/fetch_corpus.py --check   download, and compare the sources
                                    and the committed files with
                                    provenance.json; exit 1 on a difference

Only the Python standard library is used. Outbound HTTPS honours the
HTTPS_PROXY environment variable.
"""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import re
import sys
import time
import urllib.error
import urllib.request
from html.parser import HTMLParser
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CORPUS = ROOT / "corpus"
PROVENANCE = CORPUS / "provenance.json"

# SPDX_TAG and CHOOSEALICENSE_URL are also in
# scripts/licensetype/build_license_types.py. Keep them the same in both
# files: the corpus texts and the license list must come from one release.
SPDX_TAG = "v3.29.0"
SPDX_TEXT_URL = "https://raw.githubusercontent.com/spdx/license-list-data/{tag}/text/{id}.txt"

# EU and European public-sector licenses that google/licenseclassifier lacked.
SPDX_IDS = {
    # European software licenses
    "EUPL-1.2": "European Union Public Licence 1.2 (English)",
    "CECILL-1.0": "CeCILL v1.0 (French original)",
    "CECILL-1.1": "CeCILL v1.1",
    "CECILL-2.0": "CeCILL v2.0 (listed as EUPL-1.2 compatible)",
    "CECILL-B": "CeCILL-B (permissive, BSD-like)",
    "CECILL-C": "CeCILL-C (weak copyleft, LGPL-like)",
    "D-FSL-1.0": "Deutsche Freie Software Lizenz (German)",
    "EUDatagrid": "EU DataGrid Software License",
    "TU-Berlin-1.0": "Technische Universitaet Berlin License 1.0",
    "TU-Berlin-2.0": "Technische Universitaet Berlin License 2.0",
    # Licences in the EUPL-1.2 compatibility appendix (Quebec, French)
    "LiLiQ-P-1.1": "Licence Libre du Quebec - Permissive 1.1",
    "LiLiQ-R-1.1": "Licence Libre du Quebec - Reciprocite 1.1",
    "LiLiQ-Rplus-1.1": "Licence Libre du Quebec - Reciprocite forte 1.1",
    # Government open-data and content licences
    "etalab-2.0": "Licence Ouverte / Etalab Open License 2.0 (France)",
    "DL-DE-BY-2.0": "Datenlizenz Deutschland - Namensnennung 2.0",
    "DL-DE-ZERO-2.0": "Datenlizenz Deutschland - Zero 2.0",
    "OGL-UK-1.0": "UK Open Government Licence 1.0",
    "OGL-UK-2.0": "UK Open Government Licence 2.0",
    "OGL-UK-3.0": "UK Open Government Licence 3.0",
    "NLOD-1.0": "Norwegian Licence for Open Government Data 1.0",
    "NLOD-2.0": "Norwegian Licence for Open Government Data 2.0",
    "LAL-1.2": "Licence Art Libre 1.2 (France)",
    "LAL-1.3": "Licence Art Libre 1.3 (France)",
    "ODbL-1.0": "Open Data Commons Open Database License 1.0",
    "ODC-By-1.0": "Open Data Commons Attribution License 1.0",
    "PDDL-1.0": "Open Data Commons Public Domain Dedication and License 1.0",
    # Creative Commons ports for EU jurisdictions
    "CC-BY-3.0-AT": "Creative Commons Attribution 3.0 Austria",
    "CC-BY-3.0-DE": "Creative Commons Attribution 3.0 Germany",
    "CC-BY-3.0-NL": "Creative Commons Attribution 3.0 Netherlands",
    "CC-BY-NC-3.0-DE": "Creative Commons Attribution NonCommercial 3.0 Germany",
    "CC-BY-NC-ND-3.0-DE": "Creative Commons Attribution NonCommercial NoDerivs 3.0 Germany",
    "CC-BY-NC-SA-2.0-DE": "Creative Commons Attribution NonCommercial ShareAlike 2.0 Germany",
    "CC-BY-NC-SA-2.0-FR": "Creative Commons Attribution NonCommercial ShareAlike 2.0 France",
    "CC-BY-NC-SA-3.0-DE": "Creative Commons Attribution NonCommercial ShareAlike 3.0 Germany",
    "CC-BY-ND-3.0-DE": "Creative Commons Attribution NoDerivs 3.0 Germany",
    "CC-BY-SA-3.0-AT": "Creative Commons Attribution ShareAlike 3.0 Austria",
    "CC-BY-SA-3.0-DE": "Creative Commons Attribution ShareAlike 3.0 Germany",
    # Widely used licences that google/licenseclassifier lacked. Most are on
    # GitHub's choosealicense.com list; the rest are common in package
    # ecosystems (Unicode data, libpng, Python, data sets, fonts).
    "MIT-0": "MIT No Attribution",
    "BlueOak-1.0.0": "Blue Oak Model License 1.0.0",
    "BSD-1-Clause": "BSD 1-Clause License",
    "BSD-2-Clause-Views": "BSD 2-Clause with views sentence",
    "ECL-2.0": "Educational Community License v2.0 (modified Apache-2.0)",
    "HPND": "Historical Permission Notice and Disclaimer",
    "MIT-CMU": "CMU License",
    "NTP": "NTP License",
    "PSF-2.0": "Python Software Foundation License 2.0",
    "Python-2.0.1": "Python License 2.0.1 (the license stack in CPython's LICENSE file)",
    "Unicode-3.0": "Unicode License v3",
    "libpng-2.0": "PNG Reference Library version 2",
    "MulanPSL-2.0": "Mulan Permissive Software License, Version 2",
    "CERN-OHL-P-2.0": "CERN Open Hardware Licence Version 2 - Permissive",
    "CERN-OHL-S-2.0": "CERN Open Hardware Licence Version 2 - Strongly Reciprocal",
    "GFDL-1.2": "GNU Free Documentation License v1.2",
    "GFDL-1.3": "GNU Free Documentation License v1.3",
    "CDLA-Permissive-2.0": "Community Data License Agreement Permissive 2.0",
    "CDLA-Sharing-1.0": "Community Data License Agreement Sharing 1.0",
    "Hippocratic-2.1": "Hippocratic License 2.1",
    "PolyForm-Noncommercial-1.0.0": "PolyForm Noncommercial License 1.0.0",
    "PolyForm-Small-Business-1.0.0": "PolyForm Small Business License 1.0.0",
    # The one license for AI models on the SPDX License List (since 3.28.0);
    # see docs/model-licenses.md.
    "OpenMDW-1.0": "OpenMDW License Agreement v1.0 (models, data and weights)",
    # Licenses whose text, without one of its own, was reported as a corpus
    # license it is built on. The license it was taken for leaves out a
    # restriction or a condition: a field of use, a platform, non-profit use,
    # export, or a period before the source becomes open.
    "FSL-1.1-MIT": "Functional Source License 1.1, MIT Future License (was reported as MIT)",
    "FSL-1.1-ALv2": "Functional Source License 1.1, Apache 2.0 Future License",
    "BSD-3-Clause-No-Nuclear-License": "BSD 3-Clause No Nuclear License (was reported as BSD-3-Clause)",
    "BSD-3-Clause-No-Nuclear-License-2014": "BSD 3-Clause No Nuclear License 2014 (was reported as BSD-3-Clause)",
    "BSD-3-Clause-No-Nuclear-Warranty": "BSD 3-Clause No Nuclear Warranty (was reported as BSD-3-Clause)",
    "BSD-3-Clause-No-Military-License": "BSD 3-Clause No Military License (was reported as BSD-3-Clause)",
    "MS-LPL": "Microsoft Limited Public License (was reported as MS-PL)",
    "NPOSL-3.0": "Non-Profit Open Software License 3.0 (was reported as OSL-3.0)",
    "UCL-1.0": "Upstream Compatibility License v1.0 (was reported as OSL-3.0)",
    "TGPPL-1.0": "Transitive Grace Period Public Licence 1.0 (would be reported as UCL-1.0)",
    "HPND-export-US": "HPND with US Government export control warning (was reported as the c-ares notice)",
    "HPND-export2-US": "HPND with US Government export control warning and acknowledgment (was reported as the c-ares notice)",
    "HPND-export-US-modify": "HPND with US Government export control warning and modification rqmt (MIT Kerberos)",
    "PPL": "Peer Production License (was reported as CC-BY-NC-3.0)",
    # Licenses whose text was reported under another name of the same kind:
    # one adds a sentence to the other, or a corpus text has words of its own.
    "FSFAP": "FSF All Permissive License (was reported as FSFAP-no-warranty-disclaimer)",
    "Spencer-94": "Spencer License 94 (was reported as Spencer-86)",
    "MIT-feh": "feh License (was reported as JSON)",
    "MIT-advertising": "Enlightenment License (e16) (was reported as JSON)",
    "OpenSSL-standalone": "OpenSSL License - standalone (was reported as OpenSSL)",
    "SMLNJ": "Standard ML of New Jersey License (was reported as LicenseRef-MIT-Lucent)",
    "GD": "GD License (was reported as LicenseRef-GD-Graphic-Library)",
}

# Corpus ID -> SPDX text file, where they differ. A full GNU licence text
# cannot say whether a work is licensed "only" under that version or "or any
# later version", so, like the GPL family, the corpus uses the version-only
# identifier. The text is the same for both.
SPDX_TEXT_SOURCE = {
    "GFDL-1.2": "GFDL-1.2-only",
    "GFDL-1.3": "GFDL-1.3-only",
}

# Layouts that appear in the wild without the rest of the official text, cut
# from the SPDX text so that they stay traceable:
#   * short GPL-family headers: the "How to apply" notice in the licence
#     appendix without the closing "You should have received a copy..."
#     paragraph (short.txt), or with only its first, granting paragraph
#     (grant.txt), as many projects use it;
#   * the fixed Terms of the Business Source License, which most licensors
#     publish after their own Parameters and without MariaDB's "Covenants of
#     Licensor" section.
# corpus path -> (SPDX text, first words, last words of the excerpt, title)
_SHORT = "First two paragraphs of the official notice in the licence appendix"
_GRANT = "First paragraph of the official notice in the licence appendix"
EXCERPTS = {
    "Header/GPL-2.0/short.txt": ("GPL-2.0-or-later", "This program is free software;", "Public License for more details.", _SHORT),
    "Header/GPL-3.0/short.txt": ("GPL-3.0-or-later", "This program is free software:", "Public License for more details.", _SHORT),
    "Header/LGPL-2.1/short.txt": ("LGPL-2.1-or-later", "This library is free software;", "Public License for more details.", _SHORT),
    "Header/AGPL-3.0/short.txt": ("AGPL-3.0-or-later", "This program is free software:", "Public License for more details.", _SHORT),
    "Header/GPL-2.0/grant.txt": ("GPL-2.0-or-later", "This program is free software;", "(at your option) any later version.", _GRANT),
    "Header/GPL-3.0/grant.txt": ("GPL-3.0-or-later", "This program is free software:", "(at your option) any later version.", _GRANT),
    "Header/LGPL-2.1/grant.txt": ("LGPL-2.1-or-later", "This library is free software;", "(at your option) any later version.", _GRANT),
    "Header/AGPL-3.0/grant.txt": ("AGPL-3.0-or-later", "This program is free software:", "(at your option) any later version.", _GRANT),
    "License/BUSL-1.1/terms.txt": ("BUSL-1.1", "The Licensor hereby grants you the right to copy", "TITLE.",
                                   "The Terms section alone, as published by licensors after their Parameters"),
}

# The standard license headers of the GNU "-only" identifiers, from the
# standardLicenseHeader field of their SPDX JSON, from "This program is free
# software" on (the placeholder copyright line before it is left out). The
# appendices of the GNU licences only give the "or later" notice; without
# these, the GPL-3.0-only and the AGPL-3.0-only notices were reported as the
# GPL-2.0 notice that names no version (Header/GPL-2.0/k.txt).
# corpus path -> (SPDX ID, title)
SPDX_JSON_URL = "https://raw.githubusercontent.com/spdx/license-list-data/{tag}/json/details/{id}.json"
SPDX_HEADERS = {
    "Header/GPL-2.0/only.txt": ("GPL-2.0-only", "SPDX standard license header of GPL-2.0-only"),
    "Header/GPL-3.0/only.txt": ("GPL-3.0-only", "SPDX standard license header of GPL-3.0-only"),
    "Header/AGPL-3.0/only.txt": ("AGPL-3.0-only", "SPDX standard license header of AGPL-3.0-only"),
}

# SPDX texts added next to an inherited text that is one project's copy of
# the license, with words of its own (NCL: the preface of pffft; hdparm: a
# note on apt.c; Bitstream-Vera: a summary from a font package), or an older
# version of it (Info-ZIP, 2005). The license itself was not found without
# those words.
# corpus path -> (SPDX ID, title)
SPDX_VARIANTS = {
    "License/NCL/spdx.txt": ("NCL", "NCL Source Code License, SPDX text"),
    "License/hdparm/spdx.txt": ("hdparm", "hdparm License, SPDX text"),
    "License/Bitstream-Vera/spdx.txt": ("Bitstream-Vera", "Bitstream Vera Font License, SPDX text"),
    "License/Info-ZIP/spdx.txt": ("Info-ZIP", "Info-ZIP License, SPDX text (Copyright 1990-2009)"),
}

# Official texts that are only fetched from choosealicense.com because their
# publisher cannot be reached by a client that verifies TLS certificates
# (cecill.info serves an incomplete certificate chain). choosealicense.com
# publishes the official text unchanged; replace the source once the
# publisher is reachable. Front matter is stripped.
CHOOSEALICENSE_URL = "https://raw.githubusercontent.com/github/choosealicense.com/gh-pages/_licenses/{key}.txt"
CHOOSEALICENSE = {
    "License/CECILL-2.1/license.fr.txt": ("cecill-2.1", "CECILL-2.1", "CeCILL v2.1 (French original)"),
}

# Texts that are not on the SPDX License List, from their publisher at a
# pinned commit. Only texts whose publisher allows copying the text itself
# belong here: most model licenses only allow passing the text on with the
# model, so they are identified by hash instead (docs/model-licenses.md,
# "Which texts the binary holds").
# corpus path -> (URL, corpus name, title, source, basis for copying)
# A title that says a text is not on the SPDX License List names SPDX_TAG:
# look at the list again when the tag changes.
OPENMDW_COMMIT = "b26b32b34ad2edcc29a7707abb68dcfb25a538c1"
PUBLISHER = {
    "License/LicenseRef-OpenMDW-1.1/license.txt": (
        f"https://raw.githubusercontent.com/OpenMDW/OpenMDW/{OPENMDW_COMMIT}/1.1/LICENSE.OpenMDW-1.1",
        "LicenseRef-OpenMDW-1.1",
        f"OpenMDW License Agreement, version 1.1 (not on SPDX License List {SPDX_TAG.lstrip('v')})",
        f"OpenMDW (github.com/OpenMDW/OpenMDW), commit {OPENMDW_COMMIT[:12]}",
        "README.md of the same commit: \"The OpenMDW license text is made available for use, "
        "modification and redistribution without restriction\"",
    ),
}

EUPL_CELEX = "32017D0863"
CELLAR_URL = "https://publications.europa.eu/resource/celex/" + EUPL_CELEX
# ISO 639-1 code used in file names -> ISO 639-2/B code Cellar negotiates on.
# Irish was not published for this decision.
EUPL_LANGUAGES = {
    "bg": "bul", "cs": "ces", "da": "dan", "de": "deu", "el": "ell",
    "es": "spa", "et": "est", "fi": "fin", "fr": "fra", "hr": "hrv",
    "hu": "hun", "it": "ita", "lt": "lit", "lv": "lav", "mt": "mlt",
    "nl": "nld", "pl": "pol", "pt": "por", "ro": "ron", "sk": "slk",
    "sl": "slv", "sv": "swe",
}

# Files committed by hand (header templates). Listed so provenance is complete.
HAND_WRITTEN = {
    "Header/EUPL-1.1/header.txt": "Long-form EUPL notice (community convention modelled on the Apache-2.0 notice), version 1.1.",
    "Header/EUPL-1.2/header.txt": "Long-form EUPL notice (community convention modelled on the Apache-2.0 notice), version 1.2.",
    "Header/Apache-2.0/openssl.txt": "Apache-2.0 notice used in OpenSSL 3.x source files, which point to the LICENSE file and openssl.org.",
    "Header/MIT/license-file.txt": "One-line MIT notice that points to the LICENSE file in the root of the source tree (used across Meta's open source projects).",
}


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):  # noqa: D401
        return None


_opener = urllib.request.build_opener(_NoRedirect)


def http_get(url: str, headers: dict[str, str] | None = None, hops: int = 5) -> bytes:
    """GET url, following redirects ourselves and retrying when rate-limited.

    Cellar redirects to plain http:// URLs; those are upgraded to https://,
    which the Publications Office serves identically.

    The retry is the one of http_get in
    scripts/licensetype/build_license_types.py: up to five more tries on
    HTTP 429, 500, 502, 503 and 504, waiting as long as Retry-After says.
    """
    retries = 0
    while hops > 0:
        req = urllib.request.Request(url, headers={"User-Agent": "license-corpus-fetch", **(headers or {})})
        try:
            with _opener.open(req, timeout=60) as resp:
                return resp.read()
        except urllib.error.HTTPError as err:
            if err.code in (301, 302, 303, 307, 308) and err.headers.get("Location"):
                url = err.headers["Location"].replace("http://", "https://", 1)
                hops -= 1
                continue
            if err.code not in (429, 500, 502, 503, 504) or retries == 5:
                raise
            delay = int(err.headers.get("Retry-After") or 0) or 2 ** (retries + 2)
            print(f"{url}: HTTP {err.code}, retrying in {delay}s", file=sys.stderr)
            time.sleep(delay)
            retries += 1
    raise RuntimeError(f"too many redirects for {url}")


class _Paragraphs(HTMLParser):
    """Collect the block-level text of an Official Journal XHTML document."""

    BLOCK = {"p", "div", "td", "tr", "li", "h1", "h2", "h3", "h4", "br", "table"}

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.out: list[str] = []
        self._buf: list[str] = []
        self._skip = 0

    def handle_starttag(self, tag, attrs):
        if tag in ("script", "style", "head"):
            self._skip += 1
        if tag in self.BLOCK:
            self._flush()

    def handle_endtag(self, tag):
        if tag in ("script", "style", "head"):
            self._skip -= 1
        if tag in self.BLOCK:
            self._flush()

    def handle_data(self, data):
        if not self._skip:
            self._buf.append(data)

    def _flush(self):
        text = " ".join("".join(self._buf).split())
        if text:
            self.out.append(text)
        self._buf = []


_LIST_MARKER = re.compile(r"^(—|-|–|\(?[a-z0-9]{1,3}[.)])$")


def eupl_annex(xhtml: str) -> str:
    """Return the EUPL licence text (the Annex) from the decision's XHTML.

    The Annex starts with the licence title, the paragraph right before the
    'EUPL © the European Union 2007, 2016' line, and runs to the end of the
    document. List markers set in their own table cell are joined to the text
    that follows them.
    """
    parser = _Paragraphs()
    parser.feed(xhtml)
    parser._flush()
    paras = parser.out
    start = next(i for i, p in enumerate(paras) if re.match(r"^EUPL\s*©", p)) - 1
    out, pending = [], None
    for p in paras[start:]:
        if _LIST_MARKER.match(p):
            pending = p
            continue
        out.append(f"{pending} {p}" if pending else p)
        pending = None
    return "\n\n".join(out) + "\n"


def excerpt(text: str, first: str, last: str) -> str:
    """Return the paragraphs of text from the one starting with first to the
    one ending with last, re-flowed to one paragraph per line."""
    text = re.sub(r"[ \t]+", " ", text)
    start = text.index(first)
    end = text.index(last, start) + len(last)
    paragraphs = [" ".join(p.split()) for p in re.split(r"\n\s*\n", text[start:end])]
    return "\n\n".join(p for p in paragraphs if p) + "\n"


def collect() -> dict[str, tuple[bytes, dict]]:
    """Download every managed text. Returns {asset path: (bytes, metadata)}."""
    files: dict[str, tuple[bytes, dict]] = {}
    for spdx_id, title in SPDX_IDS.items():
        url = SPDX_TEXT_URL.format(tag=SPDX_TAG, id=SPDX_TEXT_SOURCE.get(spdx_id, spdx_id))
        print(f"  SPDX {spdx_id}", file=sys.stderr)
        files[f"License/{spdx_id}/license.txt"] = (
            http_get(url),
            {"spdx_id": spdx_id, "title": title, "source": f"SPDX License List {SPDX_TAG}", "url": url},
        )
    for path, (spdx_id, title) in SPDX_VARIANTS.items():
        url = SPDX_TEXT_URL.format(tag=SPDX_TAG, id=spdx_id)
        print(f"  SPDX {spdx_id} ({path})", file=sys.stderr)
        files[path] = (
            http_get(url),
            {"spdx_id": spdx_id, "title": title, "source": f"SPDX License List {SPDX_TAG}", "url": url},
        )
    for path, (spdx_id, title) in SPDX_HEADERS.items():
        url = SPDX_JSON_URL.format(tag=SPDX_TAG, id=spdx_id)
        print(f"  SPDX header {spdx_id}", file=sys.stderr)
        header = json.loads(http_get(url))["standardLicenseHeader"]
        start = header.index("This program is free software")
        files[path] = (
            header[start:].strip().encode("utf-8") + b"\n",
            {
                "spdx_id": path.split("/")[1],
                "title": title,
                "source": f"SPDX License List {SPDX_TAG}, standardLicenseHeader of {spdx_id}",
                "url": url,
            },
        )
    for iso1, iso2 in EUPL_LANGUAGES.items():
        print(f"  EUPL-1.2 [{iso1}]", file=sys.stderr)
        xhtml = http_get(CELLAR_URL, {"Accept": "application/xhtml+xml", "Accept-Language": iso2})
        files[f"License/EUPL-1.2/license.{iso1}.txt"] = (
            eupl_annex(xhtml.decode("utf-8")).encode("utf-8"),
            {
                "spdx_id": "EUPL-1.2",
                "title": f"European Union Public Licence 1.2 ({iso1})",
                "language": iso1,
                "source": "Official Journal of the EU, L 128, 19.5.2017, Annex to Decision (EU) 2017/863 (CELEX 32017D0863)",
                "url": f"{CELLAR_URL} (Accept-Language: {iso2})",
            },
        )
    for path, (source_id, first, last, title) in EXCERPTS.items():
        url = SPDX_TEXT_URL.format(tag=SPDX_TAG, id=source_id)
        print(f"  excerpt {path}", file=sys.stderr)
        files[path] = (
            excerpt(http_get(url).decode("utf-8"), first, last).encode("utf-8"),
            {
                "spdx_id": path.split("/")[1],
                "title": title,
                "source": f"SPDX License List {SPDX_TAG}, excerpt of {source_id}",
                "url": url,
            },
        )
    for path, (key, spdx_id, title) in CHOOSEALICENSE.items():
        url = CHOOSEALICENSE_URL.format(key=key)
        print(f"  choosealicense {key}", file=sys.stderr)
        raw = http_get(url).decode("utf-8")
        front, sep, body = raw.partition("\n---\n")
        if not raw.startswith("---") or not sep:
            raise ValueError(f"{url}: no front matter")
        files[path] = (
            body.strip("\n").encode("utf-8") + b"\n",
            {
                "spdx_id": spdx_id,
                "title": title,
                "language": "fr",
                "source": "choosealicense.com (github/choosealicense.com), copy of the official text; cecill.info is not reachable with TLS verification",
                "url": url,
            },
        )
    for path, (url, name, title, source, basis) in PUBLISHER.items():
        print(f"  publisher {name}", file=sys.stderr)
        files[path] = (
            http_get(url),
            {"spdx_id": name, "title": title, "source": source, "url": url, "copying": basis},
        )
    return files


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true",
                    help="compare the sources and the committed files with provenance.json instead of writing")
    args = ap.parse_args()

    print("Downloading corpus sources...", file=sys.stderr)
    files = collect()

    if args.check:
        recorded = {e["path"]: e["sha256"] for e in json.loads(PROVENANCE.read_text(encoding="utf-8"))["files"]}
        drift = [p for p, (data, _) in files.items() if recorded.get(p) != sha256(data)]
        for p in drift:
            print(f"DRIFT {p}: upstream differs from provenance.json", file=sys.stderr)
        print(f"{len(files) - len(drift)}/{len(files)} files match provenance.json", file=sys.stderr)
        # The committed files, the hand-written ones too: a text edited after
        # it was fetched no longer is what provenance.json says it is.
        edited = []
        for p, want in sorted(recorded.items()):
            target = CORPUS / p
            if not target.is_file():
                edited.append(p)
                print(f"MISSING {p}: recorded in provenance.json, not in the corpus", file=sys.stderr)
            elif sha256(target.read_bytes()) != want:
                edited.append(p)
                print(f"EDITED {p}: the committed file differs from provenance.json", file=sys.stderr)
        unrecorded = sorted(set(HAND_WRITTEN) - set(recorded))
        for p in unrecorded:
            print(f"UNRECORDED {p}: listed in HAND_WRITTEN, not in provenance.json", file=sys.stderr)
        print(f"{len(recorded) - len(edited)}/{len(recorded)} committed files match provenance.json", file=sys.stderr)
        return 1 if drift or edited or unrecorded else 0

    entries = []
    for path, (data, meta) in sorted(files.items()):
        target = CORPUS / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)
        entries.append({"path": path, "sha256": sha256(data), **meta})
    for path, note in sorted(HAND_WRITTEN.items()):
        data = (CORPUS / path).read_bytes()
        entries.append({"path": path, "sha256": sha256(data), "source": "hand-written", "note": note})

    PROVENANCE.write_text(json.dumps({
        "generated_by": "scripts/corpus/fetch_corpus.py",
        "generated_at": dt.date.today().isoformat(),
        "spdx_license_list_tag": SPDX_TAG,
        "note": "Only the files added by this fork are listed. Texts inherited from google/licenseclassifier are not tracked here.",
        "files": entries,
    }, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"Wrote {len(files)} files and {PROVENANCE.relative_to(ROOT)}", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
