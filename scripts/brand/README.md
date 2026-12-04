# Brand files

Three scripts draw the README images in the style of the Soleex BV website.

`build_brand_assets.py` draws the banner, the diagrams and the social card as
SVG. It turns the text into glyph outlines, so the images do not depend on the
fonts a reader has installed.

```bash
pip install -r scripts/brand/requirements.txt
python3 scripts/brand/build_brand_assets.py
```

`scene3d.py` draws the 3D overview (the island with the four stations) and the
footer (the robots) at 4K, with the Soleex 3D kit of the website: every object
is a signed distance field, ray-marched in headless Chromium. The kit is not in
this repository, so `render` needs its tools folder; `compose` puts the
committed renders in `renders/` on the light and dark panels, with their
labels, and needs only Pillow and fontTools.

```bash
python3 scripts/brand/scene3d.py render --kit PATH   # quick preview: writes renders/overview.webp and footer.webp
python3 scripts/brand/scene3d.py compose             # writes .github/assets/{overview,footer}-{light,dark}.webp
```

`blender3d.py` makes the committed renders. It takes the same scenes, camera
and anchors from `scene3d.py`, turns the signed distance fields into meshes
and renders them with Blender's Cycles path tracer at 4K: soft shadows, light
bouncing between the parts, and a soft mirror on the platform. It uses Blender
as a Python module (`bpy`, Python 3.13), needs about 12 GB of memory and takes
about 40 minutes on four CPU cores for both scenes. Then run `scene3d.py
compose` as above.

```bash
python3.13 -m venv .venv-blender
.venv-blender/bin/pip install -r scripts/brand/requirements-blender.txt
.venv-blender/bin/python scripts/brand/blender3d.py render --kit PATH   # writes renders/overview.webp and footer.webp
```

| File | What it is | License |
| --- | --- | --- |
| `fonts/geist/` | Geist 400 and 600: text and titles | SIL Open Font License 1.1, Copyright (c) 2023 Vercel, in collaboration with basement.studio |
| `fonts/geist-mono/` | Geist Mono 400 and 700: labels and code | SIL Open Font License 1.1, Copyright (c) 2023 Vercel, in collaboration with basement.studio |
| `fonts/orbitron/` | Orbitron 700: the big numbers | SIL Open Font License 1.1, Copyright 2018 The Orbitron Project Authors |
| `soleex-mark.svg` | The Soleex mark | © Soleex BV, all rights reserved |
| `renders/` | The 3D renders of `blender3d.py`, before they are put on the panels | © Soleex BV, all rights reserved |
| `requirements.txt` | fontTools, uharfbuzz and brotli (for `.woff2`), pinned so that every build gives the same bytes | |
| `requirements-blender.txt` | Blender as a Python module and what `blender3d.py` needs, pinned for Python 3.13 | |

The fonts are unchanged copies: Geist and Geist Mono from the `geist` npm
package (version 1.3.1), Orbitron from the Latin subset published by
Fontsource (version 5.3.0). Each folder holds its `OFL.txt`. These are the
faces of the website: Geist for titles and text, Geist Mono for labels, and
Orbitron only for big numbers.

The Soleex mark is a trademark of Soleex BV. It is not covered by this
repository's Apache-2.0 license, and it may not be used to suggest that a
fork or a derived work comes from Soleex BV. A fork that changes the images
should remove it (the `kicker` and `mark` calls in the script).
