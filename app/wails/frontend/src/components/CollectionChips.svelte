<script lang="ts">
  // The collections of a screen as chips (decision 0079): a click shows only
  // that collection's events or contacts ("All" shows every one), and
  // events, tasks or contacts dropped on a chip move there. lead adds
  // chips after "All" (Contacts' Starred), allCount a count on it.
  import { t } from '../lib/i18n.svelte'
  import type { Snippet } from 'svelte'
  import type { Collection } from '../lib/api'
  import { moveType, readMove, type MoveKind } from '../lib/move'

  let {
    collections,
    active = '',
    kind,
    label,
    onpick,
    onmove,
    allCount,
    allActive,
    lead,
  }: {
    collections: Collection[]
    /** The slug shown alone, or '' for all. */
    active?: string
    kind: MoveKind
    label: string
    onpick: (slug: string) => void
    onmove: (ids: string[], to: Collection) => void
    allCount?: number
    /** whether All is picked; by default when no collection is */
    allActive?: boolean
    lead?: Snippet
  } = $props()
  let all = $derived(allActive ?? active === '')

  let over = $state('')

  function dragOver(e: DragEvent, c: Collection) {
    if (!e.dataTransfer?.types.includes(moveType(kind))) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    over = c.slug
  }

  function drop(e: DragEvent, c: Collection) {
    over = ''
    const d = readMove(e.dataTransfer?.getData(moveType(kind)) ?? '', kind)
    if (!d) return
    e.preventDefault()
    onmove(d.ids, c)
  }
</script>

{#if collections.length > 1 || lead}
  <div class="chips" role="toolbar" aria-label={label}>
    <button class="chip-btn" class:active={all} onclick={() => onpick('')} aria-pressed={all}>
      {t('collections.chip.all')}{#if allCount !== undefined}<span class="n">{allCount}</span>{/if}
    </button>
    {@render lead?.()}
    {#each collections.length > 1 ? collections : [] as c (c.slug)}
      <button
        class="chip-btn"
        class:active={active === c.slug}
        class:over={over === c.slug}
        aria-pressed={active === c.slug}
        title={t('collections.chip.title', { name: c.name || c.slug })}
        onclick={() => onpick(active === c.slug ? '' : c.slug)}
        ondragover={(e) => dragOver(e, c)}
        ondragleave={() => over === c.slug && (over = '')}
        ondrop={(e) => drop(e, c)}
      >
        <span class="dot" style:background={c.color || 'var(--accent)'}></span>{c.name || c.slug}
      </button>
    {/each}
  </div>
{/if}

<style>
  .chips {
    display: flex;
    gap: 0.35rem;
    flex-wrap: wrap;
    align-items: center;
  }
  /* Global within .chips: the lead's chips (another component's) look the same. */
  .chips :global(.chip-btn) {
    display: inline-flex;
    align-items: center;
    gap: 0.35em;
    padding: 0.1em 0.7em;
    border-radius: 999px;
    font-size: 0.85em;
    background: var(--bg-alt);
    border: 1px solid var(--border);
    color: var(--fg-muted);
  }
  .chips :global(.chip-btn.active) {
    color: var(--fg);
    border-color: var(--accent);
  }
  .chips :global(.chip-btn.over) {
    outline: 2px dashed var(--accent);
    outline-offset: 1px;
    color: var(--fg);
  }
  .chips :global(.chip-btn .n) {
    color: var(--fg-faint);
    font-variant-numeric: tabular-nums;
  }
  .dot {
    width: 0.6em;
    height: 0.6em;
    border-radius: 50%;
    flex: none;
  }
</style>
