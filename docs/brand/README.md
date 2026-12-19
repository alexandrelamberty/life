# Life Suite's identity

The mark is an **L with a dot**, "L.", on a tile of the app's accent green
([decision 0125](../decisions/0125-visual-identity.md)).

| File | Use |
| --- | --- |
| `mark.svg` | The mark alone, in `currentColor` |
| `icon.svg` | The app icon: white mark on green |
| `icon-small.svg` | The same with a bigger mark, for 32 px and below (tray, favicon) |
| `icon-light.svg`, `icon-dark.svg`, `icon-mint.svg` | Variants: on off-white, on dark grey, on mint |
| `banner-light.png`, `banner-dark.png` | The README's banner (2560×640), by GitHub theme |
| `social-preview.png` | The repository's social preview (1280×640), set by hand in GitHub's Settings → General |

## Colours

| Name | Hex | Where |
| --- | --- | --- |
| Green | `#2e6b53` | The tile; `--accent` of the light theme |
| Mint | `#5db38c` | `--accent` of the dark theme |
| Off-white | `#f3f2ee` | Light backgrounds (`--bg-alt`) |
| Dark | `#1d1e20` | Dark backgrounds (`--bg` of the dark theme) |
| Ink | `#1f1f1c` | Text on light |

Text in the banners is Liberation Sans Bold and Regular, outlined to paths.
The section icons are [Lucide](https://lucide.dev) icons (ISC), the ones the
app's menu shows.

## Rebuilding

`build.py` draws everything from the mark's path. It needs Inkscape 1.x and
the Liberation Sans font. From the repository root:

```sh
python3 docs/brand/build.py
cd app/wails/build && wails3 generate icons -input appicon.png \
  -macfilename darwin/icons.icns -windowsfilename windows/icon.ico
```

It writes:

- `app/wails/build/appicon.png` (1024 px) and `appicon.svg`: window, Linux
  packages and AppImage, and the source of `windows/icon.ico` and
  `darwin/icons.icns`
- `app/wails/build/trayicon.png` (64 px): the tray, embedded by `shell_desktop.go`
- `app/wails/build/android/app/src/main/res/`: `mipmap-*/ic_launcher*.png`,
  `mipmap-anydpi-v26/ic_launcher*.xml`, `drawable/ic_launcher_foreground.xml`,
  `values/ic_launcher_background.xml`
- `extension/src/icons/{16,32,48,128}.png`
- `app/wails/frontend/public/favicon.svg`
- the SVGs and PNGs of this folder
