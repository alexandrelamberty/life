<script lang="ts">
  // A yes/no question from confirmDialog (decision 0045). For a deletion the
  // confirm button is red and the focus starts on Cancel, so a reflex Enter
  // deletes nothing; otherwise it starts on the confirm button.
  import { t } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import type { ConfirmRequest } from '../lib/dialog'

  let { request }: { request: ConfirmRequest } = $props()

  let cancelButton: HTMLButtonElement | undefined = $state()
  let okButton: HTMLButtonElement | undefined = $state()

  onMount(() => (request.danger ? cancelButton : okButton)?.focus())
</script>

<Dialog labelledby="confirm-title" onclose={() => request.answer(false)}>
  <h2 id="confirm-title">{request.title}</h2>
  {#if request.message}<p class="muted">{request.message}</p>{/if}
  <div class="row actions">
    <button bind:this={cancelButton} onclick={() => request.answer(false)}>{request.cancel ?? t('common.cancel')}</button>
    <button
      class={request.danger ? 'destroy' : 'primary'}
      bind:this={okButton}
      onclick={() => request.answer(true)}
    >
      {request.confirm ?? t('common.ok')}
    </button>
  </div>
</Dialog>

<style>
  p {
    margin: 0.25rem 0 0;
    line-height: 1.4;
    white-space: pre-line; /* a message in paragraphs */
    overflow-wrap: anywhere;
  }
  .destroy {
    background: var(--danger);
    border-color: var(--danger);
    color: var(--panel);
  }
</style>
