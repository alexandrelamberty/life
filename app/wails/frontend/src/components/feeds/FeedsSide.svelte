<script lang="ts">
  // The Feeds screen's left pane (decision 0118): the views (Today, All
  // unread, Starred, Read later) with their counts, the folders (feed
  // categories, empty ones too, nested by their levels) with their feeds, site
  // icons and unread counts, and Manage feeds at the bottom. On the desktop
  // feeds and folders drag onto a folder, onto No folder or the empty space
  // for none (decisions 0137, 0138); a failing feed has a warning sign.
  import AlertTriangle from '@lucide/svelte/icons/triangle-alert'
  import Clock from '@lucide/svelte/icons/clock'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Inbox from '@lucide/svelte/icons/inbox'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Settings from '@lucide/svelte/icons/settings'
  import Star from '@lucide/svelte/icons/star'
  import Sun from '@lucide/svelte/icons/sun'
  import IconButton from '../IconButton.svelte'
  import Splitter from '../Splitter.svelte'
  import Tree from '../Tree.svelte'
  import CountPill from '../ui/CountPill.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import type { FeedSubscription, FeedsView } from '../../lib/api'
  import { treeKey } from '../../lib/categorytree'
  import { feedRows, feedsHref, manageHref, type FeedGroup, type FeedRow, type FeedsPlace } from '../../lib/feeds'
  import { t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'
  import { folderMove, TOP, type TreeDrag } from '../../lib/treedrag'

  let {
    view,
    groups,
    place,
    manage,
    failing,
    refreshing,
    onrefresh,
    onadd,
    onnewfolder,
    onfeedmenu,
    onfoldermenu,
    onmove,
    onmovefolder,
  }: {
    view: FeedsView | null
    groups: FeedGroup<FeedSubscription>[]
    place: FeedsPlace
    manage: boolean
    failing: Set<string>
    refreshing: boolean
    onrefresh: () => void
    onadd: () => void
    onnewfolder: () => void
    onfeedmenu: (x: number, y: number, id: string) => void
    onfoldermenu: (x: number, y: number, category: string) => void
    onmove: (ids: string[], category: string) => void
    onmovefolder: (from: string, to: string) => void
  } = $props()

  const foldKey = 'life.feeds.folded'
  let folded: Record<string, boolean> = $state(readFolded())
  function readFolded(): Record<string, boolean> {
    try {
      return JSON.parse(localStorage.getItem(foldKey) ?? '{}') ?? {}
    } catch {
      return {}
    }
  }

  function fold(c: string) {
    folded[c] = !folded[c]
    try {
      localStorage.setItem(foldKey, JSON.stringify(folded))
    } catch {
      // storage unavailable
    }
  }

  const reading = $derived(!manage)
  const isView = (v: '' | 'today' | 'later' | 'starred') =>
    reading && !place.feed && !place.category && (v === 'starred' ? place.state === 'starred' && !place.view : place.view === v && place.state !== 'starred')
  // Values, not the place: a new place must not make every feed's address again.
  const shown = $derived(place.state === 'starred' ? 'unread' : place.state)
  const sort = $derived(place.sort)
  const pick = (p: Partial<FeedsPlace>) => feedsHref({ state: shown, sort, ...p })
  const feeds = $derived((view?.feeds ?? []).filter((f) => !f.archived).length)

  type Row = FeedRow<FeedSubscription>
  const rows = $derived(feedRows(groups, (c) => !!folded[c], t('feeds.folder.none')))
  const active = $derived(!reading ? '' : place.feed ? 'f:' + place.feed : place.category ? treeKey(place.category) : '')

  // A drop on a feed goes to its folder.
  function into(d: TreeDrag, r: Row | null): string | null {
    const onto = r?.path ?? ''
    if (d.kind !== 'feed') return null
    const changes = d.folder ? folderMove(d, onto) : (view?.feeds ?? []).some((f) => d.ids.includes(f.id) && f.category.toLowerCase() !== onto.toLowerCase())
    return changes ? (r ? treeKey(onto) : TOP) : null
  }

  function dropped(d: TreeDrag, r: Row | null) {
    const onto = r?.path ?? ''
    const m = folderMove(d, onto)
    if (m) onmovefolder(m.from, m.to)
    else onmove(d.ids, onto)
  }
</script>

<nav class="side" aria-label={t('feeds.title')}>
  {#if !app.mobile}<Splitter column="feeds.side" label={t('feeds.resize')} />{/if}
  <header class="head">
    <h1>{t('feeds.title')}</h1>
    <span class="spacer"></span>
    <IconButton icon={RefreshCw} label={t('feeds.refresh')} busy={refreshing} onclick={onrefresh} flat />
    <IconButton kind="primary" icon={Plus} label={t('feeds.add')} onclick={onadd} />
  </header>

  <!-- The views and the Folders label stay; only the folders scroll. -->
  <div class="top">
    <ul class="views">
      <li class:selected={isView('today')}>
        <a href={pick({ view: 'today' })}><Sun size={16} /><span class="name">{t('feeds.view.today')}</span><CountPill n={view?.today ?? 0} hideZero /></a>
      </li>
      <li class:selected={isView('')}>
        <a href={pick({})}><Inbox size={16} /><span class="name">{t('feeds.view.unread')}</span><CountPill n={view?.unread ?? 0} hideZero /></a>
      </li>
      <li class:selected={isView('starred')}>
        <a href={feedsHref({ state: 'starred', sort: place.sort })}><Star size={16} /><span class="name">{t('feeds.show.starred')}</span><CountPill n={view?.starred ?? 0} hideZero /></a>
      </li>
      <li class:selected={isView('later')}>
        <a href={pick({ view: 'later' })}><Clock size={16} /><span class="name">{t('feeds.view.later')}</span><CountPill n={view?.later ?? 0} hideZero /></a>
      </li>
    </ul>

    <div class="label">
      <span>{t('feeds.folders')}</span>
      <IconButton icon={FolderPlus} label={t('feeds.folder.new')} onclick={onnewfolder} size={15} flat />
    </div>
  </div>

  <Tree
    {rows}
    label={t('feeds.folders')}
    {active}
    hrefOf={(r) => (r.feed ? pick({ feed: r.feed.id }) : r.path ? pick({ category: r.path }) : '')}
    titleOf={(r) => r.feed?.url ?? r.path}
    look={(r) => ({ strong: !r.feed, dim: !!r.feed && (r.feed.muted || failing.has(r.feed.id)), faint: r.key === 'none' })}
    onopen={(r) => fold(r.path)}
    onmenu={(r, x, y) => (r?.feed ? onfeedmenu(x, y, r.feed.id) : r?.path && onfoldermenu(x, y, r.path))}
    drag={(r) => (r.feed ? { kind: 'feed', ids: [r.feed.id] } : r.path ? { kind: 'feed', ids: [], folder: r.path } : null)}
    {into}
    ondropped={dropped}
    dropLabel={(d) => (d.folder ? '' : t('feeds.move_here', { n: d.ids.length }))}
  >
    {#snippet icon(r)}
      {#if r.feed}<Favicon url={r.feed.site || r.feed.url} />{:else}<Folder size={16} />{/if}
    {/snippet}
    {#snippet trail(r)}
      {#if r.feed && failing.has(r.feed.id)}<span class="warn" title={t('feeds.health.failing_one')}><AlertTriangle size={14} /></span>{/if}
      <CountPill n={r.unread} hideZero />
    {/snippet}
  </Tree>

  <a class="manage" class:active={manage} href={manageHref()}>
    <Settings size={16} /><span class="name">{t('feeds.manage')}</span><span class="n">{t('feeds.manage.count', { n: feeds })}</span>
  </a>
</nav>

<style>
  .side {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    border-right: 1px solid var(--border);
    background: var(--pane);
  }
  :global(html.mobile) .side {
    border-right: none;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 1.1rem 1rem 0.6rem;
  }
  .head h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  :global(html.mobile) .head h1 {
    font-size: 1.25rem;
  }
  .spacer {
    flex: 1;
  }
  .top {
    flex: none;
    padding: 0.2rem 0.5rem 0;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .views {
    padding-bottom: 0.6rem;
    margin-bottom: 0.6rem;
    border-bottom: 1px solid var(--border);
  }
  a {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.35rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
    min-width: 0;
    flex: 1;
  }
  a:hover {
    background: var(--bg-hover);
  }
  li.selected > a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
    color: var(--accent);
    font-weight: 600;
  }
  .views :global(svg) {
    flex: none;
    color: var(--fg-muted);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.2rem 0.3rem 0.3rem 0.6rem;
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .warn {
    display: inline-flex;
    color: var(--danger);
  }
  .manage {
    flex: none;
    margin: 0.5rem 0.75rem 0.75rem;
    padding: 0.55rem 0.8rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg);
    font-weight: 600;
  }
  .manage.active {
    border-color: var(--accent);
    color: var(--accent);
  }
  .manage .n {
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-weight: 400;
  }
</style>
