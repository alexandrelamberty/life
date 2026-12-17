<script lang="ts">
  // An item's tags under its title (decision 0107): each a chip that
  // filters the list by it, × takes it away; "+ Tag" opens a field that
  // adds the tags typed (commas or spaces between them).
  import { t } from '../lib/i18n.svelte'
  import Plus from '@lucide/svelte/icons/plus'
  import { ItemService, type Item } from '../lib/api'
  import { tagList } from '../lib/fields'
  import { href } from '../lib/route'
  import { attempt, go } from '../lib/state.svelte'
  import Chip from './ui/Chip.svelte'

  let { item, onchange }: { item: Item; onchange: (it: Item) => void } = $props()

  let adding = $state(false)
  let text = $state('')
  let field: HTMLInputElement | undefined = $state()

  async function set(expr: string) {
    const it = await attempt(ItemService.Set(item.id, [expr]))
    if (it) onchange(it)
  }

  async function add(e: SubmitEvent) {
    e.preventDefault()
    const tags = tagList(text)
    text = ''
    adding = false
    if (tags.length) await set(`tags+=${tags.join(',')}`)
  }

  function open() {
    adding = true
    queueMicrotask(() => field?.focus())
  }

  function key(e: KeyboardEvent) {
    if (e.key !== 'Escape') return
    e.preventDefault()
    text = ''
    adding = false
  }
</script>

<div class="tags" role="list" aria-label={t('props.tags')}>
  {#each item.tags ?? [] as tag (tag)}
    <span role="listitem">
      <Chip
        tone="tag"
        label={`#${tag}`}
        title={t('item.tag.filter', { tag })}
        onclick={() => go(`${href('items', item.type)}?tag=${encodeURIComponent(tag)}`)}
        onremove={() => set(`tags-=${tag}`)}
      />
    </span>
  {/each}
  {#if adding}
    <form onsubmit={add}>
      <input
        bind:this={field}
        bind:value={text}
        onkeydown={key}
        onblur={() => !text.trim() && (adding = false)}
        placeholder={t('props.add_tags')}
        aria-label={t('props.add_tags')}
        spellcheck="false"
        autocomplete="off"
      />
    </form>
  {:else}
    <span role="listitem"><Chip icon={Plus} label={t('item.tag.add')} onclick={open} /></span>
  {/if}
</div>

<style>
  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }
  input {
    width: 12rem;
    padding: 0.15rem 0.5rem;
    font-size: var(--text-sm);
  }
</style>
