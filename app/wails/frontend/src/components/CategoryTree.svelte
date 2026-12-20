<script lang="ts">
  // The tree view of the Notes, Projects and Articles lists (decisions 0081,
  // 0082, 0109, 0110): the list's items under their categories, with the
  // list's header, filters and order (Items.svelte). Counts include the
  // levels below; empty categories are dimmed or folded into one line, and
  // left out while the list is filtered. On the desktop: + and ⋯ on hover, a
  // right-click menu with shortcuts, dragging a category onto another to
  // nest it (onto the empty space: the top level), dragging items (the
  // selection, when the one dragged is in it) onto a category, an item in one
  // or No category to file them there, and the keyboard (arrows
  // move and fold, Enter opens an item or folds a category, F2, N, M,
  // Delete). The phone browses: a tap folds a category or opens an item.
  import { t, tx } from '../lib/i18n.svelte'
  import { onDestroy, tick } from 'svelte'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import Globe from '@lucide/svelte/icons/globe'
  import ListFilter from '@lucide/svelte/icons/list-filter'
  import Merge from '@lucide/svelte/icons/merge'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import ContextMenu, { type MenuEntry } from './ContextMenu.svelte'
  import CountPill from './ui/CountPill.svelte'
  import TypeIcon from './ui/TypeIcon.svelte'
  import type { CategoryNode, ItemSummary } from '../lib/api'
  import { statusName } from '../lib/fields'
  import { allPaths, dropTarget, itemsToMove, mergeTargets, treeKey, treeMove, treeShown, type TreeRow } from '../lib/categorytree'

  let {
    nodes,
    items,
    open = $bindable(),
    hideEmpty,
    selected,
    picked,
    manage,
    filtered,
    expand,
    pinned,
    hrefFor,
    onitem,
    onitemmenu,
    onshow,
    onnew,
    onrename,
    onmove,
    onmerge,
    onpin,
    ondelete,
    ondropcategory,
    ondropitems,
  }: {
    nodes: CategoryNode[]
    /** The list's items, with its filters and order: shown under their categories. */
    items: ItemSummary[]
    open: Set<string>
    hideEmpty: boolean
    /** The item open beside the list. */
    selected: string
    /** The items selected for an action (desktop). */
    picked: string[]
    /** New, rename, move, merge, pin, delete, drag and the menus: false on the phone. */
    manage: boolean
    /** The list is filtered: empty categories are left out. */
    filtered: boolean
    /** The list is filtered by text: every category holding something opens. */
    expand: boolean
    pinned: (path: string) => boolean
    hrefFor: (id: string) => string
    /** A click on an item (Ctrl and Shift select). */
    onitem: (e: MouseEvent, id: string) => void
    onitemmenu: (it: ItemSummary, x: number, y: number) => void
    onshow: (path: string) => void
    onnew: (parent: string) => void
    onrename: (path: string) => void
    onmove: (path: string) => void
    onmerge: (path: string) => void
    onpin: (path: string) => void
    ondelete: (path: string, count: number) => void
    ondropcategory: (from: string, to: string) => void
    /** Items dropped on a category; '' is none. */
    ondropitems: (ids: string[], to: string) => void
  } = $props()

  let showEmpties = $state(false)
  let view = $derived(treeShown(nodes, items, open, { hideEmpty, showEmpties, filtered, expand }))
  // The rows the keyboard moves through: the tree, then the empties shown below it.
  let nav = $derived([...view.rows, ...view.empties])
  let paths = $derived(allPaths(nodes))
  const isCategory = (r: TreeRow) => !r.item && r.key !== 'none'

  // svelte-ignore state_referenced_locally
  let focusKey = $state(selected ? 'i:' + selected : '')
  let tree: HTMLUListElement | undefined = $state()
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)

  let dragFrom = $state('')
  /** The item dragged; the selection goes with it when it is in it. */
  let dragItem = $state('')
  let dropKey = $state('')

  /** tabKey is the row the Tab key lands on: the focused one, else the first. */
  let tabKey = $derived(nav.some((r) => r.key === focusKey) ? focusKey : (nav[0]?.key ?? ''))

  function setOpen(key: string, value: boolean) {
    const next = new Set(open)
    if (value) next.add(key)
    else next.delete(key)
    open = next
  }

  async function focusRow(key: string) {
    focusKey = key
    await tick()
    tree?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)?.focus()
  }

  function rowOf(key: string): TreeRow | undefined {
    return nav.find((r) => r.key === key)
  }

  function entries(r: TreeRow): MenuEntry[] {
    return [
      { label: t('categories.menu.new_sub'), icon: Plus, keys: 'N', action: () => onnew(r.path) },
      { label: t('common.rename_ellipsis'), icon: Pencil, keys: 'F2', action: () => onrename(r.path) },
      { label: t('common.move_to'), icon: FolderInput, keys: 'M', action: () => onmove(r.path) },
      { label: t('categories.menu.merge'), icon: Merge, action: () => onmerge(r.path), disabled: mergeTargets(paths, r.path).length === 0 },
      null,
      { label: t('categories.menu.show'), icon: ListFilter, action: () => onshow(r.path) },
      { label: t('categories.menu.pin'), icon: Pin, action: () => onpin(r.path), disabled: pinned(r.path) },
      null,
      { label: t('categories.menu.delete'), icon: Trash, keys: 'Del', danger: true, action: () => ondelete(r.path, r.count) },
    ]
  }

  function openMenu(r: TreeRow | null, x: number, y: number) {
    if (!manage) return
    if (r?.item) {
      focusKey = r.key
      onitemmenu(r.item, x, y)
      return
    }
    if (r && !isCategory(r)) return
    if (r) focusKey = r.key
    menu = { x, y, entries: r ? entries(r) : [{ label: t('categories.menu.new'), icon: Plus, action: () => onnew('') }] }
  }

  function context(e: MouseEvent, r: TreeRow | null) {
    if (!manage) return
    e.preventDefault()
    e.stopPropagation()
    openMenu(r, e.clientX, e.clientY)
  }

  function menuAt(el: Element, r: TreeRow) {
    const b = el.getBoundingClientRect()
    openMenu(r, b.left, b.bottom + 2)
  }

  function click(r: TreeRow) {
    focusKey = r.key
    if (r.parent) setOpen(r.key, !r.open)
  }

  function treeKeys(e: KeyboardEvent) {
    if (e.ctrlKey || e.altKey || e.metaKey) return
    const r = rowOf(focusKey)
    const move = treeMove(nav, r ? focusKey : '', e.key)
    if (move) {
      e.preventDefault()
      if ('focus' in move) focusRow(move.focus)
      else setOpen(move.toggle, move.open)
      return
    }
    if (!r) return
    if (e.key === 'Enter') {
      e.preventDefault()
      if (r.item) location.hash = hrefFor(r.item.id).replace(/^#/, '')
      else if (r.parent) setOpen(r.key, !r.open)
      return
    }
    if (!manage || !isCategory(r)) return
    const el = tree?.querySelector(`[data-key="${CSS.escape(r.key)}"]`)
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key
    const run: Record<string, () => void> = {
      F2: () => onrename(r.path),
      n: () => onnew(r.path),
      m: () => onmove(r.path),
      Delete: () => ondelete(r.path, r.count),
      ContextMenu: () => el && menuAt(el, r),
    }
    const act = e.shiftKey && e.key === 'F10' ? run.ContextMenu : run[k]
    if (!act) return
    e.preventDefault()
    act()
  }

  // Dragging a category onto another nests it; dataTransfer cannot be read while dragging.
  const categoryType = 'application/x-life-category'

  function start(e: DragEvent, r: TreeRow) {
    if (!e.dataTransfer || !isCategory(r)) return
    dragFrom = r.path
    e.dataTransfer.setData(categoryType, r.path)
    e.dataTransfer.effectAllowed = 'move'
  }

  const itemsDragged = 'application/x-life-items'

  function startItem(e: DragEvent, id: string) {
    if (!e.dataTransfer) return
    dragItem = id
    e.dataTransfer.setData(itemsDragged, (picked.includes(id) ? picked : [id]).join(' '))
    e.dataTransfer.effectAllowed = 'move'
  }

  /** hover opens the closed category a drag rests on, to reach what is in it. */
  let hoverKey = ''
  let hoverTimer: ReturnType<typeof setTimeout> | undefined
  function hover(key: string) {
    if (key === hoverKey) return
    clearTimeout(hoverTimer)
    hoverKey = key
    const r = rowOf(key)
    if (r?.parent && !r.open) hoverTimer = setTimeout(() => setOpen(key, true), 700)
  }
  onDestroy(() => clearTimeout(hoverTimer))

  function over(e: DragEvent, key: string, onto: string) {
    if (!manage || !(dragFrom || dragItem)) return
    if (dragItem) {
      e.stopPropagation() // a drop on a row that takes none is not one on the space around it
      hover(key)
      if (!itemsToMove(items, dragItem, picked, onto).length) return
    } else if (dropTarget(dragFrom, onto) === null) return
    else hover(key)
    e.preventDefault()
    e.stopPropagation()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    dropKey = key
  }

  function drop(e: DragEvent, onto: string) {
    if (!manage || !(dragFrom || dragItem)) return
    e.preventDefault()
    e.stopPropagation()
    if (dragItem) {
      const ids = itemsToMove(items, dragItem, picked, onto)
      end()
      if (ids.length) ondropitems(ids, onto)
      return
    }
    const from = dragFrom
    const to = dropTarget(from, onto)
    end()
    if (to !== null) ondropcategory(from, to)
  }

  function end() {
    dragFrom = ''
    dragItem = ''
    dropKey = ''
    hover('')
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="scroll"
  class:droptop={dropKey === 'top'}
  ondragover={(e) => over(e, 'top', '')}
  ondragleave={() => dropKey === 'top' && (dropKey = '')}
  ondrop={(e) => drop(e, '')}
  oncontextmenu={(e) => context(e, null)}
>
  {#snippet row(r: TreeRow)}
    <li
      role="treeitem"
      data-key={r.key}
      aria-level={r.depth + 1}
      aria-expanded={r.parent ? r.open : undefined}
      aria-selected={r.item ? r.item.id === selected : r.key === focusKey}
      tabindex={r.key === tabKey ? 0 : -1}
      onfocus={() => (focusKey = r.key)}
    >
      {#if r.item}
        {@const it = r.item}
        <a
          class="row item"
          class:selected={it.id === selected}
          class:picked={picked.includes(it.id)}
          href={hrefFor(it.id)}
          tabindex="-1"
          class:dragging={dragItem !== '' && (dragItem === it.id || (picked.includes(dragItem) && picked.includes(it.id)))}
          draggable={manage}
          ondragstart={(e) => startItem(e, it.id)}
          ondragend={end}
          ondragover={(e) => dragItem && over(e, treeKey(r.path), r.path)}
          ondragleave={() => dropKey === treeKey(r.path) && (dropKey = '')}
          ondrop={(e) => dragItem && drop(e, r.path)}
          onclick={(e) => ((focusKey = r.key), onitem(e, it.id))}
          oncontextmenu={(e) => context(e, r)}
        >
          {#each { length: r.depth } as _, i (i)}<span class="guide"></span>{/each}
          <span class="chevron none"></span>
          <span class="folder"><TypeIcon type={it.board ? 'board' : it.type} size={15} /></span>
          <span class="name">{it.title || t('items.untitled')}</span>
          {#if it.pinned}<span class="flag" title={t('items.pin.label')}><Pin size={13} /></span>{/if}
          {#if it.published}<span class="flag" title={t('items.published')}><Globe size={13} /></span>{/if}
          {#if it.status}<span class="status">{statusName(it.status)}</span>{/if}
        </a>
      {:else}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div
          class="row"
          class:selected={r.key === focusKey}
          class:dim={r.count === 0}
          class:loose={r.key === 'none'}
          class:drop={dropKey === r.key}
          class:dragging={dragFrom !== '' && dragFrom.toLowerCase() === r.path.toLowerCase()}
          draggable={manage && isCategory(r)}
          onclick={() => click(r)}
          oncontextmenu={(e) => context(e, r)}
          ondragstart={(e) => start(e, r)}
          ondragend={end}
          ondragover={(e) => (isCategory(r) || dragItem) && over(e, r.key, r.path)}
          ondragleave={() => dropKey === r.key && (dropKey = '')}
          ondrop={(e) => (isCategory(r) || dragItem) && drop(e, r.path)}
        >
          {#each { length: r.depth } as _, i (i)}<span class="guide"></span>{/each}
          <button
            class="chevron"
            class:open={r.open}
            class:none={!r.parent}
            tabindex="-1"
            aria-hidden="true"
            onclick={(e) => (e.stopPropagation(), setOpen(r.key, !r.open))}
          ><ChevronRight size={14} /></button>
          <span class="folder"><Folder size={16} /></span>
          <span class="name">{r.key === 'none' ? t('items.no_category') : r.name}</span>
          {#if manage && isCategory(r)}
            <span class="actions">
              <button tabindex="-1" aria-label={t('categories.menu.new_sub')} title={t('categories.menu.new_sub')} onclick={(e) => (e.stopPropagation(), onnew(r.path))}><Plus size={15} /></button>
              <button tabindex="-1" aria-label={t('categories.actions', { name: r.name })} title={t('categories.actions', { name: r.name })} onclick={(e) => (e.stopPropagation(), menuAt(e.currentTarget, r))}><Ellipsis size={15} /></button>
            </span>
          {/if}
          {#if r.count > 0}<span class="count"><CountPill n={r.count} tone="soft" /></span>{/if}
        </div>
      {/if}
    </li>
  {/snippet}

  <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
  <ul class="tree" role="tree" aria-label={t('categories.title')} bind:this={tree} onkeydown={treeKeys}>
    {#each view.rows as r (r.key)}{@render row(r)}{/each}
    {#if hideEmpty && !filtered && view.emptyCount}
      <li class="fold" role="none">
        <button class="foldline" aria-expanded={showEmpties} onclick={() => (showEmpties = !showEmpties)}>
          <span class="chevron" class:open={showEmpties}><ChevronRight size={14} /></span>
          <!-- i18n: categories.empty_n.* -->
          <span class="name">{tx('categories.empty_n.n', { n: view.emptyCount })}</span>
          <span class="show">{showEmpties ? t('categories.hide') : t('categories.show')}</span>
        </button>
      </li>
      {#each view.empties as r (r.key)}{@render row(r)}{/each}
    {/if}
  </ul>
  {#if !view.rows.length}<p class="empty">{filtered ? t('items.empty') : t('categories.none_yet')}</p>{/if}
</div>

{#if manage}<footer class="hint">{t('categories.hint')}</footer>{/if}

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0.4rem 0.4rem 2rem;
  }
  .scroll.droptop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .tree li:focus {
    outline: none;
  }
  .row {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.35rem;
    min-height: 2rem;
    padding: 0 0.5rem 0 0.3rem;
    border-radius: var(--radius);
    color: var(--fg);
    cursor: default;
    user-select: none;
  }
  .row:hover {
    background: var(--bg-hover);
  }
  .row.selected {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .row.selected::before {
    content: '';
    position: absolute;
    left: -0.4rem;
    top: 0.3rem;
    bottom: 0.3rem;
    width: 3px;
    border-radius: 2px;
    background: var(--accent);
  }
  li:focus-visible > .row {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  a.row {
    text-decoration: none;
  }
  .row.item .folder {
    color: var(--fg-faint);
  }
  .row.item.picked {
    background: var(--bg-hover);
  }
  .row.loose .folder {
    color: var(--fg-faint);
  }
  .flag {
    display: inline-flex;
    color: var(--fg-faint);
  }
  .status {
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
  .row.dim {
    color: var(--fg-muted);
  }
  .row.dim .folder {
    color: var(--fg-faint);
  }
  .row.selected .folder {
    color: var(--accent);
  }
  .row.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
    background: var(--accent-soft);
  }
  .row.dragging {
    opacity: 0.4;
  }
  .guide {
    align-self: stretch;
    flex: none;
    width: 1.15rem;
    margin-right: -0.35rem;
    background: linear-gradient(var(--border), var(--border)) no-repeat center / 1px 100%;
  }
  /* A square box: the phone's min-height on buttons (app.css) made it tall,
     and rotating it to open swung the arrow into the folder icon. */
  .chevron {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 1rem;
    height: 1rem;
    min-height: 0;
    border: none;
    padding: 0;
    background: none;
    color: var(--fg-muted);
    transition: transform 0.1s;
  }
  .chevron.open {
    transform: rotate(90deg);
  }
  .chevron.none {
    visibility: hidden;
  }
  .folder {
    display: inline-flex;
    color: var(--warn);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .actions {
    display: none;
    gap: 0.15rem;
  }
  .actions button {
    display: inline-flex;
    border: none;
    padding: 0.2rem;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg-muted);
  }
  .actions button:hover {
    background: var(--control);
    color: var(--fg);
  }
  .row:hover .actions,
  li:focus-visible > .row .actions {
    display: inline-flex;
  }
  .row:hover .count,
  li:focus-visible > .row .count {
    display: none;
  }
  .fold {
    margin-top: 0.4rem;
    padding-top: 0.4rem;
    border-top: 1px solid var(--border);
  }
  .foldline {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    width: 100%;
    min-height: 2rem;
    padding: 0 0.5rem 0 0.3rem;
    border: none;
    border-radius: var(--radius);
    background: none;
    color: var(--fg-faint);
    text-align: left;
    font: inherit;
  }
  .foldline:hover {
    background: var(--bg-hover);
  }
  .show {
    color: var(--accent);
    font-weight: 600;
  }
  .empty {
    padding: 1rem;
    color: var(--fg-muted);
  }
  footer.hint {
    margin: 0;
    color: var(--fg-faint);
    padding: 0.6rem 1.1rem;
    border-top: 1px solid var(--border);
    font-size: var(--text-xs);
  }
  /* The phone: taller rows for a finger. */
  :global(html.mobile) .row,
  :global(html.mobile) .foldline {
    min-height: 2.6rem;
  }
</style>
