<script lang="ts">
  // The library as a table (decision 0119): title and site, folder, tags,
  // date added and link status line up, and each header sorts. A row's
  // problems show in it: a dead link crossed out with its code, a moved
  // link, a duplicate, read later. Hovering a row offers open, copy link,
  // move, edit and delete; a click opens it in place (the detail snippet);
  // Ctrl and Shift select, and selected rows can be dragged onto a folder.
  import type { Snippet } from 'svelte'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import Copy from '@lucide/svelte/icons/copy'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash from '@lucide/svelte/icons/trash'
  import Favicon from '../ui/Favicon.svelte'
  import { bookmarkDrag, bookmarkDragType } from './BookmarksSide.svelte'
  import type { BookmarkRow } from '../../lib/api'
  import type { BookmarkSort } from '../../lib/bookmarks'
  import { locale, t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'

  let {
    rows,
    selected,
    open,
    sort,
    desc,
    focus,
    detail,
    onsort,
    onclick,
    onselectall,
    onopen,
    oncopy,
    onmove,
    onedit,
    ondelete,
    onmenu,
  }: {
    rows: BookmarkRow[]
    selected: string[]
    open: string
    sort: BookmarkSort
    desc: boolean
    focus: string
    detail: Snippet<[BookmarkRow]>
    onsort: (s: BookmarkSort) => void
    onclick: (e: MouseEvent, r: BookmarkRow) => void
    onselectall: () => void
    onopen: (r: BookmarkRow) => void
    oncopy: (r: BookmarkRow) => void
    onmove: (anchor: HTMLElement, r: BookmarkRow) => void
    onedit: (r: BookmarkRow) => void
    ondelete: (r: BookmarkRow) => void
    onmenu: (e: MouseEvent, r: BookmarkRow) => void
  } = $props()

  const allSelected = $derived(rows.length > 0 && rows.every((r) => selected.includes(r.id)))
  const cols: [BookmarkSort, () => string][] = [
    ['title', () => t('bookmarks.col.title')],
    ['folder', () => t('bookmarks.col.folder')],
    ['tags', () => t('bookmarks.col.tags')],
    ['added', () => t('bookmarks.col.added')],
    ['link', () => t('bookmarks.col.link')],
  ]
  const date = (s: string) => new Date(s).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' })

  function dragStart(e: DragEvent, r: BookmarkRow) {
    if (!e.dataTransfer) return
    const ids = selected.includes(r.id) ? selected : [r.id]
    e.dataTransfer.setData(bookmarkDragType, JSON.stringify(ids))
    e.dataTransfer.effectAllowed = 'move'
    bookmarkDrag.n = ids.length
    bookmarkDrag.title = r.title
  }

  let moveEls: Record<string, HTMLElement> = $state({})
</script>

<div class="table" role="table" aria-label={t('bookmarks.title')}>
  <div class="tr th" role="row">
    <span class="c-sel" role="columnheader">
      <input type="checkbox" checked={allSelected} indeterminate={!allSelected && selected.length > 0} onchange={onselectall} aria-label={t('bookmarks.select_all')} />
    </span>
    {#each cols as [c, label] (c)}
      <button class="c-{c}" role="columnheader" aria-sort={sort === c ? (desc ? 'descending' : 'ascending') : 'none'} onclick={() => onsort(c)}>
        {label()}
        {#if sort === c}{#if desc}<ChevronDown size={12} />{:else}<ChevronUp size={12} />{/if}{/if}
      </button>
    {/each}
  </div>
  {#each rows as r (r.id)}
    {@const gone = r.broken}
    <div class="bm" class:open={open === r.id} class:sel={selected.includes(r.id)} class:focus={focus === r.id} class:gone data-id={r.id}>
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div
        class="tr"
        role="row"
        tabindex="-1"
        draggable={!app.mobile}
        ondragstart={(e) => dragStart(e, r)}
        onclick={(e) => !(e.target as HTMLElement).closest('button, input, a') && onclick(e, r)}
        oncontextmenu={(e) => onmenu(e, r)}
      >
        <span class="c-sel">
          <input type="checkbox" checked={selected.includes(r.id)} onclick={(e) => (e.stopPropagation(), onclick(new MouseEvent('click', { ctrlKey: true }), r))} aria-label={r.title} />
        </span>
        <span class="c-title" data-drag-image>
          <Favicon url={r.url} size={20} />
          <span class="names">
            <strong>{r.title}</strong>
            <span class="site">
              {r.host || r.url}
              {#if r.read_status === 'unread'}<span class="chip later">{t('bookmarks.chip.later')}</span>{/if}
              {#if r.duplicate}<span class="chip dup">{t('bookmarks.chip.duplicate')}</span>{/if}
              {#if r.archived}<span class="chip">{t('bookmarks.chip.archived')}</span>{/if}
            </span>
          </span>
        </span>
        <span class="c-folder" title={r.category}>{#if r.category}<Folder size={15} />{r.folder}{:else}<span class="faint">{t('bookmarks.folder.none')}</span>{/if}</span>
        <span class="c-tags">{#each (r.tags ?? []).slice(0, 3) as tag (tag)}<span class="tag">#{tag}</span>{/each}</span>
        <span class="c-added">{date(r.created)}</span>
        <span class="c-link">
          {#if r.broken}
            <span class="chip bad">{r.code ? t('bookmarks.link.gone_short', { code: r.code }) : t('bookmarks.link.error_short')}</span>
          {:else if r.link === 'moved'}
            <span class="chip warn">{t('bookmarks.link.moved_short', { code: r.code === 200 ? 301 : r.code })}</span>
          {:else if r.link === 'ok' || r.link === 'restricted'}
            <span class="dot"></span>{t('bookmarks.link.ok')}
          {:else if r.link === 'error'}
            <span class="faint">{t('bookmarks.link.retry')}</span>
          {:else}
            <span class="faint">—</span>
          {/if}
        </span>
        <span class="c-act">
          <button onclick={() => onopen(r)} title={t('bookmarks.open')} aria-label={t('bookmarks.open')}><ExternalLink size={16} /></button>
          <button onclick={() => oncopy(r)} title={t('bookmarks.copy_link')} aria-label={t('bookmarks.copy_link')}><Copy size={16} /></button>
          <span class="anchor" bind:this={moveEls[r.id]}>
            <button onclick={() => onmove(moveEls[r.id], r)} title={t('bookmarks.move')} aria-label={t('bookmarks.move')}><FolderInput size={16} /></button>
          </span>
          <button onclick={() => onedit(r)} title={t('bookmarks.edit')} aria-label={t('bookmarks.edit')}><Pencil size={16} /></button>
          <button class="danger" onclick={() => ondelete(r)} title={t('bookmarks.delete')} aria-label={t('bookmarks.delete')}><Trash size={16} /></button>
        </span>
      </div>
      {#if open === r.id}{@render detail(r)}{/if}
    </div>
  {/each}
</div>

<style>
  .table {
    display: flex;
    flex-direction: column;
  }
  .tr {
    position: relative;
    display: grid;
    grid-template-columns: 2rem minmax(16rem, 1fr) minmax(7rem, 11rem) minmax(6rem, 13rem) 8.5rem 8rem;
    align-items: center;
    gap: 0.75rem;
    padding: 0.5rem 0.75rem;
    min-width: 0;
  }
  .th {
    position: sticky;
    top: 0;
    z-index: 1;
    padding-top: 0.45rem;
    padding-bottom: 0.45rem;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    background: var(--table-head);
  }
  .th button {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0;
    border: none;
    background: none;
    color: var(--fg-faint);
    font: inherit;
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    text-align: left;
    cursor: pointer;
  }
  .bm {
    border-bottom: 1px solid var(--border);
  }
  .bm > .tr {
    cursor: default;
  }
  .bm:hover > .tr,
  .bm.focus > .tr {
    background: var(--bg-hover);
  }
  .bm.sel > .tr {
    background: var(--accent-soft);
  }
  .bm.open {
    margin: 0.3rem 0;
    border: 2px solid var(--accent);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .bm.open > .tr {
    background: none;
  }
  .c-sel input {
    visibility: hidden;
  }
  .th .c-sel input,
  .bm:hover .c-sel input,
  .bm.sel .c-sel input,
  .bm.open .c-sel input,
  .c-sel input:focus-visible,
  :global(html.mobile) .c-sel input {
    visibility: visible;
  }
  .c-title {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    min-width: 0;
  }
  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .names strong {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .bm.gone strong {
    color: var(--fg-muted);
    text-decoration: line-through;
  }
  .site {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    overflow: hidden;
    white-space: nowrap;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .c-folder {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    color: var(--fg-muted);
  }
  .c-folder :global(svg) {
    flex: none;
    color: var(--c-orange);
  }
  .c-tags {
    display: flex;
    gap: 0.3rem;
    min-width: 0;
    overflow: hidden;
  }
  .c-added {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .c-link {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    color: var(--fg-muted);
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
    background: var(--accent);
  }
  .chip {
    padding: 0.02rem 0.45rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .chip.later {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .chip.dup,
  .chip.warn {
    background: var(--warn-soft);
    color: var(--warn);
  }
  .chip.bad {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .faint {
    color: var(--fg-faint);
  }
  .c-act {
    position: absolute;
    right: 0.6rem;
    top: 50%;
    transform: translateY(-50%);
    display: none;
    gap: 0.15rem;
    padding: 0.15rem 0.25rem;
    border-radius: var(--radius);
    background: var(--bg-hover);
  }
  .bm.sel .c-act {
    background: var(--accent-soft);
  }
  .bm:hover:not(.open) .c-act,
  .bm.focus:not(.open) .c-act,
  .c-act:focus-within {
    display: flex;
  }
  .c-act button {
    display: inline-flex;
    padding: 0.3rem;
    border: none;
    background: none;
    color: var(--fg-muted);
    cursor: pointer;
  }
  .c-act button:hover {
    color: var(--fg);
  }
  .c-act .danger {
    color: var(--danger);
  }
  .anchor {
    display: inline-flex;
  }

  /* The phone: two lines a row, no header, no dates. */
  :global(html.mobile) .th {
    display: none;
  }
  :global(html.mobile) .tr {
    grid-template-columns: 1.6rem minmax(0, 1fr) auto;
    grid-template-areas: 'sel title link' 'sel folder link';
    gap: 0.15rem 0.5rem;
    padding: 0.6rem 0.5rem;
  }
  :global(html.mobile) .c-sel {
    grid-area: sel;
  }
  :global(html.mobile) .c-title {
    grid-area: title;
  }
  :global(html.mobile) .c-folder {
    grid-area: folder;
    padding-left: 2rem;
    font-size: var(--text-sm);
  }
  :global(html.mobile) .c-link {
    grid-area: link;
  }
  :global(html.mobile) .c-tags,
  :global(html.mobile) .c-added,
  :global(html.mobile) .c-act {
    display: none;
  }
  @media (max-width: 1400px) {
    .tr {
      grid-template-columns: 2rem minmax(14rem, 1fr) minmax(6rem, 9rem) minmax(5rem, 9rem) 7.5rem 7rem;
    }
  }
</style>
