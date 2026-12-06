<script lang="ts">
  // Editing in the app (decision 0031): the whole object as Life Markdown,
  // kept in the edit buffer as you type, saved on Ctrl+S. A change made
  // elsewhere meanwhile is merged on save, as with the CLI.
  import { onDestroy } from 'svelte'
  import Editor from '../components/Editor.svelte'
  import Markdown from '../components/Markdown.svelte'
  import { ItemService, message, type Draft, type SubmitResult } from '../lib/api'
  import { debounce } from '../lib/debounce'
  import { routeFor } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  let { id }: { id: string } = $props()

  let draft: Draft | null = $state(null)
  let loadError = $state('')
  let text = $state('')
  let preview = $state('')
  let showPreview = $state(true)
  let invalid: SubmitResult | null = $state(null)
  let saving = $state(false)
  let dirty = false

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
    return draft ? routeFor((draft.kind as string) || (draft.type as string), objId) : null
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
    <button onclick={togglePreview}>{showPreview ? 'Hide' : 'Show'} preview</button>
    <button class="danger" onclick={discard} disabled={!draft}>Discard</button>
    <button class="primary" onclick={save} disabled={!draft || saving} title="Ctrl+S">Save</button>
  </div>
  {#if loadError}
    <p class="error">{loadError}</p>
  {:else if draft}
    {#if invalid}
      <p class="error" role="alert">{invalid.error}</p>
    {/if}
    <div class="panes" class:single={!showPreview}>
      {#key draft.id}
        <Editor value={draft.content} onchange={change} onsave={save} />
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
</style>
