#!/usr/bin/env python3
"""Regenerates the icons served by internal/api: favicon.svg, favicon.ico and
apple-touch-icon.png, all drawn from the same crescent-and-star geometry.

Usage: python3 scripts/make-icons.py      (needs Pillow: pip install pillow)

The output is committed; this script is only for changing the design.
"""
import math
import pathlib

from PIL import Image, ImageDraw

OUT = pathlib.Path(__file__).resolve().parent.parent / "internal" / "api" / "web"

BG = (15, 107, 82)  # #0f6b52
FG = (255, 255, 255)

# Geometry in a 64x64 box: crescent = circle A minus circle B, plus a small star.
A = (28.5, 33.0, 19.0)  # cx, cy, r
B = (37.5, 28.0, 16.0)


def star(cx, cy, ro, ri, rot=-90):
    pts = []
    for i in range(10):
        r = ro if i % 2 == 0 else ri
        a = math.radians(rot + i * 36)
        pts.append((cx + r * math.cos(a), cy + r * math.sin(a)))
    return pts


STAR = star(44.5, 22.5, 6.0, 2.5)


def render(px, rounded=True):
    """Draws the icon at px x px, supersampled 8x for smooth edges."""
    ss = 8
    n = px * ss
    k = n / 64.0
    img = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    if rounded:
        d.rounded_rectangle((0, 0, n - 1, n - 1), radius=14 * k, fill=BG + (255,))
    else:
        d.rectangle((0, 0, n, n), fill=BG + (255,))
    mask = Image.new("L", (n, n), 0)
    md = ImageDraw.Draw(mask)
    md.ellipse(((A[0] - A[2]) * k, (A[1] - A[2]) * k, (A[0] + A[2]) * k, (A[1] + A[2]) * k), fill=255)
    md.ellipse(((B[0] - B[2]) * k, (B[1] - B[2]) * k, (B[0] + B[2]) * k, (B[1] + B[2]) * k), fill=0)
    img.paste(Image.new("RGBA", (n, n), FG + (255,)), (0, 0), mask)
    d.polygon([(x * k, y * k) for x, y in STAR], fill=FG + (255,))
    return img.resize((px, px), Image.LANCZOS)


def main():
    # apple-touch-icon: full-bleed square; iOS rounds the corners itself.
    render(180, rounded=False).convert("RGB").save(OUT / "apple-touch-icon.png", optimize=True)
    # favicon.ico: 16, 32 and 48 px, PNG-compressed entries.
    render(256).save(OUT / "favicon.ico", format="ICO", sizes=[(16, 16), (32, 32), (48, 48)])

    pts = " ".join(f"{x:g},{y:g}" for x, y in STAR)
    svg = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="Crescent moon and star">
<rect width="64" height="64" rx="14" fill="#0f6b52"/>
<mask id="m"><rect width="64" height="64" fill="#fff"/><circle cx="{B[0]:g}" cy="{B[1]:g}" r="{B[2]:g}" fill="#000"/></mask>
<circle cx="{A[0]:g}" cy="{A[1]:g}" r="{A[2]:g}" fill="#fff" mask="url(#m)"/>
<polygon points="{pts}" fill="#fff"/>
</svg>
"""
    (OUT / "favicon.svg").write_text(svg)


if __name__ == "__main__":
    main()
