#!/usr/bin/env python3
"""Build the ReOpenedSpy brand exports in assets/ from the artwork in assets/source/.

Needs Pillow, NumPy and the Montserrat font (for the badge's "POWERED BY" pill).
Rerun after replacing a source image; every file under assets/png/ is rebuilt.
"""
from __future__ import annotations

import argparse
from pathlib import Path
import subprocess

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

AQUA, EMERALD = (6, 167, 226), (45, 196, 105)
ROOT = Path(__file__).resolve().parent.parent / "assets"


def ink(rgb: np.ndarray, threshold: int = 40) -> np.ndarray:
    """Pixels that differ clearly from the white background."""
    return (255 - rgb.min(axis=2)) > threshold


def circle_alpha(size: tuple[int, int], cx: float, cy: float, r: float, ss: int = 4) -> np.ndarray:
    """An anti-aliased disc as alpha in [0, 1], supersampled `ss` times."""
    w, h = size
    ys, xs = np.mgrid[0:h * ss, 0:w * ss]
    inside = ((xs + 0.5) / ss - cx) ** 2 + ((ys + 0.5) / ss - cy) ** 2 <= r * r
    return inside.reshape(h, ss, w, ss).mean(axis=(1, 3))


def white_to_alpha(rgb: np.ndarray, solid: float = 0.55) -> tuple[np.ndarray, np.ndarray]:
    """Color-to-alpha against white, so soft edges and shadows suit any background.

    Pixels at least `solid` away from white stay opaque in their own color."""
    a0 = (255 - rgb.min(axis=2)) / 255.0
    a0 = np.clip((a0 - 0.03) / 0.97, 0, 1)  # JPEG noise in the background
    a = np.clip(a0 / solid, 0, 1)
    safe = np.where(a > 0, a, 1)[..., None]
    fg = np.clip((rgb - 255 * (1 - a[..., None])) / safe, 0, 255)
    return fg, a


def rgba(fg: np.ndarray, a: np.ndarray) -> Image.Image:
    return Image.fromarray(np.dstack([fg, a * 255]).round().astype(np.uint8), "RGBA")


def find_circle(mask: np.ndarray) -> tuple[float, float, float]:
    ys, xs = np.nonzero(mask)
    x0, x1, y0, y1 = xs.min(), xs.max(), ys.min(), ys.max()
    return (x0 + x1 + 1) / 2, (y0 + y1 + 1) / 2, max(x1 - x0 + 1, y1 - y0 + 1) / 2


def pad_box(alpha: Image.Image, pad: int) -> tuple[int, int, int, int]:
    x0, y0, x1, y1 = alpha.point(lambda v: 255 if v > 8 else 0).getbbox()
    return max(0, x0 - pad), max(0, y0 - pad), min(alpha.width, x1 + pad), min(alpha.height, y1 + pad)


def cut_emblem(src: Path) -> Image.Image:
    rgb = np.asarray(Image.open(src).convert("RGB")).astype(float)
    cx, cy, r = find_circle(ink(rgb))
    a = circle_alpha((rgb.shape[1], rgb.shape[0]), cx, cy, r + 0.5)
    side = int(round(2 * r)) + 8
    x0, y0 = int(round(cx - side / 2)), int(round(cy - side / 2))
    return rgba(rgb, a).crop((x0, y0, x0 + side, y0 + side))


def cut_logo(src: Path) -> tuple[Image.Image, Image.Image]:
    """The horizontal logo on a transparent background, and its wordmark alone."""
    rgb = np.asarray(Image.open(src).convert("RGB")).astype(float)
    mask = ink(rgb)
    cols = np.nonzero(mask.any(axis=0))[0]
    # The emblem is the first block of columns; the text starts after a clear gap.
    emblem_end = cols[np.nonzero(np.diff(cols) > 20)[0][0]] + 1
    cx, cy, r = find_circle(mask[:, :emblem_end])
    fg, a = white_to_alpha(rgb)
    disc = circle_alpha((rgb.shape[1], rgb.shape[0]), cx, cy, r + 0.5)
    inside = disc > 0
    fg[inside] = rgb[inside]
    a = np.where(inside, disc, a)
    full = rgba(fg, a)
    logo = full.crop(pad_box(full.getchannel("A"), 8))
    # Wordmark: the text columns, down to the gap above the tagline.
    rows = np.nonzero(mask[:, emblem_end + 20:].any(axis=1))[0]
    split = rows[np.nonzero(np.diff(rows) > 4)[0][0]] + 1
    word = full.crop((emblem_end + 20, 0, rgb.shape[1], split))
    return logo, word.crop(pad_box(word.getchannel("A"), 6))


def for_dark(img: Image.Image, keep_left: int = 0) -> Image.Image:
    """Lighten the slate lettering (unsaturated pixels) for dark backgrounds; aqua and green stay.

    Columns left of `keep_left` (the emblem) are untouched."""
    px = np.asarray(img).astype(float)
    rgb, a = px[..., :3], px[..., 3]
    hi, lo = rgb.max(axis=2), rgb.min(axis=2)
    gray = (hi - lo) < 0.62 * np.maximum(hi, 1)
    gray[:, :keep_left] = False
    lum = rgb @ np.array([0.299, 0.587, 0.114])
    # Only the opaque slate strokes and a thin band around them change; shadows and the
    # aqua and green letters' edges keep their colors, so nothing grows a light halo.
    body = gray & (a >= 230) & (lum < 170)
    band = np.asarray(Image.fromarray((body * 255).astype(np.uint8)).filter(ImageFilter.MaxFilter(7))) > 0
    tint = np.array([0.93, 0.97, 1.0])
    light = np.clip(205 + (lum - 40) * 0.7, 0, 255)[..., None] * tint
    slate = band & (gray | (lum < 110))  # the strokes' dark navy outline is slate too
    core = slate & (a >= 230)
    edge = slate & (a < 230)  # anti-aliasing: one even silver, not amplified JPEG noise
    rgb = np.where(core[..., None], light, rgb)
    rgb = np.where(edge[..., None], 222 * tint, rgb)
    # The letters' light bevel rim vanishes on white but outlines them on dark: pull the edge in 2 px.
    eroded = np.asarray(Image.fromarray(a.astype(np.uint8)).filter(ImageFilter.MinFilter(5))).astype(float)
    rows = np.nonzero((a[:, keep_left:] > 40).any(axis=1))[0]
    gaps = np.nonzero(np.diff(rows) > 4)[0]
    stop = rows[gaps[0]] + 3 if len(gaps) else a.shape[0]  # the thin tagline stays as it is
    a[:stop, keep_left:] = eroded[:stop, keep_left:]
    return Image.fromarray(np.dstack([np.clip(rgb, 0, 255), a]).round().astype(np.uint8), "RGBA")


def font(weight: str, size: int) -> ImageFont.FreeTypeFont:
    path = subprocess.check_output(["fc-match", "-f", "%{file}", f"Montserrat:style={weight}"], text=True)
    return ImageFont.truetype(path, size)


def vgradient(size: tuple[int, int], top: tuple, bottom: tuple) -> Image.Image:
    w, h = size
    t = np.linspace(0, 1, h)[:, None, None]
    rows = np.array(top, float) * (1 - t) + np.array(bottom, float) * t
    return Image.fromarray(np.repeat(rows, w, axis=1).astype(np.uint8), "RGB").convert("RGBA")


def fit(img: Image.Image, width: int | None = None, height: int | None = None) -> Image.Image:
    w, h = img.size
    scale = (width / w) if width else (height / h)
    return img.resize((max(1, round(w * scale)), max(1, round(h * scale))), Image.LANCZOS)


def rounded(size: tuple[int, int], radius: int) -> Image.Image:
    mask = Image.new("L", size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, size[0] - 1, size[1] - 1), radius, fill=255)
    return mask


def badge(emblem: Image.Image, word: Image.Image, height: int) -> Image.Image:
    """The compact "powered by" badge, drawn at 4x and reduced for clean edges."""
    h = height * 4
    pad = int(h * 0.11)
    e = h - 2 * pad
    word_w = int(h * 2.6)
    tx = pad + e + int(h * 0.12)
    w = tx + word_w + int(h * 0.16)
    radius = int(h * 0.16)
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    img.paste(vgradient((w, h), (255, 255, 255), (222, 239, 247)), (0, 0), rounded((w, h), radius))
    border = max(2, h // 60)
    ImageDraw.Draw(img).rounded_rectangle((border // 2, border // 2, w - 1 - border // 2, h - 1 - border // 2),
                                          radius, outline=(169, 211, 232, 255), width=border)
    img.alpha_composite(fit(emblem, height=e), (pad, pad))
    label, pill_font = "POWERED BY", font("Bold", int(h * 0.15))
    lx0, ly0, lx1, ly1 = pill_font.getbbox(label)
    pill_h = int(h * 0.25)
    pill_w = (lx1 - lx0) + int(pill_h * 1.1)
    word_img = fit(word, width=word_w)
    gap = int(h * 0.06)
    top = (h - (pill_h + gap + word_img.height)) // 2
    img.paste(vgradient((pill_w, pill_h), (47, 192, 240), (5, 137, 198)), (tx, top), rounded((pill_w, pill_h), pill_h // 2))
    ImageDraw.Draw(img).text((tx + (pill_w - (lx1 - lx0)) // 2 - lx0, top + (pill_h - (ly1 - ly0)) // 2 - ly0),
                             label, font=pill_font, fill=(255, 255, 255, 255))
    img.alpha_composite(word_img, (tx - int(h * 0.01), top + pill_h + gap))
    return img.resize((round(w / 4), height), Image.LANCZOS)


def social(logo: Image.Image) -> Image.Image:
    """GitHub social preview: the horizontal logo over the sheet's ice-blue waves."""
    w, h = 1280, 640
    img = vgradient((w, h), (255, 255, 255), (221, 239, 248))
    xs = np.arange(w)
    t = np.linspace(0, 1, w)[None, :, None]
    tint = (np.array(AQUA) * (1 - t) + np.array(EMERALD) * t).repeat(h, axis=0)
    for base, amp, phase, alpha in ((470, 40, 0.0, 70), (530, 34, 1.7, 60)):
        ys = base + amp * np.sin(xs / w * 2 * np.pi * 1.2 + phase)
        wave = Image.new("L", (w, h), 0)
        ImageDraw.Draw(wave).polygon([(0, h)] + list(zip(xs.tolist(), ys.tolist())) + [(w, h)], fill=alpha)
        img.alpha_composite(Image.fromarray(np.dstack([tint, np.asarray(wave)]).astype(np.uint8), "RGBA"))
    art = fit(logo, width=1120)
    if art.height > 380:
        art = fit(logo, height=380)
    img.alpha_composite(art, ((w - art.width) // 2, (h - art.height) // 2 - 40))
    return img.convert("RGB")


def build(out: Path) -> list[Path]:
    src, png = out / "source", out / "png"
    png.mkdir(parents=True, exist_ok=True)
    emblem = cut_emblem(next(src.glob("emblem.*")))
    logo, word = cut_logo(next(src.glob("logo-horizontal.*")))
    files: dict[str, Image.Image] = {}
    for n in (1024, 512, 256, 128, 64, 48, 32, 16):
        files[f"emblem-{n}.png"] = fit(emblem, width=n)
    logo_dark = for_dark(logo, keep_left=round(logo.height * 1.02))
    word_dark = for_dark(word)
    for n in (1600, 1200, 600):
        files[f"logo-horizontal-{n}.png"] = fit(logo, width=n)
        files[f"logo-horizontal-dark-{n}.png"] = fit(logo_dark, width=n)
    for n in (1200, 600):
        files[f"wordmark-{n}.png"] = fit(word, width=n)
        files[f"wordmark-dark-{n}.png"] = fit(word_dark, width=n)
    for n in (180, 90):
        files[f"badge-powered-by-{n}.png"] = badge(emblem, word, n)
    mini = badge(emblem, word, 128)
    files["badge-mini-128x32.png"] = mini.resize((128, 32), Image.LANCZOS)
    files["badge-mini-256x64.png"] = mini.resize((256, 64), Image.LANCZOS)
    files["social-preview-1280x640.png"] = social(logo)
    written = []
    for name, img in files.items():
        img.save(png / name, optimize=True)
        written.append(png / name)
    return written


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=ROOT, help="assets directory, with source/ inside")
    args = parser.parse_args()
    for path in build(args.out):
        print(path.relative_to(args.out))


if __name__ == "__main__":
    main()
