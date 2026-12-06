<script lang="ts">
  import { SettingsService, SyncService, message } from '../lib/api'
  import { href } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'
  import { applyTheme } from '../lib/theme'

  let server = $state('')
  let code = $state('')
  let name = $state('')
  let busy = $state(false)
  let error = $state('')

  let s = $derived(app.settings)

  $effect(() => {
    if (s?.server_url && !server) server = s.server_url
  })

  async function reload() {
    app.settings = await SettingsService.Get()
  }

  async function pair(e: SubmitEvent) {
    e.preventDefault()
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

  async function unpair() {
    if (!confirm('Unpair this device? Local data stays; changes not yet synced wait until you pair again.')) return
    const n = await attempt(SettingsService.Unpair())
    if (n !== undefined) {
      app.notify(n ? `Unpaired; ${n} change(s) still waiting` : 'Unpaired')
      await reload()
    }
  }

  async function theme(t: string) {
    if (!s) return
    await attempt(SettingsService.SetPrefs({ ...s.prefs, theme: t }))
    await reload()
    applyTheme(t)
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

<div class="screen">
  <h1>Settings</h1>
  {#if s}
    <section>
      <h2>Sync</h2>
      {#if s.server}
        <dl>
          <dt>Server</dt><dd>{s.server}</dd>
          <dt>This device</dt><dd>{s.device_name} <span class="muted">({s.device_id})</span></dd>
        </dl>
        <div class="row">
          <button onclick={fullSync} title="Replace the incremental pull with a full snapshot (life sync --full)">Full sync</button>
          <button class="danger" onclick={unpair}>Unpair</button>
        </div>
      {:else}
        <p class="muted">Run <code>lifed pair</code> on the server, then enter the code here.</p>
        <form class="form" onsubmit={pair}>
          <label>Server URL <input bind:value={server} placeholder="https://life.example.org" required /></label>
          <div class="row">
            <label>Pairing code <input bind:value={code} required autocomplete="off" /></label>
            <label>Device name <input bind:value={name} placeholder="this computer's name" /></label>
          </div>
          {#if error}<p class="error">{error}</p>{/if}
          <div><button class="primary" type="submit" disabled={busy}>{busy ? 'Pairing…' : 'Pair'}</button></div>
        </form>
      {/if}
    </section>

    <section>
      <h2>Appearance</h2>
      <div class="row">
        {#each ['system', 'light', 'dark'] as t (t)}
          <label class="radio"><input type="radio" name="theme" checked={s.prefs.theme === t} onchange={() => theme(t)} /> {t}</label>
        {/each}
      </div>
    </section>

    <section>
      <h2>Collections</h2>
      <p class="muted">
        Notebooks, calendars and address books, and the ones new items, events, tasks, journal entries and contacts
        go to: see <a href={href('collections')}>Collections</a>.
      </p>
    </section>

    <section>
      <h2>From config.toml</h2>
      <p class="muted">Shared with the CLI; change them with <code>life config</code> or by editing the file.</p>
      <dl>
        <dt>External editor</dt><dd><code>{s.editor}</code></dd>
        <dt>Time zone</dt><dd>{s.timezone}</dd>
        <dt>Week starts</dt><dd>{s.week_start}</dd>
        <dt>Date format</dt><dd>{s.date_format}</dd>
        <dt>Config file</dt><dd><code>{s.config_file}</code></dd>
        <dt>Database</dt><dd><code>{s.database}</code></dd>
      </dl>
    </section>
  {/if}
</div>

<style>
  section {
    margin-bottom: 2rem;
    max-width: 44rem;
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.3rem 1rem;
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
    text-transform: capitalize;
  }
</style>
