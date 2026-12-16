<script lang="ts">
  // An item's properties, edited one at a time with the CLI's `set` rules
  // (ItemService.Set), so validation is the same. placement "top": type,
  // notebook and status in a row above the text; "side": the rest, for the
  // side panel.
  import { locale, t, typeName } from '../lib/i18n.svelte'
  import X from '@lucide/svelte/icons/x'
  import { ItemService, UI, message, type Item, type Collection } from '../lib/api'
  import { choices, fieldName, listLabels, setExpr, shortURL, splitFields, statusName, tagList } from '../lib/fields'
  import IconButton from './IconButton.svelte'
  import { categorized } from '../lib/categories'
  import { itemTypes } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'
  import SuggestInput from './SuggestInput.svelte'

  let {
    item,
    onchange,
    placement = 'side',
  }: { item: Item; onchange: (it: Item) => void; placement?: 'top' | 'side' } = $props()

  let fields = $derived(splitFields(item.fields ?? []))

  let notebooks: Collection[] = $state([])
  let categories: string[] = $state([])
  let newTag = $state('')
  /** The URL being typed into each list field (sources, websites). */
  let newURL: Record<string, string> = $state({})

  $effect(() => {
    void app.version
    if (placement === 'top') ItemService.Notebooks().then((n) => (notebooks = n ?? []))
    // Suggestions for a category: the ones other items of the type use.
    if (placement === 'side' && categorized(item.type))
      ItemService.Categories(item.type).then((c) => (categories = (c ?? []).map((x) => x.name)))
  })

  async function set(...exprs: string[]) {
    const it = await attempt(ItemService.Set(item.id, exprs))
    if (it) onchange(it)
  }

  async function convert(to: string) {
    if (to === item.type) return
    const it = await attempt(ItemService.Convert(item.id, to), t('props.converted', { type: typeName(to) }))
    if (it) onchange(it)
  }

  // A list field (decision 0065) changes one URL at a time: += and -=.
  async function addURL(e: SubmitEvent, name: string) {
    e.preventDefault()
    const u = (newURL[name] ?? '').trim()
    if (!u) return
    const it = await attempt(ItemService.Set(item.id, [`${name}+=${u}`]))
    if (it) {
      onchange(it)
      newURL[name] = ''
    }
  }

  async function openURL(u: string) {
    try {
      await UI.OpenURL(u)
    } catch (err) {
      app.notify(message(err), true)
    }
  }

  function addTags(e: SubmitEvent) {
    e.preventDefault()
    const tags = tagList(newTag)
    if (tags.length) set(`tags+=${tags.join(',')}`)
    newTag = ''
  }
</script>

{#snippet field(f: { name: string; value: string; kind: string; values?: string[] | null })}
  {@const opts = choices(item.type, f.name)}
  {#if f.kind === 'list'}
    <ul class="urls">
      {#each f.values ?? [] as u (u)}
        <li>
          <a href={u} title={u} onclick={(e) => (e.preventDefault(), openURL(u))}>{shortURL(u)}</a>
          <IconButton flat icon={X} size={14} label={t('props.remove', { value: u })} onclick={() => set(`${f.name}-=${u}`)} />
        </li>
      {/each}
    </ul>
    <form onsubmit={(e) => addURL(e, f.name)}>
      <input
        type="url"
        bind:value={newURL[f.name]}
        placeholder={listLabels[f.name]?.placeholder ?? 'https://…'}
        aria-label={listLabels[f.name]?.add() ?? t('props.add_to', { field: fieldName(f.name) })}
        spellcheck="false"
      />
    </form>
  {:else if f.name === 'category'}
    <SuggestInput
      value={f.value}
      options={categories}
      label={fieldName('category')}
      placeholder="Software / Go"
      onchange={(v) => set(setExpr('category', v))}
    />
  {:else if opts}
    <select value={f.value} onchange={(e) => set(setExpr(f.name, e.currentTarget.value))} aria-label={fieldName(f.name)}>
      {#if !f.value}<option value="">—</option>{/if}
      {#each opts as o (o)}<option value={o}>{f.name === 'status' ? statusName(o) : o}</option>{/each}
    </select>
  {:else}
    <input
      type={f.kind === 'date' ? 'date' : f.kind === 'int' ? 'number' : 'text'}
      value={f.value}
      aria-label={fieldName(f.name)}
      onchange={(e) => set(setExpr(f.name, e.currentTarget.value))}
    />
  {/if}
{/snippet}

{#if placement === 'top'}
  <div class="top">
    <label>
      <span>{t('props.type')}</span>
      <select value={item.type} onchange={(e) => convert(e.currentTarget.value)}>
        {#each itemTypes as ty (ty)}<option value={ty}>{typeName(ty)}</option>{/each}
      </select>
    </label>
    <label>
      <span>{t('props.notebook')}</span>
      <select value={item.notebook} onchange={(e) => set(setExpr('notebook', e.currentTarget.value))}>
        {#each notebooks as n (n.slug)}<option value={n.slug}>{n.name || n.slug}</option>{/each}
        {#if !notebooks.some((n) => n.slug === item.notebook)}<option value={item.notebook}>{item.notebook}</option>{/if}
      </select>
    </label>
    {#each fields.top as f (f.name)}
      <label><span>{fieldName(f.name)}</span>{@render field(f)}</label>
    {/each}
  </div>
{:else}
<dl>
  {#each fields.side as f (f.name)}
    <dt>{fieldName(f.name)}</dt>
    <dd>{@render field(f)}</dd>
  {/each}
  <dt>{t('props.tags')}</dt>
  <dd>
    <div class="row">
      {#each item.tags as tag (tag)}
        <span class="chip">
          <a href="#/items?tag={encodeURIComponent(tag)}">#{tag}</a>
          <button class="link" title={t('props.remove', { value: tag })} onclick={() => set(`tags-=${tag}`)}>×</button>
        </span>
      {/each}
    </div>
    <form onsubmit={addTags}><input bind:value={newTag} placeholder={t('props.add_tags')} aria-label={t('props.add_tags')} /></form>
  </dd>
  <dt>{t('props.flags')}</dt>
  <dd class="row">
    <label class="check"><input type="checkbox" checked={item.pinned} onchange={(e) => set(`pinned=${e.currentTarget.checked}`)} /> {t('props.pinned')}</label>
    <label class="check"><input type="checkbox" checked={item.archived} onchange={(e) => set(`archived=${e.currentTarget.checked}`)} /> {t('props.archived')}</label>
  </dd>
  <dt>{t('props.dates')}</dt>
  <dd class="muted small">
    {t('props.created', { when: new Date(item.created).toLocaleString(locale()) })}<br />{t('props.updated', { when: new Date(item.updated).toLocaleString(locale()) })}
  </dd>
</dl>
{/if}

<style>
  .top {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem 1rem;
    margin: 0.25rem 0 0.75rem;
  }
  .top label {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 0.4rem;
    color: var(--fg);
  }
  .top span {
    font-size: 0.75rem;
    text-transform: uppercase;
    color: var(--fg-muted);
  }
  .top select,
  .top input {
    width: auto;
    padding: 0.15rem 0.35rem;
    font-size: 0.9em;
  }
  dl {
    margin: 0;
    display: grid;
    /* One column as wide as the panel: a long value (a URL) is cut, not widening it. */
    grid-template-columns: minmax(0, 1fr);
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
    min-width: 0;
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
  .urls {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .urls li {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    min-width: 0;
  }
  .urls a {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .urls + form {
    margin-top: 0.2rem;
  }
</style>
