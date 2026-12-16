<script lang="ts">
  // Shopping lists on Today (decision 0066): task lists this device chose
  // as shopping lists (Settings → Tasks), one tab each. Type what to buy and
  // Enter adds it; ticking it off completes the task, which then leaves the
  // list. Each entry is a task of its own, so two devices adding and
  // ticking at the same time never conflict.
  import { t } from '../lib/i18n.svelte'
  import Plus from '@lucide/svelte/icons/plus'
  import ShoppingCart from '@lucide/svelte/icons/shopping-cart'
  import IconButton from './IconButton.svelte'
  import { TaskService, message, type Collection, type Task } from '../lib/api'
  import { href } from '../lib/route'
  import { openTab, tabKey } from '../lib/shopping'
  import { app, attempt } from '../lib/state.svelte'

  let lists: Collection[] = $state([])
  let tab = $state('')
  let items: Task[] = $state([])
  let entry = $state('')
  let naming = $state(false)
  let newName = $state('')
  let error = $state('')
  let loaded = $state(false)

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

  // The open tab's entries: open tasks of that list.
  $effect(() => {
    void app.version
    const slug = tab
    if (!slug) return void (items = [])
    TaskService.List({ show: 'open', lists: [slug], category: '' })
      .then((v) => slug === tab && (items = v ?? []))
      .catch((e) => (error = message(e)))
  })

  function choose(slug: string) {
    tab = slug
    try {
      localStorage.setItem(tabKey, slug)
    } catch {
      // the tab is not remembered
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault()
    const text = entry.trim()
    if (!text || !tab) return
    entry = '' // at once, so the next one can be typed
    const t = await attempt(TaskService.Save({ id: '', list: tab, summary: text, due: { date: '', time: '' }, priority: 0, body: '' }))
    if (!t) entry = text
  }

  async function tick(t: Task) {
    items = items.filter((x) => x.id !== t.id)
    await attempt(TaskService.Complete(t.id))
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

  function dot(l: Collection): string {
    return l.color ? `background: ${l.color}` : ''
  }
</script>

<section class="shopping">
  <div class="toolbar">
    <h2>{t('shopping.title')}</h2>
    <span class="spacer"></span>
    <IconButton flat icon={Plus} label={t('shopping.new')} onclick={() => (naming = !naming)} pressed={naming} />
  </div>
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
    {#if lists.length > 1}
      <div class="tabs" role="tablist" aria-label={t('shopping.lists')}>
        {#each lists as l (l.id)}
          <button role="tab" aria-selected={l.slug === tab} class:active={l.slug === tab} onclick={() => choose(l.slug)}>
            <span class="dot" style={dot(l)}></span>{l.name}
          </button>
        {/each}
      </div>
    {/if}
    <form class="add" onsubmit={add}>
      <input
        bind:value={entry}
        placeholder={t('shopping.add', { list: lists.find((l) => l.slug === tab)?.name ?? t('shopping.the_list') })}
        aria-label={t('shopping.add.label')}
        enterkeyhint="done"
      />
    </form>
    <ul class="list">
      {#each items as task (task.id)}
        <li class="item">
          <input type="checkbox" aria-label={t('shopping.bought', { item: task.summary })} onchange={() => tick(task)} />
          <span>{task.summary}</span>
        </li>
      {:else}
        <li class="muted pad"><ShoppingCart size={14} /> {t('shopping.empty')}</li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .toolbar {
    margin-bottom: 0.25rem;
  }
  .toolbar h2 {
    margin: 0;
  }
  .tabs {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
    margin-bottom: 0.4rem;
  }
  .tabs button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.2rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--bg-alt);
    color: var(--fg);
    font-size: 0.9em;
  }
  .tabs button.active {
    background: var(--bg-hover);
    border-color: var(--accent);
    font-weight: 600;
  }
  .dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .add input,
  .new input {
    width: 100%;
  }
  .new {
    flex-wrap: nowrap;
    margin-bottom: 0.4rem;
  }
  .new input {
    flex: 1;
    min-width: 0;
  }
  .add {
    margin-bottom: 0.25rem;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.45rem 0.6rem;
  }
  .pad {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.5rem 0.6rem;
  }
  .small {
    font-size: 0.85em;
  }
  /* The phone: rows a finger can tick. */
  :global(html.mobile) .item {
    padding: 0.7rem 0.6rem;
  }
  :global(html.mobile) .item input {
    width: 1.2rem;
    height: 1.2rem;
  }
</style>
