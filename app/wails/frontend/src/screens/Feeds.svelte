<script lang="ts">
  // The Feeds screen (decisions 0117, 0118). Reading: the views and the
  // folders of feeds with their unread counts; the entries of the one
  // picked, by day, as a list or as cards; the entry open, as clean text or
  // as the site's own page. #/feeds/manage puts Manage feeds in place of
  // the entries: every feed in one table, its health and its settings. The
  // server reads the feeds (decision 0116); this screen reads what synced,
  // changes the read, starred and read-later state, and the feed items.
  // Opening an entry marks it read; entries read here stay in the unread
  // list until another place is picked, so the list does not jump while
  // reading. In the list and the cards the reader shows only while an entry
  // is open: a click opens it, Hide the reader closes it. The phone shows
  // one pane at a time.
  import CheckCheck from '@lucide/svelte/icons/check-check'
  import Circle from '@lucide/svelte/icons/circle'
  import CircleDot from '@lucide/svelte/icons/circle-dot'
  import Clock from '@lucide/svelte/icons/clock'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Play from '@lucide/svelte/icons/play'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Settings from '@lucide/svelte/icons/settings'
  import Star from '@lucide/svelte/icons/star'
  import Trash from '@lucide/svelte/icons/trash-2'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import PromptDialog from '../components/PromptDialog.svelte'
  import RemoveCategoryDialog from '../components/RemoveCategoryDialog.svelte'
  import EntryList from '../components/feeds/EntryList.svelte'
  import EntryReader from '../components/feeds/EntryReader.svelte'
  import FeedsManage from '../components/feeds/FeedsManage.svelte'
  import FeedsSide from '../components/feeds/FeedsSide.svelte'
  import ImportFeedsDialog from '../components/feeds/ImportFeedsDialog.svelte'
  import {
    FeedService,
    ItemService,
    UI,
    message,
    type CategoryNode,
    type EntryQuery,
    type EntryRow,
    type EntryView,
    type FeedSubscription,
    type FeedsHealth,
    type FeedsView,
  } from '../lib/api'
  import { showList } from '../lib/columns'
  import { debounce } from '../lib/debounce'
  import {
    feedsHref,
    feedsPlace,
    groupFeeds,
    manageHref,
    phonePane,
    playerName,
    plays,
    readLayout,
    readerShown,
    step,
    writeLayout,
    type FeedsLayout,
    type FeedsPlace,
  } from '../lib/feeds'
  import { under } from '../lib/categorytree'
  import { keepSame } from '../lib/tree'
  import { movedPath } from '../lib/treedrag'
  import { mayMove } from '../lib/foldermerge'
  import { t, tx } from '../lib/i18n.svelte'
  import { bytesBase64 } from '../lib/pdf'
  import { app, attempt, confirmDialog, go, goReplace } from '../lib/state.svelte'

  let { params = [], query = {} }: { params?: string[]; query?: Record<string, string> } = $props()

  let manage = $derived(params[0] === 'manage')
  let place = $derived(feedsPlace(manage ? {} : query))
  let view = $state<FeedsView | null>(null)
  // The local player (decision 0120): its name when videos play in it here.
  const player = $derived(
    view?.player ? playerName(app.settings?.config?.player?.command, app.settings?.config?.player?.default_command) : '',
  )
  let health = $state<FeedsHealth | null>(null)
  let emptyFolders: string[] = $state([])
  let rows: EntryRow[] = $state([])
  let next = $state('')
  let total = $state(0)
  let loaded = $state(false)
  let loadingMore = $state(false)
  let entry = $state<EntryView | null>(null)
  let error = $state('')
  let now = $state(new Date())
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  let importing = $state(false)
  let removing: { path: string; count: number } | null = $state(null)
  let refreshing = $state(false)
  let layout: FeedsLayout = $state(readLayout())
  let mode: 'reader' | 'original' = $state('reader')
  let prompt: { title: string; value: string; action: string; options?: string[]; answer: (s: string) => void } | null = $state(null)
  let listEl: HTMLElement | undefined = $state()
  let readerEl: HTMLElement | undefined = $state()
  let sentinel: HTMLElement | undefined = $state()

  // Entries read on this screen since the list was picked: they stay listed.
  let readHere = new Set<string>()

  let groups = $derived(groupFeeds(view?.feeds ?? [], emptyFolders))
  let folders = $derived(groups.map((g) => g.category).filter(Boolean))
  let feedOf = $derived(new Map<string, FeedSubscription>((view?.feeds ?? []).map((f) => [f.id, f])))
  let failing = $derived(new Set((health?.feeds ?? []).filter((h) => h.errors > 0 || h.gone).map((h) => h.feed_id)))
  // The entries stay beside it, so the feeds column hides (Ctrl+B) with or without an entry open.
  let sideShown = $derived(manage || showList(app.hiddenPanels.list, true, app.mobile))
  let sideWidth = $derived(app.columnWidths['feeds.side'])
  let listWidth = $derived(app.columnWidths['feeds.list'])
  let pane = $derived(app.mobile ? phonePane(query, manage) : '')
  let ids = $derived(rows.map((r) => r.id))
  let index = $derived(ids.indexOf(place.entry))
  let nextRow = $derived(index >= 0 ? (rows[index + 1] ?? null) : null)
  let scope = $derived(place.feed ? (feedOf.get(place.feed)?.title ?? '') : place.category || t('feeds.view.unread'))
  let showListPane = $derived(!manage && (app.mobile ? pane === 'entries' : layout !== 'reader'))
  let showReader = $derived(!manage && (app.mobile ? pane === 'entry' : readerShown(layout, !!place.entry)))
  let gridClass = $derived(manage ? 'g-manage' : layout === 'reader' ? 'g-reader' : showReader ? 'g-list' : 'g-cards')

  const to = (p: Partial<FeedsPlace>) => feedsHref({ ...place, ...p })
  const query0: EntryQuery = { feed: '', category: '', state: 'all', view: '', query: '', sort: '', since: '', until: '', before: '', limit: 0 }
  const entryQuery = (before: string, limit: number): EntryQuery => ({
    feed: place.feed,
    category: place.category,
    state: place.state,
    view: place.view,
    query: place.q,
    sort: place.sort,
    since: '',
    until: '',
    before,
    limit,
  })

  async function loadFeeds() {
    try {
      const next = await FeedService.Feeds()
      // The feeds that did not change stay the same, so the tree draws only the others.
      view = next && { ...next, feeds: keepSame(view?.feeds ?? [], next.feeds ?? []) }
      error = ''
    } catch (e) {
      error = message(e)
    }
  }

  async function loadFolders() {
    try {
      const tree = (await ItemService.CategoryTree('feed')) ?? []
      const out: string[] = []
      const walk = (ns: CategoryNode[]) => {
        for (const n of ns) {
          if (n.empty) out.push(n.path)
          walk(n.children ?? [])
        }
      }
      walk(tree)
      emptyFolders = out
    } catch {
      emptyFolders = []
    }
  }

  async function loadHealth() {
    try {
      health = await FeedService.Health()
    } catch {
      health = null
    }
  }

  /** The entries of the place; on a change of data (fresh), as many as are shown, keeping those read here. */
  async function loadEntries(fresh: boolean) {
    if (manage) return
    const want = fresh ? Math.max(50, rows.length) : 50
    try {
      const page = await FeedService.Entries(entryQuery('', want))
      let got = page?.entries ?? []
      if (fresh && place.state === 'unread' && place.view !== 'later') {
        const have = new Set(got.map((r) => r.id))
        const kept = rows.filter((r) => readHere.has(r.id) && !have.has(r.id))
        const dir = place.sort === 'oldest' ? -1 : 1
        got = [...got, ...kept].sort((a, b) => dir * (b.published.localeCompare(a.published) || b.id.localeCompare(a.id)))
      }
      rows = keepSame(rows, got)
      next = page?.next ?? ''
      total = page?.total ?? 0
      loaded = true
    } catch (e) {
      error = message(e)
    }
  }

  async function loadMore() {
    if (!next || loadingMore) return
    loadingMore = true
    try {
      const page = await FeedService.Entries(entryQuery(next, 50))
      const have = new Set(ids)
      rows = [...rows, ...(page?.entries ?? []).filter((r) => !have.has(r.id))]
      next = page?.next ?? ''
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      loadingMore = false
    }
  }

  // A new place: its entries from the top.
  let shownPlace = ''
  $effect(() => {
    const key = manage ? 'manage' : `${place.feed}|${place.category}|${place.view}|${place.state}|${place.sort}|${place.q}`
    if (key === shownPlace) return
    shownPlace = key
    readHere = new Set()
    rows = []
    next = ''
    loaded = false
    void loadEntries(false)
    listEl?.scrollTo({ top: 0 })
  })

  // The server's view of the feeds: at the start and on opening Manage feeds.
  $effect(() => {
    if (manage || !health) void loadHealth()
  })

  // Data changed (a sync, a mark here or elsewhere): counts and entries again.
  const reload = debounce(() => {
    now = new Date()
    void loadFeeds()
    void loadFolders()
    void loadEntries(true)
  }, 300)
  let firstVersion = true
  $effect(() => {
    void app.version
    if (firstVersion) {
      firstVersion = false
      void loadFeeds()
      void loadFolders()
      return
    }
    reload()
  })
  $effect(() => () => reload.cancel())

  // The entry open: loaded, scrolled to the top, marked read; shown as its feed says.
  $effect(() => {
    const id = manage ? '' : place.entry
    if (!id) {
      entry = null
      return
    }
    void openEntry(id)
  })

  /** closeReader closes the entry open: the entries take the width again. */
  function closeReader() {
    go(to({ entry: '' }))
  }

  // Reader alone: the first entry opens by itself.
  $effect(() => {
    if (!app.mobile && !manage && layout === 'reader' && !place.entry && rows.length) goReplace(to({ entry: rows[0].id }))
  })

  let openedID = ''
  async function openEntry(id: string) {
    try {
      const e = await FeedService.Entry(id)
      if (place.entry !== id) return
      entry = e
      if (e && id !== openedID) {
        openedID = id
        mode = e.open === 'original' && e.url && !app.mobile ? 'original' : 'reader'
      }
      readerEl?.scrollTo({ top: 0 })
      listEl?.querySelector(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' })
      if (e && !e.read) await setRead(id, true)
    } catch (err) {
      entry = null
      app.notify(message(err), true)
    }
  }

  async function setRead(id: string, read: boolean) {
    readHere.add(id)
    patch(id, { read })
    try {
      await FeedService.MarkEntries([id], { read })
    } catch (e) {
      patch(id, { read: !read })
      app.notify(message(e), true)
    }
  }

  async function setStarred(id: string, starred: boolean) {
    patch(id, { starred })
    if (view) view.starred = Math.max(0, view.starred + (starred ? 1 : -1))
    try {
      await FeedService.MarkEntries([id], { starred })
    } catch (e) {
      patch(id, { starred: !starred })
      app.notify(message(e), true)
    }
  }

  async function setLater(id: string, later: boolean) {
    patch(id, { later })
    try {
      await FeedService.SetLater(id, later)
      app.notify(later ? t('feeds.later.done') : t('feeds.later.removed'))
      app.changed()
    } catch (e) {
      patch(id, { later: !later })
      app.notify(message(e), true)
    }
  }

  /** play starts the entry's video or audio in the local player; the server marks it read. */
  async function play(id: string) {
    try {
      await FeedService.Play(id)
      patch(id, { read: true })
      if (entry?.id === id) entry.read = true
      app.notify(t('feeds.playing', { program: player }))
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function saveNote(id: string) {
    const it = await attempt(FeedService.SaveNote(id))
    if (!it) return
    app.changed()
    app.notify(t('feeds.saved_note', { title: it.title }))
  }

  async function saveBookmark(id: string) {
    const b = await attempt(FeedService.SaveBookmark(id))
    if (!b) return
    app.changed()
    app.notify(b.existing ? t('feeds.bookmark.exists') : t('feeds.bookmark.done'))
  }

  /** patch changes a row and the open entry at once, before the service answers. */
  function patch(id: string, p: Partial<EntryRow>) {
    const before = rows.find((r) => r.id === id) ?? (entry?.id === id ? entry : undefined)
    rows = rows.map((r) => (r.id === id ? { ...r, ...p } : r))
    if (entry?.id === id) entry = { ...entry, ...p }
    if (view && p.read !== undefined && before && before.read !== p.read) {
      const f = view.feeds?.find((x) => x.id === before.feed_id)
      if (f) {
        const d = p.read ? -1 : 1
        f.unread = Math.max(0, f.unread + d)
        if (!f.muted) view.unread = Math.max(0, view.unread + d)
      }
    }
  }

  async function markAll(q: Partial<EntryQuery>, n: number, scopeName: string) {
    const ok =
      n < 10 ||
      (await confirmDialog({
        title: t('feeds.mark_all.title', { n }),
        message: t('feeds.mark_all.message', { scope: scopeName }),
        confirm: t('feeds.mark_all'),
      }))
    if (!ok) return
    const changed = await attempt(FeedService.MarkAllRead({ ...query0, ...q }))
    if (changed === undefined) return
    rows = rows.map((r) => {
      const inRange = (!q.since || r.published >= q.since) && (!q.until || new Date(r.published) < new Date(q.until))
      if (!inRange) return r
      readHere.add(r.id)
      return { ...r, read: true }
    })
    app.changed()
    app.notify(t('feeds.marked_read', { n: changed }))
  }

  function markAllHere() {
    const n = place.feed ? (feedOf.get(place.feed)?.unread ?? 0) : place.view === 'today' ? (view?.today ?? 0) : total
    void markAll({ feed: place.feed, category: place.category, view: place.view, query: place.q }, Math.max(n, rows.filter((r) => !r.read).length), scope)
  }

  function markDay(since: string, until: string, n: number) {
    void markAll({ feed: place.feed, category: place.category, view: place.view, query: place.q, since, until }, n, scope)
  }

  async function refresh(list: string[] = []) {
    refreshing = true
    try {
      if (!list.length) await FeedService.Refresh('')
      else for (const id of list) await FeedService.Refresh(id)
      app.notify(list.length === 1 ? t('feeds.refresh.one') : t('feeds.refresh.all'))
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      setTimeout(() => (refreshing = false), 1500)
    }
  }

  async function moveFeeds(list: string[], category: string) {
    if ((await attempt(ItemService.SetMany(list, ['category=' + category]))) === undefined) return
    app.changed()
    app.notify(category ? t('feeds.moved', { n: list.length, folder: category }) : t('feeds.moved_out', { n: list.length }))
  }

  /** moveFolder renames or moves a folder with those below it. */
  async function moveFolder(from: string, dest: string): Promise<boolean> {
    if ((await attempt(ItemService.MoveCategory('feed', from, dest))) === undefined) return false
    app.changed()
    const category = movedPath(place.category, from, dest)
    if (category !== place.category) go(to({ category, entry: '' }))
    return true
  }

  async function dropFolder(from: string, dest: string) {
    if (!(await mayMove(from, dest, folders)) || !(await moveFolder(from, dest))) return
    app.notify(t('categories.moved', { from, to: dest }))
  }

  function newFolder() {
    prompt = {
      title: t('feeds.folder.new'),
      value: '',
      action: t('common.add'),
      answer: async (name) => {
        if ((await attempt(ItemService.AddCategory('feed', name))) === undefined) return
        void loadFolders()
      },
    }
  }

  function openURL(url: string) {
    if (url) UI.OpenURL(url).catch((e) => app.notify(message(e), true))
  }

  async function exportOPML() {
    try {
      const xml = await FeedService.ExportOPML()
      const name = 'feeds.opml'
      if (await UI.SaveData(name, bytesBase64(new TextEncoder().encode(xml)))) app.notify(t('feeds.export.done', { name }))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function feedMenu(x: number, y: number, id: string) {
    const f = feedOf.get(id)
    if (!f) return
    menu = {
      x,
      y,
      entries: [
        { label: t('feeds.mark_all'), icon: CheckCheck, action: () => markAll({ feed: id }, f.unread, f.title), disabled: !f.unread },
        { label: t('feeds.refresh_one'), icon: RefreshCw, action: () => refresh([id]) },
        null,
        { label: t('feeds.open_site'), icon: ExternalLink, action: () => openURL(f.site || f.url) },
        { label: t('feeds.settings'), icon: Settings, action: () => go(manageHref({ feed: id })) },
      ],
    }
  }

  function folderMenu(x: number, y: number, category: string) {
    const inside = groups.filter((g) => under(g.category, category))
    const unread = inside.reduce((n, g) => n + g.unread, 0)
    menu = {
      x,
      y,
      entries: [
        { label: t('feeds.mark_all'), icon: CheckCheck, action: () => markAll({ category }, unread, category), disabled: !unread },
        {
          label: t('feeds.folder.rename'),
          icon: Pencil,
          disabled: !category,
          action: () =>
            (prompt = {
              title: t('feeds.folder.rename'),
              value: category,
              action: t('feeds.rename'),
              options: folders,
              answer: (name) => void moveFolder(category, name),
            }),
        },
        null,
        { label: t('feeds.folder.remove'), icon: Trash, action: () => (removing = { path: category, count: inside.reduce((n, g) => n + g.feeds.length, 0) }), disabled: !category },
      ],
    }
  }

  /** removeFolder removes a folder; its feeds go to the folder above or none (no feed is deleted). */
  async function removeFolder(path: string, dest: string) {
    const n = await attempt(ItemService.RemoveCategory('feed', path, dest))
    if (n === undefined) return
    void loadFolders()
    const count = tx('count.feed', { n })
    app.notify(!n ? t('categories.removed', { path }) : dest ? t('categories.removed_into', { path, count, to: dest }) : t('categories.removed_none', { path, count }))
    if (place.category === path) go(to({ category: dest, entry: '' }))
  }

  function entryMenu(e: MouseEvent, r: EntryRow) {
    e.preventDefault()
    menu = { x: e.clientX, y: e.clientY, entries: entryEntries(r) }
  }

  function entryEntries(r: EntryRow): MenuEntry[] {
    const playing: MenuEntry[] = plays(r, !!player)
      ? [{ label: t('feeds.play', { program: player }), icon: Play, action: () => play(r.id), keys: 'P' }, null]
      : []
    return [
      ...playing,
      { label: r.read ? t('feeds.mark_unread') : t('feeds.mark_read'), icon: r.read ? CircleDot : Circle, action: () => setRead(r.id, !r.read), keys: 'M' },
      { label: r.starred ? t('feeds.unstar') : t('feeds.star'), icon: Star, action: () => setStarred(r.id, !r.starred), keys: 'S' },
      { label: r.later ? t('feeds.later.off') : t('feeds.later'), icon: Clock, action: () => setLater(r.id, !r.later), disabled: !r.url, keys: 'L' },
      null,
      { label: t('feeds.save_note'), action: () => saveNote(r.id) },
      { label: t('feeds.save_bookmark'), action: () => saveBookmark(r.id), disabled: !r.url },
      null,
      { label: t('feeds.open'), icon: ExternalLink, action: () => openURL(r.url), disabled: !r.url, keys: 'O' },
      { label: t('feeds.copy_link'), action: () => copy(r.url), disabled: !r.url },
      { label: t('feeds.settings'), icon: Settings, action: () => go(manageHref({ feed: r.feed_id })) },
    ]
  }

  function readerMore(anchor: HTMLElement) {
    if (!entry) return
    const r = anchor.getBoundingClientRect()
    menu = { x: r.right - 240, y: r.bottom + 4, entries: entryEntries(entry) }
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text)
      app.notify(t('feeds.copied'))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function move(dir: 1 | -1) {
    const id = step(ids, place.entry, dir)
    if (id) go(to({ entry: id }))
    else if (dir === 1 && next) void loadMore()
  }

  function setLayout(l: FeedsLayout) {
    layout = l
    writeLayout(l)
  }

  function onKey(e: KeyboardEvent) {
    if (manage || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || app.mobile || menu || importing || prompt || removing) return
    const el = e.target as HTMLElement
    if (el.closest('input, textarea, select, [contenteditable], [role=dialog]')) return
    const r = rows.find((x) => x.id === place.entry) ?? (entry?.id === place.entry ? entry : undefined)
    switch (e.key) {
      case 'j':
      case 'ArrowDown':
        if (e.key === 'ArrowDown' && !el.closest('.entries')) return
        move(1)
        break
      case 'k':
      case 'ArrowUp':
        if (e.key === 'ArrowUp' && !el.closest('.entries')) return
        move(-1)
        break
      case 'm':
        if (!r) return
        void setRead(r.id, !r.read)
        break
      case 's':
        if (!r) return
        void setStarred(r.id, !r.starred)
        break
      case 'l':
        if (!r?.url) return
        void setLater(r.id, !r.later)
        break
      case 'v':
        if (!r?.url) return
        mode = mode === 'original' ? 'reader' : 'original'
        break
      case 'p':
        if (!r || !plays(r, !!player)) return
        void play(r.id)
        break
      case 'o':
      case 'Enter':
        if (!r?.url || (e.key === 'Enter' && el.closest('a, button'))) return
        openURL(r.url)
        break
      case 'A':
        if (!e.shiftKey) return
        markAllHere()
        break
      default:
        return
    }
    e.preventDefault()
  }

  // More entries when the end of the list comes into view.
  $effect(() => {
    if (!sentinel || !listEl) return
    const io = new IntersectionObserver((es) => es.some((x) => x.isIntersecting) && loadMore(), { root: listEl, rootMargin: '400px' })
    io.observe(sentinel)
    return () => io.disconnect()
  })
</script>

<svelte:window onkeydown={onKey} />

<div
  class="feeds {gridClass}"
  class:noside={!sideShown}
  data-pane={pane}
  style:--side-w={sideWidth ? `${sideWidth}px` : null}
  style:--list-w={listWidth ? `${listWidth}px` : null}
>
  {#if sideShown && (!app.mobile || pane === 'feeds')}
    <FeedsSide
      {view}
      {groups}
      {place}
      {manage}
      {failing}
      {refreshing}
      onrefresh={() => refresh()}
      onadd={() => go(manageHref({ add: '' }))}
      onnewfolder={newFolder}
      onfeedmenu={feedMenu}
      onfoldermenu={folderMenu}
      onmove={moveFeeds}
      onmovefolder={dropFolder}
    />
  {/if}

  {#if manage && (!app.mobile || pane === 'manage')}
    <FeedsManage {view} {health} {folders} {query} onmove={moveFeeds} onrefresh={refresh} onimport={() => (importing = true)} onexport={exportOPML} />
  {/if}

  {#if showListPane}
    <EntryList
      {rows}
      {total}
      {place}
      {scope}
      {feedOf}
      {layout}
      {loaded}
      {loadingMore}
      {now}
      hasFeeds={!!view?.feeds?.length}
      bind:listEl
      bind:sentinel
      onlayout={setLayout}
      onmarkall={markAllHere}
      onmarkday={markDay}
      onread={setRead}
      onstar={setStarred}
      onlater={setLater}
      onmenu={entryMenu}
    />
  {/if}

  {#if showReader}
    <EntryReader
      {entry}
      {error}
      {place}
      {scope}
      {feedOf}
      position={index + 1}
      total={Math.max(total, rows.length)}
      next={nextRow}
      bind:mode
      bind:readerEl
      onhide={layout === 'reader' ? undefined : closeReader}
      {layout}
      onlayout={setLayout}
      onmove={move}
      onstar={() => entry && setStarred(entry.id, !entry.starred)}
      onlater={() => entry && setLater(entry.id, !entry.later)}
      onnote={() => entry && saveNote(entry.id)}
      onbookmark={() => entry && saveBookmark(entry.id)}
      onopen={openURL}
      onmore={readerMore}
      {player}
      onplay={() => entry && play(entry.id)}
    />
  {/if}
</div>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if importing}<ImportFeedsDialog onclose={() => (importing = false)} />{/if}
{#if removing}
  {@const r = removing}
  <RemoveCategoryDialog
    path={r.path}
    count={r.count}
    kind="feed"
    onanswer={(dest) => {
      const path = r.path // r follows removing: read it before closing
      removing = null
      if (dest !== null) void removeFolder(path, dest)
    }}
  />
{/if}
{#if prompt}
  {@const p = prompt}
  <PromptDialog
    title={p.title}
    value={p.value}
    action={p.action}
    options={p.options ?? []}
    onanswer={(text) => {
      const answer = p.answer // p follows prompt: read it before closing
      prompt = null
      if (text) answer(text)
    }}
  />
{/if}

<style>
  .feeds {
    display: grid;
    height: 100%;
    min-height: 0;
    --side: var(--side-w, 17rem);
    --list: var(--list-w, 28rem);
  }
  @media (min-width: 1600px) {
    .feeds {
      --side: var(--side-w, 19rem);
      --list: var(--list-w, 34rem);
    }
  }
  .g-list {
    grid-template-columns: var(--side) var(--list) minmax(0, 1fr);
  }
  .g-cards {
    grid-template-columns: var(--side) minmax(0, 1fr);
  }
  .g-reader,
  .g-manage {
    grid-template-columns: var(--side) minmax(0, 1fr);
  }
  .g-list.noside {
    grid-template-columns: var(--list) minmax(0, 1fr);
  }
  .g-cards.noside,
  .g-reader.noside {
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .feeds,
  :global(html.mobile) .feeds.noside {
    grid-template-columns: minmax(0, 1fr);
  }
</style>
