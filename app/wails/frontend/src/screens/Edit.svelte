<script lang="ts">
  // Editing in the app (decision 0031): the whole object as Life Markdown,
  // kept in the edit buffer as you type, saved on Ctrl+S. A change made
  // elsewhere meanwhile is merged on save, as with the CLI.
  // An item is edited in the list of its type (embedded), its body alone:
  // the frontmatter stays as it was, behind "Metadata", and the title has
  // its own field (decision 0036). Events, tasks, journal entries and
  // contacts are edited as the whole text on their own page.
  import { onDestroy } from 'svelte'
  import Editor from '../components/Editor.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PlainEditor from '../components/PlainEditor.svelte'
  import { ItemService, UI, message, type Draft, type SubmitResult } from '../lib/api'
  import { humanSize, MAX_ATTACHMENT, toBase64, tooLarge } from '../lib/attach'
  import { debounce } from '../lib/debounce'
  import { join, setTitle, split, titleOf } from '../lib/frontmatter'
  import { itemHref, itemTypes, routeFor } from '../lib/route'
  import { app, draftHref, go } from '../lib/state.svelte'

  let { id, embedded = false }: { id: string; embedded?: boolean } = $props()

  let draft: Draft | null = $state(null)
  let loadError = $state('')
  let text = $state('')
  let preview = $state('')
  // An item's frontmatter, kept byte for byte, and its body; for other
  // kinds (or text without frontmatter) meta is '' and body the whole text.
  let meta = $state('')
  let body = $state('')
  let hidden = $state(false)
  let showMeta = $state(false)
  let title = $derived(titleOf(meta))

  // Markdown, side by side, or the rendered text. The phone has room for
  // one pane: the text, or the preview instead of it.
  type View = 'markdown' | 'split' | 'preview'
  const viewKey = 'life.editor.view'
  let view: View = $state(app.mobile ? 'markdown' : storedView())
  let showPreview = $derived(view !== 'markdown')

  function storedView(): View {
    try {
      const v = localStorage.getItem(viewKey)
      if (v === 'markdown' || v === 'split' || v === 'preview') return v
    } catch {
      // no storage: the default
    }
    return 'split'
  }

  function setView(v: View) {
    view = v
    if (!app.mobile) {
      try {
        localStorage.setItem(viewKey, v)
      } catch {
        // not remembered
      }
    }
    if (v !== 'markdown') renderPreview(text)
  }
  let invalid: SubmitResult | null = $state(null)
  let saving = $state(false)
  let dirty = false
  let editor: { insert(refs: string[]): void; set(text: string): void } | undefined = $state()
  let metaEditor: { set(text: string): void } | undefined = $state()
  let attaching = $state(false)

  $effect(() => {
    const want = id
    draft = null
    loadError = ''
    ItemService.Draft(want)
      .then((d) => {
        if (want !== id || !d) return
        // An item's edit opened on the edit page (a link from Today, an
        // older link): edit it in its list instead.
        if (!embedded && !d.kind && d.type) return void location.replace(draftHref(d, app.editFrom))
        const parts = d.kind ? { meta: '', body: d.content } : split(d.content)
        meta = parts.meta
        body = parts.body
        hidden = parts.meta !== ''
        showMeta = false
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

  /** update stores the text after the body, the frontmatter or the title changed. */
  function update() {
    text = hidden ? join({ meta, body }) : body
    dirty = true
    invalid = null
    keep(text)
    if (showPreview) renderPreview(text)
  }

  function change(t: string) {
    body = t
    update()
  }

  function changeMeta(m: string) {
    meta = m
    update()
  }

  function changeTitle(t: string) {
    meta = setTitle(meta, t)
    metaEditor?.set(meta)
    update()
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
          // An error in the body is rare: show the frontmatter it is most likely in.
          if (hidden && res.field !== 'body') showMeta = true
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

  // While an item is edited, the Attachments panel beside it can insert at the cursor.
  $effect(() => {
    const d = draft
    const ed = editor
    if (!embedded || !d || d.kind || d.new || !ed) return
    const target = { id: d.id, insert: (refs: string[]) => ed.insert(refs) }
    app.editor = target
    return () => {
      if (app.editor === target) app.editor = null
    }
  })

  const views: [View, string][] = [
    ['markdown', 'Markdown'],
    ['split', 'Split'],
    ['preview', 'Preview'],
  ]
</script>

<div class="edit" class:embedded>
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
    {#if hidden}
      <button onclick={() => (showMeta = !showMeta)} aria-pressed={showMeta} title="The frontmatter (YAML) of the item">
        Metadata
      </button>
    {/if}
    {#if app.mobile}
      <button onclick={() => setView(view === 'markdown' ? 'preview' : 'markdown')}>{showPreview ? 'Text' : 'Preview'}</button>
    {:else}
      <div class="views" role="group" aria-label="View">
        {#each views as [v, label] (v)}
          <button class:active={view === v} aria-pressed={view === v} onclick={() => setView(v)}>{label}</button>
        {/each}
      </div>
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
    {#if hidden}
      <input
        class="title"
        value={title}
        oninput={(e) => changeTitle(e.currentTarget.value)}
        onkeydown={(e) => (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's' && (e.preventDefault(), save())}
        placeholder="Title"
        aria-label="Title"
      />
      {#if showMeta}
        <div class="meta">
          {#key draft.id}
            <Editor bind:this={metaEditor} value={meta} onchange={changeMeta} onsave={save} autofocus={false} />
          {/key}
        </div>
      {/if}
    {/if}
    <div class="panes {view}">
      {#key draft.id}
        {#if app.mobile}
          <!-- attaching to a new item is refused by attach with the reason -->
          <PlainEditor bind:this={editor} value={body} onchange={change} onsave={save} autofocus={false} {attach} />
        {:else}
          <Editor bind:this={editor} value={body} onchange={change} onsave={save} {attach} />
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
    min-height: 0;
    min-width: 0;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    padding: 1rem 1.5rem;
  }
  .views {
    display: flex;
  }
  .views button {
    border-radius: 0;
  }
  .views button + button {
    margin-left: -1px;
  }
  .views button:first-child {
    border-radius: var(--radius) 0 0 var(--radius);
  }
  .views button:last-child {
    border-radius: 0 var(--radius) var(--radius) 0;
  }
  .views button.active,
  .toolbar > button[aria-pressed='true'] {
    background: var(--bg-hover);
    font-weight: 600;
  }
  input.title {
    font-size: 1.35rem;
    font-weight: 600;
    padding: 0.3rem 0.6rem;
    margin-bottom: 0.75rem;
  }
  .meta {
    height: 14rem;
    max-height: 40%;
    flex: none;
    margin-bottom: 0.75rem;
  }
  .panes {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 1fr 1fr;
    grid-template-rows: minmax(0, 1fr);
    gap: 1rem;
  }
  .panes.markdown,
  .panes.preview {
    grid-template-columns: 1fr;
  }
  /* The text stays mounted (its undo and cursor) while the preview shows alone. */
  .panes.preview > :global(:first-child) {
    display: none;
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
  :global(html.mobile) input.title {
    font-size: 1.1rem;
    margin-bottom: 0.5rem;
  }
</style>
