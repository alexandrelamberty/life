#!/usr/bin/env python3
"""Builds Life Suite's identity (decision 0125) from one geometry: the "L."
monogram. It writes the SVG sources under docs/brand/ and every derived
picture the builds use (app icon, tray, Android launcher and adaptive icon,
browser extension, favicon), then the README banners and the social preview.

Run it from the repository root:  python3 docs/brand/build.py
Requires Inkscape 1.x (SVG to PNG, text to paths) and the Liberation Sans
font. Afterwards regenerate the Windows .ico and macOS .icns with
`cd app/wails/build && wails3 generate icons -input appicon.png
-macfilename darwin/icons.icns -windowsfilename windows/icon.ico`.

The section icons in the banners are Lucide icons (ISC licence), the same
the app shows in its menu.
"""
import os
import subprocess
import tempfile

GREEN, MINT, MINT_INK = "#2e6b53", "#5db38c", "#0f1a14"
OFF, DARK, DARK_TILE = "#f3f2ee", "#1d1e20", "#2b2c2f"
INK, INK_MUTED = "#1f1f1c", "#6a6964"
DARK_FG, DARK_MUTED = "#e8e6e1", "#a09e97"
SOFT, DARK_SOFT = "#e6efe9", "#1f3229"
FONT = "Liberation Sans"

# The mark on a 100×100 canvas, as fills (Android vector drawables have no
# strokes we can trust at every density): an L with round ends and a round
# outer corner, and a dot where the L's arm would rise — "L." for Life.
L_PATH = ("M30,29 A6.5,6.5 0 0 1 43,29 V64.5 H62.5 A6.5,6.5 0 0 1 62.5,77.5 "
          "H36.5 A6.5,6.5 0 0 1 30,71 Z")
DOT_PATH = "M55,36 A7.5,7.5 0 1 0 70,36 A7.5,7.5 0 1 0 55,36 Z"
MARK = L_PATH + " " + DOT_PATH
RX = 22  # the tile's corner radius, in % of its side

# Lucide 1.88 icons (ISC): Today, Tasks, Calendar, Journal, Contacts, Notes,
# Bookmarks, Feeds, Files, Whiteboards.
ICONS = {
    "sun": '<circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>',
    "square-check": '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="m16 9-5.5 5.5L8 12"/>',
    "calendar-days": '<path d="M8 2v3"/><path d="M16 2v3"/><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18"/><path d="M8 13h.01"/><path d="M12 13h.01"/><path d="M16 13h.01"/><path d="M8 17h.01"/><path d="M12 17h.01"/><path d="M16 17h.01"/>',
    "book-open": '<path d="M12 5v16"/><path d="M20.001 19A2 2 0 0 0 22 17V5a2 2 0 0 0-1.999-2L16 3.002A5 5 0 0 0 12 5a5 5 0 0 0-4-2H4a2 2 0 0 0-2 2v12a2 2 0 0 0 1.999 2H8a5 5 0 0 1 4 2 5 5 0 0 1 4-2z"/>',
    "contact": '<path d="M16 2v2"/><path d="M7 21v-2a2 2 0 0 1 2-2h6a2 2 0 0 1 2 2v2"/><path d="M8 2v2"/><circle cx="12" cy="10" r="3"/><rect x="3" y="3" width="18" height="18" rx="2"/>',
    "file-text": '<path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10 9H8"/><path d="M16 13H8"/><path d="M16 17H8"/>',
    "bookmark": '<path d="M17 3a2 2 0 0 1 2 2v15a1 1 0 0 1-1.496.868l-4.512-2.578a2 2 0 0 0-1.984 0l-4.512 2.578A1 1 0 0 1 5 20V5a2 2 0 0 1 2-2z"/>',
    "rss": '<path d="M4 11a9 9 0 0 1 9 9"/><path d="M4 4a16 16 0 0 1 16 16"/><circle cx="5" cy="19" r="1"/>',
    "folder-open": '<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>',
    "presentation": '<path d="M2 3h20"/><path d="M21 3v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V3"/><path d="m7 21 5-5 5 5"/>',
}

ROOT = os.getcwd()
BRAND = os.path.join(ROOT, "docs/brand")
BUILD = os.path.join(ROOT, "app/wails/build")
RES = os.path.join(BUILD, "android/app/src/main/res")


def svg(w, h, body, view=None):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" '
            f'viewBox="{view or f"0 0 {w} {h}"}">{body}</svg>\n')


def mark(fg, x=0, y=0, size=100, zoom=1.0):
    """The mark in colour fg in a size×size box; zoom > 1 enlarges it about
    the box's centre (small icons need a bigger mark to stay legible)."""
    k = size / 100 * zoom
    o = size / 2 - 50 * k
    return f'<path transform="translate({x + o:.3f},{y + o:.3f}) scale({k:.4f})" fill="{fg}" d="{MARK}"/>'


def tile(bg, fg, x=0, y=0, size=100, zoom=1.0, border=None):
    b = f' stroke="{border}" stroke-width="{size / 100:.2f}"' if border else ""
    return (f'<rect x="{x}" y="{y}" width="{size}" height="{size}" rx="{size * RX / 100:.2f}" fill="{bg}"{b}/>'
            + mark(fg, x, y, size, zoom))


def text(x, y, s, size, fill, weight=700, anchor="start"):
    return (f'<text x="{x}" y="{y}" font-family="{FONT}" font-weight="{weight}" font-size="{size}" '
            f'fill="{fill}" text-anchor="{anchor}">{s}</text>')


def icon_chip(name, x, y, size, bg, fg):
    k = size * 0.5 / 24
    o = size * 0.25
    return (f'<rect x="{x}" y="{y}" width="{size}" height="{size}" rx="{size * 0.26:.1f}" fill="{bg}"/>'
            f'<g transform="translate({x + o:.2f},{y + o:.2f}) scale({k:.4f})" fill="none" stroke="{fg}" '
            f'stroke-width="2" stroke-linecap="round" stroke-linejoin="round">{ICONS[name]}</g>')


def write(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(data)


def png(src_svg, out, w, h=None):
    os.makedirs(os.path.dirname(out), exist_ok=True)
    subprocess.run(["inkscape", src_svg, "-w", str(w), "-h", str(h or w), "-o", out],
                   check=True, stderr=subprocess.DEVNULL)


def outline(src, dst):
    """Converts the text of src to paths, so the SVG looks the same without the font."""
    subprocess.run(["inkscape", src, "--export-text-to-path", "--export-plain-svg", "-o", dst],
                   check=True, stderr=subprocess.DEVNULL)


def render(body_svg, out, w, h=None):
    with tempfile.NamedTemporaryFile("w", suffix=".svg", delete=False) as f:
        f.write(body_svg)
    try:
        png(f.name, out, w, h)
    finally:
        os.unlink(f.name)


def banner(dark):
    W, H = 1280, 320
    bg, fg, muted = (DARK, DARK_FG, DARK_MUTED) if dark else (OFF, INK, INK_MUTED)
    soft, accent = (DARK_SOFT, MINT) if dark else (SOFT, GREEN)
    b = [f'<rect width="{W}" height="{H}" rx="24" fill="{bg}"/>',
         tile(GREEN, "#ffffff", 64, 88, 144),
         text(240, 162, "Life Suite", 72, fg),
         text(242, 204, "Notes, tasks, calendar, journal and contacts,", 24, muted, 400),
         text(242, 236, "offline on every device, synced through your own server.", 24, muted, 400)]
    names = list(ICONS)
    for i, n in enumerate(names):
        col, row = i % 5, i // 5
        b.append(icon_chip(n, 900 + col * 66, 98 + row * 66, 54, soft, accent))
    return svg(W, H, "".join(b))


def social():
    W, H = 1280, 640
    b = [f'<rect width="{W}" height="{H}" fill="{OFF}"/>',
         tile(GREEN, "#ffffff", W / 2 - 84, 96, 168),
         text(W / 2, 376, "Life Suite", 96, INK, anchor="middle"),
         text(W / 2, 432, "Your notes, tasks, calendar and contacts — offline first, on your own server.", 28, INK_MUTED, 400, "middle")]
    n = len(ICONS)
    size, gap = 56, 18
    x0 = W / 2 - (n * size + (n - 1) * gap) / 2
    for i, name in enumerate(ICONS):
        b.append(icon_chip(name, x0 + i * (size + gap), 500, size, SOFT, GREEN))
    return svg(W, H, "".join(b))


def main():
    # Sources.
    write(f"{BRAND}/mark.svg", svg(100, 100, f'<path fill="currentColor" d="{MARK}"/>'))
    write(f"{BRAND}/icon.svg", svg(100, 100, tile(GREEN, "#ffffff")))
    write(f"{BRAND}/icon-small.svg", svg(100, 100, tile(GREEN, "#ffffff", zoom=1.3)))
    write(f"{BRAND}/icon-light.svg", svg(100, 100, tile(OFF, GREEN, border="#e2e0da")))
    write(f"{BRAND}/icon-dark.svg", svg(100, 100, tile(DARK_TILE, MINT)))
    write(f"{BRAND}/icon-mint.svg", svg(100, 100, tile(MINT, MINT_INK)))

    icon, small = f"{BRAND}/icon.svg", f"{BRAND}/icon-small.svg"
    # Desktop: the app icon (Linux packages, AppImage; .ico/.icns from it),
    # a scalable one for the hicolor theme, and the tray's (a bigger mark).
    png(icon, f"{BUILD}/appicon.png", 1024)
    write(f"{BUILD}/appicon.svg", open(icon).read())
    png(small, f"{BUILD}/trayicon.png", 64)
    # The frontend's favicon (a browser tab in `wails3 task dev`).
    write(f"{ROOT}/app/wails/frontend/public/favicon.svg", open(small).read())
    # Browser extension.
    for s in (16, 32, 48, 128):
        png(small if s <= 32 else icon, f"{ROOT}/extension/src/icons/{s}.png", s)
    # Android launcher, legacy (API < 26): square and round, per density.
    round_svg = svg(100, 100, f'<circle cx="50" cy="50" r="50" fill="{GREEN}"/>' + mark("#ffffff", zoom=0.95))
    for d, s in (("mdpi", 48), ("hdpi", 72), ("xhdpi", 96), ("xxhdpi", 144), ("xxxhdpi", 192)):
        # The legacy square icon keeps a margin, as launchers expect (44/48).
        body = svg(108, 108, tile(GREEN, "#ffffff", 4, 4, 100))
        render(body, f"{RES}/mipmap-{d}/ic_launcher.png", s)
        render(round_svg, f"{RES}/mipmap-{d}/ic_launcher_round.png", s)
    # Android adaptive icon (API 26+): green background, the mark as a vector
    # foreground inside the 66 dp safe zone, and a monochrome layer for
    # themed icons (Android 13).
    k = 0.86
    o = 54 - 50 * k
    write(f"{RES}/drawable/ic_launcher_foreground.xml", f'''<?xml version="1.0" encoding="utf-8"?>
<!-- Life's mark, "L." (decision 0125): the adaptive icon's foreground, white on transparent.
     Generated by docs/brand/build.py. -->
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="108dp"
    android:height="108dp"
    android:viewportWidth="108"
    android:viewportHeight="108">
    <group
        android:translateX="{o:.2f}"
        android:translateY="{o:.2f}"
        android:scaleX="{k}"
        android:scaleY="{k}">
        <path
            android:fillColor="#FFFFFFFF"
            android:pathData="{MARK}" />
    </group>
</vector>
''')
    adaptive = '''<?xml version="1.0" encoding="utf-8"?>
<!-- Life's launcher icon (decision 0125). Generated by docs/brand/build.py. -->
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@color/ic_launcher_background" />
    <foreground android:drawable="@drawable/ic_launcher_foreground" />
    <monochrome android:drawable="@drawable/ic_launcher_foreground" />
</adaptive-icon>
'''
    write(f"{RES}/mipmap-anydpi-v26/ic_launcher.xml", adaptive)
    write(f"{RES}/mipmap-anydpi-v26/ic_launcher_round.xml", adaptive)
    write(f"{RES}/values/ic_launcher_background.xml", f'''<?xml version="1.0" encoding="utf-8"?>
<!-- Generated by docs/brand/build.py (decision 0125). -->
<resources>
    <color name="ic_launcher_background">{GREEN.upper()}</color>
</resources>
''')
    # README banners and the repository's social preview: text as paths.
    for name, body in (("banner-light", banner(False)), ("banner-dark", banner(True)), ("social-preview", social())):
        raw = f"{BRAND}/{name}.raw.svg"
        write(raw, body)
        outline(raw, f"{BRAND}/{name}.svg")
        os.unlink(raw)
    png(f"{BRAND}/banner-light.svg", f"{BRAND}/banner-light.png", 2560, 640)
    png(f"{BRAND}/banner-dark.svg", f"{BRAND}/banner-dark.png", 2560, 640)
    png(f"{BRAND}/social-preview.svg", f"{BRAND}/social-preview.png", 1280, 640)


if __name__ == "__main__":
    main()
