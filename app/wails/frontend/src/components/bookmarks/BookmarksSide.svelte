<script lang="ts" module>
  /** The drag type of bookmarks moved to a folder (decision 0119): their IDs as JSON. */
  export const bookmarkDragType = 'application/x-life-bookmarks'
  /** How many bookmarks the drag under way carries (the data is only readable on drop). */
  export const bookmarkDrag = { n: 1, title: '' }
</script>

<script lang="ts">
  // The Bookmarks screen's left pane (decision 0119): the views that do the
  // chores (Unsorted opens triage) with their counts, the folders as a tree
  // with the bookmarks in and below each, and the most used tags. The tree
  // holds folders only; bookmarks dragged onto a folder move there, and so do
  // folders (onto the empty space: the top level; decision 0130).
  import { onDestroy } from 'svelte'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Clock from '@lucide/svelte/icons/clock'
  import Copy from '@lucide/svelte/icons/copy'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Inbox from '@lucide/svelte/icons/inbox'
  import Library from '@lucide/svelte/icons/library'
  import LinkOff from '@lucide/svelte/icons/link-off'
  import Plus from '@lucide/svelte/icons/plus'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import IconButton from '../IconButton.svelte'
  import Splitter from '../Splitter.svelte'
  import CountPill from '../ui/CountPill.svelte'
  import type { BookmarksOverview, CategoryNode } from '../../lib/api'
  import { bookmarksHref, isLiftedRoot, isRoot, shownFolder, topFolder, triageHref, type BookmarkView, type BookmarksPlace } from '../../lib/bookmarks'
  import { t } from '../../lib/i18n.svelte'
  import { draggedFolder, droppedFolder, isFolder, overFolder, startFolder } from '../../lib/folderdrag'
  import { app } from '../../lib/state.svelte'

  let {
    overview,
    tree,
    place,
    triage,
    onadd,
    onmore,
    onnewfolder,
    onfoldermenu,
    onmove,
    onmovefolder,
  }: {
    overview: BookmarksOverview | null
    /** the tree as shown (liftRoots): from names the root of a top folder whose name another has too */
    tree: (CategoryNode & { from?: string })[]
    place: BookmarksPlace
    triage: boolean
    onadd: () => void
    onmore: (anchor: HTMLElement) => void
    onnewfolder: () => void
    onfoldermenu: (e: MouseEvent, path: string) => void
    onmove: (ids: string[], folder: string) => void
    onmovefolder: (from: string, to: string) => void
  } = $props()

  const foldKey = 'life.bookmarks.folded'
  let folded: Record<string, boolean> = $state(readFolded())
  let dropOn = $state<string | null>(null)
  let dragCount = $state(0)
  const top = ' / ' // dropOn for the empty space; no folder is named so
  let moreEl: HTMLElement | undefined = $state()

  function readFolded(): Record<string, boolean> {
    try {
      return JSON.parse(localStorage.getItem(foldKey) ?? '{}') ?? {}
    } catch {
      return {}
    }
  }

  function fold(path: string) {
    // Folded by default below the first level: a key says the other way.
    folded[path] = !isFolded(path)
    try {
      localStorage.setItem(foldKey, JSON.stringify(folded))
    } catch {
      // storage unavailable
    }
  }

  // Folded unless the folder shown is inside (the tree's top is the roots' subfolders, decision 0119).
  const isFolded = (path: string) => folded[path] ?? !place.folder.toLowerCase().startsWith(path.toLowerCase() + ' / ')

  const views: { id: BookmarkView; icon: typeof Inbox; label: () => string; tone?: 'accent' | 'danger' }[] = [
    { id: 'all', icon: Library, label: () => t('bookmarks.view.all') },
    { id: 'unsorted', icon: Inbox, label: () => t('bookmarks.view.unsorted'), tone: 'accent' },
    { id: 'later', icon: Clock, label: () => t('bookmarks.view.later') },
    { id: 'week', icon: Sparkles, label: () => t('bookmarks.view.week') },
    { id: 'duplicates', icon: Copy, label: () => t('bookmarks.view.duplicates'), tone: 'accent' },
    { id: 'broken', icon: LinkOff, label: () => t('bookmarks.view.broken'), tone: 'danger' },
  ]
  const viewHref = (v: BookmarkView) => (v === 'unsorted' ? triageHref() : bookmarksHref({ view: v, sort: place.sort === 'folder' ? undefined : place.sort }))
  const viewOn = (v: BookmarkView) => (v === 'unsorted' ? triage : !triage && !place.folder && place.view === v)

  // A closed folder a drag rests on opens, to reach those in it. Leaving does
  // not stop it: going from a row's icon to its name is a leave as well.
  let hoverPath = ''
  let hoverTimer: ReturnType<typeof setTimeout> | undefined
  function hover(path: string) {
    if (path === hoverPath) return
    clearTimeout(hoverTimer)
    hoverPath = path
    if (path && isFolded(path)) hoverTimer = setTimeout(() => {
        hoverPath = ''
        if (isFolded(path)) fold(path)
      }, 700)
  }
  onDestroy(() => clearTimeout(hoverTimer))

  // A folder's row is inside the one above: each event is for the innermost.
  function dragOver(e: DragEvent, path: string) {
    if (isFolder(e, 'bookmark')) {
      e.stopPropagation()
      dropOn = overFolder(e, 'bookmark', path) ? path : null
      dragCount = 0
      hover(dropOn ?? '')
      return
    }
    if (!e.dataTransfer?.types.includes(bookmarkDragType)) return
    e.preventDefault()
    e.stopPropagation()
    hover(path)
    e.dataTransfer.dropEffect = 'move'
    dropOn = path
    dragCount = bookmarkDrag.n
  }

  function dropFolder(e: DragEvent, path: string) {
    e.stopPropagation()
    dropOn = null
    hover('')
    const m = droppedFolder(e, 'bookmark', path)
    if (!m) return
    if (path && isFolded(path)) fold(path) // to show it there
    onmovefolder(m.from, m.to)
  }

  function drop(e: DragEvent, path: string) {
    if (isFolder(e, 'bookmark')) return dropFolder(e, path)
    dropOn = null
    hover('')
    const raw = e.dataTransfer?.getData(bookmarkDragType)
    if (!raw) return
    e.preventDefault()
    e.stopPropagation()
    try {
      const ids = JSON.parse(raw) as string[]
      if (ids.length) onmove(ids, path)
    } catch {
      // not ours
    }
  }
</script>

<nav class="side" aria-label={t('bookmarks.title')}>
  {#if !app.mobile}<Splitter column="bookmarks.side" label={t('bookmarks.resize')} />{/if}
  <header class="head">
    <h1>{t('bookmarks.title')}</h1>
    <span class="total">{(overview?.views?.all ?? 0).toLocaleString()}</span>
    <span class="spacer"></span>
    <span class="anchor" bind:this={moreEl}><IconButton icon={Ellipsis} label={t('bookmarks.more')} onclick={() => moreEl && onmore(moreEl)} flat /></span>
    <IconButton kind="primary" icon={Plus} label={t('bookmarks.add')} onclick={onadd} />
  </header>

  <!-- The views and the Folders label stay; only the folders scroll. -->
  <div class="top">
    <div class="label"><span>{t('bookmarks.views')}</span></div>
    <ul class="views">
      {#each views as v (v.id)}
        {@const n = overview?.views?.[v.id] ?? 0}
        <li class:selected={viewOn(v.id)}>
          <a href={viewHref(v.id)}>
            <v.icon size={16} /><span class="name">{v.label()}</span>
            <CountPill {n} hideZero tone={v.tone && n ? (v.tone === 'danger' ? 'danger' : 'accent') : 'plain'} />
          </a>
        </li>
      {/each}
    </ul>

    <div class="label">
      <span>{t('bookmarks.folders')}</span>
      <IconButton icon={FolderPlus} label={t('bookmarks.folder.new')} onclick={onnewfolder} size={15} flat />
    </div>
  </div>

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="scroll"
    class:droptop={dropOn === top}
    ondragover={(e) => isFolder(e, 'bookmark') && (dropOn = overFolder(e, 'bookmark', topFolder(draggedFolder())) ? top : null)}
    ondragleave={() => dropOn === top && (dropOn = null)}
    ondrop={(e) => isFolder(e, 'bookmark') && dropFolder(e, topFolder(draggedFolder()))}
  >
    {#snippet branch(nodes: (CategoryNode & { from?: string })[], depth: number)}
      <ul class="tree">
        {#each nodes as n (n.path)}
          {@const kids = n.children ?? []}
          {@const open = kids.length > 0 && !isFolded(n.path)}
          <li
            class="folder"
            class:selected={!triage && place.folder.toLowerCase() === n.path.toLowerCase()}
            class:drop={dropOn === n.path}
            ondragover={(e) => dragOver(e, n.path)}
            ondragleave={() => dropOn === n.path && (dropOn = null)}
            ondrop={(e) => drop(e, n.path)}
          >
            <div class="row" style:--depth={depth}>
              {#if kids.length}
                <button class="twisty" onclick={() => fold(n.path)} aria-expanded={open} aria-label={n.name}>
                  {#if open}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
                </button>
              {:else}
                <span class="twisty"></span>
              {/if}
              <a href={bookmarksHref({ folder: n.path, exact: isLiftedRoot(n.path) })} oncontextmenu={(e) => onfoldermenu(e, n.path)} title={n.from ? n.path : shownFolder(n.path)} draggable={!app.mobile && !isRoot(n.path)} ondragstart={(e) => startFolder(e, 'bookmark', n.path)}>
                <Folder size={16} /><span class="name">{n.name}</span>
                {#if n.from}<span class="from">{n.from}</span>{/if}
                {#if dropOn === n.path && dragCount}
                  <span class="move-here">{t('bookmarks.move_here', { n: dragCount })}</span>
                {:else}
                  <CountPill n={n.total} hideZero />
                {/if}
              </a>
            </div>
            {#if open}{@render branch(kids, depth + 1)}{/if}
          </li>
        {/each}
      </ul>
    {/snippet}
    {#if tree.length}
      {@render branch(tree, 0)}
    {:else}
      <p class="faint">{t('bookmarks.folders.none')}</p>
    {/if}

    {#if overview?.tags?.length}
      <div class="label tags-label"><span>{t('bookmarks.top_tags')}</span></div>
      <div class="tags">
        {#each overview.tags as tag (tag.name)}
          <a class="tag" class:on={place.tag === tag.name} href={bookmarksHref({ ...place, open: '', tag: place.tag === tag.name ? '' : tag.name })} title={String(tag.count)}>#{tag.name}</a>
        {/each}
      </div>
    {/if}
  </div>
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
    min-width: 0;
    margin: 0;
    overflow: hidden;
    font-size: var(--text-xl);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .head > :global(*:not(h1, .spacer)) {
    flex: none;
  }
  :global(html.mobile) .head h1 {
    font-size: 1.25rem;
  }
  .total {
    color: var(--fg-faint);
    font-variant-numeric: tabular-nums;
  }
  .spacer {
    flex: 1;
  }
  .anchor {
    display: inline-flex;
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
  li.selected :global(svg) {
    color: var(--accent);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .from {
    flex: none;
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
  .label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 1.75rem;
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
    padding-left: calc(var(--depth) * 1.1rem);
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
  .row a {
    padding-left: 0.2rem;
  }
  .folder.drop > .row > a {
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
  .tags-label {
    margin-top: 0.6rem;
    padding-top: 0.8rem;
    border-top: 1px solid var(--border);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    padding: 0.1rem 0.5rem;
  }
  .tag {
    flex: none;
    padding: 0.15rem 0.55rem;
    border-radius: var(--radius);
    background: var(--tag-bg);
    color: var(--tag);
    font-size: var(--text-sm);
  }
  .tag.on {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .faint {
    margin: 0.2rem 0.6rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  :global(html.mobile) a {
    padding-top: 0.6rem;
    padding-bottom: 0.6rem;
  }
</style>
