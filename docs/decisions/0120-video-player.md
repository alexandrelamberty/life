# 0120 — Feed videos and podcasts play in a local player

2026-12-19 · v0.10.0 (bookmarks and feeds) · Spec sections 11, 12 · Builds on 0116, 0118

## Context

YouTube feeds are one of the feed kinds (0116), and podcasts come with an
audio attachment. Until now the Feeds screen opened both in the browser:
the YouTube page, or the file in a browser tab. A player on the computer
such as mpv plays them better: it reads YouTube through yt-dlp, has no ads,
and lets you pick the quality, the speed and your own key bindings and
scripts.

## Decision

- **`[player]` in `config.toml`**, read by the CLI and the desktop app. The
  file is not synced, so each computer chooses its own player:
  - `enabled` (default `true`)
  - `command` (default `["mpv"]`): the program and its arguments; the
    address goes last
  - `quality`: `best` (or empty), `2160`, `1440`, `1080`, `720`, `480`,
    `360` or `audio`
  - `ytdl_format`: a yt-dlp format of your own, which wins over `quality`
  - `ytdl_path`: yt-dlp, when it is not on PATH
  - `config_dir`: an mpv configuration folder of your own

  The last four become mpv options only when the program is mpv
  (`--ytdl-format`, `--script-opts=ytdl_hook-ytdl_path=`, `--config-dir`).
  mpv also always gets `--force-window=immediate`, so a window shows while
  yt-dlp works and audio has a window to close. These options come before
  the command's own arguments, so an argument in `command` wins (mpv reads
  options in order). Another player gets only its command. Paths are
  absolute or start with `~/`. `config.Player.Args` builds the command line
  and is pure.
- **What plays** (`player.EntryURL`): an entry's attachment when its type
  is `video/*` or `audio/*`, or when it has no type and a media extension;
  else the entry's link when it is a YouTube video (`/watch?v=`,
  `/shorts/`, `/live/`, `/embed/`, `youtu.be`). Only http and https
  addresses play. An entry's address comes from someone else's feed, so it
  can never reach the player as an option or as a local file.
- **The player starts detached** (its own session on Unix), with no input
  and its output dropped. Closing the app or the terminal leaves it
  playing, and the command returns at once. Playing marks the entry read.
- **The desktop app.** `Platform.Player` is on for the desktop and off for
  Android.
  - `FeedsView.player` says whether entries play here: the setting is on
    and its program is found. `EntryRow.play` is the address to play.
  - When the player is on, a video's picture plays it (the user's choice),
    and so do a Play button in the reader's bar, Play next to a played
    attachment, *Play in mpv* in the entry's menu, and the `P` key.
  - Open in the browser stays everywhere. Without the player, everything
    opens in the browser as before.
  - Settings → Configuration → Video player edits the keys.
- **The CLI.** `life feed play <entry> [--keep-unread] [--print]`:
  - `--print` prints the command line and starts nothing.
  - An entry that does not play, or a player that is off, exits with
    code 5; a player that is not installed exits with code 1.

## Consequences

- The player runs with the user's rights on addresses from feeds. The
  scheme check keeps those addresses to the web. What yt-dlp and mpv do with
  a page is theirs, as it is when they are run by hand.
- A phone has no local player. Android keeps opening videos in YouTube or
  the browser.
- *Later*: a queue or playlist of several entries, resuming where a video
  stopped, and other sites yt-dlp can read (Vimeo, PeerTube) as videos.
