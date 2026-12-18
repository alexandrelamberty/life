<script lang="ts">
  // Settings, one kind per page, chosen in the left column (#/settings/<section>).
  import { locale, t, tx } from '../lib/i18n.svelte'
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
      { id: 'sync', label: t('settings.page.sync'), icon: Cloud },
      { id: 'devices', label: t('settings.page.devices'), icon: MonitorSmartphone, show: !!app.settings?.server },
      { id: 'server', label: t('settings.page.server'), icon: Server, show: !!app.settings?.server },
      { id: 'backup', label: t('settings.page.backup'), icon: DatabaseBackup },
      { id: 'shares', label: t('settings.page.shares'), icon: Network },
      { id: 'appearance', label: t('settings.page.appearance'), icon: Palette },
      { id: 'notifications', label: t('settings.page.notifications'), icon: Bell },
      { id: 'editor', label: t('settings.page.editor'), icon: SquarePen, show: !app.mobile },
      { id: 'collections', label: t('settings.page.collections'), icon: Library },
      { id: 'tasks', label: t('settings.page.tasks'), icon: SquareCheck },
      { id: 'import', label: t('settings.page.import'), icon: FileInput, show: !!app.settings?.platform?.import_folder },
      { id: 'website', label: t('settings.page.website'), icon: Globe, show: !!app.settings?.platform?.website },
      { id: 'config', label: t('settings.page.config'), icon: FileCog },
      { id: 'logs', label: t('settings.page.logs'), icon: ScrollText },
      { id: 'about', label: t('settings.page.about'), icon: Info },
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
      app.notify(res?.error ? t('settings.paired_failed', { error: res.error }) : t('settings.paired'), !!res?.error)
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
      title: t('settings.unpair.title'),
      message: t('settings.unpair.message'),
      confirm: t('settings.unpair'),
      danger: true,
    })
    if (!ok) return
    const n = await attempt(SettingsService.Unpair())
    if (n !== undefined) {
      app.notify(n ? t('settings.unpaired_waiting', { n }) : t('settings.unpaired'))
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

  /** favicons turns the bookmarks' site icons on or off (app.favicons, decision 0114). */
  async function favicons(on: boolean) {
    const next = await attempt(SettingsService.SetConfig([{ key: 'app.favicons', value: on }]))
    if (next) app.settings = next
    else await reload()
  }

  /** linkChecks turns the bookmarks' link checks on or off (app.link_checks, decision 0119). */
  async function linkChecks(on: boolean) {
    const next = await attempt(SettingsService.SetConfig([{ key: 'app.link_checks', value: on }]))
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
      app.notify(r?.error ? t('settings.sync_failed', { error: r.error }) : t('settings.full_sync_done'), !!r?.error)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<div class="settings">
  <nav aria-label={t('settings.title')}>
    <h1>{t('settings.title')}</h1>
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
        <p class="muted">{t('common.loading')}</p>
      {:else if current === 'sync'}
        <h2>{t('settings.page.sync')}</h2>
        {#if s.server}
          <dl>
            <dt>{t('settings.sync.server')}</dt><dd>{s.server}</dd>
            <dt>{t('settings.sync.device')}</dt><dd>{s.device_name} <span class="muted">({s.device_id})</span></dd>
            {#if st}
              <dt>{t('settings.sync.state')}</dt><dd class:error={st.state === 'error'}>{syncLabel(st.state)}</dd>
              {#if st.last_sync}<dt>{t('settings.sync.last')}</dt><dd>{new Date(st.last_sync).toLocaleString(locale())}</dd>{/if}
              {#if st.last_error}<dt>{t('settings.sync.last_error')}</dt><dd class="error">{st.last_error}</dd>{/if}
              <dt>{t('settings.sync.pending')}</dt><dd>{st.pending ?? 0}</dd>
            {/if}
          </dl>
          <div class="row">
            <button onclick={fullSync} title={t('settings.sync.full.title')}>{t('settings.sync.full')}</button>
            <button class="danger" onclick={unpair}>{t('settings.unpair')}</button>
          </div>
        {:else if s.local_only}
          <p>
            {t('settings.local.text')}
            <a href={href('settings', 'backup')}>{t('settings.page.backup')}</a>.
          </p>
          <div><button onclick={() => localOnly(false)}>{t('settings.local.pair')}</button></div>
        {:else}
          <p class="muted">
            {@html t('settings.pair.help', { cmd: '<code>lifed pair</code>' })}
          </p>
          <div><button class="primary" onclick={() => (scanning = true)} disabled={busy}><ScanQrCode size={16} /> {t('settings.pair.scan')}</button></div>
          <form class="form" onsubmit={pair}>
            <label>{t('settings.pair.url')} <input bind:value={server} placeholder="https://life.example.org" required /></label>
            <div class="row">
              <label hidden={isLink}>{t('settings.pair.code')} <input bind:value={code} required={!isLink} autocomplete="off" /></label>
              <label>{t('settings.pair.device')} <input bind:value={name} placeholder={t('settings.pair.device.placeholder')} /></label>
            </div>
            {#if error}<p class="error">{error}</p>{/if}
            <div><button class="primary" type="submit" disabled={busy}>{busy ? t('settings.pair.pairing') : t('settings.pair.pair')}</button></div>
          </form>
          {#if scanning}<QrScanner onfound={scanned} onclose={() => (scanning = false)} />{/if}
          <h3>{t('settings.no_server')}</h3>
          <p class="muted">
            {t('settings.no_server.text')}
            <a href={href('settings', 'backup')}>{t('settings.page.backup')}</a>. {t('settings.no_server.later')}
          </p>
          <div><button onclick={() => localOnly(true)}>{t('settings.no_server.use')}</button></div>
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
        <h2>{t('settings.page.appearance')}</h2>
        <div class="row">
          {#each ['system', 'light', 'dark'] as th (th)}
            <label class="radio"><input type="radio" name="theme" checked={s.prefs.theme === th} onchange={() => theme(th)} /> {tx(`theme.${th}`)}</label>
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
          {t('settings.appearance.fold')}
        </label>
        <label class="radio" hidden={app.mobile}>
          <input type="checkbox" checked={s.prefs.keep_quick_list ?? false} onchange={(e) => keepQuickList(e.currentTarget.checked)} />
          {t('settings.appearance.keep_list')}
        </label>
        <label class="radio" hidden={app.mobile}>
          <input type="checkbox" checked={s.prefs.keep_viewers ?? false} onchange={(e) => keepViewers(e.currentTarget.checked)} />
          {t('settings.appearance.keep_viewers')}
        </label>
        <label class="radio" hidden={app.mobile}>
          {t('settings.appearance.palette_open')}
          <select value={s.prefs.palette_open || 'here'} onchange={(e) => paletteOpen(e.currentTarget.value)}>
            <option value="here">{t('settings.appearance.palette_here')}</option>
            <option value="viewer">{t('settings.appearance.palette_viewer')}</option>
          </select>
          <span class="muted">{t('settings.appearance.palette_shift')}</span>
        </label>
        {#if s.platform.apps}
          <label class="radio">
            <input type="checkbox" checked={!!s.config?.palette_apps} onchange={(e) => paletteApps(e.currentTarget.checked)} />
            {t('settings.appearance.apps')}
            <span class="muted">{t('settings.appearance.apps.hint')}</span>
          </label>
        {/if}
        <label class="radio">
          <input type="checkbox" checked={s.config?.favicons !== false} onchange={(e) => favicons(e.currentTarget.checked)} />
          {t('settings.appearance.favicons')}
          <span class="muted">{t('settings.appearance.favicons.hint')}</span>
        </label>
        {#if s.platform?.link_checks}
          <label class="radio">
            <input type="checkbox" checked={s.config?.link_checks !== false} onchange={(e) => linkChecks(e.currentTarget.checked)} />
            {t('settings.appearance.link_checks')}
            <span class="muted">{t('settings.appearance.link_checks.hint')}</span>
          </label>
        {/if}
      {:else if current === 'notifications'}
        <NotificationsPage {s} />
      {:else if current === 'editor'}
        <EditorPage {s} />
      {:else if current === 'tasks'}
        <h2>{t('settings.page.tasks')}</h2>
        <TasksSettings />
      {:else if current === 'logs'}
        <LogsPage />
      {:else if current === 'config'}
        <h2>{t('settings.page.config')}</h2>
        <ConfigForm {s} />
      {:else if current === 'import'}
        <h2>{t('settings.page.import')}</h2>
        <ImportPage />
      {:else if current === 'website'}
        <h2>{t('settings.page.website')}</h2>
        <WebsitePage />
      {:else if current === 'about'}
        <h2>{t('settings.page.about')}</h2>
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
