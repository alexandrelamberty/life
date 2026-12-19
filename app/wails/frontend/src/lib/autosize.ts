// autosize grows a textarea to its text, so a long title wraps onto more
// lines instead of being cut (WebKitGTK has no field-sizing: content).
// Pass the value so a change made outside the field fits it again; the
// field also refits when its width changes.

/** fit sets a textarea's height to that of its text. */
export function fit(area: HTMLTextAreaElement): void {
  area.style.height = 'auto'
  area.style.height = `${area.scrollHeight}px`
}

/** oneLine keeps a title to one paragraph: line breaks become spaces. */
export function oneLine(s: string): string {
  return s.replace(/\s*[\r\n]+\s*/g, ' ')
}

export function autosize(area: HTMLTextAreaElement, _value?: string) {
  const refit = () => fit(area)
  let width = area.clientWidth
  const ro = new ResizeObserver(() => {
    if (area.clientWidth !== width) {
      width = area.clientWidth
      refit()
    }
  })
  ro.observe(area)
  area.addEventListener('input', refit)
  queueMicrotask(refit)
  return {
    update() {
      queueMicrotask(refit)
    },
    destroy() {
      ro.disconnect()
      area.removeEventListener('input', refit)
    },
  }
}
