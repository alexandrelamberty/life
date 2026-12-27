<script lang="ts">
  // Editing in the app (decision 0031): the whole object as Life Markdown,
  // kept in the edit buffer as you type, saved on Ctrl+S. A change made
  // elsewhere meanwhile is merged on save, as with the CLI.
  // An item is edited in the list of its type (embedded), its body alone:
  // the frontmatter stays as it was, behind "Metadata", and the title has
  // its own field (decision 0036). Events, tasks, journal entries and
  // contacts are edited as the whole text on their own page.
  import { t, typeName, type Key } from '../lib/i18n.svelte'
  import { onDestroy } from 'svelte'
  import Braces from '@lucide/svelte/icons/braces'
  import Code from '@lucide/svelte/icons/code'
  import Columns2 from '@lucide/svelte/icons/columns-2'
  import Eye from '@lucide/svelte/icons/eye'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Camera from '@lucide/svelte/icons/camera'
  import Mic from '@lucide/svelte/icons/mic'
  import PenLine from '@lucide/svelte/icons/pen-line'
  import Save from '@lucide/svelte/icons/save'
  import X from '@lucide/svelte/icons/x'
  import Editor from '../components/Editor.svelte'
  import IconButton from '../components/IconButton.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import PlainEditor from '../components/PlainEditor.svelte'
  import { ItemService, UI, message, type Draft, type SubmitResult } from '../lib/api'
  import { changedSpan, humanSize, MAX_ATTACHMENT, fileBase64, tooLarge } from '../lib/attach'
  import type { Panel } from '../lib/columns'
  import { debounce } from '../lib/debounce'
  import { join, langOf, setTitle, split, titleOf } from '../lib/frontmatter'
  import { currentHeading, outlineOf, type Heading } from '../lib/itemview'
  import { itemHref, itemTypes, routeFor } from '../lib/route'
  import { app, confirmDialog, draftHref, go } from '../lib/state.svelte'
  import { sketchName } from '../lib/sketch'
  import { openSketch, utf8Base64 } from '../lib/sketchpad.svelte'
  import { openCapture } from '../lib/capturepad.svelte'
  import type { CaptureKind } from '../lib/capture'

  let {
    id,
    embedded = false,
    panels = [],
    outline = $bindable([]),
    current = $bindable(-1),
  }: {
    id: string
    embedded?: boolean
    panels?: Panel[]
    /** the headings of the text as it is typed, for the Details column (embedded only) */
    outline?: Heading[]
    /** the one the cursor is under */
    current?: number
  } = $props()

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
  // The spelling language: the item's lang field, else the default (decision 0094).
  let spellLang = $derived(langOf(hidden ? meta : split(body).meta))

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
  let editor:
    | {
        insert(refs: string[]): void
        insertLink(ref: string): void
        set(text: string): void
        edit(from: number, to: number, text: string): void
        replaceText(from: string, to: string): void
        reveal(pos: number): void
      }
    | undefined = $state()
  let metaEditor: { set(text: string): void } | undefined = $state()
  let attaching = $state(false)

  $effect(() => {
    const want = id
    draft = null
    loadError = ''
    outline = []
    offsets = {}
    cursor = 0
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

  const keep = debounce((text: string) => {
    if (!draft) return
    ItemService.Keep(draft.id, text).catch((e) => app.notify(message(e), true))
    dirty = false
  }, 800)

  const renderPreview = debounce(async (t: string) => {
    try {
      const src = body
      const [p, at] = await Promise.all([ItemService.Preview(t), embedded ? ItemService.HeadingOffsets(src) : null])
      preview = p?.html ?? ''
      if (!at) return
      offsets = at
      outline = outlineOf(preview)
      mark()
    } catch {
      // a preview that fails keeps the last one
    }
  }, 250)

  // The outline beside the editor (decision 0134): where each heading's
  // line starts in the body, by its id, and the one the cursor is under.
  let offsets: Record<string, number | undefined> = {}
  let cursor = 0
  let previewPane: HTMLElement | undefined = $state()

  function mark() {
    current = currentHeading(
      outline.map((h) => offsets[h.id] ?? Infinity),
      cursor,
    )
  }

  /** jump goes to a heading of the outline, in the text and in the preview beside it. */
  export function jump(hid: string) {
    const at = offsets[hid]
    if (at !== undefined) editor?.reveal(at)
    previewPane?.querySelector(`[id="${CSS.escape(hid)}"]`)?.scrollIntoView({ block: 'start' })
  }

  /** unref takes a deleted attachment's references out of the text being edited. */
  async function unref(attID: string) {
    let before: string
    let after: string
    do {
      before = body
      after = await ItemService.WithoutAttachment(before, attID)
    } while (before !== body) // typed meanwhile: again, with the new text
    if (after === before) return
    const s = changedSpan(before, after)
    editor?.edit(s.from, s.to, s.insert)
  }

  /** tick ticks or unticks box n of the preview in the text being edited (decision 0054). */
  async function tick(n: number, checked: boolean) {
    const e = await ItemService.PreviewTask(body, n, checked)
    if (e) editor?.edit(e.from, e.from + 1, e.insert)
  }

  /** update stores the text after the body, the frontmatter or the title changed. */
  function update() {
    text = hidden ? join({ meta, body }) : body
    dirty = true
    invalid = null
    keep(text)
    if (showPreview || embedded) renderPreview(text)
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
    // A keep still waiting would write the buffer after Submit removed it.
    keep.cancel()
    try {
      dirty = false
      const res = await ItemService.Submit(draft.id, text)
      if (!res) return
      switch (res.outcome) {
        case 'invalid':
          invalid = res
          keep(text) // still being edited: the buffer keeps it
          // An error in the body is rare: show the frontmatter it is most likely in.
          if (hidden && res.field !== 'body') showMeta = true
          return
        case 'saved': {
          app.changed()
          let note = t('item.saved')
          if (res.merged) note += t('edit.saved.merged')
          if (res.conflicts?.length) note += t('edit.saved.conflicting', { fields: res.conflicts.join(', ') })
          if (res.conflict_copy) note += t('edit.saved.copy')
          app.notify(note, !!(res.conflicts?.length || res.conflict_copy))
          const to = target(res.id)
          if (to) go(to)
          else history.back()
          return
        }
        case 'aborted':
          app.notify(t('edit.empty'))
          leave(res.id)
          return
        default:
          app.notify(t('edit.no_changes'))
          leave(res.id)
      }
    } catch (e) {
      keep(text)
      app.notify(message(e), true)
    } finally {
      saving = false
    }
  }

  /** Vim's :q (decision 0095): leaves an unchanged text; :q! drops the changes without asking. */
  function quit(force: boolean) {
    if (!draft) return
    if (!force && (draft.changed || text !== draft.content)) {
      app.notify(t('edit.vim.no_write'), true)
      return
    }
    void discard(true)
  }

  async function discard(asked = false) {
    if (!draft) return
    if (!asked && (draft.changed || text !== draft.content)) {
      if (!(await confirmDialog({ title: t('edit.discard.title'), confirm: t('edit.discard'), cancel: t('edit.keep_editing'), danger: true }))) return
    }
    keep.cancel()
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
    if (d.kind) return t('edit.attach.kind', { kind: typeName(d.kind).toLowerCase() })
    if (d.new) return t('edit.attach.new')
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
      app.notify(t('edit.attach.too_big', { size: humanSize(MAX_ATTACHMENT), files: big.join(', ') }), true)
      return []
    }
    attaching = true
    const refs: string[] = []
    try {
      for (const f of files) {
        const data = await fileBase64(f)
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

  /** attachPaths attaches files dropped from the file manager (desktop), by path. */
  async function attachPaths(paths: string[]): Promise<string[]> {
    if (!draft) return []
    const why = noAttach(draft)
    if (why) {
      app.notify(why, true)
      return []
    }
    attaching = true
    const refs: string[] = []
    try {
      for (const p of paths) {
        const a = await ItemService.Attach(draft.id, p, false)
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

  /** sketch opens the sketch pad; the drawing is attached and inserted at the cursor (decision 0059). */
  function sketch() {
    const d = draft
    if (!d || d.new || d.kind) return
    openSketch({
      save: async (svg) => {
        const a = await ItemService.AttachData(d.id, sketchName(), utf8Base64(svg), false)
        if (a) editor?.insert([a.reference])
        app.changed()
      },
    })
  }

  /** capture takes a photo or records sound; the file is attached and inserted at the cursor (decision 0087). */
  function capture(kind: CaptureKind) {
    const d = draft
    if (!d || d.new || d.kind) return
    openCapture({
      kind,
      save: async (f) => {
        const a = await ItemService.AttachData(d.id, f.name, await fileBase64(f), false)
        if (a) editor?.insert([a.reference])
        app.changed()
      },
    })
  }

  // While an item is edited, the Attachments and Links panels beside it can insert at the cursor.
  $effect(() => {
    const d = draft
    const ed = editor
    if (!embedded || !d || d.kind || d.new || !ed) return
    const target = {
      id: d.id,
      insert: (refs: string[]) => ed.insert(refs),
      insertLink: (ref: string) => ed.insertLink(ref),
      sketch,
      replace: (from: string, to: string) => ed.replaceText(from, to),
      unref,
    }
    app.editor = target
    return () => {
      if (app.editor === target) app.editor = null
    }
  })

  const views: [View, Key, typeof Code][] = [
    ['markdown', 'edit.view.markdown', Code],
    ['split', 'edit.view.split', Columns2],
    ['preview', 'edit.view.preview', Eye],
  ]
</script>

<div class="edit" class:embedded>
  <div class="toolbar">
    <h1>{t(draft?.new ? 'edit.title.new' : 'edit.title.edit', { type: typeName(draft?.kind || draft?.type || '') })}</h1>
    {#if draft?.changed}<span class="chip" title={t('edit.recovered')}>{t('today.draft.unsaved')}</span>{/if}
    <span class="spacer"></span>
    {#if draft && !draft.kind && !app.mobile}
      <IconButton
        icon={attaching ? LoaderCircle : Paperclip}
        label={attaching ? t('edit.attaching') : draft.new ? noAttach(draft) : t('edit.attach')}
        onclick={attachFromDialog}
        disabled={attaching || draft.new}
        busy={attaching}
      />
    {/if}
    {#if draft && !draft.kind}
      <IconButton icon={PenLine} label={draft.new ? noAttach(draft) : t('edit.sketch')} onclick={sketch} disabled={draft.new} />
      <IconButton icon={Camera} label={draft.new ? noAttach(draft) : t('edit.photo')} onclick={() => capture('photo')} disabled={draft.new} />
      <IconButton icon={Mic} label={draft.new ? noAttach(draft) : t('edit.audio')} onclick={() => capture('audio')} disabled={draft.new} />
    {/if}
    {#if hidden}
      <IconButton icon={Braces} label={t('edit.meta')} onclick={() => (showMeta = !showMeta)} pressed={showMeta} />
    {/if}
    {#if app.mobile}
      <IconButton
        icon={showPreview ? Code : Eye}
        label={showPreview ? t('edit.text') : t('edit.view.preview')}
        onclick={() => setView(view === 'markdown' ? 'preview' : 'markdown')}
      />
    {:else}
      <div class="views" role="group" aria-label={t('edit.views')}>
        {#each views as [v, label, icon] (v)}
          <IconButton {icon} label={t(label)} onclick={() => setView(v)} pressed={view === v} />
        {/each}
      </div>
    {/if}
    <IconButton kind="danger" icon={X} label={t('edit.discard_changes')} onclick={() => discard()} disabled={!draft} />
    <IconButton kind="primary" icon={Save} label={t('edit.save')} onclick={save} disabled={!draft || saving} />
    <PanelToggles {panels} />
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
        placeholder={t('edit.title')}
        aria-label={t('edit.title')}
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
          <Editor
            bind:this={editor}
            value={body}
            onchange={change}
            onsave={save}
            {attach}
            {attachPaths}
            spell={spellLang}
            vim={!!app.settings?.config?.vim}
            onquit={quit}
            oncursor={(pos) => ((cursor = pos), mark())}
            attachments={draft.kind || draft.new ? undefined : () => ItemService.Attachments(draft!.id).then((v) => v ?? [])}
          />
        {/if}
      {/key}
      {#if showPreview}
        <div class="preview" bind:this={previewPane}><Markdown html={preview} runPreview {tick} /></div>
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
  .views > :global(button) {
    border-radius: 0;
  }
  .views > :global(button + button) {
    margin-left: -1px;
  }
  .views > :global(button:first-child) {
    border-radius: var(--radius) 0 0 var(--radius);
  }
  .views > :global(button:last-child) {
    border-radius: 0 var(--radius) var(--radius) 0;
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
