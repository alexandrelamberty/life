<script lang="ts">
  // Manage feeds (decision 0118): every feed in one table, with Import and
  // Export OPML (the desktop) and Add feed. Cards sum up their health from
  // the server's last reads (failing), the entries on this device (silent)
  // and the unread backlog, each with a fix. The table sorts by any column:
  // feed and address, folder, unread, posts a week (a line over 8 weeks),
  // last fetch. A row opens in place on its settings: fetch interval, open
  // in Reader or Original, rules that mark posts read as they arrive, and
  // Rename, Move, Mute, Unsubscribe. Several rows selected get a bar to
  // move, mark read, refresh, mute or unsubscribe them together; dragged
  // onto a folder of the left pane, they move there.
  import BellOff from '@lucide/svelte/icons/bell-off'
  import Bell from '@lucide/svelte/icons/bell'
  import CheckCheck from '@lucide/svelte/icons/check-check'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import Download from '@lucide/svelte/icons/download'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Settings from '@lucide/svelte/icons/settings'
  import Trash from '@lucide/svelte/icons/trash-2'
  import Upload from '@lucide/svelte/icons/upload'
  import X from '@lucide/svelte/icons/x'
  import ContextMenu, { type MenuEntry } from '../ContextMenu.svelte'
  import IconButton from '../IconButton.svelte'
  import PromptDialog from '../PromptDialog.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import AddFeedPanel from './AddFeedPanel.svelte'
  import { feedDrag, feedDragType } from './FeedsSide.svelte'
  import { FeedService, ItemService, message, type FeedStats, type FeedSubscription, type FeedsHealth, type FeedsView } from '../../lib/api'
  import {
    age,
    errorCode,
    failingDays,
    feedsHref,
    healthOf,
    manageHref,
    perWeek,
    refreshChoices,
    sortFeedRows,
    sparkline,
    silentDays,
    type FeedColumn,
    type FeedHealthState,
  } from '../../lib/feeds'
  import { locale, t } from '../../lib/i18n.svelte'
  import { app, attempt, confirmDialog, go, goReplace } from '../../lib/state.svelte'

  let {
    view,
    health,
    folders,
    query,
    onmove,
    onrefresh,
    onimport,
    onexport,
  }: {
    view: FeedsView | null
    health: FeedsHealth | null
    folders: string[]
    query: Record<string, string>
    onmove: (ids: string[], category: string) => Promise<void>
    onrefresh: (ids: string[]) => void
    onimport: () => void
    onexport: () => void
  } = $props()

  let stats = $state<FeedStats | null>(null)
  let selected: string[] = $state([])
  let sortCol: FeedColumn = $state('title')
  let desc = $state(false)
  let filter: '' | 'failing' | 'silent' = $state('')
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  let renaming: FeedSubscription | null = $state(null)
  let ruleText = $state('')
  let now = $state(new Date())

  const adding = $derived(query.add !== undefined)
  const open = $derived(query.feed ?? '')
  const feeds = $derived((view?.feeds ?? []).filter((f) => !f.archived))
  const byID = $derived(new Map(feeds.map((f) => [f.id, f])))
  const replacing = $derived(query.replace ? (byID.get(query.replace) ?? null) : null)
  const healthOfID = $derived(new Map((health?.feeds ?? []).map((h) => [h.feed_id, h])))
  const statOf = $derived(new Map((stats?.feeds ?? []).map((s) => [s.feed_id, s])))
  const ageLabels = $derived({ now: t('feeds.age.now'), min: t('feeds.age.min'), h: t('feeds.age.h') })

  async function load() {
    now = new Date()
    FeedService.Stats()
      .then((s) => (stats = s))
      .catch((e) => app.notify(message(e), true))
  }

  $effect(() => {
    void app.version
    void load()
  })

  interface Row {
    f: FeedSubscription
    title: string
    category: string
    unread: number
    rate: number
    weeks: number[]
    lastFetch: string
    state: FeedHealthState
    errors: number
    error: string
    days: number
  }

  const rows: Row[] = $derived(
    feeds.map((f) => {
      const h = healthOfID.get(f.id)
      const s = statOf.get(f.id)
      const facts = { errors: h?.errors, gone: h?.gone, lastOK: h?.last_ok, lastFetch: h?.last_fetch, last: s?.last, created: f.created }
      const state = healthOf(facts, now)
      return {
        f,
        title: f.title,
        category: f.category,
        unread: f.unread,
        rate: perWeek(s?.weeks ?? []),
        weeks: s?.weeks ?? [],
        lastFetch: h?.last_fetch ?? '',
        state,
        errors: h?.errors ?? 0,
        error: h?.gone ? '410' : errorCode(h?.last_error ?? ''),
        days: state === 'failing' ? failingDays(facts, now) : 0,
      }
    }),
  )
  const shown = $derived(sortFeedRows(filter ? rows.filter((r) => r.state === filter) : rows, sortCol, desc))
  const counts = $derived({
    healthy: rows.filter((r) => r.state === 'ok' || r.state === 'new').length,
    failing: rows.filter((r) => r.state === 'failing'),
    silent: rows.filter((r) => r.state === 'silent').length,
  })
  const weekly = $derived(Math.round(rows.reduce((n, r) => n + r.rate, 0)))
  const oldestDays = $derived(stats?.oldest_unread ? Math.floor((now.getTime() - new Date(stats.oldest_unread).getTime()) / 86400000) : 0)
  const allSelected = $derived(shown.length > 0 && shown.every((r) => selected.includes(r.f.id)))

  function sortBy(c: FeedColumn) {
    if (sortCol === c) desc = !desc
    else {
      sortCol = c
      desc = c === 'unread' || c === 'rate' || c === 'fetch'
    }
  }

  function toggle(id: string) {
    selected = selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]
  }

  function toggleAll() {
    selected = allSelected ? [] : shown.map((r) => r.f.id)
  }

  function openRow(id: string) {
    goReplace(manageHref({ ...(adding ? { add: query.add } : {}), feed: open === id ? '' : id }))
    ruleText = ''
  }

  function closeAdd() {
    goReplace(manageHref({ feed: open }))
  }

  function added(id: string) {
    goReplace(manageHref({ feed: id }))
  }

  /** save writes a feed's settings with one change; the table reloads with the data. */
  async function save(f: FeedSubscription, p: Partial<{ title: string; category: string; refresh: number; open: string; muted: boolean; hide: string[] }>) {
    await attempt(
      FeedService.SetFeed(f.id, {
        title: p.title ?? f.title,
        url: '',
        category: p.category ?? f.category,
        refresh: p.refresh ?? f.refresh,
        open: p.open ?? f.open,
        muted: p.muted ?? f.muted,
        hide: p.hide ?? f.hide ?? [],
      }),
    )
    app.changed()
  }

  async function mute(ids: string[], on: boolean) {
    if ((await attempt(ItemService.SetMany(ids, [on ? 'muted=true' : 'muted=']))) === undefined) return
    app.changed()
    app.notify(on ? t('feeds.muted', { n: ids.length }) : t('feeds.unmuted', { n: ids.length }))
  }

  async function unsubscribe(ids: string[]) {
    const names = ids.map((id) => byID.get(id)?.title ?? '').filter(Boolean)
    const ok = await confirmDialog({
      title: t('feeds.unsubscribe.title', { n: ids.length }),
      message: ids.length === 1 ? t('feeds.unsubscribe.one', { title: names[0] }) : t('feeds.unsubscribe.many'),
      confirm: t('feeds.unsubscribe'),
      danger: true,
    })
    if (!ok) return
    if ((await attempt(ItemService.DeleteMany(ids))) === undefined) return
    selected = selected.filter((x) => !ids.includes(x))
    app.changed()
    app.notify(t('feeds.unsubscribed', { n: ids.length }))
  }

  async function markRead(ids: string[]) {
    let n = 0
    for (const id of ids) {
      const c = await attempt(FeedService.MarkAllRead({ feed: id, category: '', state: 'all', view: '', query: '', sort: '', since: '', until: '', before: '', limit: 0 }))
      if (c === undefined) return
      n += c
    }
    app.changed()
    app.notify(t('feeds.marked_read', { n }))
  }

  async function markOlder() {
    const until = new Date(Date.now() - 7 * 86400000).toISOString()
    const n = await attempt(FeedService.MarkAllRead({ feed: '', category: '', state: 'all', view: '', query: '', sort: '', since: '', until, before: '', limit: 0 }))
    if (n === undefined) return
    app.changed()
    app.notify(t('feeds.marked_read', { n }))
  }

  function moveMenu(anchor: HTMLElement | null, ids: string[], at?: { x: number; y: number }) {
    const r = anchor?.getBoundingClientRect()
    const here = (c: string) => ids.every((id) => (byID.get(id)?.category ?? '').toLowerCase() === c.toLowerCase())
    menu = {
      x: at?.x ?? r?.left ?? 0,
      y: at?.y ?? (r ? r.top - 8 - (folders.length + 2) * 34 : 0),
      entries: [
        ...folders.map((c) => ({ label: c, icon: Folder, disabled: here(c), action: () => onmove(ids, c) })),
        { label: t('feeds.folder.none'), disabled: here(''), action: () => onmove(ids, '') },
      ],
    }
    if (r && menu.y < 8) menu.y = r.bottom + 4
  }

  function addRule(f: FeedSubscription) {
    const r = ruleText.replace(/\s+/g, ' ').trim()
    if (!r) return
    ruleText = ''
    void save(f, { hide: [...(f.hide ?? []), r] })
  }

  function dragStart(e: DragEvent, id: string) {
    if (!e.dataTransfer) return
    const ids = selected.includes(id) ? selected : [id]
    e.dataTransfer.setData(feedDragType, JSON.stringify(ids))
    e.dataTransfer.effectAllowed = 'move'
    feedDrag.n = ids.length
  }

  const refreshName = (m: number) =>
    m === 0 ? t('feeds.fetch.default') : m < 60 ? t('feeds.fetch.min', { n: m }) : m < 1440 ? t('feeds.fetch.h', { n: m / 60 }) : m < 10080 ? t('feeds.fetch.day') : t('feeds.fetch.week')
  const opens = $derived([
    { id: 'reader', label: t('feeds.mode.reader') },
    { id: 'original', label: t('feeds.mode.original') },
  ])
  const desktop = $derived(!!app.settings?.platform?.browsers)
  let bulkMoveEl: HTMLElement | undefined = $state()
  let rowMoveEls: Record<string, HTMLElement> = $state({})
</script>

<section class="manage" aria-labelledby="manage-title">
  <header class="head">
    {#if app.mobile}<a class="back" href={feedsHref({})} aria-label={t('feeds.title')}><ChevronLeft size={20} /></a>{/if}
    <h1 id="manage-title">{t('feeds.manage')}</h1>
    <span class="summary">{t('feeds.manage.summary', { feeds: feeds.length, folders: folders.length, posts: weekly })}</span>
    <span class="spacer"></span>
    {#if desktop}
      <button onclick={onimport}><Download size={16} />{t('feeds.import')}</button>
      <button onclick={onexport}><Upload size={16} />{t('feeds.export')}</button>
    {/if}
    <button class="primary" onclick={() => goReplace(manageHref({ add: '', feed: open }))}><Plus size={16} />{t('feeds.add')}</button>
  </header>

  <div class="scroll">
    {#if adding || replacing}
      {#key query.replace ?? 'add'}
        <AddFeedPanel initial={query.add ?? ''} replace={replacing} {folders} onclose={closeAdd} onadded={added} />
      {/key}
    {/if}

    <div class="cards">
      <button class="card" onclick={() => (filter = '')}>
        <span class="n ok">{counts.healthy}</span> <span>{t('feeds.health.healthy')}</span>
      </button>
      <button class="card" class:on={filter === 'failing'} onclick={() => (filter = filter === 'failing' ? '' : 'failing')} disabled={!health?.online && !counts.failing.length}>
        {#if health?.online}
          <span class="n" class:bad={counts.failing.length > 0}>{counts.failing.length}</span>
          <span>{counts.failing.length ? t('feeds.health.failing', { days: Math.max(...counts.failing.map((r) => r.days)) }) : t('feeds.health.failing_none')}</span>
          {#if counts.failing.length}<span class="act">{t('feeds.health.fix')}</span>{/if}
        {:else}
          <span class="n">—</span> <span>{t('feeds.health.offline')}</span>
        {/if}
      </button>
      <button class="card" class:on={filter === 'silent'} onclick={() => (filter = filter === 'silent' ? '' : 'silent')}>
        <span class="n">{counts.silent}</span> <span>{t('feeds.health.silent', { days: silentDays })}</span>
        {#if counts.silent}<span class="act">{t('feeds.health.review')}</span>{/if}
      </button>
      <div class="card">
        <span class="n ok">{view?.unread ?? 0}</span>
        <span>{oldestDays ? t('feeds.health.unread', { days: oldestDays }) : t('feeds.unread')}</span>
        {#if oldestDays > 7}<button class="act" onclick={markOlder}>{t('feeds.health.mark_older')}</button>{/if}
      </div>
    </div>

    {#if feeds.length}
      <div class="table" role="table" aria-label={t('feeds.manage')}>
        <div class="tr th" role="row">
          <span class="c-sel" role="columnheader">
            <input type="checkbox" checked={allSelected} indeterminate={!allSelected && selected.length > 0} onchange={toggleAll} aria-label={t('feeds.select_all')} />
          </span>
          {#each [['title', t('feeds.col.feed')], ['folder', t('feeds.col.folder')], ['unread', t('feeds.col.unread')], ['rate', t('feeds.col.rate')], ['fetch', t('feeds.col.fetch')]] as [c, label] (c)}
            <button class="c-{c}" role="columnheader" aria-sort={sortCol === c ? (desc ? 'descending' : 'ascending') : 'none'} onclick={() => sortBy(c as FeedColumn)}>
              {label}
              {#if sortCol === c}{#if desc}<ChevronDown size={12} />{:else}<ChevronUp size={12} />{/if}{/if}
            </button>
          {/each}
          <span class="c-act"></span>
        </div>
        {#each shown as r (r.f.id)}
          {@const f = r.f}
          <div class="feedrow" class:open={open === f.id} class:failing={r.state === 'failing'} class:sel={selected.includes(f.id)} class:muted={f.muted}>
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div class="tr" role="row" tabindex="-1" draggable={!app.mobile} ondragstart={(e) => dragStart(e, f.id)} onclick={(e) => !(e.target as HTMLElement).closest('button, input, a') && openRow(f.id)}>
              <span class="c-sel"><input type="checkbox" checked={selected.includes(f.id)} onchange={() => toggle(f.id)} aria-label={f.title} /></span>
              <span class="c-title" data-drag-image>
                <Favicon url={f.site || f.url} size={20} />
                <span class="names">
                  <strong>{f.title}</strong>
                  <span class="url">{f.kind === 'youtube' ? f.url.replace(/^https?:\/\/(www\.)?/, '') : f.url}</span>
                </span>
                {#if f.muted}<span class="mutedmark" title={t('feeds.muted.one')}><BellOff size={14} /></span>{/if}
              </span>
              <span class="c-folder"><Folder size={15} />{f.category || t('feeds.folder.none')}</span>
              <span class="c-unread">{r.state === 'failing' && !f.unread ? '—' : f.unread}</span>
              <span class="c-rate">
                <svg viewBox="0 0 100 24" width="100" height="24" aria-hidden="true" class:bad={r.state === 'failing'}>
                  <polyline points={sparkline(r.weeks.length ? r.weeks : [0, 0], 100, 24)} />
                </svg>
                <span class="num">{r.rate}</span>
              </span>
              <span class="c-fetch">
                {#if r.state === 'failing'}
                  <span class="chip bad">{r.error ? `${r.error} · ` : ''}{t('feeds.failing_days', { n: r.days })}</span>
                {:else if r.lastFetch}
                  <span class="dot"></span>{age(r.lastFetch, now, locale(), ageLabels)}
                {:else}
                  <span class="faint">{health?.online ? t('feeds.fetch.never') : '—'}</span>
                {/if}
              </span>
              <span class="c-act">
                {#if r.state === 'failing'}
                  <button class="link" onclick={() => goReplace(manageHref({ replace: f.id, feed: open }))}>{t('feeds.find_url')}</button>
                {:else}
                  <IconButton icon={Settings} label={t('feeds.settings')} onclick={() => openRow(f.id)} size={16} flat />
                  <IconButton icon={f.muted ? Bell : BellOff} label={f.muted ? t('feeds.unmute') : t('feeds.mute')} onclick={() => mute([f.id], !f.muted)} size={16} flat />
                  <IconButton icon={Trash} kind="danger" label={t('feeds.unsubscribe')} onclick={() => unsubscribe([f.id])} size={16} flat />
                {/if}
              </span>
            </div>
            {#if open === f.id}
              <div class="settings">
                <label class="k" for={`refresh-${f.id}`}>{t('feeds.fetch')}</label>
                <select id={`refresh-${f.id}`} value={f.refresh} onchange={(e) => save(f, { refresh: Number(e.currentTarget.value) })}>
                  {#each refreshChoices as m (m)}<option value={m}>{refreshName(m)}</option>{/each}
                </select>
                <span class="k">{t('feeds.open_in')}</span>
                <Segmented options={opens} value={f.open || 'reader'} label={t('feeds.open_in')} onchange={(id) => save(f, { open: id === 'reader' ? '' : id })} />
                <span class="k">{t('feeds.hide')}</span>
                <div class="rules">
                  {#each f.hide ?? [] as rule (rule)}
                    <span class="rule">
                      {t('feeds.hide.rule', { text: rule })}
                      <button aria-label={t('feeds.hide.remove', { text: rule })} onclick={() => save(f, { hide: (f.hide ?? []).filter((x) => x !== rule) })}><X size={12} /></button>
                    </span>
                  {/each}
                  <input
                    class="addrule"
                    bind:value={ruleText}
                    placeholder={t('feeds.hide.add')}
                    aria-label={t('feeds.hide.add')}
                    onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), addRule(f))}
                  />
                </div>
                <p class="hint">{t('feeds.hide.hint')}</p>
                <div class="buttons">
                  <button onclick={() => (renaming = f)}><Pencil size={14} />{t('feeds.rename')}</button>
                  <span class="anchor" bind:this={rowMoveEls[f.id]}><button onclick={() => moveMenu(rowMoveEls[f.id], [f.id])}><FolderInput size={14} />{t('feeds.move')}</button></span>
                  <button onclick={() => mute([f.id], !f.muted)}>{#if f.muted}<Bell size={14} />{t('feeds.unmute')}{:else}<BellOff size={14} />{t('feeds.mute')}{/if}</button>
                  <button onclick={() => onrefresh([f.id])}><RefreshCw size={14} />{t('feeds.refresh_one')}</button>
                  <button class="danger" onclick={() => unsubscribe([f.id])}><Trash size={14} />{t('feeds.unsubscribe')}</button>
                </div>
              </div>
            {/if}
          </div>
        {:else}
          <p class="faint pad">{t('feeds.manage.none_here')}</p>
        {/each}
      </div>
    {:else if view}
      <EmptyState title={t('feeds.none')} hint={t('feeds.none.hint')} />
    {/if}
  </div>

  {#if selected.length}
    <div class="bulk" role="toolbar" aria-label={t('feeds.selected', { n: selected.length })}>
      <strong>{t('feeds.selected', { n: selected.length })}</strong>
      <span class="anchor" bind:this={bulkMoveEl}><button onclick={() => moveMenu(bulkMoveEl ?? null, selected)}><FolderInput size={16} />{t('feeds.move_to')}</button></span>
      <button onclick={() => markRead(selected)}><CheckCheck size={16} />{t('feeds.mark_all')}</button>
      <button onclick={() => onrefresh(selected)}><RefreshCw size={16} />{t('feeds.refresh_one')}</button>
      <button onclick={() => mute(selected, !selected.every((id) => byID.get(id)?.muted))}><BellOff size={16} />{selected.every((id) => byID.get(id)?.muted) ? t('feeds.unmute') : t('feeds.mute')}</button>
      <button class="danger" onclick={() => unsubscribe(selected)}><Trash size={16} />{t('feeds.unsubscribe')}</button>
      <IconButton icon={X} label={t('feeds.select_none')} onclick={() => (selected = [])} flat />
    </div>
  {/if}
</section>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if renaming}
  {@const f = renaming}
  <PromptDialog
    title={t('feeds.rename.title')}
    value={f.title}
    action={t('feeds.rename')}
    onanswer={(text) => {
      const feed = f // f follows renaming: read it before closing
      renaming = null
      if (text) void save(feed, { title: text })
    }}
  />
{/if}

<style>
  .manage {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }
  .head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem 0.75rem;
    padding: 1.1rem 1.5rem 0.75rem;
  }
  .head h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  .back {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .summary {
    color: var(--fg-faint);
  }
  .spacer {
    flex: 1;
  }
  .head button,
  .buttons button,
  .bulk button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0 1.5rem 6rem;
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.75rem;
  }
  .card {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.2rem 0.45rem;
    padding: 0.8rem 1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    color: var(--fg-muted);
    font: inherit;
    text-align: left;
  }
  button.card {
    cursor: pointer;
  }
  button.card:hover:not(:disabled) {
    border-color: var(--border-strong);
  }
  .card.on {
    border-color: var(--accent);
  }
  .card .n {
    color: var(--fg);
    font-size: 1.5rem;
    font-weight: 700;
  }
  .card .n.ok {
    color: var(--accent);
  }
  .card .n.bad {
    color: var(--danger);
  }
  .card .act {
    flex-basis: 100%;
    padding: 0;
    border: none;
    background: none;
    color: var(--accent);
    font: inherit;
    font-weight: 600;
    text-align: left;
    cursor: pointer;
  }
  .table {
    display: flex;
    flex-direction: column;
  }
  .tr {
    display: grid;
    grid-template-columns: 2rem minmax(14rem, 3fr) minmax(8rem, 1.2fr) 5rem 9rem 9rem 7.5rem;
    align-items: center;
    gap: 0.75rem;
    padding: 0.55rem 0.75rem;
    min-width: 0;
  }
  .th {
    padding-top: 0.45rem;
    padding-bottom: 0.45rem;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    background: var(--table-head);
  }
  .th button {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0;
    border: none;
    background: none;
    color: var(--fg-faint);
    font: inherit;
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    text-align: left;
    cursor: pointer;
  }
  .feedrow {
    border-bottom: 1px solid var(--border);
    border-radius: var(--radius-lg);
  }
  .feedrow > .tr {
    cursor: pointer;
  }
  .feedrow:hover > .tr {
    background: var(--bg-hover);
  }
  .feedrow.sel > .tr {
    background: var(--accent-soft);
  }
  .feedrow.open {
    margin: 0.3rem 0;
    border: 2px solid var(--accent);
  }
  .feedrow.failing {
    background: var(--danger-soft);
  }
  .feedrow.failing strong,
  .feedrow.muted strong {
    color: var(--fg-muted);
  }
  .c-sel input {
    visibility: hidden;
  }
  .th .c-sel input,
  .feedrow:hover .c-sel input,
  .feedrow.sel .c-sel input,
  .c-sel input:focus-visible,
  :global(html.mobile) .c-sel input {
    visibility: visible;
  }
  .c-title {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
  }
  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .names strong,
  .url {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .url {
    color: var(--fg-faint);
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .mutedmark {
    display: inline-flex;
    color: var(--fg-faint);
  }
  .c-folder {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
    color: var(--fg-muted);
    overflow: hidden;
    white-space: nowrap;
  }
  .c-unread {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .c-rate {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .c-rate svg {
    flex: none;
    width: 5rem;
    height: 1.4rem;
  }
  polyline {
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.5;
    stroke-linejoin: round;
    vector-effect: non-scaling-stroke;
  }
  svg.bad polyline {
    stroke: var(--danger);
  }
  .num {
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }
  .c-fetch {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    white-space: nowrap;
    font-size: var(--text-sm);
  }
  .dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
    background: var(--accent);
  }
  .chip {
    padding: 0.05rem 0.5rem;
    border-radius: 999px;
    font-size: var(--text-xs);
  }
  .chip.bad {
    background: var(--danger-soft);
    color: var(--danger);
    border: 1px solid var(--danger);
  }
  .c-act {
    display: flex;
    justify-content: flex-end;
    gap: 0.1rem;
    visibility: hidden;
  }
  .feedrow:hover .c-act,
  .feedrow.open .c-act,
  .feedrow.failing .c-act,
  .c-act:focus-within,
  :global(html.mobile) .c-act {
    visibility: visible;
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--accent);
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }
  .settings {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    align-items: center;
    gap: 0.6rem 1.25rem;
    padding: 0.25rem 1rem 1rem 3.6rem;
  }
  .k {
    color: var(--fg-faint);
  }
  .settings select {
    justify-self: start;
  }
  .settings :global([role='radiogroup']) {
    justify-self: start;
  }
  .rules {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
  }
  .rule {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.1rem 0.25rem 0.1rem 0.6rem;
    border-radius: 999px;
    background: var(--control);
    font-size: var(--text-sm);
  }
  .rule button {
    display: inline-flex;
    padding: 0.1rem;
    border: none;
    background: none;
    color: var(--fg-faint);
    cursor: pointer;
  }
  .addrule {
    min-width: 10rem;
    border: none;
    border-bottom: 1px dashed var(--border-strong);
    border-radius: 0;
    background: none;
    padding: 0.15rem 0;
  }
  .hint {
    grid-column: 2;
    margin: -0.3rem 0 0;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .buttons {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0.4rem;
  }
  .anchor {
    display: inline-flex;
  }
  .danger {
    color: var(--danger);
  }
  .bulk {
    position: absolute;
    left: 50%;
    bottom: 1.25rem;
    transform: translateX(-50%);
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.5rem 0.6rem 0.5rem 1.1rem;
    border-radius: var(--radius-lg);
    background: #1d1f1e;
    color: #f2f2ef;
    box-shadow: var(--shadow);
    white-space: nowrap;
  }
  .bulk strong {
    margin-right: 0.6rem;
  }
  .bulk button {
    border: none;
    background: none;
    color: inherit;
    font-weight: 600;
  }
  .bulk button:hover {
    background: rgb(255 255 255 / 0.1);
  }
  .bulk .danger {
    color: #ff8a80;
  }
  .bulk :global(.icon-btn) {
    color: inherit;
  }
  .faint {
    color: var(--fg-faint);
  }
  .pad {
    padding: 1rem 0.75rem;
  }

  /* The phone: cards two by two, feeds as cards, settings stacked. */
  :global(html.mobile) .head {
    padding: 0.9rem 1rem 0.6rem;
  }
  :global(html.mobile) .scroll {
    padding: 0 0.75rem 7rem;
  }
  :global(html.mobile) .cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  :global(html.mobile) .th {
    display: none;
  }
  :global(html.mobile) .tr {
    grid-template-columns: 1.6rem minmax(0, 1fr) auto;
    grid-template-areas: 'sel title unread' 'sel folder act';
    gap: 0.2rem 0.5rem;
  }
  :global(html.mobile) .c-sel {
    grid-area: sel;
  }
  :global(html.mobile) .c-title {
    grid-area: title;
  }
  :global(html.mobile) .c-unread {
    grid-area: unread;
    justify-self: end;
  }
  :global(html.mobile) .c-folder {
    grid-area: folder;
    font-size: var(--text-sm);
  }
  :global(html.mobile) .c-act {
    grid-area: act;
  }
  :global(html.mobile) .c-rate,
  :global(html.mobile) .c-fetch {
    display: none;
  }
  :global(html.mobile) .settings {
    grid-template-columns: minmax(0, 1fr);
    padding: 0.25rem 0.75rem 0.9rem;
  }
  :global(html.mobile) .hint {
    grid-column: 1;
  }
  :global(html.mobile) .bulk {
    left: 0.5rem;
    right: 0.5rem;
    transform: none;
    flex-wrap: wrap;
    white-space: normal;
  }
  @media (max-width: 1500px) {
    .tr {
      grid-template-columns: 2rem minmax(12rem, 3fr) minmax(7rem, 1fr) 4rem 7.5rem 8rem 6.5rem;
    }
  }
</style>
