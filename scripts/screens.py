"""Put three screens of the site together for README.md: a computer, a tablet and a phone. docs/agents/frontend.md says how to take them.

Usage: python scripts/screens.py <files.png> <album.png> <upload.png>
Needs: numpy, pillow, and the packages of pictures.py
"""

import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageChops, ImageFilter

from pictures import CREAM, INK, PAPER
from pixels import rgb

OUTPUT = Path(__file__).parent.parent / ".github/assets/screens.webp"
SCALE = 2  # pixels of a screen for each CSS pixel
PIXEL = 2 * SCALE  # side of a pixel of the devices, the same as in the pictures of the site. It divides the sides of a screen
SIZE = (648, 482)  # this size and the ones below are in pixels of the devices
SHADOWS = [(1.5, 1, 90), (5, 5, 120)]  # blur, distance to the bottom, and opacity out of 255
WIDTH = 1660  # twice the width in the page

# From the back to the front, in the order of the arguments:
#   place: of the left and top sides. case: its color, then its dark side, from the mascot of the screen in styles.css
#   shell, bezel: how thick the case and the black glass are around the screen. chin: what the case of a computer adds below
#   radius: of the outer corners. bar: the height of the status bar of a phone
DEVICES = [
    {"place": (54, 8), "case": ("#cfc2f0", "#a493d6"), "shell": 6, "bezel": 3, "chin": 12, "radius": 7, "bar": 0},
    {"place": (13, 215), "case": ("#b9e0c8", "#86bd9c"), "shell": 4, "bezel": 7, "chin": 0, "radius": 13, "bar": 0},
    {"place": (452, 75), "case": ("#f3bdb4", "#dc9c88"), "shell": 3, "bezel": 4, "chin": 0, "radius": 20, "bar": 14},
]
NECK, BASE = (76, 52), (164, 9)  # of the stand of the computer


def rounded(width, height, radius):
    """The pixels of a rectangle with round corners."""
    y, x = np.mgrid[0:height, 0:width] + 0.5
    across = np.maximum(np.maximum(radius - x, x - width + radius), 0)
    down = np.maximum(np.maximum(radius - y, y - height + radius), 0)
    return np.hypot(across, down) <= radius


def fill(picture, pixels, color, left, top):
    height, width = pixels.shape
    picture[top : top + height, left : left + width][pixels] = [*rgb(color), 255]


def block(picture, box, radius, case):
    """A part of a case: an ink outline, a light side at the top left and a dark one at the bottom right."""
    left, top, width, height = box
    fill(picture, rounded(width, height, radius), INK, left, top)
    inside = rounded(width - 2, height - 2, max(radius - 1, 0))
    fill(picture, inside, PAPER, left + 1, top + 1)
    moved = np.zeros_like(inside)
    moved[1:, 1:] = inside[:-1, :-1]
    fill(picture, inside & moved, case[1], left + 1, top + 1)
    fill(picture, inside & moved & moved[::-1, ::-1], case[0], left + 1, top + 1)


def device(screen, place, case, shell, bezel, chin, radius, bar):
    """A picture of the whole size with one device in it."""
    picture = np.zeros((SIZE[1], SIZE[0], 4), "uint8")
    left, top = place
    width, height = screen.width // PIXEL, screen.height // PIXEL + bar
    side = 1 + shell + bezel
    outer = (left, top, width + 2 * side, height + 2 * side + chin)
    if chin:
        middle, bottom = left + outer[2] // 2, top + outer[3]
        block(picture, (middle - NECK[0] // 2, bottom - 4, NECK[0], NECK[1] + 8), 0, (case[1], case[1]))
        block(picture, (middle - BASE[0] // 2, bottom + NECK[1], *BASE), 3, case)
    block(picture, outer, radius, case)
    glass = max(radius - 1 - shell, 0)
    fill(picture, rounded(width + 2 * bezel, height + 2 * bezel, glass), INK, left + 1 + shell, top + 1 + shell)
    shown = rounded(width, height, max(glass - bezel, 0))
    left, top = left + side, top + side
    fill(picture, shown, CREAM, left, top)
    if bar:
        fill(picture, rounded(38, 8, 4), INK, left + (width - 38) // 2, top + 3)
    if chin:
        fill(picture, rounded(10, 2, 0), case[1], left + (width - 10) // 2, top + height + bezel + (shell + chin) // 2)

    result = Image.fromarray(picture.repeat(PIXEL, 0).repeat(PIXEL, 1), "RGBA")
    part = Image.fromarray((shown[bar:] * 255).astype("uint8")).resize(screen.size, Image.Resampling.NEAREST)
    result.paste(screen, (left * PIXEL, (top + bar) * PIXEL), part)
    return result


def shadow(picture):
    """A thin shadow that draws the side of the device, and a wide one that lifts it. They show on the light themes of GitHub."""
    shape = picture.getchannel("A")
    result = Image.new("L", picture.size)
    for blur, down, opacity in SHADOWS:
        layer = Image.new("L", picture.size)
        layer.paste(opacity, (0, down * PIXEL), shape)
        result = ImageChops.lighter(result, layer.filter(ImageFilter.GaussianBlur(blur * PIXEL)))
    below = Image.new("RGBA", picture.size, INK)
    below.putalpha(result)
    return below


def main(screens):
    size = tuple(side * PIXEL for side in SIZE)
    picture = Image.new("RGBA", size, (*(int(value) for value in rgb(INK)), 0))
    for path, settings in zip(screens, DEVICES, strict=True):
        front = device(Image.open(path).convert("RGB"), **settings)
        picture = Image.alpha_composite(Image.alpha_composite(picture, shadow(front)), front)
    height = round(WIDTH * size[1] / size[0])
    picture.resize((WIDTH, height), Image.Resampling.LANCZOS).save(OUTPUT, quality=90, method=6)


if __name__ == "__main__":
    main(sys.argv[1:])
