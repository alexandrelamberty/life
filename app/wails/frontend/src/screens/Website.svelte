<script lang="ts">
  // The Website area (decision 0128): the website types with how many are
  // drafts, scheduled and published, what is scheduled next and the
  // latest drafts, on every device; on the desktop also the site itself,
  // built and previewed here (SitePanel). The types' own lists are the
  // item lists, filtered by status.
  import { t, typeName, typesName } from '../lib/i18n.svelte'
  import Plus from '@lucide/svelte/icons/plus'
  import SitePanel from '../components/SitePanel.svelte'
  import TypeIcon from '../components/ui/TypeIcon.svelte'
  import { ItemService, message, type WebOverview } from '../lib/api'
  import { dayShort } from '../lib/dates'
  import { statusName, webStatuses } from '../lib/fields'
  import { href, itemHref } from '../lib/route'
  import { app, openDraft } from '../lib/state.svelte'

  let ov = $state<WebOverview | null>(null)
  let error = $state('')

  $effect(() => {
    void app.version
    ItemService.WebOverview()
      .then((o) => ((ov = o), (error = '')))
      .catch((e) => (error = message(e)))
  })

  const listOf = (type: string, status = '') => href('items', type) + (status ? `?status=${status}` : '')
  const count = (c: { draft: number; scheduled: number; published: number }, s: string) =>
    s === 'draft' ? c.draft : s === 'scheduled' ? c.scheduled : c.published
</script>

<div class="screen website-screen">
  <div class="toolbar">
    <h1>{t('website.title')}</h1>
    <span class="spacer"></span>
  </div>
  <p class="muted lead">{t('website.lead')}</p>
  {#if error}<p class="error">{error}</p>{/if}

  <div class="columns" class:single={!app.settings?.platform?.website}>
    <div class="stack">
      {#each ov?.types ?? [] as c (c.type)}
        <section class="card type">
          <header>
            <TypeIcon type={c.type} boxed size={16} />
            <h2><a href={listOf(c.type)}>{typesName(c.type)}</a></h2>
            <span class="spacer"></span>
            <button class="small" onclick={() => openDraft(ItemService.New(c.type, ''))}><Plus size={14} /> {t('nav.new', { type: typeName(c.type) })}</button>
          </header>
          <div class="counts">
            {#each webStatuses as s (s)}
              <a class="count" href={listOf(c.type, s)}>
                <span class="n">{count(c, s)}</span>
                <span class="label">{statusName(s)}</span>
              </a>
            {/each}
          </div>
        </section>
      {/each}

      <section class="card">
        <header><h2>{t('website.scheduled')}</h2><span class="n">{ov?.scheduled?.length ?? 0}</span></header>
        <ul class="list">
          {#each ov?.scheduled ?? [] as it (it.id)}
            <li>
              <a href={itemHref(it.type, it.id)}>
                <span class="day">{dayShort(it.date ?? '')}</span>
                <span class="title">{it.title || t('items.untitled')}</span>
                <span class="muted small">{typeName(it.type).toLowerCase()}</span>
              </a>
            </li>
          {:else}
            <li class="muted hint">{t('website.scheduled.none')}</li>
          {/each}
        </ul>
      </section>

      <section class="card">
        <header><h2>{t('website.drafts')}</h2></header>
        <ul class="list">
          {#each ov?.drafts ?? [] as it (it.id)}
            <li>
              <a href={itemHref(it.type, it.id)}>
                <span class="title">{it.title || t('items.untitled')}</span>
                {#if it.date}<span class="muted small">{t('website.planned', { day: dayShort(it.date) })}</span>{/if}
              </a>
            </li>
          {:else}
            <li class="muted hint">{t('website.drafts.none')}</li>
          {/each}
        </ul>
      </section>
    </div>

    {#if app.settings?.platform?.website}
      <div class="stack"><SitePanel /></div>
    {:else}
      <p class="muted small">{t('website.build_on_desktop')}</p>
    {/if}
  </div>
</div>

<style>
  .website-screen {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .toolbar h1 {
    margin: 0;
  }
  .lead {
    margin: 0;
    max-width: 60rem;
  }
  .columns {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr);
    gap: 1rem;
    align-items: start;
  }
  .columns.single {
    grid-template-columns: minmax(0, 40rem);
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    min-width: 0;
  }
  .card {
    padding: 0.8rem 1rem;
  }
  .card header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.5rem;
  }
  .card h2 {
    margin: 0;
    font-size: var(--text-lg, 1.05rem);
  }
  .card h2 a {
    color: inherit;
  }
  .card header .n {
    color: var(--fg-muted);
  }
  .counts {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.5rem;
  }
  .count {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    padding: 0.55rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--radius, 6px);
    color: inherit;
    text-decoration: none;
  }
  .count:hover {
    background: var(--bg-hover);
  }
  .count .n {
    font-size: 1.5rem;
    font-weight: 600;
    line-height: 1.1;
  }
  .count .label {
    color: var(--fg-muted);
    font-size: var(--text-sm, 0.85rem);
  }
  .list a {
    display: flex;
    gap: 0.6rem;
    align-items: baseline;
  }
  .list .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .day {
    min-width: 4.5rem;
    color: var(--accent);
    font-variant-numeric: tabular-nums;
  }
  .hint {
    padding: 0.5rem 0.6rem;
  }
  :global(html.mobile) .columns {
    grid-template-columns: minmax(0, 1fr);
  }
</style>
