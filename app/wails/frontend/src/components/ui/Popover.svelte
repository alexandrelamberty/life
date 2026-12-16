<script lang="ts">
  // A popover (decision 0098): a small panel next to the element that
  // opened it: the calendar's event, a filter's choices. It stays inside the
  // window (lib/popover.ts), closes on Escape or a click elsewhere, and
  // gives the focus back to its anchor when it closes.
  import { onMount, tick, type Snippet } from 'svelte'
  import { placePopover, type Align, type Side } from '../../lib/popover'

  let {
    anchor,
    side = 'bottom',
    align = 'start',
    label,
    width,
    onclose,
    children,
  }: {
    /** the element it opens from */
    anchor: HTMLElement
    side?: Side
    align?: Align
    /** what a screen reader calls it */
    label: string
    /** a fixed width (CSS), else its content's */
    width?: string
    onclose: () => void
    children: Snippet
  } = $props()

  let box: HTMLDivElement | undefined = $state()
  let left = $state(-9999)
  let top = $state(-9999)

  function place() {
    if (!box) return
    const a = anchor.getBoundingClientRect()
    const r = box.getBoundingClientRect()
    const p = placePopover(a, { width: r.width, height: r.height }, { width: innerWidth, height: innerHeight }, side, align)
    left = p.left
    top = p.top
  }

  onMount(() => {
    place()
    tick().then(() => {
      const first = box?.querySelector<HTMLElement>('input, select, textarea, button:not(:disabled), [href], [tabindex]:not([tabindex="-1"])')
      ;(first ?? box)?.focus()
    })
    return () => {
      if (anchor.isConnected) anchor.focus()
    }
  })

  function keys(e: KeyboardEvent) {
    if (e.key !== 'Escape') return
    e.preventDefault()
    e.stopPropagation()
    onclose()
  }

  function outside(e: PointerEvent) {
    const t = e.target as Node
    if (box?.contains(t) || anchor.contains(t)) return
    onclose()
  }
</script>

<svelte:window onkeydowncapture={keys} onpointerdowncapture={outside} onresize={place} />

<div bind:this={box} class="popover card" role="dialog" aria-label={label} tabindex="-1" style:left="{left}px" style:top="{top}px" style:width>
  {@render children()}
</div>

<style>
  .popover {
    position: fixed;
    z-index: 40;
    max-width: calc(100vw - 1rem);
    max-height: calc(100vh - 1rem);
    overflow: auto;
    padding: 0.9rem 1rem;
    box-shadow: var(--shadow);
  }
  .popover:focus {
    outline: none;
  }
</style>
