<script lang="ts">
  // Add feed (decision 0117): a site's or a feed's address; Find reads it
  // and lists the feeds it has (decision 0116: page links, YouTube channels
  // and playlists, common paths). The one picked is saved, with a category,
  // in the notebook feeds. The server reads it at its next pass.
  import { t } from '../../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from '../Dialog.svelte'
  import SuggestInput from '../SuggestInput.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import { FeedService, ItemService, message, type FeedCandidate } from '../../lib/api'
  import { app } from '../../lib/state.svelte'

  let { onclose, onadded }: { onclose: () => void; onadded?: (id: string) => void } = $props()

  let url = $state('')
  let found: FeedCandidate[] = $state([])
  let chosen = $state('')
  let cat = $state('')
  let busy = $state(false)
  let error = $state('')
  let categories: string[] = $state([])
  let input: HTMLInputElement | undefined = $state()
  let searched = $state('') // the address the candidates are of

  onMount(() => {
    input?.focus()
    ItemService.Categories('feed')
      .then((c) => (categories = (c ?? []).map((x) => x.name)))
      .catch(() => {})
  })

  async function find() {
    const u = url.trim()
    if (!u || busy) return
    busy = true
    error = ''
    found = []
    try {
      found = (await FeedService.Discover(u)) ?? []
      chosen = found[0]?.url ?? ''
      searched = u
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  async function add() {
    // WebKit leaves the focus in a field when a button is clicked: leaving
    // it commits the category typed (SuggestInput commits on blur).
    ;(document.activeElement as HTMLElement | null)?.blur()
    const c = found.find((x) => x.url === chosen)
    if (!c || busy) return
    busy = true
    error = ''
    try {
      const it = await FeedService.Add({ candidate: c, category: cat.trim() })
      if (!it) return
      app.changed()
      app.notify(t('feeds.add.done', { title: it.title }))
      onclose()
      onadded?.(it.id)
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'Enter' && !(e.target instanceof HTMLButtonElement)) {
      e.preventDefault()
      if (found.length && url.trim() === searched) add()
      else find()
    }
  }

  const kindName = (k: string) => (k === 'youtube' ? 'YouTube' : k.toUpperCase())
</script>

<Dialog labelledby="add-feed-title" onclose={onclose} onkey={keys} width="32rem">
  <h2 id="add-feed-title">{t('feeds.add')}</h2>
  <div class="field">
    <label for="feed-url">{t('feeds.add.url')}</label>
    <div class="row">
      <input id="feed-url" bind:this={input} bind:value={url} placeholder="https://" spellcheck="false" autocomplete="off" inputmode="url" />
      <button disabled={!url.trim() || busy} onclick={find}>{busy && !found.length ? t('feeds.add.finding') : t('feeds.add.find')}</button>
    </div>
    <span class="hint">{t('feeds.add.hint')}</span>
  </div>
  {#if found.length}
    <ul class="found" role="radiogroup" aria-label={t('feeds.add.found')}>
      {#each found as c (c.url)}
        <li>
          <label>
            <input type="radio" name="feed-candidate" value={c.url} bind:group={chosen} />
            <Favicon url={c.site || c.url} size={14} />
            <span class="name">{c.title || c.url}</span>
            {#if c.kind}<span class="chip">{kindName(c.kind)}</span>{/if}
          </label>
          <span class="url" title={c.url}>{c.url}</span>
        </li>
      {/each}
    </ul>
    <div class="field">
      <span>{t('feeds.add.category')}</span>
      <SuggestInput value={cat} options={categories} label={t('feeds.add.category')} placeholder="News / World" spellcheck={false} onchange={(v) => (cat = v)} />
    </div>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row actions">
    <button onclick={onclose}>{t('common.cancel')}</button>
    <button class="primary" disabled={!chosen || busy || url.trim() !== searched} onclick={add}>{t('common.add')}</button>
  </div>
</Dialog>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    margin-top: 0.75rem;
  }
  .field > span:first-child,
  .field > label {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .row {
    display: flex;
    gap: 0.5rem;
  }
  .row input {
    flex: 1;
    min-width: 0;
  }
  .hint {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .found {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    margin: 0.9rem 0 0;
    padding: 0;
    list-style: none;
  }
  .found li {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .found label {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
  }
  .name,
  .url {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .url {
    padding-left: 1.6rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .chip {
    flex: none;
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
  .error {
    color: var(--danger);
  }
  .actions {
    justify-content: flex-end;
    margin-top: 1rem;
  }
</style>
