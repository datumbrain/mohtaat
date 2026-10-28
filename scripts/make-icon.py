#!/usr/bin/env python3
"""Build the app icons from the Mohtaat logo.

Usage: scripts/make-icon.py [logo.png]

The source defaults to build/brand/AppIcon~ios-marketing.png, the 1024px iOS
export: an already-shaped tile with transparent corners. Its outline is kept
and it is scaled onto the macOS icon grid.

Writes build/appicon.png (1024, Apple icon grid: an 824px rounded square
centred on a transparent canvas with a soft shadow), docs/icon.png and the web
icons in build/brand/. Wails builds the .icns from appicon.png. The app's own
screens draw the mark as SVG (frontend/src/lib/Monogram.svelte), which this
does not touch.
"""
import os
import sys

from PIL import Image, ImageFilter

root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
brand = os.path.join(root, "build/brand")
SRC = sys.argv[1] if len(sys.argv) > 1 else os.path.join(brand, "AppIcon~ios-marketing.png")
CANVAS, BODY = 1024, 824

img = Image.open(SRC).convert("RGBA")
art = img.resize((BODY, BODY), Image.LANCZOS)
mask = art.getchannel("A")

out = Image.new("RGBA", (CANVAS, CANVAS), (0, 0, 0, 0))
off = (CANVAS - BODY) // 2
shadow = Image.new("L", (CANVAS, CANVAS), 0)
shadow.paste(mask, (off, off + 12))
shadow = shadow.filter(ImageFilter.GaussianBlur(14)).point(lambda v: int(v * 0.35))
out.paste(Image.new("RGBA", (CANVAS, CANVAS), (0, 0, 0, 255)), (0, 0), shadow)
out.paste(art, (off, off), mask)

out.save(os.path.join(root, "build/appicon.png"))
out.resize((512, 512), Image.LANCZOS).save(os.path.join(root, "docs/icon.png"))

# Maskable and touch icons are full-bleed squares (the platform applies its
# own mask), so the tile's white fills the transparent corners.
def square(size):
    tile = Image.new("RGBA", img.size, (255, 255, 255, 255))
    tile.alpha_composite(img)
    return tile.resize((size, size), Image.LANCZOS)


square(180).convert("RGB").save(os.path.join(brand, "apple-touch-icon.png"))
for size in (192, 512):
    square(size).save(os.path.join(brand, f"icon-{size}-maskable.png"))
    out.resize((size, size), Image.LANCZOS).save(os.path.join(brand, f"icon-{size}.png"))
out.save(os.path.join(brand, "favicon.ico"), sizes=[(16, 16), (32, 32), (48, 48)])
print("wrote build/appicon.png, docs/icon.png and build/brand/")
