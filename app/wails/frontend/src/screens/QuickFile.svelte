<script lang="ts">
  // An attachment popped out of the text into a window of its own (decision
  // 0063): the viewer the text shows (Go renders the file's shortcode), in a
  // floating window the user can move beside the item, larger. Escape closes
  // it. The viewer fills the window; its frame's status bar names the file
  // and opens, saves and prints it (decision 0085). A file the app has no
  // viewer for gets the same frame around a note.
  import { t } from '../lib/i18n.svelte'
  import { Window } from '@wailsio/runtime'
  import EmbedFrame from '../components/embeds/EmbedFrame.svelte'
  import Markdown from '../components/Markdown.svelte'
  import { ItemService, message, type FileView } from '../lib/api'
  import { attachmentSrc } from '../lib/embeds/embed'
  import { app } from '../lib/state.svelte'

  let { id }: { id: string } = $props()

  let view: FileView | null = $state(null)
  let error = $state('')

  $effect(() => {
    void app.version
    const want = id
    ItemService.FileView(want)
      .then((v) => {
        if (want !== id) return
        view = v
        error = ''
        if (v) document.title = `${v.filename} — Life`
      })
      .catch((e) => {
        if (want === id) (view = null), (error = message(e))
      })
  })

  // The phone opens no other program (decision 0034); this window is the desktop's only.
  let canOpen = $derived(app.settings?.platform?.open_files ?? true)

  async function open() {
    try {
      await ItemService.OpenAttachment(id)
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key !== 'Escape' || app.confirm) return
    e.preventDefault()
    Window.Close().catch(() => {})
  }
</script>

<svelte:window onkeydown={keys} />

<div class="quick-file">
  {#if error}
    <p class="error">{error}</p>
  {:else if view?.viewer === 'file'}
    <div class="body">
      <EmbedFrame
        embed={{ kind: 'file', id: view.id, mime: view.mime, args: {}, name: view.filename, size: 0, src: attachmentSrc(view.id), open }}
      >
        <p class="muted none">{canOpen ? t('file.cannot_show.open') : t('file.cannot_show')}</p>
      </EmbedFrame>
    </div>
  {:else if view}
    <div class="body">
      <Markdown html={view.html} />
    </div>
  {/if}
</div>

