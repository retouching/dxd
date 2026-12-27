"""Helpers shared by fonts.py and pictures.py."""

import numpy as np

BAYER = (np.array([[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]) + 0.5) / 16


def contours(pixels):
    """Yield the outline of a set of pixels as closed paths, with the ink on their right."""
    edges = {}
    for x, y in pixels:
        sides = (
            ((x, y + 1), (x, y + 1), (x + 1, y + 1)),
            ((x + 1, y), (x + 1, y + 1), (x + 1, y)),
            ((x, y - 1), (x + 1, y), (x, y)),
            ((x - 1, y), (x, y), (x, y + 1)),
        )
        for neighbour, start, end in sides:
            if neighbour not in pixels:
                edges.setdefault(start, []).append(end)
    while edges:
        start = here = next(iter(edges))
        path, step = [start], None
        while True:
            ends = edges[here]
            end = ends[0]
            if len(ends) > 1 and step:  # two pixels touch by a corner: turn right, so each keeps its own outline
                right = (here[0] + step[1], here[1] - step[0])
                end = right if right in ends else end
            ends.remove(end)
            if not ends:
                del edges[here]
            step, here = (end[0] - here[0], end[1] - here[1]), end
            if here == start:
                break
            path.append(here)
        corners = zip(path[-1:] + path[:-1], path, path[1:] + path[:1])
        yield [p for a, p, b in corners if not (a[0] == p[0] == b[0] or a[1] == p[1] == b[1])]


def rgb(color):
    return np.array([int(color[i : i + 2], 16) for i in (1, 3, 5)])


def threshold(height, width):
    return np.tile(BAYER, (height // 4 + 1, width // 4 + 1))[:height, :width]


def ramp(value, colors):
    """Dither values from 0 to 1 between the colors of a ramp."""
    position = np.clip(value, 0, 0.999) * (len(colors) - 1)
    index = position.astype(int) + (position % 1 > threshold(*value.shape))
    return np.array([rgb(c) for c in colors])[index].astype("uint8")


def linear(c):
    c = np.asarray(c, float) / 255
    return np.where(c <= 0.04045, c / 12.92, ((c + 0.055) / 1.055) ** 2.4)


def oklab(c):
    lms = np.array([[0.4122214708, 0.5363325363, 0.0514459929], [0.2119034982, 0.6806995451, 0.1073969566], [0.0883024619, 0.2817188376, 0.6299787005]])
    lab = np.array([[0.2104542553, 0.793617785, -0.0040720468], [1.9779984951, -2.428592205, 0.4505937099], [0.0259040371, 0.7827717662, -0.808675766]])
    return np.cbrt(linear(c) @ lms.T) @ lab.T


def reduce(picture, colors, amount=0.8):
    """Dither a picture to a palette. Two colors only mix when their hues agree or when both are nearly grey."""
    palette = np.array([rgb(c) for c in colors])
    lp, lab = oklab(palette), oklab(picture)
    chroma = np.hypot(lp[:, 1], lp[:, 2])
    cosine = (lp[:, None, 1:] * lp[None, :, 1:]).sum(-1) / np.maximum(chroma[:, None] * chroma[None], 1e-6)
    mates = (cosine > 0.55) | ((chroma[:, None] < 0.05) & (chroma[None] < 0.05))
    first = ((lab[:, :, None] - lp[None, None]) ** 2 * np.array([1, 1.6, 1.6])).sum(-1).argmin(-1)
    rest, result = lab - lp[first], first.copy()
    best, limit = np.full(first.shape, np.inf), threshold(*first.shape) * 0.5 + 0.02
    for other in range(len(palette)):
        step = lp[other] - lp[first]
        length = (step**2).sum(-1)
        allowed = (length > 1e-9) & (length < 0.045) & mates[first, other]
        share = np.clip(np.where(allowed, (rest * step).sum(-1) / np.maximum(length, 1e-9), 0), 0, 0.5)
        error = ((rest - share[..., None] * step) ** 2).sum(-1)
        better = allowed & (error < best)
        best = np.where(better, error, best)
        result = np.where(better, np.where(share * amount > limit, other, first), result)
    return palette[result].astype("uint8")
