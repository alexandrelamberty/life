<script lang="ts">
  // An item's properties, edited one at a time with the CLI's `set` rules
  // (ItemService.Set), so validation is the same: a label / value grid in
  // the Details panel (decision 0107). The tags are under the title
  // (ItemTags). An item's page shows its type (changing it converts the item),
  // notebook, category, dates, pin and archive at its top; a whiteboard, which has no
  // such top, here (full).
  import { locale, t, typeName } from '../lib/i18n.svelte'
  import X from '@lucide/svelte/icons/x'
  import { ItemService, UI, message, type Attachment, type Item, type ItemSummary, type Collection } from '../lib/api'
  import { choices, fieldLabel, fieldName, listLabels, setExpr, shortURL, statusName } from '../lib/fields'
  import IconButton from './IconButton.svelte'
  import { categorized } from '../lib/categories'
  import { allPaths } from '../lib/categorytree'
  import { itemHref, itemTypes } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'
  import SuggestInput from './SuggestInput.svelte'
  import Property from './ui/Property.svelte'
  import PropertyGrid from './ui/PropertyGrid.svelte'
  import Toggle from './ui/Toggle.svelte'

  let { item, onchange, full = false }: { item: Item; onchange: (it: Item) => void; full?: boolean } = $props()

  // Status first, as the list shows it; then the type's other fields.
  let fields = $derived((item.fields ?? []).filter((f) => full || f.name !== 'category').sort((a, b) => Number(b.name === 'status') - Number(a.name === 'status')))

  let notebooks: Collection[] = $state([])
  let categories: string[] = $state([])
  /** A website item's pictures, the choices of its cover (decision 0127). */
  let pictures: Attachment[] = $state([])
  /** A work item's choices of project (decision 0131). */
  let projects: ItemSummary[] = $state([])
  /** The URL being typed into each list field (sources, websites). */
  let newURL: Record<string, string> = $state({})

  $effect(() => {
    void app.version
    if (full) ItemService.Notebooks().then((n) => (notebooks = n ?? []))
    // Suggestions for a category: the ones other items of the type use.
    if (full && categorized(item.type))
      ItemService.CategoryTree(item.type).then((c) => (categories = allPaths(c ?? [])))
    if (item.type === 'work')
      ItemService.List({
        type: 'project',
        tags: [],
        status: '',
        category: '',
        notebook: '',
        archived: '',
        pinned: false,
        boards: '',
        pinned_first: false,
        sort: 'title',
        limit: 500,
      }).then((p) => (projects = p ?? []))
    if (item.web)
      ItemService.Attachments(item.id).then((a) => (pictures = (a ?? []).filter((x) => x.mime.startsWith('image/'))))
  })

  /**
   * A website item's status goes through Publish's rule (decision 0127):
   * published without a date takes today; a draft keeps its date.
   */
  async function setStatus(v: string) {
    const it = await attempt(ItemService.SetWebStatus(item.id, v, ''))
    if (it) onchange(it)
  }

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
  {:else if item.web && f.name === 'status'}
    <select value={f.value} onchange={(e) => setStatus(e.currentTarget.value)} aria-label={fieldName('status')}>
      {#each opts ?? [] as o (o)}<option value={o}>{statusName(o)}</option>{/each}
    </select>
    {#if item.scheduled}<span class="muted small">{t('props.scheduled')}</span>{/if}
  {:else if item.web && f.name === 'cover'}
    <select value={f.value} onchange={(e) => set(setExpr('cover', e.currentTarget.value))} aria-label={fieldName('cover')}>
      <option value="">{t('props.cover.none')}</option>
      {#each pictures as p (p.id)}<option value={p.id}>{p.filename}</option>{/each}
      {#if f.value && !pictures.some((p) => p.id === f.value)}<option value={f.value}>{t('props.cover.missing')}</option>{/if}
    </select>
    {#if !pictures.length}<span class="muted small">{t('props.cover.hint')}</span>{/if}
  {:else if item.type === 'work' && f.name === 'project'}
    <select value={f.value} onchange={(e) => set(setExpr('project', e.currentTarget.value))} aria-label={fieldName('project')}>
      <option value="">—</option>
      {#each projects as p (p.id)}<option value={p.id}>{p.title}</option>{/each}
      {#if f.value && !projects.some((p) => p.id === f.value)}<option value={f.value}>{t('props.project.other')}</option>{/if}
    </select>
    {#if f.value}<a class="small" href={itemHref('project', f.value)}>{t('item.menu.open_project')}</a>{/if}
  {:else if item.web && f.name === 'summary'}
    <textarea
      rows="3"
      value={f.value}
      maxlength="1000"
      aria-label={fieldName('summary')}
      onchange={(e) => set(setExpr('summary', e.currentTarget.value))}
    ></textarea>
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
      {#if !f.value && !opts.includes('')}<option value="">—</option>{/if}
      {#each opts as o (o)}<option value={o}>{o === '' ? '—' : f.name === 'status' || f.name === 'read_status' ? statusName(o) : f.name === 'menu' ? t(o === 'true' ? 'props.menu.in' : 'props.menu.out') : o}</option>{/each}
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

{#snippet when(iso: string)}
  <time datetime={iso} title={new Date(iso).toLocaleString(locale())}>
    {new Date(iso).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' })}
  </time>
{/snippet}

<PropertyGrid labelWidth="6.5rem">
  {#if full}
    <Property label={t('props.type')}>
      <select value={item.type} onchange={(e) => convert(e.currentTarget.value)} aria-label={t('props.type')}>
        {#each itemTypes as ty (ty)}<option value={ty}>{typeName(ty)}</option>{/each}
      </select>
    </Property>
    <Property label={t('props.notebook')}>
      <select value={item.notebook} onchange={(e) => set(setExpr('collection', e.currentTarget.value))} aria-label={t('props.notebook')}>
        {#each notebooks as n (n.slug)}<option value={n.slug}>{n.name || n.slug}</option>{/each}
        {#if !notebooks.some((n) => n.slug === item.notebook)}<option value={item.notebook}>{item.notebook}</option>{/if}
      </select>
    </Property>
  {/if}
  {#each fields as f (f.name)}
    <Property label={fieldLabel(f.name)} wide={f.kind === 'list' && app.mobile}>{@render field(f)}</Property>
  {/each}
  {#if full}
    <Property label={t('props.created_label')}>{@render when(item.created)}</Property>
    <Property label={t('props.updated_label')}>{@render when(item.updated)}</Property>
    <Property label={t('props.pinned_label')}>
      <Toggle checked={item.pinned} label={t('props.pinned_label')} onchange={(on) => set(`pinned=${on}`)} />
    </Property>
    <Property label={t('props.archived_label')}>
      <Toggle checked={item.archived} label={t('props.archived_label')} onchange={(on) => set(`archived=${on}`)} />
    </Property>
  {/if}
</PropertyGrid>

<style>
  select,
  input {
    width: 100%;
  }
  form {
    margin-top: 0.2rem;
  }
  time {
    font-size: var(--text-sm);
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
</style>
