<script lang="ts">
  // The short message after an action ("Saved", an error), at the bottom
  // right of the window. app.notify sets it; it goes away by itself.
  import { t } from '../lib/i18n.svelte'
  import X from '@lucide/svelte/icons/x'
  import { app } from '../lib/state.svelte'
</script>

{#if app.notice}
  <div class="notice" class:error={app.noticeError} role="status">
    <span>{app.notice}</span>
    <button title={t('common.close')} onclick={() => (app.notice = '')}><X size={14} /></button>
  </div>
{/if}

<style>
  .notice {
    position: fixed;
    right: 1rem;
    bottom: 1rem;
    z-index: 50;
    display: flex;
    gap: 0.75rem;
    align-items: flex-start;
    max-width: min(32rem, calc(100vw - 2rem));
    padding: 0.55rem 0.6rem 0.55rem 0.9rem;
    background: var(--panel);
    border: 1px solid var(--border);
    border-left: 3px solid var(--accent);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    font-size: 0.9em;
  }
  /* Above the phone's tabs. */
  :global(html.mobile) .notice {
    left: 0.75rem;
    right: 0.75rem;
    bottom: calc(4.25rem + var(--safe-bottom, 0px));
    max-width: none;
  }
  .notice.error {
    border-left-color: var(--danger);
    color: var(--danger);
  }
  button {
    display: flex;
    border: none;
    background: none;
    padding: 0.1rem;
    color: var(--fg-muted);
  }
</style>
