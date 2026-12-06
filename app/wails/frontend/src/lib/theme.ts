// The theme: light, dark, or the system's (decision 0028; Prefs.theme).

const media = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)') : null
let current = 'system'

/** resolveTheme is the theme to show for a preference. */
export function resolveTheme(pref: string, systemDark: boolean): 'light' | 'dark' {
  if (pref === 'light' || pref === 'dark') return pref
  return systemDark ? 'dark' : 'light'
}

export function applyTheme(pref: string) {
  current = pref
  document.documentElement.dataset.theme = resolveTheme(pref, media?.matches ?? false)
}

media?.addEventListener('change', () => applyTheme(current))
