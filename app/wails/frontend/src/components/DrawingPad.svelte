<script lang="ts">
  // The drawing pad (decisions 0059, 0088): Excalidraw over the whole
  // window, its own tools (pen with pressure, shapes, arrows, text, the
  // eraser), and Cancel and Save here. Saving writes one SVG that shows the
  // drawing and carries its scene, so it opens here again; an old sketch
  // opens as freehand lines and is saved as a drawing. A whiteboard
  // (decision 0089) adds its files: Add file attaches files to the board's
  // note and places them, pictures as previews and the rest as cards; Files
  // places one already attached; Card / preview switches the selected ones;
  // a click on a file's link shows it over the board.
  import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right'
  import Files from '@lucide/svelte/icons/files'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Save from '@lucide/svelte/icons/save'
  import X from '@lucide/svelte/icons/x'
  import { onMount } from 'svelte'
  import FileIcon from './FileIcon.svelte'
  import IconButton from './IconButton.svelte'
  import Markdown from './Markdown.svelte'
  import { ItemService, message, type FileView } from '../lib/api'
  import { fileBase64, humanSize, MAX_ATTACHMENT } from '../lib/attach'
  import { placement, type BoardFile } from '../lib/boardcard'
  import type { Pad } from '../lib/excalidraw'
  import type { SketchRequest } from '../lib/sketchpad.svelte'
  import { app, confirmDialog } from '../lib/state.svelte'

  let { request, onclose }: { request: SketchRequest; onclose: () => void } = $props()

  let host: HTMLDivElement
  let pad: Pad | null = $state.raw(null)
  let loading = $state(true)
  let saving = $state(false)
  let error = $state('')

  // A whiteboard's files: its note's attachments but the board's picture.
  // svelte-ignore state_referenced_locally
  const board = request.board
  let files: BoardFile[] = $state([])
  let adding = $state(false)
  let listing = $state(false)
  let input: HTMLInputElement | undefined = $state()
  let viewing: FileView | null = $state(null)
  let viewError = $state('')

  async function loadFiles() {
    if (!board) return
    const list = (await ItemService.Attachments(board.id)) ?? []
    files = list.filter((a) => a.filename !== 'board.svg').map((a) => ({ id: a.id, name: a.filename, size: a.size, mime: a.mime }))
  }

  /** addFiles attaches the chosen files to the board's note and places each. */
  async function addFiles(list: FileList | null) {
    if (!board || !pad || !list?.length) return
    const big = [...list].filter((f) => f.size > MAX_ATTACHMENT).map((f) => f.name)
    if (big.length) return app.notify(`Larger than ${humanSize(MAX_ATTACHMENT)}, not attached: ${big.join(', ')}`, true)
    adding = true
    try {
      for (const f of list) {
        const a = await ItemService.AttachData(board.id, f.name, await fileBase64(f), false)
        if (!a) continue
        const bf = { id: a.id, name: a.filename, size: a.size, mime: a.mime }
        files = [...files, bf]
        await pad.place(bf, placement(bf))
      }
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      adding = false
      if (input) input.value = ''
    }
  }

  async function placeFile(f: BoardFile) {
    listing = false
    try {
      await pad?.place(f, placement(f))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function switchSelected() {
    if (!pad) return
    try {
      const n = await pad.switchSelected(new Map(files.map((f) => [f.id, f])))
      if (!n) app.notify(pad.selectedFiles().length ? 'Only pictures show as previews; other files stay cards.' : 'Select a file on the board first.')
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function openFile(id: string) {
    viewError = ''
    try {
      viewing = await ItemService.FileView(id)
    } catch (e) {
      viewing = null
      viewError = message(e)
    }
  }

  const theme = () => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

  onMount(() => {
    let gone = false
    // The theme follows the app's while the pad is open.
    const watch = new MutationObserver(() => pad?.setTheme(theme()))
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    import('../lib/excalidraw')
      .then(({ mountPad }) => mountPad(host, { svg: request.svg, theme: theme(), onOpenFile: board ? openFile : undefined }))
      .then((p) => {
        if (gone) p.destroy()
        else pad = p
      })
      .catch((e) => (error = 'Cannot open the drawing: ' + message(e)))
      .finally(() => (loading = false))
    loadFiles().catch((e) => app.notify(message(e), true))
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
        error = 'Nothing drawn yet.'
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
    if (pad?.changed() && !(await confirmDialog({ title: 'Discard the drawing?', message: 'What you drew since it opened is lost.', confirm: 'Discard', danger: true }))) {
      return
    }
    onclose()
  }

  // Ctrl+S saves (Excalidraw would offer a file); the other keys are
  // Excalidraw's, and stop here so the app's shortcuts do not run.
  function keysFirst(e: KeyboardEvent) {
    if ((viewing || viewError) && e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      viewing = null
      viewError = ''
      return
    }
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
  aria-label={board ? 'Whiteboard' : request.svg ? 'Edit the drawing' : 'New drawing'}
  tabindex="-1"
  onkeydowncapture={keysFirst}
  onkeydown={(e) => e.stopPropagation()}
>
  <div class="bar">
    <strong>{board ? 'Whiteboard' : request.svg ? 'Edit the drawing' : 'New drawing'}</strong>
    {#if board}
      <input bind:this={input} type="file" multiple hidden onchange={(e) => addFiles(e.currentTarget.files)} />
      <IconButton icon={adding ? LoaderCircle : Paperclip} busy={adding} label="Add files: attached to the whiteboard and placed on it" onclick={() => input?.click()} disabled={adding || !pad} />
      <span class="menu">
        <IconButton icon={Files} label="The whiteboard's files: place one" pressed={listing} onclick={() => (listing = !listing)} disabled={!pad} />
        {#if listing}
          <div class="list" role="menu">
            {#each files as f (f.id)}
              <button role="menuitem" onclick={() => placeFile(f)}><FileIcon mime={f.mime} name={f.name} /><span class="name">{f.name}</span><span class="muted">{humanSize(f.size)}</span></button>
            {:else}
              <p class="muted">No files yet: Add files attaches them.</p>
            {/each}
          </div>
        {/if}
      </span>
      <IconButton icon={ArrowLeftRight} label="Card or preview: switch the selected files" onclick={switchSelected} disabled={!pad} />
    {/if}
    <span class="spacer"></span>
    {#if error}<span class="error" role="alert">{error}</span>{/if}
    <IconButton kind="danger" icon={X} label="Cancel" onclick={cancel} />
    <IconButton kind="primary" icon={saving ? LoaderCircle : Save} busy={saving} label="Save (Ctrl+S)" onclick={save} disabled={saving || loading || !pad} />
  </div>
  <div class="area">
    <!-- React owns this element: nothing of Svelte's inside it. -->
    <div class="host" bind:this={host}></div>
    {#if loading}<p class="muted loading">Opening the drawing pad…</p>{/if}
    {#if viewing || viewError}
      <div class="viewer" role="dialog" aria-label={viewing?.filename ?? 'File'}>
        <div class="viewbar">
          {#if viewing}<FileIcon mime={viewing.mime} name={viewing.filename} /><strong class="name">{viewing.filename}</strong>{/if}
          <span class="spacer"></span>
          <IconButton icon={X} label="Close (Escape)" onclick={() => ((viewing = null), (viewError = ''))} />
        </div>
        <div class="viewbody">
          {#if viewError}<p class="error">{viewError}</p>{:else if viewing?.viewer === 'file'}<p class="muted">No viewer for this file here.</p>{:else if viewing}<Markdown html={viewing.html} />{/if}
        </div>
      </div>
    {/if}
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
    z-index: 0; /* Excalidraw's popups stay under the file viewer */
  }
  .menu {
    position: relative;
  }
  .list {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 2;
    width: min(22rem, 80vw);
    max-height: 50vh;
    overflow: auto;
    padding: 0.3rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    box-shadow: var(--shadow);
  }
  .list button {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: 100%;
    padding: 0.4rem 0.5rem;
    border: 0;
    border-radius: var(--radius);
    background: none;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  .list button:hover {
    background: var(--bg-alt);
  }
  .list .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .list p {
    margin: 0.4rem 0.5rem;
  }
  .viewer {
    position: absolute;
    inset: 2rem;
    z-index: 5;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    box-shadow: var(--shadow);
  }
  .viewbar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.35rem 0.5rem 0.35rem 0.75rem;
    border-bottom: 1px solid var(--border);
  }
  .viewbody {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 0.75rem;
  }
  :global(html.mobile) .viewer {
    inset: 0.5rem;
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
