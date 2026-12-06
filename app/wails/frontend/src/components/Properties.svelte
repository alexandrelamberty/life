<script lang="ts">
  // The properties panel: frontmatter fields edited one at a time with the
  // CLI's `set` rules (ItemService.Set), so validation is the same.
  import { ItemService, type Item, type Collection } from '../lib/api'
  import { choices, setExpr, tagList } from '../lib/fields'
  import { itemTypes } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'

  let { item, onchange }: { item: Item; onchange: (it: Item) => void } = $props()

  let notebooks: Collection[] = $state([])
  let newTag = $state('')

  $effect(() => {
    void app.version
    ItemService.Notebooks().then((n) => (notebooks = n ?? []))
  })

  async function set(...exprs: string[]) {
    const it = await attempt(ItemService.Set(item.id, exprs))
    if (it) onchange(it)
  }

  async function convert(to: string) {
    if (to === item.type) return
    const it = await attempt(ItemService.Convert(item.id, to), `Converted to ${to}`)
    if (it) onchange(it)
  }

  function addTags(e: SubmitEvent) {
    e.preventDefault()
    const tags = tagList(newTag)
    if (tags.length) set(`tags+=${tags.join(',')}`)
    newTag = ''
  }
</script>

<dl>
  <dt>Type</dt>
  <dd>
    <select value={item.type} onchange={(e) => convert(e.currentTarget.value)} aria-label="Type">
      {#each itemTypes as t (t)}<option value={t}>{t}</option>{/each}
    </select>
  </dd>
  <dt>Notebook</dt>
  <dd>
    <select value={item.notebook} onchange={(e) => set(setExpr('notebook', e.currentTarget.value))} aria-label="Notebook">
      {#each notebooks as n (n.slug)}<option value={n.slug}>{n.name || n.slug}</option>{/each}
      {#if !notebooks.some((n) => n.slug === item.notebook)}<option value={item.notebook}>{item.notebook}</option>{/if}
    </select>
  </dd>
  {#each item.fields as f (f.name)}
    {@const opts = choices(item.type, f.name)}
    <dt>{f.name}</dt>
    <dd>
      {#if opts}
        <select value={f.value} onchange={(e) => set(setExpr(f.name, e.currentTarget.value))} aria-label={f.name}>
          {#if !f.value}<option value="">—</option>{/if}
          {#each opts as o (o)}<option value={o}>{o}</option>{/each}
        </select>
      {:else}
        <input
          type={f.kind === 'date' ? 'date' : f.kind === 'int' ? 'number' : 'text'}
          value={f.value}
          aria-label={f.name}
          onchange={(e) => set(setExpr(f.name, e.currentTarget.value))}
        />
      {/if}
    </dd>
  {/each}
  <dt>Tags</dt>
  <dd>
    <div class="row">
      {#each item.tags as t (t)}
        <span class="chip">
          <a href="#/items?tag={encodeURIComponent(t)}">#{t}</a>
          <button class="link" title="Remove {t}" onclick={() => set(`tags-=${t}`)}>×</button>
        </span>
      {/each}
    </div>
    <form onsubmit={addTags}><input bind:value={newTag} placeholder="Add tags" aria-label="Add tags" /></form>
  </dd>
  <dt>Flags</dt>
  <dd class="row">
    <label class="check"><input type="checkbox" checked={item.pinned} onchange={(e) => set(`pinned=${e.currentTarget.checked}`)} /> pinned</label>
    <label class="check"><input type="checkbox" checked={item.archived} onchange={(e) => set(`archived=${e.currentTarget.checked}`)} /> archived</label>
  </dd>
  <dt>Dates</dt>
  <dd class="muted small">
    Created {new Date(item.created).toLocaleString()}<br />Updated {new Date(item.updated).toLocaleString()}
  </dd>
</dl>

<style>
  dl {
    margin: 0;
    display: grid;
    gap: 0.2rem;
  }
  dt {
    font-size: 0.75rem;
    text-transform: uppercase;
    color: var(--fg-muted);
    margin-top: 0.5rem;
  }
  dd {
    margin: 0;
  }
  dd > select,
  dd > input,
  form input {
    width: 100%;
  }
  form {
    margin-top: 0.3rem;
  }
  label.check {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 0.3em;
    color: var(--fg);
  }
  .small {
    font-size: 0.85em;
  }
</style>
