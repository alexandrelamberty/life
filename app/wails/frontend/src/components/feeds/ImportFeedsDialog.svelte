<script lang="ts">
  // Import feeds from an OPML file (decisions 0116, 0117), as other feed
  // readers export them: the file is tried first (a dry run) and its counts
  // shown; Import adds the new feeds to the notebook feeds, their folders as
  // categories. Desktop only.
  import { t } from '../../lib/i18n.svelte'
  import Dialog from '../Dialog.svelte'
  import { FeedService, UI, message, type FeedReport } from '../../lib/api'
  import { app } from '../../lib/state.svelte'

  let { onclose }: { onclose: () => void } = $props()

  let file = $state('')
  let report: FeedReport | null = $state(null)
  let busy = $state(false)
  let error = $state('')

  async function choose() {
    error = ''
    try {
      const f = await UI.ChooseFile(t('feeds.import.choose'))
      if (!f) return
      file = f
      report = null
      busy = true
      report = await FeedService.ImportOPML(f, true)
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  async function run() {
    if (!file || busy) return
    busy = true
    error = ''
    try {
      const r = await FeedService.ImportOPML(file, false)
      app.changed()
      app.notify(t('feeds.import.done', { n: r?.added ?? 0 }))
      onclose()
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }
</script>

<Dialog labelledby="import-feeds-title" onclose={onclose} width="30rem">
  <h2 id="import-feeds-title">{t('feeds.import')}</h2>
  <p class="muted">{t('feeds.import.intro')}</p>
  <div class="row">
    <span class="name" title={file}>{file || t('feeds.import.no_file')}</span>
    <button onclick={choose} disabled={busy}>{file ? t('feeds.import.other_file') : t('feeds.import.choose_file')}</button>
  </div>
  {#if report}
    <p class="report">
      {t('feeds.import.preview', { added: report.added, existing: report.existing, duplicates: report.duplicates })}
      {#if report.failed}<br /><span class="muted">{t('feeds.import.failed', { n: report.failed })}</span>{/if}
    </p>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row actions">
    <button onclick={onclose}>{t('common.cancel')}</button>
    <button class="primary" disabled={!report || !report.added || busy} onclick={run}>{t('feeds.import.run', { n: report?.added ?? 0 })}</button>
  </div>
</Dialog>

<style>
  .row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.75rem;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
  }
  .muted {
    color: var(--fg-muted);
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
