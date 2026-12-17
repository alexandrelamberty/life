<script lang="ts">
  // Backlinks and outgoing links of an object (section 13): with outgoing,
  // one list with each object's direction (decision 0107). On an item
  // (editable) the links field can be changed here: × removes a link, "Add a
  // link" searches everything. Links written in the text ([[id]]) are
  // changed by editing the text. While the item is edited, Insert and
  // dragging a link onto the text put a wikilink to it in the text, as the
  // Attachments panel does with files.
  import { locale, t } from '../lib/i18n.svelte'
  import TextCursorInput from '@lucide/svelte/icons/text-cursor-input'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right'
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import Plus from '@lucide/svelte/icons/plus'
  import X from '@lucide/svelte/icons/x'
  import IconButton from './IconButton.svelte'
  import Section from './ui/Section.svelte'
  import { ItemService, SearchService, type LinkedObject, type SearchResult } from '../lib/api'
  import { debounce } from '../lib/debounce'
  import { linkQuery, viaLabel } from '../lib/links'
  import { mergeLinks } from '../lib/itemview'
  import { linkMime, wikiLink } from '../lib/wikilink'
  import { routeFor } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'

  let {
    refId,
    outgoing = false,
    editable = false,
  }: { refId: string; outgoing?: boolean; editable?: boolean } = $props()

  let back: LinkedObject[] = $state([])
  let out: LinkedObject[] = $state([])
  let query = $state('')
  let found: SearchResult[] = $state([])
  let selected = $state(0)
  let input: HTMLInputElement | undefined = $state()
  let merged = $derived(mergeLinks(out, back, locale()))
  // i18n: links.dir.*
  const arrows = { both: ArrowLeftRight, to: ArrowRight, from: ArrowLeft }
  /** The editor of this item, when it is being edited beside this panel. */
  let ed = $derived(editable && app.editor?.id === refId ? app.editor : null)
  const notEditing = $derived(t('links.not_editing'))

  function drag(e: DragEvent, l: LinkedObject) {
    if (!e.dataTransfer) return
    e.dataTransfer.setData(linkMime, l.ref)
    e.dataTransfer.setData('text/plain', wikiLink(l.ref))
    e.dataTransfer.effectAllowed = 'copy'
  }

  $effect(() => {
    void app.version
    const r = refId
    ItemService.Backlinks(r).then((v) => r === refId && (back = v ?? []))
    if (outgoing) ItemService.Outgoing(r).then((v) => r === refId && (out = v ?? []))
  })

  const search = debounce(async (text: string) => {
    const q = linkQuery(text)
    if (!q) {
      found = []
      return
    }
    try {
      const rs = (await SearchService.Query(q, 8)) ?? []
      found = rs.filter((x) => x.ref !== refId)
      selected = 0
    } catch {
      found = [] // half-typed query syntax: no suggestions yet
    }
  }, 150)

  async function add(r: SearchResult) {
    query = ''
    found = []
    await attempt(ItemService.Link(refId, r.ref), t('links.linked', { title: r.title }))
  }

  async function remove(l: LinkedObject) {
    await attempt(ItemService.Unlink(refId, l.ref), t('links.removed'))
  }

  function key(e: KeyboardEvent) {
    if (!found.length) return
    if (e.key === 'ArrowDown') selected = Math.min(selected + 1, found.length - 1)
    else if (e.key === 'ArrowUp') selected = Math.max(selected - 1, 0)
    else if (e.key === 'Enter') add(found[selected])
    else if (e.key === 'Escape') (found = []), (query = '')
    else return
    e.preventDefault()
  }
</script>

{#snippet row(l: LinkedObject, dir: 'both' | 'to' | 'from' | '', removable: boolean)}
  {@const to = routeFor(l.kind, l.id)}
  {@const via = viaLabel(l.via)}
  {@const canDrag = !!ed && !!to}
  <li draggable={canDrag} ondragstart={(e) => drag(e, l)} title={canDrag ? t('links.drag') : undefined}>
    {#if dir}
      {@const Arrow = arrows[dir]}
      <span class="dir" title={t(`links.dir.${dir}`)}><Arrow size={13} aria-label={t(`links.dir.${dir}`)} /></span>
    {/if}
    <span class="what">
      {#if to}<a href={to}>{l.title || l.ref}</a>{:else}<span class="error" title={t('links.not_found')}>{l.ref}</span>{/if}
      <span class="muted">· {l.kind || 'missing'}{via ? ` · ${via}` : ''}</span>
    </span>
    {#if removable}
      <button class="remove" title={t('links.remove')} onclick={() => remove(l)}><X size={13} /></button>
    {/if}
    {#if editable && !app.mobile && to}
      <IconButton flat icon={TextCursorInput} size={15} label={ed ? t('links.insert') : notEditing} onclick={() => ed?.insertLink(l.ref)} disabled={!ed} />
    {/if}
  </li>
{/snippet}

{#if outgoing}
  <!-- An item's links and backlinks in one list, each with its direction (decision 0107). -->
  <Section title={t('links.title')} count={merged.length}>
    {#snippet actions()}
      {#if editable}<IconButton flat icon={Plus} size={15} label={t('links.add.label')} onclick={() => input?.focus()} />{/if}
    {/snippet}
    {#if merged.length === 0 && !editable}
      <p class="muted">{t('common.none')}</p>
    {:else if merged.length}
      <ul>
        {#each merged as m (m.link.ref)}{@render row(m.link, m.dir, editable && m.removable)}{/each}
      </ul>
    {/if}
    {#if editable}
      <div class="add">
        <input
          bind:this={input}
          bind:value={query}
          oninput={() => search(query)}
          onkeydown={key}
          placeholder={t('links.add')}
          aria-label={t('links.add.label')}
          autocomplete="off"
        />
        {#if found.length}
          <ul class="found" role="listbox">
            {#each found as r, i (r.ref)}
              <li role="option" aria-selected={i === selected}>
                <button class:selected={i === selected} onmousedown={(e) => e.preventDefault()} onclick={() => add(r)}>
                  <span class="title">{r.title || r.ref}</span>
                  <span class="muted">{r.kind}</span>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}
  </Section>
{:else}
  <Section title={t('links.from')} count={back.length}>
    {#if back.length === 0}
      <p class="muted">{t('common.none')}</p>
    {:else}
      <ul>
        {#each back as l (l.ref + l.via)}{@render row(l, '', false)}{/each}
      </ul>
    {/if}
  </Section>
{/if}

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: 0.25rem;
  }
  li[draggable='true'] {
    cursor: grab;
  }
  .what {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  p {
    margin: 0;
  }
  .dir {
    display: inline-flex;
    padding-top: 0.2rem;
    color: var(--fg-faint);
  }
  .remove {
    display: flex;
    border: none;
    background: none;
    padding: 0.15rem;
    color: var(--fg-muted);
    visibility: hidden;
  }
  li:hover .remove,
  .remove:focus-visible {
    visibility: visible;
  }
  .add {
    position: relative;
    margin-top: 0.5rem;
  }
  .add input {
    width: 100%;
  }
  .found {
    position: absolute;
    left: 0;
    right: 0;
    z-index: 10;
    list-style: none;
    padding: 0.25rem;
    margin-top: 0.2rem;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
  }
  .found li {
    display: block;
  }
  .found button {
    display: flex;
    gap: 0.5rem;
    width: 100%;
    border: none;
    background: none;
    text-align: left;
    padding: 0.3rem 0.4rem;
    border-radius: var(--radius);
    color: var(--fg);
  }
  .found button.selected,
  .found button:hover {
    background: var(--bg-hover);
  }
  .found .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
