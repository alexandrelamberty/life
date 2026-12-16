<script lang="ts">
  // The collections of a screen as chips (decision 0079): a click shows only
  // that collection's events or contacts ("All" shows every one), and
  // events, tasks or contacts dropped on a chip move there.
  import { t } from '../lib/i18n.svelte'
  import type { Collection } from '../lib/api'
  import { moveType, readMove, type MoveKind } from '../lib/move'

  let {
    collections,
    active = '',
    kind,
    label,
    onpick,
    onmove,
  }: {
    collections: Collection[]
    /** The slug shown alone, or '' for all. */
    active?: string
    kind: MoveKind
    label: string
    onpick: (slug: string) => void
    onmove: (ids: string[], to: Collection) => void
  } = $props()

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

{#if collections.length > 1}
  <div class="chips" role="toolbar" aria-label={label}>
    <button class="chip-btn" class:active={active === ''} onclick={() => onpick('')} aria-pressed={active === ''}>{t('collections.chip.all')}</button>
    {#each collections as c (c.slug)}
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
  .chip-btn {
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
  .chip-btn.active {
    color: var(--fg);
    border-color: var(--accent);
  }
  .chip-btn.over {
    outline: 2px dashed var(--accent);
    outline-offset: 1px;
    color: var(--fg);
  }
  .dot {
    width: 0.6em;
    height: 0.6em;
    border-radius: 50%;
    flex: none;
  }
</style>
