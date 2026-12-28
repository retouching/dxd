"""Build the fonts of the site. Their outlines are square pixels.

Usage: python scripts/fonts.py <ttf folder of the DejaVu package> <files/jacquard-24-latin-400-normal.woff2 of its package>
Each font keeps the copyright of its source and the address of its license.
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
from fontTools.ttLib.woff2 import WOFF2FlavorData

from pixels import contours

OUTPUT = Path(__file__).parent.parent / "web/src/assets/fonts"
SYMBOLS = "–—‘’“”•…€←↑→↓−✓✕"
CHARACTERS = {
    "": [*range(0x20, 0x7F), *range(0xA0, 0x100), *map(ord, "Œœ" + SYMBOLS)],
    "-extended": [code for code in range(0x100, 0x180) if chr(code) not in "Œœ"],  # browsers load it when a name needs it, with the unicode-range of styles.css
}
SIZES = [14, 16]
UNIT = 8  # font units in one pixel. Small numbers make small files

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


def save(font, name):
    font.flavor = "woff2"
    font.flavorData = WOFF2FlavorData(transformedTables={"glyf", "loca", "hmtx"})
    font.save(OUTPUT / f"{name}.woff2")


def build_text(source, size, weight, part):
    face = freetype.Face(str(source))
    face.set_pixel_sizes(0, size)
    names, characters, glyphs, metrics = [], {}, {}, {}
    for code in [None, *CHARACTERS[part]]:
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
        "copyright": "Made from DejaVu Sans 2.37. " + TTFont(source)["name"].getDebugName(0),
        "licenseInfoURL": "https://github.com/dejavu-fonts/dejavu-fonts/blob/master/LICENSE",
    }, mac=False)
    font.setupOS2(sTypoAscender=ascent, sTypoDescender=-descent, usWinAscent=ascent, usWinDescent=descent, usWeightClass=weight)
    font.setupPost(keepGlyphNames=False)
    save(font.font, f"dxd-pixel-{size}-{weight}{part}")


def build_title(source):
    font = TTFont(source)
    subsetter = subset.Subsetter(subset.Options(layout_features=[], name_IDs=["*"], notdef_outline=True, hinting=False))
    subsetter.populate(text="dxd")
    subsetter.subset(font)
    unit, name = 30, font.getBestCmap()[ord("x")]
    top = len(TITLE_X) - 1
    font["glyf"][name] = outline({(x, top - y) for y, row in enumerate(TITLE_X) for x, dot in enumerate(row) if dot == "#"}, unit)
    font["hmtx"][name] = (17 * unit, 0)
    for record in font["name"].names:
        if record.nameID in (1, 3, 4, 6, 16):
            record.string = "DxdTitle" if record.nameID == 6 else "Dxd Title"
    font["name"].setName("https://openfontlicense.org", 14, 3, 1, 0x409)
    save(font, "dxd-title")


if __name__ == "__main__":
    dejavu, jacquard = map(Path, sys.argv[1:3])
    for size in SIZES:
        for part in CHARACTERS:
            build_text(dejavu / "DejaVuSans.ttf", size, 400, part)
            build_text(dejavu / "DejaVuSans-Bold.ttf", size, 700, part)
    build_title(jacquard)
