"""Draw the pictures of README.md and CHANGELOG.md, from the ones of the site. Run pictures.py and fonts.py before.

Usage: python scripts/readme.py <DejaVuSansMono-Bold.ttf> <jacquard-24-latin-400-normal.woff2>
Needs: numpy, scipy, pillow, fonttools, brotli
"""

import sys
from io import BytesIO
from pathlib import Path

import numpy as np
from fontTools.ttLib import TTFont
from PIL import Image, ImageDraw, ImageFont
from scipy.ndimage import binary_dilation, label

from pictures import CREAM, INK, MASCOTS, PAPER, RADIUS, RED, RING, RUNE_ROWS, rune_pictures
from pixels import ramp, rgb, threshold

ROOT = Path(__file__).parent.parent
WEB = ROOT / "web"
OUTPUT = ROOT / ".github/assets"

# GitHub shows the pictures of the day on its light themes, and the ones of the night on its dark themes.
# title: the letters. edge: their outline. tile: the chessboard, whose other cells are transparent
THEMES = {
    "day": {"title": "#a3132f", "edge": CREAM, "tile": "#f3bdb4"},
    "night": {"title": "#f2616a", "edge": INK, "tile": "#4a1f3a"},
}
NIGHT_SKY = ["#1d1238", "#3b1d56", "#7a2f6b"]
STARS = [(52, 34), (70, 27), (96, 30), (127, 66), (34, 60), (124, 88), (41, 47), (88, 38)]

TITLES = ["features", "install", "docs", "license"]
# The first button is the main one.
BUTTONS = ["Install", "Docs", "API", "Changelog"]

SIZE = 2 * (RADIUS + RING) + 1  # of a medallion
OUTER = RADIUS + RING - 5.6  # where the runes start, as in RuneRing.tsx
RING_TEXT = "kawaii·encrypted·" * 2
FRAMES, FRAME = 70, 100  # for the half turn after which the text is the same, and in milliseconds


def load(font, size):
    """Pillow does not read every WOFF2 file."""
    data = BytesIO()
    source = TTFont(font)
    source.flavor = None
    source.save(data)
    data.seek(0)
    return ImageFont.truetype(data, size)


def write(text, font):
    """The pixels of a text, without an empty row or column around them."""
    left, top, right, bottom = font.getbbox(text, anchor="ls")
    cell = Image.new("L", (right - left + 4, bottom - top + 4))
    draw = ImageDraw.Draw(cell)
    draw.fontmode = "1"
    draw.text((2 - left, 2 - top), text, fill=255, font=font, anchor="ls")
    pixels = np.asarray(cell) > 0
    rows, columns = np.nonzero(pixels)
    return pixels[rows.min() : rows.max() + 1, columns.min() : columns.max() + 1]


def canvas(height, width):
    return np.zeros((height, width, 4), "uint8")


def fill(picture, pixels, color, top=0, left=0):
    height, width = pixels.shape
    picture[top : top + height, left : left + width][pixels] = [*rgb(color), 255]


def place(picture, other, top, left):
    height, width = other.shape[:2]
    shown = other[..., 3] > 0
    picture[top : top + height, left : left + width][shown] = other[shown]


def enlarge(picture, scale):
    return picture.repeat(scale, 0).repeat(scale, 1)


def index(pictures):
    """The colors of some pictures of the same size, and the number of the color of each pixel. The transparent one is the first."""
    values, numbers = np.unique(np.array([canvas(*pictures[0].shape[:2]), *pictures]).view("uint32"), return_inverse=True)
    numbers = numbers.reshape(-1, *pictures[0].shape[:2]).astype("uint8")
    return values.view("uint8").reshape(-1, 4)[:, :3], numbers[1:]


def paint(colors, numbers, scale):
    """Browsers blur an enlarged picture, so the file already has large pixels."""
    image = Image.fromarray(enlarge(numbers, scale), "P")
    image.putpalette(colors.tobytes())
    return image


def save(picture, scale, name):
    colors, numbers = index([picture])
    paint(colors, numbers[0], scale).save(OUTPUT / name, optimize=True, transparency=0)


def animate(frames, scale, name):
    """A GIF whose frames only hold the pixels that change."""
    colors, numbers = index(frames)
    changes = [numbers[0], *(np.where(after == before, 0, after) for before, after in zip(numbers, numbers[1:]))]
    first, *others = [paint(colors, change, scale) for change in changes]
    first.save(OUTPUT / name, save_all=True, append_images=others, duration=FRAME, loop=0, transparency=0, disposal=1, optimize=False)


def lay(picture, text, font, theme, top, scale=1, left=None):
    """Letters with an outline, which keeps them readable over a chessboard. They are centered without a left side."""
    colors = THEMES[theme]
    letters = np.pad(enlarge(write(text, font), scale), scale)
    left = (picture.shape[1] - letters.shape[1]) // 2 if left is None else left
    fill(picture, binary_dilation(letters, np.ones((2 * scale + 1, 2 * scale + 1))), colors["edge"], top, left)
    fill(picture, letters, colors["title"], top, left)


def medallion(name):
    return np.array(Image.open(WEB / f"src/assets/images/mascots/{name}.png").convert("RGBA"))


def night(picture):
    """The medallion of Rias under the moon. Her eyes have the colors of the sky too, in spots of a few pixels."""
    sky = np.any([(picture[..., :3] == rgb(color)).all(-1) for color in MASCOTS["rias"]["sky"]], axis=0)
    spots, _ = label(sky, np.ones((3, 3)))
    sky &= np.bincount(spots.ravel())[spots] > 8
    y, x = np.mgrid[0:SIZE, 0:SIZE]
    result = picture.copy()
    result[sky, :3] = ramp((y - RING) / (2 * RADIUS), NIGHT_SKY)[sky]
    moon = (np.hypot(x - 112, y - 46) <= 8.4) & (np.hypot(x - 108.5, y - 43.5) > 7.6)
    result[moon & sky, :3] = rgb("#fff0b8")
    for column, row in STARS:
        if sky[row, column]:
            result[row, column, :3] = rgb(CREAM)
    return result


def ring(runes, turn):
    """The pixels of the text around a medallion, like RuneRing.tsx. The turn goes from 0 to 1."""
    center = RADIUS + RING
    y, x = np.mgrid[0:SIZE, 0:SIZE]
    row = np.floor(OUTER - np.hypot(x - center, y - center)).astype(int)
    position = (np.arctan2(x - center, center - y) / (2 * np.pi) - turn) % 1 * len(RING_TEXT)
    index = position.astype(int) % len(RING_TEXT)
    width = 2 * np.pi * (OUTER - RUNE_ROWS / 2) / len(RING_TEXT)
    column = np.floor(position % 1 * width - (width - 8) / 2).astype(int)
    inside = (row >= 0) & (row < RUNE_ROWS) & (column >= 0) & (column < 8)
    text = np.array([runes[rune] for rune in RING_TEXT])
    return inside & text[index, np.clip(row, 0, RUNE_ROWS - 1), np.clip(column, 0, 7)]


def board(height, width, cell, near):
    """A chessboard that appears around the center and disappears before the sides."""
    y, x = np.mgrid[0:height, 0:width]
    distance = np.hypot((x + 0.5) / width - 0.5, (y + 0.5) / height - 0.5) * 2
    shown = np.minimum((distance - near) / 0.35, (1 - distance) / 0.3) * 0.98
    return ((x - width // 2) // cell + (y - height // 2) // cell) % 2 == 0, shown > threshold(height, width)


def banner(runes, title, theme, name):
    height, width = 224, 380
    picture = canvas(height, width)
    fill(picture, np.logical_and(*board(height, width, 16, 0.3)), THEMES[theme]["tile"])
    top, left = 14, (width - SIZE) // 2
    rias = medallion("rias")
    place(picture, night(rias) if theme == "night" else rias, top, left)

    frames = []
    for number in range(FRAMES):
        frame = picture.copy()
        fill(frame, ring(runes, number / FRAMES / 2), PAPER, top, left)
        lay(frame, "dxd.moe", title, theme, top + SIZE - 22, 2)
        frames.append(frame)
    animate(frames, 2, name)


def heading(text, font, theme, name):
    """A title that stands on a chessboard. The board disappears to the right."""
    tall, wide = write(text, font).shape
    height, width = tall + 6, wide + 64
    picture = canvas(height, width)
    y, x = np.mgrid[0:16, 0:width]
    shown = np.clip((width - x) / (width - 24), 0, 1) * 0.98 > threshold(16, width)
    fill(picture, ((x // 8 + y // 8) % 2 == 0) & shown, THEMES[theme]["tile"], height - 16)
    lay(picture, text, font, theme, 0, left=0)
    save(picture, 4, name)


def button(text, font, main, name):
    """The buttons of the site. Their pixels are half as large as the ones of the titles."""
    band, light, dark, ink = (RED, "#ffb3b0", "#a3132f", PAPER) if main else ("#f3bdb4", PAPER, "#dc9c88", INK)
    letters = write(text, font)
    height, width = 40, letters.shape[1] + 28
    picture = canvas(height, width)
    for inset, color in ((0, INK), (2, dark)):
        picture[inset : height - inset, inset : width - inset] = [*rgb(color), 255]
    picture[2 : height - 4, 2 : width - 4] = [*rgb(light), 255]
    picture[4 : height - 4, 4 : width - 4] = [*rgb(band), 255]
    baseline = 13 + write("I", font).shape[0]
    top = baseline - write(text.replace("g", "o"), font).shape[0]
    fill(picture, letters, ink, top, 14)
    save(picture, 2, name)


def portrait(name):
    """The medallion with a thin ring. The drawing keeps its size and its frame."""
    center, edge = RADIUS + RING, RADIUS + 8
    y, x = np.mgrid[-edge : edge + 1, -edge : edge + 1]
    distance = np.hypot(x, y)
    picture = medallion(name)[center - edge : center + edge + 1, center - edge : center + edge + 1]
    fill(picture, distance > RADIUS + 6.4, INK)
    picture[distance > edge + 0.4] = 0
    return picture


def changelog(title, theme, name):
    """All the mascots in a row, with the title over them."""
    height, width = 132, 380
    picture = canvas(height, width)
    fill(picture, np.logical_and(*board(height, width, 16, 0)), THEMES[theme]["tile"])
    picture = enlarge(picture, 2)  # the drawings have pixels half as large
    step, size = 114, 2 * (RADIUS + 8) + 1
    left = (2 * width - step * (len(MASCOTS) - 1) - size) // 2
    for number, mascot in enumerate(MASCOTS):
        place(picture, portrait(mascot), 24, left + number * step)
    letters = canvas(height, width)
    lay(letters, "changelog", title, theme, 66, 2)
    place(picture, enlarge(letters, 2), 0, 0)
    save(picture, 2, name)


if __name__ == "__main__":
    mono, jacquard = map(Path, sys.argv[1:3])
    OUTPUT.mkdir(parents=True, exist_ok=True)
    drawings = rune_pictures(mono)
    site_title = load(WEB / "src/assets/fonts/dxd-title.woff2", 43)
    titles = load(jacquard, 43)
    labels = load(WEB / "src/assets/fonts/dxd-pixel-16-700.woff2", 16)
    for look in THEMES:
        banner(drawings, site_title, look, f"banner-{look}.gif")
        changelog(titles, look, f"changelog-{look}.png")
        for word in TITLES:
            heading(word, titles, look, f"{word}-{look}.png")
    for word in BUTTONS:
        button(word, labels, word == BUTTONS[0], f"button-{word.lower()}.png")
    for mascot in MASCOTS:
        save(portrait(mascot), 2, f"{mascot}.png")
