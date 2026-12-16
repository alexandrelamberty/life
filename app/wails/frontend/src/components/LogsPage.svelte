<script lang="ts">
  // Settings → Logs (decision 0067): the app's log, app.log in the state
  // directory, newest first: what the tray and windows report, sync runs
  // that changed something or failed, errors. A level filter, Copy (the
  // lines shown, as text, for a bug report) and, on the desktop, the file
  // in the system's text program. It reads again after each sync.
  import { esc, locale, t } from '../lib/i18n.svelte'
  import Copy from '@lucide/svelte/icons/copy'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import IconButton from './IconButton.svelte'
  import { LogService, message, type LogEntry } from '../lib/api'
  import { app } from '../lib/state.svelte'
  import { logText, shown } from '../lib/logs'

  let level = $state('info')
  let entries: LogEntry[] = $state([])
  let file = $state('')
  let error = $state('')
  let loading = $state(false)

  async function load() {
    loading = true
    try {
      entries = (await LogService.Entries(level, shown)) ?? []
      error = ''
    } catch (e) {
      error = message(e)
    } finally {
      loading = false
    }
  }

  $effect(() => {
    void level
    void app.status?.last?.at // a sync ran
    load()
  })
  $effect(() => {
    LogService.File().then((f) => (file = f))
  })

  async function copy() {
    try {
      await navigator.clipboard.writeText(logText(entries))
      app.notify(t('logs.copied', { n: entries.length }))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function open() {
    try {
      await LogService.Open()
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  const when = (t: string) => new Date(t).toLocaleString(locale(), { dateStyle: 'short', timeStyle: 'medium' })
</script>

<div class="toolbar">
  <h2>{t('logs.title')}</h2>
  <span class="spacer"></span>
  <select bind:value={level} aria-label={t('logs.level')}>
    <option value="info">{t('logs.everything')}</option>
    <option value="warn">{t('logs.warnings')}</option>
    <option value="error">{t('logs.errors')}</option>
  </select>
  <IconButton icon={RefreshCw} label={t('logs.read_again')} onclick={load} busy={loading} />
  <IconButton icon={Copy} label={t('logs.copy')} onclick={copy} disabled={!entries.length} />
  {#if app.settings?.platform?.open_files}
    <IconButton icon={ExternalLink} label={t('logs.open')} onclick={open} />
  {/if}
</div>
<p class="muted small">
  {@html t('logs.help', { file: `<code>${esc(file || 'app.log')}</code>`, n: shown })}
</p>
{#if error}<p class="error">{error}</p>{/if}
<ul class="log">
  {#each entries as e, i (i)}
    <li class="lvl-{e.level.toLowerCase().replace(/[^a-z].*$/, '')}">
      <span class="time">{when(e.time)}</span>
      <span class="level">{e.level}</span>
      <span class="msg">{e.message}{#if e.attrs}<span class="attrs">{e.attrs}</span>{/if}</span>
    </li>
  {:else}
    <li class="empty muted">{level === 'info' ? t('logs.empty') : t('logs.empty_level')}</li>
  {/each}
</ul>

<style>
  .toolbar h2 {
    margin: 0;
  }
  .toolbar select {
    width: auto;
  }
  .small {
    font-size: 0.85em;
  }
  .small :global(code) {
    overflow-wrap: anywhere;
  }
  .log {
    list-style: none;
    margin: 0.5rem 0 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font-family: var(--mono, ui-monospace, monospace);
    font-size: 0.8em;
  }
  .log li {
    display: grid;
    grid-template-columns: 11.5rem 3.5rem 1fr;
    gap: 0.5rem;
    padding: 0.3rem 0.6rem;
    align-items: baseline;
  }
  .log li + li {
    border-top: 1px solid var(--border);
  }
  .time {
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .level {
    font-weight: 600;
  }
  .msg {
    min-width: 0;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  .attrs {
    margin-left: 0.75em;
    color: var(--fg-muted);
  }
  .lvl-warn .level {
    color: var(--warning, #b7791f);
  }
  .lvl-error .level {
    color: var(--danger);
  }
  .lvl-debug .level {
    color: var(--fg-muted);
  }
  .empty {
    display: block !important;
  }
  /* The phone: the time and level above the message. */
  :global(html.mobile) .log li {
    grid-template-columns: auto auto;
    justify-content: start;
  }
  :global(html.mobile) .msg {
    grid-column: 1 / -1;
  }
</style>
