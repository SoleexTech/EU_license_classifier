# Brand files

What `scripts/brand/build_brand_assets.py` uses to draw the README banner, the
diagrams and the social card in the Soleex BV style. The script turns the
text into glyph outlines, so the images do not depend on the fonts a reader
has installed.

```bash
pip install -r scripts/brand/requirements.txt
python3 scripts/brand/build_brand_assets.py
```

| File | What it is | License |
| --- | --- | --- |
| `fonts/orbitron/` | Orbitron 700 and 800: titles | SIL Open Font License 1.1, Copyright 2018 The Orbitron Project Authors |
| `fonts/space-grotesk/` | Space Grotesk 400, 500 and 700: text | SIL Open Font License 1.1, Copyright 2020 The Space Grotesk Project Authors |
| `fonts/space-mono/` | Space Mono 400 and 700: labels and code | SIL Open Font License 1.1, Copyright 2016 The Space Mono Project Authors |
| `soleex-mark.svg` | The Soleex mark | © Soleex BV, all rights reserved |
| `requirements.txt` | fontTools and uharfbuzz, pinned so that every build gives the same bytes | |

The fonts are the Latin subsets published by Fontsource (version 5.3.0),
unchanged; each folder holds its `OFL.txt`.

The Soleex mark is a trademark of Soleex BV. It is not covered by this
repository's Apache-2.0 license, and it may not be used to suggest that a
fork or a derived work comes from Soleex BV. A fork that changes the images
should remove it (the `kicker` and `mark` calls in the script).
