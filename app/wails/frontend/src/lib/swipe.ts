// Swipe to complete a task on the phone (section 12, Tasks: "swipe to
// complete"). The rules, apart from the touch events.

/** A drag counts as a swipe once it moves this far sideways (px). */
export const startAfter = 12

/**
 * horizontal: whether a drag that moved dx, dy is a sideways swipe (so the
 * list must not scroll) rather than a scroll.
 */
export function horizontal(dx: number, dy: number): boolean {
  return Math.abs(dx) >= startAfter && Math.abs(dx) > 2 * Math.abs(dy)
}

/** offset is how far the row follows the finger: right only, at most 60% of its width. */
export function offset(dx: number, width: number): number {
  return Math.min(Math.max(dx, 0), 0.6 * width)
}

/**
 * done: whether letting go after a sideways drag of dx completes (or
 * reopens) the task: a third of the row, or 120 px on a wide one.
 */
export function done(dx: number, width: number): boolean {
  return dx >= Math.min(width / 3, 120)
}

/**
 * swipeable is a Svelte action: dragging the element right moves it with
 * the finger and, let go far enough (done), calls onswipe. The element's
 * parent shows through behind it. A vertical drag scrolls as usual, and the
 * tap that ends a swipe does not follow a link.
 */
export function swipeable(node: HTMLElement, onswipe: () => void) {
  let x0 = 0
  let y0 = 0
  let dx = 0
  let state: 'idle' | 'deciding' | 'swiping' | 'scrolling' = 'idle'
  let fn = onswipe

  const move = (to: number, animate: boolean) => {
    node.style.transition = animate ? 'transform 0.15s ease-out' : ''
    node.style.transform = to ? `translateX(${to}px)` : ''
  }
  const start = (e: TouchEvent) => {
    if (e.touches.length !== 1) return
    x0 = e.touches[0].clientX
    y0 = e.touches[0].clientY
    dx = 0
    state = 'deciding'
  }
  const drag = (e: TouchEvent) => {
    if (state === 'idle' || state === 'scrolling') return
    dx = e.touches[0].clientX - x0
    const dy = e.touches[0].clientY - y0
    if (state === 'deciding') {
      if (horizontal(dx, dy)) state = 'swiping'
      else if (Math.abs(dy) >= startAfter) return void (state = 'scrolling')
      else return
    }
    e.preventDefault()
    move(offset(dx, node.offsetWidth), false)
  }
  const end = () => {
    const swiped = state === 'swiping'
    state = 'idle'
    if (!swiped) return
    move(0, true)
    if (done(dx, node.offsetWidth)) fn()
    // The touch ends in a click: keep it from opening the task.
    const stop = (e: Event) => (e.preventDefault(), e.stopPropagation())
    node.addEventListener('click', stop, { capture: true, once: true })
    setTimeout(() => node.removeEventListener('click', stop, { capture: true }), 400)
  }

  node.addEventListener('touchstart', start, { passive: true })
  node.addEventListener('touchmove', drag, { passive: false })
  node.addEventListener('touchend', end)
  node.addEventListener('touchcancel', end)
  return {
    update(next: () => void) {
      fn = next
    },
    destroy() {
      node.removeEventListener('touchstart', start)
      node.removeEventListener('touchmove', drag)
      node.removeEventListener('touchend', end)
      node.removeEventListener('touchcancel', end)
    },
  }
}
