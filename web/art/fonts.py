"""Build the fonts of the site. Their outlines are square pixels.

Usage: python art/fonts.py <folder of DejaVuSans.ttf and DejaVuSans-Bold.ttf> <jacquard-24-latin-400-normal.woff2>
Needs: fonttools, brotli, freetype-py, numpy
"""

import os
import sys
from pathlib import Path

os.environ["FREETYPE_PROPERTIES"] = "truetype:interpreter-version=35"  # full hinting, which gives clean bitmaps

import freetype
from fontTools import subset
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

from pixels import contours

ROOT = Path(__file__).parent.parent
OUTPUT = ROOT / "src/assets/fonts"
# Each font carries its license: both licenses ask for it in every copy, and a font has a field for it.
DEJAVU_LICENSE, JACQUARD_LICENSE = ((ROOT / f"licenses/{name}.txt").read_text(encoding="utf-8") for name in ("dejavu", "jacquard"))
SYMBOLS = "–—‘’“”•…€←↑→↓−✓✕"
CHARACTERS = [*range(0x20, 0x7F), *range(0xA0, 0x180), *map(ord, SYMBOLS)]
SIZES = [14, 16]
UNIT = 100  # font units in one pixel

# The x of Jacquard 24 reads as an r in "dxd".
TITLE_X = """
..###.......###.
.#####.....#####
#######...#####.
..######.####...
...########.....
....######......
.....######.....
.....######.....
.....#######....
....########....
...###.######...
...##...######..
..###....#####..
.#####...######.
######....######
#####......####.
.###........##..
""".split()


def outline(pixels, unit):
    pen = TTGlyphPen(None)
    for path in contours(pixels):
        points = [(x * unit, y * unit) for x, y in path]
        pen.moveTo(points[0])
        for point in points[1:]:
            pen.lineTo(point)
        pen.closePath()
    return pen.glyph()


def build_text(source, size, weight):
    face = freetype.Face(str(source))
    face.set_pixel_sizes(0, size)
    names, characters, glyphs, metrics = [], {}, {}, {}
    for code in [None, *CHARACTERS]:
        index = 0 if code is None else face.get_char_index(code)
        if code is not None and not index:
            continue
        name = ".notdef" if code is None else f"u{code:04X}"
        face.load_glyph(index, freetype.FT_LOAD_RENDER | freetype.FT_LOAD_TARGET_MONO)
        slot, bitmap = face.glyph, face.glyph.bitmap
        pixels = {
            (slot.bitmap_left + x, slot.bitmap_top - 1 - y)
            for y in range(bitmap.rows)
            for x in range(bitmap.width)
            if bitmap.buffer[y * bitmap.pitch + x // 8] >> (7 - x % 8) & 1
        }
        names.append(name)
        glyphs[name] = outline(pixels, UNIT)
        metrics[name] = (round(slot.advance.x / 64) * UNIT, min((x for x, _ in pixels), default=0) * UNIT)
        if code is not None:
            characters[code] = name
    ascent, descent = round(size * 0.93) * UNIT, round(size * 0.24) * UNIT
    style = "Bold" if weight == 700 else "Regular"
    font = FontBuilder(size * UNIT, isTTF=True)
    font.setupGlyphOrder(names)
    font.setupCharacterMap(characters)
    font.setupGlyf(glyphs)
    font.setupHorizontalMetrics(metrics)
    font.setupHorizontalHeader(ascent=ascent, descent=-descent)
    font.setupNameTable({
        "familyName": f"Dxd Pixel {size}",
        "styleName": style,
        "fullName": f"Dxd Pixel {size} {style}",
        "psName": f"DxdPixel{size}-{style}",
        "copyright": "Made from DejaVu Sans 2.37. Copyright (c) 2003 by Bitstream, Inc. DejaVu changes are in public domain.",
        "licenseDescription": DEJAVU_LICENSE,
    }, mac=False)
    font.setupOS2(sTypoAscender=ascent, sTypoDescender=-descent, usWinAscent=ascent, usWinDescent=descent, usWeightClass=weight)
    font.setupPost()
    font.font.flavor = "woff2"
    font.save(OUTPUT / f"dxd-pixel-{size}-{weight}.woff2")


def build_title(source):
    font = TTFont(source)
    subsetter = subset.Subsetter(subset.Options(layout_features=[], name_IDs=["*"], notdef_outline=True))
    subsetter.populate(text="dxd.moe")
    subsetter.subset(font)
    unit, name = 30, font.getBestCmap()[ord("x")]
    top = len(TITLE_X) - 1
    font["glyf"][name] = outline({(x, top - y) for y, row in enumerate(TITLE_X) for x, dot in enumerate(row) if dot == "#"}, unit)
    font["hmtx"][name] = (17 * unit, 0)
    for record in font["name"].names:
        if record.nameID in (1, 3, 4, 6, 16):
            record.string = "DxdTitle" if record.nameID == 6 else "Dxd Title"
    font["name"].setName(JACQUARD_LICENSE, 13, 3, 1, 0x409)
    font.flavor = "woff2"
    font.save(OUTPUT / "dxd-title.woff2")


if __name__ == "__main__":
    dejavu, jacquard = map(Path, sys.argv[1:3])
    for size in SIZES:
        build_text(dejavu / "DejaVuSans.ttf", size, 400)
        build_text(dejavu / "DejaVuSans-Bold.ttf", size, 700)
    build_title(jacquard)
