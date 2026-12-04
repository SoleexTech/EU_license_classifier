#!/usr/bin/env python3
"""Build the README banner, diagrams and footer in the Soleex BV brand.

    pip install -r scripts/brand/requirements.txt
    scripts/brand/build_brand_assets.py            write .github/assets/*.svg
    scripts/brand/build_brand_assets.py --check    exit 1 if a committed file differs

The look follows the Soleex BV website: Geist for titles and text, Geist
Mono for labels, Orbitron for the SOLEEX wordmark and big numbers; titles
that end on a full stop in signal green; the hero's chrome title over a
green bar inside a frame of green corners; matte "clay" pills with a raised
disc; the ecosystem's sphere hub, round nodes and circuit traces; and the
footer wordmark written in 0s and 1s, a few of them scattered in green.
Every README image comes in the site's dark theme and its light one; the
README shows the one that matches the reader's GitHub theme with <picture>
and prefers-color-scheme:

    banner-{light,dark}.svg     the README header
    mindmap-{light,dark}.svg    the project at a glance
    flow-{light,dark}.svg       how a scan works, from files to results
    pipeline-{light,dark}.svg   the five-stage pipeline and what this repository covers
    footer-{light,dark}.svg     the closing SOLEEX wordmark in binary
    social-preview.svg          1280 x 640 social card (export it to PNG for GitHub)

GitHub shows README images without web fonts, so the text is drawn as
glyph outlines: the fonts in scripts/brand/fonts are shaped with HarfBuzz,
kerning included, and each glyph is defined once per image and reused.
The images look the same on every system, and every label is measured
exactly against its box: one that does not fit stops the build. The
binary wordmark and the halftone mark are sampled from the glyph and mark
outlines, and the scattered digits come from a fixed simulation of the
site's particles, so every build gives the same bytes.

The colours are in PALETTE, the labels and numbers in the content tables
below; change them and rebuild. Fonts: Geist, Geist Mono and Orbitron,
under the SIL Open Font License 1.1 (licence files next to them). The
Soleex mark (scripts/brand/soleex-mark.svg) belongs to Soleex BV and is
not covered by this repository's Apache-2.0 licence.
"""

from __future__ import annotations

import argparse
import bisect
import colorsys
import io
import math
import re
import sys
from functools import lru_cache
from pathlib import Path

try:
    import brotli  # noqa: F401  fontTools needs it to read .woff2
    import uharfbuzz as hb
    from fontTools.pens.basePen import BasePen
    from fontTools.pens.svgPathPen import SVGPathPen
    from fontTools.pens.transformPen import TransformPen
    from fontTools.svgLib.path import parse_path
    from fontTools.ttLib import TTFont
except ImportError:  # pragma: no cover
    sys.exit("needs fonttools, uharfbuzz and brotli: pip install -r scripts/brand/requirements.txt")

BRAND_DIR = Path(__file__).resolve().parent
ROOT = BRAND_DIR.parent.parent
OUT = ROOT / ".github" / "assets"

PROJECT = "EU_license_classifier"
OWNER = "Soleex BV"

# --- brand ------------------------------------------------------------------------


def hsl(h: float, s: float, l: float) -> str:
    r, g, b = colorsys.hls_to_rgb(h / 360, l / 100, s / 100)
    return "#%02x%02x%02x" % (round(r * 255), round(g * 255), round(b * 255))


def mix(a: str, b: str, t: float) -> str:
    """a laid over b at opacity t, as one solid colour."""
    ca = [int(a[i:i + 2], 16) for i in (1, 3, 5)]
    cb = [int(b[i:i + 2], 16) for i in (1, 3, 5)]
    return "#%02x%02x%02x" % tuple(round(x * t + y * (1 - t)) for x, y in zip(ca, cb))


def _clay(surface: str) -> dict:
    """The website's CTA pills (src/index.css, "CTA system") for one surface.

    Each pill: its label colour, a vertical fill, inset shading (dy, blur,
    colour, opacity), a 1 px inner edge, and a disc in the opposite tone.
    On a light surface the two pills swap tones, as on the site.
    """
    white_pill = dict(fg="#111111", fill=("#f1f1f0", "#e6e6e5"),
                      inset=[(2, 1.5, "#ffffff", 0.9), (-3, 6, "#000000", 0.13)], edge=("#000000", 0.05))
    black_pill = dict(fg="#ffffff", fill=("#202020", "#161616"),
                      inset=[(1.5, 1, "#ffffff", 0.1), (-3, 6, "#000000", 0.45)],
                      edge=("#ffffff", 0.07) if surface == "dark" else ("#000000", 0.6))
    black_disc = dict(disc=("#2b2b2b", "#171717", "#101010"), disc_fg="#ffffff",
                      disc_inset=[(1.5, 1, "#ffffff", 0.13), (-2, 4, "#000000", 0.55)])
    white_disc = dict(disc=("#f8f8f7", "#e9e9e8", "#dcdcdb"), disc_fg="#111111",
                      disc_inset=[(1.5, 1, "#ffffff", 1.0), (-2, 4, "#000000", 0.16)])
    if surface == "dark":
        drop = [(12, 24, -12, "#000000", 0.85), (3, 6, -1, "#000000", 0.45)]
        return dict(primary={**white_pill, **black_disc}, elegant={**black_pill, **white_disc}, drop=drop,
                    disc_drop=(2, 5, -1, "#000000", 0.45))
    drop = [(10, 20, -12, "#000000", 0.4), (2, 5, -1, "#000000", 0.18)]
    light_pill = dict(fg="#111111", fill=("#fbfbfa", "#efefee"),
                      inset=[(2, 1.5, "#ffffff", 1.0), (-3, 6, "#000000", 0.07)], edge=("#000000", 0.16))
    return dict(primary={**black_pill, **white_disc}, elegant={**light_pill, **black_disc}, drop=drop,
                disc_drop=(2, 5, -1, "#000000", 0.3))


# The site's tokens (src/index.css on the website): the dark theme is the
# brand default, the light one its :root[data-theme="light"] twin. Text
# tints are the site's foreground opacities laid over the page as solid
# colours; card, hub and node colours are its numbers cards and ecosystem.
_CHARCOAL = hsl(217, 16, 7)
_INK = hsl(222, 22, 9)
PALETTE = {
    "dark": dict(
        bg0=_CHARCOAL, bg1=hsl(220, 14, 10), ink="#ffffff",
        chrome=(hsl(0, 0, 56), "#ffffff"),
        signal=hsl(145, 68, 67), on_signal=_CHARCOAL, live=hsl(145, 70, 45),
        card_a=hsl(240, 8, 13), card_b=hsl(240, 11, 9), card_edge=0.09, card_hi=0.08,
        node_a=hsl(220, 12, 15), node_b=hsl(220, 14, 9), node_edge=0.14,
        hub_in=hsl(0, 0, 24), hub_out=hsl(0, 0, 8), glow=0.07,
        shadow="#000000", deep=0.75, contact=0.45,
        trace=0.3, trace_dash=0.16, wordmark=0.2,
        clay=_clay("dark"),
    ),
    "light": dict(
        bg0=hsl(220, 20, 97), bg1=hsl(220, 18, 94), ink=_INK,
        chrome=None,  # titles are solid ink on light: the sheen reads as washed-out grey
        signal=hsl(150, 65, 30), on_signal="#ffffff", live=hsl(145, 70, 32),
        card_a="#ffffff", card_b=hsl(220, 20, 96), card_edge=0.11, card_hi=0.0,
        node_a="#ffffff", node_b=hsl(220, 16, 92), node_edge=0.14,
        hub_in="#ffffff", hub_out=hsl(220, 16, 90), glow=0.0,
        shadow=_INK, deep=0.16, contact=0.10,
        trace=0.3, trace_dash=0.16, wordmark=0.34,  # 0.2 x 1.7: dark ink on light reads fainter
        clay=_clay("light"),
    ),
}


def tint(p: dict, a: float) -> str:
    """The ink at opacity a over the page, as one solid colour."""
    return mix(p["ink"], p["bg0"], a)


# --- type ---------------------------------------------------------------------------

FONT_FILES = {
    "sans": "geist/Geist-Regular.woff2",
    "sans-semibold": "geist/Geist-SemiBold.woff2",
    "mono": "geist-mono/GeistMono-Regular.woff2",
    "mono-bold": "geist-mono/GeistMono-Bold.woff2",
    "orbitron": "orbitron/orbitron-latin-700-normal.woff",
}

LABEL_TRACK = 0.22  # the site's mono labels: uppercase, tracking 0.22em


def _num(v: float) -> str:
    return ("%.1f" % v).rstrip("0").rstrip(".")


class Font:
    def __init__(self, key: str, path: Path):
        tt = TTFont(path)
        tt.flavor = None  # woff/woff2 -> plain sfnt, which HarfBuzz reads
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

    def draw_run(self, run, extra: float, pen) -> float:
        """Draw a shaped run into pen, glyph after glyph; returns the advance."""
        x = 0.0
        for gid, advance, dx, dy in run:
            self.glyphs[self.order[gid]].draw(TransformPen(pen, (1, 0, 0, 1, x + dx, dy)))
            x += advance + extra
        return x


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


# --- outlines as areas (for the binary wordmark and the halftone mark) --------------


class _FlattenPen(BasePen):
    """Collects contours as polygons, curves cut into short lines, mapped by xform."""

    def __init__(self, xform=(1, 0, 0, 1, 0, 0), steps=10):
        super().__init__(None)
        self.xform, self.steps, self.polys = xform, steps, []

    def _map(self, pt):
        a, b, c, d, e, f = self.xform
        return (a * pt[0] + c * pt[1] + e, b * pt[0] + d * pt[1] + f)

    def _moveTo(self, pt):
        self.polys.append([self._map(pt)])

    def _lineTo(self, pt):
        self.polys[-1].append(self._map(pt))

    def _curveToOne(self, p1, p2, p3):
        p0 = self._getCurrentPoint()
        for i in range(1, self.steps + 1):
            t = i / self.steps
            u = 1 - t
            self.polys[-1].append(self._map((
                u ** 3 * p0[0] + 3 * u * u * t * p1[0] + 3 * u * t * t * p2[0] + t ** 3 * p3[0],
                u ** 3 * p0[1] + 3 * u * u * t * p1[1] + 3 * u * t * t * p2[1] + t ** 3 * p3[1])))

    def _closePath(self):
        pass

    def _endPath(self):
        pass


class Area:
    """A filled outline (non-zero rule), tested a row at a time."""

    def __init__(self, polys):
        self.edges = [(x0, y0, x1, y1) for poly in polys
                      for (x0, y0), (x1, y1) in zip(poly, poly[1:] + poly[:1]) if y0 != y1]

    @lru_cache(maxsize=None)
    def spans(self, y: float):
        """The [start, end) x intervals inside the area on row y."""
        cuts = sorted((x0 + (y - y0) * (x1 - x0) / (y1 - y0), 1 if y1 > y0 else -1)
                      for x0, y0, x1, y1 in self.edges if min(y0, y1) <= y < max(y0, y1))
        out, wind, start = [], 0, 0.0
        for x, d in cuts:
            before, wind = wind, wind + d
            if before == 0 and wind != 0:
                start = x
            elif before != 0 and wind == 0:
                out.append((start, x))
        return out

    def inside(self, x: float, y: float) -> bool:
        spans = self.spans(y)
        i = bisect.bisect_right([a for a, _ in spans], x) - 1
        return i >= 0 and x < spans[i][1]


@lru_cache(maxsize=None)
def mark_path() -> str:
    source = (BRAND_DIR / "soleex-mark.svg").read_text(encoding="utf-8")
    d = re.search(r'\sd="([^"]+)"', source).group(1)
    return " ".join(d.replace("&#xA;", " ").replace("&#10;", " ").split())


MARK_BOX = (58.66, 43.09, 683.45, 682.99)  # the mark's viewBox: x, y, width, height


def mark_area(x: float, y: float, size: float) -> Area:
    """The Soleex mark as an area, size px square with its top left corner at x, y."""
    bx, by, bw, bh = MARK_BOX
    k = size / max(bw, bh)
    pen = _FlattenPen((k, 0, 0, k, x - bx * k, y - by * k))
    parse_path(mark_path(), pen)
    return Area(pen.polys)


# --- canvas ---------------------------------------------------------------------------


class Canvas:
    """The body of one SVG, the glyphs and the defs it uses."""

    def __init__(self, p: dict):
        self.p = p
        self.glyph_defs: dict[str, str] = {}
        self.defs: dict[str, str] = {}
        self.parts: list[str] = []
        self.uses_mark = False

    def add(self, *parts: str) -> None:
        self.parts.extend(parts)

    def define(self, key: str, markup: str) -> str:
        """Add a def once; returns its id."""
        self.defs.setdefault(key, markup)
        return key

    def glyph(self, f: Font, gid: int) -> str | None:
        if not f.path(gid):
            return None
        ref = f"{f.tag}g{gid}"
        self.glyph_defs.setdefault(ref, f.path(gid))
        return ref

    def text(self, x, y, s, size, fill, face="sans", *, anchor="start", room=None, track=0.0,
             upper=False, dot=None) -> float:
        """Draw s with its baseline at y and return its width; stop if it is wider than room.

        fill "chrome" draws the website's silver sheen (dark theme only). dot,
        a colour, ends the text on a full stop in that colour, as the site's
        titles end on a green one.
        """
        p = self.p
        f = font(face)
        if upper:
            s = s.upper()
        full = s + "." if dot else s
        width = measure(full, size, face, track)
        if room is not None and width > room + 0.01:
            raise SystemExit(f"label too wide ({width:.1f} > {room:.1f} px): {full!r}")
        x0 = x - width / 2 if anchor == "middle" else x - width if anchor == "end" else x
        scale = size / f.upem
        extra = track * f.upem
        run = f.shape(full)
        group = f'<g transform="translate({x0:.1f} {y:.1f}) scale({scale:.5f} {-scale:.5f})"'
        if fill == "chrome" and not p["chrome"]:
            fill = p["ink"]
        if fill == "chrome":
            body = run[:-1] if dot else run
            pen = SVGPathPen(f.glyphs, ntos=_num)
            span = f.draw_run(body, extra, pen) - extra
            gid = self.chrome(span)
            inner = [f'<path d="{pen.getCommands()}" fill="url(#{gid})"/>']
            if dot:
                pen = SVGPathPen(f.glyphs, ntos=_num)
                f.draw_run([(run[-1][0], 0, run[-1][2], run[-1][3])], 0, TransformPen(pen, (1, 0, 0, 1, span + extra, 0)))
                inner.append(f'<path d="{pen.getCommands()}" fill="{dot}"/>')
            self.parts.append(f'{group}>{"".join(inner)}</g>')
            return width
        pen_x, uses = 0, []
        for i, (gid, advance, dx, dy) in enumerate(run):
            ref = self.glyph(f, gid)
            if ref:
                colour = f' fill="{dot}"' if dot and i == len(run) - 1 else ""
                uses.append(f'<use href="#{ref}" x="{_num(pen_x + dx)}"' + (f' y="{_num(dy)}"' if dy else "")
                            + f"{colour}/>")
            pen_x += advance + extra
        self.parts.append(f'{group} fill="{fill}">{"".join(uses)}</g>')
        return width

    def label(self, x, y, s, size, fill, *, anchor="start", room=None, bold=False) -> float:
        """The site's mono label: uppercase, widely tracked."""
        return self.text(x, y, s, size, fill, "mono-bold" if bold else "mono", anchor=anchor, room=room,
                         track=LABEL_TRACK, upper=True)

    def chrome(self, span: float) -> str:
        """The site's sheen: grey, white, grey, caught mid-sweep, across span font units."""
        edge, mid = self.p["chrome"]
        # The site paints a 200%-wide gradient and slides it; this is the frame a
        # quarter of the way through, white three quarters along the text.
        gid = f"chrome{len([k for k in self.defs if k.startswith('chrome')])}"
        return self.define(gid, (
            f'<linearGradient id="{gid}" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="{span:.0f}" y2="0">'
            f'<stop offset="0" stop-color="{mix(mid, edge, 0.25)}"/><stop offset="0.75" stop-color="{mid}"/>'
            f'<stop offset="1" stop-color="{mix(mid, edge, 0.75)}"/></linearGradient>'))

    def mark(self, x, y, size, fill) -> None:
        """The Soleex mark, size px square, top left corner at x, y."""
        self.uses_mark = True
        self.parts.append(f'<use href="#soleex-mark" x="{x:.1f}" y="{y:.1f}" width="{size}" height="{size}" '
                          f'fill="{fill}"/>')

    # -- effects ------------------------------------------------------------------

    def shadow(self, key: str, drops=(), insets=(), edge=None) -> str:
        """A filter made of CSS-like box shadows, defined once per canvas.

        drops: (dy, blur, spread, colour, opacity), cast below the shape;
        insets: (dy, blur, colour, opacity), shading inside it; edge: a 1 px
        inner line (colour, opacity). As in CSS, blur is twice the deviation.
        """
        if key in self.defs:
            return key
        prims, merge = [], []
        for i, (dy, blur, spread, colour, opacity) in enumerate(drops):
            src = "SourceAlpha"
            if spread:
                prims.append(f'<feMorphology in="SourceAlpha" operator="{"erode" if spread < 0 else "dilate"}" '
                             f'radius="{abs(spread)}" result="m{i}"/>')
                src = f"m{i}"
            prims += [f'<feGaussianBlur in="{src}" stdDeviation="{blur / 2:g}" result="b{i}"/>',
                      f'<feOffset in="b{i}" dy="{dy}" result="o{i}"/>',
                      f'<feFlood flood-color="{colour}" flood-opacity="{opacity}"/>',
                      f'<feComposite in2="o{i}" operator="in" result="d{i}"/>']
            merge.append(f"d{i}")
        merge.append("SourceGraphic")
        for i, (dy, blur, colour, opacity) in enumerate(insets):
            prims += [f'<feOffset in="SourceAlpha" dy="{dy}" result="io{i}"/>',
                      f'<feGaussianBlur in="io{i}" stdDeviation="{blur / 2:g}" result="ib{i}"/>',
                      f'<feComposite in="SourceAlpha" in2="ib{i}" operator="out" result="ic{i}"/>',
                      f'<feFlood flood-color="{colour}" flood-opacity="{opacity}"/>',
                      f'<feComposite in2="ic{i}" operator="in" result="i{i}"/>']
            merge.append(f"i{i}")
        if edge:
            prims += ['<feMorphology in="SourceAlpha" operator="erode" radius="1" result="er"/>',
                      '<feComposite in="SourceAlpha" in2="er" operator="out" result="ring"/>',
                      f'<feFlood flood-color="{edge[0]}" flood-opacity="{edge[1]}"/>',
                      '<feComposite in2="ring" operator="in" result="edge"/>']
            merge.append("edge")
        nodes = "".join(f'<feMergeNode in="{m}"/>' for m in merge)
        return self.define(key, f'<filter id="{key}" x="-30%" y="-40%" width="160%" height="230%" '
                                f'color-interpolation-filters="sRGB">{"".join(prims)}<feMerge>{nodes}</feMerge></filter>')

    def gradient(self, key: str, stops, *, x2=0, y2=1, radial=None) -> str:
        """A linear (top to bottom by default) or radial gradient over the shape's box."""
        stop = "".join(f'<stop offset="{o:g}" stop-color="{c}"' + (f' stop-opacity="{a:g}"' if a != 1 else "") + "/>"
                       for o, c, a in stops)
        if radial:
            cx, cy, r = radial
            return self.define(key, f'<radialGradient id="{key}" cx="{cx:g}" cy="{cy:g}" fx="{cx:g}" fy="{cy:g}" '
                                    f'r="{r:g}">{stop}</radialGradient>')
        return self.define(key, f'<linearGradient id="{key}" x1="0" y1="0" x2="{x2:g}" y2="{y2:g}">{stop}</linearGradient>')


def svg(c: Canvas, width: int, height: int, title: str, desc: str, *, frame=True) -> str:
    p = c.p
    glyphs = "\n".join(f'  <path id="{k}" d="{d}"/>' for k, d in c.glyph_defs.items())
    defs = "".join(f"  {d}\n" for d in c.defs.values())
    mark = (f'  <symbol id="soleex-mark" viewBox="{" ".join(map(str, MARK_BOX))}"><path d="{mark_path()}"/></symbol>\n'
            if c.uses_mark else "")
    box = f'x="1" y="1" width="{width - 2}" height="{height - 2}" rx="16"'
    page = (f'<rect {box} fill="url(#bg)"/>\n<rect {box} fill="url(#vignette)"/>\n'
            f'<rect {box} fill="none" stroke="{tint(p, 0.12)}" stroke-width="1.5"/>\n') if frame else ""
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" role="img" aria-labelledby="title desc">
<title id="title">{esc(title)}</title>
<desc id="desc">{esc(desc)}</desc>
<defs>
  <linearGradient id="bg" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="{p["bg0"]}"/>
    <stop offset="1" stop-color="{p["bg1"]}"/>
  </linearGradient>
  <radialGradient id="vignette" cx="0.5" cy="0.42" r="0.62">
    <stop offset="0" stop-color="{p["ink"]}" stop-opacity="{0.035 if p["chrome"] else 0}"/>
    <stop offset="1" stop-color="{p["ink"]}" stop-opacity="0"/>
  </radialGradient>
{defs}{mark}{glyphs}
</defs>
{page}{chr(10).join(c.parts)}
</svg>
"""


# --- shared pieces ---------------------------------------------------------------------

# Line icons on a 24 px grid, drawn like the site's (lucide, thin strokes).
ICONS = {
    "search": '<circle cx="11" cy="11" r="7"/><path d="M20 20 L16 16"/>',
    "tag": '<path d="M12.6 2.6 A2 2 0 0 0 11.2 2 H4 A2 2 0 0 0 2 4 V11.2 A2 2 0 0 0 2.6 12.6 L11.3 21.3 A2.4 2.4 0 0 0 14.7 21.3 L21.3 14.7 A2.4 2.4 0 0 0 21.3 11.3 Z"/><circle cx="7.5" cy="7.5" r="1.2"/>',
    "book": '<path d="M2 3 H8 A4 4 0 0 1 12 7 V21 A3 3 0 0 0 9 18 H2 Z"/><path d="M22 3 H16 A4 4 0 0 0 12 7 V21 A3 3 0 0 1 15 18 H22 Z"/>',
    "terminal": '<path d="M4 17 L10 11 L4 5"/><path d="M12 19 H20"/>',
    "shield": '<path d="M20 13 C20 18 16.5 20.5 12.3 22 A1 1 0 0 1 11.7 22 C7.5 20.5 4 18 4 13 V6 A1 1 0 0 1 5 5 C7 5 9.5 3.8 11.2 2.3 A1.2 1.2 0 0 1 12.8 2.3 C14.5 3.8 17 5 19 5 A1 1 0 0 1 20 6 Z"/><path d="M9 12 L11 14 L15 10"/>',
    "flow": '<rect x="16" y="16" width="6" height="6" rx="1"/><rect x="2" y="16" width="6" height="6" rx="1"/><rect x="9" y="2" width="6" height="6" rx="1"/><path d="M5 16 V13 A1 1 0 0 1 6 12 H18 A1 1 0 0 1 19 13 V16"/><path d="M12 12 V8"/>',
    "folder": '<path d="M20 20 A2 2 0 0 0 22 18 V8 A2 2 0 0 0 20 6 H12.1 A2 2 0 0 1 10.4 5.1 L9.6 3.9 A2 2 0 0 0 7.9 3 H4 A2 2 0 0 0 2 5 V18 A2 2 0 0 0 4 20 Z"/>',
    "filter": '<path d="M22 3 H2 L10 12.5 V19 L14 21 V12.5 Z"/>',
    "doc": '<path d="M15 2 H6 A2 2 0 0 0 4 4 V20 A2 2 0 0 0 6 22 H18 A2 2 0 0 0 20 20 V7 Z"/><path d="M14 2 V6 A2 2 0 0 0 16 8 H20"/><path d="M8 13 H16 M8 17 H16"/>',
    "list": '<path d="M8 6 H21 M8 12 H21 M8 18 H21"/><path d="M3 6 H3.01 M3 12 H3.01 M3 18 H3.01"/>',
}


def icon(c: Canvas, cx, cy, name, size, colour, width=1.5):
    k = size / 24
    c.add(f'<g transform="translate({cx - 12 * k:.1f} {cy - 12 * k:.1f}) scale({k:.3f})" fill="none" '
          f'stroke="{colour}" stroke-width="{width / k:.2f}" stroke-linecap="round" stroke-linejoin="round">'
          f'{ICONS[name]}</g>')


def card(c: Canvas, x, y, w, h, *, r=14, planned=False, accent=False):
    """The site's numbers card: a lit gradient, a fine rim, a deep soft shadow."""
    p = c.p
    if planned:
        c.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="none" stroke="{tint(p, 0.22)}" '
              f'stroke-width="1.2" stroke-dasharray="5 6"/>')
        return
    fill = c.gradient("card", [(0, p["card_a"], 1), (1, p["card_b"], 1)], x2=1, y2=1)
    lift = c.shadow("lift", drops=[(22, 44, -14, p["shadow"], p["deep"]), (2, 6, -1, p["shadow"], p["contact"])])
    stroke = p["signal"] if accent else p["ink"]
    c.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="url(#{fill})" filter="url(#{lift})"/>',
          f'<rect x="{x + 0.5}" y="{y + 0.5}" width="{w - 1}" height="{h - 1}" rx="{r - 0.5}" fill="none" '
          f'stroke="{stroke}" stroke-opacity="{0.7 if accent else p["card_edge"]}" stroke-width="1"/>')
    if p["card_hi"]:
        hi = c.gradient("card-hi", [(0, "#ffffff", 0), (0.5, "#ffffff", p["card_hi"] * 2), (1, "#ffffff", 0)], x2=1, y2=0)
        c.add(f'<rect x="{x + r}" y="{y + 1}" width="{w - 2 * r}" height="1" fill="url(#{hi})"/>')


def node(c: Canvas, cx, cy, r, name, *, accent=False, satellite=True):
    """An ecosystem node: a small sphere with a line icon and a lit dot on its rim."""
    p = c.p
    fill = c.gradient("node", [(0, p["node_a"], 1), (1, p["node_b"], 1)], radial=(0.5, 0.3, 0.75))
    lift = c.shadow("lift-node", drops=[(8, 18, -6, p["shadow"], p["deep"] * 0.8), (1, 3, 0, p["shadow"], p["contact"])])
    c.add(f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="{r}" fill="url(#{fill})" filter="url(#{lift})"/>',
          f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="{r - 0.5}" fill="none" stroke="{p["signal"] if accent else p["ink"]}" '
          f'stroke-opacity="{0.8 if accent else p["node_edge"]}" stroke-width="1"/>')
    icon(c, cx, cy, name, r * 0.95, p["signal"] if accent else tint(p, 0.85), 1.3)
    if satellite:
        glow = c.define("dot-glow", '<filter id="dot-glow" x="-200%" y="-200%" width="500%" height="500%">'
                                    '<feGaussianBlur stdDeviation="1.6" result="b"/><feMerge><feMergeNode in="b"/>'
                                    '<feMergeNode in="SourceGraphic"/></feMerge></filter>')
        a = math.radians(-45)
        c.add(f'<circle cx="{cx + (r + 1) * math.cos(a):.1f}" cy="{cy + (r + 1) * math.sin(a):.1f}" r="2.4" '
              f'fill="{p["ink"]}" fill-opacity="0.7" filter="url(#{glow})"/>')


def clay(c: Canvas, x, y, label, *, kind="primary", size=15, h=48, glyph="arrow", anchor="start", room=None) -> float:
    """The website's clay pill: label, then a raised disc with an arrow; returns its width."""
    p, spec = c.p, c.p["clay"]
    pill = spec[kind]
    disc_d, inset, pad, gap = h * 0.75, h * 0.125, h * 0.46, h * 0.29
    lw = measure(label, size, "sans-semibold", -0.005)
    if room is not None and lw > room:
        raise SystemExit(f"pill label too wide ({lw:.0f} > {room}): {label!r}")
    w = pad + lw + gap + disc_d + inset
    if anchor == "middle":
        x -= w / 2
    fill = c.gradient(f"clay-{kind}", [(0, pill["fill"][0], 1), (1, pill["fill"][1], 1)])
    body = c.shadow(f"clay-{kind}", drops=spec["drop"], insets=pill["inset"], edge=pill["edge"])
    c.add(f'<rect x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="{h}" rx="{h / 2}" fill="url(#{fill})" '
          f'filter="url(#{body})"/>')
    c.text(x + pad, y + h / 2 + size * 0.36, label, size, pill["fg"], "sans-semibold", track=-0.005)
    dx, dy = x + w - inset - disc_d / 2, y + h / 2
    d0, d1, d2 = pill["disc"]
    disc = c.gradient(f"disc-{kind}", [(0, d0, 1), (0.58, d1, 1), (1, d2, 1)], radial=(0.5, 0.28, 0.877))
    dy0, db, ds, dc, do = spec["disc_drop"]
    rim = c.shadow(f"disc-{kind}", drops=[(dy0, db, ds, dc, do)], insets=pill["disc_inset"])
    c.add(f'<circle cx="{dx:.1f}" cy="{dy:.1f}" r="{disc_d / 2:.1f}" fill="url(#{disc})" filter="url(#{rim})"/>')
    k = disc_d * 0.46 / 24
    paths = {"arrow": "M5 12 H19 M12 5 L19 12 L12 19", "up": "M12 19 V5 M5 12 L12 5 L19 12"}
    c.add(f'<g transform="translate({dx - 12 * k:.1f} {dy - 12 * k:.1f}) scale({k:.3f})" fill="none" '
          f'stroke="{pill["disc_fg"]}" stroke-width="2" stroke-linecap="round" '
          f'stroke-linejoin="round"><path d="{paths[glyph]}"/></g>')
    return w


def live(c: Canvas, x, y, label, size=10.5, *, colour=None) -> float:
    """● LABEL: the site's green live dot and a mono label; returns its width."""
    p = c.p
    colour = colour or p["signal"]
    c.add(f'<circle cx="{x + 3.5:.1f}" cy="{y - size * 0.36:.1f}" r="3.5" fill="{p["live"]}"/>',
          f'<circle cx="{x + 3.5:.1f}" cy="{y - size * 0.36:.1f}" r="6.5" fill="{p["live"]}" fill-opacity="0.18"/>')
    return 14 + c.label(x + 14, y, label, size, colour)


def corners(c: Canvas, x0, y0, x1, y1, arm=22):
    p = c.p
    for x, y, sx, sy in ((x0, y0, 1, 1), (x1, y0, -1, 1), (x0, y1, 1, -1), (x1, y1, -1, -1)):
        c.add(f'<path d="M{x} {y + sy * arm} V{y} H{x + sx * arm}" fill="none" stroke="{p["signal"]}" '
              f'stroke-opacity="0.85" stroke-width="1.5"/>')


# --- banner and social card ------------------------------------------------------------

TAGLINE = "EU-aware license classifier · SPDX tags · Go library and CLI"


def hero(c: Canvas, W, top, size, frame_x, labels, subtitle_size, bottom_pad):
    """The website's hero: corner frame, chrome word over a green bar, divider, subtitle."""
    p = c.p
    cx = W / 2
    x0, x1 = frame_x, W - frame_x
    tl, tr, bl, br = labels
    lsize = 11
    c.label(x0, top - 12, tl, lsize, tint(p, 0.5))
    c.label(x1, top - 12, tr, lsize, tint(p, 0.5), anchor="end")
    line1 = top + size * 0.30 + size * 0.71
    c.text(cx, line1, "EU_license", size, "chrome", "sans-semibold", anchor="middle", track=-0.04, upper=True,
           room=x1 - x0 - 80)
    line2 = line1 + size * 0.9
    word = measure("CLASSIFIER", size, "sans-semibold", -0.04)
    pad = size * 0.12
    bar_top, bar_bottom = line2 - size * 0.83, line2 + size * 0.17
    c.add(f'<rect x="{cx - word / 2 - pad:.1f}" y="{bar_top:.1f}" width="{word + 2 * pad:.1f}" '
          f'height="{bar_bottom - bar_top:.1f}" fill="{p["signal"]}"/>')
    c.text(cx, line2, "classifier", size, p["on_signal"], "sans-semibold", anchor="middle", track=-0.04, upper=True)
    rule = bar_bottom + size * 0.22
    c.add(f'<rect x="{cx - 48}" y="{rule:.1f}" width="96" height="1" fill="{tint(p, 0.3)}"/>')
    sub = rule + size * 0.22 + subtitle_size * 1.05
    c.text(cx, sub, TAGLINE, subtitle_size, tint(p, 0.72), "sans", anchor="middle", room=x1 - x0 - 60)
    bottom = sub + bottom_pad
    corners(c, x0, top, x1, bottom)
    c.label(x0, bottom + 22, bl, lsize * 1.1, p["signal"])
    c.label(x1, bottom + 22, br, lsize * 1.1, p["signal"], anchor="end")
    return bottom + 22


def ring_mark(c: Canvas, cx, cy, r):
    """The hero's closing mark: the Soleex mark in a thin ring, softly lit."""
    p = c.p
    if p["glow"]:
        glow = c.gradient("hub-glow", [(0, p["ink"], p["glow"]), (1, p["ink"], 0)], radial=(0.5, 0.5, 0.5))
        c.add(f'<circle cx="{cx}" cy="{cy:.1f}" r="{r * 1.9:.1f}" fill="url(#{glow})"/>')
    c.add(f'<circle cx="{cx}" cy="{cy:.1f}" r="{r}" fill="none" stroke="{p["ink"]}" stroke-opacity="0.2"/>')
    c.mark(cx - r * 0.62, cy - r * 0.62, round(r * 1.24, 1), tint(p, 0.7))


def banner(p):
    c = Canvas(p)
    W = 1200
    end = hero(c, W, 64, 92, 150, ("SLX / License classifier", "EU · SPDX · Go", "Open source", "Apache-2.0"), 21, 30)
    return svg(c, W, int(end + 30), PROJECT,
               f"{PROJECT} by {OWNER}: an EU-aware license text classifier with SPDX tag reading, "
               "a Go library and a command-line tool.")


def social(p):
    c = Canvas(p)
    W, H = 1280, 640
    end = hero(c, W, 104, 124, 120, ("SLX / License classifier", "EU · SPDX · Go", "Open source", "Apache-2.0"),
               27, 40)
    ring_mark(c, W / 2, end + 52, 30)
    if end + 52 + 34 > H - 20:
        raise SystemExit(f"social card content ends at {end + 86:.0f}, past {H - 20}")
    return svg(c, W, H, PROJECT, f"Social preview of {PROJECT}, by {OWNER}.")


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


def halftone_mark(c: Canvas, cx, cy, size):
    """The Soleex mark as a print halftone, as on the website's ecosystem hub.

    Round dots on a fine grid, each sized by how much of its cell the mark
    covers and by a diagonal tone: full at the bottom left, fine at the top
    right (the site's StepMark, halftone glyph).
    """
    p = c.p
    x0, y0 = cx - size / 2, cy - size / 2
    area = mark_area(x0, y0, size)
    step = max(3.4, size / 30)
    cols = int(size // step)
    off = (size - cols * step) / 2
    dots = []
    for r in range(cols):
        rows = [y0 + off + (r + (b + 0.5) / 4) * step for b in range(4)]
        for q in range(cols):
            hit = sum(area.inside(x0 + off + (q + (a + 0.5) / 4) * step, yy) for a in range(4) for yy in rows)
            v = hit / 16
            if v < 0.12:
                continue
            x, y = off + (q + 0.5) * step, off + (r + 0.5) * step
            tone = 1 - 0.62 * ((x / size + (1 - y / size)) / 2)
            dot = min(1, math.sqrt(v) * (0.32 + 0.78 * tone))
            dots.append(f'<circle cx="{x0 + x:.1f}" cy="{y0 + y:.1f}" r="{step * 0.56 * dot:.2f}"/>')
    c.add(f'<g fill="{p["ink"]}" fill-opacity="0.92">{"".join(dots)}</g>')


def hub(c: Canvas, cx, cy, d):
    """The ecosystem hub: a dark sphere ringed by ripples, the mark inside in halftone."""
    p = c.p
    r = d / 2
    for i in range(3):
        c.add(f'<ellipse cx="{cx}" cy="{cy + r * 0.68:.1f}" rx="{r * 0.72 + i * 22:.1f}" ry="{r * 0.26 + i * 14:.1f}" '
              f'fill="none" stroke="{p["ink"]}" stroke-opacity="{0.10 - i * 0.025:.3f}" stroke-width="1"/>')
    if p["glow"]:
        glow = c.gradient("hub-glow", [(0, p["ink"], p["glow"]), (1, p["ink"], 0)], radial=(0.5, 0.5, 0.5))
        c.add(f'<circle cx="{cx}" cy="{cy:.1f}" r="{r * 1.7:.1f}" fill="url(#{glow})"/>')
    fill = c.gradient("hub", [(0, p["hub_in"], 1), (0.7, p["hub_out"], 1), (1, p["hub_out"], 1)], radial=(0.5, 0.5, 0.5))
    lift = c.shadow("lift-hub", drops=[(16, 36, -8, p["shadow"], p["deep"]), (2, 6, 0, p["shadow"], p["contact"])])
    c.add(f'<circle cx="{cx}" cy="{cy:.1f}" r="{r}" fill="url(#{fill})" filter="url(#{lift})"/>',
          f'<circle cx="{cx}" cy="{cy:.1f}" r="{r - 0.5}" fill="none" stroke="{p["ink"]}" stroke-opacity="0.12"/>')
    halftone_mark(c, cx, cy, d * 0.62)


def trace(c: Canvas, pts, *, strong=True, data_at=None):
    """A circuit trace through pts, corners rounded, a dot at each end."""
    p = c.p
    rad = 10
    d = f"M{pts[0][0]:.1f} {pts[0][1]:.1f}"
    for (ax, ay), (bx, by), (nx, ny) in zip(pts, pts[1:], pts[2:]):
        la = math.hypot(bx - ax, by - ay)
        lb = math.hypot(nx - bx, ny - by)
        k = min(rad, la / 2, lb / 2)
        if la == 0 or lb == 0:
            continue
        sx, sy = bx - (bx - ax) / la * k, by - (by - ay) / la * k
        ex, ey = bx + (nx - bx) / lb * k, by + (ny - by) / lb * k
        d += f" L{sx:.1f} {sy:.1f} Q{bx:.1f} {by:.1f} {ex:.1f} {ey:.1f}"
    d += f" L{pts[-1][0]:.1f} {pts[-1][1]:.1f}"
    c.add(f'<path d="{d}" fill="none" stroke="{p["ink"]}" stroke-opacity="{p["trace"]}" stroke-width="1.2" '
          f'stroke-linejoin="round" stroke-linecap="round"/>',
          f'<path d="{d}" fill="none" stroke="{p["ink"]}" stroke-opacity="{p["trace_dash"]}" stroke-width="0.6" '
          f'stroke-dasharray="3 10" stroke-linecap="round"/>')
    for x, y in (pts[0], pts[-1]):
        c.add(f'<circle cx="{x:.1f}" cy="{y:.1f}" r="2.5" fill="{p["ink"]}" fill-opacity="0.4"/>')
    if data_at:
        glow = c.define("dot-glow", '<filter id="dot-glow" x="-200%" y="-200%" width="500%" height="500%">'
                                    '<feGaussianBlur stdDeviation="1.6" result="b"/><feMerge><feMergeNode in="b"/>'
                                    '<feMergeNode in="SourceGraphic"/></feMerge></filter>')
        c.add(f'<circle cx="{data_at[0]:.1f}" cy="{data_at[1]:.1f}" r="2.2" fill="{p["ink"]}" fill-opacity="0.85" '
              f'filter="url(#{glow})"/>')


def mindmap(p):
    c = Canvas(p)
    W, gap, edge = 1200, 24, 24
    cols = [[b for b in MINDMAP if b[0] == side] for side in ("left", "right")]
    col_h = [sum(card_height(b[4]) for b in col) + gap * (len(col) - 1) for col in cols]
    H = max(col_h) + 2 * 30
    cx, cy = W / 2, H / 2 - 34
    hub_d = 150

    positions = []
    for col, x in zip(cols, (edge, W - edge - CARD_W)):
        y = (H - (sum(card_height(b[4]) for b in col) + gap * (len(col) - 1))) / 2
        for b in col:
            positions.append((b, x, y))
            y += card_height(b[4]) + gap

    # traces first, so the hub and the cards sit on top of them
    for i, (b, x, y) in enumerate(positions):
        side = -1 if b[0] == "left" else 1
        row = i % 3
        ty = y + 42
        sy = cy + (row - 1) * 34
        sx = cx + side * math.sqrt(max(0.0, (hub_d / 2) ** 2 - (sy - cy) ** 2))
        # the top trace turns nearest the hub, the others further out, so none cross
        bus = cx + side * (hub_d / 2 + (30 if row == 0 else 60))
        port = x + CARD_W if side < 0 else x
        trace(c, [(sx, sy), (bus, sy), (bus, ty), (port, ty)], data_at=((bus + port) / 2, ty))

    hub(c, cx, cy, hub_d)
    name_y = cy + hub_d / 2 + 66
    c.text(cx, name_y, PROJECT, 21, p["ink"], "sans-semibold", anchor="middle", track=-0.02, room=W - 2 * (CARD_W + 2 * edge))
    c.label(cx, name_y + 24, f"{OWNER} · open source", 10.5, tint(p, 0.5), anchor="middle")

    for (side, ic, title, subtitle, items, marked), x, y in positions:
        h = card_height(items)
        card(c, x, y, CARD_W, h)
        node(c, x + 42, y + 42, 22, ic)
        c.text(x + 80, y + 40, title, 20, p["ink"], "sans-semibold", track=-0.025, dot=p["signal"],
               room=CARD_W - 100)
        c.label(x + 80, y + 60, subtitle, 10.5, tint(p, 0.5), room=CARD_W - 100)
        c.add(f'<rect x="{x + 20}" y="{y + 82}" width="{CARD_W - 40}" height="1" fill="{p["ink"]}" fill-opacity="0.08"/>')
        for i, item in enumerate(items):
            iy = y + 112 + i * ROW_H
            room = CARD_W - 52 - 18 - (70 if i in marked else 0)
            number, _, label = item.partition("  ")
            if number.isdigit():
                c.text(x + 31, iy, number, 13, p["signal"] if i in marked else tint(p, 0.45), "orbitron",
                       anchor="middle")
                item = label
            else:
                c.add(f'<rect x="{x + 27}" y="{iy - 9:.0f}" width="6" height="6" fill="{tint(p, 0.4)}"/>')
            c.text(x + 52, iy, item, 16, tint(p, 0.82) if not number.isdigit() or i in marked else tint(p, 0.5),
                   "sans", room=room)
            if i in marked:
                live(c, x + CARD_W - 20 - 66, iy - 1, "here", 10)
    return svg(c, W, int(H), f"{PROJECT} at a glance",
               f"Mind map: what {PROJECT} detects, what its corpus contains, how to use it, what a match "
               "means, how it is tested, and where it fits in the compliance pipeline.")


# --- scan flow ------------------------------------------------------------------------


def step_card(c: Canvas, x, y, w, h, ic, title, lines):
    p = c.p
    card(c, x, y, w, h)
    node(c, x + 38, y + 38, 19, ic, satellite=False)
    c.text(x + 68, y + 44, title, 17, p["ink"], "sans-semibold", track=-0.025, dot=p["signal"], room=w - 68 - 14)
    for i, line in enumerate(lines):
        c.text(x + 20, y + 86 + i * 22, line, 15, tint(p, 0.72), "sans", room=w - 36)


def chip_chain(c: Canvas, labels, x, y, size, room):
    p = c.p
    x0 = x
    for i, label in enumerate(labels):
        w = measure(label, size, "mono") + 22
        c.add(f'<rect x="{x:.1f}" y="{y}" width="{w:.1f}" height="28" rx="14" fill="{p["ink"]}" fill-opacity="0.04" '
              f'stroke="{p["ink"]}" stroke-opacity="0.16" stroke-width="1"/>')
        c.text(x + w / 2, y + 18.5, label, size, tint(p, 0.85), "mono", anchor="middle")
        x += w
        if i < len(labels) - 1:
            c.add(f'<path d="M{x + 5:.0f} {y + 14} H{x + 15:.0f}" stroke="{tint(p, 0.45)}" stroke-width="1.3" '
                  f'marker-end="url(#arrow)"/>')
            x += 22
    if x - x0 > room:
        raise SystemExit(f"chip row too wide ({x - x0:.0f} > {room}): {labels}")


def lane(c: Canvas, x, y, w, h, ic, title, stage):
    p = c.p
    card(c, x, y, w, h, accent=True)
    node(c, x + 38, y + 36, 19, ic, accent=True, satellite=False)
    sw = measure(stage, 10.5, "mono", LABEL_TRACK, True) + 14
    c.text(x + 68, y + 42, title, 17, p["ink"], "sans-semibold", track=-0.025, dot=p["signal"],
           room=w - 68 - sw - 30)
    live(c, x + w - 20 - sw, y + 41, stage, 10.5)


def arrow_marker(c: Canvas):
    p = c.p
    c.define("arrow", f'<marker id="arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" '
                      f'orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 Z" fill="{tint(p, 0.55)}"/></marker>')


def flow(p):
    c = Canvas(p)
    arrow_marker(c)
    W, H = 1200, 452
    mid, card_h = 206, 138
    cy0 = mid - card_h // 2
    step_card(c, 22, cy0, 218, card_h, "folder", "Your files", ["LICENSE files, sources,", "vendored dependencies"])
    step_card(c, 262, cy0, 218, card_h, "filter", "Skip binaries", ["images, fonts, archives", "(-binary keeps them)"])
    lx, lw = 524, 362
    top, top_h, bot, bot_h = 24, 172, 218, 172
    lane(c, lx, top, lw, top_h, "tag", "SPDX tags", "stage 1")
    c.text(lx + 20, top + 90, "SPDX-License-Identifier: EUPL-1.2", 14, p["ink"], "mono", room=lw - 40)
    chip_chain(c, ["parse", "check", "type"], lx + 20, top + 104, 13.5, lw - 40)
    c.text(lx + 20, top + 158, "what the author declares", 14.5, tint(p, 0.55), "sans", room=lw - 40)
    lane(c, lx, bot, lw, bot_h, "doc", "License texts", "stage 2")
    chip_chain(c, ["tokenise", "filter", "q-grams"], lx + 20, bot + 70, 13.5, lw - 40)
    chip_chain(c, ["score", "resolve overlaps"], lx + 20, bot + 108, 13.5, lw - 40)
    c.text(lx + 20, bot + 158, "what the file contains", 14.5, tint(p, 0.55), "sans", room=lw - 40)
    rx, rw = 928, 250
    step_card(c, rx, cy0, rw, card_h, "list", "Results", ["SPDX ID, type, confidence,", "lines · text or -json"])
    nh = 88
    card(c, rx, bot + bot_h - nh, rw, nh, planned=True)
    c.text(rx + 20, bot + bot_h - nh + 36, "Next stages", 17, tint(p, 0.85), "sans-semibold", track=-0.025,
           dot=p["signal"], room=rw - 40)
    c.text(rx + 20, bot + bot_h - nh + 64, "curation, EU policy, SBOM", 15, tint(p, 0.55), "sans", room=rw - 34)
    a = f'stroke="{tint(p, 0.45)}" stroke-width="1.3" fill="none" marker-end="url(#arrow)"'
    t, m = top + top_h / 2, bot + bot_h / 2
    c.add(f'<path d="M240 {mid} H256" {a}/>',
          f'<path d="M480 {mid - 16} C502 {mid - 16}, 496 {t:.0f}, {lx - 6} {t:.0f}" {a}/>',
          f'<path d="M480 {mid + 16} C502 {mid + 16}, 496 {m:.0f}, {lx - 6} {m:.0f}" {a}/>',
          f'<path d="M{lx + lw} {t:.0f} C{lx + lw + 24} {t:.0f}, {rx - 22} {mid - 16}, {rx - 6} {mid - 16}" {a}/>',
          f'<path d="M{lx + lw} {m:.0f} C{lx + lw + 24} {m:.0f}, {rx - 22} {mid + 16}, {rx - 6} {mid + 16}" {a}/>',
          f'<path d="M{rx + rw / 2:.0f} {cy0 + card_h} V{bot + bot_h - nh - 6}" stroke="{tint(p, 0.45)}" '
          f'stroke-width="1.3" fill="none" stroke-dasharray="4 5" marker-end="url(#arrow)"/>')
    c.add(f'<rect x="24" y="{H - 33}" width="6" height="6" fill="{p["signal"]}"/>')
    c.text(40, H - 26, "Both readings are reported side by side: a file whose tag and text disagree "
           "needs a person to look at it.", 15, tint(p, 0.6), "sans", room=1136)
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
    W, H = 1200, 298
    x0, y0, w, h, step, notch = 22, 28, 240, 144, 229, 20
    fill = c.gradient("card", [(0, p["card_a"], 1), (1, p["card_b"], 1)], x2=1, y2=1)
    lift = c.shadow("lift", drops=[(22, 44, -14, p["shadow"], p["deep"]), (2, 6, -1, p["shadow"], p["contact"])])
    for i, (title, lines, here) in enumerate(PIPELINE):
        x = x0 + i * step
        pts = [(x, y0), (x + w - notch, y0), (x + w, y0 + h / 2), (x + w - notch, y0 + h), (x, y0 + h)]
        if i:
            pts.append((x + notch, y0 + h / 2))
        d = "M" + " L".join(f"{a:.0f} {b:.0f}" for a, b in pts) + " Z"
        if here:
            c.add(f'<path d="{d}" fill="url(#{fill})" filter="url(#{lift})"/>',
                  f'<path d="{d}" fill="none" stroke="{p["signal"]}" stroke-opacity="0.7" stroke-width="1.2" '
                  f'stroke-linejoin="round"/>')
        else:
            c.add(f'<path d="{d}" fill="none" stroke="{tint(p, 0.22)}" stroke-width="1.2" '
                  f'stroke-dasharray="5 6" stroke-linejoin="round"/>')
        tx = x + (notch if i else 0) + 20
        nw = c.text(tx, y0 + 50, f"0{i + 1}", 26, p["signal"] if here else tint(p, 0.3), "orbitron") + 12
        c.text(tx + nw, y0 + 47, title, 15.5, p["ink"] if here else tint(p, 0.7), "sans-semibold", track=-0.02,
               dot=p["signal"] if here else tint(p, 0.4), room=w - (tx - x) - nw - notch)
        for j, line in enumerate(lines):
            c.text(tx, y0 + 92 + j * 22, line, 15, tint(p, 0.72) if here else tint(p, 0.5), "sans",
                   room=w - (tx - x) - notch - 6)
    bx0, bx1, by = x0 + 6, x0 + step + w - notch - 6, y0 + h + 16
    mid = (bx0 + bx1) / 2
    c.add(f'<path d="M{bx0} {by} V{by + 10} H{bx1} V{by}" fill="none" stroke="{p["signal"]}" stroke-width="1.5" '
          f'stroke-linecap="round" stroke-linejoin="round"/>')
    clay(c, mid, by + 30, f"{PROJECT} · this repository", kind="primary", glyph="up", anchor="middle",
         room=bx1 - bx0 - 90)
    cx0, cx1 = x0 + 2 * step + notch + 6, x0 + 4 * step + w - 6
    c.add(f'<path d="M{cx0} {by} V{by + 10} H{cx1} V{by}" fill="none" stroke="{tint(p, 0.35)}" stroke-width="1.3" '
          f'stroke-dasharray="4 5" stroke-linecap="round"/>')
    c.label((cx0 + cx1) / 2, by + 59, "Other stages · planned", 11, tint(p, 0.5), anchor="middle", room=cx1 - cx0)
    return svg(c, W, H, "The license-compliance pipeline",
               f"Five stages: tags and REUSE, text matching, curation, EU policy, SBOM and reports. "
               f"{PROJECT} covers SPDX tags in stage 1 and all of stage 2.")


# --- footer: the SOLEEX wordmark in binary -------------------------------------------------

WORD = "SOLEEX"


def _seeded(seed: int):
    """The website's noise (FooterWordmark.tsx): the same digits on every build."""
    s = seed

    def rnd():
        nonlocal s
        s = (s * 16807) % 2147483647
        return s / 2147483647
    return rnd


def wordmark_points(W, H, font_px):
    """The site's footer layout: the word in Orbitron 700, tracking -0.025em,
    centred and resting on the bottom edge; a grid sampled inside it, rows
    counted up from the bottom. Returns the points and the grid step."""
    f = font("orbitron")
    run = f.shape(WORD)
    extra = -0.025 * f.upem
    k = font_px / f.upem
    bounds = _FlattenPen()
    width = f.draw_run(run, extra, bounds) - extra
    bottom = min(y for poly in bounds.polys for _, y in poly)
    pen = _FlattenPen((k, 0, 0, -k, W / 2 - width * k / 2, H + bottom * k))
    f.draw_run(run, extra, pen)
    area = Area(pen.polys)
    step = max(6, font_px / 30)
    x0 = ((W % step) + step) / 2
    pts = []
    y = H - step / 2
    while y > 0:
        spans = area.spans(y)
        x = x0
        while x < W:
            if any(a <= x < b for a, b in spans):
                pts.append((x, y))
            x += step
        y -= step
    return pts, step


def scatter(pts, font_px, path, frames):
    """Run the site's particle step (FooterWordmark.tsx) with a pointer along path.

    path: (frame, x, y, on) keys, the pointer between them moved in a line.
    Returns the particles' positions after the given number of frames.
    """
    n = len(pts)
    x = [p[0] for p in pts]
    y = [p[1] for p in pts]
    tx, ty = x[:], y[:]
    vx, vy = [0.0] * n, [0.0] * n
    R = max(48, font_px * 0.35)
    mx = my = mf = 0.0
    seen = False
    for frame in range(frames):
        on, px, py = False, 0.0, 0.0
        for (f0, x0, y0, o0), (f1, x1, y1, _) in zip(path, path[1:]):
            if f0 <= frame < f1:
                t = (frame - f0) / (f1 - f0)
                on, px, py = o0, x0 + (x1 - x0) * t, y0 + (y1 - y0) * t
        if on and not seen:
            mx, my, seen = px, py, True
        if on:
            mx += (px - mx) * 0.3
            my += (py - my) * 0.3
        mf += ((1 if on else 0) - mf) * 0.12
        for i in range(n):
            ax = (tx[i] - x[i]) * 0.045
            ay = (ty[i] - y[i]) * 0.045
            if mf > 0.01:
                dx, dy = x[i] - mx, y[i] - my
                if abs(dx) < R and abs(dy) < R:
                    dd = math.sqrt(dx * dx + dy * dy) or 1
                    if dd < R:
                        f = (1 - dd / R) ** 2 * mf * 2.4
                        ax += dx / dd * f
                        ay += dy / dd * f
            vx[i] = (vx[i] + ax) * 0.84
            vy[i] = (vy[i] + ay) * 0.84
            x[i] += vx[i]
            y[i] += vy[i]
    return list(zip(x, y)), list(zip(tx, ty))


FOOTER_LEFT = f"© 2026 {OWNER} — Apache-2.0"
FOOTER_RIGHT = "License texts · SPDX tags · License types"


def footer(p):
    c = Canvas(p)
    W, top, word_h = 1200, 92, 196
    H = top + word_h + 26
    c.add(f'<rect x="40" y="28" width="{W - 80}" height="1" fill="{p["ink"]}" fill-opacity="0.1"/>')
    lw = c.label(40, 60, FOOTER_LEFT, 10.5, tint(p, 0.5))
    live(c, 40 + lw + 26, 60, "open source", 10.5, colour=tint(p, 0.5))
    c.label(W - 40, 60, FOOTER_RIGHT, 10.5, tint(p, 0.5), anchor="end")

    font_px = 0.17 * W * 1.05
    pts, step = wordmark_points(W, word_h, font_px)
    rnd = _seeded(11)
    bits = [0 if rnd() < 0.5 else 1 for _ in pts]
    # A pointer crosses the foot of the E and the X and leaves; the digits it
    # pushed are caught drifting back, green, as on the site.
    path = [(0, 760, 150, True), (26, 1010, 128, True), (34, 1050, 150, False), (60, 1050, 150, False)]
    now, home = scatter(pts, font_px, path, 44)
    size = step * 1.15
    f = font("mono-bold")
    digit = {}
    for b in (0, 1):
        gid = f.shape(str(b))[0][0]
        ref = c.glyph(f, gid)
        adv = f.shape(str(b))[0][1]
        # centred on the point: the site draws each digit centred, its middle at 0.54 of the sprite
        digit[b] = (ref, adv)
    k = size / f.upem
    cap = 0.71 * f.upem  # Geist Mono's figure height, near enough for centring
    ink, green = [], []
    for (x, y), (hx, hy), b in zip(now, home, bits):
        ref, adv = digit[b]
        off = abs(x - hx) + abs(y - hy) > 4
        gx = x - adv * k / 2
        gy = y + 0.04 * size + cap * k / 2
        (green if off else ink).append(f'<use href="#{ref}" x="{gx / k:.0f}" y="{-gy / k:.0f}"/>')
    group = f'<g transform="translate(0 {top}) scale({k:.5f} {-k:.5f})"'
    c.add(f'{group} fill="{p["ink"]}" fill-opacity="{p["wordmark"]}">{"".join(ink)}</g>',
          f'{group} fill="{p["signal"]}" fill-opacity="0.9">{"".join(green)}</g>')
    return svg(c, W, H, f"{OWNER}",
               f"The {OWNER} wordmark, SOLEEX, written in zeros and ones; a few digits scattered in green. "
               f"{FOOTER_LEFT}.")


# --- main -------------------------------------------------------------------------------


def build() -> dict[str, str]:
    files = {}
    for theme, p in PALETTE.items():
        files[f"banner-{theme}.svg"] = banner(p)
        files[f"mindmap-{theme}.svg"] = mindmap(p)
        files[f"flow-{theme}.svg"] = flow(p)
        files[f"pipeline-{theme}.svg"] = pipeline(p)
        files[f"footer-{theme}.svg"] = footer(p)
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
