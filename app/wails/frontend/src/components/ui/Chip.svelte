<script lang="ts">
  // A chip (decision 0098): a filter, a tag, a type or a state. With
  // onclick it is a button (a filter to pick); with onremove it has an ×
  // (an active filter to take away). tone picks its colours.
  import { t } from '../../lib/i18n.svelte'
  import X from '@lucide/svelte/icons/x'
  import type Plus from '@lucide/svelte/icons/plus'
  import type { Snippet } from 'svelte'

  let {
    label = '',
    children,
    tone = 'neutral',
    active = false,
    icon: Icon,
    count,
    onclick,
    onremove,
    title,
  }: {
    label?: string
    children?: Snippet
    tone?: 'neutral' | 'accent' | 'tag' | 'danger' | 'warn'
    /** a picked filter: the accent's tint */
    active?: boolean
    icon?: typeof Plus
    count?: number
    onclick?: () => void
    onremove?: () => void
    title?: string
  } = $props()
</script>

{#snippet body()}
  {#if Icon}<Icon size={13} />{/if}
  {#if children}{@render children()}{:else}<span class="label">{label}</span>{/if}
  {#if count !== undefined}<span class="n">{count}</span>{/if}
{/snippet}

<span class="chip-ui {tone}" class:active class:removable={!!onremove}>
  {#if onclick}
    <button type="button" class="main" {onclick} {title} aria-pressed={active}>{@render body()}</button>
  {:else}
    <span class="main" {title}>{@render body()}</span>
  {/if}
  {#if onremove}
    <button type="button" class="x" onclick={onremove} title={t('common.remove_named', { name: label })} aria-label={t('common.remove_named', { name: label })}>
      <X size={13} />
    </button>
  {/if}
</span>

<style>
  .chip-ui {
    --chip-bg: var(--control);
    --chip-fg: var(--fg-muted);
    display: inline-flex;
    align-items: center;
    max-width: 100%;
    border-radius: 999px;
    background: var(--chip-bg);
    color: var(--chip-fg);
    font-size: var(--text-sm);
    line-height: 1.6;
    white-space: nowrap;
  }
  .accent,
  .active {
    --chip-bg: var(--accent-soft);
    --chip-fg: var(--accent);
  }
  .tag {
    --chip-bg: var(--tag-bg);
    --chip-fg: var(--tag);
    border-radius: var(--radius-sm);
  }
  .danger {
    --chip-bg: var(--danger-soft);
    --chip-fg: var(--danger);
  }
  .warn {
    --chip-bg: var(--warn-soft);
    --chip-fg: var(--warn);
  }
  .active {
    font-weight: 600;
  }
  .main {
    display: inline-flex;
    align-items: center;
    gap: 0.3em;
    min-width: 0;
    padding: 0.1em 0.7em;
    border: none;
    border-radius: inherit;
    background: none;
    color: inherit;
    font: inherit;
  }
  .removable .main {
    padding-right: 0.25em;
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  button.main:hover:not(:disabled) {
    background: color-mix(in srgb, var(--chip-fg) 10%, transparent);
  }
  .n {
    opacity: 0.75;
    font-variant-numeric: tabular-nums;
  }
  .x {
    display: inline-flex;
    margin-right: 0.3em;
    padding: 0.1em;
    border: none;
    border-radius: 999px;
    background: none;
    color: inherit;
  }
  .x:hover:not(:disabled) {
    background: color-mix(in srgb, var(--chip-fg) 15%, transparent);
  }
  :global(html.mobile) .chip-ui .main {
    min-height: 2rem;
    padding: 0.2em 0.85em;
  }
</style>
