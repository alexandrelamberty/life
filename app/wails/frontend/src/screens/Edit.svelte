<script lang="ts">
  // Editing in the app (decision 0031): the whole object as Life Markdown,
  // kept in the edit buffer as you type, saved on Ctrl+S. A change made
  // elsewhere meanwhile is merged on save, as with the CLI.
  import { onDestroy } from 'svelte'
  import Editor from '../components/Editor.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PlainEditor from '../components/PlainEditor.svelte'
  import { ItemService, UI, message, type Draft, type SubmitResult } from '../lib/api'
  import { humanSize, MAX_ATTACHMENT, toBase64, tooLarge } from '../lib/attach'
  import { debounce } from '../lib/debounce'
  import { itemHref, itemTypes, routeFor } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  let { id }: { id: string } = $props()

  let draft: Draft | null = $state(null)
  let loadError = $state('')
  let text = $state('')
  let preview = $state('')
  // The phone has room for one pane: the text, or the preview instead of it.
  let showPreview = $state(!app.mobile)
  let invalid: SubmitResult | null = $state(null)
  let saving = $state(false)
  let dirty = false
  let editor: { insert(refs: string[]): void; set(text: string): void } | undefined = $state()
  let attaching = $state(false)

  $effect(() => {
    const want = id
    draft = null
    loadError = ''
    ItemService.Draft(want)
      .then((d) => {
        if (want !== id || !d) return
        draft = d
        text = d.content
        renderPreview(d.content)
      })
      .catch((e) => (loadError = message(e)))
  })

  const keep = debounce((t: string) => {
    if (!draft) return
    ItemService.Keep(draft.id, t).catch((e) => app.notify(message(e), true))
    dirty = false
  }, 800)

  const renderPreview = debounce(async (t: string) => {
    try {
      preview = (await ItemService.Preview(t))?.html ?? ''
    } catch {
      // a preview that fails keeps the last one
    }
  }, 250)

  function change(t: string) {
    text = t
    dirty = true
    invalid = null
    keep(t)
    if (showPreview) renderPreview(t)
  }

  onDestroy(() => {
    if (dirty && draft) ItemService.Keep(draft.id, text)
  })

  /** Where the object opens: the view it was edited from. */
  function target(objId: string): string | null {
    if (!draft) return null
    const kind = (draft.kind as string) || (draft.type as string)
    if ((itemTypes as readonly string[]).includes(kind)) return itemHref(kind, objId, app.editFrom)
    return routeFor(kind, objId)
  }

  function leave(objId: string) {
    const to = target(objId)
    if (to && !draft?.new) go(to)
    else history.back()
  }

  async function save() {
    if (!draft || saving) return
    saving = true
    try {
      dirty = false
      const res = await ItemService.Submit(draft.id, text)
      if (!res) return
      switch (res.outcome) {
        case 'invalid':
          invalid = res
          return
        case 'saved': {
          app.changed()
          let note = 'Saved'
          if (res.merged) note += ', merged with a change made elsewhere'
          if (res.conflicts?.length) note += `; conflicting: ${res.conflicts.join(', ')} (your version kept, see Conflicts)`
          if (res.conflict_copy) note += '; a conflict copy was made'
          app.notify(note, !!(res.conflicts?.length || res.conflict_copy))
          const to = target(res.id)
          if (to) go(to)
          else history.back()
          return
        }
        case 'aborted':
          app.notify('Empty text: nothing saved')
          leave(res.id)
          return
        default:
          app.notify('No changes')
          leave(res.id)
      }
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      saving = false
    }
  }

  async function discard() {
    if (!draft) return
    if (draft.changed || text !== draft.content) {
      if (!confirm('Discard your changes?')) return
    }
    try {
      dirty = false
      await ItemService.Discard(draft.id)
      app.changed()
      leave(draft.id)
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  /** Why the draft cannot take attachments, or '' when it can. */
  function noAttach(d: Draft): string {
    if (d.kind) return `Attachments belong to notes, tasks and other items, not to a ${d.kind}`
    if (d.new) return 'Save the new item first, then attach files to it'
    return ''
  }

  /**
   * attach stores files pasted or dropped into the editor. References are
   * inserted by the editor, not added to the saved body: the edit stays the
   * only change to the text.
   */
  async function attach(files: File[]): Promise<string[]> {
    if (!draft) return []
    const why = noAttach(draft)
    if (why) {
      app.notify(why, true)
      return []
    }
    const big = tooLarge(files)
    if (big.length) {
      app.notify(`Larger than ${humanSize(MAX_ATTACHMENT)}, not attached: ${big.join(', ')}`, true)
      return []
    }
    attaching = true
    const refs: string[] = []
    try {
      for (const f of files) {
        const data = toBase64(new Uint8Array(await f.arrayBuffer()))
        const a = await ItemService.AttachData(draft.id, f.name, data, false)
        if (a) refs.push(a.reference)
      }
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      attaching = false
    }
    if (refs.length) app.changed()
    return refs
  }

  async function attachFromDialog() {
    if (!draft) return
    const why = noAttach(draft)
    if (why) return app.notify(why, true)
    attaching = true
    try {
      const list = await UI.AttachFiles(draft.id, false)
      if (list?.length) {
        editor?.insert(list.map((a) => a.reference))
        app.changed()
      }
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      attaching = false
    }
  }

  function togglePreview() {
    showPreview = !showPreview
    if (showPreview) renderPreview(text)
  }
</script>

<div class="edit">
  <div class="toolbar">
    <h1>{draft?.new ? 'New' : 'Edit'} {draft?.kind || draft?.type || ''}</h1>
    {#if draft?.changed}<span class="chip" title="Recovered from an earlier session">unsaved text</span>{/if}
    <span class="spacer"></span>
    {#if draft && !draft.kind && !app.mobile}
      <button
        onclick={attachFromDialog}
        disabled={attaching || draft.new}
        title={draft.new ? noAttach(draft) : 'Or paste or drop files into the text'}
      >
        {attaching ? 'Attaching…' : 'Attach file…'}
      </button>
    {/if}
    {#if app.mobile}
      <button onclick={togglePreview}>{showPreview ? 'Text' : 'Preview'}</button>
    {:else}
      <button onclick={togglePreview}>{showPreview ? 'Hide' : 'Show'} preview</button>
    {/if}
    <button class="danger" onclick={discard} disabled={!draft}>Discard</button>
    <button class="primary" onclick={save} disabled={!draft || saving} title="Ctrl+S">Save</button>
  </div>
  {#if loadError}
    <p class="error">{loadError}</p>
  {:else if draft}
    {#if invalid}
      <p class="error" role="alert">{invalid.error}</p>
    {/if}
    <div class="panes" class:single={!showPreview} class:previewing={showPreview}>
      {#key draft.id}
        {#if app.mobile}
          <!-- attaching to a new item is refused by attach with the reason -->
          <PlainEditor bind:this={editor} value={draft.content} onchange={change} onsave={save} autofocus={false} {attach} />
        {:else}
          <Editor bind:this={editor} value={draft.content} onchange={change} onsave={save} {attach} />
        {/if}
      {/key}
      {#if showPreview}
        <div class="preview"><Markdown html={preview} /></div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .edit {
    height: 100%;
    display: flex;
    flex-direction: column;
    padding: 1rem 1.5rem;
  }
  .panes {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
  }
  .panes.single {
    grid-template-columns: 1fr;
  }
  .preview {
    overflow: auto;
    padding: 0 0.5rem;
  }
  p.error {
    margin: 0 0 0.5rem;
  }
  :global(html.mobile) .edit {
    padding: 0.6rem 0.6rem 0.4rem;
  }
  :global(html.mobile) .edit .toolbar {
    margin-bottom: 0.5rem;
    flex-wrap: nowrap;
  }
  :global(html.mobile) .edit .toolbar h1 {
    min-width: 0;
    font-size: 1.05rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  :global(html.mobile) .panes {
    grid-template-columns: 1fr;
  }
  /* The text stays mounted (its undo and cursor) while the preview shows. */
  :global(html.mobile) .panes.previewing > :global(:first-child) {
    display: none;
  }
</style>
