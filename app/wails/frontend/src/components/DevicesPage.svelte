<script lang="ts">
  // Settings → Devices (decisions 0070, 0071). Every paired device sees
  // whether it is an admin; an admin device also sees the server's devices
  // (revoke one, give or take the admin right) and pairs another device with
  // a QR code that the other device scans in Settings → Sync.
  import { esc, locale, t } from '../lib/i18n.svelte'
  import QrCode from '@lucide/svelte/icons/qr-code'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Dialog from './Dialog.svelte'
  import IconButton from './IconButton.svelte'
  import { DeviceService, message, type Device, type PairCode } from '../lib/api'
  import { sortDevices } from '../lib/devices'
  import { app, attempt, confirmDialog } from '../lib/state.svelte'

  let self: Device | null = $state(null)
  let devices: Device[] = $state([])
  let error = $state('')
  let loading = $state(false)

  let pairing = $state(false) // the Pair a device dialog
  let asAdmin = $state(false)
  let code: PairCode | null = $state(null)
  let codeError = $state('')

  async function load() {
    loading = true
    try {
      self = await DeviceService.Self()
      devices = self?.admin ? sortDevices((await DeviceService.List()) ?? []) : []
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

  async function newCode() {
    codeError = ''
    code = null
    try {
      code = await DeviceService.NewPairCode(asAdmin)
    } catch (e) {
      codeError = message(e)
    }
  }

  function openPairing() {
    asAdmin = false
    pairing = true
    newCode()
  }

  function closePairing() {
    pairing = false
    code = null
    load() // the new device shows up once it paired
  }

  async function revoke(d: Device) {
    const ok = await confirmDialog({
      title: t('devices.revoke.title', { name: d.name }),
      message: t('devices.revoke.message'),
      confirm: t('devices.revoke'),
      danger: true,
    })
    if (!ok) return
    if (await attempt(DeviceService.Revoke(d.id), t('devices.revoked_name', { name: d.name }))) await load()
  }

  async function setAdmin(d: Device, on: boolean) {
    if (await attempt(DeviceService.SetAdmin(d.id, on), on ? t('devices.is_admin', { name: d.name }) : t('devices.not_admin_now', { name: d.name }))) await load()
  }

  const until = (ts: string) => new Date(ts).toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' })
  const seen = (d: Device) => (d.last_seen ? new Date(d.last_seen).toLocaleString(locale()) : t('devices.never'))
</script>

<section>
  <div class="head">
    <h2>{t('devices.title')}</h2>
    <IconButton icon={RefreshCw} size={16} label={t('devices.reload')} onclick={load} disabled={loading} busy={loading} />
  </div>
  {#if error}
    <p class="error">{error}</p>
  {:else if !self}
    <p class="muted">{loading ? t('common.loading') : t('devices.not_paired')}</p>
  {:else if !self.admin}
    <p>
      {@html t('devices.not_admin', { name: `<b>${esc(self.name)}</b>`, cmd: `<code>lifed devices admin ${esc(self.id)}</code>` })}
    </p>
  {:else}
    <p class="muted">{t('devices.admin_here')}</p>
    <div><button class="primary" onclick={openPairing}><QrCode size={16} /> {t('devices.pair')}</button></div>
    <table>
      <thead><tr><th>{t('devices.col.name')}</th><th>{t('devices.col.kind')}</th><th>{t('devices.col.seen')}</th><th>{t('devices.col.admin')}</th><th></th></tr></thead>
      <tbody>
        {#each devices as d (d.id)}
          <tr class:revoked={d.revoked}>
            <td>
              {d.name}{#if d.self}<span class="muted">{t('devices.this')}</span>{/if}
              <div class="muted id">{d.id}</div>
            </td>
            <td>{d.scope === 'dav' ? t('devices.dav') : t('devices.app')}{#if d.revoked}<span class="muted">{t('devices.revoked')}</span>{/if}</td>
            <td>{seen(d)}</td>
            <td>
              {#if d.scope === 'app' && !d.revoked}
                <input
                  type="checkbox"
                  checked={d.admin}
                  disabled={d.self}
                  title={d.self ? t('devices.admin.self') : t('devices.admin.title')}
                  onchange={(e) => setAdmin(d, e.currentTarget.checked)}
                />
              {/if}
            </td>
            <td>
              {#if !d.self && !d.revoked}<button class="danger" onclick={() => revoke(d)}>{t('devices.revoke')}</button>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</section>

{#if pairing}
  <Dialog labelledby="pair-title" onclose={closePairing}>
    <h2 id="pair-title">{t('devices.pair')}</h2>
    <p class="muted">{t('devices.pair.help')}</p>
    <label class="check">
      <input type="checkbox" bind:checked={asAdmin} onchange={newCode} /> {t('devices.pair.admin')}
    </label>
    {#if codeError}
      <p class="error">{codeError}</p>
    {:else if code}
      <div class="qr">{@html code.svg}</div>
      <p class="code"><b>{code.code}</b> <span class="muted">until {until(code.expires)}</span></p>
      <p class="muted link">{@html t('devices.pair.or', { cmd: `<code>life login '${esc(code.link)}'</code>` })}</p>
    {:else}
      <p class="muted">{t('devices.pair.making')}</p>
    {/if}
    <div class="row"><button onclick={closePairing}>{t('devices.done')}</button></div>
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
  section > p,
  section > div {
    margin: 0.75rem 0;
  }
  button :global(svg) {
    vertical-align: -3px;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin-top: 1rem;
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
  tr.revoked td {
    color: var(--fg-muted);
  }
  .id {
    font-size: 0.8em;
    overflow-wrap: anywhere;
  }
  .check {
    display: flex;
    gap: 0.4rem;
    align-items: center;
    margin: 0.5rem 0;
  }
  .qr {
    width: min(16rem, 70vw);
    margin: 0.5rem auto;
  }
  .qr :global(svg) {
    width: 100%;
    height: auto;
    display: block;
  }
  .code {
    text-align: center;
    font-size: 1.2em;
    letter-spacing: 0.05em;
  }
  .link {
    font-size: 0.85em;
    overflow-wrap: anywhere;
  }
  .row {
    display: flex;
    justify-content: flex-end;
  }

  /* The phone: the table as stacked rows. */
  :global(html.mobile) thead {
    display: none;
  }
  :global(html.mobile) tr {
    display: grid;
    grid-template-columns: 1fr auto;
    border-bottom: 1px solid var(--border);
    padding: 0.4rem 0;
  }
  :global(html.mobile) td {
    border: none;
    padding: 0.1rem 0.25rem;
  }
</style>
