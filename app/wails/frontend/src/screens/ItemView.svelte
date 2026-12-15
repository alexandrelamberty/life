<script lang="ts">
  // An item: its rendered text, with properties, attachments and links in a
  // column beside it, or in a "Details" sheet on the phone. While it is
  // edited (edit names the buffer), the editor takes the text's place and
  // the column stays (decision 0036).
  import Attachments from '../components/Attachments.svelte'
  import Edit from './Edit.svelte'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import FilePenLine from '@lucide/svelte/icons/file-pen-line'
  import FolderKanban from '@lucide/svelte/icons/folder-kanban'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Globe from '@lucide/svelte/icons/globe'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import PanelRightOpen from '@lucide/svelte/icons/panel-right-open'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash from '@lucide/svelte/icons/trash'
  import Presentation from '@lucide/svelte/icons/presentation'
  import IconButton from '../components/IconButton.svelte'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import Properties from '../components/Properties.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Sheet from '../components/Sheet.svelte'
  import Splitter from '../components/Splitter.svelte'
  import { ItemService, message, type Item } from '../lib/api'
  import { href, itemHref } from '../lib/route'
  import { app, attempt, confirmDialog, go, openDraft } from '../lib/state.svelte'
  import { openBoard } from '../lib/boards'

  let { id, edit = '' }: { id: string; edit?: string } = $props()

  let item: Item | null = $state(null)
  let html = $state('')
  let error = $state('')
  let external = $state(false)
  let details = $state(false)
  // The column beside the text on the desktop, unless hidden (decision 0060).
  let detailsShown = $derived(!app.mobile && !app.hiddenPanels.details)
  let detailsWidth = $derived(app.columnWidths['item.details'])
  let aside: HTMLElement | undefined = $state()
  let canExternal = $derived(app.settings?.platform?.external_editor ?? true)

  $effect(() => {
    void app.version
    const want = id
    Promise.all([ItemService.Get(want), ItemService.Render(want)])
      .then(([it, r]) => {
        if (want !== id) return
        item = it
        html = r?.html ?? ''
        error = ''
      })
      .catch((e) => {
        if (want === id) (item = null), (error = message(e))
      })
  })

  /** tick ticks or unticks a task-list box of the text (decision 0054); the page reloads with the saved text. */
  async function tick(n: number, checked: boolean) {
    if (!item) return
    try {
      item = await ItemService.SetTask(item.id, item.updated, n, checked)
    } catch (e) {
      app.changed() // read it again: it changed since it was shown
      throw e
    }
  }

  async function editExternal() {
    external = true
    try {
      const res = await ItemService.OpenExternal(id)
      if (res?.outcome === 'invalid') app.notify(res.error ?? 'invalid', true)
      else if (res?.outcome === 'saved') app.notify(res.merged ? 'Saved, merged with a change made elsewhere' : 'Saved')
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      external = false
    }
  }

  /** The project an idea was promoted to, or ''. */
  let promotedTo = $derived.by(() => {
    const it: Item | null = item
    if (it?.type !== 'idea') return ''
    return it.fields?.find((f) => f.name === 'promoted_to')?.value ?? ''
  })

  async function promote() {
    if (!item) return
    const p = await attempt(ItemService.Promote(item.id), 'Project created from the idea')
    if (p) go(itemHref('project', p.id))
  }

  /** Marks the item for the website, or takes the mark off (decision 0042). */
  async function togglePublish() {
    if (!item) return
    const on = !item.published
    const it = await attempt(ItemService.Publish(item.id, on), on ? 'Published: on the website at the next life site build' : 'Taken off the website')
    if (it) item = it
  }

  async function remove() {
    if (!item) return
    if (!(await confirmDialog({ title: `Delete “${item.title}”?`, message: 'It is deleted on every device at the next sync.', confirm: 'Delete', danger: true }))) return
    if ((await attempt(ItemService.Delete(item.id), 'Deleted')) !== undefined) go(href('items', item.type))
  }
</script>

{#if error}
  <div class="screen"><p class="error">{error}</p></div>
{:else if item}
  <div class="view" class:nodetails={!detailsShown} style:--details-w={detailsWidth ? `${detailsWidth}px` : null}>
    {#if edit}
      {#key edit}<Edit id={edit} embedded panels={['list', 'details']} />{/key}
    {:else}
    <article class="screen">
      <div class="toolbar">
        <Properties {item} onchange={(it) => (item = it)} placement="top" />
        <span class="spacer"></span>
        {#if item.board}
          <IconButton kind="primary" icon={Presentation} label="Open the whiteboard: draw, place files" onclick={() => attempt(openBoard(id))} />
        {/if}
        {#if item.type === 'idea'}
          {#if promotedTo}
            <IconButton icon={FolderKanban} label="Open project: the project made from this idea" onclick={() => go(itemHref('project', promotedTo))} />
          {:else}
            <IconButton icon={FolderPlus} label="Promote to project: create a project from this idea and link both" onclick={promote} />
          {/if}
        {/if}
        <IconButton
          icon={Globe}
          label={item.published ? 'Published on the website: click to take it off' : 'Publish on the website (life site build)'}
          pressed={item.published}
          onclick={togglePublish}
        />
        {#if canExternal}
          <IconButton
            icon={external ? LoaderCircle : ExternalLink}
            label={external ? 'Editing in the external editor…' : 'Edit in the external editor (app.editor)'}
            onclick={editExternal}
            disabled={external}
            busy={external}
          />
        {/if}
        {#if app.mobile}<IconButton icon={PanelRightOpen} label="Details" onclick={() => (details = true)} />{/if}
        <IconButton
          kind={item.board ? undefined : 'primary'}
          icon={item.editing ? FilePenLine : Pencil}
          label={item.editing ? 'Continue editing' : 'Edit'}
          onclick={() => openDraft(ItemService.Edit(id))}
        />
        {#if !app.mobile}<IconButton kind="danger" icon={Trash} label="Delete" onclick={remove} />{/if}
        <PanelToggles panels={['list', 'details']} />
      </div>
      {#if item.editing}
        <p class="muted">An edit of this item is in progress; its text is kept until it is saved or discarded.</p>
      {/if}
      <div class="title">
        {#if item.pinned}<span class="chip">pinned</span>{/if}
        {#if item.archived}<span class="chip">archived</span>{/if}
        {#if item.published}<span class="chip">published</span>{/if}
        <h1>{item.title}</h1>
      </div>
      {#if html.trim()}<Markdown {html} runItem={item.id} {tick} />{:else}<p class="muted">No text.</p>{/if}
    </article>
    {/if}
    {#if detailsShown}
      <!-- in the grid, not the column: the column scrolls -->
      <Splitter column="item.details" label="Resize the details" gridColumn="2" target={aside} />
      <aside bind:this={aside}>
        <Properties {item} onchange={(it) => (item = it)} />
        <hr />
        <Attachments itemId={item.id} />
        <hr />
        <Links refId={item.id} outgoing editable />
      </aside>
    {/if}
  </div>
  {#if app.mobile && details}
    <Sheet title="Details" onclose={() => (details = false)}>
      <Properties {item} onchange={(it) => (item = it)} />
      <hr />
      <Attachments itemId={item.id} />
      <hr />
      <Links refId={item.id} outgoing editable />
      <hr />
      <button class="danger" onclick={remove}>Delete</button>
    </Sheet>
  {/if}
{/if}

<style>
  .view {
    position: relative;
    display: grid;
    grid-template-columns: 1fr var(--details-w, 17rem);
    /* One row the height of the pane: the text, the editor and the column scroll inside it. */
    grid-template-rows: minmax(0, 1fr);
    height: 100%;
  }
  .view.nodetails {
    grid-template-columns: 1fr;
  }
  aside {
    border-left: 1px solid var(--border);
    padding: 1rem;
    overflow-y: auto;
    background: var(--bg-alt);
  }
  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 1rem 0;
  }
  article {
    max-width: 52rem;
  }
  /* Type, notebook and status share the toolbar's row. */
  .toolbar > :global(.top) {
    margin: 0;
  }
  .title {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  .title .chip {
    flex: none;
  }
  .title h1 {
    margin: 0;
  }

  /* Wide screens (1920×1080): the text takes the full width, the properties pane grows. */
  @media (min-width: 1600px) {
    .view {
      grid-template-columns: 1fr var(--details-w, 22rem);
    }
    .view.nodetails {
      grid-template-columns: 1fr;
    }
    article {
      max-width: none;
    }
  }
  :global(html.mobile) .view {
    grid-template-columns: 1fr;
  }
</style>
