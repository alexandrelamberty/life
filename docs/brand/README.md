# Life Suite's identity

How Life Suite looks wherever it is presented: the apps' icons, the README,
the website and the repository's social preview
([decision 0125](../decisions/0125-visual-identity.md)). Everything here is
drawn by two scripts from one mark and the screenshots, so it can be drawn
again whenever the app changes.

## The mark

An **L with a dot**, "L.", in white on a tile of the app's accent green.

| File | Use |
| --- | --- |
| `mark.svg` | The mark alone, in `currentColor` |
| `icon.svg` | The app icon: white mark on green |
| `icon-small.svg` | The same with a bigger mark, for 32 px and below (tray, favicon) |
| `icon-light.svg`, `icon-dark.svg`, `icon-mint.svg` | Variants: on off-white, on dark grey, on mint |

## The pictures

Each comes in `-light` and `-dark`, for the reader's theme.

| File | Size | Use |
| --- | --- | --- |
| `banner-*.png` | 2560×1280 | The README's top: name, promise, the desktop app with the phone in front |
| `hero-*.png` | 2400×1350 | The desktop app with the phone, without text: the website's hero |
| `ecosystem-*.png` | 2400×1200 | Who talks to whom: devices, `lifed`, DAV apps, feeds, what runs on each device |
| `sync-*.png` | 2400×1240 | How a change travels (outbox, change log, pull) and merges, and the open formats |
| `social-preview.png` | 1280×640 | The repository's social preview (the light banner), set by hand in GitHub's Settings → General |

The screenshots they use are in [`docs/screenshots`](../screenshots): the
desktop app at 1600×1000 (Today at 2400×1500) and the phone layout at
412×915, all at 2× or 3×, light and dark.

## Colours

| Name | Hex | Where |
| --- | --- | --- |
| Green | `#2e6b53` | The tile; `--accent` of the light theme; lines and labels on light |
| Mint | `#5db38c` | `--accent` of the dark theme; lines and labels on dark |
| Soft green | `#e6efe9` / `#1f3229` | Icon tiles, highlighted rows (light / dark) |
| Off-white | `#f3f2ee` | Light backgrounds (`--bg-alt`) |
| Dark | `#1d1e20` | Dark backgrounds (`--bg` of the dark theme) |
| Ink | `#1f1f1c` / `#e8e6e1` | Text (light / dark) |

## Style

- **Type:** Liberation Sans, bold for names and titles, regular for the rest;
  small capitals (bold, muted) for section labels. Screenshots show the app in
  Nimbus Sans, code in DejaVu Sans Mono.
- **Shapes:** cards with 22–28 px corners on a 2400 px canvas, a soft shadow,
  a 2 px border; icon tiles with corners at 26 % of their side.
- **Icons:** [Lucide](https://lucide.dev) (ISC), the set the app uses, with a
  2 px stroke in the accent colour; `icons.json` holds the ones the pictures
  use.
- **Lines:** 4 px, round ends, open arrowheads; a label sits on its line in a
  pill.
- **Backgrounds:** a diagonal gradient from off-white to soft green (or dark to
  dark green), a dot grid and a glow behind the subject.
- **Devices:** a generic phone (dark body, punch-hole camera, a status bar at
  10:24), never a real brand's frame; the desktop app as a rounded window
  without decorations.
- **Data:** only the invented data of `scripts/screenshots/seed.sh`; no real
  names, no third-party artwork (comics, photos) in a picture.
- **Words:** what the app does today, in plain words; nothing planned.

## Rebuilding

From the repository root:

```sh
python3 docs/brand/build.py        # the mark, the app icons, Android's, the extension's, the favicon
cd app/wails/build && wails3 generate icons -input appicon.png \
  -macfilename darwin/icons.icns -windowsfilename windows/icon.ico && cd -
scripts/screenshots/run.sh         # new screenshots, then compose.py
python3 docs/brand/compose.py      # only the banner, hero, diagrams and social preview
```

`build.py` and `compose.py` need Inkscape 1.x, ImageMagick 7 and the Liberation
Sans font; `run.sh` lists what it needs at its top.

`build.py` writes:

- `app/wails/build/appicon.png` (1024 px) and `appicon.svg`: window, Linux
  packages and AppImage, and the source of `windows/icon.ico` and
  `darwin/icons.icns`
- `app/wails/build/trayicon.png` (64 px): the tray, embedded by `shell_desktop.go`
- `app/wails/build/android/app/src/main/res/`: `mipmap-*/ic_launcher*.png`,
  `mipmap-anydpi-v26/ic_launcher*.xml`, `drawable/ic_launcher_foreground.xml`,
  `values/ic_launcher_background.xml`
- `extension/src/icons/{16,32,48,128}.png`
- `app/wails/frontend/public/favicon.svg`
- the SVGs of the mark in this folder
