<script lang="ts">
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import { JournalService, message, type Journal, type JournalSummary } from '../lib/api'
  import { addDays, dayLabel, isoDate, parseDate } from '../lib/dates'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, openDraft, withCollection } from '../lib/state.svelte'

  let { date = '' }: { date?: string } = $props()

  let day = $derived(/^\d{4}-\d{2}-\d{2}$/.test(date) ? date : isoDate(new Date()))
  let entries: JournalSummary[] = $state([])
  let entry: Journal | null = $state(null)
  let error = $state('')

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
    if (!(await confirmDialog({ title: `Delete the entry of ${entry.date}?`, message: 'It is deleted on every device at the next sync.', confirm: 'Delete', danger: true }))) return
    await attempt(JournalService.Delete(entry.id), 'Deleted')
  }

  const shift = (n: number) => href('journal', isoDate(addDays(parseDate(day), n)))
</script>

<div class="split">
  <nav>
    <input type="date" value={day} aria-label="Go to date" onchange={(e) => e.currentTarget.value && (location.hash = href('journal', e.currentTarget.value))} />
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
        <li class="empty">No entries yet.</li>
      {/each}
    </ul>
  </nav>
  <article class="screen">
    <div class="toolbar">
      <a href={shift(-1)} aria-label="Previous day">‹</a>
      <h1>{parseDate(day).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</h1>
      <a href={shift(1)} aria-label="Next day">›</a>
      <span class="spacer"></span>
      {#if entry}
        <button class="primary" onclick={() => openDraft(JournalService.Edit(entry!.id))}>Edit</button>
        <button class="danger" onclick={remove}>Delete</button>
      {/if}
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
        No entry for this day.<br /><br />
        <button class="primary" onclick={() => openDraft(withCollection((j) => JournalService.New(day, j)))}>Write one</button>
      </p>
    {/if}
  </article>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: 22rem 1fr;
    height: 100%;
  }

  /* Wide screens (1920×1080): a wider list. */
  @media (min-width: 1600px) {
    .split {
      grid-template-columns: 28rem 1fr;
    }
  }
  nav {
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
  article {
    max-width: 52rem;
  }

  /* Wide screens (1920×1080): the content takes the full width. */
  @media (min-width: 1600px) {
    article {
      max-width: none;
    }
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
