// The picture that follows the pointer while dragging (decision 0129), for
// every drag of the app: rows, cards, events, images (the engine's
// own pictures of selected text and plain links are at the pointer already).
// WebKitGTK turns the picture's offset around: one grabbed 200 px from its
// left edge is drawn 200 px right of the pointer instead of under it, with
// its own picture and with setDragImage alike. At offset 0 there is nothing
// to turn around: the picture's corner is at the pointer on every engine.

/** seeThrough says whether a computed background colour paints nothing. */
export function seeThrough(color: string): boolean {
  return color === '' || color === 'transparent' || /^rgba\(.*,\s*0\)$/.test(color)
}

/**
 * endLostDrags tells the element dragged that its drag ended when the engine
 * does not: WebKitGTK sends no dragend for some cancelled drags, which left
 * the row faded. It waits for the next press, which no drag has: pointer
 * moves say nothing, as WebKitGTK sends one with no button down just after
 * every drag starts.
 */
function endLostDrags() {
  let source: EventTarget | null = null
  window.addEventListener('dragstart', (e) => (source = e.target), true)
  window.addEventListener('dragend', () => (source = null), true)
  const ended = () => {
    if (!source) return
    const lost = source
    source = null
    lost.dispatchEvent(new DragEvent('dragend', { bubbles: true }))
  }
  // Both: after a drag no row took, WebKitGTK sends the first press as a mousedown only.
  window.addEventListener('pointerdown', ended, true)
  window.addEventListener('mousedown', ended, true)
}

/**
 * startDragImages holds every drag's picture at the pointer. The picture is
 * the element dragged, or the part of it marked data-drag-image (the name
 * in a wide table row).
 */
export function startDragImages() {
  endLostDrags()
  window.addEventListener(
    'dragstart',
    (e) => {
      if (!e.dataTransfer) return
      const target = e.target
      if (!(target instanceof HTMLElement) || !target.draggable) return // selected text
      const el = target.querySelector<HTMLElement>('[data-drag-image]') ?? target
      // A row has no background of its own: without one its text floats on
      // whatever is below (black, without a compositor, as are the corners
      // outside a rounded border).
      const solid = seeThrough(getComputedStyle(el).backgroundColor)
      el.classList.add('drag-picture')
      el.classList.toggle('drag-solid', solid)
      setTimeout(() => el.classList.remove('drag-picture', 'drag-solid')) // the picture is taken when the event ends
      e.dataTransfer.setDragImage(el, 0, 0)
    },
    true,
  )
}
