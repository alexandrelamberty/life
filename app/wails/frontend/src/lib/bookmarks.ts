// Bookmarks in the app (decision 0114).

/** faviconHost is the host whose icon /favicon/<host> serves for a URL:
 *  lower-case, with its port; "" for a URL that is not http(s). */
export function faviconHost(url: string): string {
  try {
    const u = new URL(url)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return ''
    return u.host.toLowerCase()
  } catch {
    return ''
  }
}

/** siteLabel is a URL as a bookmark row shows it: the host without "www."
 *  and the path, no scheme, no trailing slash; the URL itself when it is
 *  not a web address (a bookmarklet, a file). */
export function siteLabel(url: string): string {
  try {
    const u = new URL(url)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return url
    const path = (u.pathname + u.search).replace(/\/$/, '')
    return u.host.replace(/^www\./, '') + path
  } catch {
    return url
  }
}

/** looksLikeURL says whether text pasted or copied is a web address worth
 *  offering as a new bookmark. */
export function looksLikeURL(text: string): boolean {
  const s = text.trim()
  if (/\s/.test(s) || s.length > 4096) return false
  if (/^https?:\/\/[^/\s]+\.[^/\s]+/i.test(s)) return true
  return /^[\w-]+(\.[\w-]+)+(:\d+)?(\/\S*)?$/.test(s) && !/^\d+(\.\d+)+$/.test(s)
}

/** sharedURL is the link in text shared from another app (Android, decision
 *  0114): the first http(s) URL in it, else the text itself when it is a
 *  bare address; "" when it holds none. Browsers share the URL alone; other
 *  apps often put a title or a sentence before it. */
export function sharedURL(text: string): string {
  const m = text.match(/https?:\/\/[^\s<>"]+/i)
  if (m) return m[0].replace(/[.,;:!?)\]}'"»]+$/, '')
  return looksLikeURL(text) ? text.trim() : ''
}
