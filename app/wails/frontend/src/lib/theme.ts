// The theme: light, dark, or the system's (decision 0028; Prefs.theme).
// The preference is also kept in localStorage: index.html applies it before
// the app loads (no white page in the dark theme while a window loads), and
// the other windows of the app follow a change (the storage event).

const media = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)') : null
export const themeKey = 'life.theme'
let current = 'system'

/** resolveTheme is the theme to show for a preference. */
export function resolveTheme(pref: string, systemDark: boolean): 'light' | 'dark' {
  if (pref === 'light' || pref === 'dark') return pref
  return systemDark ? 'dark' : 'light'
}

export function applyTheme(pref: string) {
  current = pref
  document.documentElement.dataset.theme = resolveTheme(pref, media?.matches ?? false)
  try {
    if (localStorage.getItem(themeKey) !== pref) localStorage.setItem(themeKey, pref)
  } catch {
    // no storage: the page shows the light theme until the settings load
  }
}

media?.addEventListener('change', () => applyTheme(current))
if (typeof addEventListener === 'function') {
  addEventListener('storage', (e) => {
    if (e.key === themeKey && e.newValue) applyTheme(e.newValue)
  })
}
