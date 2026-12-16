#!/usr/bin/env python3
"""Build the brand PNGs in assets/png from the logo in assets/source.

The source is the "powered by renwspy" artwork on a near-black background.
The script cuts it to transparency (keeping the black outline, so the art
reads on any background), separates the emblem, the "POWERED BY" line and the
wordmark, and composes every size listed in assets/README.md.

Needs Pillow, NumPy and the Montserrat font (fc-match). Run from anywhere:

    python3 tools/brand_assets.py
"""

from __future__ import annotations

import subprocess
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "assets" / "source" / "renwspy-powered-by.jpg"
OUT = ROOT / "assets" / "png"

BLUE = (0, 160, 254)
NIGHT = (9, 10, 14)
INK = (0, 0, 0)


def cut(src: np.ndarray) -> tuple[Image.Image, dict]:
    """The whole artwork as RGBA, and the boxes of its three parts."""
    h, w, _ = src.shape
    total, top = src.sum(-1), src.max(-1)
    # Blue and white parts, un-composited from the dark background.
    fa = np.clip((top - 26) / (235 - 26), 0, 1)
    color = np.clip(src / np.maximum(fa, 1e-3)[..., None], 0, 255)

    cols = np.nonzero((fa > 0.5).any(0))[0]
    gaps = np.nonzero(np.diff(cols) > 40)[0]
    split = (cols[gaps[0]] + cols[gaps[0] + 1]) // 2
    # The emblem: a disc whose black rim ends where the background starts.
    eys, exs = np.nonzero(fa[:, :split] > 0.5)
    cx, cy = (exs.min() + exs.max()) / 2, (eys.min() + eys.max()) / 2
    yy, xx = np.mgrid[0:h, 0:w]
    r = np.hypot(xx - cx, yy - cy)
    inner = (exs.max() - exs.min()) / 2
    rim = np.arange(int(inner), int(inner) + 40)
    dark = [total[int(cy), int(cx - k)] < 18 or total[int(cy), int(cx + k)] < 18 for k in rim]
    radius = rim[np.nonzero(dark)[0].max()] + 1.0

    # Text rows: "POWERED BY" above the wordmark, separated by a gap.
    text = fa[:, split:] > 0.5
    rows = np.nonzero(text.any(1))[0]
    rgap = np.nonzero(np.diff(rows) > 8)[0]
    line_end, word_start = rows[rgap[0]], rows[rgap[0] + 1]

    # The wordmark's black outline and shadow, closed and softened.
    shape = ((total < 18) | (top > 40)).astype(np.uint8) * 255
    shape = np.asarray(Image.fromarray(shape).filter(ImageFilter.MedianFilter(5))) > 0
    word = np.zeros_like(shape)
    word[word_start - 30 :, split:] = True
    letters = (fa > 0.5) & word
    near = np.asarray(Image.fromarray(letters.astype(np.uint8) * 255).filter(ImageFilter.MaxFilter(41))) > 0
    outline = (shape & near) | letters
    outline = Image.fromarray(outline.astype(np.uint8) * 255)
    outline = outline.filter(ImageFilter.MaxFilter(5)).filter(ImageFilter.MinFilter(5))
    oa = np.asarray(outline.filter(ImageFilter.GaussianBlur(0.8))).astype(float) / 255

    a = fa + oa * (1 - fa)
    rgb = color * (fa / np.maximum(a, 1e-3))[..., None]
    disc = np.clip(radius - r + 0.5, 0, 1)
    inside = r < radius + 1
    a = np.where(inside, disc, a)
    rgb = np.where(inside[..., None], src, rgb)
    art = Image.fromarray(np.dstack([rgb, a * 255]).clip(0, 255).astype(np.uint8), "RGBA")

    def box(mask: np.ndarray) -> tuple[int, int, int, int]:
        ys, xs = np.nonzero(mask)
        return int(xs.min()), int(ys.min()), int(xs.max()) + 1, int(ys.max()) + 1

    alpha = a > 0.02
    band = np.zeros_like(alpha)
    boxes = {"emblem": (int(cx - radius - 1), int(cy - radius - 1), int(cx + radius + 2), int(cy + radius + 2))}
    band[:] = False
    band[: line_end + 4, split:] = True
    boxes["line"] = box(alpha & band)
    band[:] = False
    band[line_end + 4 :, split:] = True
    boxes["word"] = box(alpha & band)
    boxes["all"] = box(alpha)
    return art, boxes


def recolor(img: Image.Image, rgb: tuple) -> Image.Image:
    out = Image.new("RGBA", img.size, rgb + (0,))
    out.putalpha(img.getchannel("A"))
    return out


def fit(img: Image.Image, width: int | None = None, height: int | None = None) -> Image.Image:
    w, h = img.size
    scale = width / w if width else height / h
    return img.resize((max(1, round(w * scale)), max(1, round(h * scale))), Image.LANCZOS)


def font(weight: str, size: int) -> ImageFont.FreeTypeFont:
    path = subprocess.check_output(["fc-match", "-f", "%{file}", f"Montserrat:style={weight}"], text=True)
    return ImageFont.truetype(path, size)


def side_by_side(left: Image.Image, right: Image.Image, gap: int) -> Image.Image:
    h = max(left.height, right.height)
    out = Image.new("RGBA", (left.width + gap + right.width, h), (0, 0, 0, 0))
    out.alpha_composite(left, (0, (h - left.height) // 2))
    out.alpha_composite(right, (left.width + gap, (h - right.height) // 2))
    return out


def on_panel(art: Image.Image, size: tuple[int, int], pad: float, radius: int) -> Image.Image:
    """Art centered on a dark panel the size of a game's badge slot."""
    w, h = size
    s = 4
    panel = Image.new("RGBA", (w * s, h * s), (0, 0, 0, 0))
    mask = Image.new("L", panel.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, w * s - 1, h * s - 1), radius * s, fill=255)
    panel.paste(Image.new("RGBA", panel.size, NIGHT + (255,)), (0, 0), mask)
    inner = (w * s * (1 - 2 * pad), h * s * (1 - 2 * pad))
    scale = min(inner[0] / art.width, inner[1] / art.height)
    piece = art.resize((round(art.width * scale), round(art.height * scale)), Image.LANCZOS)
    panel.alpha_composite(piece, ((w * s - piece.width) // 2, (h * s - piece.height) // 2))
    return panel.resize(size, Image.LANCZOS)


def mini(emblem: Image.Image, word: Image.Image, size: tuple[int, int]) -> Image.Image:
    """A game-menu badge: the emblem, then "POWERED BY" set large over the wordmark."""
    s = 8
    w, h = size[0] * s, size[1] * s
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    e = round(h * 0.96)
    out.alpha_composite(emblem.resize((e, e), Image.LANCZOS), (0, (h - e) // 2))
    left = e + round(h * 0.1)
    room = w - left
    mark = fit(word, room)
    f = font("Bold", round(h * 0.34))
    draw = ImageDraw.Draw(out)
    text = "POWERED BY"
    track = (room - draw.textlength(text, font=f)) / (len(text) - 1)
    top = (h - mark.height - round(h * 0.3)) // 2
    x = left
    for ch in text:
        draw.text((x, top - f.getbbox("P")[1]), ch, font=f, fill=(255, 255, 255))
        x += draw.textlength(ch, font=f) + track
    out.alpha_composite(mark, (left, h - top - mark.height))
    return out.resize(size, Image.LANCZOS)


def build(out: Path = OUT) -> None:
    src = np.asarray(Image.open(SOURCE).convert("RGB")).astype(float)
    art, b = cut(src)
    emblem = art.crop(b["emblem"])
    line = art.crop(b["line"])
    word = art.crop(b["word"])
    full = art.crop(b["all"])

    out.mkdir(parents=True, exist_ok=True)
    for old in out.glob("*.png"):
        old.unlink()

    def save(img: Image.Image, name: str) -> None:
        img.save(out / name, optimize=True)

    for size in (512, 256, 128, 64, 48, 32, 16):
        save(emblem.resize((size, size), Image.LANCZOS), f"emblem-{size}.png")

    logo = side_by_side(emblem, word, round(emblem.width * 0.1))
    for width in (1600, 1200, 600):
        save(fit(logo, width), f"logo-horizontal-{width}.png")
    for width in (1200, 600):
        save(fit(word, width), f"wordmark-{width}.png")

    # The artwork as drawn, "POWERED BY" in white for dark backgrounds, in black for light ones.
    light = art.copy()
    light.paste(recolor(line, INK), b["line"][:2])
    light = light.crop(b["all"])
    for width in (1200, 600, 300):
        save(fit(full, width), f"badge-powered-by-dark-{width}.png")
        save(fit(light, width), f"badge-powered-by-{width}.png")

    # Badge slots in game menus, the size of the old GameSpy and OpenSpy badges.
    for size in ((128, 32), (256, 64)):
        name = f"{size[0]}x{size[1]}"
        badge = mini(emblem, word, size)
        save(badge, f"badge-mini-{name}.png")
        save(on_panel(mini(emblem, word, (size[0] * 4, size[1] * 4)), size, 0.06, size[1] // 10), f"badge-mini-panel-{name}.png")

    social = Image.new("RGBA", (1280, 640), NIGHT + (255,))
    piece = fit(logo, 1000)
    social.alpha_composite(piece, ((1280 - piece.width) // 2, 140))
    draw = ImageDraw.Draw(social)
    tag = "GameSpy online services, revived  ·  renwspy.com"
    f = font("Medium", 34)
    tw = draw.textlength(tag, font=f)
    draw.text(((1280 - tw) / 2, 140 + piece.height + 50), tag, font=f, fill=(200, 214, 228))
    save(social.convert("RGB"), "social-preview-1280x640.png")


if __name__ == "__main__":
    build()
