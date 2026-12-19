<script lang="ts">
  // Field conflicts (the other device's value was kept, yours is recorded),
  // conflict copies, and changes the server rejected (section 9).
  import { locale, t } from '../lib/i18n.svelte'
  import { ConflictService, ItemService, SyncService, message, type Conflict } from '../lib/api'
  import { groupRejected } from '../lib/rejected'
  import { routeFor } from '../lib/route'
  import { app, attempt, go } from '../lib/state.svelte'

  let all = $state(false)
  let list: Conflict[] = $state([])
  let error = $state('')
  let open: Record<string, boolean> = $state({})

  $effect(() => {
    void app.version
    ConflictService.List(all)
      .then((v) => ((list = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
  })

  async function show(id: string) {
    try {
      const lo = await ItemService.Locate(id)
      const to = lo && routeFor(lo.kind, lo.id)
      if (to) go(to)
      else app.notify(t('conflicts.gone'), true)
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function value(v: unknown): string {
    if (v === null || v === undefined || v === '') return '(empty)'
    return typeof v === 'string' ? v : JSON.stringify(v)
  }

  // The rejected changes by kind and error (decision 0121); a group shows
  // its first objects, the rest as a count.
  const shown = 20
  let rejected = $derived(groupRejected(app.status?.rejected))
  let retrying = $state(false)

  /** retry sends the rejected changes again, as `life sync retry` does: once the server is updated, it may accept them. */
  async function retry() {
    retrying = true
    try {
      const n = await SyncService.RetryRejected()
      app.notify(t('conflicts.retried', { n }))
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      retrying = false
    }
  }

  let fields = $derived(list.filter((c) => c.kind !== 'copy'))
  let copies = $derived(list.filter((c) => c.kind === 'copy'))
</script>

<div class="screen">
  <div class="toolbar">
    <h1>{t('conflicts.title')}</h1>
    <span class="spacer"></span>
    <label class="check"><input type="checkbox" bind:checked={all} /> {t('conflicts.show_resolved')}</label>
  </div>
  {#if error}<p class="error">{error}</p>{/if}

  {#if rejected.length}
    <section>
      <div class="row">
        <h2>{t('conflicts.rejected')}</h2>
        <span class="spacer"></span>
        <button onclick={retry} disabled={retrying}>{t('conflicts.retry')}</button>
      </div>
      <p class="muted">{t('conflicts.rejected.help')}</p>
      {#each rejected as g (g.entity + g.error)}
        <details class="group" open={rejected.length === 1 && g.ids.length <= shown}>
          <summary><strong>{t('conflicts.rejected.count', { n: g.ids.length, entity: g.entity })}</strong> <span class="error">{g.error}</span></summary>
          <ul class="list">
            {#each g.ids.slice(0, shown) as id (id)}
              <li><button class="entry" onclick={() => show(id)}>{g.entity} {id}</button></li>
            {/each}
          </ul>
          {#if g.ids.length > shown}<p class="muted">{t('conflicts.rejected.more', { n: g.ids.length - shown })}</p>{/if}
        </details>
      {/each}
    </section>
  {/if}

  <section>
    <h2>{t('conflicts.two_devices')}</h2>
    {#if fields.length === 0}
      <p class="muted">{t('conflicts.two_devices.none')}</p>
    {/if}
    {#each fields as c (c.id)}
      <article class="card">
        <div class="row">
          <button class="link" onclick={() => show(c.object_id)}><strong>{c.title || c.object_id}</strong></button>
          <span class="chip">{c.entity}</span>
          <span class="muted">{new Date(c.created).toLocaleString(locale())}</span>
          <span class="spacer"></span>
          {#if c.kind === 'field' || c.kind === 'dav'}
            <button onclick={() => attempt(ConflictService.Resolve(c.id), t('conflicts.marked'))}>{t('conflicts.resolved')}</button>
          {/if}
        </div>
        {#if c.fields?.length}
          <table>
            <thead><tr><th>{t('conflicts.field')}</th><th>{t('conflicts.kept')}</th><th>{t('conflicts.yours')}</th></tr></thead>
            <tbody>
              {#each c.fields as f (f.field)}
                <tr><td>{f.field}</td><td>{value(f.remote)}</td><td>{value(f.local)}</td></tr>
              {/each}
            </tbody>
          </table>
        {/if}
        {#if c.properties?.length}
          <p>{t('conflicts.both', { fields: c.properties.join(', ') })}</p>
        {/if}
        {#if c.local}
          <button class="link" onclick={() => (open[c.id] = !open[c.id])}>{open[c.id] ? t('conflicts.hide_yours') : t('conflicts.show_yours')}</button>
          {#if open[c.id]}<pre>{c.local}</pre>{/if}
        {/if}
      </article>
    {/each}
  </section>

  <section>
    <h2>{t('conflicts.copies')}</h2>
    {#if copies.length === 0}
      <p class="muted">{t('conflicts.copies.none')}</p>
    {:else}
      <p class="muted">{t('conflicts.copies.help')}</p>
      <ul class="list">
        {#each copies as c (c.id)}
          <li><button class="entry" onclick={() => show(c.object_id)}>{c.title} <span class="muted">· {new Date(c.created).toLocaleString(locale())}</span></button></li>
        {/each}
      </ul>
    {/if}
  </section>
</div>

<style>
  section {
    margin-bottom: 2rem;
    max-width: 56rem;
  }

  /* Wide screens (1920×1080): the content takes the full width. */
  @media (min-width: 1600px) {
    section {
      max-width: none;
    }
  }
  .card {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 0.75rem;
    margin-bottom: 0.75rem;
    background: var(--panel);
  }
  table {
    border-collapse: collapse;
    margin-top: 0.5rem;
    width: 100%;
  }
  th,
  td {
    text-align: left;
    border-bottom: 1px solid var(--border);
    padding: 0.25rem 0.5rem;
    vertical-align: top;
    overflow-wrap: anywhere;
  }
  th {
    color: var(--fg-muted);
    font-weight: normal;
  }
  pre {
    background: var(--code-bg);
    padding: 0.5rem;
    overflow: auto;
    font-size: 0.85em;
  }
  .group {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 0.5rem 0.75rem;
    margin-bottom: 0.5rem;
    background: var(--panel);
  }
  .group summary {
    cursor: pointer;
    overflow-wrap: anywhere;
  }
  label.check {
    display: flex;
    flex-direction: row;
    gap: 0.4em;
    align-items: center;
    color: var(--fg);
  }
</style>
