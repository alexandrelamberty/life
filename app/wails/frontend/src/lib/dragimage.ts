// The picture that follows the pointer while dragging. Without one, WebKitGTK
// takes its own snapshot and offset, which can leave the picture far from
// the pointer (a task card on the board): the element dragged is the
// picture, held where it was grabbed.

/** grabOffset is where the pointer is in a box, kept inside it. */
export function grabOffset(pointer: { x: number; y: number }, box: { left: number; top: number; width: number; height: number }): { x: number; y: number } {
  const clamp = (v: number, max: number) => Math.round(Math.min(Math.max(v, 0), Math.max(max, 0)))
  return { x: clamp(pointer.x - box.left, box.width), y: clamp(pointer.y - box.top, box.height) }
}

/** holdDragImage makes the element being dragged its own drag picture, held at the pointer. */
export function holdDragImage(e: DragEvent, el: Element | null = e.currentTarget as Element | null) {
  if (!e.dataTransfer || !el) return
  const o = grabOffset({ x: e.clientX, y: e.clientY }, el.getBoundingClientRect())
  e.dataTransfer.setDragImage(el, o.x, o.y)
}
