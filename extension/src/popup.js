// The popup: how the last sync went, and Sync now.
'use strict'

const api = globalThis.browser ?? globalThis.chrome
const box = document.getElementById('status')
const now = document.getElementById('now')

function line(text, cls) {
  const p = document.createElement('p')
  p.textContent = text
  if (cls) p.className = cls
  return p
}

function changes(st) {
  if (!st) return ''
  const life = st.life_created + st.life_updated + st.life_archived + st.life_restored
  const browser = st.browser_created + st.browser_updated + st.browser_removed
  if (!life && !browser) return 'Nothing to change.'
  return `${life} change${life === 1 ? '' : 's'} in Life, ${browser} here.`
}

function show(s) {
  box.replaceChildren()
  if (!s) {
    box.append(line('Not synced yet.', 'muted'))
    return
  }
  const when = new Date(s.at).toLocaleString()
  if (s.hostMissing) {
    box.append(line('Life is not set up for this browser.', 'error'))
    const p = line('Run this in a terminal, then Sync now: ')
    const c = document.createElement('code')
    c.textContent = 'life bookmark sync install'
    p.append(c)
    box.append(p)
  } else if (s.paused) {
    box.append(line('Sync with this browser is paused in Life.', 'warn'))
  } else if (s.held) {
    box.append(line(`Held back: ${s.held}. Allow it in Life (life bookmark sync allow) if that is right.`, 'warn'))
  } else if (s.error && !s.ok) {
    box.append(line(s.error, 'error'))
  } else {
    box.append(line(`Synced ${when}.`))
    box.append(line(changes(s.stats), 'muted'))
    if (s.error) box.append(line(s.error, 'warn'))
    if (s.stats?.skipped) box.append(line(`${s.stats.skipped} left alone (saved twice here, or not a link).`, 'muted'))
    return
  }
  box.append(line(when, 'muted'))
}

api.storage.local.get('status').then(({ status }) => show(status))

now.addEventListener('click', async () => {
  now.disabled = true
  now.textContent = 'Syncing…'
  try {
    show(await api.runtime.sendMessage({ type: 'sync-now' }))
  } finally {
    now.disabled = false
    now.textContent = 'Sync now'
  }
})
