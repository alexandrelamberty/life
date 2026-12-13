<script lang="ts">
  // The sketch pad (decision 0059): draw with a pen, a finger or a mouse on
  // a sheet of paper, then save it as an SVG attachment. A pen's pressure
  // makes lines thinner or thicker. Once a pen has touched the sheet, touches
  // are ignored, so a hand resting on a tablet draws nothing. The pen's
  // eraser end (or its eraser button) erases, whatever tool is chosen.
  import Eraser from '@lucide/svelte/icons/eraser'
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import PenLine from '@lucide/svelte/icons/pen-line'
  import Redo2 from '@lucide/svelte/icons/redo-2'
  import Save from '@lucide/svelte/icons/save'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Undo2 from '@lucide/svelte/icons/undo-2'
  import X from '@lucide/svelte/icons/x'
  import { onMount } from 'svelte'
  import IconButton from './IconButton.svelte'
  import { message } from '../lib/api'
  import { History, colors, hit, marker, newSketch, outline, pathData, round, sizes, toSVG, type Point, type Sketch, type Stroke, type Tool } from '../lib/sketch'
  import type { SketchRequest } from '../lib/sketchpad.svelte'
  import { app, confirmDialog } from '../lib/state.svelte'

  let { request, onclose }: { request: SketchRequest; onclose: () => void } = $props()

  type Mode = Tool | 'eraser'
  let mode: Mode = $state('pen')
  let color = $state(colors[0])
  let size = $state(sizes[1])
  let saving = $state(false)
  let error = $state('')
  // Bumped on every change, so the buttons follow the history.
  let version = $state(0)

  let area: HTMLDivElement
  let canvas: HTMLCanvasElement
  let sketch: Sketch
  let history: History = $state.raw(new History()) // its changes show through version
  let scale = 1 // canvas pixels per sketch unit, before the device ratio
  let penSeen = false
  let current: Stroke | null = null
  let erasing: Stroke[] | null = null // the strokes as they are while erasing
  let pointer = -1
  const paths = new WeakMap<Stroke, Path2D>()

  let changed = $derived(version > 0)

  onMount(() => {
    const r = area.getBoundingClientRect()
    // A plain copy: the request may hold the sketch in Svelte state, a proxy structuredClone refuses.
    sketch = request.sketch ? $state.snapshot(request.sketch) : newSketch(Math.max(320, r.width - 32), Math.max(240, r.height - 32))
    history = new History(sketch.strokes)
    const ro = new ResizeObserver(fit)
    ro.observe(area)
    fit()
    return () => ro.disconnect()
  })

  /** fit sizes the canvas to the area, keeping the sketch's proportions. */
  function fit() {
    const r = area.getBoundingClientRect()
    scale = Math.min((r.width - 16) / sketch.width, (r.height - 16) / sketch.height, 2)
    const dpr = window.devicePixelRatio || 1
    canvas.style.width = `${sketch.width * scale}px`
    canvas.style.height = `${sketch.height * scale}px`
    canvas.width = Math.round(sketch.width * scale * dpr)
    canvas.height = Math.round(sketch.height * scale * dpr)
    draw()
  }

  function pathOf(s: Stroke): Path2D {
    let p = paths.get(s)
    if (!p) {
      p = new Path2D(pathData(outline(s)))
      if (s !== current) paths.set(s, p) // the stroke being drawn still grows
    }
    return p
  }

  function draw() {
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    const k = scale * (window.devicePixelRatio || 1)
    ctx.setTransform(k, 0, 0, k, 0, 0)
    ctx.fillStyle = sketch.background
    ctx.fillRect(0, 0, sketch.width, sketch.height)
    const all = erasing ?? history.strokes
    for (const s of current ? [...all, current] : all) {
      ctx.globalAlpha = s.tool === 'marker' ? marker.opacity : 1
      ctx.fillStyle = s.color
      ctx.fill(pathOf(s))
    }
    ctx.globalAlpha = 1
  }

  /** at is a pointer event's place on the sheet, with its pressure. */
  function at(e: PointerEvent): Point {
    const r = canvas.getBoundingClientRect()
    const x = Math.max(0, Math.min(sketch.width, (e.clientX - r.left) / scale))
    const y = Math.max(0, Math.min(sketch.height, (e.clientY - r.top) / scale))
    return round([x, y, e.pointerType === 'mouse' ? 0.5 : e.pressure || 0.5])
  }

  /** the pen's eraser end, or its eraser button held */
  const eraserEnd = (e: PointerEvent) => e.pointerType === 'pen' && (e.button === 5 || (e.buttons & 32) !== 0)

  function down(e: PointerEvent) {
    if (pointer !== -1) return
    if (e.pointerType === 'pen') penSeen = true
    else if (e.pointerType === 'touch' && penSeen) return // a palm while the pen draws
    if (e.button !== 0 && !eraserEnd(e)) return
    e.preventDefault()
    try {
      canvas.setPointerCapture(e.pointerId) // strokes that leave the sheet still end here
    } catch {
      // a pointer the browser no longer tracks: draw without capture
    }
    pointer = e.pointerId
    error = ''
    if (mode === 'eraser' || eraserEnd(e)) {
      erasing = history.strokes
      erase(at(e))
    } else {
      current = { tool: mode, color, size, pressure: e.pointerType === 'pen', points: [at(e)] }
    }
    draw()
  }

  function move(e: PointerEvent) {
    if (e.pointerId !== pointer) return
    const events = typeof e.getCoalescedEvents === 'function' ? e.getCoalescedEvents() : [e]
    for (const ev of events.length ? events : [e]) {
      if (erasing) erase(at(ev))
      else current?.points.push(at(ev))
    }
    draw()
  }

  function up(e: PointerEvent) {
    if (e.pointerId !== pointer) return
    pointer = -1
    if (erasing) {
      if (erasing.length !== history.strokes.length) commit(erasing)
      erasing = null
    } else if (current) {
      const s = current
      current = null
      commit([...history.strokes, s])
    }
    draw()
  }

  function erase(p: Point) {
    const r = 6 / scale
    const keep = erasing!.filter((s) => !hit(s, p[0], p[1], r))
    if (keep.length !== erasing!.length) erasing = keep
  }

  function commit(strokes: Stroke[]) {
    history.set(strokes)
    version++
  }

  function undo() {
    if (history.undo()) (version++, draw())
  }
  function redo() {
    if (history.redo()) (version++, draw())
  }
  function clear() {
    if (history.strokes.length) (commit([]), draw())
  }

  async function save() {
    if (saving) return
    saving = true
    error = ''
    try {
      await request.save(toSVG({ ...sketch, strokes: history.strokes }))
      onclose()
    } catch (e) {
      error = message(e)
    } finally {
      saving = false
    }
  }

  async function cancel() {
    if (changed && !(await confirmDialog({ title: 'Discard the drawing?', message: 'What you drew since it opened is lost.', confirm: 'Discard', danger: true }))) {
      return
    }
    onclose()
  }

  function keys(e: KeyboardEvent) {
    if (app.confirm) return // the discard question has the keys
    e.stopPropagation()
    const mod = e.ctrlKey || e.metaKey
    const k = e.key.toLowerCase()
    if (mod && k === 'z' && !e.shiftKey) (e.preventDefault(), undo())
    else if (mod && (k === 'y' || (k === 'z' && e.shiftKey))) (e.preventDefault(), redo())
    else if (mod && k === 's') (e.preventDefault(), save())
    else if (e.key === 'Escape') (e.preventDefault(), cancel())
    else if (!mod && k === 'p') mode = 'pen'
    else if (!mod && k === 'm') mode = 'marker'
    else if (!mod && k === 'e') mode = 'eraser'
  }

  const tools: [Mode, string, typeof PenLine][] = [
    ['pen', 'Pen (P)', PenLine],
    ['marker', 'Marker (M)', Highlighter],
    ['eraser', 'Eraser (E): removes whole strokes', Eraser],
  ]
</script>

<svelte:window onkeydowncapture={keys} />

<div class="pad" role="dialog" aria-modal="true" aria-label={request.sketch ? 'Edit the sketch' : 'New sketch'}>
  <div class="bar">
    <div class="group" role="group" aria-label="Tool">
      {#each tools as [m, label, icon] (m)}
        <IconButton {icon} {label} pressed={mode === m} onclick={() => (mode = m)} />
      {/each}
    </div>
    <div class="group colors" role="group" aria-label="Colour">
      {#each colors as c (c)}
        <button
          class="swatch"
          class:on={color === c}
          style:background={c}
          title={c}
          aria-label={`Colour ${c}`}
          aria-pressed={color === c}
          onclick={() => ((color = c), mode === 'eraser' && (mode = 'pen'))}
        ></button>
      {/each}
    </div>
    <div class="group" role="group" aria-label="Width">
      {#each sizes as s (s)}
        <button class="width" class:on={size === s} title={`Width ${s}`} aria-label={`Width ${s}`} aria-pressed={size === s} onclick={() => (size = s)}>
          <span style:width={`${Math.min(s, 14) + 2}px`} style:height={`${Math.min(s, 14) + 2}px`}></span>
        </button>
      {/each}
    </div>
    <div class="group">
      {#key version}
        <IconButton icon={Undo2} label="Undo (Ctrl+Z)" onclick={undo} disabled={!history?.canUndo} />
        <IconButton icon={Redo2} label="Redo (Ctrl+Shift+Z)" onclick={redo} disabled={!history?.canRedo} />
        <IconButton icon={Trash2} label="Clear the sheet" onclick={clear} disabled={!history?.strokes.length} />
      {/key}
    </div>
    <span class="spacer"></span>
    {#if error}<span class="error" role="alert">{error}</span>{/if}
    <IconButton kind="danger" icon={X} label="Cancel (Escape)" onclick={cancel} />
    <IconButton kind="primary" icon={saving ? LoaderCircle : Save} busy={saving} label="Save (Ctrl+S)" onclick={save} disabled={saving} />
  </div>
  <div class="area" bind:this={area}>
    <canvas
      bind:this={canvas}
      class:erase={mode === 'eraser'}
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
      oncontextmenu={(e) => e.preventDefault()}
    ></canvas>
  </div>
</div>

<style>
  .pad {
    position: fixed;
    inset: 0;
    z-index: 15; /* above the app and search, under dialogs (20) and notices */
    display: flex;
    flex-direction: column;
    /* clear of the phone's system bars, as the app's other overlays */
    padding: var(--safe-top, 0px) var(--safe-right, 0px) var(--safe-bottom, 0px) var(--safe-left, 0px);
    background: var(--bg-alt);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
  }
  .group {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }
  .spacer {
    flex: 1;
  }
  .swatch {
    width: 1.5rem;
    height: 1.5rem;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 50%;
    cursor: pointer;
  }
  .swatch.on {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .width {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 1.9rem;
    height: 1.9rem;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--radius);
    background: none;
    cursor: pointer;
  }
  .width span {
    border-radius: 50%;
    background: var(--fg);
  }
  .width.on {
    border-color: var(--accent);
  }
  .error {
    color: var(--danger);
    font-size: 0.85em;
  }
  .area {
    flex: 1;
    min-height: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    padding: 8px;
  }
  canvas {
    touch-action: none;
    box-shadow: var(--shadow);
    border-radius: 2px;
    cursor: crosshair;
  }
  canvas.erase {
    cursor: cell;
  }
  :global(html.mobile) .bar {
    gap: 0.35rem;
    padding: 0.4rem;
  }
  :global(html.mobile) .swatch {
    width: 1.75rem;
    height: 1.75rem;
  }
</style>
