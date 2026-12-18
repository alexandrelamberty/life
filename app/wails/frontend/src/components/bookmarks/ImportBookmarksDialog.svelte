<script lang="ts">
  // Import bookmarks (decisions 0113, 0114): from a browser profile on this
  // computer, the system's default browser first, or from a file (an HTML
  // bookmark file, Chromium's Bookmarks, Firefox's places.sqlite). Each
  // choice is tried first (a dry run) and its counts shown; Import adds the
  // new ones. Desktop only.
  import { t } from '../../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from '../Dialog.svelte'
  import { BookmarkService, UI, message, type BookmarkReport, type BrowserProfile } from '../../lib/api'
  import { app } from '../../lib/state.svelte'

  let { onclose }: { onclose: () => void } = $props()

  let profiles: BrowserProfile[] = $state([])
  let file = $state('')
  let report: BookmarkReport | null = $state(null)
  let busy = $state(false)
  let error = $state('')
  let loaded = $state(false)

  onMount(async () => {
    try {
      profiles = (await BookmarkService.Browsers()) ?? []
      if (profiles.length) await pick(profiles[0].file)
    } catch (e) {
      error = message(e)
    } finally {
      loaded = true
    }
  })

  const chosen = $derived(profiles.find((p) => p.file === file))

  function profileLabel(p: BrowserProfile): string {
    return profiles.filter((x) => x.browser === p.browser).length > 1 || p.name !== 'Default' ? `${p.browser_name} — ${p.name}` : p.browser_name
  }

  async function pick(f: string) {
    file = f
    report = null
    error = ''
    if (!f) return
    busy = true
    try {
      report = await BookmarkService.Import({ file: f, notebook: '' }, true)
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  async function chooseFile() {
    try {
      const f = await UI.ChooseFile(t('bookmarks.import.choose'))
      if (f) await pick(f)
    } catch (e) {
      error = message(e)
    }
  }

  async function run() {
    if (!file || busy) return
    busy = true
    error = ''
    try {
      const r = await BookmarkService.Import({ file, notebook: '' }, false)
      app.changed()
      app.notify(t('bookmarks.import.done', { n: r?.added ?? 0 }))
      onclose()
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }
</script>

<Dialog labelledby="import-bookmarks-title" onclose={onclose} width="32rem">
  <h2 id="import-bookmarks-title">{t('bookmarks.import.title')}</h2>
  {#if loaded && !profiles.length}<p class="muted">{t('bookmarks.import.no_browsers')}</p>{/if}
  <ul class="sources" role="radiogroup" aria-label={t('bookmarks.import.from')}>
    {#each profiles as p (p.file)}
      <li>
        <label>
          <input type="radio" name="bookmark-source" checked={file === p.file} onchange={() => pick(p.file)} />
          <span class="name">{profileLabel(p)}</span>
          {#if p.system_default}<span class="chip">{t('bookmarks.import.default')}</span>{/if}
          {#if p.install !== 'system'}<span class="muted small">{p.install}</span>{/if}
        </label>
      </li>
    {/each}
    <li>
      <label>
        <input type="radio" name="bookmark-source" checked={!!file && !chosen} onchange={chooseFile} />
        <span class="name">{file && !chosen ? file : t('bookmarks.import.file')}</span>
      </label>
      {#if file && !chosen}<button class="small" onclick={chooseFile}>{t('bookmarks.import.other_file')}</button>{/if}
    </li>
  </ul>
  {#if busy && !report}<p class="muted">{t('bookmarks.import.reading')}</p>{/if}
  {#if report}
    <p class="report">
      {t('bookmarks.import.preview', { added: report.added, existing: report.existing, duplicates: report.duplicates })}
      {#if report.failed}<br /><span class="muted">{t('bookmarks.import.failed', { n: report.failed })}</span>{/if}
      <br /><span class="muted small">{t('bookmarks.import.notebook', { notebook: report.notebook })}</span>
    </p>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row actions">
    <button onclick={onclose}>{t('common.cancel')}</button>
    <button class="primary" disabled={!report || !report.added || busy} onclick={run}>{t('bookmarks.import.run', { n: report?.added ?? 0 })}</button>
  </div>
</Dialog>

<style>
  .sources {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    margin: 0.75rem 0 0;
    padding: 0;
    list-style: none;
  }
  .sources li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  label {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .chip {
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
  .muted {
    color: var(--fg-muted);
  }
  .small {
    font-size: var(--text-sm);
  }
  .report {
    margin: 0.9rem 0 0;
  }
  .error {
    color: var(--danger);
  }
  .actions {
    justify-content: flex-end;
    margin-top: 1rem;
  }
</style>
