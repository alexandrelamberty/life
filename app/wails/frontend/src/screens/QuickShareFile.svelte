<script lang="ts">
  // A file of a share popped out of Files into a window of its own
  // (decision 0076), as QuickFile does an attachment: the viewer fills the
  // window, its frame's status bar opens, saves and prints the file
  // (decision 0085), Escape closes it.
  import { t } from '../lib/i18n.svelte'
  import { Window } from '@wailsio/runtime'
  import type { Component } from 'svelte'
  import EmbedFrame from '../components/embeds/EmbedFrame.svelte'
  import { FileService, UI, message, type FileEntry } from '../lib/api'
  import type { Embed } from '../lib/embeds/embed'
  import { viewers } from '../lib/embeds/viewers'
  import { fileEmbed } from '../lib/files'
  import { app } from '../lib/state.svelte'

  let { share, path }: { share: string; path: string } = $props()

  let entry: FileEntry | null = $state(null)
  let error = $state('')
  let Viewer: Component<{ embed: Embed }> | null = $state(null)

  $effect(() => {
    const want = share + '/' + path
    FileService.Stat(share, path)
      .then(async (e) => {
        if (want !== share + '/' + path || !e) return
        entry = e
        error = ''
        document.title = `${e.name} — Life`
        Viewer = e.viewer in viewers ? (await viewers[e.viewer]()).default : null
      })
      .catch((e) => (error = message(e)))
  })

  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  let embed = $derived(
    entry ? { ...fileEmbed(share, entry, { height: '100%' }), open: canOpen ? open : undefined, save: () => UI.SaveShareFile(share, path) } : null,
  )

  async function open() {
    try {
      await FileService.Open(share, path)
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
  {:else if entry && embed && Viewer}
    <div class="body"><Viewer {embed} /></div>
  {:else if entry && embed}
    <div class="body">
      <EmbedFrame {embed}>
        <p class="muted none">{canOpen ? t('file.cannot_show.open') : t('file.cannot_show')}</p>
      </EmbedFrame>
    </div>
  {/if}
</div>

