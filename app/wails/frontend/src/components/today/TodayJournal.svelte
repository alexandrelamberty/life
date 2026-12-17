<script lang="ts">
  // Today's journal (v0.9 phase C): the week ending today, each day marked
  // when it has an entry, and today's entry written here, with prompts that
  // add a heading. Save writes it to the default journal (or asks).
  import { locale, t, tx } from '../../lib/i18n.svelte'
  import { JournalService, type Journal, type JournalSummary } from '../../lib/api'
  import { parseDate } from '../../lib/dates'
  import { href } from '../../lib/route'
  import { attempt, withCollection } from '../../lib/state.svelte'
  import { prompts, weekStrip, withHeading } from '../../lib/today'

  let { entries, entry, today }: { entries: JournalSummary[]; entry: Journal | null; today: string } = $props()

  let strip = $derived(weekStrip(entries.map((e) => e.date), today))
  let last = $derived(entries.find((e) => e.date < today))
  let text = $state('')
  let shownFrom = $state('') // the entry text was last filled from
  let busy = $state(false)
  let area: HTMLTextAreaElement | undefined = $state()

  // Fill the text from the entry, unless the user has changed it since.
  $effect(() => {
    const body = entry?.body ?? ''
    if (text === shownFrom) text = body
    shownFrom = body
  })
  let dirty = $derived(text.trim() !== (entry?.body ?? '').trim())

  function prompt(key: string) {
    // i18n: today.journal.prompt.*
    const r = withHeading(text, tx(`today.journal.prompt.${key}`))
    text = r.text
    queueMicrotask(() => {
      area?.focus()
      area?.setSelectionRange(r.cursor, r.cursor)
    })
  }

  async function save() {
    if (busy || !dirty) return
    busy = true
    const body = text
    const saved = await attempt(
      withCollection((journal) => JournalService.Save({ id: entry?.id ?? '', journal: entry ? '' : journal, date: today, summary: entry?.summary ?? '', body })),
      t('today.journal.saved'),
    )
    busy = false
    if (saved) shownFrom = text = saved.body
  }

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      save()
    }
  }

  const initial = (date: string) => parseDate(date).toLocaleDateString(locale(), { weekday: 'narrow' })
  const dayNum = (date: string) => parseDate(date).getDate()
  const short = (date: string) => parseDate(date).toLocaleDateString(locale(), { month: 'short', day: 'numeric' })
</script>

<section class="card journal">
  <header>
    <h2><a href={href('journal')}>{t('nav.journal')}</a></h2>
    <span class="spacer"></span>
    {#if last}<a class="muted" href={href('journal', last.date)}>{t('today.journal.last', { date: short(last.date) })}</a>{/if}
  </header>
  <ol class="strip" aria-label={t('today.journal.week')}>
    {#each strip as d (d.date)}
      <li>
        <span class="wd">{initial(d.date)}</span>
        <a
          class="day"
          class:has={d.has}
          class:today={d.today}
          href={href('journal', d.date)}
          aria-label={d.has ? t('today.journal.day_has', { date: short(d.date) }) : t('today.journal.day_none', { date: short(d.date) })}
          >{dayNum(d.date)}</a
        >
      </li>
    {/each}
  </ol>
  <textarea bind:this={area} bind:value={text} onkeydown={keydown} placeholder={t('today.journal.placeholder')} aria-label={t('today.journal.label')}></textarea>
  <div class="foot">
    {#each prompts as p (p)}
      <button class="chip-btn" onclick={() => prompt(p)}>+ {tx(`today.journal.prompt.${p}`)}</button>
    {/each}
    <span class="spacer"></span>
    <button class="primary" disabled={!dirty || busy} onclick={save}>{t('today.journal.save')}</button>
  </div>
</section>

<style>
  .journal {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 1rem 1.25rem;
  }
  header {
    display: flex;
    align-items: baseline;
  }
  header h2 {
    margin: 0;
  }
  header h2 a {
    color: inherit;
  }
  .strip {
    display: flex;
    justify-content: space-between;
    margin: 0.75rem 0;
    padding: 0;
    list-style: none;
  }
  .strip li {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.3rem;
  }
  .wd {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    font-weight: 600;
  }
  .day {
    display: grid;
    width: 2.1rem;
    height: 2.1rem;
    place-items: center;
    border-radius: 50%;
    background: var(--control);
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .day.has {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .day.today {
    border: 1.5px dashed var(--accent);
    background: transparent;
    color: var(--accent);
  }
  .day.today.has {
    border-style: solid;
    background: var(--accent);
    color: var(--accent-fg);
  }
  textarea {
    flex: 1;
    min-height: 6rem;
    resize: none;
  }
  .foot {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    margin-top: 0.75rem;
  }
  .chip-btn {
    padding: 0.15rem 0.65rem;
    border: none;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .chip-btn:hover {
    background: var(--bg-hover);
    color: var(--fg);
  }
</style>
