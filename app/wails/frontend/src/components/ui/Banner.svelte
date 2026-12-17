<script lang="ts">
  // A banner across a screen or a panel (decision 0098): an unsaved edit,
  // a possible duplicate, a warning. Its text, then its actions at the right.
  import type Plus from '@lucide/svelte/icons/plus'
  import type { Snippet } from 'svelte'

  let {
    tone = 'warn',
    icon: Icon,
    children,
    actions,
  }: { tone?: 'warn' | 'danger' | 'info' | 'accent'; icon?: typeof Plus; children: Snippet; actions?: Snippet } = $props()
</script>

<div class="banner {tone}">
  {#if Icon}<span class="icon"><Icon size={16} /></span>{/if}
  <div class="text">{@render children()}</div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</div>

<style>
  .banner {
    --b-bg: var(--warn-soft);
    --b-fg: var(--warn);
    display: flex;
    align-items: center;
    gap: 0.65rem;
    padding: 0.5rem 0.6rem 0.5rem 0.9rem;
    border-radius: var(--radius);
    background: var(--b-bg);
  }
  .danger {
    --b-bg: var(--danger-soft);
    --b-fg: var(--danger);
  }
  .info {
    --b-bg: var(--tag-bg);
    --b-fg: var(--tag);
  }
  .accent {
    --b-bg: var(--accent-soft);
    --b-fg: var(--accent);
  }
  .icon {
    display: inline-flex;
    flex: none;
    color: var(--b-fg);
  }
  .text {
    flex: 1;
    min-width: 0;
  }
  .actions {
    display: flex;
    flex: none;
    gap: 0.4rem;
    align-items: center;
  }
  /* The phone: the actions go under the text. */
  :global(html.mobile) .banner {
    flex-wrap: wrap;
  }
  :global(html.mobile) .actions {
    width: 100%;
    justify-content: flex-end;
  }
</style>
