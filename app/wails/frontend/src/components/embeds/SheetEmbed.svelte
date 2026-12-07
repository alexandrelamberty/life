<script lang="ts">
  // {{< sheet <id> sheet="Budget" rows=20 header=false height=20rem >}}:
  // one sheet of a CSV or XLSX file as a table, its stored values (formulas
  // are not computed again); core/sheet reads it.
  import Caption from './Caption.svelte'
  import { ItemService, message } from '../../lib/api'
  import { cssLength, positive, type Embed } from '../../lib/embeds/embed'
  import type { Book } from '../../lib/api'

  let { embed }: { embed: Embed } = $props()
  let book = $state<Book | null>(null)
  let current = $state('')
  let note = $state('')
  let header = $derived(!['false', '0', 'no', 'off'].includes((embed.args.header ?? '').toLowerCase()))
  let limit = $derived(positive(embed.args.rows))
  let all = $derived((book?.rows ?? []).map((r) => r ?? []))
  let sheets = $derived(book?.sheets ?? [])
  let rows = $derived(all.slice(0, limit ?? undefined))
  let width = $derived(Math.max(0, ...rows.map((r) => r.length)))

  $effect(() => {
    if (!current) current = embed.args.sheet ?? ''
  })
  $effect(() => {
    const e = embed
    const name = current
    note = ''
    ItemService.Sheet(e.id, name)
      .then((b) => {
        book = b
        if (b?.cut) note = 'only the first 500 rows and 50 columns'
      })
      .catch((err) => (note = 'cannot show it: ' + message(err)))
  })

  /** pad makes every row as wide as the widest, so the grid lines line up. */
  const pad = (r: string[]) => (r.length < width ? [...r, ...Array(width - r.length).fill('')] : r)
</script>

<figure>
  {#if book && sheets.length > 1}
    <div class="tabs" role="tablist">
      {#each sheets as s (s)}
        <button role="tab" aria-selected={s === book.sheet} class:active={s === book.sheet} onclick={() => (current = s)}>{s}</button>
      {/each}
    </div>
  {/if}
  <div class="sheet" style:max-height={cssLength(embed.args.height) ?? '24rem'}>
    {#if book}
      <table>
        {#if header && rows.length}
          <thead><tr>{#each pad(rows[0]) as c, i (i)}<th>{c}</th>{/each}</tr></thead>
        {/if}
        <tbody>
          {#each header ? rows.slice(1) : rows as r, i (i)}
            <tr>{#each pad(r) as c, j (j)}<td>{c}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>
  <Caption {embed} caption={embed.args.caption} note={note || (limit && all.length > limit ? `the first ${limit} rows` : '')} />
</figure>

<style>
  figure {
    margin: 0;
  }
  .sheet {
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  table {
    border-collapse: collapse;
    font-size: 0.9em;
    font-variant-numeric: tabular-nums;
  }
  th,
  td {
    border: 1px solid var(--border);
    padding: 0.15rem 0.5rem;
    white-space: nowrap;
    text-align: left;
  }
  th {
    position: sticky;
    top: 0;
    background: var(--bg-alt);
  }
  .tabs {
    display: flex;
    gap: 0.25rem;
    margin-bottom: 0.25rem;
    overflow-x: auto;
  }
  .tabs button {
    font-size: 0.85em;
    padding: 0.1rem 0.6rem;
  }
  .tabs button.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
</style>
