# 0090 — Spike: notifications and spell checking in the apps

2026-12-16 · v0.8.0 (desktop and writing), phase A · Spec section 12

## Context

v0.8.0 adds notifications (event alarms, tasks and memos due, sync
problems), spell checking with open-source dictionaries, a Vim key mode with
word completions, Linux applications in the palette, and a localisation
framework (user's choices, 2026-12-16). Before building: can the desktop app
post notifications with actions? Can a JavaScript spell checker read
LibreOffice/Hunspell dictionaries fast enough in WebKitGTK?

## What was tried

The tests used throwaway programs built with the app's Wails v3.0.0 and run
on Xvfb, in their own D-Bus session, with dunst as the notification server.
The dictionaries were the `dictionary-en` and `dictionary-fr` packages: the
Hunspell files of SCOWL and of LibreOffice's French dictionary.

## Results

- **Desktop notifications: Wails' notifications service works.**
  - The test notification had *Open*, *Snooze 10 min* and *Done* actions.
    Dunst showed it with its actions.
  - An `ActionInvoked` signal came back to the app as a response that
    carried the notification's own ID, the action and its data.
  - The service has two drawbacks:
    - it saves its action categories in
      `~/.config/<app name>/notification-categories.json`;
    - its startup fails when there is no D-Bus session bus.
  - An Android build compiles the Linux file too, so the app registers the
    service on the desktop only.
  - On Windows, the service registers a toast activator in the user's
    registry. That path was not run here.
- **nspell does not scale beyond English.**
  - It builds every word form in memory.
  - English: 0.4 s and 25 MB (Node), 1 µs per checked word.
  - French: 12.5 s and 367 MB. That is unusable on a phone.
- **Hunspell compiled to WebAssembly does.** The package is `hunspell-wasm`
  0.3.0: Hunspell 1.7, an 800 KB `.wasm` file and no dependencies. Its
  licence is MPL 1.1 / LGPL 2 / GPL 2; the app takes it under MPL 1.1 and
  says so in About. It reads LibreOffice's `.aff`/`.dic` files as they are.

  | WebKitGTK 2.54 | Load | Check | Suggest |
  | --- | --- | --- | --- |
  | English (SCOWL) | 0.65 s (with the WebAssembly compile) | 40 µs per word | 0.36 s |
  | French (LibreOffice) | 0.35 s | 34 µs per word | 0.31 s |

  In Node, French took 2 s and about 110 MB, and its suggestions were right
  (*documantation* → *documentation*). Checking the visible part of a note,
  about 500 words, takes about 20 ms. That runs in a Web Worker, so typing
  never waits on it.
- **Completions** cannot list words through Hunspell. They come from the
  dictionary's stems: the `.dic` lines before `/`, 49 000 in English,
  matched by prefix. The text's own words are added.

## Decision

- Go ahead with phases B–I as planned, with two changes.
- **The spell checker is Hunspell (WebAssembly), not nspell**, run in a Web
  Worker. English is bundled. More dictionaries are added as Hunspell files
  (phase E).
- **Desktop notifications use Wails' notifications service**, registered on
  Linux and Windows only. Android posts its own notifications from Java
  (phase D).
- The Vim mode (`@replit/codemirror-vim` 6.4, MIT, a CodeMirror 6
  extension) and the Android exact alarms are standard parts. They are
  checked in their phases, F and D, on the devices.
