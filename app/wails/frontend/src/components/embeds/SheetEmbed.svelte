<script lang="ts">
  // {{< sheet <id> sheet="Budget" rows=20 header=false height=20rem >}}:
  // one sheet of a CSV or XLSX file as a table, its stored values (formulas
  // are not computed again); core/sheet reads it.
  import { t } from '../../lib/i18n.svelte'
  import EmbedFrame from './EmbedFrame.svelte'
  import { message } from '../../lib/api'
  import { readSheet } from '../../lib/embeds/source'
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
  let info = $derived.by(() => {
    if (!book) return ''
    const n = all.length - (header && all.length ? 1 : 0)
    if (book.cut) return t('embed.sheet.cut')
    if (limit && all.length > limit) return t('embed.sheet.limit', { limit, n })
    return t('embed.rows', { n })
  })

  $effect(() => {
    if (!current) current = embed.args.sheet ?? ''
  })
  $effect(() => {
    const e = embed
    const name = current
    note = ''
    readSheet(e, name)
      .then((b) => {
        book = b
      })
      .catch((err) => (note = t('embed.cannot_show', { error: message(err) })))
  })

  /** pad makes every row as wide as the widest, so the grid lines line up. */
  const pad = (r: string[]) => (r.length < width ? [...r, ...Array(width - r.length).fill('')] : r)
</script>

<EmbedFrame {embed} {info} {note} flush>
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
</EmbedFrame>

<style>
  .sheet {
    overflow: auto;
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
  tr > :first-child {
    border-left: 0;
  }
  tr > :last-child {
    border-right: 0;
  }
  thead th,
  table:not(:has(thead)) tr:first-child td {
    border-top: 0;
  }
  th {
    position: sticky;
    top: 0;
    background: var(--bg-alt);
  }
  .tabs {
    display: flex;
    gap: 0.25rem;
    padding: 0.3rem 0.4rem;
    border-bottom: 1px solid var(--border);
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
