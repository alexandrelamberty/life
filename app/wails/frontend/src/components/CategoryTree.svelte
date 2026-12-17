<script lang="ts">
  // The Categories panel of the Notes, Projects and Articles lists
  // (decisions 0081, 0082, 0109): the category tree with counts that
  // include the levels below, empties dimmed or folded into one line, a
  // filter that marks the matches, keeps the levels above them open and
  // lists the items filed in them. On the desktop: + and ⋯ on hover, a
  // right-click menu with shortcuts, dragging a category onto another to
  // nest it (onto the empty space: the top level), and the keyboard
  // (arrows move and fold, Enter shows its items, F2, N, M, Delete). The
  // phone browses: a tap shows the category's items.
  import { t, tx, typesName } from '../lib/i18n.svelte'
  import { tick } from 'svelte'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import ChevronsDownUp from '@lucide/svelte/icons/chevrons-down-up'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import FileText from '@lucide/svelte/icons/file-text'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import List from '@lucide/svelte/icons/list'
  import ListFilter from '@lucide/svelte/icons/list-filter'
  import Merge from '@lucide/svelte/icons/merge'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import Trash from '@lucide/svelte/icons/trash'
  import ContextMenu, { type MenuEntry } from './ContextMenu.svelte'
  import IconButton from './IconButton.svelte'
  import CountPill from './ui/CountPill.svelte'
  import type { CategoryNode, ItemSummary } from '../lib/api'
  import { allPaths, dropTarget, inMatches, marks, mergeTargets, treeKey, treeMove, treeShown, type TreeRow } from '../lib/categorytree'
  import { crumbs } from '../lib/itemview'

  let {
    nodes,
    items,
    open = $bindable(),
    hideEmpty = $bindable(),
    current,
    kind,
    manage,
    filtered,
    pinned,
    hrefFor,
    onshow,
    onlist,
    onclearfilters,
    onnew,
    onrename,
    onmove,
    onmerge,
    onpin,
    ondelete,
    ondropcategory,
  }: {
    nodes: CategoryNode[]
    /** The items of the type, with the list's filters: the counts and the matches. */
    items: ItemSummary[]
    open: Set<string>
    hideEmpty: boolean
    /** The category the list shows: selected at first. */
    current: string
    /** The item type, for "In notes". */
    kind: string
    /** New, rename, move, merge, pin, delete, drag and the menu: false on the phone. */
    manage: boolean
    /** The list's filters count: the counts follow them. */
    filtered: boolean
    pinned: (path: string) => boolean
    hrefFor: (id: string) => string
    onshow: (path: string) => void
    onlist: () => void
    onclearfilters: () => void
    onnew: (parent: string) => void
    onrename: (path: string) => void
    onmove: (path: string) => void
    onmerge: (path: string) => void
    onpin: (path: string) => void
    ondelete: (path: string, count: number) => void
    ondropcategory: (from: string, to: string) => void
  } = $props()

  const shownNotes = 8

  let query = $state('')
  let showEmpties = $state(false)
  let view = $derived(treeShown(nodes, items, open, { hideEmpty, showEmpties, query }))
  // The rows the keyboard moves through: the tree, then the empties shown below it.
  let nav = $derived([...view.rows, ...view.empties])
  let found = $derived(query.trim() ? inMatches(items, view.rows) : [])
  let paths = $derived(allPaths(nodes))
  let searching = $derived(query.trim() !== '')

  // svelte-ignore state_referenced_locally
  let focusKey = $state(current ? treeKey(current) : '')
  let tree: HTMLUListElement | undefined = $state()
  let field: HTMLInputElement | undefined = $state()
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)

  let dragFrom = $state('')
  let dropKey = $state('')

  /** tabKey is the row the Tab key lands on: the selected one, else the first. */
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
      { label: t('categories.menu.show'), icon: ListFilter, keys: '↵', action: () => onshow(r.path) },
      { label: t('categories.menu.pin'), icon: Pin, action: () => onpin(r.path), disabled: pinned(r.path) },
      null,
      { label: t('categories.menu.delete'), icon: Trash, keys: 'Del', danger: true, action: () => ondelete(r.path, r.count) },
    ]
  }

  function openMenu(r: TreeRow | null, x: number, y: number) {
    if (!manage) return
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
    if (!manage) return onshow(r.path)
    focusKey = r.key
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
    if (e.key === 'Escape' && searching) {
      e.preventDefault()
      query = ''
      return
    }
    if (!r) return
    if (e.key === 'Enter') {
      e.preventDefault()
      onshow(r.path)
      return
    }
    if (!manage) return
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

  function fieldKeys(e: KeyboardEvent) {
    const first = view.rows.find((r) => r.match)
    if (e.key === 'Escape') {
      if (!query) return
      e.preventDefault()
      e.stopPropagation()
      query = ''
    } else if (e.key === 'Enter' && first) {
      e.preventDefault()
      onshow(first.path)
    } else if (e.key === 'ArrowDown' && nav.length) {
      e.preventDefault()
      focusRow((first ?? nav[0]).key)
    }
  }

  // Dragging a category onto another nests it; dataTransfer cannot be read while dragging.
  const categoryType = 'application/x-life-category'

  function start(e: DragEvent, r: TreeRow) {
    if (!e.dataTransfer) return
    dragFrom = r.path
    e.dataTransfer.setData(categoryType, r.path)
    e.dataTransfer.effectAllowed = 'move'
  }

  function over(e: DragEvent, key: string, onto: string) {
    if (!manage || !dragFrom || dropTarget(dragFrom, onto) === null) return
    e.preventDefault()
    e.stopPropagation()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    dropKey = key
  }

  function drop(e: DragEvent, onto: string) {
    if (!manage || !dragFrom) return
    e.preventDefault()
    e.stopPropagation()
    const from = dragFrom
    const to = dropTarget(from, onto)
    end()
    if (to !== null) ondropcategory(from, to)
  }

  function end() {
    dragFrom = ''
    dropKey = ''
  }
</script>

<section class="cats" aria-label={t('categories.title')}>
  <header>
    <h2>{t('categories.title')}</h2>
    <span class="n">{view.all}</span>
    <span class="spacer"></span>
    <IconButton flat size={16} icon={EyeOff} label={t('categories.hide_empty')} pressed={hideEmpty} onclick={() => ((hideEmpty = !hideEmpty), (showEmpties = false))} />
    <IconButton flat size={16} icon={ChevronsDownUp} label={t('categories.collapse')} onclick={() => (open = new Set())} />
    {#if manage}<IconButton flat size={16} icon={Plus} label={t('categories.new')} onclick={() => onnew('')} />{/if}
    <IconButton flat size={16} icon={List} label={t('items.view.list')} onclick={onlist} />
  </header>
  <label class="field" class:active={searching}>
    <Search size={15} />
    <input bind:this={field} bind:value={query} onkeydown={fieldKeys} placeholder={t('categories.filter')} aria-label={t('categories.filter')} spellcheck="false" />
    <!-- i18n: categories.matches.* -->
    {#if searching}<span class="matches">{tx('categories.matches.n', { n: view.matches })}</span>{/if}
  </label>
  {#if filtered}
    <p class="filtered">{t('categories.filtered')} <button class="link" onclick={onclearfilters}>{t('categories.filtered.clear')}</button></p>
  {/if}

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
        aria-selected={r.key === focusKey}
        tabindex={r.key === tabKey ? 0 : -1}
        onfocus={() => (focusKey = r.key)}
      >
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div
          class="row"
          class:selected={r.key === focusKey}
          class:dim={r.count === 0}
          class:drop={dropKey === r.key}
          class:dragging={dragFrom !== '' && dragFrom.toLowerCase() === r.path.toLowerCase()}
          draggable={manage}
          onclick={() => click(r)}
          ondblclick={() => manage && onshow(r.path)}
          oncontextmenu={(e) => context(e, r)}
          ondragstart={(e) => start(e, r)}
          ondragend={end}
          ondragover={(e) => over(e, r.key, r.path)}
          ondragleave={() => dropKey === r.key && (dropKey = '')}
          ondrop={(e) => drop(e, r.path)}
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
          <span class="name">{#each marks(r.name, query) as m, i (i)}{#if m.hit}<mark>{m.text}</mark>{:else}{m.text}{/if}{/each}</span>
          {#if manage}
            <span class="actions">
              <button tabindex="-1" aria-label={t('categories.menu.new_sub')} title={t('categories.menu.new_sub')} onclick={(e) => (e.stopPropagation(), onnew(r.path))}><Plus size={15} /></button>
              <button tabindex="-1" aria-label={t('categories.actions', { name: r.name })} title={t('categories.actions', { name: r.name })} onclick={(e) => (e.stopPropagation(), menuAt(e.currentTarget, r))}><Ellipsis size={15} /></button>
            </span>
          {/if}
          {#if r.count > 0}<span class="count"><CountPill n={r.count} tone="soft" /></span>{/if}
        </div>
      </li>
    {/snippet}

    <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
    <ul class="tree" role="tree" aria-label={t('categories.title')} bind:this={tree} onkeydown={treeKeys}>
      {#each view.rows as r (r.key)}{@render row(r)}{/each}
      {#if hideEmpty && !searching && view.emptyCount}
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
    {#if !view.rows.length && !searching}<p class="empty">{t('categories.none_yet')}</p>{/if}

    {#if searching}
      <h3 class="section-label">{t('categories.in', { type: typesName(kind) })}</h3>
      <ul class="found">
        {#each found.slice(0, shownNotes) as it (it.id)}
          <li>
            <a href={hrefFor(it.id)}>
              <FileText size={15} />
              <span class="title">{it.title || t('items.untitled')}</span>
              <span class="where">{crumbs(it.category ?? '').map((c) => c.label).join(' › ')}</span>
            </a>
          </li>
        {:else}
          <li class="none">{t('categories.in.none')}</li>
        {/each}
      </ul>
      {#if found.length > shownNotes}<p class="hint">{t('categories.in.more', { n: found.length - shownNotes })}</p>{/if}
      <p class="hint">{t('categories.search_hint')}</p>
    {/if}
  </div>

  {#if manage}<footer class="hint">{t('categories.hint')}</footer>{/if}
</section>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .cats {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.9rem 0.75rem 0.5rem 1.1rem;
  }
  h2 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 650;
  }
  .n {
    margin-left: 0.4rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .spacer {
    flex: 1;
  }
  .field {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin: 0.25rem 0.9rem 0.6rem;
    padding: 0.4rem 0.65rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .field.active,
  .field:focus-within {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .field input {
    flex: 1;
    min-width: 0;
    border: none;
    padding: 0;
    background: transparent;
    color: var(--fg);
    outline: none;
    box-shadow: none;
  }
  .matches {
    color: var(--fg-faint);
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .filtered {
    margin: -0.2rem 1.1rem 0.5rem;
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
  .link {
    border: none;
    padding: 0;
    background: none;
    color: var(--link);
    font: inherit;
    cursor: pointer;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    border-top: 1px solid var(--border);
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
  .chevron {
    display: inline-flex;
    flex: none;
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
  mark {
    padding: 0 1px;
    border-radius: 3px;
    background: var(--warn-soft);
    color: inherit;
    font-weight: 600;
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
  .section-label {
    margin: 1.2rem 0.6rem 0.4rem;
  }
  .found a {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    min-height: 2rem;
    padding: 0 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
  }
  .found a:hover {
    background: var(--bg-hover);
  }
  .found :global(svg) {
    flex: none;
    color: var(--fg-faint);
  }
  .found .title {
    flex: none;
    max-width: 55%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .found .where {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--fg-faint);
    font-size: var(--text-sm);
    text-align: right;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .found .none {
    padding: 0.3rem 0.6rem;
    color: var(--fg-faint);
  }
  .hint {
    margin: 0.6rem 0.6rem 0;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  footer.hint {
    margin: 0;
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
