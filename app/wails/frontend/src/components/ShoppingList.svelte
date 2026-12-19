<script lang="ts">
  // Shopping lists on Today (decision 0066): task lists this device chose
  // as shopping lists (Settings → Tasks). Since v0.9 (phase C) they show
  // together, the same thing on several lists (or twice on one) as one row
  // with ×2, unless one list is picked. Type what to buy and Enter adds it;
  // ticking it off completes its tasks, and the row stays ticked (untick
  // reopens them) until Clear checked. Each entry is a task of its own, so
  // two devices adding and ticking at the same time never conflict.
  import { locale, t } from '../lib/i18n.svelte'
  import Columns3 from '@lucide/svelte/icons/columns-3'
  import Plus from '@lucide/svelte/icons/plus'
  import ShoppingCart from '@lucide/svelte/icons/shopping-cart'
  import IconButton from './IconButton.svelte'
  import { TaskService, message, type Collection, type Task } from '../lib/api'
  import { startOfWeek, type WeekStart } from '../lib/dates'
  import { href } from '../lib/route'
  import { allLists, openTab, tabKey } from '../lib/shopping'
  import { app, attempt, go } from '../lib/state.svelte'
  import { boughtSince, mergeBuys, type Buy } from '../lib/today'

  let { count = $bindable(0) }: { count?: number } = $props()

  let lists: Collection[] = $state([])
  let tab = $state('')
  let tasks: Task[] = $state([])
  let entry = $state('')
  let naming = $state(false)
  let newName = $state('')
  let error = $state('')
  let loaded = $state(false)
  // Rows ticked here: they stay, ticked, until Clear checked.
  let checked: Buy[] = $state([])

  function readTab(): string | null {
    try {
      return localStorage.getItem(tabKey)
    } catch {
      return null
    }
  }

  $effect(() => {
    void app.version
    TaskService.ShoppingLists()
      .then((v) => {
        lists = v ?? []
        tab = openTab(lists, tab || readTab())
        loaded = true
        error = ''
      })
      .catch((e) => (error = message(e)))
  })

  let slugs = $derived(tab === allLists ? lists.map((l) => l.slug) : tab ? [tab] : [])

  // The lists' tasks, open and done (for "bought this week").
  $effect(() => {
    void app.version
    const want = slugs
    if (!want.length) return void (tasks = [])
    TaskService.List({ show: 'all', lists: want, category: '' })
      .then((v) => want === slugs && (tasks = v ?? []))
      .catch((e) => (error = message(e)))
  })

  let open = $derived(mergeBuys(tasks.filter((x) => !x.done && x.status !== 'CANCELLED'), locale()))
  let rows = $derived(
    [...open.filter((b) => !checked.some((c) => c.key === b.key)).map((b) => ({ b, done: false })), ...checked.map((b) => ({ b, done: true }))].sort((x, y) =>
      x.b.summary.localeCompare(y.b.summary, locale(), { sensitivity: 'base' }),
    ),
  )
  let weekStart = $derived((app.settings?.week_start || 'monday') as WeekStart)
  let bought = $derived(boughtSince(tasks, startOfWeek(new Date(), weekStart)))
  $effect(() => {
    count = rows.filter((r) => !r.done).length
  })
  let addTo = $derived(tab === allLists ? lists[0] : lists.find((l) => l.slug === tab))

  function choose(slug: string) {
    tab = slug
    checked = []
    try {
      localStorage.setItem(tabKey, slug)
    } catch {
      // the choice is not remembered
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault()
    const text = entry.trim()
    if (!text || !addTo) return
    entry = '' // at once, so the next one can be typed
    const t = await attempt(TaskService.Save({ id: '', list: addTo.slug, summary: text, due: { date: '', time: '' }, priority: 0, body: '' }))
    if (!t) entry = text
  }

  async function tick(b: Buy, done: boolean) {
    if (done) {
      checked = [...checked, b]
      for (const id of b.ids) await attempt(TaskService.Complete(id))
    } else {
      checked = checked.filter((c) => c.key !== b.key)
      for (const id of b.ids) await attempt(TaskService.Reopen(id))
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault()
    const name = newName.trim()
    if (!name) return
    const next = await attempt(TaskService.NewShoppingList(name), t('shopping.created', { name }))
    if (!next) return
    lists = next
    choose(next[next.length - 1].slug)
    newName = ''
    naming = false
  }

  /** focus puts the cursor in the new list's name when "+" opens it. */
  function focus(el: HTMLInputElement) {
    if (lists.length) el.focus()
  }

  function listNames(b: Buy): string {
    return b.lists.map((s) => lists.find((l) => l.slug === s)?.name ?? s).join(', ')
  }
</script>

<section class="card shopping">
  <header>
    <h2>{t('shopping.title')}</h2>
    {#if loaded && lists.length}<span class="n">{count}</span>{/if}
    {#if lists.length > 1}
      <select value={tab} onchange={(e) => choose(e.currentTarget.value)} aria-label={t('shopping.lists')}>
        <option value={allLists}>{t('shopping.all_lists')}</option>
        {#each lists as l (l.id)}<option value={l.slug}>{l.name}</option>{/each}
      </select>
    {/if}
    <span class="spacer"></span>
    {#if lists.length}<IconButton flat icon={Columns3} label={t('shopping.open')} onclick={() => go(href('shopping'))} />{/if}
    <IconButton flat icon={Plus} label={t('shopping.new')} onclick={() => (naming = !naming)} pressed={naming} />
  </header>
  {#if error}<p class="error">{error}</p>{/if}
  {#if naming || (loaded && lists.length === 0)}
    <form class="row new" onsubmit={create}>
      <input use:focus bind:value={newName} placeholder={lists.length ? t('shopping.new.name') : t('shopping.new.first')} aria-label={t('shopping.new.label')} />
      <button class="primary" type="submit" disabled={!newName.trim()}>{t('common.create')}</button>
    </form>
    {#if lists.length === 0}
      <p class="muted small">
        {t('shopping.choose')} <a href={href('settings', 'tasks')}>{t('shopping.settings')}</a>.
      </p>
    {/if}
  {/if}
  {#if lists.length}
    <form class="add" onsubmit={add}>
      <Plus size={15} />
      <input
        bind:value={entry}
        placeholder={lists.length > 1 ? t('shopping.add', { list: addTo?.name ?? t('shopping.the_list') }) : t('shopping.add.short')}
        aria-label={t('shopping.add.label')}
        enterkeyhint="done"
      />
    </form>
    <ul class="buys">
      {#each rows as { b, done } (b.key)}
        <li class:done title={lists.length > 1 ? listNames(b) : undefined}>
          <label>
            <input type="checkbox" checked={done} aria-label={t('shopping.bought', { item: b.summary })} onchange={(e) => tick(b, e.currentTarget.checked)} />
            <span class="what">{b.summary}</span>
          </label>
          {#if b.ids.length > 1}<span class="times" title={t('shopping.times', { n: b.ids.length })}>×{b.ids.length}</span>{/if}
        </li>
      {:else}
        <li class="muted pad"><ShoppingCart size={14} /> {t('shopping.empty')}</li>
      {/each}
    </ul>
    <footer>
      <span class="muted">{t('shopping.bought_week', { n: bought })}</span>
      <span class="spacer"></span>
      <button class="link strong" disabled={!checked.length} onclick={() => (checked = [])}>{t('shopping.clear_checked')}</button>
    </footer>
  {/if}
</section>

<style>
  .shopping {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 1rem 1.25rem 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin-bottom: 0.6rem;
  }
  header h2 {
    margin: 0;
  }
  .n {
    color: var(--fg-faint);
  }
  header select {
    padding: 0.15rem 1.6rem 0.15rem 0.6rem;
    font-size: var(--text-sm);
  }
  .add {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--pane);
    color: var(--fg-faint);
  }
  .add input {
    flex: 1;
    min-width: 0;
    border: none;
    background: transparent;
    box-shadow: none;
    outline: none;
  }
  .new {
    flex-wrap: nowrap;
    margin-bottom: 0.5rem;
  }
  .new input {
    flex: 1;
    min-width: 0;
  }
  .buys {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    margin: 0.5rem 0 0;
    padding: 0;
    columns: 2;
    column-gap: 1rem;
    list-style: none;
  }
  .buys li {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    break-inside: avoid;
  }
  label {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 0.55rem;
    min-width: 0;
    padding: 0.4rem 0;
    color: var(--fg);
    font-size: inherit;
    font-weight: normal;
    cursor: pointer;
  }
  label input {
    flex: none;
    width: 1rem;
    height: 1rem;
    margin: 0;
    accent-color: var(--accent);
  }
  .what {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .done .what {
    color: var(--fg-faint);
    text-decoration: line-through;
  }
  .times {
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
  .pad {
    padding: 0.5rem 0;
  }
  footer {
    display: flex;
    align-items: center;
    margin-top: 0.5rem;
    padding: 0.75rem 0;
    border-top: 1px solid var(--border);
    font-size: var(--text-sm);
  }
  .strong {
    font-weight: 600;
  }
  .small {
    font-size: 0.85em;
  }
  /* The phone: one column, rows a finger can tick. */
  :global(html.mobile) .buys {
    columns: 1;
  }
  :global(html.mobile) label {
    padding: 0.7rem 0;
  }
  :global(html.mobile) label input {
    width: 1.2rem;
    height: 1.2rem;
  }
</style>
