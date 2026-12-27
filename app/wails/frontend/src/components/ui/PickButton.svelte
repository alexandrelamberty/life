<script lang="ts">
  // A value in an item's header that a click changes (decision 0134): plain
  // text with a ▾ until pointed at, then a button with a menu.
  import type { Snippet } from 'svelte'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'

  let {
    label,
    value = '',
    popup = 'menu',
    empty = false,
    el = $bindable(),
    onclick,
    children,
  }: {
    /** what it changes: Notebook, Type… */
    label: string
    /** the value, for a screen reader */
    value?: string
    popup?: 'menu' | 'dialog'
    /** it shows a placeholder, not a value */
    empty?: boolean
    el?: HTMLElement
    onclick: (e: MouseEvent) => void
    children: Snippet
  } = $props()
</script>

<button bind:this={el} class:empty {onclick} title={label} aria-label={value ? `${label}: ${value}` : label} aria-haspopup={popup}>
  {@render children()}<ChevronDown size={13} />
</button>

<style>
  button {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    min-width: 0;
    max-width: 100%;
    margin: 0 -0.35rem;
    padding: 0.1rem 0.35rem;
    border: none;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--fg-muted);
    font: inherit;
    vertical-align: middle;
  }
  button.empty {
    color: var(--fg-faint);
  }
  button:hover,
  button:focus-visible {
    background: var(--bg-hover);
    color: var(--fg);
  }
  button > :global(svg) {
    flex: none;
  }
</style>
