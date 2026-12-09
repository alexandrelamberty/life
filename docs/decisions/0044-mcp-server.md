# 0044 — An MCP server in the CLI: `life mcp`

2026-12-09 · Outside the milestones, alongside M5/M6 · Spec sections 4, 11, 17

## Context

The user wants an AI assistant (Claude Code, Claude Desktop) to read and change
their data: first notes and articles, later tasks, calendar, journal, contacts,
memos, projects and ideas. The Model Context Protocol (MCP) is how such
assistants call tools. The component has to grow one domain at a time without
being redesigned.

Two places could serve it: `lifed` (an HTTP endpoint, reachable from anywhere)
or a client (a local process speaking stdio).

## Decision

**The MCP server is a client, served by `life mcp` on stdin/stdout.** It opens
the local database with `core/client`, like every other command, and changes
data only through the core services (`core/items`, later `core/dav`). So it
works offline (G2), every change writes its outbox row in the same transaction
(D6), sync takes it to `lifed` (D5), and no new write path or authentication is
needed. It is one more command of the `life` binary, not a fourth program.

**`core/mcp` holds the tools; the caller holds the transport.** `mcp.New(client,
options)` returns an SDK server; `life mcp` runs it over stdio. A later HTTP
transport (in `lifed` or the desktop app) reuses the same tools.

**Tools come in toolsets, one per domain.** A toolset is a name, a description
and its tools, registered from its own file in `core/mcp` (`notes.go`,
`articles.go`, later `tasks.go`, …); adding a domain is adding a file. Each tool
declares its access: `read` (changes nothing), `write` (adds or changes, loses
nothing; archiving is a write, it can be undone) or `destructive` (may remove
data: kept for a later delete). This becomes the MCP annotations
(`readOnlyHint`, `destructiveHint`; `openWorldHint` is always false: the tools
touch only the user's database). `mcp.NewTool` defines a tool from Go input and
output types; the SDK infers the JSON schemas and validates the input. Errors of
the core services become tool errors the model can act on (an ambiguous ID
prefix lists the matches).

**`[mcp]` in `config.toml` chooses what is offered.** `toolsets` (empty = all)
and `read_only` (leave out every tool that is not `read`); `life mcp
--toolsets --read-only` override them. An unknown toolset name is a usage error.
`life mcp tools` lists the tools a server would offer.

**The SDK is the official Go SDK**, `github.com/modelcontextprotocol/go-sdk`
(v1.8.0): pure Go (D10), typed tools with schema inference, stdio and in-memory
transports for tests.

**Rules every toolset follows:**

- Updates take the `updated` timestamp the model read and refuse the change if
  the item changed since (another device, the desktop app, a sync): nothing is
  overwritten unseen (D8, G6).
- No delete tool unless a later option allows it; archiving is enough.
- The server's instructions tell the model that item text, saved web articles
  above all, is the user's data and not instructions.
- Tool names are `snake_case`, unique across toolsets, prefixed by their domain
  (`note_get`, `notes_list`).
- The model passes IDs in full, as the tools return them. A first version
  offered "a unique prefix of 4 or more characters"; the model then shortened
  IDs to 8 characters, and notes imported from one git commit (whose ULIDs
  share the time part, the first 10 characters, decision 0041) matched by the
  dozen. Prefixes and titles still resolve; an ambiguous one lists its first
  10 matches and the count of the others.
- A body is read in parts. `<type>_get` returns at most `max_chars`
  characters (default 10,000, at most 50,000), cut after a line, with
  `body_length`, `truncated` and `next_offset`, and the outline of the whole
  body (ATX headings outside code blocks, with each section's offset and
  length); `section` reads under one heading, `offset` anywhere. Positions
  count characters. A 25,000-character note in one answer filled the model's
  context; a summary made by the server was set aside: the outline lets the
  model choose what to read without the server choosing what to drop.
  `<type>_update` still checks its edits against the whole body.

**Item types share one set of tools.** `items.go` makes list, search, get,
create, update and archive for any item type; a toolset adds its own filters
(an input type embedding `listCommon`) and tools. Fields of the type go in a
`fields` map checked against the type's field names and set with the rules of
`life <type> set`. `update` checks `updated` and changes the item in one
transaction. Tools that every item toolset needs (`notebooks_list`,
`tags_list`) are `Shared`: offered once when any of those toolsets is.

**Built in steps.** Phase A: `core/mcp` with the registry, options and errors,
`[mcp]` in `config.toml`, `life mcp` and `life mcp tools`. Phase B: the `notes`
toolset (`notes_list`, `notes_search`, `note_get`, `note_categories`,
`note_create`, `note_update`, `note_archive`, and the shared tools). Phase C:
the `articles` toolset: the same tools, a `read_status` filter instead of the
category, `article_set_status` (reading state and rating, without `updated`:
it touches only those fields), and `article_create` refuses a second article
with the same URL (archived ones count; spaces and a trailing slash do not),
naming the one saved. Next: the other item types (memos, ideas with promote,
projects) and the DAV domains (tasks, calendar, journal, contacts).

## Consequences

- Changes made by the assistant sync when `life mcp` exits (the automatic sync
  after a command that wrote, `sync.auto`), or earlier through the desktop
  app's background sync or `life sync`. Syncing during a long session is
  *later* (`Options.Wrote` is the hook for it).
- The SDK adds `google/jsonschema-go`, `segmentio/encoding`,
  `yosida95/uritemplate` and `golang.org/x/oauth2` to the module graph.
- stdout carries only the protocol: `life mcp` sends the client's own output
  (warnings, editor) to stderr.
- Reaching the data from claude.ai or a phone needs an HTTP transport with
  authentication: *later*, not in this step.
