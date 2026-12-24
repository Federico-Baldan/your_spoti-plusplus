#!/usr/bin/env python3
"""Derive every brand file from the symbol.

    python3 web/scripts/brand.py

Sources, all in web/src/assets/brand/:
  symbol.svg    the symbol (a note cut out of a guitar pick): square viewBox
                with the drawing centred in it, no background tile (it has to
                work on dark and on light), no text. Its gradients have ids, so
                it can be inlined only once in a document.
  favicon.svg   the same pick with one layer, legible at the size of a tab.
  wordmark.svg  the name as outlined paths, painted with the ink below.

Written: web/public/{favicon.svg, favicon.ico} from favicon.svg,
web/public/{apple-touch-icon.png, icon-192.png, icon-512.png,
icon-maskable-512.png} and the README header docs/wordmark-on-{light,dark}.svg
from symbol.svg. The app (components/layout/Logo.tsx) and the
pages the server renders (web/serverpage.go) read symbol.svg directly.

Needs Python with playwright (and its Chromium) and Pillow.
"""

import io
import pathlib
import re

from PIL import Image
from playwright.sync_api import sync_playwright

WEB = pathlib.Path(__file__).resolve().parent.parent
BRAND = WEB / "src" / "assets" / "brand"
PUBLIC = WEB / "public"
DOCS = WEB.parent / "docs"

# Background behind the symbol where the platform cuts its own shape (Apple
# touch icon, maskable icon), which cannot be transparent there.
TILE = "#032f30"
INK = {"light": "#0a2a2b", "dark": "#e3eeed"}


def parts(path):
    """The viewBox and the inside of an SVG file."""
    text = path.read_text(encoding="utf-8")
    box = [float(v) for v in re.search(r'viewBox="([^"]+)"', text).group(1).split()]
    inner = text[text.index(">", text.index("<svg")) + 1 : text.rindex("</svg>")]
    return box, inner.strip()


def nested(path, x, y, w, h):
    box, inner = parts(path)
    view = " ".join(f"{v:g}" for v in box)
    return f'<svg x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" viewBox="{view}">{inner}</svg>'


def header(ink):
    """Symbol and name side by side, for the README."""
    (_, _, ww, wh), name = parts(BRAND / "wordmark.svg")
    size, gap = 104.0, 22.0
    # The symbol's centre sits on the middle of the lowercase letters (the
    # x-height), not of the whole box with its ascenders and descenders.
    centre = 71.25
    width = size + gap + ww
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width:g} {wh:g}" '
        f'width="{width:.0f}" height="{wh:.0f}" role="img" aria-label="your_spoti++">'
        f"{nested(BRAND / 'symbol.svg', 0, centre - size / 2, size, size)}"
        f'<g transform="translate({size + gap:g} 0)" fill="{ink}">{name}</g></svg>\n'
    )


def render(page, size, scale=1.0, background=None, source="symbol.svg"):
    """A brand SVG as a PNG of size x size; scale < 1 leaves a margin."""
    side = size * scale
    edge = (size - side) / 2
    back = f'<rect width="{size}" height="{size}" fill="{background}"/>' if background else ""
    svg = (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}">'
        f"{back}{nested(BRAND / source, edge, edge, side, side)}</svg>"
    )
    page.set_viewport_size({"width": size, "height": size})
    page.set_content(f"<style>html,body{{margin:0}}svg{{display:block}}</style>{svg}")
    png = page.screenshot(omit_background=True, clip={"x": 0, "y": 0, "width": size, "height": size})
    return Image.open(io.BytesIO(png)).convert("RGBA")


def main():
    (PUBLIC / "favicon.svg").write_bytes((BRAND / "favicon.svg").read_bytes())
    for theme, ink in INK.items():
        (DOCS / f"wordmark-on-{theme}.svg").write_text(header(ink), encoding="utf-8")
    with sync_playwright() as p:
        browser = p.chromium.launch()
        page = browser.new_page()
        ico = [render(page, s, source="favicon.svg") for s in (48, 32, 16)]
        ico[0].save(PUBLIC / "favicon.ico", sizes=[(48, 48), (32, 32), (16, 16)], append_images=ico[1:])
        for name, size in (("icon-192.png", 192), ("icon-512.png", 512)):
            render(page, size).save(PUBLIC / name, optimize=True)
        render(page, 180, 0.75, TILE).convert("RGB").save(PUBLIC / "apple-touch-icon.png", optimize=True)
        # A maskable icon is cut to any shape: the drawing stays well inside it.
        render(page, 512, 0.7, TILE).convert("RGB").save(PUBLIC / "icon-maskable-512.png", optimize=True)
        browser.close()


if __name__ == "__main__":
    main()
