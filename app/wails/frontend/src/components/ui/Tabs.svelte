<script lang="ts" module>
  /** A tab: its id, label, an optional count, red when it counts what is late. */
  export interface Tab {
    id: string
    label: string
    count?: number
    danger?: boolean
  }
</script>

<script lang="ts">
  // Tabs (decision 0098): Overdue / Today / Upcoming, Open / Due today / …
  // underline: a line under the picked tab (inside a card); pill: the
  // picked tab filled (a screen's filter row). Arrows, Home and End move
  // between tabs, as the WAI-ARIA tabs pattern says.
  import { locale } from '../../lib/i18n.svelte'
  import { nextIndex } from '../../lib/popover'

  let {
    tabs,
    value = $bindable(),
    label,
    variant = 'underline',
    onchange,
  }: { tabs: Tab[]; value: string; label: string; variant?: 'underline' | 'pill'; onchange?: (id: string) => void } = $props()

  let list: HTMLDivElement | undefined = $state()

  function pick(id: string) {
    if (id === value) return
    value = id
    onchange?.(id)
  }

  function keys(e: KeyboardEvent) {
    const i = tabs.findIndex((tb) => tb.id === value)
    const n = nextIndex(e.key, i, tabs.length)
    if (n < 0) return
    e.preventDefault()
    pick(tabs[n].id)
    list?.querySelectorAll<HTMLButtonElement>('[role=tab]')[n]?.focus()
  }
</script>

<div bind:this={list} class="tabs {variant}" role="tablist" aria-label={label} tabindex="-1" onkeydown={keys}>
  {#each tabs as tb (tb.id)}
    <button type="button" role="tab" aria-selected={tb.id === value} tabindex={tb.id === value ? 0 : -1} class:danger={tb.danger && !!tb.count} onclick={() => pick(tb.id)}>
      {tb.label}
      {#if tb.count !== undefined}<span class="n">{tb.count.toLocaleString(locale())}</span>{/if}
    </button>
  {/each}
</div>

<style>
  .tabs {
    display: flex;
    gap: 0.25rem;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
  button {
    flex: none;
    display: inline-flex;
    align-items: baseline;
    gap: 0.35em;
    border: none;
    background: none;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .n {
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .danger .n {
    color: var(--danger);
    font-weight: 600;
  }
  /* underline */
  .underline {
    gap: 1.25rem;
    border-bottom: 1px solid var(--border);
  }
  .underline button {
    margin-bottom: -1px;
    padding: 0.4rem 0 0.5rem;
    border-bottom: 2px solid transparent;
    border-radius: 0;
  }
  .underline button:hover:not(:disabled) {
    background: none;
    color: var(--fg);
  }
  .underline [aria-selected='true'] {
    border-bottom-color: var(--accent);
    color: var(--fg);
    font-weight: 600;
  }
  .underline .danger[aria-selected='true'] {
    border-bottom-color: var(--danger);
  }
  /* pill */
  .pill button {
    padding: 0.3rem 0.75rem;
    border: 1px solid transparent;
    border-radius: var(--radius);
  }
  .pill [aria-selected='true'] {
    border-color: var(--border);
    background: var(--panel);
    box-shadow: var(--shadow-sm);
    color: var(--fg);
    font-weight: 600;
  }
  :global(html.mobile) .tabs button {
    min-height: 2.5rem;
  }
</style>
