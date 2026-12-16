<script lang="ts">
  // The palette (decision 0048): commands and search in one input, shared
  // by Ctrl+K in the main window (SearchPalette) and the command palette
  // window (QuickPalette). Matching commands come first, then the search
  // results (the query syntax of section 13); ">" first lists commands only.
  // Empty, it lists the commands, the recently used first. On Linux, with
  // app.palette_apps on, the desktop's applications come after the commands
  // (decision 0096).
  import { t, typeName } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import { AppsService, ItemService, SearchService, SettingsService, UI, message, type SearchResult } from '../lib/api'
  import { offered, type Command, type Ctx } from '../lib/commands'
  import { debounce } from '../lib/debounce'
  import { appEntries, appsShown, parseQuery, rank, target, used, type AppEntry } from '../lib/palette'
  import { onShown } from '../lib/quicklist'
  import { itemTypes, routeFor } from '../lib/route'
  import { Cancelled, app, draftHref, go, openDraft } from '../lib/state.svelte'

  let { quick = false, onclose }: { quick?: boolean; onclose: () => void } = $props()

  const recentKey = 'life.palette.recent'
  const readRecent = (): string[] => {
    try {
      const v = JSON.parse(localStorage.getItem(recentKey) ?? '[]')
      return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []
    } catch {
      return []
    }
  }

  let text = $state('')
  let results: SearchResult[] = $state([])
  let error = $state('')
  let selected = $state(0)
  let recent = $state(readRecent())
  let apps: AppEntry[] = $state([])
  let input: HTMLInputElement
  let list: HTMLElement

  const ctx: Ctx = {
    get quick() {
      return quick
    },
    get desktop() {
      return !app.mobile
    },
    get settings() {
      return app.settings
    },
    open: (route) => {
      if (quick) return UI.OpenMain(route)
      if (route) go(route)
    },
    draft: async (p) => {
      if (!quick) return openDraft(p)
      const d = await p
      if (d) await UI.OpenMain(draftHref(d))
    },
  }

  let parsed = $derived(parseQuery(text))
  type Row = { kind: 'command'; c: Command } | { kind: 'app'; a: AppEntry } | { kind: 'result'; r: SearchResult }
  // In mixed mode, commands need two letters: one letter matches nearly all.
  // Applications need two letters everywhere and rank with the commands.
  let shownCommands: Row[] = $derived.by(() => {
    const all = offered(ctx)
    if (!parsed.query) return rank(all, '', recent).map((c): Row => ({ kind: 'command', c }))
    if (!parsed.commandsOnly && parsed.query.length < 2) return []
    const pool: (Command | AppEntry)[] = parsed.query.length < 2 ? all : [...all, ...apps]
    let commands = 0
    let shownApps = 0
    const out: Row[] = []
    for (const x of rank(pool, parsed.query, recent)) {
      if ('app' in x) {
        if (shownApps++ < appsShown) out.push({ kind: 'app', a: x })
      } else if (parsed.commandsOnly || commands++ < 5) out.push({ kind: 'command', c: x })
    }
    return out
  })
  let rows: Row[] = $derived([
    ...shownCommands,
    ...(parsed.commandsOnly ? [] : results.map((r): Row => ({ kind: 'result', r }))),
  ])

  /** loadApps lists the desktop's applications when app.palette_apps is on (Linux). */
  async function loadApps() {
    const s = app.settings ?? (await SettingsService.Get().catch(() => null))
    if (!s?.platform?.apps || !s.config?.palette_apps) {
      apps = []
      return
    }
    try {
      apps = appEntries((await AppsService.List()) ?? [])
    } catch {
      apps = []
    }
  }

  onMount(() => {
    input?.focus()
    loadApps()
    return onShown(shown_)
  })

  // The palette window shown again (life:shown, quick_desktop.go): start afresh.
  function shown_() {
    text = ''
    results = []
    error = ''
    selected = 0
    recent = readRecent()
    input?.focus()
    loadApps()
  }

  const search = debounce(async (q: string) => {
    if (!q || parseQuery(q).commandsOnly) {
      results = []
      error = ''
      return
    }
    try {
      results = (await SearchService.Query(q, 30)) ?? []
      error = ''
    } catch (e) {
      error = message(e)
    }
  }, 150)

  function changed() {
    selected = 0
    search(text.trim())
  }

  async function runCommand(c: Command) {
    recent = used(recent, c.id)
    localStorage.setItem(recentKey, JSON.stringify(recent))
    // The main window's palette closes first (a command may open a dialog);
    // the palette window runs it first, since closing ends its page.
    if (!quick) onclose()
    try {
      await c.run(ctx)
    } catch (e) {
      if (!(e instanceof Cancelled)) app.notify(message(e), true)
      if (quick) error = message(e)
      return
    }
    if (quick) onclose()
  }

  /** openApp opens a desktop application, detached from Life (decision 0096). */
  async function openApp(a: AppEntry) {
    recent = used(recent, a.id)
    localStorage.setItem(recentKey, JSON.stringify(recent))
    try {
      await AppsService.Launch(a.app.id)
    } catch (e) {
      app.notify(message(e), true)
      error = message(e)
      return
    }
    onclose()
  }

  /** Where Ctrl+K in the main window opens an item; Shift the other way (decision 0062). */
  let prefer = $derived(app.settings?.prefs?.palette_open ?? 'here')

  /** openResult opens a search result where target says, given the keys held (Ctrl, Shift). */
  async function openResult(r: SearchResult, mods: { ctrl: boolean; shift: boolean }) {
    if (!quick) onclose()
    try {
      const lo = await ItemService.Locate(r.ref)
      const to = lo && routeFor(lo.kind, lo.id)
      if (!lo || !to) {
        app.notify(t('palette.cannot_open', { ref: r.ref }), true)
        return
      }
      const item = (itemTypes as readonly string[]).includes(lo.kind)
      const where = target({ quick, desktop: !app.mobile, item, prefer, ...mods })
      if (where === 'viewer') await UI.OpenViewer(lo.id)
      else if (where === 'main') await UI.OpenMain(to)
      else go(to)
    } catch (e) {
      app.notify(message(e), true)
      if (quick) error = message(e)
      return
    }
    if (quick) onclose()
  }

  function run(row: Row, e: KeyboardEvent | MouseEvent) {
    if (row.kind === 'command') runCommand(row.c)
    else if (row.kind === 'app') openApp(row.a)
    else openResult(row.r, { ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey })
  }

  function move(to: number) {
    selected = Math.max(0, Math.min(rows.length - 1, to))
    queueMicrotask(() => list?.querySelector('li.selected')?.scrollIntoView({ block: 'nearest' }))
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      if (quick && text) (text = ''), changed()
      else onclose()
    } else if (e.key === 'ArrowDown') move(selected + 1)
    else if (e.key === 'ArrowUp') move(selected - 1)
    else if (e.key === 'PageDown') move(selected + 8)
    else if (e.key === 'PageUp') move(selected - 8)
    else if (e.key === 'Enter' && rows[selected]) run(rows[selected], e)
    else return
    e.preventDefault()
  }
</script>

<div class="bar">
  <input
    bind:this={input}
    bind:value={text}
    oninput={changed}
    onkeydown={key}
    type="search"
    enterkeyhint="search"
    spellcheck="false"
    placeholder={app.mobile ? t('palette.placeholder.mobile') : t('palette.placeholder')}
    aria-label={t('palette.label')}
  />
  {#if app.mobile}<button class="link" onclick={onclose}>{t('common.cancel')}</button>{/if}
</div>
{#if error}
  <p class="error">{error}</p>
{:else if parsed.query && rows.length === 0}
  <p class="muted">{t('common.nothing_found')}</p>
{/if}
<ul class="list" bind:this={list}>
  {#each rows as row, i (row.kind === 'command' ? 'c:' + row.c.id : row.kind === 'app' ? row.a.id : 'r:' + row.r.ref)}
    <li class:selected={i === selected} class:first-result={i > 0 && rows[i - 1].kind !== row.kind}>
      <button class="entry" onclick={(e) => run(row, e)} onmouseenter={() => (selected = i)}>
        {#if row.kind === 'command'}
          <span class="chip group">{row.c.group}</span>
          <strong>{row.c.title}</strong>
        {:else if row.kind === 'app'}
          <span class="chip group">{t('commands.group.app')}</span>
          <span class="icon">
            <img
              src={'/appicon/' + encodeURIComponent(row.a.app.id)}
              alt=""
              onerror={(e) => ((e.currentTarget as HTMLElement).style.visibility = 'hidden')}
            />
          </span>
          <strong>{row.a.app.name}</strong>
          {#if row.a.app.generic_name && row.a.app.generic_name !== row.a.app.name}
            <span class="muted">{row.a.app.generic_name}</span>
          {/if}
        {:else}
          <span class="chip">{typeName(row.r.kind)}</span>
          <strong>{row.r.title || t('common.untitled')}</strong>
          {#if row.r.snippet}<div class="muted snippet">{row.r.snippet}</div>{/if}
        {/if}
      </button>
    </li>
  {/each}
</ul>
{#if !app.mobile}
  <footer class="muted">
    {t(quick ? 'palette.footer.quick' : prefer === 'viewer' ? 'palette.footer.viewer' : 'palette.footer.here', {
      esc: t(quick && text ? 'palette.esc.clears' : 'palette.esc.closes'),
    })}
  </footer>
{/if}

<style>
  .bar {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--border);
  }
  .bar button {
    padding: 0 1rem;
  }
  input {
    flex: 1;
    min-width: 0;
    border: none !important;
    border-radius: 0 !important;
    padding: 0.8rem 1rem !important;
    font-size: 1.05rem;
    outline: none !important;
  }
  ul {
    overflow-y: auto;
    flex: 1;
    min-height: 0;
  }
  li.selected > button {
    background: var(--bg-hover) !important;
  }
  li.first-result {
    border-top: 1px solid var(--border);
  }
  .group {
    color: var(--accent);
  }
  .icon {
    display: inline-block;
    width: 1.1rem;
    height: 1.1rem;
    margin-right: 0.3rem;
    vertical-align: -0.2rem;
  }
  .icon img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .snippet {
    font-size: 0.85em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  p {
    margin: 0.75rem 1rem;
  }
  footer {
    border-top: 1px solid var(--border);
    padding: 0.35rem 1rem;
    font-size: 0.8em;
  }
</style>
