<script lang="ts">
  // Settings → Server (decision 0073), for an admin device: the server's
  // backups (list, back up now, download), where and when it backs itself
  // up, and restoring a backup while the server runs.
  import Download from '@lucide/svelte/icons/download'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Dialog from './Dialog.svelte'
  import IconButton from './IconButton.svelte'
  import { DeviceService, ServerService, SyncService, UI, message, type BackupInfo, type Device, type ServerBackups } from '../lib/api'
  import { humanSize } from '../lib/attach'
  import { filesText, restoreText, validTime } from '../lib/backups'
  import { app } from '../lib/state.svelte'

  let self: Device | null = $state(null)
  let data: ServerBackups | null = $state(null)
  let error = $state('')
  let loading = $state(false)
  let backingUp = $state(false)
  let downloading = $state('')

  // The schedule form, filled from data.settings.
  let dir = $state('')
  let daily = $state(false)
  let at = $state('03:00')
  let keep = $state(14)
  let saving = $state(false)
  let formError = $state('')

  // The restore dialog.
  let restoring: BackupInfo | null = $state(null)
  let typed = $state('')
  let running = $state(false)
  let restoreError = $state('')

  function fill(d: ServerBackups) {
    dir = d.settings.dir
    daily = d.settings.at !== ''
    at = d.settings.at || '03:00'
    keep = d.settings.keep_days
  }

  async function load() {
    loading = true
    try {
      self = await DeviceService.Self()
      if (self?.admin) {
        const d = await ServerService.Backups()
        if (d && !d.swapping) {
          data = d
          fill(d)
        }
      }
      error = ''
    } catch (e) {
      error = message(e)
    } finally {
      loading = false
    }
  }

  $effect(() => {
    load()
  })

  function differs(d: ServerBackups | null): boolean {
    if (!d) return false
    return dir !== d.settings.dir || (daily ? at : '') !== d.settings.at || Number(keep) !== d.settings.keep_days
  }
  let changed = $derived(differs(data))

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!data) return
    const time = daily ? at : ''
    if (!validTime(time)) {
      formError = 'The time is HH:MM, for example 03:30.'
      return
    }
    saving = true
    formError = ''
    try {
      const s = await ServerService.SetSettings({ ...data.settings, dir: dir.trim(), at: time, keep_days: Number(keep) })
      if (s) {
        data.settings = s
        fill(data)
      }
      app.notify('Backup settings saved')
    } catch (err) {
      formError = message(err)
    } finally {
      saving = false
    }
  }

  async function backupNow() {
    backingUp = true
    try {
      const b = await ServerService.BackupNow()
      app.notify(`Backed up as ${b?.name}`)
      await load()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      backingUp = false
    }
  }

  async function download(b: BackupInfo) {
    downloading = b.name
    try {
      if (await UI.SaveServerBackup(b.name)) app.notify(`Saved backup ${b.name}`)
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      downloading = ''
    }
  }

  function openRestore(b: BackupInfo) {
    restoring = b
    typed = ''
    restoreError = ''
  }

  function closeRestore() {
    if (running) return
    restoring = null
  }

  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

  async function restore(e: SubmitEvent) {
    e.preventDefault()
    if (!restoring || typed !== restoring.name) return
    const name = restoring.name
    running = true
    restoreError = ''
    try {
      await ServerService.Restore(name, typed)
      // The server copies and checks the backup, then pauses a moment to
      // swap it in: ask until it is done.
      for (;;) {
        await sleep(700)
        const d = await ServerService.Backups()
        if (!d || d.swapping || !d.restore || d.restore.state === 'running') continue
        data = d
        fill(d)
        if (d.restore.state === 'failed') {
          restoreError = restoreText(d.restore)
          return
        }
        break
      }
      running = false
      restoring = null
      app.notify(`Restored ${name}; syncing`)
      await SyncService.SyncNow(false)
      app.changed()
    } catch (err) {
      restoreError = message(err)
    } finally {
      running = false
    }
  }

  const when = (ts: string) => new Date(ts).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
</script>

<section>
  <div class="head">
    <h2>Server</h2>
    <IconButton icon={RefreshCw} size={16} label="Reload" onclick={load} disabled={loading} busy={loading} />
  </div>
  {#if error}
    <p class="error">{error}</p>
  {:else if !self}
    <p class="muted">{loading ? 'Loading…' : 'This device is not paired with a server: pair it in Sync.'}</p>
  {:else if !self.admin}
    <p>
      <b>{self.name}</b> is not an admin of the server, so it cannot see or restore its backups. Make it one on the
      server with <code>lifed devices admin {self.id}</code>, or from an admin device.
    </p>
  {:else if data}
    {#if data.restore}
      <p class:error={data.restore.state === 'failed'} class="banner">{restoreText(data.restore)}</p>
    {/if}

    <h3>Backups</h3>
    <p class="muted">
      The server backs up its database, its configuration and the attachment files, each file copied once. In
      <code>{data.settings.dir}</code> on the server.
    </p>
    {#if data.settings.last_error}<p class="error">The last daily backup failed: {data.settings.last_error}</p>{/if}
    <div><button class="primary" onclick={backupNow} disabled={backingUp}>{backingUp ? 'Backing up…' : 'Back up now'}</button></div>
    {#if (data.backups ?? []).length === 0}
      <p class="muted">No backups yet.</p>
    {:else}
      <table>
        <thead><tr><th>Made</th><th>Database</th><th>Attachments</th><th>Version</th><th></th></tr></thead>
        <tbody>
          {#each data.backups ?? [] as b (b.name)}
            <tr>
              <td>
                {when(b.created)}{#if b.scheduled}<span class="muted">{' · daily'}</span>{/if}
                <div class="muted name">{b.name}</div>
              </td>
              <td>{humanSize(b.db_bytes)}</td>
              <td>{filesText(b)}</td>
              <td>{b.version}</td>
              <td>
                <div class="actions">
                  {#if !app.mobile}
                    <IconButton
                      icon={Download}
                      size={16}
                      label="Download"
                      onclick={() => download(b)}
                      disabled={!!downloading}
                      busy={downloading === b.name}
                    />
                  {/if}
                  <button class="danger" onclick={() => openRestore(b)}>Restore…</button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}

    <h3>Schedule</h3>
    <form onsubmit={save}>
      <label class="check"><input type="checkbox" bind:checked={daily} /> Back up every day at</label>
      <div class="row">
        <label>Time (server) <input type="time" bind:value={at} disabled={!daily} required={daily} /></label>
        <label>Keep (days) <input type="number" min="1" max="3650" bind:value={keep} required /></label>
      </div>
      <label class="wide"
        >Folder on the server <input bind:value={dir} placeholder={data.settings.default_dir} required spellcheck="false" /></label
      >
      <p class="muted">An absolute path on the server, outside its data folder: another disk or a mounted NAS share.</p>
      {#if formError}<p class="error">{formError}</p>{/if}
      <div><button type="submit" disabled={!changed || saving}>{saving ? 'Saving…' : 'Save'}</button></div>
    </form>
  {:else}
    <p class="muted">Loading…</p>
  {/if}
</section>

{#if restoring}
  <Dialog labelledby="restore-title" onclose={closeRestore}>
    <form onsubmit={restore}>
      <h2 id="restore-title">Restore the backup of {when(restoring.created)}?</h2>
      <p>
        Everything on the server goes back to this backup. Each device then reloads the server's data on its next sync
        and sends back the changes it made since, so nothing is lost. The devices stay paired. The server keeps its
        current database next to it.
      </p>
      <label class="wide"><span>Type <b>{restoring.name}</b> to restore it</span> <input bind:value={typed} disabled={running} autocomplete="off" spellcheck="false" /></label>
      {#if running}<p class="muted">Restoring… the server checks the backup, then pauses a moment to swap it in.</p>{/if}
      {#if restoreError}<p class="error">{restoreError}</p>{/if}
      <div class="buttons">
        <button type="button" onclick={closeRestore} disabled={running}>Cancel</button>
        <button type="submit" class="danger" disabled={typed !== restoring.name || running}>{running ? 'Restoring…' : 'Restore'}</button>
      </div>
    </form>
  </Dialog>
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  h2 {
    margin: 0;
  }
  h3 {
    margin: 1.5rem 0 0.25rem;
  }
  section > p,
  section > div,
  form > p,
  form > div {
    margin: 0.6rem 0;
  }
  .banner {
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin-top: 0.75rem;
  }
  th,
  td {
    text-align: left;
    padding: 0.4rem 0.5rem;
    border-bottom: 1px solid var(--border);
    vertical-align: top;
  }
  th {
    font-size: 0.8rem;
    color: var(--fg-muted);
    text-transform: uppercase;
  }
  .name {
    font-size: 0.8em;
  }
  .actions {
    display: flex;
    gap: 0.4rem;
    justify-content: flex-end;
    align-items: center;
  }
  .row {
    display: flex;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .row label,
  .wide {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .wide input {
    width: 100%;
    max-width: 36rem;
  }
  .check {
    display: flex;
    gap: 0.4rem;
    align-items: center;
    margin: 0.5rem 0;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
  }

  /* The phone: the table as stacked rows. */
  :global(html.mobile) thead {
    display: none;
  }
  :global(html.mobile) tr {
    display: grid;
    grid-template-columns: 1fr 1fr;
    border-bottom: 1px solid var(--border);
    padding: 0.4rem 0;
  }
  :global(html.mobile) td {
    border: none;
    padding: 0.1rem 0.25rem;
  }
  :global(html.mobile) td:first-child {
    grid-column: 1 / -1;
  }
</style>
