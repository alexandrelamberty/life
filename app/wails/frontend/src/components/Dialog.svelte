<script lang="ts">
  // The frame of a modal dialog in the app's theme: a dimmed backdrop and a
  // panel. Escape and a click on the backdrop call onclose. Used by
  // ConfirmDialog and ChooseCollection (decision 0045).
  //
  // While it is open, keys stop here (window, capture phase): the screen
  // behind gets no shortcut, Tab stays among the dialog's buttons, and the
  // dialog's own keys go to onkey. A focused button still takes Enter.
  // When it closes, the focus goes back to what had it (decision 0109), if
  // it is still there and nothing else took the focus.
  import { onMount, type Snippet } from 'svelte'

  let {
    labelledby,
    onclose,
    onkey,
    width,
    tall = false,
    children,
  }: {
    labelledby: string
    onclose: () => void
    onkey?: (e: KeyboardEvent) => void
    /** a wider panel than the default 26rem, as a CSS width (kept within the window) */
    width?: string
    /** a form longer than the window can hold: higher up, scrolling inside */
    tall?: boolean
    children: Snippet
  } = $props()

  let panel: HTMLDivElement | undefined = $state()

  onMount(() => {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    return () =>
      queueMicrotask(() => {
        const now = document.activeElement
        if (opener?.isConnected && (!now || now === document.body)) opener.focus()
      })
  })

  function keys(e: KeyboardEvent) {
    e.stopPropagation()
    if (e.key === 'Escape') {
      e.preventDefault()
      onclose()
    } else if (e.key === 'Tab' && panel) {
      const all = [...panel.querySelectorAll<HTMLElement>('button, input, select, textarea, [href]')].filter((el) => !el.hasAttribute('disabled'))
      if (!all.length) return
      const i = all.indexOf(document.activeElement as HTMLElement)
      const next = e.shiftKey ? (i <= 0 ? all.length - 1 : i - 1) : i < 0 || i === all.length - 1 ? 0 : i + 1
      e.preventDefault()
      all[next].focus()
    } else {
      onkey?.(e)
    }
  }
</script>

<svelte:window onkeydowncapture={keys} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" class:tall onclick={onclose}>
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <div bind:this={panel} class="dialog" role="dialog" aria-modal="true" aria-labelledby={labelledby} tabindex="-1" style:width={width ? `min(${width}, 94vw)` : null} onclick={(e) => e.stopPropagation()}>
    {@render children()}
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
    padding-top: 14vh;
    z-index: 20;
  }
  .dialog {
    width: min(26rem, 90vw);
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--shadow);
    padding: 1rem 1.25rem;
  }
  .backdrop.tall {
    padding-top: 5vh;
  }
  .tall .dialog {
    max-height: 90vh;
    overflow-y: auto;
  }
  .dialog :global(h2) {
    margin: 0 0 0.25rem;
    font-size: 1.1rem;
  }
  .dialog :global(.actions) {
    justify-content: flex-end;
    margin-top: 1rem;
    padding: 0;
  }
</style>
