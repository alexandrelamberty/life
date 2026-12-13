<script lang="ts">
  // The handle on the inner edge of a side column (decision 0060): drag it
  // to resize the column, arrows (Shift: further), Home and End from the
  // keyboard, double-click for the default width. It sits inside the
  // column, which must be position: relative; or, beside a column that
  // scrolls, in the grid itself (position: relative) with gridColumn set to
  // the column's and target to the column. The width is kept per device
  // (app.setColumnWidth) and the screen applies it. Desktop only.
  import { columns, dragWidth, keyWidth, type ColumnKey } from '../lib/columns'
  import { app } from '../lib/state.svelte'

  let {
    column,
    label,
    gridColumn,
    target,
  }: {
    column: ColumnKey
    label: string
    /** placed in this column of the parent grid instead of inside the column */
    gridColumn?: string
    /** the column, when the splitter is not inside it */
    target?: HTMLElement
  } = $props()

  let handle: HTMLElement | undefined = $state()
  let start = 0
  let x0 = 0
  let dragging = $state(false)

  /** current is the column's width on screen: the stored one, else as laid out. */
  function current(): number {
    const el = target ?? handle?.parentElement
    return app.columnWidths[column] ?? el?.getBoundingClientRect().width ?? columns[column].min
  }

  function down(e: PointerEvent) {
    if (e.button !== 0 || !handle) return
    e.preventDefault()
    start = current()
    x0 = e.clientX
    dragging = true
    handle.setPointerCapture(e.pointerId)
  }

  function move(e: PointerEvent) {
    if (!dragging) return
    app.setColumnWidth(column, dragWidth(column, start, e.clientX - x0, window.innerWidth))
  }

  function up(e: PointerEvent) {
    if (!dragging) return
    dragging = false
    handle?.releasePointerCapture(e.pointerId)
  }

  function key(e: KeyboardEvent) {
    const w = keyWidth(column, current(), e.key, e.shiftKey, window.innerWidth)
    if (w === null) return
    e.preventDefault()
    app.setColumnWidth(column, w)
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  bind:this={handle}
  class="splitter {columns[column].side}"
  class:dragging
  role="separator"
  aria-orientation="vertical"
  aria-label={label}
  aria-valuemin={columns[column].min}
  aria-valuemax={columns[column].max}
  aria-valuenow={app.columnWidths[column]}
  title="{label}: drag to resize, double-click for the default width"
  tabindex="0"
  style:grid-column={gridColumn}
  style:grid-row={gridColumn ? '1 / -1' : null}
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  onpointercancel={up}
  ondblclick={() => app.setColumnWidth(column, null)}
  onkeydown={key}
></div>

<style>
  .splitter {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 7px;
    z-index: 5;
    cursor: col-resize;
    touch-action: none;
  }
  /* Over the column's border: half inside, half outside. */
  .splitter.left {
    right: -4px;
  }
  .splitter.right {
    left: -4px;
  }
  .splitter::after {
    content: '';
    position: absolute;
    top: 0;
    bottom: 0;
    left: 3px;
    width: 1px;
    background: transparent;
    transition: background 0.12s;
  }
  .splitter:hover::after,
  .splitter:focus-visible::after,
  .splitter.dragging::after {
    left: 2px;
    width: 3px;
    background: var(--accent);
  }
  .splitter:focus-visible {
    outline: none;
  }
  /* While dragging, the text under the pointer is not selected. */
  :global(body:has(.splitter.dragging)) {
    user-select: none;
    cursor: col-resize;
  }
</style>
