<script lang="ts">
  // A titled group (decision 0098): PROPERTIES, OUTLINE, LINKS 4 +,
  // NOTEBOOKS +. collapsible adds a chevron that folds it; actions sit at
  // the right of the title (an add button).
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import type { Snippet } from 'svelte'

  let {
    title,
    count,
    open = $bindable(true),
    collapsible = false,
    actions,
    children,
  }: { title: string; count?: number; open?: boolean; collapsible?: boolean; actions?: Snippet; children: Snippet } = $props()
</script>

<section class="section">
  <header>
    {#if collapsible}
      <button type="button" class="head" aria-expanded={open} onclick={() => (open = !open)}>
        <span class="chev" class:shut={!open}><ChevronDown size={13} /></span>
        <h3 class="section-label">{title}</h3>
        {#if count !== undefined}<span class="count">{count}</span>{/if}
      </button>
    {:else}
      <div class="head">
        <h3 class="section-label">{title}</h3>
        {#if count !== undefined}<span class="count">{count}</span>{/if}
      </div>
    {/if}
    {#if actions}<span class="actions">{@render actions()}</span>{/if}
  </header>
  {#if open}<div class="body">{@render children()}</div>{/if}
</section>

<style>
  header {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    min-height: 1.75rem;
  }
  .head {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
    padding: 0;
    border: none;
    background: none;
    text-align: left;
  }
  button.head:hover:not(:disabled) {
    background: none;
  }
  button.head:hover .section-label {
    color: var(--fg-muted);
  }
  .count {
    font-size: var(--text-xs);
  }
  .chev {
    display: inline-flex;
    color: var(--fg-faint);
    transition: transform 0.12s;
  }
  .chev.shut {
    transform: rotate(-90deg);
  }
  .actions {
    display: inline-flex;
    gap: 0.1rem;
  }
  .body {
    padding-top: 0.35rem;
  }
  @media (prefers-reduced-motion: reduce) {
    .chev {
      transition: none;
    }
  }
</style>
