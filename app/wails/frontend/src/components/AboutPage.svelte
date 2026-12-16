<script lang="ts">
  // Settings → About: the build, this device and what its database holds.
  import { locale, t } from '../lib/i18n.svelte'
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
      app.notify(t('about.copied'))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  const num = (x: number) => x.toLocaleString(locale())
</script>

{#if error}
  <p class="error">{error}</p>
{:else if !a}
  <p class="muted">{t('common.loading')}</p>
{:else}
  <div class="about">
    <header>
      <div>
        <p class="name">Life Suite</p>
        <p class="muted">{versionLine(a)}</p>
      </div>
      <button class="copy" onclick={copy} title={t('about.copy.title')}>
        <Copy size={14} /> {t('about.copy')}
      </button>
    </header>
    <p class="muted">{@html t('about.tagline', { lifed: '<code>lifed</code>' })}</p>

    <section>
      <h3>{t('about.build')}</h3>
      <dl>
        <dt>{t('about.version')}</dt><dd>{a.version}</dd>
        {#if a.revision}<dt>{t('about.commit')}</dt><dd><code>{a.revision}</code>{#if a.modified}{' '}<span class="muted">{t('about.uncommitted')}</span>{/if}</dd>{/if}
        {#if a.built}<dt>{t('about.commit_date')}</dt><dd>{builtOn(a, locale())}</dd>{/if}
        <dt>{t('about.platform')}</dt><dd>{a.platform} · {a.os}/{a.arch}</dd>
        <dt>Go</dt><dd>{a.go}</dd>
        {#if a.wails}<dt>Wails</dt><dd>{a.wails}</dd>{/if}
      </dl>
    </section>

    <section>
      <h3>{t('about.device')}</h3>
      <dl>
        <dt>{t('about.name')}</dt><dd>{a.device_name || '—'}</dd>
        {#if a.device_id}<dt>{t('about.device_id')}</dt><dd><code>{a.device_id}</code></dd>{/if}
        <dt>{t('about.server')}</dt><dd>{a.server || t('about.not_paired')}</dd>
        <dt>{t('about.waiting')}</dt><dd>{t('about.changes', { n: a.pending })}</dd>
      </dl>
    </section>

    <section>
      <h3>{t('about.data')}</h3>
      <dl>
        <dt>{t('about.items')}</dt><dd>{num(a.items)}</dd>
        <dt>{t('about.calendar')}</dt><dd>{t('about.events', { n: a.events })}, {t('about.tasks', { n: a.tasks })}, {t('about.journal', { n: a.journal })}</dd>
        <dt>{t('about.contacts')}</dt><dd>{num(a.contacts)}</dd>
        <dt>{t('about.collections')}</dt><dd>{num(a.collections)}</dd>
        <dt>{t('about.attachments')}</dt><dd>{t('about.files', { n: a.attachments })}, {humanSize(a.attachment_bytes)}</dd>
        <dt>{t('about.database')}</dt><dd><code>{a.database}</code> <span class="muted">· {humanSize(a.db_bytes)} · {t('about.schema', { n: String(a.schema) })}</span></dd>
        <dt>{t('about.blobs')}</dt><dd><code>{a.blobs}</code></dd>
        <dt>{t('about.config')}</dt><dd><code>{a.config_file}</code></dd>
      </dl>
    </section>

    <section>
      <h3>{t('about.included')}</h3>
      <dl>
        <dt>{t('about.spell')}</dt>
        <dd>{@html t('about.spell.text', { pkg: '<code>hunspell-wasm</code>' })}</dd>
        <dt>{t('about.dict')}</dt>
        <dd>
          {t('about.dict.text')}
          <details ontoggle={(e) => e.currentTarget.open && !license && SpellService.License().then((text) => (license = text))}>
            <summary>{t('about.licence')}</summary>
            <pre class="license">{license || t('common.loading')}</pre>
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
