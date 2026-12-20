<script lang="ts">
  // The tree view of the Notes, Projects and Articles lists (decisions 0081,
  // 0082, 0109, 0110), drawn by Tree.svelte: the list's items under their
  // categories, with the list's header, filters and order (Items.svelte).
  // Counts include the levels below; empty categories are dimmed or folded
  // into one line, and left out while the list is filtered. On the desktop: +
  // and ⋯ on hover, a right-click menu with shortcuts (F2, N, M, Delete),
  // dragging a category onto another to nest it (onto the empty space: the
  // top level) and items (the selection, when the one dragged is in it) onto a
  // category, an item in one or No category to file them there. The phone
  // browses: a tap folds a category or opens an item.
  import { t, tx } from '../lib/i18n.svelte'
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
  import Tree from './Tree.svelte'
  import CountPill from './ui/CountPill.svelte'
  import TypeIcon from './ui/TypeIcon.svelte'
  import type { CategoryNode, ItemSummary } from '../lib/api'
  import { statusName } from '../lib/fields'
  import { allPaths, itemsToMove, mergeTargets, treeKey, treeShown, type TreeRow } from '../lib/categorytree'
  import { folderMove, TOP, type TreeDrag } from '../lib/treedrag'

  let {
    kind,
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
    /** The type of the items: note, project or article. */
    kind: string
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
  const named = (r: TreeRow): TreeRow => ({ ...r, name: r.item ? r.item.title || t('items.untitled') : r.key === 'none' ? t('items.no_category') : r.name })
  const foldLine: TreeRow = { key: 'empties', name: '', path: '', depth: 0, count: 0, parent: false, open: false, note: true }
  // The tree, then the line of the empties and, when they are shown, those.
  let rows = $derived([...view.rows, ...(hideEmpty && !filtered && view.emptyCount ? [foldLine, ...view.empties] : [])].map(named))
  let paths = $derived(allPaths(nodes))
  const isCategory = (r: TreeRow) => !r.item && r.key !== 'none'

  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)

  function setOpen(r: TreeRow, value: boolean) {
    const next = new Set(open)
    if (value) next.add(r.key)
    else next.delete(r.key)
    open = next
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
    if (r?.item) onitemmenu(r.item, x, y)
    else if (!r || isCategory(r)) menu = { x, y, entries: r ? entries(r) : [{ label: t('categories.menu.new'), icon: Plus, action: () => onnew('') }] }
  }

  function menuAt(e: MouseEvent, r: TreeRow) {
    e.stopPropagation()
    const b = (e.currentTarget as Element).getBoundingClientRect()
    openMenu(r, b.left, b.bottom + 2)
  }

  function key(e: KeyboardEvent, r: TreeRow): boolean {
    if (!manage || !isCategory(r)) return false
    const run: Record<string, () => void> = {
      F2: () => onrename(r.path),
      n: () => onnew(r.path),
      m: () => onmove(r.path),
      Delete: () => ondelete(r.path, r.count),
    }
    const act = run[e.key.length === 1 ? e.key.toLowerCase() : e.key]
    act?.()
    return !!act
  }

  function drag(r: TreeRow): TreeDrag | null {
    if (r.item) return { kind, ids: picked.includes(r.item.id) ? picked : [r.item.id] }
    return isCategory(r) ? { kind, ids: [], folder: r.path } : null
  }

  // A drop on an item goes to its category: that row lights up, when it is shown.
  function into(d: TreeDrag, r: TreeRow | null): string | null {
    if (d.kind !== kind) return null
    if (d.folder) return (!r || isCategory(r)) && folderMove(d, r?.path ?? '') ? (r?.key ?? TOP) : null
    return itemsToMove(items, d.ids, r?.path ?? '').length ? (r ? treeKey(r.path) : TOP) : null
  }

  function dropped(d: TreeDrag, r: TreeRow | null) {
    const onto = r?.path ?? ''
    const m = folderMove(d, onto)
    if (m) ondropcategory(m.from, m.to)
    else ondropitems(itemsToMove(items, d.ids, onto), onto)
  }
</script>

<Tree
  {rows}
  label={t('categories.title')}
  active={selected ? 'i:' + selected : ''}
  hrefOf={(r) => (r.item ? hrefFor(r.item.id) : '')}
  look={(r) => ({ dim: !r.item && r.count === 0, faint: !!r.item || r.key === 'none', picked: !!r.item && picked.includes(r.item.id) })}
  onopen={setOpen}
  onpick={(e, r) => r.item && onitem(e, r.item.id)}
  onmenu={manage ? openMenu : undefined}
  onkey={key}
  drag={manage ? drag : undefined}
  into={manage ? into : undefined}
  ondropped={dropped}
>
  {#snippet icon(r)}
    {#if r.item}<TypeIcon type={r.item.board ? 'board' : r.item.type} size={15} />{:else}<Folder size={16} />{/if}
  {/snippet}
  {#snippet actions(r)}
    {#if manage && isCategory(r)}
      <button tabindex="-1" aria-label={t('categories.menu.new_sub')} title={t('categories.menu.new_sub')} onclick={(e) => (e.stopPropagation(), onnew(r.path))}><Plus size={15} /></button>
      <button tabindex="-1" aria-label={t('categories.actions', { name: r.name })} title={t('categories.actions', { name: r.name })} onclick={(e) => menuAt(e, r)}><Ellipsis size={15} /></button>
    {/if}
  {/snippet}
  {#snippet trail(r)}
    {#if r.item}
      {#if r.item.pinned}<span class="flag" title={t('items.pin.label')}><Pin size={13} /></span>{/if}
      {#if r.item.published}<span class="flag" title={t('items.published')}><Globe size={13} /></span>{/if}
      {#if r.item.status}<span class="status">{statusName(r.item.status)}</span>{/if}
    {:else if r.count > 0}<CountPill n={r.count} tone="soft" />{/if}
  {/snippet}
  {#snippet note()}
    <button class="foldline" aria-expanded={showEmpties} onclick={() => (showEmpties = !showEmpties)}>
      <span class="chevron" class:open={showEmpties}><ChevronRight size={14} /></span>
      <!-- i18n: categories.empty_n.* -->
      <span class="name">{tx('categories.empty_n.n', { n: view.emptyCount })}</span>
      <span class="show">{showEmpties ? t('categories.hide') : t('categories.show')}</span>
    </button>
  {/snippet}
  {#snippet foot()}
    {#if !view.rows.length}<p class="empty">{filtered ? t('items.empty') : t('categories.none_yet')}</p>{/if}
  {/snippet}
</Tree>

{#if manage}<footer class="hint">{t('categories.hint')}</footer>{/if}

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .flag {
    display: inline-flex;
    color: var(--fg-faint);
  }
  .status {
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
  .foldline {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    width: 100%;
    min-height: 2rem;
    margin-top: 0.4rem;
    padding: 0 0.5rem 0 0.3rem;
    border: none;
    border-top: 1px solid var(--border);
    background: none;
    color: var(--fg-faint);
    text-align: left;
    font: inherit;
  }
  .foldline:hover {
    background: var(--bg-hover);
  }
  .foldline .name {
    flex: 1;
  }
  .chevron {
    display: inline-flex;
    transition: transform 0.1s;
  }
  .chevron.open {
    transform: rotate(90deg);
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
  :global(html.mobile) .foldline {
    min-height: 2.6rem;
  }
</style>
