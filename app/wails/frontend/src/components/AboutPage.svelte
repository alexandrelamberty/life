<script lang="ts">
  // Settings → About: the build, this device and what its database holds.
  import Copy from '@lucide/svelte/icons/copy'
  import { SettingsService, SpellService, message, type About } from '../lib/api'
  import { aboutText, builtOn, versionLine } from '../lib/about'
  import { humanSize } from '../lib/attach'
  import { app } from '../lib/state.svelte'

  let a: About | null = $state(null)
  let error = $state('')
  let license = $state('')

  $effect(() => {
    void app.version
    SettingsService.About()
      .then((x) => {
        a = x
        error = ''
      })
      .catch((e) => (error = message(e)))
  })

  async function copy() {
    if (!a) return
    try {
      await navigator.clipboard.writeText(aboutText(a))
      app.notify('Details copied')
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  const n = (x: number, one: string, many: string) => `${x.toLocaleString()} ${x === 1 ? one : many}`
</script>

{#if error}
  <p class="error">{error}</p>
{:else if !a}
  <p class="muted">Loading…</p>
{:else}
  <div class="about">
    <header>
      <div>
        <p class="name">Life Suite</p>
        <p class="muted">{versionLine(a)}</p>
      </div>
      <button class="copy" onclick={copy} title="Copy the version and counts, without paths or names, for a bug report">
        <Copy size={14} /> Copy details
      </button>
    </header>
    <p class="muted">Notes, calendar, tasks, journal and contacts on your own server; offline first, synced with <code>lifed</code>.</p>

    <section>
      <h3>Build</h3>
      <dl>
        <dt>Version</dt><dd>{a.version}</dd>
        {#if a.revision}<dt>Commit</dt><dd><code>{a.revision}</code>{#if a.modified}{' '}<span class="muted">with uncommitted changes</span>{/if}</dd>{/if}
        {#if a.built}<dt>Commit date</dt><dd>{builtOn(a)}</dd>{/if}
        <dt>Platform</dt><dd>{a.platform} · {a.os}/{a.arch}</dd>
        <dt>Go</dt><dd>{a.go}</dd>
        {#if a.wails}<dt>Wails</dt><dd>{a.wails}</dd>{/if}
      </dl>
    </section>

    <section>
      <h3>This device</h3>
      <dl>
        <dt>Name</dt><dd>{a.device_name || '—'}</dd>
        {#if a.device_id}<dt>Device ID</dt><dd><code>{a.device_id}</code></dd>{/if}
        <dt>Server</dt><dd>{a.server || 'not paired'}</dd>
        <dt>Waiting to send</dt><dd>{n(a.pending, 'change', 'changes')}</dd>
      </dl>
    </section>

    <section>
      <h3>Data</h3>
      <dl>
        <dt>Items</dt><dd>{a.items.toLocaleString()}</dd>
        <dt>Calendar</dt><dd>{n(a.events, 'event', 'events')}, {n(a.tasks, 'task', 'tasks')}, {n(a.journal, 'journal entry', 'journal entries')}</dd>
        <dt>Contacts</dt><dd>{a.contacts.toLocaleString()}</dd>
        <dt>Collections</dt><dd>{a.collections.toLocaleString()}</dd>
        <dt>Attachments</dt><dd>{n(a.attachments, 'file', 'files')}, {humanSize(a.attachment_bytes)}</dd>
        <dt>Database</dt><dd><code>{a.database}</code> <span class="muted">· {humanSize(a.db_bytes)} · schema {a.schema}</span></dd>
        <dt>Attachment files</dt><dd><code>{a.blobs}</code></dd>
        <dt>Config file</dt><dd><code>{a.config_file}</code></dd>
      </dl>
    </section>

    <section>
      <h3>Included</h3>
      <dl>
        <dt>Spell checking</dt>
        <dd>Hunspell, compiled to WebAssembly (<code>hunspell-wasm</code>), under the Mozilla Public License 1.1</dd>
        <dt>English dictionary</dt>
        <dd>
          SCOWL en_US (wordlist.sourceforge.net), under MIT- and BSD-style licences
          <details ontoggle={(e) => e.currentTarget.open && !license && SpellService.License().then((t) => (license = t))}>
            <summary>Licence text</summary>
            <pre class="license">{license || 'Loading…'}</pre>
          </details>
        </dd>
      </dl>
    </section>
  </div>
{/if}

<style>
  .license {
    max-height: 20rem;
    overflow: auto;
    white-space: pre-wrap;
    font-size: 0.8em;
  }
  .about {
    display: grid;
    gap: 0.5rem;
    max-width: 48rem;
  }
  header {
    display: flex;
    align-items: center;
    gap: 1rem;
  }
  header p {
    margin: 0;
  }
  .name {
    font-size: 1.3em;
    font-weight: 600;
  }
  .copy {
    margin-left: auto;
    display: inline-flex;
    align-items: center;
    gap: 0.4em;
  }
  section {
    border-top: 1px solid var(--border);
    padding-top: 0.75rem;
  }
  h3 {
    margin: 0 0 0.6rem;
    font-size: 1.05em;
  }
  dl {
    display: grid;
    grid-template-columns: 10rem 1fr;
    gap: 0.3rem 1rem;
    margin: 0 0 0.75rem;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  :global(html.mobile) dl {
    grid-template-columns: 1fr;
    gap: 0;
  }
  :global(html.mobile) dd {
    margin-bottom: 0.5rem;
  }
  :global(html.mobile) header {
    flex-wrap: wrap;
  }
</style>
