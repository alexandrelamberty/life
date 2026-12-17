# 0098 — The v0.9 redesign: design tokens and shared components

2026-12-16 · v0.9.0 (redesign), phase A · Spec section 12

## Context

The user drew a redesign of the desktop app: nine screens (Today, Notes,
Tasks, Calendar, Journal, Contacts, Files, Whiteboards, the category tree),
each in light and dark, with an annotated copy whose numbered notes list the
changes (`docs/mockups/*/*-annotated.png`). On 2026-12-16 they made it
v0.9.0, ahead of Bookmarks and feeds (now v0.10.0), and chose:

- commit only the annotated mockups;
- leave out the whiteboard minimap and the contact's map preview (*later*);
- store subtasks as child tasks (RELATED-TO), not as a checklist in the
  task's description (decision 0100).

The desktop at 1920×1080 is the target. The frontend is shared with
Android, so the phone's layout must keep working in every phase.

The app had one set of colour variables (`--bg`, `--bg-alt`, `--panel`,
`--accent`…) and each screen drew its own chips, tabs, counts and toggles.
The mockups need more surfaces, tints and a palette, and the same few
controls on every screen.

## Decision

- **Tokens in `src/app.css`, light and dark.** The values are taken from the
  mockups' pixels. The old variable names stay, retuned, because every
  screen uses them; the new ones are:
  - surfaces: `--sidebar` (the menu), `--pane` (lists and details beside the
    content), `--page` (a screen of cards, Today), `--panel` (cards, the
    reading area, inputs), `--control` (chips, segmented tracks, pills),
    `--table-head`;
  - text: `--fg`, `--fg-muted`, and `--fg-faint` for counts, hints and
    section labels;
  - lines: `--border`, `--border-strong`;
  - states with a soft tint each: `--accent`/`--accent-soft`,
    `--danger`/`--danger-soft`, `--warn`/`--warn-soft`, `--tag`/`--tag-bg`;
  - a palette of eight: `--c-green`, `--c-blue`, `--c-orange`,
    `--c-purple`, `--c-red`, `--c-teal`, `--c-pink`, `--c-yellow`;
  - shape and type: `--radius-sm` (5 px), `--radius` (8 px, was 6),
    `--radius-lg` (12 px, cards), `--shadow-sm`, `--text-xs` … `--text-xl`.
  - Links take the accent's green (`--link`), as in the mockups.
  - Buttons are white (`--panel`) with a border; primary buttons are the
    accent, in a heavier weight. Global classes: `.tag`, `.count`,
    `.section-label`, `.card`.
- **Colours of things in `src/lib/colors.ts`.** Each item type and DAV kind
  has a palette colour (`typeColor`: notes blue, memos purple, ideas orange,
  projects green…). A collection shows its own colour when it has a valid
  one (`#RRGGBB`; the alpha of `#RRGGBBAA` is dropped). A collection without
  one gets a palette colour from `collectionColors`. In creation order (the
  IDs are ULIDs), each takes its slug's colour, or the next free one when an
  older collection has it. So:
  - the first eight never share a colour;
  - adding a collection changes no other's colour;
  - every device shows the same colours, with nothing stored.
  - Hashing the slug alone was tried first: four of the user's notebooks got
    two colours.
- **Shared components in `src/components/ui/`:**
  - Chip (filter, tag, state; removable);
  - CountPill;
  - Tabs (underline or pill, with counts);
  - Segmented (Read/Edit, Board/List, P1–P5);
  - Toggle (a switch);
  - PropertyGrid and Property;
  - Section (a titled, foldable group with actions);
  - Popover;
  - TypeIcon (an item type's icon in its colour);
  - Banner;
  - EmptyState.

  They follow the WAI-ARIA patterns: tablist, radiogroup, switch, dialog.
  Arrows, Home and End move in tabs and segmented controls (`nextIndex`). The
  popover's placement is a pure function (`placePopover` in
  `src/lib/popover.ts`): the side asked for when it fits, else the other
  side, else the side with more room, always inside the window. Each
  component carries its own `html.mobile` rule where the phone needs bigger
  targets.
- **A gallery at `#/ui` in dev builds.** It shows every component and token
  in both themes, and is used to check them on Xvfb. It is gated on
  `import.meta.env.MODE !== 'production'`, not on `DEV`, because
  `vite build --mode development` (the Taskfile's `build:dev`) leaves `DEV`
  false. Release builds run `npm run build` (`--mode production`), which
  drops the page and its chunk, so its sample texts are not translated.

## Plan of v0.9.0

The phases are in the Life project's roadmap (v0.9.0 — Redesign):

| Phase | What |
| --- | --- |
| A | tokens and shared components (this decision) |
| B | sidebar: counts, notebook colours, saved filters (0099) |
| C | Today |
| D | notes and the other item screens |
| E | tasks, with subtasks (0100) |
| F | calendar, with time blocks (0103) |
| G | journal, with mood and tags (0101) |
| H | contacts, with starred and duplicates (0102) |
| I | files, with storage use (0104), file tags and "Linked to" (0105) |
| J | whiteboards |
| K | the category tree |
| L | docs and release |

What the mockups need beyond the frontend:

| Piece | Change |
| --- | --- |
| Sidebar counts | one count query in `core/store` (items by type and notebook), task and contact counts from `core/dav`; a service method |
| Saved filters | a name and an item filter, kept per device in the preferences; synced *later* |
| Notebook colours | none: `Collection.Color` and `CollectionService` already carry them; a picker and `collectionColors` |
| Note outline, links both ways, Today's header, journal week strip | none: the headings of the rendered note, `Outgoing` + `Backlinks` merged, existing task, agenda and journal calls |
| Shopping across lists, duplicates merged | none: a pure merge in `lib/shopping.ts` |
| Subtasks | child VTODOs (RELATED-TO;RELTYPE=PARENT) in `core/dav` and the task service |
| Journal mood and tags | `CATEGORIES` and an `X-LIFE-MOOD` line through `core/davdoc`; created and updated ranges on item lists for "This day" |
| Contacts | typed and preferred TEL/EMAIL, URL and CATEGORIES read by `core/davdoc`; starred as a category; a pure duplicate finder |
| Files | quota per protocol; pinned folders per device; tags and links of share files |
| Event popover | the first alarm's trigger |

## Consequences

- Every screen changes look at once, before its own phase: warmer greys,
  green links, white buttons, 8 px radii. The screens were checked on Xvfb
  (Today, Notes, Settings, the gallery in both themes); nothing moved.
- New screens use the variables and components; a colour written in a
  component is a review finding. Older hard-coded colours (`FileIcon`) are
  replaced in the phase that redraws their screen.
- `--warn` is now an amber brown (#9a5a1f light, #e09a5d dark), as the mockups'
  banners and notebook dots show, instead of the old yellow.
