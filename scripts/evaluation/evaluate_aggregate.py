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

"""Measure how reliable license detection is across an aggregated product.

An aggregated product is made of components: the npm packages in a
node_modules tree, or the Go modules compiled into a binary. For each
component this script compares up to four independent sources:

  declared   what the component's manifest says (npm package.json "license");
             Go modules declare nothing;
  detected   the license texts identify_license finds in the component's
             root license files (LICENSE, COPYING, LICENSE-MIT, ...);
  reference  the license texts a second detector finds in the same files
             (optional; scripts/evaluation/lcref runs google/licensecheck, the engine
             of pkg.go.dev);
  tags       SPDX-License-Identifier tags in the component's files.

It writes a Markdown report with the agreement between the sources, the
license inventory of the product by license type, the licenses found outside
the license files (bundled code, notices, test data), and every component
where the sources disagree, and a JSON file with one record per component.

With --shipped, a list of the files that end up in the product (for Go, the
files compiled into the binary, from go list), the licenses and tags found
outside the license files are split into those in shipped files and those in
files that are not shipped (tests, test data, examples, documentation).

Usage
  identify_license -headers -json scan.json node_modules
  scripts/evaluation/evaluate_aggregate.py npm node_modules --list-components | scripts/evaluation/lcref/lcref > ref.jsonl
  scripts/evaluation/evaluate_aggregate.py npm node_modules --scan scan.json --reference ref.jsonl \\
      --report report.md --records components.json

  go list -deps -f '{{with .Module}}{{.Path}}@{{.Version}}{{"\\t"}}{{.Dir}}{{end}}' ./cmd/app | sort -u > modules.tsv
  go list -deps -f '{{if .Module}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\\n"}}{{end}}{{range .CgoFiles}}{{$d}}/{{.}}{{"\\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\\n"}}{{end}}{{end}}' ./cmd/app > shipped.txt
  cut -f2 modules.tsv | xargs identify_license -headers -json scan.json
  scripts/evaluation/evaluate_aggregate.py go modules.tsv --list-components | scripts/evaluation/lcref/lcref > ref.jsonl
  scripts/evaluation/evaluate_aggregate.py go modules.tsv --scan scan.json --reference ref.jsonl --shipped shipped.txt \\
      --report report.md

scripts/evaluation/lcref is a separate Go module (it depends on google/licensecheck,
which this module does not): build it with
  (cd scripts/evaluation/lcref && go build -o lcref .)

Only the Python standard library is used. Nothing in the product is run:
manifests are read as JSON.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from collections import Counter, defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]

# The types, from least to most restrictive. Keep the same as
# licensetype.Types in licensetype/licensetype.go: the order decides the type
# of an expression. load_types stops the script when licenses.json has a type
# that is not in this list.
TYPES = ["public-domain", "permissive", "weak-copyleft", "strong-copyleft", "network-copyleft",
         "source-available", "non-commercial", "free-restricted", "proprietary-free", "commercial",
         "patent-license", "cla", "unknown"]
# Keep the same as Type.Copyleft in licensetype/licensetype.go.
COPYLEFT = {"weak-copyleft", "strong-copyleft", "network-copyleft"}

# The license files of a component: at its root, named LICENSE, LICENCE,
# COPYING or UNLICENSE with any extension or suffix (LICENSE.md,
# LICENSE-MIT, COPYING.LESSER), or <something>-LICENSE (MIT-LICENSE.txt).
# Keep the same as licenseFile in scripts/evaluation/lcref/main.go: both
# detectors must read the same files.
LICENSE_FILE = re.compile(r"(?i)^(un)?licen[cs]e([-._].*)?$|^copying([-._].*)?$|^[a-z0-9]+[-_.]licen[cs]e(\.[a-z]+)?$")


# --- license data and expressions ----------------------------------------

def load_types() -> tuple[dict[str, dict], dict[str, dict]]:
    data = json.loads((ROOT / "licensetype" / "licenses.json").read_text(encoding="utf-8"))
    entries = data["licenses"] + data.get("exceptions", [])
    new = sorted({e["type"] for e in entries} - set(TYPES))
    if new:
        raise SystemExit(f"licensetype/licenses.json has types that TYPES in {Path(__file__).name} lacks: "
                         f"{', '.join(new)}. Add them in the order of licensetype.Types.")
    return ({e["id"].lower(): e for e in data["licenses"]},
            {e["id"].lower(): e for e in data.get("exceptions", [])})


LICENSES, EXCEPTIONS = load_types()


def parse(expr: str):
    """Parse an SPDX expression into ("OR"|"AND", [terms]) or ("LIC", id, exception)."""
    toks = re.findall(r"\(|\)|[^\s()]+", expr)
    pos = 0

    def peek():
        return toks[pos] if pos < len(toks) else None

    def take():
        nonlocal pos
        pos += 1
        return toks[pos - 1]

    def compound(op, nxt):
        terms = [nxt()]
        while peek() in (op, op.lower()):
            take()
            terms.append(nxt())
        return terms[0] if len(terms) == 1 else (op, terms)

    def term():
        t = peek()
        if t is None or t == ")" or t.upper() in ("AND", "OR", "WITH"):
            raise ValueError(f"license expected at {t!r}")
        take()
        if t == "(":
            e = compound("OR", lambda: compound("AND", term))
            if take_if(")") is None:
                raise ValueError("missing )")
            return e
        exc = None
        if peek() in ("WITH", "with"):
            take()
            exc = take() if peek() not in (None, "(", ")") else None
            if exc is None:
                raise ValueError("WITH without an exception")
        return ("LIC", t, exc)

    def take_if(v):
        if peek() == v:
            return take()
        return None

    if not toks:
        raise ValueError("empty")
    e = compound("OR", lambda: compound("AND", term))
    if pos != len(toks):
        raise ValueError(f"unexpected {toks[pos]!r}")
    return e


def leaves(e) -> list[str]:
    if e[0] == "LIC":
        return [e[1]]
    return [x for t in e[1] for x in leaves(t)]


def lookup(lic_id: str) -> dict | None:
    """licensetype.Lookup: the identifier as it is, then without a "+"."""
    i = lic_id.lower()
    return LICENSES.get(i) or LICENSES.get(i.rstrip("+"))


def license_type(lic_id: str, exc: str | None = None) -> str:
    entry = lookup(lic_id)
    t = entry["type"] if entry else "unknown"
    # An exception can relax copyleft. It changes nothing else: it cannot
    # lift a non-commercial restriction or make an unknown license known.
    x = EXCEPTIONS.get((exc or "").lower()) if t in COPYLEFT else None
    if x and x["type"] != "unknown" and TYPES.index(x["type"]) < TYPES.index(t):
        t = x["type"]
    return t


def expr_type(e) -> str:
    """The rules of spdx.Expression.Type; keep the two the same. OR takes
    the least restrictive choice and AND the most restrictive. WITH, for a
    copyleft license, takes the less restrictive of license and exception."""
    if e[0] == "LIC":
        return license_type(e[1], e[2])
    types = [expr_type(t) for t in e[1]]
    pick = min if e[0] == "OR" else max
    return pick(types, key=TYPES.index)


def valid_id(i: str) -> bool:
    if "LicenseRef-" in i:
        return True
    entry = lookup(i)
    return bool(entry and entry.get("spdx"))


def canon(i: str) -> str:
    """Compare licenses without their version-range spelling: GPL-2.0,
    GPL-2.0-only, GPL-2.0-or-later and GPL-2.0+ are one license text."""
    i = i.lower().rstrip("+")
    for suffix in ("-only", "-or-later"):
        if i.endswith(suffix):
            i = i[: -len(suffix)]
    return i


# --- components -----------------------------------------------------------

def npm_components(node_modules: Path) -> list[dict]:
    comps = []
    # identify_license reports absolute paths.
    for dirpath, dirnames, filenames in os.walk(node_modules.resolve()):
        d = Path(dirpath)
        parent = d.parent.name if not d.parent.name.startswith("@") else d.parent.parent.name
        if "package.json" in filenames and parent == "node_modules" and not d.name.startswith("."):
            try:
                pkg = json.loads((d / "package.json").read_text(encoding="utf-8", errors="replace"))
            except json.JSONDecodeError:
                pkg = {}
            name = f"{pkg.get('name') or d.name}@{pkg.get('version', '?')}"
            comps.append({"name": name, "root": str(d), "declared": declared_npm(pkg)})
        dirnames[:] = [x for x in dirnames if x != ".bin"]
    return comps


def declared_npm(pkg: dict) -> str | None:
    lic = pkg.get("license")
    if isinstance(lic, dict):
        lic = lic.get("type")
    if not lic and isinstance(pkg.get("licenses"), list):
        types = [x.get("type") if isinstance(x, dict) else x for x in pkg["licenses"]]
        types = [t for t in types if isinstance(t, str) and t]
        lic = " OR ".join(types) if types else None
    return lic if isinstance(lic, str) and lic.strip() else None


def go_components(modules_tsv: Path) -> list[dict]:
    comps = []
    for line in modules_tsv.read_text(encoding="utf-8").splitlines():
        parts = line.split("\t")
        if len(parts) == 2:  # path@version <TAB> dir
            name, d = parts
        elif len(parts) == 3:  # path <TAB> version <TAB> dir
            name, d = f"{parts[0]}@{parts[1]}" if parts[1] else parts[0], parts[2]
        else:
            continue
        comps.append({"name": name.rstrip("@"), "root": str(Path(d).resolve()), "declared": None})
    return comps


# --- evaluation -------------------------------------------------------------

def load_scan(path: Path) -> dict[str, list[dict]]:
    by_file = {}
    for f in json.loads(path.read_text(encoding="utf-8")):
        by_file[f["Filepath"]] = f["Classifications"]
    return by_file


def load_reference(path: Path | None) -> dict[str, dict[str, list[str]]]:
    ref: dict[str, dict[str, list[str]]] = defaultdict(dict)
    if path:
        for line in path.read_text(encoding="utf-8").splitlines():
            if line.strip():
                r = json.loads(line)
                ref[r["component"]][r["file"]] = r.get("ids") or []
    return ref


def compare(a: set[str], b: set[str]) -> str:
    if not a and not b:
        return "neither"
    if not a:
        return "second only"
    if not b:
        return "first only"
    if a == b:
        return "agree"
    if a < b:
        return "subset"
    if a > b:
        return "superset"
    return "overlap" if a & b else "conflict"


def load_shipped(path: Path | None) -> set[str] | None:
    if not path:
        return None
    return {str(Path(line.strip()).resolve()) for line in path.read_text(encoding="utf-8").splitlines() if line.strip()}


def count_files(comps: list[dict]) -> dict[str, int]:
    """The number of files in each component, not counting the components
    nested in it (node_modules)."""
    roots = {c["root"] for c in comps}
    out = {}
    for c in comps:
        n = 0
        for dirpath, dirnames, filenames in os.walk(c["root"]):
            dirnames[:] = [d for d in dirnames if d != "node_modules" and os.path.join(dirpath, d) not in roots]
            n += len(filenames)
        out[c["name"]] = n
    return out


def evaluate(comps: list[dict], scan: dict[str, list[dict]], ref, shipped: set[str] | None = None) -> list[dict]:
    roots = sorted((c["root"].rstrip("/") + "/" for c in comps), key=len, reverse=True)
    by_root = {c["root"].rstrip("/") + "/": c for c in comps}
    for c in comps:
        c.update(files=[], tags=[], embedded=Counter(), outside=[])
    for path, cls in scan.items():
        owner = next((r for r in roots if path.startswith(r)), None)
        if owner:
            by_root[owner]["files"].append((path, cls))

    out = []
    for c in comps:
        root = Path(c["root"])
        try:
            license_files = sorted(str(root / n) for n in os.listdir(root)
                                   if LICENSE_FILE.match(n) and (root / n).is_file())
        except OSError:
            license_files = []
        detected: dict[str, float] = {}
        for path, cls in c["files"]:
            for m in cls:
                in_product = None if shipped is None else path in shipped
                if m["MatchType"] == "Tag":
                    c["tags"].append({"file": path, "line": m["StartLine"], "expression": m["Name"],
                                      "type": m.get("Type") or "unknown",
                                      "problems": m.get("Problems") or [], "shipped": in_product})
                elif m["MatchType"] in ("License", "Header"):
                    if path in license_files:
                        detected[m["Name"]] = max(detected.get(m["Name"], 0), m["Confidence"])
                    else:
                        c["embedded"][m["Name"]] += 1
                        c["outside"].append({"file": os.path.relpath(path, root), "license": m["Name"],
                                             "type": license_type(m["Name"]), "match": m["MatchType"],
                                             "confidence": round(m["Confidence"], 3), "shipped": in_product})
        reference = sorted({i for f in license_files for i in ref.get(c["name"], {}).get(f, [])})

        decl, decl_tree, decl_status = c["declared"], None, "none"
        if decl:
            if decl.upper() == "UNLICENSED":
                decl_status = "unlicensed"
            elif decl.upper().startswith("SEE LICEN"):
                decl_status = "see file"
            else:
                try:
                    decl_tree = parse(decl.strip())
                    decl_status = "valid" if all(valid_id(i) for i in leaves(decl_tree)) else "not SPDX"
                except ValueError:
                    decl_status = "not SPDX"
        decl_ids = {canon(i) for i in leaves(decl_tree)} if decl_tree else set()
        det_ids = {canon(i) for i in detected}
        ref_ids = {canon(i) for i in reference}

        # The license concluded for the component: the declared expression
        # when the license texts found are consistent with it, otherwise the
        # texts found (all of them apply), otherwise what was declared.
        if detected and decl_tree and det_ids <= decl_ids:
            concluded, source = decl.strip(), "declared, texts consistent"
        elif detected:
            concluded, source = " AND ".join(sorted(detected)), "license texts"
        elif decl_tree:
            concluded, source = decl.strip(), "declared only"
        else:
            concluded, source = None, "none"
        try:
            ctype = expr_type(parse(concluded)) if concluded else "unknown"
        except ValueError:
            ctype = "unknown"

        out.append({
            "component": c["name"], "root": c["root"],
            "declared": decl, "declared_status": decl_status,
            "license_files": [os.path.relpath(f, root) for f in license_files],
            "detected": {k: round(v, 3) for k, v in sorted(detected.items())},
            "reference": reference,
            "tags": c["tags"],
            "embedded": dict(c["embedded"]),
            "outside": c["outside"],
            "shipped_files": None if shipped is None else sum(1 for p in shipped if p.startswith(c["root"].rstrip("/") + "/")),
            "declared_vs_detected": compare(decl_ids, det_ids) if decl_tree else None,
            "detected_vs_reference": compare(det_ids, ref_ids) if ref else None,
            "declared_vs_reference": compare(decl_ids, ref_ids) if ref and decl_tree else None,
            "concluded": concluded, "concluded_source": source, "type": ctype,
        })
    return out


# --- report ------------------------------------------------------------------

def pct(n: int, d: int) -> str:
    return f"{n} ({100 * n / d:.0f} %)" if d else "0"


def report(records: list[dict], title: str, files: dict[str, int] | None = None) -> str:
    n = len(records)
    md = [f"## {title}", ""]
    with_file = [r for r in records if r["license_files"]]
    det = [r for r in with_file if r["detected"]]
    md += [f"- Components: **{n}**"]
    if files:
        md.append(f"- Files: {sum(files.values())}")
    shipped = records and records[0]["shipped_files"] is not None
    if shipped and files:
        md.append(f"- Files that are shipped (compiled into the product): "
                  f"{pct(sum(r['shipped_files'] for r in records), sum(files.values()))}")
    md += [
        f"- With a license file at the root: {pct(len(with_file), n)}",
        f"- License file recognised by identify_license: {pct(len(det), len(with_file))} of those",
        f"- With SPDX-License-Identifier tags in their files: {pct(sum(1 for r in records if r['tags']), n)}",
    ]
    if shipped:
        md.append(f"  - in shipped files: {pct(sum(1 for r in records if any(t['shipped'] for t in r['tags'])), n)}")
    md.append(f"- With license texts or headers in other files (bundled code, notices, test data): "
              f"{pct(sum(1 for r in records if r['embedded']), n)}")
    if shipped:
        md.append(f"  - in shipped files: {pct(sum(1 for r in records if any(o['shipped'] for o in r['outside'])), n)}")
    md.append("")
    for key, first, second in (("declared_vs_detected", "declared", "identify_license"),
                               ("detected_vs_reference", "identify_license", "licensecheck"),
                               ("declared_vs_reference", "declared", "licensecheck")):
        vals = Counter(r[key] for r in records if r[key] is not None)
        if not vals:
            continue
        total = sum(vals.values())
        md += [f"**{first} vs {second}** ({total} components)", "", "| Result | Components |", "| --- | ---: |"]
        labels = {"agree": "same licenses", "subset": f"{second} found more licenses",
                  "superset": f"{second} found fewer licenses", "overlap": "partly the same",
                  "conflict": "different licenses", "first only": f"only {first} has a license",
                  "second only": f"only {second} has a license", "neither": "neither has a license"}
        for k in ("agree", "subset", "superset", "overlap", "conflict", "first only", "second only", "neither"):
            if vals.get(k):
                md.append(f"| {labels[k]} | {pct(vals[k], total)} |")
        md.append("")
    status = Counter(r["declared_status"] for r in records)
    if any(k != "none" for k in status):
        md += ["**Declared licenses**: " + ", ".join(f"{k} {v}" for k, v in status.most_common()), ""]

    md += ["**Inventory by license type** (concluded license of each component)", "",
           "| Type | Components | Licenses |", "| --- | ---: | --- |"]
    by_type = defaultdict(list)
    for r in records:
        by_type[r["type"]].append(r)
    for t in TYPES:
        if by_type[t]:
            lic = Counter(r["concluded"] or "none" for r in by_type[t]).most_common(6)
            md.append(f"| {t} | {len(by_type[t])} | " + ", ".join(f"`{k}` {v}" for k, v in lic) + " |")
    md.append("")
    notable = [r for r in records if r["type"] not in ("public-domain", "permissive")]
    if notable:
        md += ["**Components that are not permissive or public domain**", "",
               "| Component | Concluded | Type | Evidence |", "| --- | --- | --- | --- |"]
        for r in sorted(notable, key=lambda r: (TYPES.index(r["type"]), r["component"])):
            md.append(f"| `{r['component']}` | `{r['concluded']}` | {r['type']} | {evidence(r)} |")
        md.append("")
    md += outside_tables(records, shipped)
    disagree = [r for r in records if r["declared_vs_detected"] in ("conflict", "overlap", "subset", "superset")
                or r["detected_vs_reference"] in ("conflict", "overlap", "subset", "superset", "first only", "second only")
                or (r["license_files"] and not r["detected"])]
    if disagree:
        md += ["**Components where the sources disagree or a license file is not recognised**", "",
               "| Component | Declared | identify_license | licensecheck | License files |",
               "| --- | --- | --- | --- | --- |"]
        for r in sorted(disagree, key=lambda r: r["component"]):
            md.append(f"| `{r['component']}` | `{r['declared']}` | {', '.join(r['detected']) or '—'} | "
                      f"{', '.join(r['reference']) or '—'} | {', '.join(r['license_files']) or '—'} |")
        md.append("")
    return "\n".join(md) + "\n"


def outside_tables(records: list[dict], shipped: bool) -> list[str]:
    """Licenses found outside the root license files, by license, and the
    files with a license that is not permissive or public domain, or a tag
    whose type is not."""
    found = [(r, o) for r in records for o in r["outside"]]
    if not found:
        return []
    md = ["**Licenses found outside the root license files** (texts and headers in other files)", ""]
    head = "| License | Type | Files | Components |"
    rule = "| --- | --- | ---: | ---: |"
    if shipped:
        head, rule = head + " Shipped files |", rule + " ---: |"
    md += [head, rule]
    by_lic = defaultdict(list)
    for r, o in found:
        by_lic[o["license"]].append((r, o))
    for lic, items in sorted(by_lic.items(), key=lambda kv: (TYPES.index(kv[1][0][1]["type"]), -len(kv[1]), kv[0])):
        row = f"| `{lic}` | {items[0][1]['type']} | {len(items)} | {len({r['component'] for r, _ in items})} |"
        if shipped:
            row += f" {sum(1 for _, o in items if o['shipped'])} |"
        md.append(row)
    md.append("")
    notable = [(r, o["file"], o["license"], o["type"], o["shipped"]) for r, o in found
               if o["type"] not in ("public-domain", "permissive")]
    notable += [(r, os.path.relpath(t["file"], r["root"]), "tag " + t["expression"], t["type"], t["shipped"])
                for r in records for t in r["tags"] if t["type"] not in ("public-domain", "permissive")]
    if notable:
        md += ["**Files with a license that is not permissive or public domain, outside the license files**", ""]
        head = "| Component | File | License | Type |" + (" Shipped |" if shipped else "")
        rule = "| --- | --- | --- | --- |" + (" --- |" if shipped else "")
        md += [head, rule]
        seen = set()
        for r, f, lic, t, sh in sorted(notable, key=lambda x: (x[0]["component"], x[1])):
            if (r["component"], f, lic) in seen:
                continue
            seen.add((r["component"], f, lic))
            row = f"| `{r['component']}` | `{f}` | `{lic}` | {t} |"
            if shipped:
                row += " yes |" if sh else " no |"
            md.append(row)
        md.append("")
    return md


def evidence(r: dict) -> str:
    parts = []
    if r["declared"]:
        parts.append(f"declared `{r['declared']}`")
    if r["detected"]:
        parts.append("texts " + ", ".join(f"{k} {v:.2f}" for k, v in r["detected"].items()))
    if r["tags"]:
        parts.append("tags " + ", ".join(sorted({t['expression'] for t in r["tags"]})))
    return "; ".join(parts) or "—"


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("ecosystem", choices=["npm", "go"])
    ap.add_argument("source", type=Path, help="node_modules directory (npm) or modules.tsv (go)")
    ap.add_argument("--list-components", action="store_true", help="print 'component<TAB>root' lines and exit")
    ap.add_argument("--scan", type=Path, help="identify_license -json output for the product")
    ap.add_argument("--reference", type=Path, help="JSON lines from scripts/evaluation/lcref")
    ap.add_argument("--shipped", type=Path, help="the files that end up in the product, one path per line")
    ap.add_argument("--report", type=Path, help="write the Markdown report here")
    ap.add_argument("--records", type=Path, help="write one JSON record per component here")
    ap.add_argument("--title", default=None)
    args = ap.parse_args()

    comps = npm_components(args.source) if args.ecosystem == "npm" else go_components(args.source)
    if args.list_components:
        for c in comps:
            print(f"{c['name']}\t{c['root']}")
        return 0
    if not args.scan:
        ap.error("--scan is required")
    records = evaluate(comps, load_scan(args.scan), load_reference(args.reference), load_shipped(args.shipped))
    md = report(records, args.title or f"{args.ecosystem}: {args.source}", count_files(comps))
    if args.report:
        args.report.write_text(md, encoding="utf-8")
    if args.records:
        args.records.write_text(json.dumps(records, indent=1) + "\n", encoding="utf-8")
    print(md)
    return 0


if __name__ == "__main__":
    sys.exit(main())
