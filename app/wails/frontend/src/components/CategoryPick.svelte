<script lang="ts">
  // An item's category in its breadcrumb (decision 0127): a click opens the
  // categories of its type, empty ones too, as a tree, with a field that narrows them or
  // takes a new one. Arrows move, Enter picks, Escape closes.
  import { t } from '../lib/i18n.svelte'
  import { ItemService, message } from '../lib/api'
  import { categoryChoices, categoryOptions, categoryProblem } from '../lib/categories'
  import { allPaths } from '../lib/categorytree'
  import { crumbs } from '../lib/itemview'
  import { app } from '../lib/state.svelte'
  import PickButton from './ui/PickButton.svelte'
  import Popover from './ui/Popover.svelte'

  let { type, value, onpick }: { type: string; value: string; onpick: (category: string) => void } = $props()

  let anchor: HTMLElement | undefined = $state()
  let open = $state(false)
  let typed = $state('')
  let at = $state(0)
  let cats: string[] = $state([])
  let list: HTMLElement | undefined = $state()

  let shownValue = $derived(
    crumbs(value)
      .map((c) => c.label)
      .join(' › '),
  )
  let choices = $derived(categoryChoices(categoryOptions(cats.map((name) => ({ name, count: 0 }))), typed))
  let problem = $derived(choices.create ? categoryProblem(choices.create) : '')
  // One list for the arrows: no category, those that exist, the new one.
  let rows = $derived([
    ...(value && !typed.trim() ? [{ name: '', label: t('items.no_category'), depth: 0, kind: 'none' }] : []),
    ...choices.shown.map((o) => ({ name: o.name, label: typed.trim() ? o.name : o.label, depth: typed.trim() ? 0 : o.depth, kind: 'one' })),
    ...(choices.create && !problem ? [{ name: choices.create, label: t('item.category.new', { name: choices.create }), depth: 0, kind: 'new' }] : []),
  ])

  async function toggle() {
    if (open) return void (open = false)
    try {
      cats = allPaths((await ItemService.CategoryTree(type)) ?? [])
    } catch (e) {
      return app.notify(message(e), true)
    }
    typed = ''
    open = true
    at = Math.max(
      0,
      rows.findIndex((r) => r.name === value),
    )
    queueMicrotask(reveal)
  }

  function pick(name: string) {
    open = false
    if (name !== value) onpick(name)
  }

  const reveal = () => list?.children[at]?.scrollIntoView({ block: 'nearest' })

  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') at = Math.min(at + 1, rows.length - 1)
    else if (e.key === 'ArrowUp') at = Math.max(at - 1, 0)
    else if (e.key === 'Enter') {
      if (rows[at]) pick(rows[at].name)
    } else return
    e.preventDefault()
    queueMicrotask(reveal)
  }
</script>

<PickButton bind:el={anchor} label={t('items.category')} value={shownValue} popup="dialog" empty={!value} onclick={toggle}>
  <span class="value">{shownValue || t('items.category')}</span>
</PickButton>

{#if open && anchor}
  <Popover {anchor} label={t('items.category')} width="20rem" onclose={() => (open = false)}>
    <input
      bind:value={typed}
      oninput={() => (at = 0)}
      onkeydown={key}
      placeholder={t('item.category.find')}
      aria-label={t('item.category.find')}
      role="combobox"
      aria-expanded="true"
      aria-controls="category-choices"
      aria-activedescendant={rows[at] ? `category-choice-${at}` : undefined}
      spellcheck="false"
      autocomplete="off"
    />
    {#if problem}<p class="error">{problem}</p>{/if}
    <ul id="category-choices" role="listbox" aria-label={t('items.category')} bind:this={list}>
      {#each rows as r, i (r.kind + r.name)}
        <li id="category-choice-{i}" role="option" aria-selected={r.name === value}>
          <button
            type="button"
            tabindex="-1"
            class:at={i === at}
            class:on={r.kind === 'one' && r.name === value}
            class:quiet={r.kind === 'none'}
            style:padding-left="{0.6 + r.depth * 0.9}rem"
            onclick={() => pick(r.name)}
            onmousemove={() => (at = i)}>{r.label}</button
          >
        </li>
      {/each}
    </ul>
  </Popover>
{/if}

<style>
  .value {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  input {
    width: 100%;
  }
  .error {
    margin: 0.35rem 0 0;
    font-size: var(--text-sm);
  }
  ul {
    max-height: 18rem;
    overflow-y: auto;
    margin: 0.4rem 0 0;
    padding: 0;
    list-style: none;
  }
  li button {
    display: block;
    width: 100%;
    padding: 0.3rem 0.6rem;
    border: none;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg);
    font-weight: normal;
    text-align: left;
    overflow-wrap: anywhere;
  }
  li button.at {
    background: var(--bg-hover);
  }
  li button.on {
    color: var(--accent);
    font-weight: 600;
  }
  li button.quiet {
    color: var(--fg-muted);
  }
</style>
