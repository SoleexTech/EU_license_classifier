#!/usr/bin/env python3
"""Build the README banner and diagrams in the project's brand colours.

    scripts/build_brand_assets.py            write .github/assets/*.svg
    scripts/build_brand_assets.py --check    exit 1 if a committed file differs

Every image comes in a light and a dark variant, which the README shows with
<picture> and prefers-color-scheme, so it follows the reader's GitHub theme:

    banner-{light,dark}.svg     the README header
    mindmap-{light,dark}.svg    the project at a glance
    flow-{light,dark}.svg       how a scan works, from files to results
    pipeline-{light,dark}.svg   the five-stage pipeline and what this repository covers
    social-preview.svg          1280 x 640 social card (export it to PNG for GitHub)

The colours live in BRAND below, and the labels and numbers in the content
tables, so a change of brand colours or a new count is a one-line edit and a
rebuild. The SVGs use system fonts only (GitHub serves images without web
fonts), and every label is measured against its box with Arial metrics plus
a margin, so a label that would overflow stops the build instead of being
cut off. Only the Python standard library is used.
"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / ".github" / "assets"

SANS = "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'Noto Sans', Helvetica, Arial, sans-serif"
MONO = "ui-monospace, SFMono-Regular, 'SF Mono', Menlo, Consolas, 'Liberation Mono', monospace"

OWNER = "SoleexTech"  # as in NOTICE

# --- brand ------------------------------------------------------------------
#
# Deep navy for structure, amber for what matters (the match, this
# repository's part of the pipeline). Swap these for the official brand
# values and rebuild.

BRAND = {
    "light": dict(
        bg0="#f8fafc", bg1="#eef2ff", border="#d5dcf0",
        ink="#1e1b4b", text="#334155", muted="#64748b",
        card="#ffffff", card_border="#d5dcec", line="#e2e8f0",
        primary="#1e3a8a", on_primary="#ffffff", primary_soft="#e0e7ff",
        accent="#d97706", accent_strong="#b45309", accent_soft="#fef3c7", accent_line="#fbbf24",
        on_accent="#1e1b4b", shadow="#1e1b4b", shadow_opacity="0.08",
        branches=dict(
            amber=("#b45309", "#fef3c7"), indigo=("#4338ca", "#e0e7ff"),
            navy=("#1e3a8a", "#dbeafe"), teal=("#0f766e", "#ccfbf1"),
            violet=("#6d28d9", "#ede9fe"), sky=("#0369a1", "#e0f2fe"),
        ),
    ),
    "dark": dict(
        bg0="#0d1426", bg1="#1a1f45", border="#2a3460",
        ink="#eef2ff", text="#cbd5e1", muted="#94a3b8",
        card="#111a2e", card_border="#2a3556", line="#273449",
        primary="#c7d2fe", on_primary="#1e1b4b", primary_soft="#1e2752",
        accent="#fbbf24", accent_strong="#fcd34d", accent_soft="#3a2a06", accent_line="#d97706",
        on_accent="#1e1b4b", shadow="#000000", shadow_opacity="0.35",
        branches=dict(
            amber=("#fbbf24", "#3a2a06"), indigo=("#a5b4fc", "#23244d"),
            navy=("#93c5fd", "#172554"), teal=("#5eead4", "#0d2f2c"),
            violet=("#c4b5fd", "#2a1d4a"), sky=("#7dd3fc", "#0c2a3d"),
        ),
    ),
}

# --- text measurement -----------------------------------------------------------

# Advance widths of Arial/Helvetica in 1/1000 em. Segoe UI and San Francisco
# are close to these; MARGIN covers the difference and bold text.
_ARIAL = dict(zip(
    " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~",
    [278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278]
    + [556] * 10
    + [278, 278, 584, 584, 584, 556, 1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722,
       778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, 333, 556, 556, 500,
       556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500,
       500, 500, 334, 260, 334, 584],
))
MARGIN = 1.12


def text_width(s: str, size: float, mono: bool = False, bold: bool = False) -> float:
    if mono:
        return len(s) * size * 0.62
    w = sum(_ARIAL.get(c, 600) for c in s) / 1000 * size
    return w * MARGIN * (1.07 if bold else 1)


def fit(s: str, size: float, room: float, mono: bool = False, bold: bool = False) -> str:
    w = text_width(s, size, mono, bold)
    if w > room:
        raise SystemExit(f"label too wide ({w:.0f} > {room:.0f} px): {s!r}")
    return s


def esc(s: str) -> str:
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def text(x, y, s, size, fill, *, mono=False, bold=False, anchor="start", room=None, extra=""):
    if room is not None:
        fit(s, size, room, mono, bold)
    family = MONO if mono else SANS
    weight = ' font-weight="700"' if bold else ""
    return (f'<text x="{x:.0f}" y="{y:.0f}" font-family="{family}" font-size="{size}"{weight} '
            f'text-anchor="{anchor}" fill="{fill}"{extra}>{esc(s)}</text>')


def svg(width, height, title, desc, body, p):
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" role="img" aria-labelledby="title desc">
<title id="title">{esc(title)}</title>
<desc id="desc">{esc(desc)}</desc>
<defs>
  <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="{p["bg0"]}"/>
    <stop offset="1" stop-color="{p["bg1"]}"/>
  </linearGradient>
  <filter id="shadow" x="-10%" y="-10%" width="120%" height="130%">
    <feDropShadow dx="0" dy="2" stdDeviation="3" flood-color="{p["shadow"]}" flood-opacity="{p["shadow_opacity"]}"/>
  </filter>
  <marker id="arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
    <path d="M0 0 L10 5 L0 10 Z" fill="{p["muted"]}"/>
  </marker>
  <marker id="arrow-accent" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
    <path d="M0 0 L10 5 L0 10 Z" fill="{p["accent"]}"/>
  </marker>
</defs>
<rect x="1" y="1" width="{width - 2}" height="{height - 2}" rx="20" fill="url(#bg)" stroke="{p["border"]}" stroke-width="2"/>
{body}
</svg>
"""


# --- icons (24 x 24, stroked) --------------------------------------------------

ICONS = {
    "search": '<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5 L21 21"/>',
    "tag": '<path d="M3 12.5 V4 H11.5 L21 13.5 L13.5 21 Z"/><circle cx="7.5" cy="8" r="1.6"/>',
    "book": '<path d="M12 6.5 C9.5 4.5 6 4.3 3 5.2 V19 C6 18.2 9.5 18.4 12 20.2 C14.5 18.4 18 18.2 21 19 V5.2 C18 4.3 14.5 4.5 12 6.5 Z"/><path d="M12 6.5 V20"/>',
    "terminal": '<rect x="2.5" y="4.5" width="19" height="15" rx="2.5"/><path d="M6.5 9.5 L9.5 12 L6.5 14.5"/><path d="M12 15 H17"/>',
    "shield": '<path d="M12 2.8 L19.5 5.8 V11 C19.5 16 16.3 19.6 12 21.2 C7.7 19.6 4.5 16 4.5 11 V5.8 Z"/><path d="M8.6 12 L11 14.4 L15.6 9.8"/>',
    "flow": '<circle cx="5" cy="6" r="2.6"/><circle cx="12" cy="12" r="2.6"/><circle cx="19" cy="18" r="2.6"/><path d="M7 7.8 L10 10.2 M14 13.8 L17 16.2"/>',
    "folder": '<path d="M3 6.5 C3 5.4 3.9 4.5 5 4.5 H9.5 L11.5 6.8 H19 C20.1 6.8 21 7.7 21 8.8 V17.5 C21 18.6 20.1 19.5 19 19.5 H5 C3.9 19.5 3 18.6 3 17.5 Z"/>',
    "filter": '<path d="M3.5 5 H20.5 L14 12.5 V19 L10 17 V12.5 Z"/>',
    "doc": '<path d="M6 2.8 H14 L19 7.8 V21.2 H6 Z"/><path d="M14 2.8 V7.8 H19"/><path d="M9 12 H16 M9 15.5 H16"/>',
    "list": '<path d="M9 6 H20 M9 12 H20 M9 18 H20"/><circle cx="4.8" cy="6" r="1.3"/><circle cx="4.8" cy="12" r="1.3"/><circle cx="4.8" cy="18" r="1.3"/>',
    "out": '<path d="M4 12 H16"/><path d="M12 7.5 L16.5 12 L12 16.5"/><path d="M20 4.5 V19.5"/>',
}


def icon(name, x, y, colour, scale=1.0):
    return (f'<g transform="translate({x:.0f} {y:.0f}) scale({scale})" fill="none" stroke="{colour}" '
            f'stroke-width="2" stroke-linecap="round" stroke-linejoin="round">{ICONS[name]}</g>')


# --- banner and social card -------------------------------------------------------

BANNER_TAGLINE = "EU-aware license classifier · SPDX tags · Go library and CLI"
BANNER_CHIPS = ["EUPL-1.2 in 23 languages", "SPDX tags + expressions", "License types"]


def document(p):
    """A license page with a highlighted, labelled match. 200 x 220, origin top-left."""
    widths = [150, 128, 140, 156, 120, 148, 96, 136, 110]
    ys = [24, 42, 60, 84, 102, 120, 138, 162, 180]
    page, page_stroke = p["card"], p["card_border"]
    out = [
        f'<path d="M12 0 H150 L200 50 V208 A12 12 0 0 1 188 220 H12 A12 12 0 0 1 0 208 V12 A12 12 0 0 1 12 0 Z" '
        f'fill="{page}" stroke="{page_stroke}" stroke-width="2" filter="url(#shadow)"/>',
        f'<path d="M150 0 V38 A12 12 0 0 0 162 50 H200" fill="none" stroke="{page_stroke}" stroke-width="2"/>',
        f'<rect x="10" y="74" width="180" height="80" rx="8" fill="{p["accent_soft"]}"/>',
    ]
    for y, w in zip(ys, widths):
        w = min(w, 122) if y < 50 else w
        colour = p["accent_line"] if 74 < y < 154 else p["line"]
        out.append(f'<rect x="22" y="{y}" width="{w}" height="8" rx="4" fill="{colour}"/>')
    out.append(f'<path d="M206 76 H214 V152 H206" fill="none" stroke="{p["accent"]}" stroke-width="3" '
               f'stroke-linecap="round" stroke-linejoin="round"/>')
    out.append(f'<rect x="96" y="178" width="172" height="36" rx="18" fill="{p["primary"]}"/>')
    out.append(text(182, 202, "EUPL-1.2 · 1.00", 17, p["on_primary"], mono=True, bold=True, anchor="middle", room=160))
    return "\n  ".join(out)


def chips(p, labels, x, y, size, limit):
    out, cx = [], x
    for label in labels:
        w = round(text_width(label, size, mono=True) + 2 * size)
        h = round(size * 2)
        out.append(f'<rect x="{cx}" y="{y}" width="{w}" height="{h}" rx="{h // 2}" fill="{p["card"]}" '
                   f'stroke="{p["border"]}" stroke-width="1.5"/>')
        out.append(text(cx + w / 2, y + h / 2 + size * 0.36, label, size, p["primary"] if p is BRAND["light"] else p["ink"],
                        mono=True, anchor="middle"))
        cx += w + round(size * 0.8)
    if cx > limit:
        raise SystemExit(f"chips too wide: end at {cx} > {limit}")
    return "\n".join(out)


def owner_mark(p, x, y, size=13):
    """'by SoleexTech', right-aligned at x: a typographic credit, not a logo."""
    # textLength spreads the letters over exactly w pixels, whatever the font,
    # so "by" and the underline line up everywhere
    w = round(text_width(OWNER, size, bold=True) * 1.12)
    return "\n".join([
        text(x - w - 8, y, "by", size, p["muted"], anchor="end"),
        f'<text x="{x - w:.0f}" y="{y:.0f}" font-family="{SANS}" font-size="{size}" font-weight="700" '
        f'textLength="{w}" lengthAdjust="spacing" fill="{p["ink"]}">{esc(OWNER)}</text>',
        f'<rect x="{x - w:.0f}" y="{y + 7}" width="{w}" height="3" rx="1.5" fill="{p["accent"]}"/>',
    ])


def banner(p):
    body = "\n".join([
        f'<g transform="translate(64 40)">\n  {document(p)}\n</g>',
        text(372, 124, "license_classifier", 58, p["ink"], mono=True, bold=True, room=780),
        text(374, 170, BANNER_TAGLINE, 23, p["text"], room=790),
        chips(p, BANNER_CHIPS, 372, 206, 16, 1160),
        owner_mark(p, 1160, 46),
    ])
    return svg(1200, 300, "license_classifier",
               f"EU-aware license text classifier with SPDX tag reading: a Go library and command-line tool, by {OWNER}.",
               body, p)


def social(p):
    body = "\n".join([
        f'<g transform="translate(80 150) scale(1.4)">\n  {document(p)}\n</g>',
        text(500, 238, "license_classifier", 62, p["ink"], mono=True, bold=True, room=740),
        text(502, 290, "EU-aware license classifier", 30, p["text"], room=740),
        text(502, 330, "SPDX tags · license types · Go library and CLI", 24, p["muted"], room=740),
        chips(p, BANNER_CHIPS, 500, 372, 16, 1240),
        text(502, 474, "github.com/SoleexTech/license_classifier", 22, p["muted"], mono=True, room=740),
        owner_mark(p, 1220, 64, 15),
    ])
    return svg(1280, 640, "license_classifier", f"Social preview of license_classifier, by {OWNER}.", body, p)


# --- mind map ---------------------------------------------------------------------

MINDMAP = [
    # (side, branch colour, icon, title, subtitle, items, highlighted items)
    ("left", "amber", "search", "Detect", "what it finds", [
        "License texts, confidence 0.8 to 1.0",
        "License notices in source files",
        "Copyright notices",
        "SPDX-License-Identifier tags",
    ], set()),
    ("left", "navy", "book", "Corpus", "what it knows", [
        "324 licenses, 404 texts, 85 notices",
        "EUPL-1.2 in all 23 EU languages",
        "CeCILL B, C, 2.x · LiLiQ · Etalab",
        "Source and SHA-256 of every text",
    ], set()),
    ("left", "teal", "terminal", "Use", "how to run it", [
        "Go library: classifier, spdx, types",
        "identify_license command line",
        "Text or JSON output, exit status",
        "Corpus embedded, works offline",
    ], set()),
    ("right", "indigo", "tag", "Understand", "what a match means", [
        "Type: permissive … network copyleft",
        "Network clause (AGPL, EUPL, OSL)",
        "86 SPDX exceptions, typed",
        "Typed expressions: AND, OR, WITH",
    ], set()),
    ("right", "violet", "shield", "Trust", "how it is checked", [
        "123 regression scenarios",
        "489 corpus texts match themselves",
        "Fuzz-tested SPDX parser",
        "Measured on 700 real components",
    ], set()),
    ("right", "sky", "flow", "Pipeline", "where it fits", [
        "1  Tags & REUSE",
        "2  Text matching",
        "3  Curation",
        "4  EU policy",
        "5  SBOM & reports",
    ], {0, 1}),
]

# GitHub shows a README image about 830 px wide, so a 1200 px canvas is drawn
# at about 0.7: body text is set at 16 px or more to stay readable there.

CARD_W = 380
ROW_H = 31


def card_height(items):
    return 78 + len(items) * ROW_H + 8


def mindmap(p):
    W = 1200
    lefts = [b for b in MINDMAP if b[0] == "left"]
    rights = [b for b in MINDMAP if b[0] == "right"]
    gap = 28
    col_h = [sum(card_height(b[5]) for b in col) + gap * (len(col) - 1) for col in (lefts, rights)]
    H = max(col_h) + 2 * 30
    cx, cy = W / 2, H / 2
    node_w, node_h = 284, 120
    out = []

    # connectors first, under the cards
    positions = []
    for col, x in ((lefts, 26), (rights, W - 26 - CARD_W)):
        y = (H - (sum(card_height(b[5]) for b in col) + gap * (len(col) - 1))) / 2
        for b in col:
            positions.append((b, x, y))
            y += card_height(b[5]) + gap
    for (side, colour, *_), x, y in positions:
        c = p["branches"][colour][0]
        h = card_height(_[3])
        ty = y + h / 2
        if side == "left":
            x0, x1 = cx - node_w / 2, x + CARD_W
        else:
            x0, x1 = cx + node_w / 2, x
        y0 = cy + (ty - cy) * 0.22
        # start on the centre node's outer ring, not at its bounding box
        r = (node_h + 14) / 2
        inset = r - (r * r - (y0 - cy) ** 2) ** 0.5
        x0 += inset - 7 if side == "left" else 7 - inset
        dx = (x1 - x0) * 0.55
        out.append(f'<path d="M{x0:.0f} {y0:.0f} C{x0 + dx:.0f} {y0:.0f}, {x1 - dx:.0f} {ty:.0f}, {x1:.0f} {ty:.0f}" '
                   f'fill="none" stroke="{c}" stroke-width="3" stroke-linecap="round" opacity="0.85"/>')
        out.append(f'<circle cx="{x1:.0f}" cy="{ty:.0f}" r="5" fill="{c}"/>')

    # centre node
    out.append(f'<rect x="{cx - node_w / 2 - 7:.0f}" y="{cy - node_h / 2 - 7:.0f}" width="{node_w + 14}" '
               f'height="{node_h + 14}" rx="{(node_h + 14) / 2:.0f}" fill="none" stroke="{p["accent"]}" stroke-width="3"/>')
    out.append(f'<rect x="{cx - node_w / 2:.0f}" y="{cy - node_h / 2:.0f}" width="{node_w}" height="{node_h}" '
               f'rx="{node_h / 2:.0f}" fill="{p["primary"] if p is BRAND["light"] else p["primary_soft"]}" filter="url(#shadow)"/>')
    title_fill = p["on_primary"] if p is BRAND["light"] else p["ink"]
    out.append(text(cx, cy - 5, "license_classifier", 23, title_fill, mono=True, bold=True, anchor="middle",
                    room=node_w - 22))
    out.append(text(cx, cy + 25, "EU-aware license classifier", 15.5, p["accent_line"] if p is BRAND["light"] else p["accent"],
                    anchor="middle", room=node_w - 36))

    # cards
    for (side, colour, ic, title, subtitle, items, marked), x, y in positions:
        c, soft = p["branches"][colour]
        h = card_height(items)
        out.append(f'<rect x="{x}" y="{y:.0f}" width="{CARD_W}" height="{h}" rx="16" fill="{p["card"]}" '
                   f'stroke="{p["card_border"]}" stroke-width="1.5" filter="url(#shadow)"/>')
        out.append(f'<rect x="{x - 3}" y="{y + 18:.0f}" width="6" height="{h - 36}" rx="3" fill="{c}"/>')
        out.append(f'<circle cx="{x + 44}" cy="{y + 39:.0f}" r="22" fill="{soft}"/>')
        out.append(icon(ic, x + 31, y + 26, c, 1.08))
        out.append(text(x + 78, y + 36, title, 21, p["ink"], bold=True, room=CARD_W - 94))
        out.append(text(x + 78, y + 58, subtitle, 15, p["muted"], room=CARD_W - 94))
        for i, item in enumerate(items):
            iy = y + 96 + i * ROW_H
            room = CARD_W - 48 - 16 - (72 if i in marked else 0)
            number, _, label = item.partition("  ")
            if number.isdigit():
                out.append(f'<circle cx="{x + 30}" cy="{iy - 6:.0f}" r="10.5" fill="{soft}" stroke="{c}" stroke-width="1.3"/>')
                out.append(text(x + 30, iy - 1, number, 13, c, bold=True, anchor="middle"))
                item = label
            else:
                out.append(f'<circle cx="{x + 30}" cy="{iy - 6:.0f}" r="4" fill="{c}"/>')
            out.append(text(x + 48, iy, item, 16.5, p["text"], room=room))
            if i in marked:
                bx = x + CARD_W - 16
                out.append(f'<rect x="{bx - 62}" y="{iy - 19:.0f}" width="62" height="25" rx="12.5" fill="{p["accent"]}"/>')
                out.append(text(bx - 31, iy - 1.5, "here", 14, p["on_accent"], bold=True, anchor="middle", room=56))
    return svg(W, int(H), "license_classifier at a glance",
               "Mind map: what license_classifier detects, what its corpus contains, how to use it, what a match "
               "means, how it is tested, and where it fits in the compliance pipeline.",
               "\n".join(out), p)


# --- scan flow ------------------------------------------------------------------------

def box(p, x, y, w, h, *, colour=None, dashed=False):
    stroke = colour or p["card_border"]
    dash = ' stroke-dasharray="7 6"' if dashed else ""
    shadow = "" if dashed else ' filter="url(#shadow)"'
    return (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="14" fill="{p["card"]}" stroke="{stroke}" '
            f'stroke-width="{1.5 if not colour else 2}"{dash}{shadow}/>')


def step_card(p, x, y, w, h, n, ic, title, lines, colour):
    out = [box(p, x, y, w, h)]
    out.append(f'<circle cx="{x + 28}" cy="{y + 31}" r="15" fill="{colour}"/>')
    out.append(text(x + 28, y + 36.5, str(n), 15, p["card"], bold=True, anchor="middle"))
    out.append(icon(ic, x + w - 40, y + 18, colour, 1.0))
    out.append(text(x + 52, y + 37, title, 17, p["ink"], bold=True, room=w - 98))
    for i, line in enumerate(lines):
        out.append(text(x + 20, y + 72 + i * 23, line, 15, p["muted"], room=w - 34))
    return "\n".join(out)


def chip_row(p, labels, x, y, colour, soft, size, room):
    out, cx, h = [], x, round(size * 1.95)
    for i, label in enumerate(labels):
        w = text_width(label, size, mono=True) + 20
        out.append(f'<rect x="{cx:.0f}" y="{y}" width="{w:.0f}" height="{h}" rx="{h / 2}" fill="{soft}"/>')
        out.append(text(cx + w / 2, y + h / 2 + size * 0.36, label, size, colour, mono=True, anchor="middle"))
        cx += w
        if i < len(labels) - 1:
            out.append(f'<path d="M{cx + 4:.0f} {y + h / 2} H{cx + 15:.0f}" stroke="{p["muted"]}" stroke-width="1.6" '
                       f'marker-end="url(#arrow)"/>')
            cx += 22
    if cx - x > room:
        raise SystemExit(f"chip row too wide ({cx - x:.0f} > {room}): {labels}")
    return "\n".join(out)


def lane(p, x, y, w, h, colour, soft, ic, title, stage, stage_fill, stage_text):
    out = [box(p, x, y, w, h, colour=colour)]
    out.append(f'<circle cx="{x + 32}" cy="{y + 34}" r="20" fill="{soft}"/>')
    out.append(icon(ic, x + 21, y + 23, colour, 0.92))
    out.append(text(x + 62, y + 41, title, 19, p["ink"], bold=True, room=w - 190))
    out.append(f'<rect x="{x + w - 116}" y="{y + 20}" width="100" height="28" rx="14" fill="{stage_fill}"/>')
    out.append(text(x + w - 66, y + 39, stage, 14, stage_text, bold=True, anchor="middle", room=92))
    return "\n".join(out)


def flow(p):
    W, H = 1200, 436
    b = p["branches"]
    amber, navy, teal = b["amber"][0], b["navy"][0], b["teal"][0]
    mid, card_h = 204, 134
    cy0 = mid - card_h // 2
    out = []
    # 1 input, 2 binary filter
    out.append(step_card(p, 22, cy0, 216, card_h, 1, "folder", "Your files",
                         ["LICENSE files, sources,", "vendored dependencies"], navy))
    out.append(step_card(p, 262, cy0, 216, card_h, 2, "filter", "Skip binaries",
                         ["images, fonts, archives", "(-binary keeps them)"], navy))
    # 3 the two readings
    lx, lw = 522, 360
    top, top_h, bot, bot_h = 24, 156, 212, 174
    out.append(lane(p, lx, top, lw, top_h, amber, b["amber"][1], "tag", "SPDX tags", "stage 1",
                    p["accent_soft"], p["accent_strong"]))
    out.append(text(lx + 20, top + 86, "SPDX-License-Identifier: EUPL-1.2", 14.5, p["text"], mono=True, room=lw - 36))
    out.append(chip_row(p, ["parse", "check", "type"], lx + 20, top + 100, p["accent_strong"], p["accent_soft"], 14.5,
                        lw - 40))
    out.append(text(lx + 20, top + 146, "what the author declares", 15, p["muted"], room=lw - 40))
    out.append(lane(p, lx, bot, lw, bot_h, navy, b["navy"][1], "doc", "License texts", "stage 2",
                    p["primary_soft"], navy))
    out.append(chip_row(p, ["tokenise", "filter", "q-grams"], lx + 20, bot + 66, navy, b["navy"][1], 14.5, lw - 40))
    out.append(chip_row(p, ["score", "resolve overlaps"], lx + 20, bot + 104, navy, b["navy"][1], 14.5, lw - 40))
    out.append(text(lx + 20, bot + 162, "what the file contains", 15, p["muted"], room=lw - 40))
    # 4 results, and what comes after
    rx, rw = 926, 252
    out.append(step_card(p, rx, cy0, rw, card_h, 4, "list", "Results",
                         ["SPDX ID, type, confidence,", "lines · text or -json"], teal))
    out.append(box(p, rx, bot + bot_h - 84, rw, 84, dashed=True))
    out.append(text(rx + 20, bot + bot_h - 50, "Next stages", 16, p["ink"], bold=True, room=rw - 40))
    out.append(text(rx + 20, bot + bot_h - 24, "curation, EU policy, SBOM", 15, p["muted"], room=rw - 34))
    # arrows
    a = f'stroke="{p["muted"]}" stroke-width="2" fill="none" marker-end="url(#arrow)"'
    out.append(f'<path d="M238 {mid} H256" {a}/>')
    t, m = top + top_h / 2, bot + bot_h / 2
    out.append(f'<path d="M478 {mid - 16} C500 {mid - 16}, 494 {t:.0f}, {lx - 6} {t:.0f}" {a}/>')
    out.append(f'<path d="M478 {mid + 16} C500 {mid + 16}, 494 {m:.0f}, {lx - 6} {m:.0f}" {a}/>')
    out.append(f'<path d="M{lx + lw} {t:.0f} C{lx + lw + 24} {t:.0f}, {rx - 22} {mid - 16}, {rx - 6} {mid - 16}" {a}/>')
    out.append(f'<path d="M{lx + lw} {m:.0f} C{lx + lw + 24} {m:.0f}, {rx - 22} {mid + 16}, {rx - 6} {mid + 16}" {a}/>')
    out.append(f'<path d="M{rx + rw / 2:.0f} {cy0 + card_h} V{bot + bot_h - 90}" stroke="{p["muted"]}" stroke-width="2" '
               f'fill="none" stroke-dasharray="5 5" marker-end="url(#arrow)"/>')
    # caption
    out.append(text(22, 418, "Both readings are reported side by side: a file whose tag and text disagree "
                    "needs a person to look at it.", 15, p["muted"], room=1150))
    return svg(W, H, "How a scan works",
               "Flow: files are read, binary files skipped, SPDX tags parsed, checked and typed (stage 1), license "
               "texts matched by tokenising, filtering, q-gram search, scoring and overlap resolution (stage 2), "
               "and the results reported as text or JSON for the next stages of the pipeline.",
               "\n".join(out), p)


# --- pipeline -----------------------------------------------------------------------

PIPELINE = [
    ("Tags & REUSE", ["SPDX tags: done", "REUSE.toml: planned"], True),
    ("Text matching", ["license texts, notices,", "copyright lines"], True),
    ("Curation", ["SHA-256 result cache,", "human overrides"], False),
    ("EU policy", ["EUPL compatibility,", "network clauses"], False),
    ("SBOM & reports", ["SPDX, CycloneDX,", "NOTICE, audit trail"], False),
]


def pipeline(p):
    W, H = 1200, 284
    x0, y0, w, h, step, notch = 22, 30, 240, 138, 229, 20
    out = []
    for i, (title, lines, here) in enumerate(PIPELINE):
        x = x0 + i * step
        pts = [(x, y0), (x + w - notch, y0), (x + w, y0 + h / 2), (x + w - notch, y0 + h), (x, y0 + h)]
        if i:
            pts.append((x + notch, y0 + h / 2))
        d = "M" + " L".join(f"{a:.0f} {b:.0f}" for a, b in pts) + " Z"
        if here:
            out.append(f'<path d="{d}" fill="{p["primary_soft"]}" stroke="{p["primary"]}" stroke-width="2" '
                       f'stroke-linejoin="round" filter="url(#shadow)"/>')
        else:
            out.append(f'<path d="{d}" fill="{p["card"]}" stroke="{p["card_border"]}" stroke-width="1.5" '
                       f'stroke-dasharray="6 5" stroke-linejoin="round"/>')
        tx = x + (notch if i else 0) + 18
        badge = p["accent"] if here else p["muted"]
        out.append(f'<circle cx="{tx + 14}" cy="{y0 + 36}" r="15" fill="{badge}"/>')
        out.append(text(tx + 14, y0 + 41.5, str(i + 1), 15, p["on_accent"] if here else p["card"], bold=True,
                        anchor="middle"))
        # the slanted right edge is only a few pixels in at the title's height
        out.append(text(tx + 38, y0 + 42, title, 17, p["ink"] if here else p["text"], bold=True,
                        room=w - (tx - x) - 38 - 14))
        for j, line in enumerate(lines):
            out.append(text(tx, y0 + 84 + j * 23, line, 15, p["text"] if here else p["muted"],
                            room=w - (tx - x) - notch - 6))
    # bracket under stages 1 and 2
    bx0, bx1, by = x0 + 6, x0 + step + w - notch - 6, y0 + h + 16
    mid = (bx0 + bx1) / 2
    out.append(f'<path d="M{bx0} {by} V{by + 10} H{bx1} V{by}" fill="none" stroke="{p["accent"]}" stroke-width="3" '
               f'stroke-linecap="round" stroke-linejoin="round"/>')
    out.append(f'<rect x="{mid - 170:.0f}" y="{by + 24}" width="340" height="38" rx="19" fill="{p["accent"]}"/>')
    out.append(text(mid, by + 49, "license_classifier · this repository", 16.5, p["on_accent"], bold=True,
                    anchor="middle", room=324))
    cx0, cx1 = x0 + 2 * step + notch + 6, x0 + 4 * step + w - 6
    out.append(f'<path d="M{cx0} {by} V{by + 10} H{cx1} V{by}" fill="none" stroke="{p["muted"]}" stroke-width="2" '
               f'stroke-dasharray="5 5" stroke-linecap="round"/>')
    out.append(text((cx0 + cx1) / 2, by + 49, "other stages of the pipeline · planned", 16, p["muted"],
                    anchor="middle", room=cx1 - cx0))
    return svg(W, H, "The license-compliance pipeline",
               "Five stages: tags and REUSE, text matching, curation, EU policy, SBOM and reports. "
               "license_classifier covers SPDX tags in stage 1 and all of stage 2.",
               "\n".join(out), p)


# --- main -------------------------------------------------------------------------------

def build() -> dict[str, str]:
    files = {}
    for theme, p in BRAND.items():
        files[f"banner-{theme}.svg"] = banner(p)
        files[f"mindmap-{theme}.svg"] = mindmap(p)
        files[f"flow-{theme}.svg"] = flow(p)
        files[f"pipeline-{theme}.svg"] = pipeline(p)
    files["social-preview.svg"] = social(BRAND["light"])
    return files


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true", help="compare with the committed files instead of writing")
    args = ap.parse_args()
    files = build()
    stale = []
    for name, content in files.items():
        path = OUT / name
        if args.check:
            if not path.exists() or path.read_text(encoding="utf-8") != content:
                stale.append(name)
        else:
            path.write_text(content, encoding="utf-8")
            print(f"wrote {path.relative_to(ROOT)}")
    if stale:
        print("out of date, run scripts/build_brand_assets.py:", ", ".join(stale), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
