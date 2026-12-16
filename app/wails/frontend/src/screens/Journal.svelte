<script lang="ts">
  import { locale, t, upperFirst } from '../lib/i18n.svelte'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Splitter from '../components/Splitter.svelte'
  import { showList } from '../lib/columns'
  import { JournalService, message, type Journal, type JournalSummary } from '../lib/api'
  import { addDays, dayLabel, isoDate, parseDate } from '../lib/dates'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, openDraft, withCollection } from '../lib/state.svelte'

  let { date = '' }: { date?: string } = $props()

  let day = $derived(/^\d{4}-\d{2}-\d{2}$/.test(date) ? date : isoDate(new Date()))
  let entries: JournalSummary[] = $state([])
  let entry: Journal | null = $state(null)
  let error = $state('')
  // A day is always shown beside the list, so Ctrl+B hides it (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, true, app.mobile))
  let listWidth = $derived(app.columnWidths['journal.list'])

  $effect(() => {
    void app.version
    JournalService.List('', '').then((v) => (entries = v ?? []))
  })
  $effect(() => {
    void app.version
    const d = day
    JournalService.ForDate(d)
      .then((j) => d === day && ((entry = j), (error = '')))
      .catch((e) => (error = message(e)))
  })

  async function remove() {
    if (!entry) return
    if (!(await confirmDialog({ title: t('journal.delete.title', { date: entry.date }), message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    await attempt(JournalService.Delete(entry.id), t('item.deleted'))
  }

  const shift = (n: number) => href('journal', isoDate(addDays(parseDate(day), n)))
</script>

<div class="split" class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
  <nav>
    {#if !app.mobile}<Splitter column="journal.list" label={t('journal.resize')} />{/if}
    <input type="date" value={day} aria-label={t('journal.go_to')} onchange={(e) => e.currentTarget.value && (location.hash = href('journal', e.currentTarget.value))} />
    <ul class="list">
      {#each entries as j (j.id)}
        <li class:selected={j.date === day}>
          <a href={href('journal', j.date)}>
            <strong>{dayLabel(parseDate(j.date), new Date())}</strong>
            {#if j.summary}<span>· {j.summary}</span>{/if}
            {#if j.excerpt}<div class="muted excerpt">{j.excerpt}</div>{/if}
          </a>
        </li>
      {:else}
        <li class="empty">{t('journal.empty')}</li>
      {/each}
    </ul>
  </nav>
  {/if}
  <article class="screen">
    <div class="toolbar">
      <a href={shift(-1)} aria-label={t('journal.previous')}>‹</a>
      <h1>{upperFirst(parseDate(day).toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }))}</h1>
      <a href={shift(1)} aria-label={t('journal.next')}>›</a>
      <span class="spacer"></span>
      {#if entry}
        <button class="primary" onclick={() => openDraft(JournalService.Edit(entry!.id))}>{t('common.edit')}</button>
        <button class="danger" onclick={remove}>{t('common.delete')}</button>
      {/if}
      <PanelToggles panels={['list']} />
    </div>
    {#if error}
      <p class="error">{error}</p>
    {:else if entry}
      {#if entry.summary}<h2>{entry.summary}</h2>{/if}
      <Markdown html={entry.html} />
      <hr />
      <Links refId={entry.id} outgoing />
    {:else}
      <p class="empty">
        {t('journal.none')}<br /><br />
        <button class="primary" onclick={() => openDraft(withCollection((j) => JournalService.New(day, j)))}>{t('journal.write')}</button>
      </p>
    {/if}
  </article>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, 22rem) 1fr;
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: 1fr;
  }

  /* Wide screens (1920×1080): a wider list. */
  @media (min-width: 1600px) {
    .split {
      grid-template-columns: var(--list-w, 28rem) 1fr;
    }
    .split.nolist {
      grid-template-columns: 1fr;
    }
  }
  nav {
    position: relative;
    border-right: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  nav input {
    margin: 1rem;
  }
  ul {
    overflow-y: auto;
    border-top: 1px solid var(--border);
  }
  .excerpt {
    font-size: 0.85em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .toolbar a {
    font-size: 1.4rem;
    padding: 0 0.3rem;
  }
  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 1.5rem 0;
  }

  /* The phone: the day first, the list of entries under it, one scroll. */
  :global(html.mobile) .split {
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }
  :global(html.mobile) article {
    order: -1;
    height: auto;
    overflow: visible;
  }
  :global(html.mobile) .toolbar h1 {
    flex: 1;
    font-size: 1.05rem;
    text-align: center;
  }
  :global(html.mobile) nav {
    border-right: none;
    min-height: auto;
  }
  :global(html.mobile) nav ul {
    overflow: visible;
  }
</style>
