<script lang="ts">
  // The Bookmarks screen's left pane (decision 0119): the views that do the
  // chores (Unsorted opens triage) with their counts, the folders as a tree
  // with the bookmarks in and below each, and the most used tags. The tree
  // holds folders only; bookmarks dragged onto a folder move there, and so do
  // folders (onto the empty space: the top level; decisions 0137, 0138).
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
  import Tree from '../Tree.svelte'
  import CountPill from '../ui/CountPill.svelte'
  import type { BookmarksOverview, CategoryNode } from '../../lib/api'
  import { treeKey } from '../../lib/categorytree'
  import { bookmarksHref, folderRows, isLiftedRoot, isRoot, shownFolder, topFolder, triageHref, type BookmarkView, type BookmarksPlace, type FolderRow } from '../../lib/bookmarks'
  import { t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'
  import { folderMove, TOP, type TreeDrag } from '../../lib/treedrag'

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
    onfoldermenu: (x: number, y: number, path: string) => void
    onmove: (ids: string[], folder: string) => void
    onmovefolder: (from: string, to: string) => void
  } = $props()

  const foldKey = 'life.bookmarks.folded'
  let folded: Record<string, boolean> = $state(readFolded())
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

  const rows = $derived(folderRows(tree, isFolded))

  // On the empty space, a folder goes to the top level shown (under its own root).
  const target = (d: TreeDrag, r: FolderRow | null) => folderMove(d, r ? r.path : topFolder(d.folder ?? ''))

  function into(d: TreeDrag, r: FolderRow | null): string | null {
    if (d.kind !== 'bookmark') return null
    if (d.folder) return target(d, r) ? (r?.key ?? TOP) : null
    return r?.key ?? null
  }

  function dropped(d: TreeDrag, r: FolderRow | null) {
    const m = target(d, r)
    if (!m) return r ? onmove(d.ids, r.path) : undefined
    if (r && isFolded(r.path)) fold(r.path) // to show it there
    onmovefolder(m.from, m.to)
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

  <Tree
    {rows}
    label={t('bookmarks.folders')}
    active={triage || !place.folder ? '' : treeKey(place.folder)}
    hrefOf={(r) => bookmarksHref({ folder: r.path, exact: isLiftedRoot(r.path) })}
    titleOf={(r) => (r.from ? r.path : shownFolder(r.path))}
    onopen={(r) => fold(r.path)}
    onmenu={(r, x, y) => r && onfoldermenu(x, y, r.path)}
    drag={(r) => (isRoot(r.path) ? null : { kind: 'bookmark', ids: [], folder: r.path })}
    {into}
    ondropped={dropped}
    dropLabel={(d) => (d.folder ? '' : t('bookmarks.move_here', { n: d.ids.length }))}
  >
    {#snippet icon()}<Folder size={16} />{/snippet}
    {#snippet trail(r)}
      {#if r.from}<span class="from">{r.from}</span>{/if}
      <CountPill n={r.total} hideZero />
    {/snippet}
    {#snippet foot()}
      {#if !rows.length}<p class="faint">{t('bookmarks.folders.none')}</p>{/if}
      {#if overview?.tags?.length}
        <div class="label tags-label"><span>{t('bookmarks.top_tags')}</span></div>
        <div class="tags">
          {#each overview.tags as tag (tag.name)}
            <a class="tag" class:on={place.tag === tag.name} href={bookmarksHref({ ...place, open: '', tag: place.tag === tag.name ? '' : tag.name })} title={String(tag.count)}>#{tag.name}</a>
          {/each}
        </div>
      {/if}
    {/snippet}
  </Tree>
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
