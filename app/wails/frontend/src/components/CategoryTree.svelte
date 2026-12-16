<script lang="ts">
  // The tree view of the Notes, Projects and Articles lists (decisions 0081,
  // 0082): categories with their items under them. A click on a category
  // opens or closes it. On the desktop, Ctrl+ and Shift+click select items,
  // a right click opens a menu, and dragging moves: items onto a category
  // (or No category), a category onto another (or the empty space: the top
  // level). The phone gets the tree to browse, nothing else.
  import { t } from '../lib/i18n.svelte'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import FolderClosed from '@lucide/svelte/icons/folder-closed'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Pin from '@lucide/svelte/icons/pin'
  import type { CategoryNode, ItemSummary } from '../lib/api'
  import { dropTarget, shownItems, treeRows, type TreeRow } from '../lib/categorytree'
  import { dragged, moveData, moveType, mods, readMove, selecting, type Mods, type Selection } from '../lib/move'

  let {
    nodes,
    items,
    open = $bindable(),
    selectedId,
    sel,
    manage,
    hrefFor,
    onselect,
    onkey,
    ondropitems,
    ondropcategory,
    oncontext,
  }: {
    nodes: CategoryNode[]
    items: ItemSummary[]
    open: Set<string>
    selectedId: string
    sel: Selection
    /** Selecting, dragging and the menu: false on the phone. */
    manage: boolean
    hrefFor: (id: string) => string
    onselect: (id: string, m: Mods, order: string[]) => void
    onkey: (e: KeyboardEvent, order: string[]) => void
    ondropitems: (ids: string[], category: string) => void
    ondropcategory: (from: string, to: string) => void
    oncontext: (row: TreeRow | null, x: number, y: number) => void
  } = $props()

  const categoryType = 'application/x-life-category'
  let rows = $derived(treeRows(nodes, items, open))
  let order = $derived(shownItems(rows))
  let dropKey = $state('')
  let dragCategory = '' // the category being dragged: dataTransfer is unreadable while dragging

  function toggle(r: TreeRow) {
    const next = new Set(open)
    if (next.has(r.key)) next.delete(r.key)
    else next.add(r.key)
    open = next
  }

  function clickItem(e: MouseEvent, id: string) {
    if (!manage) return
    const m = mods(e)
    if (!selecting(m)) return
    e.preventDefault()
    onselect(id, m, order)
  }

  function startItems(e: DragEvent, id: string) {
    if (!e.dataTransfer) return
    e.dataTransfer.setData(moveType('item'), moveData('item', dragged(sel, id)))
    e.dataTransfer.effectAllowed = 'move'
  }

  function startCategory(e: DragEvent, path: string) {
    if (!e.dataTransfer) return
    dragCategory = path
    e.dataTransfer.setData(categoryType, path)
    e.dataTransfer.effectAllowed = 'move'
  }

  /** target is the category a drop on r lands in: '' for No category and the empty space. */
  function accepts(e: DragEvent, target: string): boolean {
    const types = e.dataTransfer?.types ?? []
    if (types.includes(moveType('item'))) return true
    return types.includes(categoryType) && dragCategory !== '' && dropTarget(dragCategory, target) !== null
  }

  function over(e: DragEvent, key: string, target: string) {
    if (!manage || !accepts(e, target)) return
    e.preventDefault()
    e.stopPropagation()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    dropKey = key
  }

  function drop(e: DragEvent, target: string) {
    if (!manage || !e.dataTransfer) return
    e.preventDefault()
    e.stopPropagation()
    dropKey = ''
    const moved = readMove(e.dataTransfer.getData(moveType('item')), 'item')
    if (moved) {
      ondropitems(moved.ids, target)
      return
    }
    const from = e.dataTransfer.getData(categoryType)
    const to = from ? dropTarget(from, target) : null
    if (from && to !== null) ondropcategory(from, to)
  }

  function context(e: MouseEvent, r: TreeRow | null) {
    if (!manage) return
    e.preventDefault()
    e.stopPropagation()
    oncontext(r, e.clientX, e.clientY)
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<ul
  class="tree"
  class:droptop={dropKey === 'top'}
  tabindex="0"
  onkeydown={(e) => onkey(e, order)}
  ondragover={(e) => over(e, 'top', '')}
  ondragleave={() => dropKey === 'top' && (dropKey = '')}
  ondrop={(e) => drop(e, '')}
  ondragend={() => ((dragCategory = ''), (dropKey = ''))}
  oncontextmenu={(e) => context(e, null)}
>
  {#each rows as r (r.key)}
    {#if r.kind === 'item' && r.item}
      {@const it = r.item}
      <li class="item" class:selected={it.id === selectedId} class:picked={sel.ids.includes(it.id)} style:--depth={r.depth}>
        <a
          href={hrefFor(it.id)}
          draggable={manage}
          onclick={(e) => clickItem(e, it.id)}
          ondragstart={(e) => startItems(e, it.id)}
          oncontextmenu={(e) => context(e, r)}
        >
          {#if it.pinned}<span class="pin" aria-label={t('items.pin.label')}><Pin size={13} /></span>{/if}
          <span class="name">{it.title || t('common.untitled')}</span>
          {#if it.archived}<span class="muted small">{t('props.archived')}</span>{/if}
        </a>
      </li>
    {:else}
      <li class="category" class:drop={dropKey === r.key} class:none={r.kind === 'none'} style:--depth={r.depth}>
        <button
          aria-expanded={r.parent ? r.open : undefined}
          draggable={manage && r.kind === 'category'}
          onclick={() => toggle(r)}
          ondragstart={(e) => startCategory(e, r.path)}
          ondragover={(e) => over(e, r.key, r.path)}
          ondragleave={() => dropKey === r.key && (dropKey = '')}
          ondrop={(e) => drop(e, r.path)}
          oncontextmenu={(e) => context(e, r)}
        >
          <span class="chevron" class:open={r.open} class:hidden={!r.parent}><ChevronRight size={14} /></span>
          {#if r.open}<FolderOpen size={15} />{:else}<FolderClosed size={15} />{/if}
          <span class="name" class:muted={r.kind === 'none' || r.empty}>{r.name}</span>
          <span class="count muted">{r.empty ? t('categories.empty') : r.count}</span>
        </button>
      </li>
    {/if}
  {:else}
    <li class="empty">{t('items.empty')}</li>
  {/each}
</ul>

<style>
  .tree {
    overflow-y: auto;
    flex: 1;
    border-top: 1px solid var(--border);
    margin: 0;
    padding: 0.25rem 0 2rem;
    list-style: none;
  }
  .tree:focus {
    outline: none;
  }
  .tree.droptop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  li > a,
  li > button {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    width: 100%;
    box-sizing: border-box;
    padding: 0.2rem 0.75rem 0.2rem calc(0.75rem + var(--depth) * 1.1rem);
    border: none;
    border-radius: 0;
    background: transparent;
    color: var(--fg);
    text-align: left;
    text-decoration: none;
    font: inherit;
    min-height: 1.9rem;
  }
  li.item > a {
    padding-left: calc(0.75rem + var(--depth) * 1.1rem + 14px + 0.35rem);
  }
  li > a:hover,
  li > button:hover {
    background: var(--bg-hover);
  }
  li.selected > a {
    background: var(--bg-alt);
    font-weight: 600;
  }
  li.picked > a {
    background: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  li.drop > button {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .chevron {
    display: inline-flex;
    transition: transform 0.1s;
  }
  .chevron.open {
    transform: rotate(90deg);
  }
  .chevron.hidden {
    visibility: hidden;
  }
  .pin {
    display: inline-flex;
    color: var(--accent);
  }
  .count,
  .small {
    font-size: 0.8em;
  }
  .empty {
    padding: 1rem;
    color: var(--fg-muted);
  }
  /* The phone: taller rows for a finger. */
  :global(html.mobile) li > a,
  :global(html.mobile) li > button {
    min-height: 2.6rem;
  }
</style>
