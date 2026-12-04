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

"""The 3D pictures of the README: the overview island and the robots of the footer.

They are drawn with the Soleex 3D kit, the one behind the project islands of
soleexbv.com: white matte things and robots on a dark platform with lit green
lines, ray-marched in headless Chromium at 3840 pixels wide (4K) with 2x2
supersampling. Every object is a signed distance field, so the geometry stays
exact at any size. The kit is not part of this repository; give its tools
folder with --kit (or SOLEEX_3D_KIT). It needs
numpy, opencv-python-headless, pillow and playwright, and CHROME_PATH where
Playwright has no browser of its own.

  render   draws the scenes into scripts/brand/renders/<name>.webp (transparent)
           and <name>.json (where each station is, in percent of the picture).
           The committed renders come from blender3d.py, which path traces
           the same scenes in Blender's Cycles; this ray-marched render is the
           quick way to preview a change to a scene.
  compose  puts the renders on the README's light and dark panels, with their
           labels, as .github/assets/<name>-light.webp and -dark.webp. It needs
           only pillow and fonttools, not the kit.

    python3 scripts/brand/scene3d.py render --kit PATH [overview] [footer] [--quick]
    python3 scripts/brand/scene3d.py compose
"""

import argparse
import asyncio
import importlib
import io
import json
import math
import os
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
RENDERS = HERE / "renders"
ASSETS = HERE.parent.parent / ".github" / "assets"

# --- scenes -------------------------------------------------------------------------------
#
# World units as in the kit: y up, the camera 30 degrees down, looking towards -z.

# The four stations of the overview, left to right, on the lit rings of the island.
STATIONS = [
    # x, label, caption
    (-2.85, "License texts", "full texts · notices · SPDX tags"),
    (-0.95, "License types", "permissive → network copyleft"),
    (0.95, "Cryptography", "algorithms · quantum risk"),
    (2.85, "Reports", "JSON · CycloneDX CBOM"),
]

OVERVIEW = dict(
    w=3840, h=1888, half=2.12, target=(0.0, 0.70, 0.05),
    glsl=r'''
const float Z0=0.02, RR=0.80;
const float X1=%(x1).3f, X2=%(x2).3f, X3=%(x3).3f, X4=%(x4).3f;
float ledFloor(vec2 q){
  float d=abs(q.y-1.08);
  d=min(d, abs(length(q-vec2(X1,Z0))-RR));
  d=min(d, abs(length(q-vec2(X2,Z0))-RR));
  d=min(d, abs(length(q-vec2(X3,Z0))-RR));
  d=min(d, abs(length(q-vec2(X4,Z0))-RR));
  return d;
}
float ledEdge(vec2 q){ return abs(rb2(q, vec2(3.98,1.24), 0.7)); }
// a white block with a lit stripe on its front, base at the origin
vec2 plinth(vec3 l, vec3 b){
  float d=sdRBox(l-vec3(0.0,b.y,0.0), b, 0.06);
  float m=(l.z>b.z-0.06 && abs(l.y-b.y*1.25)<0.022 && abs(l.x)<b.x-0.10) ? 1.0 : 2.0;
  return vec2(d,m);
}
float shield2(vec2 p){                                   // the shield outline of the kit's island module
  p.y-=0.10; float R=1.36, c=0.66;
  float ves=max(length(p-vec2(c,0.30))-R, length(p-vec2(-c,0.30))-R);
  float top=p.y-0.64+0.07*cos(p.x*4.5);
  return max(ves, top);
}
vec2 shieldOn(vec3 l){                                   // a shield with a check, standing on a foot, faces +z
  vec2 d=vec2(sdRBox(l-vec3(0.0,0.035,0.0), vec3(0.20,0.035,0.13), 0.03), 2.0);
  vec3 s=(l-vec3(0.0,0.60,0.0))/0.66;
  float s2=shield2(s.xy);
  d=U(d, vec2(ext(s2, s.z, 0.17, 0.13)*0.66, 2.0));
  d=U(d, vec2(ext(abs(s2+0.20)-0.03, s.z-0.17, 0.03, 0.025)*0.66, 7.0));
  vec3 q=s-vec3(0.0,-0.02,0.21);
  float chk=min(sdCapsule(q,vec3(-0.29,-0.02,0.0),vec3(-0.09,-0.25,0.0),0.085), sdCapsule(q,vec3(-0.09,-0.25,0.0),vec3(0.30,0.22,0.0),0.085))*0.66;
  return U(d, vec2(chk,1.0));
}
vec2 scaled(vec2 r, float k){ r.x*=k; return r; }
vec2 map(vec3 p){
  vec2 d=vec2(ext(rb2(p.xz, vec2(4.10,1.36), 0.8), p.y+0.16, 0.16, 0.07), 5.0);
  float b;
  // 1. a robot reads a license text it holds up
  b=bx3(p-vec3(X1-0.05,1.0,Z0), vec3(0.95,1.1,0.7));
  if(b>0.6) d=U(d,vec2(b,2.0)); else {
    vec3 l=ry(p-vec3(X1-0.12,0.0,Z0-0.02), 0.55)/0.64;
    vec2 r=robot(l);
    vec3 s=l-vec3(1.10,1.50,0.30); s=ry(s,-0.45); s.yz*=rot(0.10);
    r=U(r, sheet(s/0.62)*vec2(0.62,1.0));
    d=U(d, scaled(r,0.64));
  }
  // 2. the license type: a shield with a check on a plinth
  b=bx3(p-vec3(X2,0.8,Z0), vec3(0.7,0.9,0.6));
  if(b>0.6) d=U(d,vec2(b,2.0)); else {
    vec3 l=ry(p-vec3(X2,0.0,Z0), 0.22);
    d=U(d, plinth(l, vec3(0.42,0.22,0.30)));
    d=U(d, scaled(shieldOn((l-vec3(0.0,0.44,0.0))/1.05),1.05));
  }
  // 3. the cryptography: a padlock with a lattice on its face (post-quantum), keys at its foot
  b=bx3(p-vec3(X3,0.75,Z0), vec3(0.7,0.85,0.6));
  if(b>0.6) d=U(d,vec2(b,2.0)); else {
    vec3 l=ry(p-vec3(X3,0.0,Z0), -0.12);
    d=U(d, plinth(l, vec3(0.42,0.22,0.30)));
    d=U(d, scaled(padlock((l-vec3(0.0,0.44+0.52*1.55,0.0))/1.55, 1.0),1.55));
    vec3 k=l-vec3(-0.18,0.50,0.34); k.yz*=rot(-1.45); k.xy*=rot(0.35);
    d=U(d, scaled(key(k/0.55),0.55));
  }
  // 4. the reports: a parcel with a check on its lit carrier, and the arm that loads it
  b=bx3(p-vec3(X4,0.9,Z0), vec3(1.0,1.1,0.8));
  if(b>0.6) d=U(d,vec2(b,2.0)); else {
    d=U(d, scaled(item(ry(p-vec3(X4-0.15,0.0,Z0+0.18), -0.25)/1.15, 1.0, 1.0),1.15));
    d=U(d, scaled(loader(ry(p-vec3(X4+0.42,0.0,Z0-0.50), -0.95)/0.80),0.80));
  }
  // on the lane: the dog between the first stations, the puck between the last
  b=bx3(p-vec3(-1.90,0.4,1.06), vec3(0.6,0.5,0.4));
  if(b>0.5) d=U(d,vec2(b,2.0)); else d=U(d, scaled(dogbot(ry(p-vec3(-1.90,0.0,1.06), 0.0)/0.62),0.62));
  b=bx3(p-vec3(1.90,0.2,1.08), vec3(0.4,0.3,0.4));
  if(b>0.5) d=U(d,vec2(b,2.0)); else d=U(d, scaled(crawler(ry(p-vec3(1.90,0.0,1.08), -0.55)/0.95),0.95));
  // overhead: a drone over the middle, the cube helper beside the padlock
  b=bx3(p-vec3(0.0,2.05,-0.55), vec3(0.6,0.3,0.6));
  if(b>0.5) d=U(d,vec2(b,2.0)); else d=U(d, scaled(drone(ry(p-vec3(0.0,2.05,-0.55), 0.45)/1.10),1.10));
  b=bx3(p-vec3(1.85,1.55,-0.45), vec3(0.45,0.45,0.45));
  if(b>0.5) d=U(d,vec2(b,2.0)); else d=U(d, scaled(cubebot(ry(p-vec3(1.85,1.55,-0.45), -0.40)/0.95),0.95));
  return d;
}
''')

# The nine robots in a row, each on its own lit pad, on one long strip: the call in the pad's space and the pad's
# radius, as the kit's robots3d.py has them, then shrunk by K.
PARADE = [
    ("robot-arm", "loader(ry(p, -0.95)/1.45)", 1.45, 1.52),
    ("dog", "dogbot(ry(p, -0.62)/1.50)", 1.50, 1.50),
    ("one-wheel", "wheelbot(ry(p, 0.30)/1.22)", 1.22, 1.20),
    ("puck", "crawler(ry(p, 0.30)/2.30)", 2.30, 1.46),
    ("humanoid", "robot(ry(p, 0.42)/0.86)", 0.86, 1.34),
    ("cube", "cubebot(ry(p-vec3(0.0,1.42,0.0), 0.30)/1.25)", 1.25, 1.18),
    ("tracked", "trackbot(ry(p, 0.28)/1.18)", 1.18, 1.32),
    ("courier", "courier(ry(p, 0.62)/1.78)", 1.78, 1.50),
    ("drone", "drone(ry(p-vec3(0.0,1.55,0.0), 0.45)/1.85)", 1.85, 1.34),
]
K = 0.56
GAP = 0.22


def parade_glsl():
    xs, x = [], 0.0
    for i, (_, _, _, pr) in enumerate(PARADE):
        r = pr * K
        x += r if i else 0.0
        xs.append(x)
        x += r + GAP
    mid = (xs[0] + xs[-1]) / 2
    xs = [v - mid for v in xs]
    half_len = (xs[-1] + PARADE[-1][3] * K) + 0.30
    rings, objects = [], []
    for (_, call, k, pr), x in zip(PARADE, xs):
        r = pr * K
        rings.append(f"  d=min(d, abs(length(q-vec2({x:.3f},0.0))-{0.61 * r:.3f})*1.2);")
        objects.append(
            f"  b=bx3(p-vec3({x:.3f},0.9,0.0), vec3({r:.3f},1.1,{r:.3f}));\n"
            f"  if(b>0.5) d=U(d,vec2(b,2.0)); else {{\n"
            f"    d=U(d, vec2(ext(length(p.xz-vec2({x:.3f},0.0))-{r:.3f}, p.y-0.02, 0.02, 0.015), 5.0));\n"
            f"    vec3 p0=p; p=(p-vec3({x:.3f},0.04,0.0))/{K:.3f};\n"
            f"    vec2 o={call}; o.x*={k:.3f}*{K:.3f}; d=U(d,o); p=p0;\n"
            f"  }}")
    glsl = ("float ledFloor(vec2 q){\n  float d=1e3;\n" + "\n".join(rings) + "\n  return d;\n}\n"
            f"float ledEdge(vec2 q){{ return abs(rb2(q, vec2({half_len - 0.12:.3f},{0.98 * K * 1.5:.3f}), 0.5))*0.8; }}\n"
            "vec2 map(vec3 p){\n"
            f"  vec2 d=vec2(ext(rb2(p.xz, vec2({half_len:.3f},{K * 1.5 + 0.12:.3f}), 0.62), p.y+0.10, 0.10, 0.05), 5.0);\n"
            "  float b;\n" + "\n".join(objects) + "\n  return d;\n}\n")
    return glsl, xs, half_len


def scenes():
    x = {f"x{i + 1}": s[0] for i, s in enumerate(STATIONS)}
    glsl, xs, half_len = parade_glsl()
    return {
        "overview": dict(OVERVIEW, glsl=OVERVIEW["glsl"] % x,
                         parts={f"s{i + 1}": (s[0], 0.0, 0.02 + 0.80) for i, s in enumerate(STATIONS)}),
        # wide enough for the whole strip and its glow
        "footer": dict(w=3840, h=688, half=(half_len + 0.30) * 688 / 3840, target=(0.0, 0.52, 0.0), glsl=glsl,
                       parts={n: (v, 0.0, 0.0) for (n, *_), v in zip(PARADE, xs)}),
    }


# --- render (needs the kit) -----------------------------------------------------------------


def project(H, pt, w, h, half, target):
    """Where a world point lands in the render, in pixels from the top left (the kit's camera)."""
    th = H.PITCH
    up = (0.0, math.cos(th), -math.sin(th))
    rel = [pt[i] - target[i] for i in range(3)]
    ux = rel[0] / half
    uy = sum(rel[i] * up[i] for i in range(3)) / half
    return (ux * h + w) / 2, h - (uy * h + h) / 2


async def render(kit, names, quick):
    sys.path.insert(0, str(kit))
    H = importlib.import_module("hitl3d")
    C = importlib.import_module("crypto3d")
    import cv2
    import numpy as np
    from PIL import Image
    from playwright.async_api import async_playwright

    k, ss = (0.5, 1) if quick else (1.0, 2)
    RENDERS.mkdir(exist_ok=True)
    async with async_playwright() as pw:
        b = await pw.chromium.launch(**H.CHROME, args=["--no-sandbox", "--ignore-gpu-blocklist"])
        pg = await b.new_page(viewport={"width": 800, "height": 600})
        for n in names:
            sc = scenes()[n]
            w, h = int(sc["w"] * k), int(sc["h"] * k)
            H.SC["readme-" + n] = H.SHARED + C.OBJECTS + "#define TURN 0.0\n" + sc["glsl"]
            col, em = await H.render(pg, "readme-" + n, w * ss, h * ss, sc["half"], sc["target"])
            if ss > 1:
                def down(x):
                    a = x[..., 3:4]
                    pm = np.concatenate([(x[..., :3] ** 2.2) * a, a], axis=2)
                    pm = cv2.resize(pm, (w, h), interpolation=cv2.INTER_AREA)
                    a2 = pm[..., 3:4]
                    rgb = np.where(a2 > 1e-4, pm[..., :3] / np.maximum(a2, 1e-4), 0) ** (1 / 2.2)
                    return np.concatenate([np.clip(rgb, 0, 1), a2], axis=2).astype(np.float32)
                col, em = down(col), down(em)
            res = H.post(col, em, w / 2000)   # the glow's reach, in proportion to the picture
            ys, xs = np.where(res[..., 3] > 6)
            pad = int(10 * k)
            x0, y0 = max(xs.min() - pad, 0), max(ys.min() - pad, 0)
            x1, y1 = min(xs.max() + pad + 1, w), min(ys.max() + pad + 1, h)
            if xs.min() < 2 or ys.min() < 2 or xs.max() > w - 3 or ys.max() > h - 3:
                print(n, "WARNING: the picture touches the edge of the render", xs.min(), ys.min(), xs.max(), ys.max(),
                      "of", w, h)
            im = Image.fromarray(res, "RGBA").crop((x0, y0, x1, y1))
            at = {}
            for part, pt in sc["parts"].items():
                px, py = project(H, pt, w, h, sc["half"], sc["target"])
                at[part] = [round((px - x0) / (x1 - x0) * 100, 2), round((py - y0) / (y1 - y0) * 100, 2)]
            stem = n + ("-quick" if quick else "")
            im.save(RENDERS / f"{stem}.webp", "WEBP", quality=92, method=6)
            (RENDERS / f"{stem}.json").write_text(json.dumps({"size": im.size, "at": at}, indent=1) + "\n")
            print(n, "size", im.size, "anchors", json.dumps(at))
        await b.close()


# --- compose (pillow and fonttools only) -----------------------------------------------------

PANEL = {
    # page gradient, border, ink, quiet ink, signal: as the README's SVG panels draw them
    "dark": dict(bg0=(15, 17, 21), bg1=(22, 24, 29), edge=(43, 45, 49), ink=(255, 255, 255), quiet=(128, 130, 134),
                 signal=(116, 228, 161), chip=(24, 26, 31), chip_edge=(52, 55, 60)),
    "light": dict(bg0=(245, 246, 248), bg1=(236, 238, 242), edge=(214, 216, 221), ink=(17, 20, 24),
                  quiet=(110, 114, 120), signal=(27, 126, 79), chip=(255, 255, 255), chip_edge=(214, 216, 221)),
}
FONTS = HERE / "fonts"
OUT_W = 3840  # 4K wide; GitHub scales it to the page


def font(name, size):
    from fontTools.ttLib import TTFont
    from PIL import ImageFont
    path = {"sans": "geist/Geist-Regular.woff2", "semibold": "geist/Geist-SemiBold.woff2",
            "mono": "geist-mono/GeistMono-Regular.woff2", "orbitron": "orbitron/orbitron-latin-700-normal.woff"}[name]
    tt = TTFont(FONTS / path)
    tt.flavor = None
    buf = io.BytesIO()
    tt.save(buf)
    buf.seek(0)
    return ImageFont.truetype(buf, size)


def panel(theme, w, h, radius, border):
    from PIL import Image, ImageDraw
    p = PANEL[theme]
    grad = Image.new("RGB", (1, h))
    for y in range(h):
        t = y / max(h - 1, 1)
        grad.putpixel((0, y), tuple(round(a + (b - a) * t) for a, b in zip(p["bg0"], p["bg1"])))
    bg = grad.resize((w, h))
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle((1, 1, w - 2, h - 2), radius, fill=255)
    out.paste(bg, (0, 0), mask)
    ImageDraw.Draw(out).rounded_rectangle((1, 1, w - 2, h - 2), radius, outline=p["edge"], width=border)
    return out


def spaced(draw, xy, text, fnt, fill, track, anchor_mid=False):
    """Text with letter spacing (the README's small capitals), from its left edge or centred."""
    widths = [draw.textlength(ch, font=fnt) for ch in text]
    total = sum(widths) + track * (len(text) - 1)
    x, y = xy
    if anchor_mid:
        x -= total / 2
    for ch, cw in zip(text, widths):
        draw.text((x, y), ch, font=fnt, fill=fill)
        x += cw + track
    return total


def compose_overview(theme):
    from PIL import Image, ImageDraw
    p = PANEL[theme]
    art = Image.open(RENDERS / "overview.webp").convert("RGBA")
    at = json.loads((RENDERS / "overview.json").read_text())["at"]
    W, S = OUT_W, OUT_W / 2400
    scale = (W - 160 * S) / art.width
    art = art.resize((round(art.width * scale), round(art.height * scale)), Image.LANCZOS)
    top, band = round(56 * S), round(236 * S)
    H = top + art.height + band
    out = panel(theme, W, H, round(32 * S), round(3 * S))
    ax = (W - art.width) // 2
    out.alpha_composite(art, (ax, top))
    d = ImageDraw.Draw(out)
    title, num = font("semibold", round(38 * S)), font("orbitron", round(26 * S))
    # every chip gets the width of the widest content, capped by the room between stations;
    # captions step down a size until they fit inside that cap
    xs = sorted(ax + at[f"s{i + 1}"][0] / 100 * art.width for i in range(len(STATIONS)))
    room = min(b - a for a, b in zip(xs, xs[1:])) - 28 * S
    pad_l, pad_r = 80 * S, 40 * S
    for size in range(21, 15, -1):
        cap = font("mono", round(size * S))
        track = 2.2 * S * size / 21
        cap_w = max(spaced(d, (0, -500), c.upper(), cap, p["quiet"], track) for _, _, c in STATIONS)
        if pad_l + cap_w + pad_r <= room:
            break
    title_w = max(d.textlength(lbl, font=title) + 22 * S for _, lbl, _ in STATIONS)
    chip_w, chip_h = min(room, pad_l + max(cap_w, title_w) + pad_r), 132 * S
    chip_y = top + art.height + 46 * S
    for i, (_, label, caption) in enumerate(STATIONS):
        sx, sy = at[f"s{i + 1}"]
        x = ax + sx / 100 * art.width
        y = top + sy / 100 * art.height
        # a lead from the front of the station's ring down to its chip
        d.line((x, y + 6 * S, x, chip_y), fill=p["signal"] + (150,), width=round(3 * S))
        d.ellipse((x - 9 * S, y - 3 * S, x + 9 * S, y + 15 * S), fill=p["signal"])
        cx0 = x - chip_w / 2
        d.rounded_rectangle((cx0, chip_y, cx0 + chip_w, chip_y + chip_h), round(22 * S), fill=p["chip"],
                            outline=p["chip_edge"], width=round(3 * S))
        d.text((cx0 + 34 * S, chip_y + 30 * S), str(i + 1), font=num, fill=p["signal"])
        d.text((cx0 + 78 * S, chip_y + 22 * S), label, font=title, fill=p["ink"])
        end = cx0 + 78 * S + d.textlength(label, font=title)
        d.ellipse((end + 6 * S, chip_y + 52 * S, end + 16 * S, chip_y + 62 * S), fill=p["signal"])
        spaced(d, (cx0 + pad_l, chip_y + 82 * S), caption.upper(), cap, p["quiet"], track)
    return out


def compose_footer(theme):
    from PIL import Image, ImageDraw
    p = PANEL[theme]
    art = Image.open(RENDERS / "footer.webp").convert("RGBA")
    W, S = OUT_W, OUT_W / 2400
    scale = (W - 160 * S) / art.width
    art = art.resize((round(art.width * scale), round(art.height * scale)), Image.LANCZOS)
    top = round(150 * S)
    H = top + art.height + round(40 * S)
    out = panel(theme, W, H, round(32 * S), round(3 * S))
    d = ImageDraw.Draw(out)
    small = font("mono", round(21 * S))
    m, ty = 80 * S, 92 * S
    d.line((m, 56 * S, W - m, 56 * S), fill=p["edge"], width=round(2 * S))
    lw = spaced(d, (m, ty), "© 2026 SOLEEX BV — APACHE-2.0", small, p["quiet"], 4.4 * S)
    dot_x = m + lw + 52 * S
    d.ellipse((dot_x - 8 * S, ty + 4 * S, dot_x + 8 * S, ty + 20 * S), fill=p["signal"])
    spaced(d, (dot_x + 22 * S, ty), "OPEN SOURCE", small, p["quiet"], 4.4 * S)
    right = "LICENSE TEXTS · LICENSE TYPES · CRYPTOGRAPHY"
    rw = spaced(d, (0, -500), right, small, p["quiet"], 4.4 * S)
    spaced(d, (W - m - rw, ty), right, small, p["quiet"], 4.4 * S)
    out.alpha_composite(art, ((W - art.width) // 2, top))
    return out


def compose():
    ASSETS.mkdir(parents=True, exist_ok=True)
    for theme in PANEL:
        for name, fn in (("overview", compose_overview), ("footer", compose_footer)):
            im = fn(theme)
            path = ASSETS / f"{name}-{theme}.webp"
            im.save(path, "WEBP", quality=90, method=6)
            print("wrote", path.relative_to(HERE.parent.parent), im.size, path.stat().st_size // 1024, "KB")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("step", choices=["render", "compose"])
    ap.add_argument("names", nargs="*", default=["overview", "footer"])
    ap.add_argument("--kit", default=os.environ.get("SOLEEX_3D_KIT"), help="the Soleex 3D kit's tools folder")
    ap.add_argument("--quick", action="store_true", help="half size, no supersampling, written as <name>-quick")
    args = ap.parse_args()
    if args.step == "render":
        if not args.kit:
            ap.error("render needs the kit: --kit PATH or SOLEEX_3D_KIT")
        asyncio.run(render(pathlib.Path(args.kit).resolve(), args.names, args.quick))
    else:
        compose()


if __name__ == "__main__":
    main()
