<script lang="ts">
  // Ctrl/Cmd+K in the main window: the palette (commands and search,
  // decision 0048) over the page. On the phone it is the Search tab, full
  // screen.
  import { t } from '../lib/i18n.svelte'
  import Palette from './Palette.svelte'
  import { app } from '../lib/state.svelte'

  function close() {
    app.searchOpen = false
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onclick={close}>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="palette" role="dialog" aria-label={t('palette.dialog')} tabindex="-1" onclick={(e) => e.stopPropagation()}>
    <Palette onclose={close} />
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 0.25);
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding-top: 12vh;
    z-index: 10;
  }
  .palette {
    width: min(40rem, 90vw);
    max-height: 70vh;
    display: flex;
    flex-direction: column;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--shadow);
    overflow: hidden;
  }
  :global(html.mobile) .backdrop {
    padding: 0;
    background: var(--panel);
  }
  :global(html.mobile) .palette {
    width: 100%;
    max-height: none;
    height: 100%;
    border: none;
    border-radius: 0;
    box-shadow: none;
    padding: var(--safe-top, 0px) var(--safe-right, 0px) var(--safe-bottom, 0px) var(--safe-left, 0px);
  }
</style>
