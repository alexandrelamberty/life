<script lang="ts">
  import Attachments from '../components/Attachments.svelte'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import Properties from '../components/Properties.svelte'
  import { ItemService, message, type Item } from '../lib/api'
  import { href } from '../lib/route'
  import { app, attempt, go, openDraft } from '../lib/state.svelte'

  let { id, compact = false }: { id: string; compact?: boolean } = $props()

  let item: Item | null = $state(null)
  let html = $state('')
  let error = $state('')
  let external = $state(false)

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

  async function remove() {
    if (!item || !confirm(`Delete “${item.title}”?`)) return
    if ((await attempt(ItemService.Delete(item.id), 'Deleted')) !== undefined) go(href('items', item.type))
  }
</script>

{#if error}
  <div class="screen"><p class="error">{error}</p></div>
{:else if item}
  <div class="view" class:compact>
    <article class="screen">
      <div class="toolbar">
        <span class="chip">{item.type}</span>
        {#if item.pinned}<span class="chip">pinned</span>{/if}
        {#if item.archived}<span class="chip">archived</span>{/if}
        <span class="spacer"></span>
        {#if compact}<a href={href('item', item.id)}>Open</a>{/if}
        <button onclick={editExternal} disabled={external} title="Edit in the external editor (app.editor)">
          {external ? 'Editing outside…' : 'External editor'}
        </button>
        <button class="primary" onclick={() => openDraft(ItemService.Edit(id))}>
          {item.editing ? 'Continue editing' : 'Edit'}
        </button>
        <button class="danger" onclick={remove}>Delete</button>
      </div>
      {#if item.editing}
        <p class="muted">An edit of this item is in progress; its text is kept until it is saved or discarded.</p>
      {/if}
      <h1>{item.title}</h1>
      {#if html.trim()}<Markdown {html} />{:else}<p class="muted">No text.</p>{/if}
    </article>
    {#if !compact}
      <aside>
        <Properties {item} onchange={(it) => (item = it)} />
        <hr />
        <Attachments itemId={item.id} />
        <hr />
        <Links refId={item.id} item />
      </aside>
    {/if}
  </div>
{/if}

<style>
  .view {
    display: grid;
    grid-template-columns: 1fr 17rem;
    height: 100%;
  }
  .view.compact {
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
</style>
