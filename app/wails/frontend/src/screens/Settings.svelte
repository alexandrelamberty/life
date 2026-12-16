<script lang="ts">
  // Settings, one kind per page, chosen in the left column (#/settings/<section>).
  import { t } from '../lib/i18n.svelte'
  import Cloud from '@lucide/svelte/icons/cloud'
  import DatabaseBackup from '@lucide/svelte/icons/database-backup'
  import Network from '@lucide/svelte/icons/network'
  import FileCog from '@lucide/svelte/icons/file-cog'
  import FileInput from '@lucide/svelte/icons/file-input'
  import Info from '@lucide/svelte/icons/info'
  import Bell from '@lucide/svelte/icons/bell'
  import SquarePen from '@lucide/svelte/icons/square-pen'
  import Library from '@lucide/svelte/icons/library'
  import MonitorSmartphone from '@lucide/svelte/icons/monitor-smartphone'
  import ScanQrCode from '@lucide/svelte/icons/scan-qr-code'
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import Server from '@lucide/svelte/icons/server'
  import Palette from '@lucide/svelte/icons/palette'
  import Globe from '@lucide/svelte/icons/globe'
  import SquareCheck from '@lucide/svelte/icons/square-check'
  import Collections from './Collections.svelte'
  import ConfigForm from '../components/ConfigForm.svelte'
  import AboutPage from '../components/AboutPage.svelte'
  import NotificationsPage from '../components/NotificationsPage.svelte'
  import EditorPage from '../components/EditorPage.svelte'
  import ImportPage from '../components/ImportPage.svelte'
  import WebsitePage from '../components/WebsitePage.svelte'
  import TasksSettings from '../components/TasksSettings.svelte'
  import LogsPage from '../components/LogsPage.svelte'
  import DevicesPage from '../components/DevicesPage.svelte'
  import ServerPage from '../components/ServerPage.svelte'
  import BackupPage from '../components/BackupPage.svelte'
  import SharesPage from '../components/SharesPage.svelte'
  import QrScanner from '../components/QrScanner.svelte'
  import { SettingsService, SyncService, message } from '../lib/api'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog } from '../lib/state.svelte'
  import { syncLabel } from '../lib/sync'
  import { applyTheme } from '../lib/theme'

  let { section = '' }: { section?: string } = $props()

  // Import only where the app can read a folder, Website only where hugo
  // can run (desktop).
  let sections = $derived(
    [
      { id: 'sync', label: 'Sync', icon: Cloud },
      { id: 'devices', label: 'Devices', icon: MonitorSmartphone, show: !!app.settings?.server },
      { id: 'server', label: 'Server', icon: Server, show: !!app.settings?.server },
      { id: 'backup', label: 'Backup', icon: DatabaseBackup },
      { id: 'shares', label: 'Network shares', icon: Network },
      { id: 'appearance', label: 'Appearance', icon: Palette },
      { id: 'notifications', label: 'Notifications', icon: Bell },
      { id: 'editor', label: 'Editor', icon: SquarePen, show: !app.mobile },
      { id: 'collections', label: 'Collections', icon: Library },
      { id: 'tasks', label: 'Tasks', icon: SquareCheck },
      { id: 'import', label: 'Import', icon: FileInput, show: !!app.settings?.platform?.import_folder },
      { id: 'website', label: 'Website', icon: Globe, show: !!app.settings?.platform?.website },
      { id: 'config', label: 'Configuration', icon: FileCog },
      { id: 'logs', label: 'Logs', icon: ScrollText },
      { id: 'about', label: 'About', icon: Info },
    ].filter((x) => x.show !== false),
  )
  let current = $derived(sections.some((x) => x.id === section) ? section : 'sync')
  let st = $derived(app.status)

  let server = $state('')
  let code = $state('')
  let name = $state('')
  let busy = $state(false)
  let error = $state('')
  let scanning = $state(false)
  // A pairing link (life://pair?…, from a QR code) in the URL field carries the code.
  let isLink = $derived(/^\s*life:\/\/pair/i.test(server))

  let s = $derived(app.settings)

  $effect(() => {
    if (s?.server_url && !server) server = s.server_url
  })

  async function reload() {
    app.settings = await SettingsService.Get()
  }

  async function pair(e?: SubmitEvent) {
    e?.preventDefault()
    busy = true
    error = ''
    try {
      const res = await SettingsService.Pair(server.trim(), code.trim(), name.trim())
      code = ''
      app.notify(res?.error ? `Paired; the first sync failed: ${res.error}` : 'Paired and synced', !!res?.error)
      await reload()
      app.changed()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  function scanned(link: string) {
    scanning = false
    server = link
    code = ''
    pair()
  }

  async function unpair() {
    const ok = await confirmDialog({
      title: 'Unpair this device?',
      message: 'Local data stays; changes not yet synced wait until you pair again.',
      confirm: 'Unpair',
      danger: true,
    })
    if (!ok) return
    const n = await attempt(SettingsService.Unpair())
    if (n !== undefined) {
      app.notify(n ? `Unpaired; ${n} change(s) still waiting` : 'Unpaired')
      await reload()
    }
  }

  // "This device only" (decision 0074): used without a server on purpose.
  async function localOnly(on: boolean) {
    await attempt(SettingsService.SetLocalOnly(on))
    await reload()
    app.status = (await SyncService.Status()) ?? app.status
  }

  /** language sets this device's language, "" = the system's (decision 0097). */
  async function language(code: string) {
    if (!s) return
    await attempt(SettingsService.SetPrefs({ ...s.prefs, language: code }))
    await reload()
  }

  async function theme(t: string) {
    if (!s) return
    await attempt(SettingsService.SetPrefs({ ...s.prefs, theme: t }))
    await reload()
    applyTheme(t)
  }

  async function paletteOpen(v: string) {
    if (!s) return
    await attempt(SettingsService.SetPrefs({ ...s.prefs, palette_open: v }))
    await reload()
  }

  /** paletteApps turns the desktop's applications in the palette on or off (app.palette_apps, decision 0096). */
  async function paletteApps(on: boolean) {
    const next = await attempt(SettingsService.SetConfig([{ key: 'app.palette_apps', value: on }]))
    if (next) app.settings = next
    else await reload()
  }

  async function keepViewers(on: boolean) {
    if (!s) return
    await attempt(SettingsService.SetPrefs({ ...s.prefs, keep_viewers: on }))
    await reload()
  }

  async function keepQuickList(on: boolean) {
    if (!s) return
    await attempt(SettingsService.SetPrefs({ ...s.prefs, keep_quick_list: on }))
    await reload()
  }

  async function fullSync() {
    try {
      const r = await SyncService.SyncNow(true)
      app.notify(r?.error ? `Sync failed: ${r.error}` : 'Full sync done', !!r?.error)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<div class="settings">
  <nav aria-label="Settings">
    <h1>Settings</h1>
    {#each sections as x (x.id)}
      <a href={href('settings', x.id)} class:active={current === x.id}>
        <x.icon size={16} />
        {x.label}
      </a>
    {/each}
  </nav>

  {#if current === 'collections'}
    <Collections />
  {:else}
    <div class="screen">
      {#if !s}
        <p class="muted">Loading…</p>
      {:else if current === 'sync'}
        <h2>Sync</h2>
        {#if s.server}
          <dl>
            <dt>Server</dt><dd>{s.server}</dd>
            <dt>This device</dt><dd>{s.device_name} <span class="muted">({s.device_id})</span></dd>
            {#if st}
              <dt>State</dt><dd class:error={st.state === 'error'}>{syncLabel(st.state)}</dd>
              {#if st.last_sync}<dt>Last sync</dt><dd>{new Date(st.last_sync).toLocaleString()}</dd>{/if}
              {#if st.last_error}<dt>Last error</dt><dd class="error">{st.last_error}</dd>{/if}
              <dt>Waiting to send</dt><dd>{st.pending ?? 0}</dd>
            {/if}
          </dl>
          <div class="row">
            <button onclick={fullSync} title="Replace the incremental pull with a full snapshot (life sync --full)">Full sync</button>
            <button class="danger" onclick={unpair}>Unpair</button>
          </div>
        {:else if s.local_only}
          <p>
            This device is used without a server: its data stays here. Back it up in
            <a href={href('settings', 'backup')}>Backup</a>.
          </p>
          <div><button onclick={() => localOnly(false)}>Pair with a server…</button></div>
        {:else}
          <p class="muted">
            Scan the pairing code that a paired admin device shows (Settings → Devices), or run <code>lifed pair</code> on
            the server and enter its code here. A pairing link pasted as the server URL carries the code too.
          </p>
          <div><button class="primary" onclick={() => (scanning = true)} disabled={busy}><ScanQrCode size={16} /> Scan the code</button></div>
          <form class="form" onsubmit={pair}>
            <label>Server URL <input bind:value={server} placeholder="https://life.example.org" required /></label>
            <div class="row">
              <label hidden={isLink}>Pairing code <input bind:value={code} required={!isLink} autocomplete="off" /></label>
              <label>Device name <input bind:value={name} placeholder="this computer's name" /></label>
            </div>
            {#if error}<p class="error">{error}</p>{/if}
            <div><button class="primary" type="submit" disabled={busy}>{busy ? 'Pairing…' : 'Pair'}</button></div>
          </form>
          {#if scanning}<QrScanner onfound={scanned} onclose={() => (scanning = false)} />{/if}
          <h3>No server</h3>
          <p class="muted">
            Use this device alone: its data stays here, nothing syncs and the app stops asking to pair. Back it up in
            <a href={href('settings', 'backup')}>Backup</a>. You can pair later.
          </p>
          <div><button onclick={() => localOnly(true)}>Use this device only</button></div>
        {/if}
      {:else if current === 'devices'}
        <DevicesPage />
      {:else if current === 'server'}
        <ServerPage />
      {:else if current === 'backup'}
        <BackupPage />
      {:else if current === 'shares'}
        <SharesPage />
      {:else if current === 'appearance'}
        <h2>Appearance</h2>
        <div class="row">
          {#each ['system', 'light', 'dark'] as t (t)}
            <label class="radio"><input type="radio" name="theme" checked={s.prefs.theme === t} onchange={() => theme(t)} /> {t}</label>
          {/each}
        </div>
        <label class="radio">
          {t('settings.appearance.language')}
          <select value={s.prefs.language ?? ''} onchange={(e) => language(e.currentTarget.value)}>
            <option value="">
              {t('language.system', { name: (s.languages ?? []).find((l) => l.code === s?.system_language)?.name ?? s.system_language })}
            </option>
            {#each s.languages ?? [] as l (l.code)}
              <option value={l.code}>{l.name}</option>
            {/each}
          </select>
        </label>
        <label class="radio" hidden={app.mobile}>
          <input type="checkbox" checked={app.sidebarFolded} onchange={(e) => app.foldSidebar(e.currentTarget.checked)} />
          Fold the menu to its icons
        </label>
        <label class="radio" hidden={app.mobile}>
          <input type="checkbox" checked={s.prefs.keep_quick_list ?? false} onchange={(e) => keepQuickList(e.currentTarget.checked)} />
          Keep the quick list open after opening an item
        </label>
        <label class="radio" hidden={app.mobile}>
          <input type="checkbox" checked={s.prefs.keep_viewers ?? false} onchange={(e) => keepViewers(e.currentTarget.checked)} />
          Keep quick viewers open: each item opens in a viewer of its own (the pin in a viewer)
        </label>
        <label class="radio" hidden={app.mobile}>
          Ctrl+K opens items
          <select value={s.prefs.palette_open || 'here'} onchange={(e) => paletteOpen(e.currentTarget.value)}>
            <option value="here">in this window</option>
            <option value="viewer">in the quick viewer</option>
          </select>
          <span class="muted">(Shift+Enter the other way)</span>
        </label>
        {#if s.platform.apps}
          <label class="radio">
            <input type="checkbox" checked={!!s.config?.palette_apps} onchange={(e) => paletteApps(e.currentTarget.checked)} />
            Open your applications from the palette
            <span class="muted">(Ctrl+K, two letters of the name)</span>
          </label>
        {/if}
      {:else if current === 'notifications'}
        <NotificationsPage {s} />
      {:else if current === 'editor'}
        <EditorPage {s} />
      {:else if current === 'tasks'}
        <h2>Tasks</h2>
        <TasksSettings />
      {:else if current === 'logs'}
        <LogsPage />
      {:else if current === 'config'}
        <h2>Configuration</h2>
        <ConfigForm {s} />
      {:else if current === 'import'}
        <h2>Import</h2>
        <ImportPage />
      {:else if current === 'website'}
        <h2>Website</h2>
        <WebsitePage />
      {:else if current === 'about'}
        <h2>About</h2>
        <AboutPage />
      {/if}
    </div>
  {/if}
</div>

<style>
  .settings {
    display: grid;
    grid-template-columns: 13rem 1fr;
    height: 100%;
  }
  nav {
    display: flex;
    flex-direction: column;
    gap: 1px;
    padding: 1.25rem 0.5rem;
    border-right: 1px solid var(--border);
    overflow-y: auto;
  }
  nav h1 {
    margin: 0 0.6rem 0.75rem;
    font-size: 1.3em;
  }
  nav a {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.35rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
  }
  nav a :global(svg) {
    color: var(--fg-muted);
  }
  nav a:hover {
    background: var(--bg-hover);
    text-decoration: none;
  }
  nav a.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
  nav a.active :global(svg) {
    color: var(--accent);
  }
  .screen > :global(*) {
    max-width: 44rem;
  }

  /* Wide screens (1920×1080): the content takes the full width. */
  @media (min-width: 1600px) {
    .screen > :global(*) {
      max-width: none;
    }
  }
  h2 {
    margin-top: 0;
  }
  h3 {
    margin: 1.75rem 0 0.25rem;
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.3rem 1rem;
    margin-bottom: 1rem;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  label.radio {
    display: flex;
    flex-direction: row;
    gap: 0.3em;
    align-items: center;
    color: var(--fg);
    margin-bottom: 0.75rem;
  }
  .row label.radio {
    text-transform: capitalize;
  }
  label[hidden] {
    display: none;
  }
  button :global(svg) {
    vertical-align: -3px;
  }

  /* The phone: the sections as a row of tabs above the page. */
  :global(html.mobile) .settings {
    grid-template-columns: 1fr;
    grid-template-rows: auto 1fr;
    min-height: 0;
  }
  :global(html.mobile) .settings > nav {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem;
    padding: 0.75rem 0.9rem 0.5rem;
    border-right: none;
    border-bottom: 1px solid var(--border);
  }
  :global(html.mobile) .settings > nav h1 {
    flex-basis: 100%;
    margin: 0 0 0.25rem;
  }
  :global(html.mobile) .settings > :not(nav) {
    min-height: 0;
    overflow: auto;
  }
  :global(html.mobile) dl {
    grid-template-columns: 1fr;
    gap: 0;
  }
  :global(html.mobile) dd {
    margin-bottom: 0.6rem;
  }
</style>
