<script lang="ts">
  // An attachment popped out of the text into a window of its own (decision
  // 0063): the viewer the text shows (Go renders the file's shortcode), in a
  // floating window the user can move beside the item, larger. Escape closes
  // it. The viewer's frame names the file and opens it in its program; a
  // file the app has no viewer for gets a header with that button instead.
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import { Window } from '@wailsio/runtime'
  import FileIcon from '../components/FileIcon.svelte'
  import IconButton from '../components/IconButton.svelte'
  import Markdown from '../components/Markdown.svelte'
  import { ItemService, message, type FileView } from '../lib/api'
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
    <header class="row">
      <FileIcon mime={view.mime} name={view.filename} />
      <h1>{view.filename}</h1>
      <span class="spacer"></span>
      {#if canOpen}<IconButton icon={ExternalLink} label="Open in its default program" onclick={open} />{/if}
    </header>
    <p class="muted">Life cannot show this kind of file{canOpen ? ': open it in its default program.' : '.'}</p>
    <span class="spacer"></span>
    <footer class="muted small">Esc closes</footer>
  {:else if view}
    <div class="body">
      <Markdown html={view.html} />
    </div>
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
  /* The viewer fills the window: every box between the window and the
     viewer stretches, so the viewer's height=100% (FileView) is the
     window's, and the frame's body scrolls what is longer. */
  .body > :global(.markdown),
  .body :global(.life-embed),
  .body :global(.life-embed > div),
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
  /* Pictures and videos take no height: they fit the window both ways. */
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
