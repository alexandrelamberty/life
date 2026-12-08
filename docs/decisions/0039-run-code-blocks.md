# 0039 — Running code blocks in the desktop app

2026-12-08 · UI work on the desktop app, after decisions 0037 and 0038 · Spec sections 12, 13

## Context

Notes hold shell commands and small scripts. To try one you copied it into a
terminal. The desktop app can run a program itself; the question was how to
let it without making every note a way to run code by accident.

## Decision

A fenced code block whose info string is `<language> run` gets a bar with a
Run button in the desktop app; its output shows under the block:

````markdown
```bash run
ls -la ~/notes | head
```
````

- **Off by default.** Running code is turned on per device in `config.toml`,
  never through a synced item or a setting another device could change:

  ```toml
  [app.run]
  enabled  = true
  timeout  = "60s"                       # default; at most 24h
  [app.run.languages]                    # adds to or replaces the defaults
  node = ["node", "-e"]
  sh   = []                              # an empty list turns a language off
  ```

  The defaults are `bash` (`bash -c`), `sh` (`sh -c`) and `python`
  (`python3 -c`). The code is passed as the last argument; the language is
  `[a-z0-9_+-]`, 1 to 32 characters. The app reads the file when it starts
  (since decision 0040, Settings → Configuration changes these keys and
  applies them at once).
- **Only the marked blocks.** A plain ` ```bash ` block has no bar. The
  marker is the second word of the info string, so other renderers still
  highlight the block as its language.
- **The saved body runs, not the page.** The Run button sends the item's ID
  and the block's number; the Go side reads the saved item again and takes
  the block from it (`render.RunBlocks`). A page, an edited preview or a
  script in the WebView cannot choose what runs. In the editor's preview the
  bar shows with Run disabled ("Save the item to run this block"); the item
  view runs the saved text.
- **How it runs.** In the home directory, with no input (the null device),
  in a process group of its own. It stops when it exits, when Stop is
  pressed, after the timeout, or after 1 MB of output; whatever it left
  running is killed with the group (on Windows, only the process). Closing
  the app stops every run.
- **Output is not saved.** stdout and stderr stream into the panel (stderr
  in red) with the exit code and the time it took; Copy and Clear act on
  it. Leaving the item drops it.
- **Desktop only.** `Platform.RunCode` is false on Android, which has no
  shells to run; the block shows as plain code there, in the CLI and in
  exports.

## Consequences

- A note synced from elsewhere can contain a `run` block, but nothing runs
  until it is clicked, on a device where running is turned on.
- The process has the user's rights: it is a convenience, not a sandbox.
- More languages need no code change, only a line in `config.toml`.
