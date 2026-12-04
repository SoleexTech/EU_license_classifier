#!/usr/bin/env python3
"""Build the README banner and diagrams in the Soleex BV brand.

    pip install -r scripts/brand/requirements.txt
    scripts/brand/build_brand_assets.py            write .github/assets/*.svg
    scripts/brand/build_brand_assets.py --check    exit 1 if a committed file differs

The look follows the Soleex BV website: deep charcoal and white with a
green signal colour, Orbitron for display type, Space Grotesk for text,
Space Mono for labels, and the Soleex mark. Every README image comes in a
dark variant (the site's own palette) and a light one (the same tokens
inverted); the README shows the one that matches the reader's GitHub theme
with <picture> and prefers-color-scheme:

    banner-{light,dark}.svg     the README header
    mindmap-{light,dark}.svg    the project at a glance
    flow-{light,dark}.svg       how a scan works, from files to results
    pipeline-{light,dark}.svg   the five-stage pipeline and what this repository covers
    social-preview.svg          1280 x 640 social card (export it to PNG for GitHub)

GitHub shows README images without web fonts, so the text is drawn as
glyph outlines: the fonts in scripts/brand/fonts are shaped with HarfBuzz,
kerning included, and each glyph is defined once per image and reused.
The images look the same on every system, and every label is measured
exactly against its box: one that does not fit stops the build.

The colours are in PALETTE, the labels and numbers in the content tables
below; change them and rebuild. Fonts: Orbitron, Space Grotesk and Space
Mono, under the SIL Open Font License 1.1 (licence files next to them).
The Soleex mark (scripts/brand/soleex-mark.svg) belongs to Soleex BV and
is not covered by this repository's Apache-2.0 licence.
"""

from __future__ import annotations

import argparse
import colorsys
import io
import re
import sys
from functools import lru_cache
from pathlib import Path

try:
    import uharfbuzz as hb
    from fontTools.pens.svgPathPen import SVGPathPen
    from fontTools.ttLib import TTFont
except ImportError:  # pragma: no cover
    sys.exit("needs fonttools and uharfbuzz: pip install -r scripts/brand/requirements.txt")

BRAND_DIR = Path(__file__).resolve().parent
ROOT = BRAND_DIR.parent.parent
OUT = ROOT / ".github" / "assets"

PROJECT = "EU_license_classifier"
OWNER = "Soleex BV"
REPO_URL = "github.com/SoleexTech/EU_license_classifier"

# --- brand ------------------------------------------------------------------------


def hsl(h: float, s: float, l: float) -> str:
    r, g, b = colorsys.hls_to_rgb(h / 360, l / 100, s / 100)
    return "#%02x%02x%02x" % (round(r * 255), round(g * 255), round(b * 255))


def mix(a: str, b: str, t: float) -> str:
    """a laid over b at opacity t, as one solid colour."""
    ca = [int(a[i:i + 2], 16) for i in (1, 3, 5)]
    cb = [int(b[i:i + 2], 16) for i in (1, 3, 5)]
    return "#%02x%02x%02x" % tuple(round(x * t + y * (1 - t)) for x, y in zip(ca, cb))


# The dark palette is the website's (src/index.css): background 217 16% 7%,
# surfaces 220 14% 10% and 220 12% 15%, borders 220 12% 20%, white text,
# muted text 0 0% 65%, and the green of its signal (145 68% 67%) and live
# (145 70% 45%) indicators. The site has no light palette; the light one
# here inverts it and darkens the green so that it reads on white.
_CHARCOAL = hsl(217, 16, 7)
PALETTE = {
    "dark": dict(
        bg0=_CHARCOAL, bg1=hsl(220, 14, 10), dots="#ffffff", dots_opacity="0.05", glow="0.10",
        frame=hsl(220, 12, 20), ink="#ffffff", text=hsl(0, 0, 86), muted=hsl(0, 0, 65),
        card=hsl(220, 14, 10), tile=hsl(220, 12, 15), border=hsl(220, 12, 22), line=hsl(220, 12, 24),
        signal=hsl(145, 68, 67), live=hsl(145, 70, 45), on_live=_CHARCOAL,
        signal_soft=mix(hsl(145, 68, 67), hsl(220, 14, 10), 0.14),
        inverse="#ffffff", on_inverse=_CHARCOAL, on_inverse_muted=hsl(220, 6, 38),
        shadow="#000000", shadow_opacity="0.45",
    ),
    "light": dict(
        bg0="#ffffff", bg1=hsl(220, 14, 96), dots=_CHARCOAL, dots_opacity="0.06", glow="0.12",
        frame=hsl(220, 12, 86), ink=_CHARCOAL, text=hsl(217, 10, 24), muted=hsl(220, 6, 40),
        card="#ffffff", tile=hsl(220, 14, 96), border=hsl(220, 12, 85), line=hsl(220, 12, 90),
        signal=hsl(145, 70, 29), live=hsl(145, 70, 45), on_live=_CHARCOAL,
        signal_soft=hsl(145, 60, 93),
        inverse=_CHARCOAL, on_inverse="#ffffff", on_inverse_muted=hsl(0, 0, 70),
        shadow=_CHARCOAL, shadow_opacity="0.08",
    ),
}

# --- type ---------------------------------------------------------------------------

FONT_FILES = {
    "display": "orbitron/orbitron-latin-800-normal.woff",
    "heading": "orbitron/orbitron-latin-700-normal.woff",
    "sans": "space-grotesk/space-grotesk-latin-400-normal.woff",
    "sans-medium": "space-grotesk/space-grotesk-latin-500-normal.woff",
    "sans-bold": "space-grotesk/space-grotesk-latin-700-normal.woff",
    "mono": "space-mono/space-mono-latin-400-normal.woff",
    "mono-bold": "space-mono/space-mono-latin-700-normal.woff",
}


def _num(v: float) -> str:
    return ("%.1f" % v).rstrip("0").rstrip(".")


class Font:
    def __init__(self, key: str, path: Path):
        tt = TTFont(path)
        tt.flavor = None  # woff -> plain sfnt, which HarfBuzz reads
        data = io.BytesIO()
        tt.save(data)
        self.name = key
        self.tag = "f%d" % list(FONT_FILES).index(key)
        self.upem = tt["head"].unitsPerEm
        self.cmap = tt.getBestCmap()
        self.order = tt.getGlyphOrder()
        self.glyphs = tt.getGlyphSet()
        self.hb = hb.Font(hb.Face(hb.Blob(data.getvalue())))
        self._paths: dict[int, str] = {}

    def shape(self, s: str):
        missing = [c for c in s if ord(c) not in self.cmap]
        if missing:
            raise SystemExit(f"font {self.name} has no glyph for {missing[0]!r} in {s!r}")
        buf = hb.Buffer()
        buf.add_str(s)
        buf.guess_segment_properties()
        hb.shape(self.hb, buf, {"kern": True, "liga": False})
        return [(i.codepoint, p.x_advance, p.x_offset, p.y_offset)
                for i, p in zip(buf.glyph_infos, buf.glyph_positions)]

    def path(self, gid: int) -> str:
        if gid not in self._paths:
            pen = SVGPathPen(self.glyphs, ntos=_num)
            self.glyphs[self.order[gid]].draw(pen)
            self._paths[gid] = pen.getCommands()
        return self._paths[gid]


@lru_cache(maxsize=None)
def font(key: str) -> Font:
    return Font(key, BRAND_DIR / "fonts" / FONT_FILES[key])


def measure(s: str, size: float, face: str = "sans", track: float = 0.0, upper: bool = False) -> float:
    """Width in px of s, with track (in em) added between letters."""
    f = font(face)
    run = f.shape(s.upper() if upper else s)
    return (sum(a for _, a, _, _ in run) + track * f.upem * (len(run) - 1)) * size / f.upem


def esc(s: str) -> str:
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


class Canvas:
    """The body of one SVG, and the glyphs it uses."""

    def __init__(self, p: dict):
        self.p = p
        self.glyph_defs: dict[str, str] = {}
        self.parts: list[str] = []
        self.uses_mark = False

    def add(self, *parts: str) -> None:
        self.parts.extend(parts)

    def text(self, x, y, s, size, fill, face="sans", *, anchor="start", room=None, track=0.0,
             upper=False) -> float:
        """Draw s with its baseline at y and return its width; stop if it is wider than room."""
        f = font(face)
        if upper:
            s = s.upper()
        width = measure(s, size, face, track)
        if room is not None and width > room + 0.01:
            raise SystemExit(f"label too wide ({width:.1f} > {room:.1f} px): {s!r}")
        x0 = x - width / 2 if anchor == "middle" else x - width if anchor == "end" else x
        scale = size / f.upem
        pen, extra, uses = 0, track * f.upem, []
        for gid, advance, dx, dy in f.shape(s):
            if f.path(gid):
                ref = f"{f.tag}g{gid}"
                self.glyph_defs.setdefault(ref, f.path(gid))
                uses.append(f'<use href="#{ref}" x="{_num(pen + dx)}"' + (f' y="{_num(dy)}"' if dy else "") + "/>")
            pen += advance + extra
        self.parts.append(f'<g transform="translate({x0:.1f} {y:.1f}) scale({scale:.5f} {-scale:.5f})" '
                          f'fill="{fill}">{"".join(uses)}</g>')
        return width

    def mark(self, x, y, size, fill) -> None:
        """The Soleex mark, size px square, top left corner at x, y."""
        self.uses_mark = True
        self.parts.append(f'<use href="#soleex-mark" x="{x:.1f}" y="{y:.1f}" width="{size}" height="{size}" '
                          f'fill="{fill}"/>')


@lru_cache(maxsize=None)
def mark_path() -> str:
    source = (BRAND_DIR / "soleex-mark.svg").read_text(encoding="utf-8")
    d = re.search(r'\sd="([^"]+)"', source).group(1)
    return " ".join(d.replace("&#xA;", " ").replace("&#10;", " ").split())


def svg(c: Canvas, width: int, height: int, title: str, desc: str) -> str:
    p = c.p
    glyphs = "\n".join(f'  <path id="{k}" d="{d}"/>' for k, d in c.glyph_defs.items())
    mark = (f'  <symbol id="soleex-mark" viewBox="58.66 43.09 683.45 682.99"><path d="{mark_path()}"/></symbol>\n'
            if c.uses_mark else "")
    frame = f'x="1" y="1" width="{width - 2}" height="{height - 2}" rx="16"'
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" role="img" aria-labelledby="title desc">
<title id="title">{esc(title)}</title>
<desc id="desc">{esc(desc)}</desc>
<defs>
  <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="{p["bg0"]}"/>
    <stop offset="1" stop-color="{p["bg1"]}"/>
  </linearGradient>
  <radialGradient id="glow" gradientUnits="userSpaceOnUse" cx="{width}" cy="0" r="{max(width, height) * 0.6:.0f}">
    <stop offset="0" stop-color="{p["live"]}" stop-opacity="{p["glow"]}"/>
    <stop offset="1" stop-color="{p["live"]}" stop-opacity="0"/>
  </radialGradient>
  <pattern id="dots" width="24" height="24" patternUnits="userSpaceOnUse">
    <circle cx="12" cy="12" r="1" fill="{p["dots"]}" opacity="{p["dots_opacity"]}"/>
  </pattern>
  <filter id="shadow" x="-10%" y="-10%" width="120%" height="140%">
    <feDropShadow dx="0" dy="6" stdDeviation="8" flood-color="{p["shadow"]}" flood-opacity="{p["shadow_opacity"]}"/>
  </filter>
  <marker id="arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
    <path d="M0 0 L10 5 L0 10 Z" fill="{p["muted"]}"/>
  </marker>
{mark}{glyphs}
</defs>
<rect {frame} fill="url(#bg)"/>
<rect {frame} fill="url(#dots)"/>
<rect {frame} fill="url(#glow)"/>
<rect {frame} fill="none" stroke="{p["frame"]}" stroke-width="1.5"/>
{chr(10).join(c.parts)}
</svg>
"""


# --- shared pieces ---------------------------------------------------------------------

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
}


def icon_tile(c: Canvas, x, y, name, size=40, accent=False):
    """A rounded tile with a line icon, as on the website's cards."""
    p = c.p
    k = size / 40  # the icons are drawn on a 24 px grid, shown at 24 * k
    c.add(f'<rect x="{x}" y="{y:.0f}" width="{size}" height="{size}" rx="{size * 0.27:.0f}" fill="{p["tile"]}" '
          f'stroke="{p["border"]}" stroke-width="1"/>',
          f'<g transform="translate({x + size / 2 - 12 * k:.1f} {y + size / 2 - 12 * k:.1f}) scale({k:.3f})" '
          f'fill="none" stroke="{p["signal"] if accent else p["ink"]}" stroke-width="1.8" stroke-linecap="round" '
          f'stroke-linejoin="round">{ICONS[name]}</g>')


def number_tile(c: Canvas, x, y, n, size=30, accent=False):
    p = c.p
    fill, ink, stroke = (p["live"], p["on_live"], p["live"]) if accent else (p["tile"], p["ink"], p["border"])
    c.add(f'<rect x="{x}" y="{y:.0f}" width="{size}" height="{size}" rx="{size * 0.27:.0f}" fill="{fill}" '
          f'stroke="{stroke}" stroke-width="1"/>')
    c.text(x + size / 2, y + size / 2 + size * 0.17, str(n), size * 0.47, ink, "mono-bold", anchor="middle")


def pill(c: Canvas, x, y, label, size, *, face="mono", fill="none", stroke=None, ink=None, upper=False,
         track=0.0, pad=None, height=None) -> float:
    """A rounded label with its top left corner at x, y; returns its width."""
    p = c.p
    pad = size * 0.9 if pad is None else pad
    h = height or round(size * 2.1)
    w = measure(label, size, face, track, upper) + 2 * pad
    c.add(f'<rect x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="{h}" rx="{h / 2}" fill="{fill}"'
          + (f' stroke="{stroke}" stroke-width="1.2"' if stroke else "") + "/>")
    c.text(x + w / 2, y + h / 2 + size * 0.35, label, size, ink or p["text"], face, anchor="middle", track=track,
           upper=upper)
    return w


def kicker(c: Canvas, x, y, size, mark_size, label="Open source"):
    """[mark] SOLEEX BV | OPEN SOURCE, in the website's small label style."""
    p = c.p
    c.mark(x, y - size * 0.36 - mark_size / 2, mark_size, p["ink"])
    x += mark_size + 12
    x += c.text(x, y, OWNER, size, p["ink"], "mono-bold", upper=True, track=0.22) + 14
    c.add(f'<rect x="{x:.1f}" y="{y - size * 0.95:.1f}" width="1.5" height="{size * 1.2:.1f}" fill="{p["border"]}"/>')
    c.text(x + 15.5, y, label, size, p["muted"], "mono", upper=True, track=0.22)


# --- banner and social card --------------------------------------------------------

TAGLINE = "EU-aware license classifier · SPDX tags · Go library and CLI"
CHIPS = ["EUPL-1.2 in 23 languages", "SPDX tags + expressions", "License types"]


def document(c: Canvas, ox, oy, s=1.0):
    """A license page with a highlighted, labelled match; 216 x 220 at scale 1."""
    p = c.p
    widths = [150, 128, 140, 156, 120, 148, 96, 136, 110]
    ys = [24, 42, 60, 84, 102, 120, 138, 162, 180]

    def r(v):
        return f"{v * s:.1f}"

    c.add(f'<g transform="translate({ox} {oy})">',
          f'<path d="M{r(12)} 0 H{r(150)} L{r(200)} {r(50)} V{r(208)} A{r(12)} {r(12)} 0 0 1 {r(188)} {r(220)} '
          f'H{r(12)} A{r(12)} {r(12)} 0 0 1 0 {r(208)} V{r(12)} A{r(12)} {r(12)} 0 0 1 {r(12)} 0 Z" '
          f'fill="{p["card"]}" stroke="{p["border"]}" stroke-width="1.5" filter="url(#shadow)"/>',
          f'<path d="M{r(150)} 0 V{r(38)} A{r(12)} {r(12)} 0 0 0 {r(162)} {r(50)} H{r(200)}" fill="none" '
          f'stroke="{p["border"]}" stroke-width="1.5"/>',
          f'<rect x="{r(10)}" y="{r(74)}" width="{r(180)}" height="{r(80)}" rx="{r(8)}" fill="{p["signal_soft"]}"/>')
    for y, w in zip(ys, widths):
        w = min(w, 118) if y < 50 else w
        colour = p["signal"] if 74 < y < 154 else p["line"]
        c.add(f'<rect x="{r(22)}" y="{r(y)}" width="{r(w)}" height="{r(7)}" rx="{r(3.5)}" fill="{colour}"/>')
    c.add(f'<path d="M{r(208)} {r(76)} H{r(216)} V{r(152)} H{r(208)}" fill="none" stroke="{p["signal"]}" '
          f'stroke-width="{2.5 * s:.1f}" stroke-linecap="round" stroke-linejoin="round"/>', "</g>")
    size = 14 * s
    label = "EUPL-1.2 · 1.00"
    w = measure(label, size, "mono-bold") + 28 * s
    c.add(f'<rect x="{ox + 96 * s:.1f}" y="{oy + 182 * s:.1f}" width="{w:.1f}" height="{34 * s:.1f}" '
          f'rx="{17 * s:.1f}" fill="{p["live"]}"/>')
    c.text(ox + 96 * s + w / 2, oy + 204 * s, label, size, p["on_live"], "mono-bold", anchor="middle")


def chip_row(c: Canvas, labels, x, y, size, limit):
    p = c.p
    for label in labels:
        x += pill(c, x, y, label, size, fill=p["card"], stroke=p["border"], ink=p["text"]) + size * 0.7
    if x - size * 0.7 > limit:
        raise SystemExit(f"chips too wide: they end at {x:.0f}, past {limit}")


def banner(p):
    c = Canvas(p)
    document(c, 70, 38)
    kicker(c, 370, 74, 12.5, 20)
    c.text(368, 142, PROJECT, 52, p["ink"], "display", room=800)
    c.text(370, 182, TAGLINE, 21, p["text"], "sans", room=800)
    chip_row(c, CHIPS, 370, 210, 14, 1170)
    return svg(c, 1200, 300, PROJECT,
               f"{PROJECT} by {OWNER}: an EU-aware license text classifier with SPDX tag reading, "
               "a Go library and a command-line tool.")


def social(p):
    c = Canvas(p)
    document(c, 80, 172, 1.36)
    kicker(c, 486, 196, 14, 22)
    c.text(484, 268, PROJECT, 54, p["ink"], "display", room=760)
    c.text(486, 316, "EU-aware license classifier", 30, p["text"], "sans-medium", room=760)
    c.text(486, 356, "SPDX tags · license types · Go library and CLI", 22, p["muted"], "sans", room=760)
    chip_row(c, CHIPS, 486, 392, 15, 1240)
    c.text(486, 488, REPO_URL, 18, p["muted"], "mono", room=760)
    return svg(c, 1280, 640, PROJECT, f"Social preview of {PROJECT}, by {OWNER}.")


# --- mind map ---------------------------------------------------------------------------

MINDMAP = [
    # (side, icon, title, subtitle, items, highlighted items)
    ("left", "search", "Detect", "what it finds", [
        "License texts, confidence 0.8 to 1.0",
        "License notices in source files",
        "Copyright notices",
        "SPDX-License-Identifier tags",
    ], set()),
    ("left", "book", "Corpus", "what it knows", [
        "324 licenses, 404 texts, 85 notices",
        "EUPL-1.2 in all 23 EU languages",
        "CeCILL B, C, 2.x · LiLiQ · Etalab",
        "Source and SHA-256 of every text",
    ], set()),
    ("left", "terminal", "Use", "how to run it", [
        "Go library: classifier, spdx, types",
        "identify_license command line",
        "Text or JSON output, exit status",
        "Corpus embedded, works offline",
    ], set()),
    ("right", "tag", "Understand", "what a match means", [
        "Type: permissive … network copyleft",
        "Network clause (AGPL, EUPL, OSL)",
        "86 SPDX exceptions, typed",
        "Typed expressions: AND, OR, WITH",
    ], set()),
    ("right", "shield", "Trust", "how it is checked", [
        "123 regression scenarios",
        "489 corpus texts match themselves",
        "Fuzz-tested SPDX parser",
        "Measured on 700 real components",
    ], set()),
    ("right", "flow", "Pipeline", "where it fits", [
        "1  Tags & REUSE",
        "2  Text matching",
        "3  Curation",
        "4  EU policy",
        "5  SBOM & reports",
    ], {0, 1}),
]

CARD_W = 384
ROW_H = 31


def card_height(items):
    return 100 + len(items) * ROW_H


def mindmap(p):
    c = Canvas(p)
    W, gap, edge = 1200, 24, 24
    cols = [[b for b in MINDMAP if b[0] == side] for side in ("left", "right")]
    col_h = [sum(card_height(b[4]) for b in col) + gap * (len(col) - 1) for col in cols]
    H = max(col_h) + 2 * 28
    cx, cy = W / 2, H / 2
    node_w, node_h = 304, 104

    positions = []
    for col, x in zip(cols, (edge, W - edge - CARD_W)):
        y = (H - (sum(card_height(b[4]) for b in col) + gap * (len(col) - 1))) / 2
        for b in col:
            positions.append((b, x, y))
            y += card_height(b[4]) + gap

    # connectors first, so the cards and the centre sit on top of them
    ring_r = (node_h + 16) / 2
    for b, x, y in positions:
        ty = y + card_height(b[4]) / 2
        y0 = cy + (ty - cy) * 0.22
        inset = ring_r - (ring_r * ring_r - (y0 - cy) ** 2) ** 0.5
        if b[0] == "left":
            x0, x1 = cx - node_w / 2 - 8 + inset, x + CARD_W
        else:
            x0, x1 = cx + node_w / 2 + 8 - inset, x
        dx = (x1 - x0) * 0.55
        c.add(f'<path d="M{x0:.0f} {y0:.0f} C{x0 + dx:.0f} {y0:.0f}, {x1 - dx:.0f} {ty:.0f}, {x1:.0f} {ty:.0f}" '
              f'fill="none" stroke="{p["muted"]}" stroke-width="1.5" stroke-linecap="round" opacity="0.6"/>')

    # the centre: the website's white pill button, ringed in signal green
    c.add(f'<rect x="{cx - node_w / 2 - 8:.0f}" y="{cy - node_h / 2 - 8:.0f}" width="{node_w + 16}" '
          f'height="{node_h + 16}" rx="{(node_h + 16) / 2:.0f}" fill="{p["bg0"]}" stroke="{p["signal"]}" '
          f'stroke-width="1.5"/>',
          f'<rect x="{cx - node_w / 2:.0f}" y="{cy - node_h / 2:.0f}" width="{node_w}" height="{node_h}" '
          f'rx="{node_h / 2:.0f}" fill="{p["inverse"]}" filter="url(#shadow)"/>')
    c.mark(cx - 13, cy - 38, 26, p["on_inverse"])
    c.text(cx, cy + 12, PROJECT, 23, p["on_inverse"], "sans-bold", anchor="middle", room=node_w - 44)
    c.text(cx, cy + 33, f"{OWNER} · open source", 10.5, p["on_inverse_muted"], "mono", anchor="middle",
           upper=True, track=0.2, room=node_w - 44)

    for (side, ic, title, subtitle, items, marked), x, y in positions:
        h = card_height(items)
        c.add(f'<rect x="{x}" y="{y:.0f}" width="{CARD_W}" height="{h}" rx="14" fill="{p["card"]}" '
              f'stroke="{p["border"]}" stroke-width="1.2" filter="url(#shadow)"/>')
        port = x + CARD_W if side == "left" else x
        c.add(f'<circle cx="{port}" cy="{y + h / 2:.0f}" r="4.5" fill="{p["signal"]}" stroke="{p["card"]}" '
              f'stroke-width="2"/>')
        icon_tile(c, x + 20, y + 20, ic, 44)
        c.text(x + 80, y + 39, title, 15, p["ink"], "heading", upper=True, track=0.08, room=CARD_W - 100)
        c.text(x + 80, y + 58, subtitle, 11, p["muted"], "mono", upper=True, track=0.16, room=CARD_W - 100)
        c.add(f'<rect x="{x + 20}" y="{y + 80:.0f}" width="{CARD_W - 40}" height="1" fill="{p["border"]}"/>')
        for i, item in enumerate(items):
            iy = y + 110 + i * ROW_H
            room = CARD_W - 52 - 18 - (64 if i in marked else 0)
            number, _, label = item.partition("  ")
            if number.isdigit():
                c.add(f'<rect x="{x + 20}" y="{iy - 16:.0f}" width="22" height="22" rx="6" '
                      f'fill="{p["live"] if i in marked else p["tile"]}" '
                      f'stroke="{p["live"] if i in marked else p["border"]}" stroke-width="1"/>')
                c.text(x + 31, iy - 0.5, number, 12, p["on_live"] if i in marked else p["muted"], "mono-bold",
                       anchor="middle")
                item = label
            else:
                c.add(f'<rect x="{x + 26}" y="{iy - 9:.0f}" width="7" height="7" rx="1.5" fill="{p["signal"]}"/>')
            c.text(x + 52, iy, item, 16, p["text"] if not number.isdigit() or i in marked else p["muted"], "sans",
                   room=room)
            if i in marked:
                w = measure("here", 10.5, "mono-bold", 0.16, True) + 22
                c.add(f'<rect x="{x + CARD_W - 20 - w:.1f}" y="{iy - 17:.0f}" width="{w:.1f}" height="23" rx="11.5" '
                      f'fill="{p["signal_soft"]}" stroke="{p["signal"]}" stroke-width="1"/>')
                c.text(x + CARD_W - 20 - w / 2, iy - 1.5, "here", 10.5, p["signal"], "mono-bold", anchor="middle",
                       upper=True, track=0.16)
    return svg(c, W, int(H), f"{PROJECT} at a glance",
               f"Mind map: what {PROJECT} detects, what its corpus contains, how to use it, what a match "
               "means, how it is tested, and where it fits in the compliance pipeline.")


# --- scan flow ------------------------------------------------------------------------


def card(c: Canvas, x, y, w, h, *, accent=False, dashed=False):
    p = c.p
    stroke = p["signal"] if accent else p["border"]
    if dashed:
        c.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="14" fill="none" stroke="{p["border"]}" '
              f'stroke-width="1.3" stroke-dasharray="6 5"/>')
    else:
        c.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="14" fill="{p["card"]}" stroke="{stroke}" '
              f'stroke-width="{1.5 if accent else 1.2}" filter="url(#shadow)"/>')


def step_card(c: Canvas, x, y, w, h, ic, title, lines):
    p = c.p
    card(c, x, y, w, h)
    icon_tile(c, x + 18, y + 18, ic, 38)
    c.text(x + 68, y + 42, title, 13.5, p["ink"], "heading", upper=True, track=0.06, room=w - 68 - 16)
    for i, line in enumerate(lines):
        c.text(x + 20, y + 80 + i * 22, line, 15, p["text"], "sans", room=w - 36)


def chip_chain(c: Canvas, labels, x, y, size, room):
    p = c.p
    x0 = x
    for i, label in enumerate(labels):
        x += pill(c, x, y, label, size, face="mono", fill=p["tile"], stroke=p["border"], ink=p["text"], pad=11,
                  height=28)
        if i < len(labels) - 1:
            c.add(f'<path d="M{x + 4:.0f} {y + 14} H{x + 15:.0f}" stroke="{p["muted"]}" stroke-width="1.5" '
                  f'marker-end="url(#arrow)"/>')
            x += 22
    if x - x0 > room:
        raise SystemExit(f"chip row too wide ({x - x0:.0f} > {room}): {labels}")


def lane(c: Canvas, x, y, w, h, ic, title, stage):
    p = c.p
    card(c, x, y, w, h, accent=True)
    icon_tile(c, x + 18, y + 16, ic, 38, accent=True)
    size = 10.5
    lw = measure(stage, size, "mono-bold", 0.16, True) + 22
    c.text(x + 68, y + 41, title, 14, p["ink"], "heading", upper=True, track=0.06, room=w - 68 - lw - 30)
    c.add(f'<rect x="{x + w - 18 - lw:.1f}" y="{y + 23}" width="{lw:.1f}" height="24" rx="12" '
          f'fill="{p["signal_soft"]}" stroke="{p["signal"]}" stroke-width="1"/>')
    c.text(x + w - 18 - lw / 2, y + 39, stage, size, p["signal"], "mono-bold", anchor="middle", upper=True,
           track=0.16)


def flow(p):
    c = Canvas(p)
    W, H = 1200, 444
    mid, card_h = 206, 138
    cy0 = mid - card_h // 2
    step_card(c, 22, cy0, 218, card_h, "folder", "Your files", ["LICENSE files, sources,", "vendored dependencies"])
    step_card(c, 262, cy0, 218, card_h, "filter", "Skip binaries", ["images, fonts, archives", "(-binary keeps them)"])
    lx, lw = 524, 362
    top, top_h, bot, bot_h = 24, 172, 218, 172
    lane(c, lx, top, lw, top_h, "tag", "SPDX tags", "stage 1")
    c.text(lx + 20, top + 88, "SPDX-License-Identifier: EUPL-1.2", 14, p["ink"], "mono", room=lw - 40)
    chip_chain(c, ["parse", "check", "type"], lx + 20, top + 102, 14, lw - 40)
    c.text(lx + 20, top + 158, "what the author declares", 14.5, p["muted"], "sans", room=lw - 40)
    lane(c, lx, bot, lw, bot_h, "doc", "License texts", "stage 2")
    chip_chain(c, ["tokenise", "filter", "q-grams"], lx + 20, bot + 70, 14, lw - 40)
    chip_chain(c, ["score", "resolve overlaps"], lx + 20, bot + 108, 14, lw - 40)
    c.text(lx + 20, bot + 158, "what the file contains", 14.5, p["muted"], "sans", room=lw - 40)
    rx, rw = 928, 250
    step_card(c, rx, cy0, rw, card_h, "list", "Results", ["SPDX ID, type, confidence,", "lines · text or -json"])
    nh = 88
    card(c, rx, bot + bot_h - nh, rw, nh, dashed=True)
    c.text(rx + 20, bot + bot_h - nh + 36, "Next stages", 13.5, p["text"], "heading", upper=True, track=0.06,
           room=rw - 40)
    c.text(rx + 20, bot + bot_h - nh + 64, "curation, EU policy, SBOM", 15, p["muted"], "sans", room=rw - 34)
    a = f'stroke="{p["muted"]}" stroke-width="1.5" fill="none" marker-end="url(#arrow)"'
    t, m = top + top_h / 2, bot + bot_h / 2
    c.add(f'<path d="M240 {mid} H256" {a}/>',
          f'<path d="M480 {mid - 16} C502 {mid - 16}, 496 {t:.0f}, {lx - 6} {t:.0f}" {a}/>',
          f'<path d="M480 {mid + 16} C502 {mid + 16}, 496 {m:.0f}, {lx - 6} {m:.0f}" {a}/>',
          f'<path d="M{lx + lw} {t:.0f} C{lx + lw + 24} {t:.0f}, {rx - 22} {mid - 16}, {rx - 6} {mid - 16}" {a}/>',
          f'<path d="M{lx + lw} {m:.0f} C{lx + lw + 24} {m:.0f}, {rx - 22} {mid + 16}, {rx - 6} {mid + 16}" {a}/>',
          f'<path d="M{rx + rw / 2:.0f} {cy0 + card_h} V{bot + bot_h - nh - 6}" stroke="{p["muted"]}" '
          f'stroke-width="1.5" fill="none" stroke-dasharray="4 5" marker-end="url(#arrow)"/>')
    c.add(f'<rect x="24" y="{H - 31}" width="7" height="7" rx="1.5" fill="{p["signal"]}"/>')
    c.text(40, H - 23.5, "Both readings are reported side by side: a file whose tag and text disagree "
           "needs a person to look at it.", 14.5, p["muted"], "sans", room=1136)
    return svg(c, W, H, "How a scan works",
               "Flow: files are read, binary files skipped, SPDX tags parsed, checked and typed (stage 1), license "
               "texts matched by tokenising, filtering, q-gram search, scoring and overlap resolution (stage 2), "
               "and the results reported as text or JSON for the next stages of the pipeline.")


# --- pipeline ---------------------------------------------------------------------------

PIPELINE = [
    ("Tags & REUSE", ["SPDX tags: done", "REUSE.toml: planned"], True),
    ("Text matching", ["license texts, notices,", "copyright lines"], True),
    ("Curation", ["SHA-256 result cache,", "human overrides"], False),
    ("EU policy", ["EUPL compatibility,", "network clauses"], False),
    ("SBOM & reports", ["SPDX, CycloneDX,", "NOTICE, audit trail"], False),
]


def pipeline(p):
    c = Canvas(p)
    W, H = 1200, 292
    x0, y0, w, h, step, notch = 22, 28, 240, 140, 229, 20
    for i, (title, lines, here) in enumerate(PIPELINE):
        x = x0 + i * step
        pts = [(x, y0), (x + w - notch, y0), (x + w, y0 + h / 2), (x + w - notch, y0 + h), (x, y0 + h)]
        if i:
            pts.append((x + notch, y0 + h / 2))
        d = "M" + " L".join(f"{a:.0f} {b:.0f}" for a, b in pts) + " Z"
        if here:
            c.add(f'<path d="{d}" fill="{p["card"]}" stroke="{p["signal"]}" stroke-width="1.5" '
                  f'stroke-linejoin="round" filter="url(#shadow)"/>')
        else:
            c.add(f'<path d="{d}" fill="none" stroke="{p["border"]}" stroke-width="1.3" '
                  f'stroke-dasharray="6 5" stroke-linejoin="round"/>')
        tx = x + (notch if i else 0) + 18
        number_tile(c, tx, y0 + 20, i + 1, 28, accent=here)
        c.text(tx + 40, y0 + 39, title, 12.5, p["ink"] if here else p["text"], "heading", upper=True, track=0.04,
               room=w - (tx - x) - 40 - 12)
        for j, line in enumerate(lines):
            c.text(tx, y0 + 86 + j * 22, line, 15, p["text"] if here else p["muted"], "sans",
                   room=w - (tx - x) - notch - 6)
    bx0, bx1, by = x0 + 6, x0 + step + w - notch - 6, y0 + h + 16
    mid = (bx0 + bx1) / 2
    c.add(f'<path d="M{bx0} {by} V{by + 10} H{bx1} V{by}" fill="none" stroke="{p["signal"]}" stroke-width="2" '
          f'stroke-linecap="round" stroke-linejoin="round"/>')
    label = f"{PROJECT} · this repository"
    lw = measure(label, 15, "sans-bold") + 40
    c.add(f'<rect x="{mid - lw / 2:.1f}" y="{by + 24}" width="{lw:.1f}" height="38" rx="19" fill="{p["inverse"]}" '
          f'filter="url(#shadow)"/>')
    c.text(mid, by + 48.5, label, 15, p["on_inverse"], "sans-bold", anchor="middle", room=bx1 - bx0)
    cx0, cx1 = x0 + 2 * step + notch + 6, x0 + 4 * step + w - 6
    c.add(f'<path d="M{cx0} {by} V{by + 10} H{cx1} V{by}" fill="none" stroke="{p["muted"]}" stroke-width="1.5" '
          f'stroke-dasharray="4 5" stroke-linecap="round"/>')
    c.text((cx0 + cx1) / 2, by + 48, "Other stages of the pipeline · planned", 11.5, p["muted"], "mono",
           anchor="middle", upper=True, track=0.14, room=cx1 - cx0)
    return svg(c, W, H, "The license-compliance pipeline",
               f"Five stages: tags and REUSE, text matching, curation, EU policy, SBOM and reports. "
               f"{PROJECT} covers SPDX tags in stage 1 and all of stage 2.")


# --- main -------------------------------------------------------------------------------


def build() -> dict[str, str]:
    files = {}
    for theme, p in PALETTE.items():
        files[f"banner-{theme}.svg"] = banner(p)
        files[f"mindmap-{theme}.svg"] = mindmap(p)
        files[f"flow-{theme}.svg"] = flow(p)
        files[f"pipeline-{theme}.svg"] = pipeline(p)
    files["social-preview.svg"] = social(PALETTE["dark"])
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
            print(f"wrote {path.relative_to(ROOT)} ({len(content.encode()) // 1024} KiB)")
    if stale:
        print("out of date, run scripts/brand/build_brand_assets.py:", ", ".join(stale), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
