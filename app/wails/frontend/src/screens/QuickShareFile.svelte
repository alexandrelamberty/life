<script lang="ts">
  // A file of a share popped out of Files into a window of its own
  // (decision 0076), as QuickFile does an attachment: the viewer fills the
  // window, Escape closes it.
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import { Window } from '@wailsio/runtime'
  import type { Component } from 'svelte'
  import FileIcon from '../components/FileIcon.svelte'
  import IconButton from '../components/IconButton.svelte'
  import { FileService, message, type FileEntry } from '../lib/api'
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
  let embed = $derived(entry ? { ...fileEmbed(share, entry, { height: '100%' }), open: canOpen ? open : undefined } : null)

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
    <footer class="muted small">{share}: {entry.path} · Esc closes</footer>
  {:else if entry}
    <header class="row">
      <FileIcon mime={entry.mime} name={entry.name} />
      <h1>{entry.name}</h1>
      <span class="spacer"></span>
      {#if canOpen}<IconButton icon={ExternalLink} label="Open in its default program" onclick={open} />{/if}
    </header>
    <p class="muted">Life cannot show this kind of file{canOpen ? ': open it in its default program.' : '.'}</p>
    <span class="spacer"></span>
    <footer class="muted small">Esc closes</footer>
  {/if}
</div>

<style>
  .quick-file {
    height: 100%;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    background: var(--panel);
  }
  header {
    flex-wrap: nowrap;
    border-bottom: 1px solid var(--border);
    padding-bottom: 0.5rem;
  }
  h1 {
    font-size: 1.1rem;
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  .body :global(figure.frame) {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    margin: 0;
  }
  .body :global(figure.frame > .body) {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .body :global(figure.frame > .body > .pic),
  .body :global(figure.frame > .body > div:has(> video)) {
    height: 100%;
  }
  .body :global(.pic img),
  .body :global(video) {
    width: 100%;
    height: 100%;
    max-width: none;
    object-fit: contain;
  }
  .spacer {
    flex: 1;
  }
  .small {
    font-size: 0.8em;
  }
  p {
    margin: 0;
  }
</style>
