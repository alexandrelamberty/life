<script lang="ts">
  // Settings → Import: a folder of Markdown files into a notebook, as items
  // of the type chosen (decisions 0041, 0084). Preview reads the folder and
  // writes nothing; Import writes, with a progress bar. Files imported before
  // are left alone, so importing the same folder again adds only the new ones.
  import { t, tx, typeName, typesName } from '../lib/i18n.svelte'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import { ImportService, ItemService, UI, events, message, on, type Collection, type ImportReport, type ItemType } from '../lib/api'
  import { attention, countText, merged, summary } from '../lib/importreport'
  import { humanSize } from '../lib/attach'
  import SuggestInput from './SuggestInput.svelte'
  import { href } from '../lib/route'
  import { app } from '../lib/state.svelte'

  let dir = $state('')
  let notebook = $state('notes')
  // i18n: import.type.*
  // i18n: import.status.*
  const types = ['note', 'memo', 'project', 'idea', 'article']
  let type = $state('note')
  // Memos and ideas have no category: their folders become one tag (decision 0084).
  let foldersAsTag = $derived(type === 'memo' || type === 'idea')
  let notebooks: Collection[] = $state([])
  let report = $state<ImportReport | null>(null)
  let busy: '' | 'preview' | 'import' = $state('')
  let progress = $state({ done: 0, total: 0 })
  let error = $state('')

  $effect(() => {
    void app.version
    ItemService.Notebooks().then((n) => (notebooks = n ?? []))
  })

  $effect(() => on(events.importProgress, (p: { done: number; total: number }) => (progress = p)))

  async function choose() {
    try {
      const d = await UI.ChooseFolder(t('import.choose_folder'))
      if (d) {
        dir = d
        report = null
      }
    } catch (e) {
      error = message(e)
    }
  }

  async function run(write: boolean) {
    if (!dir.trim() || !notebook.trim()) return
    busy = write ? 'import' : 'preview'
    error = ''
    progress = { done: 0, total: 0 }
    try {
      report = write
        ? await ImportService.Import(dir, notebook.trim(), type as ItemType)
        : await ImportService.Preview(dir, notebook.trim(), type as ItemType)
      if (write && report) {
        app.notify(summary(report), report.failed > 0)
        app.changed()
      }
    } catch (e) {
      error = message(e)
      report = null
    } finally {
      busy = ''
    }
  }

  let problems = $derived(report ? attention(report) : [])
  let merges = $derived(report ? merged(report) : [])
  let lenient = $derived((report?.notes ?? []).filter((n) => n.lenient))
  const summaryCount = (r: ImportReport) => countText(r.type || 'note', r.added)
</script>

<div class="import">
  <p class="muted">
    {@html t('import.help', { cmd: '<code>life import --markdown --type</code>' })}
  </p>

  <form
    class="form"
    onsubmit={(e) => {
      e.preventDefault()
      run(false)
    }}
  >
    <label>
      {t('import.folder')}
      <div class="row">
        <input bind:value={dir} placeholder="~/notes" oninput={() => (report = null)} required />
        <button type="button" onclick={choose}><FolderOpen size={14} /> {t('import.choose')}</button>
      </div>
    </label>
    <label>
      {t('import.as')}
      <select bind:value={type} onchange={() => (report = null)}>
        {#each types as ty (ty)}<option value={ty}>{tx(`import.type.${ty}`)}</option>{/each}
      </select>
      <span class="muted small">
        {foldersAsTag ? t('import.folders_tag') : t('import.folders_category')}
      </span>
    </label>
    <label>
      {t('import.notebook')}
      <SuggestInput
        value={notebook}
        options={notebooks.map((n) => n.slug)}
        label={t('import.notebook')}
        required
        onchange={(v) => {
          notebook = v
          report = null
        }}
      />
      <span class="muted small">{t('import.created_missing')}</span>
    </label>
    <div class="row">
      <button type="submit" disabled={!!busy || !dir.trim()}>{busy === 'preview' ? t('import.reading') : t('import.preview')}</button>
      <button
        type="button"
        class="primary"
        disabled={!!busy || !report?.dry_run || report.added === 0}
        title={report?.dry_run ? '' : t('import.preview_first')}
        onclick={() => run(true)}
      >
        {busy === 'import' ? t('import.importing') : report?.dry_run ? t('import.import_what', { what: summaryCount(report) }) : t('import.import')}
      </button>
    </div>
  </form>

  {#if busy === 'import' && progress.total}
    <progress max={progress.total} value={progress.done}></progress>
    <p class="muted small">{t('import.progress', { done: progress.done, total: progress.total })}</p>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}

  {#if report && !busy}
    <section>
      <h3>{report.dry_run ? t('import.preview') : t('import.imported')}</h3>
      <p>
        {summary(report)}.
        {#if !report.dry_run && report.added}
          <a href={href('items', report.type || 'note') + '?notebook=' + encodeURIComponent(report.notebook)}>
            {t('import.open', { type: typesName(report.type || 'note').toLowerCase() })}
          </a>
        {/if}
      </p>
      <dl>
        <dt>{t('import.folder')}</dt><dd><code>{report.dir}</code></dd>
        <dt>{t('import.type')}</dt><dd>{typeName(report.type || 'note')}</dd>
        <dt>{t('import.notebook')}</dt><dd>{report.notebook}</dd>
        <dt>{t('import.attachments')}</dt><dd>{t('import.files', { n: report.attachments, size: humanSize(report.attachment_bytes) })}</dd>
        <dt>{t('import.links')}</dt><dd>{t('import.links.text', { n: report.links })}</dd>
        <dt>{t('import.frontmatter')}</dt><dd>{t('import.lenient', { n: report.lenient })}</dd>
      </dl>
    </section>

    {#if report.categories?.length}
      <section>
        <h3>{t('import.categories')} <span class="muted">({report.categories.length})</span></h3>
        <ul class="cats">
          {#each report.categories as c (c.category)}
            <li><span class="cat">{c.category}</span> <span class="muted">{c.count}</span></li>
          {/each}
        </ul>
        {#if merges.length}
          <p class="muted small">
            {t('import.merged')}
            {#each merges as [from, to], i (from)}{i ? ', ' : ''}{from} → {to}{/each}
          </p>
        {/if}
      </section>
    {/if}

    {#if problems.length}
      <section>
        <h3>{t('import.look_at')} <span class="muted">({problems.length})</span></h3>
        <ul class="notes">
          {#each problems as n (n.path)}
            <li>
              <code>{n.path}</code>
              {#if n.status === 'failed'}<strong class="error">{t('import.failed')}</strong>{/if}
              <span class="muted">{(n.problems ?? []).join('; ')}</span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if report.skipped?.length}
      <details>
        <summary>{t('import.skipped', { n: report.skipped.length })}</summary>
        <p class="muted small">{t('import.skipped.help')}</p>
        <ul class="notes">
          {#each report.skipped as f (f)}<li><code>{f}</code></li>{/each}
        </ul>
      </details>
    {/if}

    {#if lenient.length}
      <details>
        <summary>{t('import.lenient_title', { n: lenient.length })}</summary>
        <ul class="notes">
          {#each lenient as n (n.path)}<li><code>{n.path}</code></li>{/each}
        </ul>
      </details>
    {/if}

    <details>
      <summary>{t('import.all', { n: report.notes?.length ?? 0 })}</summary>
      <table>
        <thead><tr><th></th><th>{t('import.col.title')}</th><th>{t('import.col.category')}</th><th>{t('import.col.path')}</th></tr></thead>
        <tbody>
          {#each report.notes ?? [] as n (n.path)}
            <tr>
              <td class="muted">{tx(`import.status.${n.status}`, undefined, n.status)}</td>
              <td>{n.title}</td>
              <td class="cat">{n.category}</td>
              <td class="muted"><code>{n.path}</code></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </details>
  {/if}
</div>

<style>
  .import {
    display: grid;
    gap: 0.75rem;
    max-width: 56rem;
  }
  .row {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .row input {
    flex: 1;
    color: var(--fg);
    font-size: 1rem;
  }
  .row button {
    display: inline-flex;
    align-items: center;
    gap: 0.4em;
    white-space: nowrap;
    font-size: 1rem;
  }
  progress {
    width: 100%;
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
    margin: 0;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .cats {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem 1.25rem;
    padding: 0;
    margin: 0 0 0.5rem;
    list-style: none;
  }
  .cat {
    color: var(--accent);
  }
  .notes {
    margin: 0;
    padding-left: 1.2rem;
  }
  .notes li {
    margin-bottom: 0.2rem;
  }
  details summary {
    cursor: pointer;
    color: var(--fg-muted);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin-top: 0.5rem;
    font-size: 0.92em;
  }
  th {
    text-align: left;
    color: var(--fg-muted);
    font-weight: normal;
  }
  td,
  th {
    padding: 0.2rem 0.5rem 0.2rem 0;
    border-bottom: 1px solid var(--border);
    vertical-align: top;
  }
  :global(html.mobile) dl {
    grid-template-columns: 1fr;
    gap: 0;
  }
</style>
