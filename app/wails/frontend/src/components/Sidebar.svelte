<script lang="ts">
  // The menu (decisions 0098, 0099): search, the screens, the item lists,
  // the saved filters, each with its count; sync, conflicts
  // and settings at the bottom. Folded, it shows only the icons. The phone
  // has no menu: its tabs and More sheet stand for it.
  import { locale, t, typeName, typesName } from '../lib/i18n.svelte'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import Contact from '@lucide/svelte/icons/contact'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Globe from '@lucide/svelte/icons/globe'
  import GitCompareArrows from '@lucide/svelte/icons/git-compare-arrows'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import ListFilter from '@lucide/svelte/icons/list-filter'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close'
  import PanelLeftOpen from '@lucide/svelte/icons/panel-left-open'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import Settings from '@lucide/svelte/icons/settings'
  import SquareCheck from '@lucide/svelte/icons/square-check'
  import Sun from '@lucide/svelte/icons/sun'
  import ContextMenu, { type MenuEntry } from './ContextMenu.svelte'
  import PromptDialog from './PromptDialog.svelte'
  import CountPill from './ui/CountPill.svelte'
  import { typeIcons } from './ui/TypeIcon.svelte'
  import { ItemService, SyncService, message, type Counts, type SavedFilter } from '../lib/api'
  import { href, webTypes, type ItemType } from '../lib/route'
  import { newBoard } from '../lib/boards'
  import { dayLabel, timeOf, type WeekStart } from '../lib/dates'
  import { debounce } from '../lib/debounce'
  import { filterOf, isSavedRoute, moved, removed, renamed, savedHref } from '../lib/itemquery'
  import { savedFilters, setSavedFilters } from '../lib/savedfilters.svelte'
  import { app, openDraft } from '../lib/state.svelte'
  import { syncLabel } from '../lib/sync'

  const screens = [
    { name: 'today', label: () => t('nav.today'), icon: Sun, also: [] as string[] },
    { name: 'tasks', label: () => t('nav.tasks'), icon: SquareCheck, also: ['task'] },
    { name: 'calendar', label: () => t('nav.calendar'), icon: CalendarDays, also: ['event'] },
    { name: 'journal', label: () => t('nav.journal'), icon: BookOpen, also: ['entry'] },
    { name: 'contacts', label: () => t('nav.contacts'), icon: Contact, also: [] },
    // Bookmarks: a screen of its own, the library and triage (decisions 0114, 0119)
    { name: 'bookmarks', label: () => typesName('bookmark'), icon: typeIcons.bookmark, also: [] },
    // Feeds: their entries to read (decision 0117)
    { name: 'feeds', label: () => typesName('feed'), icon: typeIcons.feed, also: [] },
    { name: 'files', label: () => t('nav.files'), icon: FolderOpen, also: [] },
  ]
  const types: (ItemType | 'board')[] = ['idea', 'memo', 'note', 'project', 'board']
  // The website family (decision 0128): its own group at the bottom of the menu,
  // which opens and closes; kept in the web view's storage.
  const webKey = 'life.sidebar.website'
  let webOpen = $state(readWebOpen())
  function readWebOpen(): boolean {
    try {
      return localStorage.getItem(webKey) !== '0'
    } catch {
      return true
    }
  }
  function setWebOpen(open: boolean) {
    webOpen = open
    try {
      localStorage.setItem(webKey, open ? '1' : '0')
    } catch {
      // storage unavailable: the choice lasts until the app closes
    }
  }

  let folded = $derived(app.sidebarFolded)
  let r = $derived(app.route)
  let s = $derived(app.status)
  let conflicts = $derived(s?.open_conflicts ?? 0)
  let filters = $derived(savedFilters())
  let weekStart = $derived((app.settings?.week_start || 'monday') as WeekStart)

  let counts: Counts | null = $state(null)

  // The counts follow the data; a burst of changes
  // (a sync) asks once.
  const load = debounce((fs: SavedFilter[], ws: WeekStart) => {
    const now = new Date()
    ItemService.Counts(fs.map((f) => filterOf(f.type, Object.fromEntries(new URLSearchParams(f.query)), now, ws)))
      .then((c) => (counts = c))
      .catch(() => {}) // the menu keeps the last counts
  }, 250)
  $effect(() => {
    void app.version
    load($state.snapshot(filters), weekStart)
  })
  $effect(() => () => load.cancel())

  let lastSync = $derived.by(() => {
    if (!s?.last_sync) return ''
    const d = new Date(s.last_sync)
    return `${dayLabel(d, new Date())} ${timeOf(s.last_sync)}`
  })
  let lastFull = $derived(s?.last_sync ? new Date(s.last_sync).toLocaleString(locale()) : '')

  function active(name: string, also: string[] = []): boolean {
    if (name === 'bookmarks') return r.name === 'bookmarks' || (r.name === 'items' && r.params[0] === 'bookmark' && !savedOn)
    return r.name === name || also.includes(r.name)
  }
  const screenHref = (name: string) => href(name)
  // The saved filter whose list is shown: it, not its type, is marked.
  let savedOn = $derived(filters.find((f) => isSavedRoute(r.name, r.params, r.query, f))?.id ?? '')
  let onItems = $derived(r.name === 'items' && !savedOn)
  /** A website screen is shown: the closed group's heading is marked. */
  let onWeb = $derived(r.name === 'website' || (onItems && (webTypes as string[]).includes(r.params[0])))

  /** Whiteboards have their own screen (decision 0108); the other types are lists of items. */
  const listOf = (ty: string) => (ty === 'board' ? href('boards') : href('items', ty))

  function typeCount(type: string): number | undefined {
    return counts ? (counts.types?.[type] ?? 0) : undefined
  }

  async function syncNow() {
    try {
      await SyncService.SyncNow(false)
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  // The saved filters' menu: one question at a time.
  let asking: { title: string; value: string; action: string; answer: (v: string) => void } | null = $state(null)
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)

  function filterMenu(e: MouseEvent, f: SavedFilter) {
    e.preventDefault()
    const list = filters
    const i = list.findIndex((x) => x.id === f.id)
    menu = {
      x: e.clientX,
      y: e.clientY,
      entries: [
        {
          label: t('common.rename_ellipsis'),
          action: () =>
            (asking = { title: t('nav.filter.rename'), value: f.name, action: t('common.rename'), answer: (name) => setSavedFilters(renamed(list, f.id, name)) }),
        },
        { label: t('nav.filter.up'), action: () => setSavedFilters(moved(list, f.id, -1)), disabled: i === 0 },
        { label: t('nav.filter.down'), action: () => setSavedFilters(moved(list, f.id, 1)), disabled: i === list.length - 1 },
        null,
        {
          label: t('common.delete'),
          danger: true,
          action: async () => {
            if (await setSavedFilters(removed(list, f.id))) app.notify(t('nav.filter.deleted', { name: f.name }))
          },
        },
      ],
    }
  }
</script>

<nav class:folded aria-label={t('nav.menu')}>
  <div class="top">
    {#if !folded}
      <span class="brand"><svg class="logo" viewBox="11.5 11.5 77 77" aria-hidden="true"><path fill="currentColor" d="M30,29 A6.5,6.5 0 0 1 43,29 V64.5 H62.5 A6.5,6.5 0 0 1 62.5,77.5 H36.5 A6.5,6.5 0 0 1 30,71 Z M55,36 A7.5,7.5 0 1 0 70,36 A7.5,7.5 0 1 0 55,36 Z" /></svg><span class="app-name">Life</span></span>
    {/if}
    <button class="icon-btn" onclick={() => app.foldSidebar(!folded)} title={folded ? t('nav.show_menu') : t('nav.fold_menu')}>
      {#if folded}<PanelLeftOpen size={15} />{:else}<PanelLeftClose size={15} />{/if}
    </button>
  </div>

  {#if folded}
    <button class="item" onclick={() => (app.searchOpen = true)} title={t('nav.search_everything')}><Search size={16} /></button>
  {:else}
    <button class="search" onclick={() => (app.searchOpen = true)}>
      <Search size={15} />
      <span class="label">{t('nav.search_everything')}</span>
      <kbd>Ctrl K</kbd>
    </button>
  {/if}

  {#each screens as sc (sc.name)}
    <a class="item" href={screenHref(sc.name)} class:active={active(sc.name, sc.also)} title={folded ? sc.label() : undefined}>
      <sc.icon size={16} />
      {#if !folded}
        <span class="label">{sc.label()}</span>
        {#if sc.name === 'today' && counts}
          <CountPill n={counts.today} tone="accent" hideZero label={t('nav.today.count', { n: counts.today })} />
        {:else if sc.name === 'tasks' && counts}
          <CountPill n={counts.tasks} hideZero />
        {:else if sc.name === 'contacts' && counts}
          <CountPill n={counts.contacts} hideZero />
        {:else if sc.name === 'bookmarks' && counts}
          <CountPill n={counts.types?.bookmark ?? 0} hideZero />
        {:else if sc.name === 'feeds' && counts}
          <CountPill n={counts.feeds ?? 0} hideZero label={t('feeds.unread')} />
        {/if}
      {:else if sc.name === 'today' && counts?.today}
        <span class="dot accent"></span>
      {/if}
    </a>
  {/each}

  <!-- the item types, after a line: no heading, no All (search and the lists' chips reach every item) -->
  <hr />
  {#each types as ty (ty)}
    {@const Icon = typeIcons[ty]}
    <div class="with-add">
      <a class="item" href={listOf(ty)} class:active={ty === 'board' ? r.name === 'boards' : onItems && r.params[0] === ty} title={folded ? typesName(ty) : undefined}>
        <Icon size={16} />
        {#if !folded}
          <span class="label">{typesName(ty)}</span>
          {#if typeCount(ty) !== undefined}<span class="n"><CountPill n={typeCount(ty) ?? 0} /></span>{/if}
        {/if}
      </a>
      {#if !folded}
        <button class="add" title={t('nav.new', { type: typeName(ty) })} onclick={() => (ty === 'board' ? newBoard() : openDraft(ItemService.New(ty, '')))}><Plus size={14} /></button>
      {/if}
    </div>
  {/each}

  {#if !folded}
    {#if filters.length}
      <h3 class="section-label">{t('nav.saved_filters')}</h3>
      {#each filters as f, i (f.id)}
        <a class="item" href={savedHref(f)} class:active={savedOn === f.id} oncontextmenu={(e) => filterMenu(e, f)} title={f.name}>
          <ListFilter size={16} />
          <span class="label">{f.name}</span>
          {#if counts?.filters?.[i] !== undefined}<CountPill n={counts.filters[i]} />{/if}
        </a>
      {/each}
    {/if}
  {/if}

  <span class="spacer"></span>

  <!-- the website, at the bottom: its overview, then the website types (decision 0128);
       the heading opens and closes it, and the choice is kept on this device -->
  <div class="website">
    {#if !folded}
      <button class="section-label group-toggle" class:has-active={!webOpen && onWeb} aria-expanded={webOpen} onclick={() => setWebOpen(!webOpen)}>
        <span class="chevron" class:open={webOpen}><ChevronRight size={13} /></span>
        <span class="label">{t('nav.website')}</span>
      </button>
    {:else}<hr />{/if}
    {#if webOpen || folded}
      <a class="item" href={href('website')} class:active={r.name === 'website'} title={folded ? t('nav.website') : undefined}>
        <Globe size={16} />
        {#if !folded}<span class="label">{t('nav.website.overview')}</span>{/if}
      </a>
    {/if}
    {#if webOpen}
      {#each webTypes as ty (ty)}
        {@const Icon = typeIcons[ty]}
        <div class="with-add">
          <a class="item" href={href('items', ty)} class:active={onItems && r.params[0] === ty} title={folded ? typesName(ty) : undefined}>
            <Icon size={16} />
            {#if !folded}
              <span class="label">{typesName(ty)}</span>
              {#if typeCount(ty) !== undefined}<span class="n"><CountPill n={typeCount(ty) ?? 0} /></span>{/if}
            {/if}
          </a>
          {#if !folded}
            <button class="add" title={t('nav.new', { type: typeName(ty) })} onclick={() => openDraft(ItemService.New(ty, ''))}><Plus size={14} /></button>
          {/if}
        </div>
      {/each}
    {/if}
  </div>

  <div class="bottom">
    {#if s?.rejected?.length && !folded}
      <a class="rejected" href={href('conflicts')}>{t('sync.rejected', { n: s.rejected.length })}</a>
    {/if}
    <div class="foot">
      {#if !s}
        <span class="status"></span>
      {:else if s.state === 'not-paired'}
        <a class="status" href={href('settings', 'sync')} title={t('nav.not_paired')}>
          <CloudOff size={16} />
          {#if !folded}<span class="label">{t('nav.not_paired')}</span>{/if}
        </a>
      {:else if s.state === 'local'}
        <a class="status" href={href('settings', 'backup')} title={t('nav.device_only.title')}>
          <HardDrive size={16} />
          {#if !folded}<span class="label">{t('nav.device_only')}</span>{/if}
        </a>
      {:else}
        <button
          class="status sync {s.state}"
          class:pending={!!s.pending}
          onclick={syncNow}
          disabled={s.state === 'syncing'}
          title={[syncLabel(s.state), lastFull && t('sync.last', { when: lastFull }), s.pending && t('sync.waiting', { n: s.pending }), s.last_error, t('sync.now')]
            .filter(Boolean)
            .join(' · ')}
        >
          <span class="sync-dot" class:spin={s.state === 'syncing'}></span>
          {#if !folded}
            <span class="label">
              <span class="state">{syncLabel(s.state)}</span>
              {#if s.pending}<span class="when">{t('sync.waiting', { n: s.pending })}</span>{:else if lastSync}<span class="when">{lastSync}</span>{/if}
            </span>
          {/if}
        </button>
      {/if}
      <a class="foot-btn" href={href('conflicts')} class:active={active('conflicts')} title={t('nav.conflicts')} aria-label={t('nav.conflicts')}>
        <GitCompareArrows size={16} />
        {#if conflicts}<span class="badge">{conflicts}</span>{/if}
      </a>
      <a class="foot-btn" href={href('settings')} class:active={active('settings', ['collections'])} title={t('nav.settings')} aria-label={t('nav.settings')}>
        <Settings size={16} />
      </a>
    </div>
  </div>
</nav>

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />
{/if}
{#if asking}
  {@const q = asking}
  <PromptDialog
    title={q.title}
    value={q.value}
    action={q.action}
    onanswer={(v) => {
      const answer = q.answer // q follows asking: read it before closing
      asking = null
      if (v !== null) answer(v)
    }}
  />
{/if}

<style>
  nav {
    display: flex;
    flex-direction: column;
    gap: 1px;
    height: 100%;
    padding: 0.75rem 0.6rem 0.5rem;
    overflow-x: hidden;
    overflow-y: auto;
    border-right: 1px solid var(--border);
    background: var(--sidebar);
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 1.9rem;
    margin-bottom: 0.6rem;
    padding: 0 0.1rem 0 0.3rem;
  }
  nav.folded .top {
    justify-content: center;
    padding: 0;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 0.55rem;
  }
  .logo {
    flex: none;
    width: 1.6rem;
    height: 1.6rem;
    border-radius: var(--radius-sm);
    background: var(--accent);
    color: var(--accent-fg);
  }
  .app-name {
    font-size: 1.05rem;
    font-weight: 700;
  }
  .icon-btn {
    display: flex;
    padding: 0.25rem;
    border: none;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg-muted);
  }
  .icon-btn:hover:not(:disabled) {
    background: var(--bg-hover);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
    padding: 0.35rem 0.45rem 0.35rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
    font-weight: 400;
    text-align: left;
  }
  .search:hover:not(:disabled) {
    border-color: var(--border-strong);
    background: var(--panel);
  }
  kbd {
    padding: 0 0.35em;
    border: 1px solid var(--border);
    border-radius: 4px;
    color: var(--fg-faint);
    font: 0.7rem var(--font);
  }
  h3 {
    margin: 1rem 0.6rem 0.3rem;
  }
  hr {
    width: 100%;
    margin: 0.5rem 0;
    border: none;
    border-top: 1px solid var(--border);
  }
  .item {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.65rem;
    width: 100%;
    min-width: 0;
    padding: 0.38rem 0.6rem;
    border: none;
    border-radius: var(--radius);
    background: none;
    color: var(--fg);
    font: inherit;
    font-weight: 400;
    text-align: left;
  }
  .item > :global(svg) {
    flex: none;
    color: var(--fg-muted);
  }
  .item:hover:not(:disabled) {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .item.active {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .item.active > :global(svg) {
    color: var(--accent);
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  nav.folded .item {
    justify-content: center;
    padding: 0.45rem 0;
  }
  .dot {
    position: absolute;
    top: 0.3rem;
    right: 0.45rem;
    width: 0.45rem;
    height: 0.45rem;
    border-radius: 50%;
  }
  .dot.accent {
    background: var(--accent);
  }
  .with-add {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  /* The add button takes the count's place while the row is hovered. */
  .add {
    position: absolute;
    top: 0;
    right: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    height: 100%;
    aspect-ratio: 1;
    padding: 0;
    visibility: hidden;
    border: none;
    border-radius: var(--radius);
    background: none;
    color: var(--fg-muted);
  }
  .add:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .with-add:hover .add,
  .add:focus-visible {
    visibility: visible;
  }
  .with-add:hover .n,
  .with-add:has(.add:focus-visible) .n {
    visibility: hidden;
  }
  /* The website group: its heading opens and closes it. */
  .website {
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .group-toggle {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    width: auto;
    margin: 1rem 0 0.3rem;
    padding: 0.1rem 0.6rem 0.1rem 0.35rem;
    border: none;
    border-radius: var(--radius-sm);
    background: none;
    text-align: left;
  }
  .group-toggle:hover:not(:disabled) {
    background: var(--bg-hover);
  }
  .group-toggle.has-active {
    color: var(--accent);
  }
  .chevron {
    display: flex;
    transition: transform 0.12s ease;
  }
  .chevron.open {
    transform: rotate(90deg);
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
  /* Sync, conflicts and settings: one row under a line. */
  .bottom {
    margin-top: 0.75rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--border);
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 0.15rem;
  }
  nav.folded .foot {
    flex-direction: column;
  }
  .status {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
    padding: 0.3rem 0.5rem;
    border: none;
    border-radius: var(--radius);
    background: none;
    color: var(--fg);
    font-weight: 400;
    text-align: left;
    line-height: 1.25;
  }
  .status > :global(svg) {
    flex: none;
    color: var(--fg-muted);
  }
  a.status:hover,
  button.status:hover:not(:disabled) {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .status .label {
    white-space: normal;
  }
  .state {
    display: block;
    font-weight: 600;
  }
  .when {
    display: block;
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
  .sync-dot {
    flex: none;
    width: 0.55rem;
    height: 0.55rem;
    margin: 0 0.2rem;
    border-radius: 50%;
    background: var(--accent);
  }
  .sync.pending .sync-dot,
  .sync.syncing .sync-dot,
  .sync.locked .sync-dot {
    background: var(--warn);
  }
  .sync.error .sync-dot {
    background: var(--danger);
  }
  .sync.error .state {
    color: var(--danger);
  }
  .spin {
    animation: pulse 1s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.3;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spin {
      animation: none;
    }
  }
  .foot-btn {
    position: relative;
    display: flex;
    padding: 0.4rem;
    border-radius: var(--radius);
    color: var(--fg-muted);
  }
  .foot-btn:hover,
  .foot-btn.active {
    background: var(--bg-hover);
    color: var(--fg);
    text-decoration: none;
  }
  .badge {
    position: absolute;
    top: -0.1rem;
    right: -0.15rem;
    min-width: 1rem;
    padding: 0 0.3em;
    border-radius: 999px;
    background: var(--warn);
    color: #fff;
    font-size: 0.65rem;
    font-weight: 700;
    line-height: 1rem;
    text-align: center;
  }
  .rejected {
    display: block;
    padding: 0 0.6rem 0.3rem;
    color: var(--danger);
    font-size: 0.9em;
  }
</style>
