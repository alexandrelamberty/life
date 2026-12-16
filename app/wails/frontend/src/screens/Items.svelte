<script lang="ts">
  // A list of items with a preview of the selected one (split view), or its
  // editor (?edit=<buffer>, decision 0036). On the phone, the list, or the
  // selected item full screen with a way back. Notes, projects and articles
  // also have a tree of their categories (decisions 0081, 0082); on the
  // desktop, Ctrl+ and Shift+click select items for the Actions menu.
  import { has, locale, t, tx, type Key, typeName, typesName } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Globe from '@lucide/svelte/icons/globe'
  import List from '@lucide/svelte/icons/list'
  import ListTree from '@lucide/svelte/icons/list-tree'
  import Pin from '@lucide/svelte/icons/pin'
  import PinOff from '@lucide/svelte/icons/pin-off'
  import Plus from '@lucide/svelte/icons/plus'
  import ListFilterPlus from '@lucide/svelte/icons/list-filter-plus'
  import Chip from '../components/ui/Chip.svelte'
  import CategoryTree from '../components/CategoryTree.svelte'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import ItemActions from '../components/ItemActions.svelte'
  import PromptDialog from '../components/PromptDialog.svelte'
  import RemoveCategoryDialog from '../components/RemoveCategoryDialog.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Edit from './Edit.svelte'
  import ItemView from './ItemView.svelte'
  import { ItemService, message, type Category, type CategoryNode, type Collection, type ItemSummary, type Tag } from '../lib/api'
  import { categorized, categoryOptions, categoryProblem, normalizeCategory } from '../lib/categories'
  import { joinPath, levelOf, openTo, parentOf, renamed, treeKey, under, type TreeRow } from '../lib/categorytree'
  import { kept, mods, none, select, selecting, type Mods, type Selection } from '../lib/move'
  import { showList } from '../lib/columns'
  import { choices, statusName } from '../lib/fields'
  import { orderOf, parseStored, sorts, storageKey, type Order } from '../lib/listsort'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, go, openDraft } from '../lib/state.svelte'
  import { newBoard } from '../lib/boards'
  import { defaultName, filterOf, filterQuery, hasFilter, isSavedRoute, periods } from '../lib/itemquery'
  import { saveFilter, savedFilters } from '../lib/savedfilters.svelte'
  import type { WeekStart } from '../lib/dates'

  let { type = '' }: { type?: string } = $props()

  let items: ItemSummary[] = $state([])
  let notebooks: Collection[] = $state([])
  let tags: Tag[] = $state([])
  let categories: Category[] = $state([])
  let tree: CategoryNode[] = $state([])
  let error = $state('')

  // The selection (desktop): Ctrl+ and Shift+click.
  let sel: Selection = $state(none)

  // The view, List or Tree, and the tree's open categories: remembered per type.
  const viewKey = (t: string) => `life.list.${t || 'all'}.view`
  const openKey = (t: string) => `life.list.${t || 'all'}.open`
  let treeView = $state(false)
  let open: Set<string> = $state(new Set())
  let loadedFor = ''
  $effect.pre(() => {
    if (loadedFor === type) return
    loadedFor = type
    treeView = categorized(type) && readStored(viewKey(type)) === 'tree'
    let o: string[] = []
    try {
      o = JSON.parse(readStored(openKey(type)) ?? '[]')
    } catch {
      // a damaged value: everything closed
    }
    open = new Set(Array.isArray(o) ? o : [])
    sel = none
  })
  $effect(() => writeStored(openKey(loadedFor), JSON.stringify([...open])))

  function setView(t: boolean) {
    treeView = t
    writeStored(viewKey(type), t ? 'tree' : 'list')
  }

  // What is asked on top of the list.
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  type Prompt = { title: string; message?: string; value?: string; action: string; options?: string[]; category?: boolean; answer: (v: string) => void }
  let prompt: Prompt | null = $state(null)
  let removing: { path: string; count: number } | null = $state(null)
  let manage = $derived(!app.mobile)
  // The name of a filter being saved in the menu (decision 0099).
  let naming: string | null = $state(null)

  async function keepFilter(name: string) {
    if (await saveFilter(name, type, filterQuery(q))) app.notify(t('items.filter_saved', { name }))
  }

  let q = $derived(app.route.query)
  let selected = $derived(q.id ?? '')
  let editing = $derived(q.edit ?? '')
  // Hidden by Ctrl+B while an item is open (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, !!selected || !!editing, app.mobile))
  let listWidth = $derived(app.columnWidths['items.list'])

  // The filters (lib/itemquery.ts, decision 0099), as one string, so that
  // selecting an item (q.id) does not load the list again.
  let fq = $derived(filterQuery(q))
  let status = $derived(q.status ?? '')
  let category = $derived(q.category ?? '')
  let weekStart = $derived((app.settings?.week_start || 'monday') as WeekStart)
  // The saved filter shown, if any: no need to offer to save it again.
  let saved = $derived(savedFilters().some((f) => isSavedRoute('items', type ? [type] : [], q, f)))
  // The order: the address's, else the one last chosen for this type (decision 0061).
  let orderSaved = $state(0)
  let order = $derived.by(() => {
    void orderSaved
    return orderOf(q, parseStored(readStored(storageKey(type))))
  })
  let sort = $derived(order.sort)
  let pinnedFirst = $derived(order.pinnedFirst)
  let statusChoices = $derived(type ? choices(type, 'status') : null)

  $effect(() => {
    void app.version
    // The tree shows every category: the category filter is the list's.
    const f = { ...filterOf(type, Object.fromEntries(new URLSearchParams(fq)), new Date(), weekStart), pinned_first: pinnedFirst, sort, limit: treeView ? 5000 : 500 }
    if (treeView) {
      f.category = ''
      f.no_category = false
    }
    ItemService.List(f)
      .then((v) => {
        items = v ?? []
        error = ''
        sel = kept(sel, items.map((it) => it.id))
      })
      .catch((e) => (error = message(e)))
  })
  $effect(() => {
    void app.version
    ItemService.Notebooks().then((v) => (notebooks = v ?? []))
    ItemService.Tags().then((v) => (tags = v ?? []))
    if (categorized(type)) {
      ItemService.Categories(type).then((v) => (categories = v ?? []))
      ItemService.CategoryTree(type).then((v) => (tree = v ?? []))
    }
  })

  function readStored(k: string): string | null {
    try {
      return localStorage.getItem(k)
    } catch {
      return null
    }
  }

  function writeStored(k: string, v: string) {
    try {
      localStorage.setItem(k, v)
    } catch {
      // storage unavailable: kept until the list is left
    }
  }

  /** setOrder remembers the order for this type and shows it; the selected item stays. */
  function setOrder(o: Order) {
    try {
      localStorage.setItem(storageKey(type), JSON.stringify(o))
    } catch {
      // storage unavailable: the address keeps the order until the list is left
    }
    orderSaved++
    const p = new URLSearchParams(q)
    p.set('sort', o.sort)
    p.set('pinned', o.pinnedFirst ? 'top' : 'off')
    go(href('items', type || undefined) + '?' + p.toString())
  }

  /** with sets (or clears) a query parameter of this list. */
  function withQuery(key: string, value: string): string {
    return withQueries({ [key]: value })
  }

  /** withQueries sets (or clears, with "") several query parameters at once. */
  function withQueries(set: Record<string, string>): string {
    const p = new URLSearchParams(q)
    for (const [key, value] of Object.entries(set)) {
      if (value) p.set(key, value)
      else p.delete(key)
    }
    if (!('id' in set)) p.delete('id')
    p.delete('edit') // another item or another list leaves the editor; its text is kept
    const s = p.toString()
    return href('items', type || undefined) + (s ? '?' + s : '')
  }

  function key(e: KeyboardEvent, order: string[] = items.map((it) => it.id)) {
    if (e.key === 'Escape' && sel.ids.length) {
      sel = none
      e.preventDefault()
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const i = order.indexOf(selected)
    const next = order[e.key === 'ArrowDown' ? Math.min(i + 1, order.length - 1) : Math.max(i - 1, 0)]
    if (next) go(withQuery('id', next))
    e.preventDefault()
  }

  /** clickItem selects with Ctrl or Shift held (desktop); a plain click opens. */
  function clickItem(e: MouseEvent, id: string) {
    if (!manage) return
    const m = mods(e)
    if (!selecting(m)) return
    e.preventDefault()
    pick(id, m, items.map((it) => it.id))
  }

  function pick(id: string, m: Mods, order: string[]) {
    // The item open counts as picked: Ctrl+click on another selects both.
    const base = sel.ids.length === 0 && selected && order.includes(selected) ? { ids: [selected], anchor: selected } : sel
    sel = select(base, id, order, m)
  }

  // i18n: count.*
  // i18n: this.*
  let kind = $derived(type && has(`count.${type}`) ? type : 'item')
  function counted(n: number): string {
    return tx(`count.${kind}`, { n })
  }

  /** paths are every category in the tree, for suggestions. */
  let paths = $derived.by(() => {
    const out: string[] = []
    const walk = (ns: CategoryNode[]) => ns.forEach((n) => (out.push(n.path), walk(n.children ?? [])))
    walk(tree)
    return out
  })

  function ask(p: Prompt) {
    prompt = p
  }

  /** setMany changes the items, then says how many changed. */
  async function setMany(ids: string[], exprs: string[], done: (n: number) => string) {
    const n = await attempt(ItemService.SetMany(ids, exprs))
    if (n === undefined) return
    app.notify(n === 0 ? t('items.nothing_to_change') : done(n))
  }

  /** act runs an action of the Actions menu on ids. */
  async function act(action: string, ids: string[]) {
    const which = ids.length === 1 ? tx(`this.${kind}`) : counted(ids.length)
    if (action.startsWith('notebook:')) {
      const slug = action.slice('notebook:'.length)
      return setMany(ids, ['collection=' + slug], (n) => t('items.moved_to', { count: counted(n), to: slug }))
    }
    switch (action) {
      case 'category':
        return ask({
          title: t('items.move_to_category', { which }),
          message: t('items.category.hint'),
          action: t('common.move'),
          options: paths,
          category: true,
          answer: (c) => {
            if (treeView) open = openTo(open, joinPath(c, 'x'))
            setMany(ids, ['category=' + c], (n) => t('items.moved_to', { count: counted(n), to: c }))
          },
        })
      case 'nocategory':
        return setMany(ids, ['category='], (n) => t('items.without_category', { count: counted(n) }))
      case 'tag':
      case 'untag': {
        const add = action === 'tag'
        const own = [...new Set(items.filter((it) => ids.includes(it.id)).flatMap((it) => it.tags ?? []))].filter((tag): tag is string => !!tag).sort()
        return ask({
          title: add ? t('items.tag.add', { which }) : t('items.tag.remove', { which }),
          action: add ? t('common.add') : t('common.remove'),
          options: add ? tags.map((tag) => tag.name) : own,
          answer: (tag) =>
            setMany(ids, [(add ? 'tags+=' : 'tags-=') + tag], (n) => t(add ? 'items.tagged' : 'items.untagged', { count: counted(n) })),
        })
      }
      case 'pin':
      case 'unpin':
        return setMany(ids, ['pinned=' + (action === 'pin')], (n) => t(action === 'pin' ? 'items.pinned' : 'items.unpinned', { count: counted(n) }))
      case 'archive':
      case 'unarchive':
        return setMany(ids, ['archived=' + (action === 'archive')], (n) => t(action === 'archive' ? 'items.archived' : 'items.unarchived', { count: counted(n) }))
      case 'delete': {
        const ok = await confirmDialog({
          title: t('items.delete.title', { which }),
          message: t('items.delete.message'),
          confirm: t('common.delete'),
          danger: true,
        })
        if (!ok) return
        if ((await attempt(ItemService.DeleteMany(ids), t('items.deleted', { count: counted(ids.length) }))) === undefined) return
        sel = none
        if (ids.includes(selected)) go(withQuery('id', ''))
      }
    }
  }

  /** The items to act on from a right click on it: the selection when it is in it. */
  function target(id: string): string[] {
    if (sel.ids.includes(id)) return sel.ids
    sel = { ids: [id], anchor: id }
    return [id]
  }

  function itemMenu(it: ItemSummary, x: number, y: number) {
    const ids = target(it.id)
    const one = ids.length === 1
    menu = {
      x,
      y,
      entries: [
        ...(one ? [{ label: t('common.open'), action: () => go(withQuery('id', it.id)) }] : []),
        ...(categorized(type)
          ? [
              { label: t('items.menu.move_category'), action: () => act('category', ids) },
              { label: t('items.menu.remove_category'), action: () => act('nocategory', ids) },
            ]
          : []),
        null,
        { label: t('items.menu.add_tag'), action: () => act('tag', ids) },
        one && it.pinned ? { label: t('items.menu.unpin'), action: () => act('unpin', ids) } : { label: t('items.menu.pin'), action: () => act('pin', ids) },
        one && it.archived
          ? { label: t('items.menu.unarchive'), action: () => act('unarchive', ids) }
          : { label: t('items.menu.archive'), action: () => act('archive', ids) },
        null,
        { label: one ? t('items.menu.delete') : t('items.menu.delete_n', { count: counted(ids.length) }), action: () => act('delete', ids), danger: true },
      ],
    }
  }

  function newCategory(parent: string) {
    ask({
      title: parent ? t('categories.new_in', { parent }) : t('categories.new'),
      message: t('categories.kept', { type: typeName(kind).toLowerCase() }),
      action: t('common.create'),
      category: true,
      answer: async (name) => {
        const path = joinPath(parent, name)
        const added = await attempt(ItemService.AddCategory(type, path))
        if (added === false) app.notify(t('categories.exists', { path }))
        open = openTo(open, joinPath(path, 'x'))
      },
    })
  }

  async function moveCategory(from: string, to: string) {
    const n = await attempt(ItemService.MoveCategory(type, from, to))
    if (n === undefined) return
    open = openTo(renamed(open, from, to), to)
    app.notify(t('categories.moved', { from, to }) + (n ? ` (${counted(n)})` : ''))
  }

  function categoryMenu(r: TreeRow | null, x: number, y: number) {
    if (!r || r.kind === 'none') {
      menu = { x, y, entries: [{ label: t('categories.menu.new'), action: () => newCategory('') }] }
      return
    }
    if (r.kind === 'item' && r.item) return itemMenu(r.item, x, y)
    const path = r.path
    const inIt = items.filter((it) => it.category && under(it.category, path)).map((it) => it.id)
    menu = {
      x,
      y,
      entries: [
        { label: t('categories.menu.new_inside'), action: () => newCategory(path) },
        {
          label: t('common.rename_ellipsis'),
          action: () =>
            ask({
              title: t('categories.rename', { path }),
              value: levelOf(path),
              action: t('common.rename'),
              category: true,
              answer: (name) => moveCategory(path, joinPath(parentOf(path), name)),
            }),
        },
        {
          label: t('common.move_to'),
          action: () =>
            ask({
              title: t('categories.move', { path }),
              message: t('categories.move.hint'),
              value: path,
              action: t('common.move'),
              options: paths.filter((p) => !under(p, path)).map((p) => joinPath(p, levelOf(path))),
              category: true,
              answer: (to) => moveCategory(path, to),
            }),
        },
        { label: t('categories.select', { type: typesName(kind).toLowerCase() }), action: () => (sel = { ids: inIt, anchor: inIt[0] ?? '' }), disabled: inIt.length === 0 },
        null,
        { label: t('common.remove_ellipsis'), action: () => (removing = { path, count: r.count }), danger: true },
      ],
    }
  }

  async function dropItems(ids: string[], c: string) {
    if (c) open = openTo(open, joinPath(c, 'x'))
    await setMany(ids, ['category=' + c], (n) => (c ? t('items.moved_to', { count: counted(n), to: c }) : t('items.without_category', { count: counted(n) })))
    sel = none
  }

  async function removeCategory(path: string, to: string) {
    const n = await attempt(ItemService.RemoveCategory(type, path, to))
    if (n === undefined) return
    open = new Set([...open].filter((k) => !(k.startsWith('c:') && under(k.slice(2), path))))
    if (n) open = openTo(renamed(open, path, to), to ? joinPath(to, 'x') : '')
    app.notify(
      !n
        ? t('categories.removed', { path })
        : to
          ? t('categories.removed_into', { path, count: counted(n), to })
          : t('categories.removed_none', { path, count: counted(n) }),
    )
  }



</script>

<div class="split" class:open={!!selected || !!editing} class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
  <section class="pane">
    {#if !app.mobile}<Splitter column="items.list" label={t('items.resize_list')} />{/if}
    <div class="toolbar">
      <h1>{type ? typesName(type) : t('nav.items')}</h1>
      <span class="spacer"></span>
      {#if categorized(type)}
        <IconButton icon={List} label={t('items.view.list')} pressed={!treeView} onclick={() => setView(false)} />
        <IconButton icon={ListTree} label={t('items.view.tree')} pressed={treeView} onclick={() => setView(true)} />
      {/if}
      {#if type === 'board'}
        <IconButton kind="primary" icon={Plus} label={t('nav.new', { type: typeName('board') })} onclick={() => newBoard(q.notebook ?? '')} />
      {:else if type}
        <IconButton kind="primary" icon={Plus} label={t('nav.new', { type: typeName(type) })} onclick={() => openDraft(ItemService.New(type, q.notebook ?? ''))} />
      {/if}
    </div>
    <div class="row filters grid">
      <select value={q.notebook ?? ''} onchange={(e) => go(withQuery('notebook', e.currentTarget.value))} aria-label={t('items.notebook')}>
        <option value="">{t('items.all_notebooks')}</option>
        {#each notebooks as n (n.slug)}<option value={n.slug}>{n.name || n.slug}</option>{/each}
      </select>
      <select value={q.tag ?? ''} onchange={(e) => go(withQuery('tag', e.currentTarget.value))} aria-label={t('items.tag')}>
        <option value="">{t('items.all_tags')}</option>
        {#each tags as t (t.name)}<option value={t.name}>#{t.name} ({t.count})</option>{/each}
        {#if q.tag && !tags.some((t) => t.name === q.tag)}<option value={q.tag}>#{q.tag}</option>{/if}
      </select>
      {#if categorized(type) && !treeView}
        <select
          value={q.uncategorized ? '-' : category}
          onchange={(e) => {
            const v = e.currentTarget.value
            go(v === '-' ? withQueries({ category: '', uncategorized: '1' }) : withQueries({ category: v, uncategorized: '' }))
          }}
          aria-label={t('items.category')}
        >
          <option value="">{t('items.all_categories')}</option>
          <option value="-">{t('items.no_category')}</option>
          {#each categoryOptions(categories) as c (c.name.toLowerCase())}
            <option value={c.name}>{'\u2003'.repeat(c.depth)}{c.label} ({c.count})</option>
          {/each}
          {#if category && !categories.some((c) => c.name.toLowerCase().startsWith(category.toLowerCase()))}
            <option value={category}>{category}</option>
          {/if}
        </select>
      {/if}
      {#if statusChoices}
        <select value={status} onchange={(e) => go(withQuery('status', e.currentTarget.value))} aria-label={type === 'article' ? t('items.read_status') : t('items.status')}>
          <option value="">{type === 'article' ? t('items.any_read_status') : t('items.any_status')}</option>
          {#each statusChoices as s (s)}<option value={s}>{statusName(s)}</option>{/each}
        </select>
      {/if}
      <select value={q.archived ?? ''} onchange={(e) => go(withQuery('archived', e.currentTarget.value))} aria-label={t('items.archived_filter')}>
        <option value="">{t('items.not_archived')}</option>
        <option value="only">{t('items.archived_only')}</option>
        <option value="include">{t('items.archived_both')}</option>
      </select>
      <select value={q.period ?? ''} onchange={(e) => go(withQuery('period', e.currentTarget.value))} aria-label={t('items.period')}>
        <option value="">{t('items.period.any')}</option>
        <!-- i18n: items.period.* -->
        {#each periods as p (p)}<option value={p}>{tx(`items.period.${p}`)}</option>{/each}
      </select>
    </div>
    <div class="row order">
      {#if sel.ids.length && manage}
      <ItemActions
        count={sel.ids.length}
        categorized={categorized(type)}
        {notebooks}
        onaction={(a) => act(a, sel.ids)}
        onclear={() => (sel = none)}
      />
      {:else}
      <select value={sort} onchange={(e) => setOrder({ sort: e.currentTarget.value as Order['sort'], pinnedFirst })} aria-label={t('items.sort')}>
        {#each sorts as [v, label] (v)}<option value={v}>{t(label)}</option>{/each}
      </select>
      <IconButton
        icon={pinnedFirst ? Pin : PinOff}
        label={pinnedFirst ? t('items.pinned_top.on') : t('items.pinned_top.off')}
        pressed={pinnedFirst}
        onclick={() => setOrder({ sort, pinnedFirst: !pinnedFirst })}
      />
      <Chip label={t('items.pinned_only')} icon={Pin} active={q.only === 'pinned'} onclick={() => go(withQuery('only', q.only === 'pinned' ? '' : 'pinned'))} />
      {#if manage && hasFilter(q) && !saved}
        <IconButton
          icon={ListFilterPlus}
          label={t('items.save_filter')}
          onclick={() => (naming = defaultName(type, q, typesName, (slug) => notebooks.find((n) => n.slug === slug)?.name || slug))}
        />
      {/if}
      {/if}
    </div>
    {#if error}<p class="error">{error}</p>{/if}
    {#if treeView}
    <CategoryTree
      nodes={tree}
      {items}
      bind:open
      selectedId={selected}
      {sel}
      {manage}
      hrefFor={(id) => withQuery('id', id)}
      onselect={pick}
      onkey={key}
      ondropitems={dropItems}
      ondropcategory={moveCategory}
      oncontext={categoryMenu}
    />
    {:else}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <ul class="list" tabindex="0" onkeydown={(e) => key(e)}>
      {#each items as it (it.id)}
        <li class:selected={it.id === selected} class:picked={sel.ids.includes(it.id)}>
          <a
            href={withQuery('id', it.id)}
            onclick={(e) => clickItem(e, it.id)}
            oncontextmenu={(e) => {
              if (!manage) return
              e.preventDefault()
              itemMenu(it, e.clientX, e.clientY)
            }}
          >
            <div class="row">
              {#if it.pinned}<span class="pin" title={t('items.pin.label')} aria-label={t('items.pin.label')}><Pin size={14} /></span>{/if}
              {#if it.published}<span class="pin" title={t('items.published')} aria-label={t('items.published.label')}><Globe size={14} /></span>{/if}
              <strong class="title">{it.title || '(untitled)'}</strong>
              <span class="spacer"></span>
              {#if !type}<span class="chip">{it.board ? 'whiteboard' : it.type}</span>{/if}
              {#if it.status}<span class="chip">{it.status}</span>{/if}
            </div>
            {#if it.excerpt}<div class="muted excerpt">{it.excerpt}</div>{/if}
            <div class="muted small">
              {#if it.category}<span class="category">{it.category}</span>{' · '}{/if}{new Date(it.updated).toLocaleDateString(locale())} · {it.notebook}{#each it.tags as tag (tag)}&nbsp;#{tag}{/each}
            </div>
          </a>
        </li>
      {:else}
        <li class="empty">{t('items.empty')}</li>
      {/each}
    </ul>
    {/if}
  </section>
  {/if}
  <section class="detail">
    {#if selected || editing}
      {#if app.mobile}
        <a class="back" href={withQuery('id', '')}><ChevronLeft size={20} />{type ? typesName(type) : t('nav.items')}</a>
      {/if}
      {#if selected}
        {#key selected}<ItemView id={selected} edit={editing} />{/key}
      {:else}
        <!-- a new item: nothing saved yet, so no properties beside it -->
        {#key editing}<Edit id={editing} embedded panels={['list']} />{/key}
      {/if}
    {:else}
      <p class="empty">{t('items.select')}</p>
    {/if}
  </section>
</div>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if prompt}
  {@const p = prompt}
  <PromptDialog
    title={p.title}
    message={p.message}
    value={p.value}
    action={p.action}
    options={p.options}
    check={p.category ? categoryProblem : (s) => (s.includes(',') ? t('items.tag.one') : '')}
    normalize={p.category ? normalizeCategory : (s) => s.trim()}
    onanswer={(v) => {
      const answer = p.answer // p follows prompt: read it before closing
      prompt = null
      if (v !== null) answer(v)
    }}
  />
{/if}
{#if naming !== null}
  <PromptDialog
    title={t('items.save_filter')}
    message={t('items.save_filter.message')}
    value={naming}
    action={t('common.save')}
    requireChange={false}
    check={(s) => (s.trim().length > 80 ? t('items.save_filter.long') : '')}
    onanswer={(v) => {
      naming = null
      if (v !== null) keepFilter(v)
    }}
  />
{/if}
{#if removing}
  {@const r = removing}
  <RemoveCategoryDialog
    path={r.path}
    count={r.count}
    {kind}
    onanswer={(to) => {
      const path = r.path // r follows removing: read it before closing
      removing = null
      if (to !== null) removeCategory(path, to)
    }}
  />
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, minmax(18rem, 26rem)) 1fr;
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: 1fr;
  }
  .pane {
    position: relative;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--border);
    padding: 1rem 0 0;
    min-height: 0;
  }
  .pane > .toolbar,
  .filters,
  .pane > p {
    padding: 0 1rem;
  }
  .filters,
  .order {
    margin-bottom: 0.75rem;
  }
  .pane > .order {
    padding: 0 1rem;
    flex-wrap: nowrap;
    min-height: 2.25rem; /* the sort select's: the Actions bar in its place moves no row */
  }
  .order > :global(.selection) {
    flex: 1;
    align-self: stretch;
  }
  .order select {
    flex: 1;
    min-width: 0;
  }
  /* Side by side while each keeps its words; one under another in a narrow list (decision 0060). */
  .filters select {
    flex: 1 1 9rem;
    min-width: 0;
  }
  /* Notes have four filters: two by two, or one per row in a narrow list. */
  .filters.grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 10rem), 1fr));
  }
  ul {
    overflow-y: auto;
    flex: 1;
    border-top: 1px solid var(--border);
  }
  ul:focus {
    outline: none;
  }
  .pin {
    display: inline-flex;
    flex: none;
    align-self: center;
    color: var(--accent);
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .excerpt {
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
  .small {
    font-size: 0.8em;
  }
  .category {
    color: var(--accent);
  }
  li.picked > a {
    background: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  .detail {
    min-width: 0;
    overflow: hidden;
  }
  .back {
    display: none;
  }

  /* The phone: one pane at a time. */
  :global(html.mobile) .split {
    grid-template-columns: 1fr;
  }
  :global(html.mobile) .split.open > .pane,
  :global(html.mobile) .split:not(.open) > .detail {
    display: none;
  }
  :global(html.mobile) .pane {
    border-right: none;
    padding-top: 0.75rem;
  }
  :global(html.mobile) .pane > .toolbar,
  :global(html.mobile) .pane > .order,
  :global(html.mobile) .filters {
    padding: 0 0.9rem;
  }
  :global(html.mobile) .filters select {
    flex: 1 1 8rem;
  }
  :global(html.mobile) .detail {
    display: flex;
    flex-direction: column;
  }
  :global(html.mobile) .detail > :global(:last-child) {
    flex: 1;
    min-height: 0;
  }
  :global(html.mobile) .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.6rem 0.5rem 0.2rem;
  }
</style>
