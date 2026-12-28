"""Draw the pictures of the site: the ground, the medallions and their runes, the figures of the page that does not exist and what is behind them, the end of the progress bar and the icon.

Usage: python scripts/pictures.py <folder of the drawings: one <mascot>.png each, with a transparent background, and <mascot>-figure.png for FIGURES> <DejaVuSansMono-Bold.ttf> <jacquard-24-latin-400-normal.woff2>
Needs: numpy, scipy, pillow, fonttools, brotli
"""

import sys
from pathlib import Path

import numpy as np
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.ttLib import TTFont
from PIL import Image, ImageDraw, ImageEnhance, ImageFilter, ImageFont
from scipy.ndimage import binary_dilation, label

from pixels import linear, ramp, reduce, rgb, threshold

WEB = Path(__file__).parent.parent / "web"
IMAGES = WEB / "src/assets/images"

CREAM, PAPER, INK, RED = "#fff4e6", "#fffaf4", "#2a1030", "#d8263c"

# Per mascot:
#   box: the part of the drawing to keep. width: its size in pixels of the medallion. left, top: where its corner goes
#   ring: the color of the ring and of its lines. sky: from top to bottom
#   palette: 16 colors, like the pictures of a PC-98. saturation, dither: how to bring the drawing to them
MASCOTS = {
    "rias": {
        "box": (80, 190, 922, 806), "width": 250, "left": -13, "top": 20,
        "ring": (RED, "#ffb3b0"), "sky": ["#7fd6dc", "#a9e3e3", "#d3f0ea"],
        "palette": ["#0b0713", INK, "#5a0f2c", "#a3132f", RED, "#f2616a", "#ffb3b0", "#ffe0cc", "#dc9c88", PAPER, "#b9aecb", "#6a6288", "#38304f", "#1f6f96", "#7fd6dc", "#b0206a"],
        "saturation": 1, "dither": 0.8,
    },
    "akeno": {
        "box": (250, 30, 790, 560), "width": 155, "left": 0, "top": 13,
        "ring": ("#4d2f9e", "#c3b0ff"), "sky": ["#ffd27a", "#ffe2a6", "#fff0d0"],
        "palette": ["#0b0713", "#1a1535", "#2c2858", "#403d82", "#6462bd", "#a5a3ee", "#372a3b", "#574655", "#b9aecb", PAPER, "#ffe0cc", "#f5b3a2", "#d6286f", "#8a1450", "#ee8a2c", "#ffc061"],
        "saturation": 1.5, "dither": 0.6,
    },
    "asia": {
        "box": (80, 14, 300, 240), "width": 158, "left": 19, "top": 19,
        "ring": ("#1b7a57", "#a6efc8"), "sky": ["#ffb9c6", "#ffd3d6", "#ffeae4"],
        "palette": ["#0b0713", "#3a1d16", "#7a3f16", "#b8741c", "#e6ab2e", "#f9d765", "#fff0b0", PAPER, "#ffe0cc", "#f0b09a", "#0f4a3a", "#2f9e6b", "#22384f", "#3f5c76", "#1f5fa0", "#a9c4d0"],
        "saturation": 1.15, "dither": 0.45,
    },
    "koneko": {
        "box": (0, 0, 520, 560), "width": 154, "left": -2, "top": 22,
        "ring": ("#f2b62e", "#fff0b8"), "sky": ["#3c3560", "#5a5084", "#857aac"],
        "palette": ["#0b0713", "#241c30", "#4a4258", "#6f6880", "#958fa3", "#b9b4c4", "#d9d6de", "#f1eff2", PAPER, "#ffe0cc", "#f0b09a", "#c9735e", "#6e3d10", "#c98412", "#f7cf3e", "#3d5560"],
        "saturation": 1.2, "dither": 0.5,
    },
    "xenovia": {
        "box": (0, 0, 440, 400), "width": 151, "left": 2, "top": 18,
        "ring": ("#1d55b0", "#9fd0ff"), "sky": ["#ffb3a0", "#ffcdbf", "#ffe6dc"],
        "palette": ["#0b0713", "#101c4c", "#123a8c", "#1c5fc4", "#4f97ec", "#b4dbff", "#3a1050", "#7d2a98", "#1f6a5a", "#ffe0cc", "#f0b09a", PAPER, "#1f5f8a", "#8fdcf2", "#5a3a10", "#d9a21c"],
        "saturation": 1.15, "dither": 0.5,
    },
    "irina": {
        "box": (0, 0, 270, 240), "width": 162, "left": -3, "top": 15,
        "ring": ("#c2500f", "#ffd0a0"), "sky": ["#b3b4f0", "#cccdf6", "#e6e6fb"],
        "palette": ["#0b0713", "#2b2440", "#5c2a16", "#9c4a22", "#d9782f", "#f5a55a", "#ffd3a0", PAPER, "#ffe0cc", "#f0b09a", "#c23a4a", "#4a50b4", "#7f88e6", "#6a2a86", "#b04fc0", "#c9c3da"],
        "saturation": 1.15, "dither": 0.5,
    },
}  # fmt: skip

# What changes for a figure that comes from another drawing than the medallion: <mascot>-figure.png.
FIGURES = {
    "irina": {
        "box": (0, 0, 660, 312), "width": 264,
        "palette": ["#0b0713", "#2b2440", "#5c2a16", "#9c4a22", "#d9782f", "#f5a55a", "#ffd3a0", PAPER, "#ffe0cc", "#f0b09a", "#22232c", "#3d3f4c", "#6b6e7e", "#c9c3da", "#4a2470", "#9468c8"],
    },
}  # fmt: skip
FIGURE_ROWS = 200  # the rest of a figure is always hidden

RADIUS, RING = 57, 22  # of the portrait, then of the ring around it
RUNES = "abcdefghijklmnopqrstuvwxyz0123456789.~·"
RUNE_ROWS = 12


def save(colors, shown, path):
    Image.fromarray(np.dstack([colors, (shown * 255).astype("uint8")]).astype("uint8"), "RGBA").save(path, lossless=True, quality=100, method=6)


def ground(width, height, cell, path):
    """What hides the chessboard of the page behind the content, and lets it appear around. Its center is the corner of a cell."""
    y, x = np.mgrid[0:height, 0:width]
    distance = np.hypot((x - width / 2) / (width / 2), (y - height * 0.45) / (height * 0.6))
    shown = ((x // cell + y // cell) % 2 == 1) & (np.clip((distance - 0.3) / 0.62, 0, 1) > threshold(height, width))
    save(np.where(shown[..., None], 0, rgb(CREAM)), ~shown, path)


def character(source, box, width, palette, saturation, dither):
    """The drawing at the size of its pixels, with an ink outline."""
    drawing = Image.open(source).convert("RGBA").crop(box)
    data = np.asarray(drawing).astype(float)
    alpha = data[..., 3:] / 255
    height = round(drawing.height * width / drawing.width)
    layers = np.dstack([linear(data[..., :3]) * alpha, alpha]).astype("float32")
    small = np.dstack([np.asarray(Image.fromarray(layers[..., i]).resize((width, height), Image.LANCZOS)) for i in range(4)])
    alpha = np.clip(small[..., 3], 0, 1)
    light = np.clip(small[..., :3] / np.maximum(alpha, 0.05)[..., None], 0, 1)
    picture = np.where(light <= 0.0031308, light * 12.92, 1.055 * light ** (1 / 2.4) - 0.055) * 255
    vivid = ImageEnhance.Color(Image.fromarray(picture.astype("uint8"))).enhance(saturation)
    sharp = vivid.filter(ImageFilter.UnsharpMask(0.8, 90, 0))
    shown = np.pad(alpha > 0.55, 1)
    colors = np.pad(reduce(np.asarray(sharp), palette, dither), ((1, 1), (1, 1), (0, 0)))
    outline = binary_dilation(shown) & ~shown
    colors[outline] = rgb(INK)
    return colors, shown | outline


def medallion(source, path, box, width, left, top, ring, sky, palette, saturation, dither):
    """The portrait and its ring. The page writes the runes, because they change."""
    center = RADIUS + RING
    size = 2 * center + 1
    edge = center + 0.4  # no radius is whole: it would leave one lone pixel on each side
    y, x = np.mgrid[0:size, 0:size]
    distance = np.hypot(x - center, y - center)
    colors = np.zeros((size, size, 3), "uint8")
    band, line = ring
    for radius, color in ((edge, INK), (center - 2.2, band), (center - 3.6, line), (center - 4.6, band), (RADIUS + 4.4, line), (RADIUS + 3.4, INK)):
        colors[distance <= radius] = rgb(color)
    inside = distance <= RADIUS + 1.4
    colors[inside] = ramp((y - RING) / (2 * RADIUS), sky)[inside]
    portrait, shown = character(source, box, width, palette, saturation, dither)
    rows, columns = np.nonzero(shown)
    kept = (rows + top < size) & (columns + left >= 0) & (columns + left < size)
    rows, columns = rows[kept], columns[kept]
    kept = inside[rows + top, columns + left]
    rows, columns = rows[kept], columns[kept]
    colors[rows + top, columns + left] = portrait[rows, columns]
    save(colors, distance <= edge, path)


def figure(source, path, box, width, palette, saturation, dither, **_):
    """The whole drawing, with the pixels of the medallion."""
    drawing = Image.open(source)
    whole = drawing.convert("RGBA").getbbox(alpha_only=True)
    scale = width / (box[2] - box[0])
    colors, shown = character(source, whole, round((whole[2] - whole[0]) * scale), palette, saturation, dither)
    rows = min(FIGURE_ROWS, len(shown) - (2 if whole[3] > drawing.height - 4 else 0))  # no outline under a drawing that was cut
    pieces, _ = label(shown, np.ones((3, 3)))
    shown &= np.bincount(pieces.ravel())[pieces] > 10  # the end of a thin lock of hair can be alone
    save(colors[:rows], shown[:rows], path)


def sky(path, colors):
    """A strip that repeats from left to right."""
    y = np.mgrid[0:240, 0:4][0]
    save(ramp(y / 240, colors), np.full(y.shape, True), path)


def magic_circle(font, path):
    """A mask. The page gives the color."""
    size, center = 193, 96
    y, x = np.mgrid[0:size, 0:size] - center
    distance, angle = np.hypot(x, y), np.arctan2(x, -y) / (2 * np.pi) % 1
    lines = np.any([np.abs(distance - radius) <= half for radius, half in ((95, 1.1), (91, 0.6), (74, 1.1), (37, 0.6), (33, 1.1))], axis=0)
    corners = [(74 * np.sin(turn), -74 * np.cos(turn)) for turn in np.arange(6) * np.pi / 3]
    for start, (x1, y1) in enumerate(corners):  # the six sides of the two triangles
        x2, y2 = corners[(start + 2) % 6]
        away = np.abs((x2 - x1) * (y - y1) - (y2 - y1) * (x - x1)) / np.hypot(x2 - x1, y2 - y1)
        lines |= (away <= 0.8) & (distance <= 74) & (distance >= 37)
    pictures, text = rune_pictures(font), "there·is·no·page·at·this·address·" + "404·"
    place = angle * len(text)
    index, row = place.astype(int), np.floor(89 - distance).astype(int)
    column = np.floor((place - index) * (2 * np.pi * 83 / len(text)) - (2 * np.pi * 83 / len(text) - 8) / 2).astype(int)
    band = (row >= 0) & (row < RUNE_ROWS) & (column >= 0) & (column < 8)
    letters = np.array([pictures[rune] for rune in text])
    lines[band] |= letters[index[band], row[band], column[band]]
    save(np.zeros((size, size, 3)), lines, path)


def rune_pictures(font):
    """The pixels of each rune, 8 wide and 12 high."""
    face = ImageFont.truetype(str(font), 12)
    pictures = {}
    for rune in RUNES:
        cell = Image.new("L", (8, RUNE_ROWS))
        draw = ImageDraw.Draw(cell)
        draw.fontmode = "1"
        draw.text((4, 9), rune, fill=255, font=face, anchor="ms")
        pictures[rune] = np.asarray(cell) > 0
    return pictures


def runes(font, path):
    """One line per rune: its rows, two hexadecimal digits each."""
    lines = []
    for rune, pixels in rune_pictures(font).items():
        rows = np.packbits(pixels, axis=1).tobytes().hex()
        lines.append(f'  {rune}: "{rows}",' if rune.isalpha() else f'  "{rune}": "{rows}",')
    path.write_text(
        "// Written by scripts/pictures.py. Each rune is 8 pixels wide and 12 high: two hexadecimal digits per row.\n"
        "export const RUNES: Record<string, string> = {\n" + "\n".join(lines) + "\n};\n",
        encoding="utf-8",
    )


def progress_edge(path):
    """A mask. The page gives the color."""
    value = np.repeat(np.linspace(0.95, 0.05, 12)[None], 4, 0)
    save(np.zeros((4, 12, 3)), value > threshold(4, 12), path)


def icon(font, path):
    """The d of the title on a red square."""
    title = TTFont(font)
    glyphs = title.getGlyphSet()
    pen = DecomposingRecordingPen(glyphs)
    glyphs[title.getBestCmap()[ord("d")]].draw(pen)
    commands = {"moveTo": "M", "lineTo": "L", "closePath": "Z"}
    shape = "".join(commands[name] + " ".join(f"{x // 30 + 8} {28 - y // 30}" for x, y in points) for name, points in pen.value)
    path.write_text(
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" shape-rendering="crispEdges"><title>dxd</title><path fill="{INK}" d="M0 0h32v32H0z"/>'
        f'<path fill="{RED}" d="M2 2h28v28H2z"/><path fill="{PAPER}" d="{shape}"/></svg>\n',
        encoding="utf-8",
    )


if __name__ == "__main__":
    drawings, mono, jacquard = map(Path, sys.argv[1:4])
    ground(768, 480, 24, IMAGES / "ground.webp")
    ground(256, 448, 16, IMAGES / "ground-small.webp")
    for name, look in MASCOTS.items():
        medallion(drawings / f"{name}.png", IMAGES / f"mascots/{name}.webp", **look)
        source = f"{name}-figure.png" if name in FIGURES else f"{name}.png"
        figure(drawings / source, IMAGES / f"figures/{name}.webp", **look | FIGURES.get(name, {}))
        sky(IMAGES / f"skies/{name}.webp", look["sky"])
    magic_circle(mono, IMAGES / "magic-circle.webp")
    progress_edge(IMAGES / "progress-edge.webp")
    runes(mono, WEB / "src/components/runes.ts")
    icon(jacquard, WEB / "public/favicon.svg")
