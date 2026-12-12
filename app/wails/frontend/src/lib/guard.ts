// The page never leaves the app. A link the page does not handle itself (a
// middle click, Ctrl or Shift + click, a link dropped where nothing takes
// it) would make the webview load it in the app's own window. External
// links go to the system's browser or mail program; anything else is
// dropped.

/** external is true for links that belong to another program. */
export function external(href: string): boolean {
  return /^(https?|mailto|tel):/i.test(href.trim())
}

/**
 * linkAction decides what a click on a link the page left unhandled does:
 * open it with the system (external links, left or middle button), or block
 * the webview from following it.
 */
export function linkAction(href: string, button: number, newWindow: boolean): 'open' | 'block' | 'none' {
  if (external(href)) return button <= 1 ? 'open' : 'block'
  // Only an in-app route (#/…) is followed, by a plain left click: in a new
  // window (middle button, Ctrl, Shift) it would open a bare webview, and
  // any other link would replace the app.
  return href.startsWith('#') && button === 0 && !newWindow ? 'none' : 'block'
}

/** editable is true where the webview's own drop puts text (inputs, the editor). */
function editable(t: EventTarget | null): boolean {
  const el = t instanceof Element ? t : null
  return !!el?.closest('input, textarea, [contenteditable=""], [contenteditable="true"]')
}

/** guardLinks installs the guard on the window; openURL opens a link with the system. */
export function guardLinks(openURL: (href: string) => unknown) {
  const click = (e: MouseEvent) => {
    if (e.defaultPrevented) return
    const a = (e.target as Element | null)?.closest?.('a[href]')
    if (!a) return
    const href = a.getAttribute('href') ?? ''
    const act = linkAction(href, e.button, e.ctrlKey || e.metaKey || e.shiftKey)
    if (act === 'none') return
    e.preventDefault()
    if (act === 'open') openURL(href)
  }
  addEventListener('click', click)
  addEventListener('auxclick', click)
  // A link or file dropped where no handler takes it is not loaded.
  addEventListener('dragover', (e) => {
    if (e.defaultPrevented || editable(e.target)) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'none'
  })
  addEventListener('drop', (e) => {
    if (!e.defaultPrevented && !editable(e.target)) e.preventDefault()
  })
}
