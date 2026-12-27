<script lang="ts" generics="R extends TreeRow">
  // The one tree of the app (decision 0138): notes, projects and articles
  // under their categories, the folders of Feeds, of Bookmarks and of the
  // shares in Files. It draws the rows it is given (lib/tree.ts) and does
  // what is the same everywhere: indentation, folding, the row selected, the
  // keyboard (arrows move and fold, Enter opens), the right-click menu and
  // dragging (decisions 0135, 0137): a row onto another or onto the empty
  // space; a closed row a drag rests on opens. A screen gives the rows, what
  // they show and what a move does. On the phone nothing drags.
  import { onDestroy, tick, type Snippet } from 'svelte'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import { t } from '../lib/i18n.svelte'
  import { app } from '../lib/state.svelte'
  import { keepRows, treeMove, type TreeRow } from '../lib/tree'
  import { draggedOver, startDrag, TOP, type TreeDrag } from '../lib/treedrag'

  let {
    rows: given,
    label,
    active = '',
    icon,
    trail,
    actions,
    acts,
    note,
    foot,
    hrefOf,
    titleOf,
    look,
    inline = false,
    onopen,
    onpick,
    onmenu,
    onkey,
    drag,
    into,
    ondropped,
    dropLabel,
  }: {
    rows: R[]
    /** The tree's name for screen readers. */
    label: string
    /** The key of the row shown beside the tree. */
    active?: string
    icon: Snippet<[R]>
    /** At the end of a row: a count, a status, a flag. */
    trail?: Snippet<[R]>
    /** Buttons in place of trail while the pointer or the focus is on the row. */
    actions?: Snippet<[R]>
    /** The rows that have actions. */
    acts?: (r: R) => boolean
    /** Draws the rows that are notes. */
    note?: Snippet<[R]>
    /** Below the rows, in what scrolls. */
    foot?: Snippet
    /** Where a click on the row goes; '' for a row that only opens and closes. */
    hrefOf?: (r: R) => string
    titleOf?: (r: R) => string
    look?: (r: R) => { dim?: boolean; faint?: boolean; strong?: boolean; picked?: boolean }
    /** Does not scroll by itself: what is around it does. */
    inline?: boolean
    onopen: (r: R, open: boolean) => void
    /** A click on a row with an address; preventDefault keeps it here. */
    onpick?: (e: MouseEvent, r: R) => void
    /** The menu of a row, or of the empty space (null). */
    onmenu?: (r: R | null, x: number, y: number) => void
    /** A key the tree does not use itself, on row r; true when it did something. */
    onkey?: (e: KeyboardEvent, r: R) => boolean
    /** What dragging the row carries; null for one that does not drag. */
    drag?: (r: R) => TreeDrag | null
    /** The key of the row a drop on r (null: the empty space, TOP) goes to, or null when it is not taken. */
    into?: (d: TreeDrag, r: R | null) => string | null
    ondropped?: (d: TreeDrag, r: R | null) => void
    /** What the row a drop goes to says in place of its trail. */
    dropLabel?: (d: TreeDrag) => string
  } = $props()

  // The rows that did not change stay the same objects, so they are not drawn again.
  let before = new Map<string, R>()
  let rows = $derived.by(() => {
    const kept = keepRows(before, given)
    before = new Map(kept.map((r) => [r.key, r]))
    return kept
  })

  // svelte-ignore state_referenced_locally
  let focusKey = $state(active)
  let list: HTMLUListElement | undefined = $state()
  let dropKey = $state('')
  let dropText = $state('')
  /** The keys of the rows being dragged: those of the same drag fade together. */
  let dragKeys: string[] = $state([])

  /** tabKey is the row the Tab key lands on: the focused one, else the active one, else the first. */
  let tabKey = $derived.by(() => {
    const has = (k: string) => rows.some((r) => r.key === k && !r.note)
    return has(focusKey) ? focusKey : has(active) ? active : (rows.find((r) => !r.note)?.key ?? '')
  })

  const address = (r: R) => hrefOf?.(r) ?? ''
  const at = (key: string) => list?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)
  const rowOf = (key: string) => rows.find((r) => r.key === key)

  function click(e: MouseEvent, r: R) {
    focusKey = r.key
    if (address(r)) onpick?.(e, r)
    else if (r.parent) onopen(r, !r.open)
  }

  function twist(e: MouseEvent, r: R) {
    e.preventDefault()
    e.stopPropagation()
    onopen(r, !r.open)
  }

  function context(e: MouseEvent, r: R | null) {
    if (!onmenu) return
    e.preventDefault()
    e.stopPropagation()
    if (r) focusKey = r.key
    onmenu(r, e.clientX, e.clientY)
  }

  async function keys(e: KeyboardEvent) {
    if (e.ctrlKey || e.altKey || e.metaKey) return
    const r = rowOf(focusKey)
    const move = treeMove(rows, r ? focusKey : '', e.key)
    if (move) {
      e.preventDefault()
      if ('toggle' in move) return onopen(rowOf(move.toggle)!, move.open)
      focusKey = move.focus
      await tick()
      at(move.focus)?.focus()
      return
    }
    if (!r) return
    if (e.key === 'Enter') {
      e.preventDefault()
      if (address(r)) location.hash = address(r).replace(/^#/, '')
      else if (r.parent) onopen(r, !r.open)
    } else if (onmenu && (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10'))) {
      e.preventDefault()
      const b = at(r.key)?.getBoundingClientRect()
      if (b) onmenu(r, b.left, b.bottom + 2)
    } else if (onkey?.(e, r)) e.preventDefault()
  }

  function start(e: DragEvent, r: R) {
    const d = drag?.(r)
    if (!d) return
    startDrag(e, d)
    dragKeys = rows.filter((x) => x.key === r.key || (!d.folder && drag?.(x)?.ids.join('\0') === d.ids.join('\0'))).map((x) => x.key)
  }

  // A closed row a drag rests on opens, to reach what is in it. Leaving does
  // not stop it: going from a row's icon to its name is a leave as well.
  let hoverKey = ''
  let hoverTimer: ReturnType<typeof setTimeout> | undefined
  function hover(r: R | null) {
    const key = r?.key ?? ''
    if (key === hoverKey) return
    clearTimeout(hoverTimer)
    hoverKey = key
    if (!r?.parent || r.open) return
    hoverTimer = setTimeout(() => {
      hoverKey = ''
      const now = rowOf(key)
      if (now?.parent && !now.open) onopen(now, true)
    }, 700)
  }
  onDestroy(() => clearTimeout(hoverTimer))

  function over(e: DragEvent, r: R | null) {
    const d = into && draggedOver(e)
    if (!d) return
    e.stopPropagation() // a row that takes none is not the empty space around it
    hover(r)
    dropKey = into!(d, r) ?? ''
    if (!dropKey) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    dropText = dropLabel?.(d) ?? ''
  }

  function drop(e: DragEvent, r: R | null) {
    const d = into && draggedOver(e)
    if (!d) return
    e.preventDefault()
    e.stopPropagation()
    const taken = into!(d, r) !== null
    end()
    if (taken) ondropped?.(d, r)
  }

  function end() {
    dropKey = ''
    dragKeys = []
    hover(null)
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="tree"
  class:inline
  class:drop={dropKey === TOP}
  ondragover={(e) => over(e, null)}
  ondragleave={() => (dropKey = '')}
  ondrop={(e) => drop(e, null)}
  oncontextmenu={(e) => context(e, null)}
>
  <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
  <ul role="tree" aria-label={label} bind:this={list} onkeydown={keys}>
    {#each rows as r (r.key)}
      {#if r.note}
        <li role="none" style:--depth={r.depth}>{@render note?.(r)}</li>
      {:else}
        {@const l = look?.(r) ?? {}}
        {@const href = address(r)}
        <li
          role="treeitem"
          data-key={r.key}
          aria-level={r.depth + 1}
          aria-expanded={r.parent ? r.open : undefined}
          aria-selected={r.key === active || (!href && r.key === focusKey)}
          tabindex={r.key === tabKey ? 0 : -1}
          onfocus={() => (focusKey = r.key)}
        >
          <!-- Always an <a>, with no address for a row that only opens: a svelte:element
               sets every attribute and handler again at each change, on every row. -->
          <!-- svelte-ignore a11y_missing_attribute, a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_no_noninteractive_tabindex -->
          <a
            class="row"
            class:selected={r.key === active || (!href && r.key === focusKey)}
            class:dim={l.dim}
            class:faint={l.faint}
            class:strong={l.strong}
            class:picked={l.picked}
            class:drop={dropKey === r.key}
            class:dragging={dragKeys.includes(r.key)}
            href={href || undefined}
            tabindex={href ? -1 : undefined}
            title={titleOf?.(r)}
            draggable={!app.mobile && !!drag?.(r)}
            onclick={(e) => click(e, r)}
            oncontextmenu={(e) => context(e, r)}
            ondragstart={(e) => start(e, r)}
            ondragend={end}
            ondragover={(e) => over(e, r)}
            ondrop={(e) => drop(e, r)}
          >
            {#each { length: r.depth } as _, i (i)}<span class="guide"></span>{/each}
            {#if r.parent}
              <button
                class="chevron"
                class:open={r.open}
                tabindex="-1"
                aria-label={r.open ? t('filetree.close', { name: r.name }) : t('movefolder.open', { name: r.name })}
                onclick={(e) => twist(e, r)}><ChevronRight size={14} /></button
              >
            {:else}<span class="chevron"></span>{/if}
            <span class="icon">{@render icon(r)}</span>
            <span class="name">{r.name}</span>
            {#if dropKey === r.key && dropText}
              <span class="here">{dropText}</span>
            {:else}
              {@const act = !!actions && !!acts?.(r)}
              {#if act}<span class="actions">{@render actions!(r)}</span>{/if}
              {#if trail}<span class="trail" class:swap={act}>{@render trail(r)}</span>{/if}
            {/if}
          </a>
        </li>
      {/if}
    {/each}
  </ul>
  {@render foot?.()}
</div>

<style>
  .tree {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0.4rem 0.4rem 2rem;
  }
  .tree.inline {
    flex: none;
    overflow: visible;
    padding: 0;
  }
  .tree.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li:focus {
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
    text-decoration: none;
    cursor: default;
    user-select: none;
  }
  .row[href] {
    cursor: pointer;
  }
  .row:hover,
  .row.picked {
    background: var(--bg-hover);
  }
  .row.strong {
    font-weight: 600;
  }
  .row.selected {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .row.selected::before {
    content: '';
    position: absolute;
    left: 0;
    top: 0.3rem;
    bottom: 0.3rem;
    width: 3px;
    border-radius: 2px;
    background: var(--accent);
  }
  li:focus-visible > .row {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .row.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
    background: var(--accent-soft);
  }
  .row.dragging {
    opacity: 0.4;
  }
  /* A border, not a gradient: a gradient per row made each repaint slow. */
  .guide {
    align-self: stretch;
    flex: none;
    width: 0.575rem;
    margin: 0 -0.35rem 0 0.575rem;
    border-left: 1px solid var(--border);
  }
  /* A square box: the phone's min-height on buttons (app.css) made it tall,
     and rotating it to open swung the arrow into the icon. */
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
  .icon {
    display: inline-flex;
    flex: none;
    color: var(--warn);
  }
  .row.faint .icon,
  .row.dim .icon {
    color: var(--fg-faint);
  }
  .row.dim {
    color: var(--fg-muted);
  }
  .row.selected .icon {
    color: var(--accent);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .here {
    flex: none;
    color: var(--accent);
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .trail {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 0.35rem;
    font-weight: 400;
  }
  .actions {
    display: none;
    gap: 0.15rem;
  }
  .actions :global(button) {
    display: inline-flex;
    border: none;
    padding: 0.2rem;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg-muted);
  }
  .actions :global(button:hover) {
    background: var(--control);
    color: var(--fg);
  }
  .row:hover .actions,
  li:focus-visible > .row .actions {
    display: inline-flex;
  }
  .row:hover .swap,
  li:focus-visible > .row .swap {
    display: none;
  }
  /* The phone: taller rows for a finger. */
  :global(html.mobile) .row {
    min-height: 2.6rem;
  }
</style>
