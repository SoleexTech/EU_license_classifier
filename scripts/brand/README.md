# Brand files

What `scripts/brand/build_brand_assets.py` uses to draw the README banner, the
diagrams, the footer and the social card in the style of the Soleex BV
website. The script turns the text into glyph outlines, so the images do not
depend on the fonts a reader has installed.

```bash
pip install -r scripts/brand/requirements.txt
python3 scripts/brand/build_brand_assets.py
```

| File | What it is | License |
| --- | --- | --- |
| `fonts/geist/` | Geist 400 and 600: text and titles | SIL Open Font License 1.1, Copyright (c) 2023 Vercel, in collaboration with basement.studio |
| `fonts/geist-mono/` | Geist Mono 400 and 700: labels, code and the binary digits | SIL Open Font License 1.1, Copyright (c) 2023 Vercel, in collaboration with basement.studio |
| `fonts/orbitron/` | Orbitron 700: the SOLEEX wordmark and the big numbers | SIL Open Font License 1.1, Copyright 2018 The Orbitron Project Authors |
| `soleex-mark.svg` | The Soleex mark | © Soleex BV, all rights reserved |
| `requirements.txt` | fontTools, uharfbuzz and brotli (for `.woff2`), pinned so that every build gives the same bytes | |

The fonts are unchanged copies: Geist and Geist Mono from the `geist` npm
package (version 1.3.1), Orbitron from the Latin subset published by
Fontsource (version 5.3.0). Each folder holds its `OFL.txt`. These are the
faces of the website: Geist for titles and text, Geist Mono for labels, and
Orbitron only for the wordmark and big numbers.

The Soleex mark is a trademark of Soleex BV. It is not covered by this
repository's Apache-2.0 license, and it may not be used to suggest that a
fork or a derived work comes from Soleex BV. A fork that changes the images
should remove it (the `kicker` and `mark` calls in the script).
