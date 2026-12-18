<script lang="ts">
  // The Feeds screen (decision 0117): the feeds by category with their
  // unread counts, the entries of the one picked (or of a category, or of
  // all), newest first, and the entry open, rendered from its sanitised
  // HTML. The server reads the feeds (decision 0116); this screen reads what
  // synced, and changes only the read and starred state. Opening an entry
  // marks it read; entries read here stay in the unread list until another
  // feed is picked, so the list does not jump while reading. The phone
  // shows one pane at a time.
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import CheckCheck from '@lucide/svelte/icons/check-check'
  import Circle from '@lucide/svelte/icons/circle'
  import CircleDot from '@lucide/svelte/icons/circle-dot'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Inbox from '@lucide/svelte/icons/inbox'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Rss from '@lucide/svelte/icons/rss'
  import Star from '@lucide/svelte/icons/star'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Splitter from '../components/Splitter.svelte'
  import AddFeedDialog from '../components/feeds/AddFeedDialog.svelte'
  import ImportFeedsDialog from '../components/feeds/ImportFeedsDialog.svelte'
  import CountPill from '../components/ui/CountPill.svelte'
  import EmptyState from '../components/ui/EmptyState.svelte'
  import Favicon from '../components/ui/Favicon.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import { FeedService, UI, message, type EntryRow, type EntryView, type FeedSubscription, type FeedsView } from '../lib/api'
  import { humanSize } from '../lib/attach'
  import { showList } from '../lib/columns'
  import { debounce } from '../lib/debounce'
  import { age, feedsHref, feedsPlace, groupFeeds, phonePane, step, youTubeID, type EntryState, type FeedsPlace } from '../lib/feeds'
  import { locale, t } from '../lib/i18n.svelte'
  import { bytesBase64 } from '../lib/pdf'
  import { itemHref } from '../lib/route'
  import { app, attempt, confirmDialog, go } from '../lib/state.svelte'

  let { query = {} }: { query?: Record<string, string> } = $props()

  let place = $derived(feedsPlace(query))
  let view = $state<FeedsView | null>(null)
  let rows: EntryRow[] = $state([])
  let next = $state('')
  let loadingMore = $state(false)
  let entry = $state<EntryView | null>(null)
  let error = $state('')
  let now = $state(new Date())
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  let adding = $state(false)
  let importing = $state(false)
  let refreshing = $state(false)
  let listEl: HTMLElement | undefined = $state()
  let readerEl: HTMLElement | undefined = $state()
  let sentinel: HTMLElement | undefined = $state()
  let moreEl: HTMLElement | undefined = $state()

  // Entries read on this screen since the list was picked: they stay listed.
  let readHere = new Set<string>()

  let groups = $derived(groupFeeds(view?.feeds ?? []))
  let feedOf = $derived(new Map<string, FeedSubscription>((view?.feeds ?? []).map((f) => [f.id, f])))
  let browsers = $derived(!!app.settings?.platform?.browsers)
  let sideShown = $derived(showList(app.hiddenPanels.list, !!place.entry, app.mobile))
  let sideWidth = $derived(app.columnWidths['feeds.side'])
  let listWidth = $derived(app.columnWidths['feeds.list'])
  let pane = $derived(app.mobile ? phonePane(query) : '')
  let ids = $derived(rows.map((r) => r.id))
  let scope = $derived(place.feed ? (feedOf.get(place.feed)?.title ?? '') : place.category || t('feeds.all'))
  let scopeUnread = $derived.by(() => {
    if (place.feed) return feedOf.get(place.feed)?.unread ?? 0
    if (place.category) return groups.filter((g) => inCategory(g.category, place.category)).reduce((n, g) => n + g.unread, 0)
    return view?.unread ?? 0
  })
  const states = $derived([
    { id: 'unread', label: t('feeds.show.unread') },
    { id: 'all', label: t('feeds.show.all') },
    { id: 'starred', label: t('feeds.show.starred') },
  ])

  const inCategory = (c: string, of: string) => c.toLowerCase() === of.toLowerCase() || c.toLowerCase().startsWith(of.toLowerCase() + ' / ')
  const to = (p: Partial<FeedsPlace>) => feedsHref({ ...place, ...p })
  /** A place in the list: a feed or category picked keeps the state shown, not the entry. */
  const pick = (p: Partial<FeedsPlace>) => feedsHref({ feed: '', category: '', state: place.state, ...p })

  async function loadFeeds() {
    try {
      view = await FeedService.Feeds()
      error = ''
    } catch (e) {
      error = message(e)
    }
  }

  /** The entries of the place; on a change of data (fresh), as many as are shown, keeping those read here. */
  async function loadEntries(fresh: boolean) {
    const want = fresh ? Math.max(50, rows.length) : 50
    try {
      const page = await FeedService.Entries({ feed: place.feed, category: place.category, state: place.state, before: '', limit: want })
      let got = page?.entries ?? []
      if (fresh && place.state === 'unread') {
        const have = new Set(got.map((r) => r.id))
        const kept = rows.filter((r) => readHere.has(r.id) && !have.has(r.id))
        got = [...got, ...kept].sort((a, b) => b.published.localeCompare(a.published) || b.id.localeCompare(a.id))
      }
      rows = got
      next = page?.next ?? ''
    } catch (e) {
      error = message(e)
    }
  }

  async function loadMore() {
    if (!next || loadingMore) return
    loadingMore = true
    try {
      const page = await FeedService.Entries({ feed: place.feed, category: place.category, state: place.state, before: next, limit: 50 })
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
    const key = `${place.feed}|${place.category}|${place.state}`
    if (key === shownPlace) return
    shownPlace = key
    readHere = new Set()
    rows = []
    next = ''
    void loadEntries(false)
    void loadFeeds()
    listEl?.scrollTo({ top: 0 })
  })

  // Data changed (a sync, a mark here or elsewhere): counts and entries again.
  const reload = debounce(() => {
    now = new Date()
    void loadFeeds()
    void loadEntries(true)
  }, 300)
  let firstVersion = true
  $effect(() => {
    void app.version
    if (firstVersion) {
      firstVersion = false
      void loadFeeds()
      return
    }
    reload()
  })
  $effect(() => () => reload.cancel())

  // The entry open: loaded, scrolled to the top, marked read.
  $effect(() => {
    const id = place.entry
    if (!id) {
      entry = null
      return
    }
    void openEntry(id)
  })

  async function openEntry(id: string) {
    try {
      const e = await FeedService.Entry(id)
      if (place.entry !== id) return
      entry = e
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
    try {
      await FeedService.MarkEntries([id], { starred })
    } catch (e) {
      patch(id, { starred: !starred })
      app.notify(message(e), true)
    }
  }

  /** patch changes a row and the open entry at once, before the service answers. */
  function patch(id: string, p: Partial<EntryRow>) {
    rows = rows.map((r) => (r.id === id ? { ...r, ...p } : r))
    if (entry?.id === id) entry = { ...entry, ...p }
    if (view && p.read !== undefined) {
      const row = rows.find((r) => r.id === id)
      const f = row && view.feeds?.find((x) => x.id === row.feed_id)
      if (f) {
        const d = p.read ? -1 : 1
        f.unread = Math.max(0, f.unread + d)
        view.unread = Math.max(0, view.unread + d)
      }
    }
  }

  async function markAllRead() {
    const n = scopeUnread
    if (!n) return
    const ok =
      n < 10 ||
      (await confirmDialog({
        title: t('feeds.mark_all.title', { n }),
        message: t('feeds.mark_all.message', { scope }),
        confirm: t('feeds.mark_all'),
      }))
    if (!ok) return
    const changed = await attempt(FeedService.MarkAllRead({ feed: place.feed, category: place.category, state: 'all', before: '', limit: 0 }))
    if (changed !== undefined) {
      for (const r of rows) readHere.add(r.id)
      rows = rows.map((r) => ({ ...r, read: true }))
      app.notify(t('feeds.marked_read', { n: changed }))
    }
  }

  async function refresh(id = '') {
    refreshing = true
    try {
      await FeedService.Refresh(id)
      app.notify(id ? t('feeds.refresh.one') : t('feeds.refresh.all'))
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      setTimeout(() => (refreshing = false), 1500)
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

  /** The menu of the feeds' header: OPML in and out, on the desktop. */
  function sideMenu() {
    if (!moreEl) return
    const r = moreEl.getBoundingClientRect()
    menu = {
      x: r.right - 220,
      y: r.bottom + 4,
      entries: [
        { label: t('feeds.import'), action: () => (importing = true) },
        { label: t('feeds.export'), action: exportOPML },
      ],
    }
  }

  function feedMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    const f = feedOf.get(id)
    if (!f) return
    menu = {
      x: e.clientX,
      y: e.clientY,
      entries: [
        { label: t('feeds.mark_all'), icon: CheckCheck, action: () => markFeedRead(id), disabled: !f.unread },
        { label: t('feeds.refresh_one'), icon: RefreshCw, action: () => refresh(id) },
        null,
        { label: t('feeds.open_site'), icon: ExternalLink, action: () => openURL(f.site || f.url) },
        { label: t('feeds.edit'), action: () => go(itemHref('feed', id)) },
      ],
    }
  }

  async function markFeedRead(id: string) {
    const changed = await attempt(FeedService.MarkAllRead({ feed: id, category: '', state: 'all', before: '', limit: 0 }))
    if (changed !== undefined) {
      rows = rows.map((r) => (r.feed_id === id ? { ...r, read: true } : r))
      app.notify(t('feeds.marked_read', { n: changed }))
    }
  }

  function entryMenu(e: MouseEvent, r: EntryRow) {
    e.preventDefault()
    menu = {
      x: e.clientX,
      y: e.clientY,
      entries: [
        { label: r.read ? t('feeds.mark_unread') : t('feeds.mark_read'), icon: r.read ? CircleDot : Circle, action: () => setRead(r.id, !r.read), keys: 'M' },
        { label: r.starred ? t('feeds.unstar') : t('feeds.star'), icon: Star, action: () => setStarred(r.id, !r.starred), keys: 'S' },
        null,
        { label: t('feeds.open'), icon: ExternalLink, action: () => openURL(r.url), disabled: !r.url, keys: 'O' },
        { label: t('feeds.copy_link'), action: () => copy(r.url), disabled: !r.url },
      ],
    }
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

  function onKey(e: KeyboardEvent) {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || app.mobile || menu || adding || importing) return
    const el = e.target as HTMLElement
    if (el.closest('input, textarea, select, [contenteditable], [role=dialog]')) return
    const r = rows.find((x) => x.id === place.entry)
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
      case 'o':
      case 'Enter':
        if (!r?.url || (e.key === 'Enter' && el.closest('a, button'))) return
        openURL(r.url)
        break
      case 'A':
        if (!e.shiftKey) return
        void markAllRead()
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

  const ageLabels = $derived({ now: t('feeds.age.now'), min: t('feeds.age.min'), h: t('feeds.age.h') })
  const longDate = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'full', timeStyle: 'short' }))
  const thumb = (r: { url: string; image: string }) => r.image || (youTubeID(r.url) ? `https://i.ytimg.com/vi/${youTubeID(r.url)}/mqdefault.jpg` : '')
</script>

<svelte:window onkeydown={onKey} />

<div
  class="feeds"
  class:open={!!place.entry}
  class:noside={!sideShown}
  data-pane={pane}
  style:--side-w={sideWidth ? `${sideWidth}px` : null}
  style:--list-w={listWidth ? `${listWidth}px` : null}
>
  {#if sideShown && (!app.mobile || pane === 'feeds')}
    <nav class="side" aria-label={t('feeds.title')}>
      {#if !app.mobile}<Splitter column="feeds.side" label={t('feeds.resize')} />{/if}
      <header class="head">
        <h1>{t('feeds.title')}</h1>
        <span class="spacer"></span>
        <IconButton icon={RefreshCw} label={t('feeds.refresh')} busy={refreshing} onclick={() => refresh()} flat />
        {#if browsers}<span class="anchor" bind:this={moreEl}><IconButton icon={Ellipsis} label={t('feeds.more')} onclick={sideMenu} flat /></span>{/if}
        <IconButton kind="primary" icon={Plus} label={t('feeds.add')} onclick={() => (adding = true)} />
      </header>
      <ul class="flist">
        <li class:selected={!place.feed && !place.category && place.state !== 'starred'}>
          <a href={pick({ state: place.state === 'starred' ? 'unread' : place.state })}>
            <Inbox size={16} /><span class="name">{t('feeds.all')}</span><CountPill n={view?.unread ?? 0} hideZero />
          </a>
        </li>
        <li class:selected={!place.feed && !place.category && place.state === 'starred'}>
          <a href={pick({ state: 'starred' })}>
            <Star size={16} /><span class="name">{t('feeds.show.starred')}</span><CountPill n={view?.starred ?? 0} hideZero />
          </a>
        </li>
        {#each groups as g (g.category)}
          {#if g.category}
            <li class="cat" class:selected={place.category === g.category}>
              <a href={pick({ category: g.category })}>
                <span class="name">{g.category}</span><CountPill n={g.unread} hideZero />
              </a>
            </li>
          {:else}
            <li class="gap" aria-hidden="true"></li>
          {/if}
          {#each g.feeds as f (f.id)}
            <li class="feed" class:selected={place.feed === f.id} class:indent={!!g.category}>
              <a href={pick({ feed: f.id })} oncontextmenu={(e) => feedMenu(e, f.id)} title={f.url}>
                <Favicon url={f.site || f.url} />
                <span class="name" class:has={f.unread > 0}>{f.title}</span>
                <CountPill n={f.unread} hideZero />
              </a>
            </li>
          {/each}
        {/each}
      </ul>
      {#if view && !view.feeds?.length}
        <EmptyState title={t('feeds.none')} hint={t('feeds.none.hint')} icon={Rss}>
          <button class="primary" onclick={() => (adding = true)}><Plus size={16} />{t('feeds.add')}</button>
        </EmptyState>
      {/if}
    </nav>
  {/if}

  {#if !app.mobile || pane === 'entries'}
    <section class="list" aria-label={scope}>
      {#if !app.mobile}<Splitter column="feeds.list" label={t('feeds.resize')} />{/if}
      <header class="head">
        {#if app.mobile}<a class="back" href={feedsHref({})} aria-label={t('feeds.title')}><ChevronLeft size={20} /></a>{/if}
        <h2 title={scope}>{place.state === 'starred' && !place.feed && !place.category ? t('feeds.show.starred') : scope}</h2>
        <span class="spacer"></span>
        {#if place.state !== 'starred'}
          <IconButton icon={CheckCheck} label={t('feeds.mark_all')} disabled={!scopeUnread} onclick={markAllRead} flat />
        {/if}
      </header>
      <div class="states">
        <Segmented options={states} value={place.state} label={t('feeds.show')} stretch onchange={(id) => go(pick({ feed: place.feed, category: place.category, state: id as EntryState }))} />
      </div>
      <ul class="entries" bind:this={listEl}>
        {#each rows as r (r.id)}
          <li class:selected={r.id === place.entry} class:read={r.read} data-id={r.id}>
            <a href={to({ entry: r.id })} oncontextmenu={(e) => entryMenu(e, r)}>
              <span class="meta">
                <span class="dot" class:on={!r.read} aria-label={r.read ? '' : t('feeds.unread')}></span>
                <Favicon url={feedOf.get(r.feed_id)?.site || r.url} size={14} />
                <span class="feedname">{r.feed}</span>
                {#if r.starred}<span class="star"><Star size={12} /></span>{/if}
                <time datetime={r.published}>{age(r.published, now, locale(), ageLabels)}</time>
              </span>
              <span class="body">
                <span class="text">
                  <strong class="title">{r.title || t('feeds.untitled')}</strong>
                  {#if r.excerpt}<span class="excerpt">{r.excerpt}</span>{/if}
                </span>
                {#if thumb(r)}<img class="thumb" src={thumb(r)} alt="" loading="lazy" referrerpolicy="no-referrer" />{/if}
              </span>
            </a>
          </li>
        {:else}
          {#if view}
            <li class="none">
              <EmptyState
                title={place.state === 'unread' ? t('feeds.caught_up') : t('feeds.no_entries')}
                hint={view.feeds?.length ? (place.state === 'unread' ? t('feeds.caught_up.hint') : t('feeds.no_entries.hint')) : ''}
                icon={place.state === 'starred' ? Star : CheckCheck}
              />
            </li>
          {/if}
        {/each}
        <li class="sentinel" bind:this={sentinel} aria-hidden="true">{#if loadingMore}{t('common.loading')}{/if}</li>
      </ul>
    </section>
  {/if}

  {#if !app.mobile || pane === 'entry'}
    <article class="reader" bind:this={readerEl}>
      {#if app.mobile}<a class="back" href={to({ entry: '' })}><ChevronLeft size={20} />{scope}</a>{/if}
      {#if error}
        <p class="error">{error}</p>
      {:else if entry}
        <header class="rhead">
          <div class="tools">
            {#if !app.mobile}<PanelToggles panels={['list']} />{/if}
            <span class="spacer"></span>
            <IconButton icon={entry.read ? CircleDot : Circle} label={entry.read ? t('feeds.mark_unread') : t('feeds.mark_read')} onclick={() => entry && setRead(entry.id, !entry.read)} flat />
            <IconButton icon={Star} label={entry.starred ? t('feeds.unstar') : t('feeds.star')} pressed={entry.starred} onclick={() => entry && setStarred(entry.id, !entry.starred)} flat />
            <IconButton icon={ExternalLink} label={t('feeds.open')} disabled={!entry.url} onclick={() => entry && openURL(entry.url)} flat />
          </div>
          <p class="byline">
            <Favicon url={feedOf.get(entry.feed_id)?.site || entry.url} size={14} />
            <a href={pick({ feed: entry.feed_id })}>{entry.feed}</a>
            {#if entry.author && entry.author !== entry.feed}<span>· {entry.author}</span>{/if}
          </p>
          <h1>
            {#if entry.url}
              <a href={entry.url} onclick={(e) => (e.preventDefault(), entry && openURL(entry.url))}>{entry.title || t('feeds.untitled')}</a>
            {:else}{entry.title || t('feeds.untitled')}{/if}
          </h1>
          <time class="muted" datetime={entry.published}>{longDate.format(new Date(entry.published))}</time>
        </header>
        {#if youTubeID(entry.url)}
          <button class="video" onclick={() => entry && openURL(entry.url)} aria-label={t('feeds.watch')}>
            <img src={thumb(entry)} alt="" referrerpolicy="no-referrer" />
            <span class="play">▶</span>
          </button>
        {:else if entry.image && !entry.html.includes('<img')}
          <img class="lead" src={entry.image} alt="" loading="lazy" referrerpolicy="no-referrer" />
        {/if}
        {#if entry.enclosure}
          <p class="enclosure">
            <Paperclip size={14} />
            <a href={entry.enclosure.url} onclick={(e) => (e.preventDefault(), entry?.enclosure && openURL(entry.enclosure.url))}>
              {t('feeds.attached', { type: entry.enclosure.type || '?' })}{#if entry.enclosure.length}{' · ' + humanSize(entry.enclosure.length)}{/if}
            </a>
          </p>
        {/if}
        {#if entry.html}
          <div class="content"><Markdown html={entry.html} embeds={false} /></div>
        {:else}
          <p class="muted">{t('feeds.no_text')}</p>
        {/if}
        {#if entry.url}
          <p class="more"><button onclick={() => entry && openURL(entry.url)}><ExternalLink size={14} />{t('feeds.read_on_site')}</button></p>
        {/if}
      {:else if !app.mobile}
        <div class="placeholder">
          <EmptyState title={t('feeds.pick')} hint={t('feeds.keys')} icon={Rss} />
        </div>
      {/if}
    </article>
  {/if}
</div>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if adding}<AddFeedDialog onclose={() => (adding = false)} onadded={(id) => go(pick({ feed: id }))} />{/if}
{#if importing}<ImportFeedsDialog onclose={() => (importing = false)} />{/if}

<style>
  .feeds {
    display: grid;
    grid-template-columns: var(--side-w, 17rem) var(--list-w, 26rem) minmax(0, 1fr);
    height: 100%;
    min-height: 0;
  }
  .feeds.noside {
    grid-template-columns: var(--list-w, 26rem) minmax(0, 1fr);
  }
  @media (min-width: 1600px) {
    .feeds {
      grid-template-columns: var(--side-w, 19rem) var(--list-w, 30rem) minmax(0, 1fr);
    }
    .feeds.noside {
      grid-template-columns: var(--list-w, 30rem) minmax(0, 1fr);
    }
  }
  :global(html.mobile) .feeds,
  :global(html.mobile) .feeds.noside {
    grid-template-columns: minmax(0, 1fr);
  }

  .side,
  .list {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    border-right: 1px solid var(--border);
    background: var(--pane);
  }
  .list {
    background: var(--bg);
  }
  :global(html.mobile) .side,
  :global(html.mobile) .list {
    border-right: none;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 1.1rem 1rem 0.6rem;
    min-width: 0;
  }
  .head h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  .head h2 {
    margin: 0;
    font-size: var(--text-lg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  :global(html.mobile) .head h1 {
    font-size: 1.25rem;
  }
  .spacer {
    flex: 1;
  }
  .anchor {
    display: inline-flex;
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    color: var(--fg-muted);
    text-decoration: none;
  }

  /* ── The feeds ── */
  .flist {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 0.2rem 0.5rem 1rem;
  }
  .flist a {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.35rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
    min-width: 0;
  }
  .flist a:hover {
    background: var(--bg-hover);
  }
  .flist li.selected > a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .flist .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .flist .feed .name:not(.has) {
    color: var(--fg-muted);
  }
  .flist .cat {
    margin-top: 0.6rem;
  }
  .flist .cat a {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    font-weight: 600;
    text-transform: none;
  }
  .flist .indent a {
    padding-left: 1.1rem;
  }
  .flist .gap {
    height: 0.4rem;
  }

  /* ── The entries ── */
  .states {
    padding: 0 1rem 0.6rem;
    border-bottom: 1px solid var(--border);
  }
  .entries {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .entries li:not(.none, .sentinel) {
    border-bottom: 1px solid var(--border);
  }
  .entries a {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    padding: 0.7rem 1rem 0.75rem;
    color: var(--fg);
    text-decoration: none;
  }
  .entries a:hover {
    background: var(--bg-hover);
  }
  .entries li.selected > a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: var(--text-sm);
    color: var(--fg-faint);
    min-width: 0;
  }
  .dot {
    flex: none;
    width: 0.45rem;
    height: 0.45rem;
    border-radius: 50%;
  }
  .dot.on {
    background: var(--accent);
  }
  .feedname {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .star {
    display: inline-flex;
    color: var(--warn);
  }
  time {
    flex: none;
    font-variant-numeric: tabular-nums;
  }
  .body {
    display: flex;
    gap: 0.75rem;
    min-width: 0;
  }
  .text {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    flex: 1;
    min-width: 0;
  }
  .title {
    font-weight: 600;
    line-height: 1.3;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .excerpt {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    line-height: 1.4;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  li.read .title {
    font-weight: 500;
    color: var(--fg-muted);
  }
  .thumb {
    flex: none;
    width: 5.5rem;
    height: 3.6rem;
    object-fit: cover;
    border-radius: var(--radius);
    background: var(--control);
  }
  .sentinel {
    padding: 1rem;
    text-align: center;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }

  /* ── The entry ── */
  .reader {
    min-width: 0;
    min-height: 0;
    overflow-y: auto;
    padding: 1rem 2.5rem 3rem;
  }
  :global(html.mobile) .reader {
    padding: 0.75rem 1rem 2rem;
  }
  .rhead,
  .content,
  .reader > .lead,
  .reader > .video,
  .enclosure,
  .more {
    max-width: 46rem;
    margin-left: auto;
    margin-right: auto;
  }
  .tools {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    margin-bottom: 1rem;
  }
  .byline {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0 0 0.4rem;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .byline a {
    color: inherit;
  }
  .rhead h1 {
    margin: 0 0 0.3rem;
    font-size: 1.75rem;
    line-height: 1.25;
  }
  :global(html.mobile) .rhead h1 {
    font-size: 1.35rem;
  }
  .rhead h1 a {
    color: var(--fg);
    text-decoration: none;
  }
  .rhead h1 a:hover {
    color: var(--accent);
  }
  .rhead time {
    display: block;
    margin-bottom: 1.5rem;
    font-size: var(--text-sm);
  }
  .lead {
    display: block;
    width: 100%;
    max-height: 26rem;
    object-fit: cover;
    border-radius: var(--radius);
    margin-bottom: 1.5rem;
  }
  .video {
    position: relative;
    display: block;
    width: 100%;
    padding: 0;
    margin-bottom: 1.5rem;
    border: none;
    border-radius: var(--radius);
    overflow: hidden;
    background: #000;
    cursor: pointer;
  }
  .video img {
    display: block;
    width: 100%;
    aspect-ratio: 16 / 9;
    object-fit: cover;
    opacity: 0.9;
  }
  .video .play {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #fff;
    font-size: 3rem;
    text-shadow: 0 0 1rem rgb(0 0 0 / 0.6);
  }
  .enclosure {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: var(--text-sm);
  }
  .content {
    font-size: 1.05rem;
    line-height: 1.65;
  }
  .content :global(img) {
    max-width: 100%;
    height: auto;
    border-radius: var(--radius);
  }
  .content :global(pre) {
    overflow-x: auto;
  }
  .content :global(table) {
    display: block;
    overflow-x: auto;
  }
  .more {
    margin-top: 2rem;
  }
  .more button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
  }
  .placeholder {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 100%;
  }
</style>
