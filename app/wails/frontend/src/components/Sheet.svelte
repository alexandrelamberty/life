<script lang="ts">
  // A sheet that slides up from the bottom of the phone's screen (the
  // item's properties, the More menu). Tapping outside or Escape closes it.
  import { t } from '../lib/i18n.svelte'
  import type { Snippet } from 'svelte'
  import X from '@lucide/svelte/icons/x'

  let { title = '', onclose, children }: { title?: string; onclose: () => void; children: Snippet } = $props()

  function keys(e: KeyboardEvent) {
    if (e.key === 'Escape') onclose()
  }
</script>

<svelte:window onkeydown={keys} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onclick={onclose}></div>
<div class="sheet" role="dialog" aria-modal="true" aria-label={title}>
  <div class="head">
    <span class="grip"></span>
    {#if title}<h2>{title}</h2>{/if}
    <span class="spacer"></span>
    <button class="close" onclick={onclose} aria-label={t('common.close')}><X size={18} /></button>
  </div>
  <div class="body">{@render children()}</div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 0.35);
    z-index: 40;
  }
  .sheet {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 41;
    max-height: 85%;
    display: flex;
    flex-direction: column;
    background: var(--panel);
    border-radius: 14px 14px 0 0;
    box-shadow: var(--shadow);
    padding-bottom: var(--safe-bottom, 0px);
    animation: up 0.18s ease-out;
  }
  @keyframes up {
    from {
      transform: translateY(30%);
      opacity: 0.5;
    }
  }
  .head {
    position: relative;
    display: flex;
    align-items: center;
    padding: 0.9rem 0.75rem 0.25rem 1rem;
  }
  .head h2 {
    margin: 0;
  }
  .grip {
    position: absolute;
    top: 0.35rem;
    left: 50%;
    width: 2.5rem;
    height: 4px;
    margin-left: -1.25rem;
    border-radius: 2px;
    background: var(--border);
  }
  .close {
    background: none;
    border: none;
    color: var(--fg-muted);
  }
  .body {
    overflow: auto;
    padding: 0.25rem 1rem 1rem;
  }
</style>
