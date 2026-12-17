<script lang="ts" module>
  import type Plus from '@lucide/svelte/icons/plus'
  /** An option: its id, and a label, an icon or both; with an icon alone the label is its tooltip. */
  export interface SegOption {
    id: string
    label: string
    icon?: typeof Plus
    iconOnly?: boolean
  }
</script>

<script lang="ts">
  // A segmented control (decision 0098): one of a few, side by side, in a
  // grey track: Read / Edit, Board / List, Day / Week / Month / Agenda,
  // priority P1–P5, mood. A radio group: arrows move and pick.
  import { nextIndex } from '../../lib/popover'

  let {
    options,
    value = $bindable(),
    label,
    onchange,
    stretch = false,
  }: { options: SegOption[]; value: string; label: string; onchange?: (id: string) => void; stretch?: boolean } = $props()

  let group: HTMLDivElement | undefined = $state()

  function pick(id: string) {
    if (id === value) return
    value = id
    onchange?.(id)
  }

  function keys(e: KeyboardEvent) {
    const i = options.findIndex((o) => o.id === value)
    const n = nextIndex(e.key, i, options.length)
    if (n < 0) return
    e.preventDefault()
    pick(options[n].id)
    group?.querySelectorAll<HTMLButtonElement>('[role=radio]')[n]?.focus()
  }
</script>

<div bind:this={group} class="seg" class:stretch role="radiogroup" aria-label={label} tabindex="-1" onkeydown={keys}>
  {#each options as o (o.id)}
    <button
      type="button"
      role="radio"
      aria-checked={o.id === value}
      tabindex={o.id === value || (!options.some((x) => x.id === value) && o === options[0]) ? 0 : -1}
      title={o.iconOnly ? o.label : undefined}
      aria-label={o.iconOnly ? o.label : undefined}
      onclick={() => pick(o.id)}
    >
      {#if o.icon}<o.icon size={15} />{/if}
      {#if !o.iconOnly}<span>{o.label}</span>{/if}
    </button>
  {/each}
</div>

<style>
  .seg {
    display: inline-flex;
    gap: 2px;
    padding: 3px;
    border-radius: var(--radius);
    background: var(--control);
  }
  .stretch {
    display: flex;
  }
  .stretch button {
    flex: 1;
  }
  button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35em;
    padding: 0.2rem 0.7rem;
    border: none;
    border-radius: calc(var(--radius) - 2px);
    background: none;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  button:hover:not(:disabled) {
    background: color-mix(in srgb, var(--panel) 50%, transparent);
    color: var(--fg);
  }
  [aria-checked='true'],
  [aria-checked='true']:hover:not(:disabled) {
    background: var(--panel);
    box-shadow: var(--shadow-sm);
    color: var(--fg);
    font-weight: 600;
  }
  :global(html.mobile) .seg button {
    min-height: 2.25rem;
  }
</style>
