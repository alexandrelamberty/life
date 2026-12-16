<script lang="ts">
  // What a list or panel shows when it has nothing (decision 0098): a line
  // or two and, if there is one, what to do about it ("+ Add event"),
  // instead of a bare "None". dashed frames it, as a free slot.
  import type Plus from '@lucide/svelte/icons/plus'
  import type { Snippet } from 'svelte'

  let {
    title,
    hint,
    icon: Icon,
    dashed = false,
    children,
  }: { title: string; hint?: string; icon?: typeof Plus; dashed?: boolean; children?: Snippet } = $props()
</script>

<div class="empty-state" class:dashed>
  {#if Icon}<span class="icon"><Icon size={20} /></span>{/if}
  <p class="title">{title}</p>
  {#if hint}<p class="hint">{hint}</p>{/if}
  {#if children}<div class="action">{@render children()}</div>{/if}
</div>

<style>
  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.2rem;
    padding: 1.25rem 1rem;
    color: var(--fg-muted);
    text-align: center;
  }
  .dashed {
    border: 1px dashed var(--border-strong);
    border-radius: var(--radius);
  }
  .icon {
    display: inline-flex;
    margin-bottom: 0.2rem;
    color: var(--fg-faint);
  }
  p {
    margin: 0;
  }
  .hint {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .action {
    margin-top: 0.35rem;
  }
</style>
