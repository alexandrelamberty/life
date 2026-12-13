<script lang="ts">
  // Settings → Network shares (decision 0075): this device's SMB, WebDAV,
  // SFTP and local folder shares. A share is saved once it answers; an
  // SFTP server's host key is shown to trust the first time.
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import IconButton from './IconButton.svelte'
  import { ShareService, message, type HostKey, type ShareView } from '../lib/api'
  import { href } from '../lib/route'
  import { entriesText, kindLabel, shareKind, validShareName } from '../lib/shares'
  import { app, confirmDialog } from '../lib/state.svelte'

  let list: ShareView[] | null = $state(null)
  let error = $state('')
  let loading = $state(false)
  let testing = $state('')

  // The form: a new share, or the one being edited.
  let editing = $state('') // the name of the share being edited; '' = a new one
  let name = $state('')
  let url = $state('')
  let user = $state('')
  let password = $state('')
  let saving = $state(false)
  let formError = $state('')
  let hostKey: HostKey | null = $state(null)
  let open = $state(false)

  let kind = $derived(shareKind(url))

  async function load() {
    loading = true
    try {
      list = (await ShareService.List()) ?? []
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

  function startNew() {
    editing = ''
    name = url = user = password = ''
    formError = ''
    hostKey = null
    open = true
  }

  function startEdit(s: ShareView) {
    editing = s.name
    name = s.name
    url = s.url
    user = s.user ?? ''
    password = ''
    formError = ''
    hostKey = null
    open = true
  }

  async function save(e?: SubmitEvent, trusted = '') {
    e?.preventDefault()
    if (!validShareName(name)) {
      formError = 'A name is lower-case letters, digits and dashes, for example nas.'
      return
    }
    saving = true
    formError = ''
    try {
      const r = await ShareService.Save({ name, url: url.trim(), user: user.trim(), host_key: trusted }, password, editing !== '')
      if (r?.host_key) {
        hostKey = r.host_key
        return
      }
      app.notify(`Share ${name} saved: it answers, ${entriesText(r?.entries ?? 0)} in its folder`)
      open = false
      hostKey = null
      password = ''
      await load()
    } catch (err) {
      formError = message(err)
    } finally {
      saving = false
    }
  }

  async function test(s: ShareView) {
    testing = s.name
    try {
      const n = await ShareService.Test(s.name)
      app.notify(`Share ${s.name} answers: ${entriesText(n)} in its folder`)
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      testing = ''
    }
  }

  async function remove(s: ShareView) {
    const ok = await confirmDialog({
      title: `Forget share ${s.name}?`,
      message: 'This device forgets the share and its password. The files on the share stay.',
      confirm: 'Forget',
      danger: true,
    })
    if (!ok) return
    try {
      await ShareService.Remove(s.name)
      app.notify(`Share ${s.name} forgotten`)
      await load()
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  const placeholder: Record<string, string> = {
    smb: 'smb://nas.local/backup/life',
    webdav: 'https://nas.local:5006/life',
    sftp: 'sftp://nas.local/volume1/life',
    local: '/mnt/nas/life',
  }
</script>

<section>
  <div class="head">
    <h2>Network shares</h2>
    <IconButton icon={RefreshCw} size={16} label="Reload" onclick={load} disabled={loading} busy={loading} />
  </div>
  <p class="muted">
    Folders on a NAS or another machine that this device reaches by itself: SMB, WebDAV, SFTP, or a local folder
    (another disk, a mounted share). Backups can be copied to one in <a href={href('settings', 'backup')}>Backup</a>.
    Passwords stay on this device, in its keyring.
  </p>
  {#if error}
    <p class="error">{error}</p>
  {:else if list}
    {#if list.length === 0}
      <p class="muted">No shares yet.</p>
    {:else}
      <table>
        <thead><tr><th>Name</th><th>Address</th><th>User</th><th></th></tr></thead>
        <tbody>
          {#each list as s (s.name)}
            <tr>
              <td>
                <b>{s.name}</b>{#if s.backups}<span class="muted">{' · backups'}</span>{/if}
                <div class="muted small">{kindLabel(s.kind)}</div>
              </td>
              <td class="url">
                {s.url}
                {#if s.host_key_fingerprint}<div class="muted small">host key {s.host_key_fingerprint}</div>{/if}
              </td>
              <td>{s.user || '—'}</td>
              <td>
                <div class="actions">
                  <button onclick={() => test(s)} disabled={!!testing}>{testing === s.name ? 'Testing…' : 'Test'}</button>
                  <button onclick={() => startEdit(s)}>Edit</button>
                  <button class="danger" onclick={() => remove(s)}>Forget</button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
    {#if !open}
      <div><button class="primary" onclick={startNew}>Add a share</button></div>
    {:else}
      <h3>{editing ? `Edit ${editing}` : 'Add a share'}</h3>
      <form onsubmit={save}>
        <div class="row">
          <label>Name <input bind:value={name} disabled={!!editing || saving} placeholder="nas" required autocomplete="off" spellcheck="false" /></label>
        </div>
        <label class="wide"
          ><span>Address{#if kind}<span class="muted">{' · ' + kindLabel(kind)}</span>{/if}</span>
          <input bind:value={url} disabled={saving} placeholder={placeholder[kind] ?? 'smb://nas.local/backup/life'} required spellcheck="false" /></label
        >
        <p class="muted small">
          SMB: <code>smb://host/share/folder</code> · WebDAV: <code>https://host/folder</code> · SFTP:
          <code>sftp://host/folder</code> · a folder: <code>/mnt/nas</code>
        </p>
        {#if kind !== 'local'}
          <div class="row">
            <label>User <input bind:value={user} disabled={saving} autocomplete="off" spellcheck="false" /></label>
            <label
              >Password <input
                type="password"
                bind:value={password}
                disabled={saving}
                placeholder={editing ? 'unchanged' : ''}
                autocomplete="new-password"
              /></label
            >
          </div>
        {/if}
        {#if hostKey}
          <div class="banner" class:error={hostKey.changed}>
            {#if hostKey.changed}
              <p>
                <b>The server's host key changed</b> to <code>{hostKey.fingerprint}</code>. If the server was not reinstalled,
                someone may be in between: do not trust it.
              </p>
            {:else}
              <p>
                The SFTP server's host key is <code>{hostKey.fingerprint}</code>. Compare it with the server's
                (<code>ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</code> on it) before you trust it.
              </p>
            {/if}
            <div class="buttons">
              <button type="button" onclick={() => (hostKey = null)}>Cancel</button>
              <button type="button" class={hostKey.changed ? 'danger' : 'primary'} onclick={() => save(undefined, hostKey!.key)} disabled={saving}
                >Trust this key</button
              >
            </div>
          </div>
        {/if}
        {#if formError}<p class="error">{formError}</p>{/if}
        <div class="buttons start">
          <button type="submit" class="primary" disabled={saving || !!hostKey}>{saving ? 'Connecting…' : 'Save'}</button>
          <button type="button" onclick={() => (open = false)} disabled={saving}>Cancel</button>
        </div>
      </form>
    {/if}
  {:else}
    <p class="muted">Loading…</p>
  {/if}
</section>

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
  .small {
    font-size: 0.8em;
  }
  .banner {
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .banner p {
    margin: 0 0 0.5rem;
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
  .url {
    word-break: break-all;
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
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
  }
  .buttons.start {
    justify-content: flex-start;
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
  :global(html.mobile) td:first-child,
  :global(html.mobile) td.url,
  :global(html.mobile) td:last-child {
    grid-column: 1 / -1;
  }
</style>
