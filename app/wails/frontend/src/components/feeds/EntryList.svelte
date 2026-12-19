<script lang="ts">
  // The entries of the Feeds screen (decision 0118): a title with the
  // count, the layout (list, cards, reader alone) and Mark all read; the
  // Unread / All / Starred pills, sort and search; then the entries by
  // day, each day with its own Mark read. A dot marks an unread entry;
  // hovering one offers star, read later and mark read; a picture and a
  // paywall mark sit in the row. Pages of 50 load as the list scrolls.
  import ArrowDownUp from '@lucide/svelte/icons/arrow-down-up'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import CheckCheck from '@lucide/svelte/icons/check-check'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Circle from '@lucide/svelte/icons/circle'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Clock from '@lucide/svelte/icons/clock'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import List from '@lucide/svelte/icons/list'
  import PanelRightOpen from '@lucide/svelte/icons/panel-right-open'
  import Search from '@lucide/svelte/icons/search'
  import Star from '@lucide/svelte/icons/star'
  import X from '@lucide/svelte/icons/x'
  import IconButton from '../IconButton.svelte'
  import PanelToggles from '../PanelToggles.svelte'
  import Splitter from '../Splitter.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import type { EntryRow, FeedSubscription } from '../../lib/api'
  import { dayGroups, feedsHref, paywalled, rowTime, youTubeID, type EntryState, type FeedsLayout, type FeedsPlace } from '../../lib/feeds'
  import { locale, t } from '../../lib/i18n.svelte'
  import { app, go } from '../../lib/state.svelte'

  let {
    rows,
    total,
    place,
    scope,
    feedOf,
    layout,
    loaded,
    loadingMore,
    hasFeeds,
    now,
    readerOpen = true,
    listEl = $bindable(),
    sentinel = $bindable(),
    onlayout,
    onmarkall,
    onmarkday,
    onread,
    onstar,
    onlater,
    onmenu,
    onreader = () => {},
  }: {
    rows: EntryRow[]
    total: number
    place: FeedsPlace
    scope: string
    feedOf: Map<string, FeedSubscription>
    layout: FeedsLayout
    loaded: boolean
    loadingMore: boolean
    hasFeeds: boolean
    now: Date
    /** the reader column is on screen (else the list offers to show it) */
    readerOpen?: boolean
    listEl?: HTMLElement
    sentinel?: HTMLElement
    onlayout: (l: FeedsLayout) => void
    onmarkall: () => void
    onmarkday: (since: string, until: string, n: number) => void
    onread: (id: string, read: boolean) => void
    onstar: (id: string, starred: boolean) => void
    onlater: (id: string, later: boolean) => void
    onmenu: (e: MouseEvent, r: EntryRow) => void
    onreader?: () => void
  } = $props()

  // svelte-ignore state_referenced_locally
  let searching = $state(!!place.q)
  // svelte-ignore state_referenced_locally
  let query = $state(place.q)
  let searchEl: HTMLInputElement | undefined = $state()
  let timer: ReturnType<typeof setTimeout> | undefined

  $effect(() => {
    if (place.q !== query && document.activeElement !== searchEl) query = place.q
  })

  const states = $derived([
    { id: 'unread', label: t('feeds.show.unread') },
    { id: 'all', label: t('feeds.show.all') },
    { id: 'starred', label: t('feeds.show.starred') },
  ])
  const layouts = $derived([
    { id: 'list', label: t('feeds.layout.list'), icon: List, iconOnly: true },
    { id: 'cards', label: t('feeds.layout.cards'), icon: LayoutGrid, iconOnly: true },
    { id: 'reader', label: t('feeds.layout.reader'), icon: BookOpen, iconOnly: true },
  ])
  const days = $derived(dayGroups(rows, now, locale(), { today: t('feeds.day.today'), yesterday: t('feeds.day.yesterday') }))
  const to = (p: Partial<FeedsPlace>) => feedsHref({ ...place, ...p })
  const thumb = (r: EntryRow) => r.image || (youTubeID(r.url) ? `https://i.ytimg.com/vi/${youTubeID(r.url)}/mqdefault.jpg` : '')

  function search(v: string) {
    query = v
    clearTimeout(timer)
    timer = setTimeout(() => go(to({ q: v.trim(), entry: '' })), 250)
  }

  function toggleSearch() {
    if (searching) {
      searching = false
      if (place.q) go(to({ q: '', entry: '' }))
      query = ''
      return
    }
    searching = true
    queueMicrotask(() => searchEl?.focus())
  }

  function searchKeys(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      toggleSearch()
    }
  }

  const title = $derived(
    place.view === 'today'
      ? t('feeds.view.today')
      : place.view === 'later'
        ? t('feeds.view.later')
        : place.state === 'starred' && !place.feed && !place.category
          ? t('feeds.show.starred')
          : !place.feed && !place.category
            ? t('feeds.view.unread')
            : scope,
  )
</script>

<section class="list" class:cards={layout === 'cards'} aria-label={title}>
  {#if !app.mobile}<Splitter column="feeds.list" label={t('feeds.resize')} />{/if}
  <header class="head">
    {#if app.mobile}<a class="back" href={feedsHref({})} aria-label={t('feeds.title')}><ChevronLeft size={20} /></a>{/if}
    <h2 title={title}>{title}</h2>
    <span class="count">{total}</span>
    <span class="spacer"></span>
    {#if !app.mobile}
      <Segmented options={layouts} value={layout} label={t('feeds.layout')} onchange={(id) => onlayout(id as FeedsLayout)} />
      <!-- the feeds column hides only while an entry is open beside the list (decision 0060) -->
      {#if place.entry}<PanelToggles panels={['list']} />{/if}
      <!-- the reader hidden: its button is here, the reader's own bar being gone -->
      {#if layout === 'list' && !readerOpen}
        <IconButton icon={PanelRightOpen} label={t('feeds.reader.show')} onclick={onreader} />
      {/if}
    {/if}
    {#if place.state !== 'starred' && place.view !== 'later'}
      <IconButton icon={CheckCheck} label={t('feeds.mark_all')} onclick={onmarkall} flat />
    {/if}
  </header>
  <div class="tools">
    {#if place.view !== 'later'}
      <div class="pills" role="radiogroup" aria-label={t('feeds.show')}>
        {#each states as s (s.id)}
          <button
            role="radio"
            aria-checked={place.state === s.id}
            class:on={place.state === s.id}
            onclick={() => go(to({ state: s.id as EntryState, entry: '' }))}>{s.label}</button
          >
        {/each}
      </div>
    {/if}
    <span class="spacer"></span>
    <IconButton
      icon={ArrowDownUp}
      label={place.sort === 'oldest' ? t('feeds.sort.oldest') : t('feeds.sort.newest')}
      pressed={place.sort === 'oldest'}
      onclick={() => go(to({ sort: place.sort === 'oldest' ? 'newest' : 'oldest', entry: '' }))}
      size={16}
      flat
    />
    <IconButton icon={searching ? X : Search} label={searching ? t('feeds.search.close') : t('feeds.search')} onclick={toggleSearch} size={16} flat />
  </div>
  {#if searching}
    <div class="search">
      <Search size={14} />
      <input
        bind:this={searchEl}
        value={query}
        oninput={(e) => search(e.currentTarget.value)}
        onkeydown={searchKeys}
        placeholder={t('feeds.search.placeholder')}
        aria-label={t('feeds.search')}
        spellcheck="false"
      />
    </div>
  {/if}

  <div class="entries" bind:this={listEl}>
    {#each days as d (d.key)}
      {@const unread = d.rows.filter((r) => !r.read).length}
      <div class="day">
        <span>{d.label}</span>
        {#if unread && place.view !== 'later'}
          <button class="link" onclick={() => onmarkday(d.since, d.until, unread)}>{t('feeds.mark_read')}</button>
        {/if}
      </div>
      <ul>
        {#each d.rows as r (r.id)}
          {@const pic = thumb(r)}
          <li class:selected={r.id === place.entry} class:read={r.read} data-id={r.id}>
            <a href={to({ entry: r.id })} oncontextmenu={(e) => onmenu(e, r)}>
              {#if layout === 'cards' && pic}<img class="cover" src={pic} alt="" loading="lazy" referrerpolicy="no-referrer" />{/if}
              <span class="meta">
                <span class="dot" class:on={!r.read} aria-label={r.read ? '' : t('feeds.unread')}></span>
                <Favicon url={feedOf.get(r.feed_id)?.site || r.url} size={14} />
                <span class="feedname">{r.feed}</span>
                {#if r.starred}<span class="star"><Star size={12} /></span>{/if}
                {#if r.later}<span class="later"><Clock size={12} /></span>{/if}
                <time datetime={r.published}>{rowTime(r.published, now, locale())}</time>
              </span>
              <span class="body">
                <span class="text">
                  <strong class="title">{r.title || t('feeds.untitled')}</strong>
                  {#if r.excerpt}<span class="excerpt">{r.excerpt}</span>{/if}
                  {#if paywalled(r.title)}<span class="paywall">{t('feeds.paywall')}</span>{/if}
                </span>
                {#if pic && layout !== 'cards'}<img class="thumb" src={pic} alt="" loading="lazy" referrerpolicy="no-referrer" />{/if}
              </span>
            </a>
            {#if !app.mobile}
              <span class="hover">
                <IconButton icon={Star} label={r.starred ? t('feeds.unstar') : t('feeds.star')} pressed={r.starred} onclick={() => onstar(r.id, !r.starred)} size={15} flat />
                {#if r.url}
                  <IconButton icon={Clock} label={r.later ? t('feeds.later.off') : t('feeds.later')} pressed={r.later} onclick={() => onlater(r.id, !r.later)} size={15} flat />
                {/if}
                <IconButton
                  icon={r.read ? Circle : CircleCheck}
                  label={r.read ? t('feeds.mark_unread') : t('feeds.mark_read')}
                  onclick={() => onread(r.id, !r.read)}
                  size={15}
                  flat
                />
              </span>
            {/if}
          </li>
        {/each}
      </ul>
    {:else}
      {#if loaded}
        <div class="none">
          <EmptyState
            title={place.q ? t('feeds.search.none') : place.state === 'unread' && !place.view ? t('feeds.caught_up') : t('feeds.no_entries')}
            hint={!hasFeeds || place.q ? '' : place.state === 'unread' && !place.view ? t('feeds.caught_up.hint') : place.view === 'later' ? t('feeds.later.hint') : t('feeds.no_entries.hint')}
            icon={place.state === 'starred' ? Star : place.view === 'later' ? Clock : CheckCheck}
          />
        </div>
      {/if}
    {/each}
    <div class="sentinel" bind:this={sentinel} aria-hidden="true">{#if loadingMore}{t('common.loading')}{/if}</div>
  </div>
  {#if !app.mobile}
    <footer class="keys">{t('feeds.keys.hint')}</footer>
  {/if}
</section>

<style>
  .list {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    border-right: 1px solid var(--border);
    background: var(--bg);
  }
  :global(html.mobile) .list {
    border-right: none;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 1.1rem 1rem 0.5rem;
    min-width: 0;
  }
  .head h2 {
    margin: 0;
    font-size: var(--text-xl);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .count {
    color: var(--fg-faint);
    font-variant-numeric: tabular-nums;
  }
  .back {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .spacer {
    flex: 1;
  }
  .tools {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0 1rem 0.6rem;
    border-bottom: 1px solid var(--border);
  }
  .pills {
    display: flex;
    gap: 0.35rem;
  }
  .pills button {
    padding: 0.25rem 0.8rem;
    border: none;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font: inherit;
    font-size: var(--text-sm);
    cursor: pointer;
  }
  .pills button.on {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0.5rem 1rem 0;
    padding: 0.3rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--fg-faint);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    padding: 0;
    color: var(--fg);
    font: inherit;
    outline: none;
  }
  .entries {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
  .day {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.55rem 1rem 0.4rem;
    background: var(--bg-alt);
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--accent);
    font: inherit;
    letter-spacing: 0;
    text-transform: none;
    cursor: pointer;
  }
  .link:hover {
    text-decoration: underline;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0 0.5rem;
  }
  li {
    position: relative;
    border-bottom: 1px solid var(--border);
  }
  li:last-child {
    border-bottom: none;
  }
  li a {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    margin: 0.25rem 0;
    padding: 0.6rem 0.7rem 0.7rem;
    border-radius: var(--radius-lg);
    color: var(--fg);
    text-decoration: none;
  }
  li a:hover {
    background: var(--bg-hover);
  }
  li.selected a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    min-width: 0;
  }
  .dot {
    flex: none;
    width: 0.4rem;
    height: 0.4rem;
    margin-left: -0.55rem;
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
    font-weight: 600;
  }
  .star {
    display: inline-flex;
    color: var(--warn);
  }
  .later {
    display: inline-flex;
    color: var(--accent);
  }
  time {
    flex: none;
    color: var(--fg-faint);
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
    -webkit-line-clamp: 1;
    line-clamp: 1;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  li.read .title {
    font-weight: 500;
    color: var(--fg-muted);
  }
  .paywall {
    align-self: flex-start;
    padding: 0 0.45rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
  .thumb {
    flex: none;
    width: 6.5rem;
    height: 4rem;
    object-fit: cover;
    border-radius: var(--radius);
    background: var(--control);
  }
  .hover {
    position: absolute;
    top: 0.6rem;
    right: 0.7rem;
    display: none;
    gap: 0.1rem;
    padding: 0 0.15rem;
    border-radius: var(--radius);
    background: var(--bg-hover);
  }
  li:hover .hover,
  li:focus-within .hover {
    display: flex;
  }
  li:hover time,
  li:focus-within time {
    visibility: hidden;
  }

  /* Cards: a grid of pictures and titles. */
  .cards ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
    gap: 0.75rem;
    padding: 0.75rem 1rem;
  }
  .cards li {
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    overflow: hidden;
  }
  .cards li:last-child {
    border-bottom: 1px solid var(--border);
  }
  .cards li a {
    margin: 0;
    border-radius: 0;
    height: 100%;
  }
  .cards .cover {
    width: calc(100% + 1.4rem);
    margin: -0.6rem -0.7rem 0.4rem;
    aspect-ratio: 16 / 9;
    object-fit: cover;
    background: var(--control);
  }
  .cards .excerpt {
    -webkit-line-clamp: 3;
    line-clamp: 3;
  }

  .none {
    padding: 2rem 1rem;
  }
  .sentinel {
    padding: 1rem;
    text-align: center;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .keys {
    flex: none;
    padding: 0.55rem 1rem;
    border-top: 1px solid var(--border);
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
</style>
