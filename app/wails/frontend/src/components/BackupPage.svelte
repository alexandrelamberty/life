<script lang="ts">
  // Settings → Backup (decision 0074): this device's own backups (list,
  // back up now, restore on a device that is not paired) and where and
  // when it backs itself up.
  import { esc, locale, t } from '../lib/i18n.svelte'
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
      const f = await UI.ChooseFolder(t('backup.choose_folder'))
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
      formError = t('backup.bad_time')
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
      app.notify(t('server.settings_saved'))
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
      app.notify(t('server.backed_up', { name: b?.name ?? '' }))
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
      let msg = t('backups.restored', { name })
      if (r?.files) msg += t('backups.copied_back', { n: r.files })
      app.notify(msg)
      app.changed()
      await load()
    } catch (err) {
      restoreError = message(err)
    } finally {
      running = false
    }
  }

  const when = (ts: string) => new Date(ts).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' })
</script>

<section>
  <div class="head">
    <h2>{t('backup.title')}</h2>
    <IconButton icon={RefreshCw} size={16} label={t('devices.reload')} onclick={load} disabled={loading} busy={loading} />
  </div>
  {#if error}
    <p class="error">{error}</p>
  {:else if data}
    <p class="muted">
      {@html t('backup.help', { dir: `<code>${esc(data.settings.dir)}</code>` })}
      {#if !data.can_restore}
        {t('backup.paired')}
      {/if}
    </p>
    {#if data.settings.last_error}<p class="error">{t('server.last_failed', { error: data.settings.last_error })}</p>{/if}
    <div><button class="primary" onclick={backupNow} disabled={backingUp}>{backingUp ? t('server.backing_up') : t('server.back_up_now')}</button></div>
    {#if (data.backups ?? []).length === 0}
      <p class="muted">{t('server.no_backups')}</p>
    {:else}
      <table>
        <thead><tr><th>{t('server.col.made')}</th><th>{t('server.col.db')}</th><th>{t('server.col.attachments')}</th><th>{t('backup.col.device')}</th><th></th></tr></thead>
        <tbody>
          {#each data.backups ?? [] as b (b.name)}
            <tr>
              <td>
                {when(b.created)}{#if b.scheduled}<span class="muted">{t('server.daily')}</span>{/if}
                <div class="muted name">{b.name}</div>
              </td>
              <td>{humanSize(b.db_bytes)}</td>
              <td>{filesText(b)}</td>
              <td>{b.device || '—'}</td>
              <td>
                <div class="actions">
                  {#if data.can_restore}<button class="danger" onclick={() => openRestore(b)}>{t('server.restore_ellipsis')}</button>{/if}
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}

    {#if data.settings.share}
      <h3>{t('backup.on_share', { share: data.settings.share })}</h3>
      <p class="muted">
        {@html t(data.settings.share_path ? 'backup.copied_to_folder' : 'backup.copied_to', {
          link: `<a href="${href('settings', 'shares')}">${esc(t('backup.share', { share: data.settings.share }))}</a>`,
          folder: `<code>${esc(data.settings.share_path ?? "")}</code>`,
        })}
      </p>
      {#if remoteLoading}
        <p class="muted">{t('backup.asking')}</p>
      {:else if remoteError}
        <p class="error">{remoteError}</p>
      {:else if remote && (remote.backups ?? []).length === 0}
        <p class="muted">{t('backup.share_empty')}</p>
      {:else if remote}
        <table>
          <thead><tr><th>{t('server.col.made')}</th><th>{t('server.col.db')}</th><th>{t('server.col.attachments')}</th><th>{t('backup.col.device')}</th><th></th></tr></thead>
          <tbody>
            {#each remote.backups ?? [] as b (b.name)}
              <tr>
                <td>
                  {when(b.created)}{#if b.scheduled}<span class="muted">{t('server.daily')}</span>{/if}
                  <div class="muted name">{b.name}</div>
                </td>
                <td>{humanSize(b.db_bytes)}</td>
                <td>{filesText(b)}</td>
                <td>{b.device || '—'}</td>
                <td>
                  <div class="actions">
                    {#if data.can_restore}<button class="danger" onclick={() => openRestore(b, remote!.share)}>{t('server.restore_ellipsis')}</button>{/if}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    {/if}

    <h3>{t('server.schedule')}</h3>
    <form onsubmit={save}>
      <label class="check"><input type="checkbox" bind:checked={daily} /> {t('server.every_day')}</label>
      <div class="row">
        <label>{t('backup.time')} <input type="time" bind:value={at} disabled={!daily} required={daily} /></label>
        <label>{t('server.keep')} <input type="number" min="1" max="3650" bind:value={keep} required /></label>
      </div>
      <div class="wide">
        <label for="backup-dir">{t('backup.folder')}</label>
        <div class="folder">
          <input id="backup-dir" bind:value={dir} placeholder={data.settings.default_dir} required spellcheck="false" />
          {#if !app.mobile}<button type="button" onclick={chooseFolder}><FolderOpen size={16} /> {t('backup.choose')}</button>{/if}
        </div>
      </div>
      <div class="row">
        <label
          >{t('backup.copy_to')}
          <select bind:value={share}>
            <option value="">{t('backup.no_share')}</option>
            {#each data.shares ?? [] as s (s)}<option value={s}>{t('backup.share_option', { share: s })}</option>{/each}
          </select></label
        >
        {#if share}<label>{t('backup.share_folder')} <input bind:value={sharePath} placeholder="life/laptop" spellcheck="false" /></label>{/if}
      </div>
      {#if (data.shares ?? []).length === 0}
        <p class="muted small">{@html t('backup.add_share', { link: `<a href="${href('settings', 'shares')}">${t('backup.shares_link')}</a>` })}</p>
      {/if}
      <p class="muted">
        {@html t(app.mobile ? 'backup.best.mobile' : 'backup.best.desktop', { cmd: '<code>life backups now --due</code>' })}
      </p>
      {#if formError}<p class="error">{formError}</p>{/if}
      <div><button type="submit" disabled={!changed || saving}>{saving ? t('server.saving') : t('common.save')}</button></div>
    </form>
  {:else}
    <p class="muted">{t('common.loading')}</p>
  {/if}
</section>

{#if restoring}
  <Dialog labelledby="restore-title" onclose={closeRestore}>
    <form onsubmit={restore}>
      <h2 id="restore-title">
        {from ? t('backup.restore.from', { when: when(restoring.created), share: from }) : t('server.restore.title', { when: when(restoring.created) })}
      </h2>
      <p>
        {@html t('backup.restore.help', { file: '<code>life.db.before-restore-…</code>' })}
      </p>
      <label class="wide"><span>{@html t('server.restore.type', { name: `<b>${esc(restoring.name)}</b>` })}</span> <input bind:value={typed} disabled={running} autocomplete="off" spellcheck="false" /></label>
      {#if running}<p class="muted">{t('backup.restoring_help')}</p>{/if}
      {#if restoreError}<p class="error">{restoreError}</p>{/if}
      <div class="buttons">
        <button type="button" onclick={closeRestore} disabled={running}>{t('common.cancel')}</button>
        <button type="submit" class="danger" disabled={typed !== restoring.name || running}>{running ? t('server.restoring') : t('server.restore')}</button>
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
