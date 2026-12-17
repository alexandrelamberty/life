<script lang="ts">
  // The drawing pad (decisions 0059, 0088): Excalidraw over the whole
  // window, its own tools (pen with pressure, shapes, arrows, text, the
  // eraser), and Cancel and Save here. Saving writes one SVG that shows the
  // drawing and carries its scene, so it opens here again; an old sketch
  // opens as freehand lines and is saved as a drawing. Whiteboards have a
  // screen of their own (decision 0108, components/boards).
  import { t } from '../lib/i18n.svelte'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Save from '@lucide/svelte/icons/save'
  import X from '@lucide/svelte/icons/x'
  import { onMount } from 'svelte'
  import IconButton from './IconButton.svelte'
  import { message } from '../lib/api'
  import type { Pad } from '../lib/excalidraw'
  import type { SketchRequest } from '../lib/sketchpad.svelte'
  import { confirmDialog } from '../lib/state.svelte'

  let { request, onclose }: { request: SketchRequest; onclose: () => void } = $props()

  let host: HTMLDivElement
  let pad: Pad | null = $state.raw(null)
  let loading = $state(true)
  let saving = $state(false)
  let error = $state('')

  const theme = () => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

  onMount(() => {
    let gone = false
    // The theme follows the app's while the pad is open.
    const watch = new MutationObserver(() => pad?.setTheme(theme()))
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    import('../lib/excalidraw')
      .then(({ mountPad }) => mountPad(host, { svg: request.svg, theme: theme() }))
      .then((p) => {
        if (gone) p.destroy()
        else pad = p
      })
      .catch((e) => (error = t('pad.cannot_open', { error: message(e) })))
      .finally(() => (loading = false))
    return () => {
      gone = true
      watch.disconnect()
      pad?.destroy()
    }
  })

  async function save() {
    if (saving || !pad) return
    saving = true
    error = ''
    try {
      const svg = await pad.svg()
      if (!svg) {
        error = t('pad.nothing')
        return
      }
      await request.save(svg)
      onclose()
    } catch (e) {
      error = message(e)
    } finally {
      saving = false
    }
  }

  async function cancel() {
    if (pad?.changed() && !(await confirmDialog({ title: t('pad.discard.title'), message: t('pad.discard.message'), confirm: t('edit.discard'), danger: true }))) {
      return
    }
    onclose()
  }

  // Ctrl+S saves (Excalidraw would offer a file); the other keys are
  // Excalidraw's, and stop here so the app's shortcuts do not run.
  function keysFirst(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      e.stopPropagation()
      save()
    }
  }
</script>

<div
  class="pad"
  role="dialog"
  aria-modal="true"
  aria-label={request.svg ? t('pad.edit') : t('pad.new')}
  tabindex="-1"
  onkeydowncapture={keysFirst}
  onkeydown={(e) => e.stopPropagation()}
>
  <div class="bar">
    <strong>{request.svg ? t('pad.edit') : t('pad.new')}</strong>
    <span class="spacer"></span>
    {#if error}<span class="error" role="alert">{error}</span>{/if}
    <IconButton kind="danger" icon={X} label={t('common.cancel')} onclick={cancel} />
    <IconButton kind="primary" icon={saving ? LoaderCircle : Save} busy={saving} label={t('edit.save')} onclick={save} disabled={saving || loading || !pad} />
  </div>
  <div class="area">
    <!-- React owns this element: nothing of Svelte's inside it. -->
    <div class="host" bind:this={host}></div>
    {#if loading}<p class="muted loading">{t('pad.opening')}</p>{/if}
  </div>
</div>

<style>
  .pad {
    position: fixed;
    inset: 0;
    z-index: 15; /* above the app and search, under dialogs (20) and notices */
    display: flex;
    flex-direction: column;
    /* clear of the phone's system bars, as the app's other overlays */
    padding: var(--safe-top, 0px) var(--safe-right, 0px) var(--safe-bottom, 0px) var(--safe-left, 0px);
    background: var(--bg-alt);
    outline: none;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.4rem 0.75rem;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
  }
  .spacer {
    flex: 1;
  }
  .error {
    color: var(--danger);
    font-size: 0.85em;
  }
  .area {
    position: relative;
    flex: 1;
    min-height: 0;
  }
  .host {
    position: absolute;
    inset: 0;
    z-index: 0;
  }
  .loading {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    margin: 0;
  }
  :global(html.mobile) .bar {
    padding: 0.35rem 0.4rem;
  }
</style>
