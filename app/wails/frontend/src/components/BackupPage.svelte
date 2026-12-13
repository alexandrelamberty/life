<script lang="ts">
  // Settings → Backup (decision 0074): this device's own backups (list,
  // back up now, restore on a device that is not paired) and where and
  // when it backs itself up.
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Dialog from './Dialog.svelte'
  import IconButton from './IconButton.svelte'
  import { BackupService, UI, message, type BackupInfo, type BackupState, type ShareBackups } from '../lib/api'
  import { href } from '../lib/route'
  import { humanSize } from '../lib/attach'
  import { filesText, validTime } from '../lib/backups'
  import { app } from '../lib/state.svelte'

  let data: BackupState | null = $state(null)
  let error = $state('')
  let loading = $state(false)
  let backingUp = $state(false)

  // The schedule form, filled from data.settings.
  let dir = $state('')
  let daily = $state(false)
  let at = $state('12:30')
  let keep = $state(14)
  let share = $state('')
  let sharePath = $state('')
  let saving = $state(false)

  // The copies on the share, asked apart: a share may be slow to answer.
  let remote: ShareBackups | null = $state(null)
  let remoteError = $state('')
  let remoteLoading = $state(false)
  let formError = $state('')

  // The restore dialog; from = the share it is on, '' = this device.
  let restoring: BackupInfo | null = $state(null)
  let from = $state('')
  let typed = $state('')
  let running = $state(false)
  let restoreError = $state('')

  function fill(d: BackupState) {
    dir = d.settings.dir
    daily = d.settings.at !== ''
    at = d.settings.at || '12:30'
    keep = d.settings.keep_days
    share = d.settings.share ?? ''
    sharePath = d.settings.share_path ?? ''
  }

  async function loadRemote(d: BackupState) {
    remote = null
    remoteError = ''
    if (!d.settings.share) return
    remoteLoading = true
    try {
      remote = await BackupService.ShareBackups()
    } catch (e) {
      remoteError = message(e)
    } finally {
      remoteLoading = false
    }
  }

  async function load() {
    loading = true
    try {
      const d = await BackupService.State()
      if (d) {
        data = d
        fill(d)
        loadRemote(d)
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

  function differs(d: BackupState | null): boolean {
    if (!d) return false
    return (
      dir !== d.settings.dir ||
      (daily ? at : '') !== d.settings.at ||
      Number(keep) !== d.settings.keep_days ||
      share !== (d.settings.share ?? '') ||
      (share !== '' && sharePath.trim() !== (d.settings.share_path ?? ''))
    )
  }
  let changed = $derived(differs(data))

  async function chooseFolder() {
    try {
      const f = await UI.ChooseFolder('Folder for the backups')
      if (f) dir = f
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!data) return
    const time = daily ? at : ''
    if (!validTime(time)) {
      formError = 'The time is HH:MM, for example 12:30.'
      return
    }
    saving = true
    formError = ''
    try {
      const s = await BackupService.SetSettings({
        ...data.settings,
        dir: dir.trim(),
        at: time,
        keep_days: Number(keep),
        share,
        share_path: share ? sharePath.trim() : '',
      })
      if (s) {
        data.settings = s
        fill(data)
        loadRemote(data)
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
      const b = await BackupService.BackupNow()
      app.notify(`Backed up as ${b?.name}`)
      await load()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      backingUp = false
    }
  }

  function openRestore(b: BackupInfo, on = '') {
    restoring = b
    from = on
    typed = ''
    restoreError = ''
  }

  function closeRestore() {
    if (running) return
    restoring = null
  }

  async function restore(e: SubmitEvent) {
    e.preventDefault()
    if (!restoring || typed !== restoring.name) return
    const name = restoring.name
    running = true
    restoreError = ''
    try {
      const r = await BackupService.Restore(from ? `${from}:${name}` : name, typed)
      running = false
      restoring = null
      let msg = `Restored ${name}`
      if (r?.files) msg += `; ${r.files} attachment ${r.files === 1 ? 'file' : 'files'} copied back`
      app.notify(msg)
      app.changed()
      await load()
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
    <h2>Backup</h2>
    <IconButton icon={RefreshCw} size={16} label="Reload" onclick={load} disabled={loading} busy={loading} />
  </div>
  {#if error}
    <p class="error">{error}</p>
  {:else if data}
    <p class="muted">
      This device backs up its database, its configuration and the attachment files, each file copied once, in
      <code>{data.settings.dir}</code>.
      {#if !data.can_restore}
        It is paired: the server holds its data, so restore the server's backup instead (Settings → Server). These
        backups are a copy of your own.
      {/if}
    </p>
    {#if data.settings.last_error}<p class="error">The last daily backup failed: {data.settings.last_error}</p>{/if}
    <div><button class="primary" onclick={backupNow} disabled={backingUp}>{backingUp ? 'Backing up…' : 'Back up now'}</button></div>
    {#if (data.backups ?? []).length === 0}
      <p class="muted">No backups yet.</p>
    {:else}
      <table>
        <thead><tr><th>Made</th><th>Database</th><th>Attachments</th><th>Device</th><th></th></tr></thead>
        <tbody>
          {#each data.backups ?? [] as b (b.name)}
            <tr>
              <td>
                {when(b.created)}{#if b.scheduled}<span class="muted">{' · daily'}</span>{/if}
                <div class="muted name">{b.name}</div>
              </td>
              <td>{humanSize(b.db_bytes)}</td>
              <td>{filesText(b)}</td>
              <td>{b.device || '—'}</td>
              <td>
                <div class="actions">
                  {#if data.can_restore}<button class="danger" onclick={() => openRestore(b)}>Restore…</button>{/if}
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}

    {#if data.settings.share}
      <h3>On share {data.settings.share}</h3>
      <p class="muted">
        Each backup is copied to <a href={href('settings', 'shares')}>share {data.settings.share}</a>{#if data.settings.share_path}, folder
          <code>{data.settings.share_path}</code>{/if}, which keeps the same days.
      </p>
      {#if remoteLoading}
        <p class="muted">Asking the share…</p>
      {:else if remoteError}
        <p class="error">{remoteError}</p>
      {:else if remote && (remote.backups ?? []).length === 0}
        <p class="muted">No backups on the share yet: the next one goes there.</p>
      {:else if remote}
        <table>
          <thead><tr><th>Made</th><th>Database</th><th>Attachments</th><th>Device</th><th></th></tr></thead>
          <tbody>
            {#each remote.backups ?? [] as b (b.name)}
              <tr>
                <td>
                  {when(b.created)}{#if b.scheduled}<span class="muted">{' · daily'}</span>{/if}
                  <div class="muted name">{b.name}</div>
                </td>
                <td>{humanSize(b.db_bytes)}</td>
                <td>{filesText(b)}</td>
                <td>{b.device || '—'}</td>
                <td>
                  <div class="actions">
                    {#if data.can_restore}<button class="danger" onclick={() => openRestore(b, remote!.share)}>Restore…</button>{/if}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    {/if}

    <h3>Schedule</h3>
    <form onsubmit={save}>
      <label class="check"><input type="checkbox" bind:checked={daily} /> Back up every day at</label>
      <div class="row">
        <label>Time <input type="time" bind:value={at} disabled={!daily} required={daily} /></label>
        <label>Keep (days) <input type="number" min="1" max="3650" bind:value={keep} required /></label>
      </div>
      <div class="wide">
        <label for="backup-dir">Folder</label>
        <div class="folder">
          <input id="backup-dir" bind:value={dir} placeholder={data.settings.default_dir} required spellcheck="false" />
          {#if !app.mobile}<button type="button" onclick={chooseFolder}><FolderOpen size={16} /> Choose…</button>{/if}
        </div>
      </div>
      <div class="row">
        <label
          >Copy each backup to
          <select bind:value={share}>
            <option value="">no share</option>
            {#each data.shares ?? [] as s (s)}<option value={s}>share {s}</option>{/each}
          </select></label
        >
        {#if share}<label>Folder on the share <input bind:value={sharePath} placeholder="life/laptop" spellcheck="false" /></label>{/if}
      </div>
      {#if (data.shares ?? []).length === 0}
        <p class="muted small">Add a NAS or another machine in <a href={href('settings', 'shares')}>Network shares</a> to copy the backups there.</p>
      {/if}
      <p class="muted">
        Best on another disk or a mounted NAS share. The app makes the daily backup once the time has passed, while it
        runs{app.mobile ? ' and in the background when the phone has a network' : ''}; on a computer, the CLI's
        <code>life backups now --due</code> in a timer makes it when the app is closed.
      </p>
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
      <h2 id="restore-title">Restore the backup of {when(restoring.created)}{from ? ` from share ${from}` : ''}?</h2>
      <p>
        Everything on this device goes back to this backup: what you wrote since is gone. This device keeps its current
        database next to it (<code>life.db.before-restore-…</code>), and its backup settings.
      </p>
      <label class="wide"><span>Type <b>{restoring.name}</b> to restore it</span> <input bind:value={typed} disabled={running} autocomplete="off" spellcheck="false" /></label>
      {#if running}<p class="muted">Restoring… the backup is checked first.</p>{/if}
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
  .name,
  .small {
    font-size: 0.8em;
  }
  select {
    min-width: 12rem;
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
  .folder {
    display: flex;
    gap: 0.5rem;
    max-width: 36rem;
  }
  .folder input {
    flex: 1;
    min-width: 0;
  }
  .wide > input {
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
