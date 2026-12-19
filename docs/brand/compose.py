#!/usr/bin/env python3
"""Draws the pictures that present Life Suite (decision 0125): the hero (the
desktop app with the phone in front of it), the ecosystem and sync diagrams,
and the social preview. They use the screenshots in docs/screenshots
(scripts/screenshots) and the identity of build.py.

Run it from the repository root, after build.py:  python3 docs/brand/compose.py
Requires Inkscape 1.x and the Liberation Sans font.
"""
import os
import json
import subprocess
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from build import (BRAND, DARK, DARK_FG, DARK_MUTED, DARK_SOFT, GREEN, INK,  # noqa: E402
                   INK_MUTED, MINT, OFF, ROOT, SOFT, svg, text, tile, write)

SHOTS = os.path.join(ROOT, "docs/screenshots")

THEMES = {
    "light": dict(bg1="#f6f5f1", bg2="#e4efe8", fg=INK, muted=INK_MUTED, soft=SOFT, accent=GREEN,
                  line="#cfd8d1", card="#ffffff", card_line="#e2e0da", glow="#2e6b53", dots="#2e6b53"),
    "dark": dict(bg1="#17181a", bg2="#15261e", fg=DARK_FG, muted=DARK_MUTED, soft=DARK_SOFT, accent=MINT,
                 line="#33433a", card="#232427", card_line="#34363a", glow="#5db38c", dots="#5db38c"),
}


def defs(t, w, h):
    return f'''<defs>
  <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="{t['bg1']}"/><stop offset="1" stop-color="{t['bg2']}"/>
  </linearGradient>
  <radialGradient id="glow" cx="0.75" cy="0.35" r="0.6">
    <stop offset="0" stop-color="{t['glow']}" stop-opacity="0.18"/><stop offset="1" stop-color="{t['glow']}" stop-opacity="0"/>
  </radialGradient>
  <pattern id="dots" width="28" height="28" patternUnits="userSpaceOnUse">
    <circle cx="2" cy="2" r="1.6" fill="{t['dots']}" fill-opacity="0.10"/>
  </pattern>
  <filter id="shadow" x="-10%" y="-10%" width="120%" height="130%">
    <feGaussianBlur in="SourceAlpha" stdDeviation="22"/>
    <feOffset dy="18"/>
    <feComponentTransfer><feFuncA type="linear" slope="0.28"/></feComponentTransfer>
    <feMerge><feMergeNode/><feMergeNode in="SourceGraphic"/></feMerge>
  </filter>
</defs>
<rect width="{w}" height="{h}" fill="url(#bg)"/>
<rect width="{w}" height="{h}" fill="url(#dots)"/>
<rect width="{w}" height="{h}" fill="url(#glow)"/>'''


def phone(x, y, h, shot, theme, uid):
    """A generic phone (no brand): a dark body, a punch-hole camera, a status
    bar, and the screenshot of the phone layout below it."""
    sw = h * 412 / 960            # screen width; the screen is 412×(915+45 status bar)
    bez = h * 0.028
    W, H = sw + 2 * bez, h + 2 * bez
    r = sw * 0.13
    sb = h * 45 / 960             # status bar height
    sbg = "#ffffff" if theme == "light" else "#1d1e20"
    sfg = "#1f1f1c" if theme == "light" else "#e8e6e1"
    k = sb / 45
    sx, sy = x + bez, y + bez
    status = (f'<text x="{sx + 28 * k:.1f}" y="{sy + 30 * k:.1f}" font-family="Liberation Sans" font-weight="700" '
              f'font-size="{17 * k:.1f}" fill="{sfg}">10:24</text>'
              f'<circle cx="{sx + sw / 2:.1f}" cy="{sy + 22 * k:.1f}" r="{9 * k:.1f}" fill="#0b0b0c"/>'
              # signal, wifi-ish dots, battery: plain shapes
              + "".join(f'<rect x="{sx + sw - 112 * k + i * 7 * k:.1f}" y="{sy + (30 - 4 - i * 3) * k:.1f}" '
                        f'width="{4.5 * k:.1f}" height="{(4 + i * 3) * k:.1f}" rx="{1 * k:.1f}" fill="{sfg}"/>' for i in range(4))
              + f'<rect x="{sx + sw - 72 * k:.1f}" y="{sy + 15 * k:.1f}" width="{34 * k:.1f}" height="{16 * k:.1f}" rx="{4 * k:.1f}" '
                f'fill="none" stroke="{sfg}" stroke-width="{1.6 * k:.1f}"/>'
              f'<rect x="{sx + sw - 69 * k:.1f}" y="{sy + 18 * k:.1f}" width="{22 * k:.1f}" height="{10 * k:.1f}" rx="{2 * k:.1f}" fill="{sfg}"/>')
    return (f'<g filter="url(#shadow)"><rect x="{x}" y="{y}" width="{W:.1f}" height="{H:.1f}" rx="{r + bez:.1f}" fill="#0e0f10"/>'
            f'<rect x="{x + 1.5}" y="{y + 1.5}" width="{W - 3:.1f}" height="{H - 3:.1f}" rx="{r + bez - 1.5:.1f}" fill="none" stroke="#3a3c40" stroke-width="3"/></g>'
            f'<clipPath id="scr{uid}"><rect x="{sx:.1f}" y="{sy:.1f}" width="{sw:.1f}" height="{h:.1f}" rx="{r:.1f}"/></clipPath>'
            f'<g clip-path="url(#scr{uid})"><rect x="{sx:.1f}" y="{sy:.1f}" width="{sw:.1f}" height="{h:.1f}" fill="{sbg}"/>'
            f'<image x="{sx:.1f}" y="{sy + sb:.1f}" width="{sw:.1f}" height="{h - sb:.1f}" href="{shot}" preserveAspectRatio="xMidYMin slice"/>'
            f'{status}</g>')


def window(x, y, w, shot):
    h = w * 1500 / 2400
    return f'<g filter="url(#shadow)"><image x="{x}" y="{y}" width="{w}" height="{h:.1f}" href="{shot}"/></g>'


def hero(theme):
    """The desktop app's Today with the phone's Today in front: 2400×1350."""
    t = THEMES[theme]
    W, H = 2400, 1350
    body = [defs(t, W, H),
            window(110, 110, 1820, f"{SHOTS}/today-{theme}.png"),
            phone(1790, 250, 1020, f"{SHOTS}/phone-calendar-{theme}.png", theme, "h")]
    return svg(W, H, "".join(body))


ICONS = json.load(open(os.path.join(BRAND, "icons.json")))


def ico(name, x, y, size, color, width=2):
    k = size / 24
    return (f'<g transform="translate({x:.1f},{y:.1f}) scale({k:.4f})" fill="none" stroke="{color}" '
            f'stroke-width="{width}" stroke-linecap="round" stroke-linejoin="round">{ICONS[name]}</g>')


def icon_tile(name, x, y, size, t):
    return (f'<rect x="{x}" y="{y}" width="{size}" height="{size}" rx="{size * 0.26:.1f}" fill="{t["soft"]}"/>'
            + ico(name, x + size * 0.22, y + size * 0.22, size * 0.56, t["accent"]))


def card(x, y, w, h, t, rx=28):
    return (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{rx}" fill="{t["card"]}" stroke="{t["card_line"]}" '
            f'stroke-width="2" filter="url(#soft)"/>')


def label(x, y, s, size, fill, weight=400, anchor="start"):
    return text(x, y, s, size, fill, weight, anchor)


def pill(cx, cy, s, size, t, solid=False):
    w = len(s) * size * 0.56 + size * 1.4
    h = size * 1.9
    bg, fg = (t["accent"], t["card"]) if solid else (t["card"], t["accent"])
    return (f'<rect x="{cx - w / 2:.1f}" y="{cy - h / 2:.1f}" width="{w:.1f}" height="{h:.1f}" rx="{h / 2:.1f}" '
            f'fill="{bg}" stroke="{t["accent"]}" stroke-width="2"/>'
            + text(cx, cy + size * 0.36, s, size, fg, 700, "middle"))


def link(x1, y1, x2, y2, t, both=True, dash=False):
    d = ' stroke-dasharray="10 12"' if dash else ""
    m = ' marker-start="url(#arrowS)"' if both else ""
    return (f'<path d="M{x1},{y1} L{x2},{y2}" stroke="{t["accent"]}" stroke-width="4" stroke-linecap="round" '
            f'fill="none"{d}{m} marker-end="url(#arrowE)"/>')


def diagram_defs(t, w, h):
    return defs(t, w, h).replace("</defs>", f"""
  <filter id="soft" x="-10%" y="-10%" width="120%" height="140%">
    <feGaussianBlur in="SourceAlpha" stdDeviation="10"/><feOffset dy="6"/>
    <feComponentTransfer><feFuncA type="linear" slope="0.10"/></feComponentTransfer>
    <feMerge><feMergeNode/><feMergeNode in="SourceGraphic"/></feMerge>
  </filter>
  <marker id="arrowE" viewBox="0 0 10 10" refX="7" refY="5" markerWidth="4" markerHeight="4" orient="auto">
    <path d="M1,1 L8,5 L1,9" fill="none" stroke="{t['accent']}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
  </marker>
  <marker id="arrowS" viewBox="0 0 10 10" refX="3" refY="5" markerWidth="4" markerHeight="4" orient="auto">
    <path d="M9,1 L2,5 L9,9" fill="none" stroke="{t['accent']}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
  </marker>
</defs>""", 1)


def entry(x, y, w, h, icon, title, sub, t):
    return (card(x, y, w, h, t) + icon_tile(icon, x + 34, y + (h - 104) / 2, 104, t)
            + label(x + 166, y + h / 2 - 6, title, 44, t["fg"], 700)
            + label(x + 166, y + h / 2 + 40, sub, 31, t["muted"]))


def ecosystem(theme):
    """Who talks to whom: devices, lifed, other apps and the web; 2400×1200."""
    t = THEMES[theme]
    W, H = 2400, 1200
    b = [diagram_defs(t, W, H)]
    cap = lambda x, y, s, a="start": label(x, y, s, 28, t["muted"], 700, a)
    # Your devices
    b.append(cap(100, 128, "YOUR DEVICES"))
    for i, (ic, ti, su) in enumerate((("monitor", "Desktop app", "Linux · Windows"),
                                      ("smartphone", "Android app", "Phone · tablet"),
                                      ("square-terminal", "CLI: life", "Everything in $EDITOR"))):
        b.append(entry(100, 160 + i * 220, 640, 190, ic, ti, su, t))
    b.append(ico("cloud-off", 100, 836, 34, t["muted"]))
    b.append(label(148, 864, "Each keeps a full SQLite copy and works offline", 30, t["muted"]))
    # The server
    b.append(cap(1210, 128, "YOUR SERVER", "middle"))
    b.append(card(1000, 160, 420, 630, t))
    b.append(icon_tile("server", 1150, 196, 120, t))
    b.append(label(1210, 380, "lifed", 56, t["fg"], 700, "middle"))
    b.append(label(1210, 424, "one Go binary", 30, t["muted"], 400, "middle"))
    for i, (ic, s) in enumerate((("refresh-cw", "Sync API"), ("calendar-days", "CalDAV · CardDAV"),
                                 ("rss", "Feed reader"), ("archive", "Backups"), ("database", "SQLite"))):
        y = 476 + i * 60
        b.append(ico(ic, 1046, y, 34, t["accent"]))
        b.append(label(1098, y + 28, s, 32, t["fg"]))
    # Other apps and the web
    b.append(cap(1680, 128, "OTHER APPS AND THE WEB"))
    b.append(entry(1680, 250, 620, 190, "calendar-days", "DAVx⁵, Thunderbird", "Any CalDAV or CardDAV app", t))
    b.append(entry(1680, 520, 620, 190, "rss", "Web feeds", "RSS · Atom · JSON · YouTube", t))
    # Links
    for y in (255, 475, 695):
        b.append(link(752, y, 988, y, t))
    b.append(pill(870, 475, "Sync API", 24, t))
    b.append(link(1432, 345, 1668, 345, t))
    b.append(pill(1550, 345, "CalDAV · CardDAV", 22, t))
    b.append(link(1668, 615, 1432, 615, t, both=False))
    b.append(pill(1550, 615, "fetched", 22, t))
    # On each device
    b.append(cap(100, 952, "ON EACH DEVICE, NO SERVER NEEDED"))
    for i, (ic, ti, su) in enumerate((("puzzle", "Browser extension", "Bookmarks both ways"),
                                      ("bot", "AI assistants", "MCP tools, offline"),
                                      ("hard-drive", "Network shares", "SMB · WebDAV · SFTP"),
                                      ("globe", "Your website", "Hugo, from your items"),
                                      ("git-branch", "Markdown export", "Optionally into git"))):
        x = 100 + i * 445
        b.append(card(x, 984, 420, 150, t, 24))
        b.append(icon_tile(ic, x + 24, 1019, 80, t))
        b.append(label(x + 124, 1052, ti, 30, t["fg"], 700))
        b.append(label(x + 124, 1092, su, 25, t["muted"]))
    return svg(W, H, "".join(b))


def checkbox(x, y, on, t, size=30):
    b = (f'<rect x="{x}" y="{y}" width="{size}" height="{size}" rx="7" fill="{t["accent"] if on else "none"}" '
         f'stroke="{t["accent"] if on else t["muted"]}" stroke-width="2.5"/>')
    if on:
        b += ico("check", x + size * 0.12, y + size * 0.12, size * 0.76, t["card"], 3)
    return b


def note(x, y, w, title, lines, t, changed=(), tint=False):
    """A small checklist note card: lines are (text, checked)."""
    h = 96 + len(lines) * 58
    b = [card(x, y, w, h, t, 22)]
    if tint:
        b.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="22" fill="{t["soft"]}" stroke="{t["accent"]}" stroke-width="3"/>')
    b.append(label(x + 30, y + 58, title, 30, t["muted"], 700))
    for i, (s, on) in enumerate(lines):
        ly = y + 86 + i * 58
        if i in changed:
            b.append(f'<rect x="{x + 14}" y="{ly - 6}" width="{w - 28}" height="48" rx="10" fill="{t["accent"]}" fill-opacity="0.14"/>')
        b.append(checkbox(x + 30, ly + 3, on, t))
        b.append(label(x + 78, ly + 29, s, 29, t["fg"]))
    return "".join(b)


def row(x, y, icon, s, t, sub=None):
    b = ico(icon, x, y - 27, 32, t["accent"]) + label(x + 46, y, s, 29, t["fg"])
    if sub:
        b += label(x + 46 + len(s) * 14.2 + 12, y, sub, 26, t["muted"])
    return b


def syncflow(theme):
    """How a change travels and merges, and the open formats; 2400×1300."""
    t = THEMES[theme]
    W, H = 2400, 1240
    b = [diagram_defs(t, W, H)]
    cap = lambda x, y, s, a="start": label(x, y, s, 28, t["muted"], 700, a)
    head = lambda x, y, icon, title, sub: (icon_tile(icon, x + 32, y + 30, 92, t)
                                          + label(x + 146, y + 76, title, 40, t["fg"], 700)
                                          + label(x + 146, y + 114, sub, 27, t["muted"]))
    # 1. The phone, offline
    b.append(cap(100, 118, "1 · EDIT ANYWHERE"))
    b.append(card(100, 150, 600, 420, t))
    b.append(head(100, 150, "smartphone", "Phone", "offline, on the train"))
    b.append(row(140, 330, "pencil", "Lisbon trip", t, "checklist"))
    b.append(row(140, 392, "check", "Book the Sintra train", t, "task"))
    b.append(f'<line x1="130" y1="432" x2="670" y2="432" stroke="{t["card_line"]}" stroke-width="2"/>')
    b.append(ico("database", 140, 468, 30, t["muted"]))
    b.append(label(184, 494, "Saved in its own SQLite; 2 changes", 27, t["muted"]))
    b.append(label(184, 530, "wait in the outbox", 27, t["muted"]))
    # 2. The server
    b.append(cap(1200, 118, "2 · ONE CHANGE LOG", "middle"))
    b.append(card(900, 150, 600, 420, t))
    b.append(head(900, 150, "server", "lifed", "orders every change"))
    for i, (rev, who, what) in enumerate((("1041", "Laptop", "Lisbon trip"), ("1042", "Phone", "Lisbon trip"),
                                          ("1043", "Phone", "Book the Sintra train"))):
        y = 300 + i * 70
        hi = i > 0
        b.append(f'<rect x="930" y="{y}" width="540" height="56" rx="12" fill="{t["soft"] if hi else "none"}" '
                 f'stroke="{t["card_line"]}" stroke-width="2"/>')
        b.append(label(952, y + 38, rev, 27, t["accent"], 700))
        b.append(label(1036, y + 38, who, 27, t["fg"], 700))
        b.append(label(1136, y + 38, what, 27, t["muted"]))
    b.append(label(930, 540, "A push applies only on the revision it saw", 26, t["muted"]))
    # 3. The laptop
    b.append(cap(1700, 118, "3 · EVERY DEVICE CATCHES UP"))
    b.append(card(1700, 150, 600, 420, t))
    b.append(head(1700, 150, "monitor", "Laptop", "pulls 1042 and 1043"))
    b.append(row(1740, 330, "arrow-down-to-line", "2 changes pulled", t))
    b.append(row(1740, 392, "git-merge", "Lisbon trip: both edits", t))
    b.append(f'<line x1="1730" y1="432" x2="2270" y2="432" stroke="{t["card_line"]}" stroke-width="2"/>')
    b.append(ico("shield-check", 1740, 468, 30, t["muted"]))
    b.append(label(1784, 494, "The phone merged 1041 before", 27, t["muted"]))
    b.append(label(1784, 530, "its push: field by field, line by line", 27, t["muted"]))
    # arrows
    b.append(link(712, 360, 888, 360, t, both=False))
    b.append(pill(800, 360, "push", 24, t))
    b.append(link(1512, 360, 1688, 360, t, both=False))
    b.append(pill(1600, 360, "pull", 24, t))
    # The merge, by example
    b.append(cap(100, 688, "THE SAME CHECKLIST, EDITED ON BOTH"))
    lines = ["Book the flights", "Train tickets to Sintra", "Pack the rain jacket"]
    b.append(note(100, 720, 600, "On the phone", [(lines[0], True), (lines[1], True), (lines[2], False)], t, changed=(1,)))
    b.append(label(800, 870, "+", 80, t["accent"], 700, "middle"))
    b.append(note(900, 720, 600, "On the laptop", [(lines[0], True), (lines[1], False), (lines[2], True)], t, changed=(2,)))
    b.append(link(1520, 850, 1688, 850, t, both=False))
    b.append(note(1700, 720, 600, "After sync, on both", [(l, True) for l in lines], t, changed=(1, 2), tint=True))
    b.append(label(100, 1050, "Both edits are kept. When two devices change the same line, one version stays and the other", 28, t["muted"]))
    b.append(label(100, 1090, "becomes a conflict copy you can compare: never a silent loss.", 28, t["muted"]))
    # Open formats
    b.append(cap(100, 1180, "OPEN FORMATS"))
    x = 360
    for s in ("Markdown", "iCalendar", "vCard", "CalDAV", "CardDAV", "SQLite", "OPML", "RSS · Atom", "Bookmarks HTML"):
        w = len(s) * 24 * 0.56 + 24 * 1.4
        b.append(pill(x + w / 2, 1170, s, 24, t))
        x += w + 18
    return svg(W, H, "".join(b))


def poster(theme):
    """The README's banner and the social preview: name and promise on the
    left, the desktop app and the phone on the right; 2560×1280 (2:1)."""
    t = THEMES[theme]
    W, H = 2560, 1280
    b = [defs(t, W, H),
         window(1180, 140, 1760, f"{SHOTS}/today-{theme}.png"),
         phone(1930, 250, 900, f"{SHOTS}/phone-calendar-{theme}.png", theme, "p"),
         tile(GREEN, "#ffffff", 150, 250, 150),
         label(146, 520, "Life Suite", 124, t["fg"], 700)]
    for i, s in enumerate(("Notes, tasks, calendar, journal,", "contacts, bookmarks and feeds.",
                           "Offline first, on your own server.")):
        b.append(label(152, 610 + i * 62, s, 46, t["muted"]))
    x = 152
    for s in ("Self-hosted", "Offline-first", "Open standards"):
        w = len(s) * 30 * 0.56 + 30 * 1.4
        b.append(pill(x + w / 2, 880, s, 30, t))
        x += w + 20
    b.append(label(152, 1000, "Linux · Windows · Android · CLI", 34, t["muted"], 700))
    return svg(W, H, "".join(b))


def render_png(body, out, w, h, colors=True):
    tmp = out + ".svg"
    write(tmp, body)
    try:
        subprocess.run(["inkscape", tmp, "-w", str(w), "-h", str(h), "-o", out + ".tmp.png"],
                       check=True, stderr=subprocess.DEVNULL)
        args = ["magick", out + ".tmp.png"] + (["-colors", "256"] if colors else []) + [out]
        subprocess.run(args, check=True)
    finally:
        for f in (tmp, out + ".tmp.png"):
            if os.path.exists(f):
                os.unlink(f)


def main():
    for theme in THEMES:
        render_png(hero(theme), f"{BRAND}/hero-{theme}.png", 2400, 1350)
        render_png(ecosystem(theme), f"{BRAND}/ecosystem-{theme}.png", 2400, 1200)
        render_png(syncflow(theme), f"{BRAND}/sync-{theme}.png", 2400, 1240)
        render_png(poster(theme), f"{BRAND}/banner-{theme}.png", 2560, 1280)
    render_png(poster("light"), f"{BRAND}/social-preview.png", 1280, 640)


if __name__ == "__main__":
    main()
