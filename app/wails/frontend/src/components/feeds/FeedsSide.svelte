<script lang="ts" module>
  /** The drag type of feeds moved to a folder (decision 0118): the feed IDs as JSON. */
  export const feedDragType = 'application/x-life-feeds'
  /** How many feeds the drag under way carries (the data is only readable on drop). */
  export const feedDrag = { n: 1 }
</script>

<script lang="ts">
  // The Feeds screen's left pane (decision 0118): the views (Today, All
  // unread, Starred, Read later) with their counts, the folders (feed
  // categories, empty ones too) with their feeds, site icons and unread
  // counts, and Manage feeds at the bottom. Feeds dragged onto a folder move
  // there,
  // folders onto another folder nest in it, onto No folder or the empty space
  // go to the top (the desktop; decision 0130); a failing feed has a warning sign.
  import AlertTriangle from '@lucide/svelte/icons/triangle-alert'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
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
  import CountPill from '../ui/CountPill.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import type { FeedSubscription, FeedsView } from '../../lib/api'
  import { feedsHref, manageHref, type FeedGroup, type FeedsPlace } from '../../lib/feeds'
  import { t } from '../../lib/i18n.svelte'
  import { droppedFolder, isFolder, overFolder, startFolder } from '../../lib/folderdrag'
  import { app } from '../../lib/state.svelte'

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
    onfeedmenu: (e: MouseEvent, id: string) => void
    onfoldermenu: (e: MouseEvent, category: string) => void
    onmove: (ids: string[], category: string) => void
    onmovefolder: (from: string, to: string) => void
  } = $props()

  const foldKey = 'life.feeds.folded'
  let folded: Record<string, boolean> = $state(readFolded())
  let dropOn = $state<string | null>(null)
  let dragCount = $state(0)
  const top = ' / ' // dropOn for the empty space; no folder is named so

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
  const pick = (p: Partial<FeedsPlace>) => feedsHref({ state: place.state === 'starred' ? 'unread' : place.state, sort: place.sort, ...p })
  const feeds = $derived((view?.feeds ?? []).filter((f) => !f.archived).length)

  function dragStart(e: DragEvent, id: string) {
    if (!e.dataTransfer) return
    e.dataTransfer.setData(feedDragType, JSON.stringify([id]))
    feedDrag.n = 1
    e.dataTransfer.effectAllowed = 'move'
  }

  function dragOver(e: DragEvent, category: string) {
    if (isFolder(e, 'feed')) {
      e.stopPropagation() // a row that takes none is not the empty space
      dropOn = overFolder(e, 'feed', category) ? category : null
      dragCount = 0
      return
    }
    if (!e.dataTransfer?.types.includes(feedDragType)) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    dropOn = category
    dragCount = feedDrag.n
  }

  function drop(e: DragEvent, category: string) {
    dropOn = null
    if (isFolder(e, 'feed')) {
      e.stopPropagation()
      const m = droppedFolder(e, 'feed', category)
      if (m) onmovefolder(m.from, m.to)
      return
    }
    const raw = e.dataTransfer?.getData(feedDragType)
    if (!raw) return
    e.preventDefault()
    try {
      const ids = JSON.parse(raw) as string[]
      if (ids.length) onmove(ids, category)
    } catch {
      // not ours
    }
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

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="scroll"
    class:droptop={dropOn === top}
    ondragover={(e) => isFolder(e, 'feed') && (dropOn = overFolder(e, 'feed', '') ? top : null)}
    ondragleave={() => dropOn === top && (dropOn = null)}
    ondrop={(e) => isFolder(e, 'feed') && drop(e, '')}
  >
    <ul class="folders">
      {#each groups as g (g.category)}
        {@const name = g.category || t('feeds.folder.none')}
        {@const open = !folded[g.category]}
        <li
          class="folder"
          class:selected={reading && place.category === g.category && g.category !== ''}
          class:drop={dropOn === g.category}
          ondragover={(e) => dragOver(e, g.category)}
          ondragleave={() => dropOn === g.category && (dropOn = null)}
          ondrop={(e) => drop(e, g.category)}
        >
          <div class="row">
            <button class="twisty" onclick={() => fold(g.category)} aria-expanded={open} aria-label={name}>
              {#if open}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
            </button>
            {#if g.category}
              <a href={pick({ category: g.category })} oncontextmenu={(e) => onfoldermenu(e, g.category)} draggable={!app.mobile} ondragstart={(e) => startFolder(e, 'feed', g.category)}>
                <Folder size={16} /><span class="name strong">{name}</span>
                {#if dropOn === g.category && dragCount}<span class="move-here">{t('feeds.move_here', { n: dragCount })}</span>{:else}<CountPill n={g.unread} hideZero />{/if}
              </a>
            {:else}
              <span class="nolink">
                <Folder size={16} /><span class="name strong">{name}</span>
                {#if dropOn === '' && dragCount}<span class="move-here">{t('feeds.move_here', { n: dragCount })}</span>{:else}<CountPill n={g.unread} hideZero />{/if}
              </span>
            {/if}
          </div>
          {#if open && g.feeds.length}
            <ul>
              {#each g.feeds as f (f.id)}
                <li class="feed" class:selected={reading && place.feed === f.id} class:muted={f.muted} class:failing={failing.has(f.id)}>
                  <a
                    href={pick({ feed: f.id })}
                    oncontextmenu={(e) => onfeedmenu(e, f.id)}
                    title={f.url}
                    draggable={!app.mobile}
                    ondragstart={(e) => dragStart(e, f.id)}
                  >
                    <Favicon url={f.site || f.url} />
                    <span class="name">{f.title}</span>
                    {#if failing.has(f.id)}<span class="warn" title={t('feeds.health.failing_one')}><AlertTriangle size={14} /></span>{/if}
                    <CountPill n={f.muted ? 0 : f.unread} hideZero />
                  </a>
                </li>
              {/each}
            </ul>
          {/if}
        </li>
      {/each}
    </ul>
  </div>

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
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0 0.5rem 1rem;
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
  a,
  .nolink {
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
  li.selected > a,
  li.selected > .row > a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
    color: var(--accent);
    font-weight: 600;
  }
  .views :global(svg),
  .folder :global(svg) {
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
  .strong {
    font-weight: 600;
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
  .row {
    display: flex;
    align-items: center;
    min-width: 0;
  }
  .twisty {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 1.3rem;
    height: 1.6rem;
    padding: 0;
    border: none;
    background: none;
    color: var(--fg-faint);
    cursor: pointer;
  }
  .row a,
  .row .nolink {
    padding-left: 0.2rem;
  }
  .folder.drop > .row > a,
  .folder.drop > .row > .nolink {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
    background: var(--accent-soft);
  }
  .scroll.droptop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .move-here {
    flex: none;
    color: var(--accent);
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .feed a {
    padding-left: 1.75rem;
  }
  .feed.muted .name {
    color: var(--fg-faint);
  }
  .feed.failing .name {
    color: var(--fg-faint);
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
