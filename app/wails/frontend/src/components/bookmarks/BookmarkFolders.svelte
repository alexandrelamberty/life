<script lang="ts">
  // The library as folders (decision 0119): the folders inside the one shown
  // as tiles to go into (bookmarks and other tiles dropped on one move there), then the
  // bookmarks directly in it, as the table shows them.
  import Folder from '@lucide/svelte/icons/folder'
  import { bookmarkDrag, bookmarkDragType } from './BookmarksSide.svelte'
  import type { CategoryNode } from '../../lib/api'
  import { bookmarksHref, isLiftedRoot, isRoot } from '../../lib/bookmarks'
  import { droppedFolder, isFolder, overFolder, startFolder } from '../../lib/folderdrag'
  import { t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'

  let {
    folders,
    onmove,
    onmovefolder,
  }: {
    folders: CategoryNode[]
    onmove: (ids: string[], folder: string) => void
    onmovefolder: (from: string, to: string) => void
  } = $props()

  let dropOn = $state('')
  let folderOver = $state(false)

  function dragOver(e: DragEvent, path: string) {
    folderOver = isFolder(e, 'bookmark')
    if (folderOver) {
      dropOn = overFolder(e, 'bookmark', path) ? path : ''
      return
    }
    if (!e.dataTransfer?.types.includes(bookmarkDragType)) return
    e.preventDefault()
    dropOn = path
  }

  function drop(e: DragEvent, path: string) {
    dropOn = ''
    const m = droppedFolder(e, 'bookmark', path)
    if (m) return onmovefolder(m.from, m.to)
    const raw = e.dataTransfer?.getData(bookmarkDragType)
    if (!raw) return
    e.preventDefault()
    try {
      onmove(JSON.parse(raw) as string[], path)
    } catch {
      // not ours
    }
  }
</script>

{#if folders.length}
  <div class="tiles">
    {#each folders as f (f.path)}
      <a
        class="tile"
        class:drop={dropOn === f.path}
        href={bookmarksHref({ folder: f.path, exact: isLiftedRoot(f.path) })}
        draggable={!app.mobile && !isRoot(f.path)}
        ondragstart={(e) => startFolder(e, 'bookmark', f.path)}
        ondragover={(e) => dragOver(e, f.path)}
        ondragleave={() => dropOn === f.path && (dropOn = '')}
        ondrop={(e) => drop(e, f.path)}
      >
        <Folder size={22} />
        <span class="name">{f.name}</span>
        <span class="n">{dropOn === f.path && !folderOver ? t('bookmarks.move_here', { n: bookmarkDrag.n }) : t('bookmarks.count', { n: f.total })}</span>
      </a>
    {/each}
  </div>
{/if}

<style>
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
    gap: 0.75rem;
    padding: 0.75rem 0 1rem;
  }
  .tile {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    grid-template-areas: 'icon name' 'icon n';
    align-items: center;
    column-gap: 0.7rem;
    padding: 0.75rem 0.9rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    color: var(--fg);
    text-decoration: none;
  }
  .tile:hover {
    border-color: var(--border-strong);
  }
  .tile.drop {
    outline: 2px solid var(--accent);
    background: var(--accent-soft);
  }
  .tile :global(svg) {
    grid-area: icon;
    color: var(--c-orange);
  }
  .name {
    grid-area: name;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
  }
  .n {
    grid-area: n;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
</style>
