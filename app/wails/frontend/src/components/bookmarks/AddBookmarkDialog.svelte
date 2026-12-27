<script lang="ts">
  // Add bookmark (decision 0114): the URL, and optionally a title (else the
  // page's own), a category and "read later". A URL saved already is shown
  // as it is typed; adding it opens the bookmark that has it, in place in
  // the library (decision 0119). via says where the link came from (share:
  // another app on the phone).
  import { t, typeName } from '../../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from '../Dialog.svelte'
  import SuggestInput from '../SuggestInput.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import { BookmarkService, ItemService, message, type ItemSummary } from '../../lib/api'
  import { allPaths } from '../../lib/categorytree'
  import { debounce } from '../../lib/debounce'
  import { bookmarksHref } from '../../lib/bookmarks'
  import { app, go } from '../../lib/state.svelte'

  let {
    category = '',
    notebook = '',
    url: start = '',
    via = '',
    onclose,
  }: { category?: string; notebook?: string; url?: string; via?: string; onclose: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let url = $state(start)
  let title = $state('')
  // svelte-ignore state_referenced_locally
  let cat = $state(category)
  let later = $state(false)
  let busy = $state(false)
  let error = $state('')
  let saved: ItemSummary | null = $state(null)
  let categories: string[] = $state([])
  let input: HTMLInputElement | undefined = $state()

  onMount(() => {
    input?.focus()
    ItemService.CategoryTree('bookmark')
      .then((c) => (categories = allPaths(c ?? [])))
      .catch(() => {})
    if (start) check(start)
  })

  const look = debounce((u: string) => check(u), 300)
  $effect(() => () => look.cancel())

  async function check(u: string) {
    if (!u.trim()) return (saved = null)
    try {
      saved = await BookmarkService.SameURL(u)
    } catch {
      saved = null
    }
  }

  function show(id: string) {
    onclose()
    go(bookmarksHref({ open: id }))
  }

  async function add() {
    // WebKit leaves the focus in a field when a button is clicked: leaving
    // it commits the category typed (SuggestInput commits on blur).
    ;(document.activeElement as HTMLElement | null)?.blur()
    if (!url.trim() || busy) return
    busy = true
    error = ''
    try {
      const r = await BookmarkService.Add({ url, title: title.trim(), category: cat.trim(), notebook, read_later: later, via })
      if (!r?.item) return
      app.changed()
      app.notify(r.existing ? t('bookmarks.add.exists_note') : t('bookmarks.add.done', { title: r.item.title }))
      show(r.item.id)
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'Enter' && !(e.target instanceof HTMLButtonElement)) {
      e.preventDefault()
      add()
    }
  }
</script>

<Dialog labelledby="add-bookmark-title" onclose={onclose} onkey={keys} width="30rem">
  <h2 id="add-bookmark-title">{t('nav.new', { type: typeName('bookmark') })}</h2>
  <label class="field">
    <span>{t('bookmarks.add.url')}</span>
    <input bind:this={input} bind:value={url} oninput={() => look(url)} placeholder="https://" spellcheck="false" autocomplete="off" inputmode="url" />
  </label>
  {#if saved}
    <p class="saved">
      <Favicon url={saved.url ?? ""} size={14} />
      <span>{t('bookmarks.add.exists')}</span>
      <button class="link" onclick={() => show(saved!.id)}>{saved.title}</button>
    </p>
  {/if}
  <label class="field">
    <span>{t('bookmarks.add.title')}</span>
    <input bind:value={title} placeholder={t('bookmarks.add.title_hint')} />
  </label>
  <div class="field">
    <span>{t('bookmarks.add.category')}</span>
    <SuggestInput value={cat} options={categories} label={t('bookmarks.add.category')} placeholder="Dev / Go" spellcheck={false} onchange={(v) => (cat = v)} />
  </div>
  <label class="check"><input type="checkbox" bind:checked={later} />{t('bookmarks.add.read_later')}</label>
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row actions">
    <button onclick={onclose}>{t('common.cancel')}</button>
    <button class="primary" disabled={!url.trim() || busy} onclick={add}>{saved ? t('bookmarks.add.open') : t('common.add')}</button>
  </div>
</Dialog>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    margin-top: 0.75rem;
  }
  .field > span {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin-top: 0.75rem;
  }
  .saved {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin: 0.4rem 0 0;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .link {
    overflow: hidden;
    padding: 0;
    border: none;
    background: none;
    color: var(--accent);
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
  }
  .error {
    color: var(--danger);
  }
  .actions {
    justify-content: flex-end;
    margin-top: 1rem;
  }
</style>
