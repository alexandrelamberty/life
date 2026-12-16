<script lang="ts">
  // Buttons that hide or show the list column and the details column of the
  // screen they are in (decision 0060). Desktop only: the phone shows one
  // pane at a time. Ctrl+B and Ctrl+Alt+B do the same from anywhere.
  import { t } from '../lib/i18n.svelte'
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close'
  import PanelLeftOpen from '@lucide/svelte/icons/panel-left-open'
  import PanelRightClose from '@lucide/svelte/icons/panel-right-close'
  import PanelRightOpen from '@lucide/svelte/icons/panel-right-open'
  import IconButton from './IconButton.svelte'
  import type { Panel } from '../lib/columns'
  import { app } from '../lib/state.svelte'

  let { panels }: { panels: Panel[] } = $props()
</script>

{#if !app.mobile}
  {#if panels.includes('list')}
    <IconButton
      icon={app.hiddenPanels.list ? PanelLeftOpen : PanelLeftClose}
      label={app.hiddenPanels.list ? t('panels.list.show') : t('panels.list.hide')}
      onclick={() => app.togglePanel('list')}
    />
  {/if}
  {#if panels.includes('details')}
    <IconButton
      icon={app.hiddenPanels.details ? PanelRightOpen : PanelRightClose}
      label={app.hiddenPanels.details ? t('panels.details.show') : t('panels.details.hide')}
      onclick={() => app.togglePanel('details')}
    />
  {/if}
{/if}
