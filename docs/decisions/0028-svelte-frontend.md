# 0028 — Svelte 5 for the app frontend

2026-12-06 · M5 · Spec sections 4, 12, 18

## Decision

The desktop (and later Android) frontend is **Svelte 5 with TypeScript**,
built by Vite. The Markdown editor is CodeMirror 6. Tests are Vitest for
plain TypeScript and `svelte-check` (warnings fail) for components.

It lives in `app/wails/frontend`, not in a top-level `web/` as the spec's
layout first said: Wails embeds `frontend/dist` with `go:embed`, which cannot
reach outside the module, and its build tasks expect the folder there.

How the code is laid out:

- `src/lib/api.ts` re-exports the generated bindings; screens never import
  `bindings/` directly.
- `src/lib/state.svelte.ts` holds the shared state: the route (a hash route,
  so the tray, the capture window and wikilinks can open any page), the sync
  status, the settings, and a `version` counter that moves on `data:changed`.
  Screens reload in an `$effect` that reads it.
- Pure logic (dates, calendar layout and paging, routes, `[[` detection,
  themes) is in `src/lib/*.ts`, each with a Vitest file. Components are thin.
- Markdown is rendered by Go (`core/render`) and shown with `{@html}`; the
  `Markdown` component handles clicks itself: wikilinks open through
  `ItemService.Locate`, footnotes scroll, other links go to the system browser.
  The webview never navigates away from the app.

## Why

- Svelte compiles to small, plain JavaScript with no virtual DOM; runes
  (`$state`, `$derived`, `$effect`) keep shared state in one plain class.
- Wails v3 ships a Svelte template, so the build tasks need no changes.
- Vue would have served too; Svelte needs less code for the same screens, and
  one person maintains this.

## Consequences

- Node.js and npm are needed to build the app (not the CLI or the server).
- The bindings are generated with `-i` (TypeScript interfaces) by the Wails
  build task; slices can be `null` in them, and the frontend handles that.
