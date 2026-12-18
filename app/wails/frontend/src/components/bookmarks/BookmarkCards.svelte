<script lang="ts">
  // The library as cards (decision 0119): each bookmark with its page's
  // picture (/preview/<id>, from the last link check), else a tile with its
  // site's icon; title, site and folder below. A click opens the bookmark in
  // place as in the table; Ctrl and Shift select.
  import Folder from '@lucide/svelte/icons/folder'
  import Favicon from '../ui/Favicon.svelte'
  import { bookmarkDrag, bookmarkDragType } from './BookmarksSide.svelte'
  import type { BookmarkRow } from '../../lib/api'
  import { t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'

  let {
    rows,
    selected,
    focus,
    onclick,
    onmenu,
  }: {
    rows: BookmarkRow[]
    selected: string[]
    focus: string
    onclick: (e: MouseEvent, r: BookmarkRow) => void
    onmenu: (e: MouseEvent, r: BookmarkRow) => void
  } = $props()

  let failed: Record<string, boolean> = $state({})

  function dragStart(e: DragEvent, r: BookmarkRow) {
    if (!e.dataTransfer) return
    const ids = selected.includes(r.id) ? selected : [r.id]
    e.dataTransfer.setData(bookmarkDragType, JSON.stringify(ids))
    e.dataTransfer.effectAllowed = 'move'
    bookmarkDrag.n = ids.length
  }
</script>

<div class="cards">
  {#each rows as r (r.id)}
    <button
      class="card"
      class:sel={selected.includes(r.id)}
      class:focus={focus === r.id}
      class:gone={r.broken}
      data-id={r.id}
      draggable={!app.mobile}
      ondragstart={(e) => dragStart(e, r)}
      onclick={(e) => onclick(e, r)}
      oncontextmenu={(e) => onmenu(e, r)}
    >
      <span class="shot">
        {#if r.preview && !failed[r.id]}
          <img src={`/preview/${r.id}`} alt="" loading="lazy" onerror={() => (failed[r.id] = true)} />
        {/if}
        <span class="tile"><Favicon url={r.url} size={32} /></span>
      </span>
      <span class="body">
        <strong>{r.title}</strong>
        <span class="site">{r.host || r.url}</span>
        <span class="folder">
          {#if r.category}<Folder size={13} />{r.folder}{:else}{t('bookmarks.folder.none')}{/if}
          {#if r.broken}<span class="chip bad">{r.code || '!'}</span>{/if}
          {#if r.read_status === 'unread'}<span class="chip later">{t('bookmarks.chip.later')}</span>{/if}
        </span>
      </span>
    </button>
  {/each}
</div>

<style>
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
    gap: 1rem;
    padding: 0.75rem 0;
  }
  .card {
    display: flex;
    flex-direction: column;
    overflow: hidden;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    color: var(--fg);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .card:hover,
  .card.focus {
    border-color: var(--border-strong);
    box-shadow: var(--shadow-sm);
  }
  .card.sel {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .shot {
    position: relative;
    display: block;
    aspect-ratio: 16 / 9;
    background: var(--bg-alt);
  }
  .tile {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  img {
    position: absolute;
    inset: 0;
    z-index: 1;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.6rem 0.75rem 0.7rem;
    min-width: 0;
  }
  strong,
  .site {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .card.gone strong {
    color: var(--fg-muted);
    text-decoration: line-through;
  }
  .site,
  .folder {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .folder {
    display: flex;
    align-items: center;
    gap: 0.3rem;
  }
  .chip {
    padding: 0 0.4rem;
    border-radius: 999px;
    font-size: var(--text-xs);
  }
  .chip.bad {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .chip.later {
    background: var(--accent-soft);
    color: var(--accent);
  }
  :global(html.mobile) .cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.6rem;
  }
</style>
