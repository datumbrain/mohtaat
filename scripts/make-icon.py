#!/usr/bin/env python3
"""Draw the Mohtaat icons.

Usage: scripts/make-icon.py

The mark is a three-by-three grid of ink dots on a paper tile, with the top
right dot grown, drifted out of line and turned amber: the one thing that does
not belong. The tile is drawn here, so there is no source image to keep.

Writes:
  build/appicon.png           1024, Apple icon grid: an 824px rounded tile
                              centred on a transparent canvas, soft shadow
  build/darwin/iconfile.icns  every size drawn separately, with a larger mark
                              at 16 and 32 (needs macOS's iconutil). The
                              Makefile ships it in place of the one Wails
                              downscales from appicon.png
  build/brand/                the bare tile and the web icons
  docs/icon.png

The other two drawings of the mark are code and are not touched here:
frontend/src/lib/Monogram.svelte (in the app) and statusIcon in
background_darwin.go (the menu bar).
"""
import os
import shutil
import subprocess
import tempfile

from PIL import Image, ImageDraw, ImageFilter

root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
brand = os.path.join(root, "build/brand")

CANVAS, BODY = 1024, 824
PAPER_TOP, PAPER_BOTTOM = (0xFF, 0xFD, 0xFB), (0xEE, 0xE5, 0xDC)
INK, AMBER = (0x20, 0x1D, 0x1B), (0xB5, 0x65, 0x1D)

# The mark, on a 100-unit grid, the same numbers as Monogram.svelte.
GRID, DOT = (20, 50, 80), 10.5
ODD, ODD_R = (84, 16), 13
MIN, MAX = 9.5, 90.5  # the grid's extent, both ways. The odd dot overhangs it
# How much of the tile's width the grid spans. The grid is what is centred; the
# odd dot is left out of it, since being out of place is its point.
SPAN, SPAN_SMALL, SPAN_MASKABLE = 0.52, 0.64, 0.46
SS = 4  # supersampling


def gradient(size):
    ramp = Image.new("RGB", (1, size))
    for y in range(size):
        t = y / max(size - 1, 1)
        ramp.putpixel((0, y), tuple(round(a + (b - a) * t) for a, b in zip(PAPER_TOP, PAPER_BOTTOM)))
    return ramp.resize((size, size))


def outline(size):
    """The tile's shape: a superellipse, close to the macOS icon outline."""
    n, big = 5, size * SS
    half = (big - 1) / 2
    pts = []
    steps = 2000
    top = [(i / steps * 2 - 1) for i in range(steps + 1)]
    for x in top:
        pts.append((half + x * half, half - half * (1 - abs(x) ** n) ** (1 / n)))
    for x in reversed(top):
        pts.append((half + x * half, half + half * (1 - abs(x) ** n) ** (1 / n)))
    mask = Image.new("L", (big, big), 0)
    ImageDraw.Draw(mask).polygon(pts, fill=255)
    return mask.resize((size, size), Image.LANCZOS)


def square(size, span):
    """The tile without its outline, filling the square."""
    big = size * SS
    img = gradient(big)
    d = ImageDraw.Draw(img)
    if not span:  # the bare tile
        return img.resize((size, size), Image.LANCZOS).convert("RGBA")
    scale = big * span / (MAX - MIN)
    mid = big // 2

    # Whole pixels measured from the middle, so the grid is exactly symmetric
    # about it. Pillow truncates fractions and includes the far edge (the -1).
    def dot(x, y, r, fill):
        cx, cy = mid + round((x - 50) * scale), mid + round((y - 50) * scale)
        r = round(r * scale)
        d.ellipse((cx - r, cy - r, cx + r - 1, cy + r - 1), fill=fill)

    for y in GRID:
        for x in GRID:
            if (x, y) != (80, 20):
                dot(x, y, DOT, INK)
    dot(*ODD, ODD_R, AMBER)
    return img.resize((size, size), Image.LANCZOS).convert("RGBA")


def tile(size, span):
    img = square(size, span)
    img.putalpha(outline(size))
    return img


def icon(size, span):
    """The tile on the Apple icon grid, with its shadow."""
    k = size / CANVAS
    body = round(BODY * k)
    body += (size - body) % 2
    off = (size - body) // 2
    art = tile(body, span)
    shadow = Image.new("L", (size, size), 0)
    shadow.paste(art.getchannel("A"), (off, off + round(12 * k)))
    shadow = shadow.filter(ImageFilter.GaussianBlur(14 * k)).point(lambda v: int(v * 0.35))
    out = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    out.paste(Image.new("RGBA", (size, size), (0, 0, 0, 255)), (0, 0), shadow)
    out.alpha_composite(art, (off, off))
    return out


def icon16():
    """16 pixels is too few for the circles to land evenly, so the mark is
    placed pixel by pixel: two-pixel dots, and a three-pixel odd one."""
    out = icon(16, 0)
    d = ImageDraw.Draw(out)
    for y in (4, 7, 10):
        for x in (4, 7, 10):
            if (x, y) != (10, 4):
                d.rectangle((x, y, x + 1, y + 1), fill=INK)
    d.rectangle((10, 3, 12, 5), fill=AMBER)
    return out


def sized(size):
    if size == 16:
        return icon16()
    return icon(size, SPAN_SMALL if size <= 32 else SPAN)


app = icon(CANVAS, SPAN)
app.save(os.path.join(root, "build/appicon.png"))
sized(512).save(os.path.join(root, "docs/icon.png"))

tile(1024, SPAN).save(os.path.join(brand, "AppIcon~ios-marketing.png"))
# Maskable and touch icons are full squares: the platform applies its own mask.
square(180, SPAN).convert("RGB").save(os.path.join(brand, "apple-touch-icon.png"))
for size in (192, 512):
    square(size, SPAN_MASKABLE).save(os.path.join(brand, f"icon-{size}-maskable.png"))
    sized(size).save(os.path.join(brand, f"icon-{size}.png"))
ico = [sized(s) for s in (16, 32, 48)]
ico[-1].save(os.path.join(brand, "favicon.ico"), sizes=[i.size for i in ico], append_images=ico[:-1])

if shutil.which("iconutil"):
    with tempfile.TemporaryDirectory() as tmp:
        iconset = os.path.join(tmp, "icon.iconset")
        os.mkdir(iconset)
        for pt in (16, 32, 128, 256, 512):
            sized(pt).save(os.path.join(iconset, f"icon_{pt}x{pt}.png"))
            # A 16pt icon on a Retina screen is 32 pixels, still the small drawing.
            sized(pt * 2).save(os.path.join(iconset, f"icon_{pt}x{pt}@2x.png"))
        subprocess.run(
            ["iconutil", "-c", "icns", iconset, "-o", os.path.join(root, "build/darwin/iconfile.icns")],
            check=True,
        )
else:
    print("iconutil not found: build/darwin/iconfile.icns left alone")
print("wrote build/appicon.png, build/darwin/iconfile.icns, docs/icon.png and build/brand/")
