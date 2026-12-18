<script lang="ts">
  // Add feed in Manage feeds (decisions 0117, 0118): a site's or a feed's
  // address; Find reads it and lists the feeds it has (decision 0116), each
  // with its kind, about how often it posts and its last post; the latest
  // posts can be previewed. The one picked is saved in a folder, in the
  // notebook feeds. With replace, the feed picked becomes that feed's new
  // address instead (Find new URL of a failing feed).
  import Link from '@lucide/svelte/icons/link'
  import X from '@lucide/svelte/icons/x'
  import { onMount } from 'svelte'
  import IconButton from '../IconButton.svelte'
  import SuggestInput from '../SuggestInput.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import { FeedService, message, type FeedCandidate, type FeedSubscription } from '../../lib/api'
  import { age } from '../../lib/feeds'
  import { locale, t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'

  let {
    initial = '',
    replace = null,
    folders,
    onclose,
    onadded,
  }: {
    initial?: string
    replace?: FeedSubscription | null
    folders: string[]
    onclose: () => void
    onadded: (id: string) => void
  } = $props()

  // svelte-ignore state_referenced_locally
  let url = $state(initial)
  let found: FeedCandidate[] = $state([])
  let chosen = $state('')
  // svelte-ignore state_referenced_locally
  let folder = $state(replace?.category ?? '')
  let busy = $state(false)
  let error = $state('')
  let searched = $state('')
  let preview = $state(false)
  let input: HTMLInputElement | undefined = $state()

  let pick = $derived(found.find((c) => c.url === chosen) ?? null)
  const labels = $derived({ now: t('feeds.age.now'), min: t('feeds.age.min'), h: t('feeds.age.h') })

  onMount(() => {
    input?.focus()
    if (initial.trim()) void find()
  })

  async function find() {
    const u = url.trim()
    if (!u || busy) return
    busy = true
    error = ''
    found = []
    preview = false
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

  async function subscribe() {
    // WebKit leaves the focus in a field when a button is clicked: leaving
    // it commits the folder typed (SuggestInput commits on blur).
    ;(document.activeElement as HTMLElement | null)?.blur()
    const c = pick
    if (!c || busy) return
    busy = true
    error = ''
    try {
      if (replace) {
        await FeedService.SetFeed(replace.id, {
          title: replace.title,
          url: c.url,
          category: replace.category,
          refresh: replace.refresh,
          open: replace.open,
          muted: replace.muted,
          hide: replace.hide ?? [],
        })
        app.changed()
        app.notify(t('feeds.replace.done', { title: replace.title }))
        onadded(replace.id)
        return
      }
      const it = await FeedService.Add({ candidate: c, category: folder.trim() })
      if (!it) return
      app.changed()
      app.notify(t('feeds.add.done', { title: it.title }))
      onadded(it.id)
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      onclose()
    } else if (e.key === 'Enter' && e.target instanceof HTMLInputElement && e.target === input) {
      e.preventDefault()
      if (found.length && url.trim() === searched) subscribe()
      else find()
    }
  }

  const kindName = (k: string) => (k === 'youtube' ? 'YouTube' : k === 'json' ? 'JSON Feed' : k === 'rss' ? 'RSS' : k === 'atom' ? 'Atom' : k)
  /** rate is "about 4 posts a month", "about 3 posts a week", or "" when unknown. */
  function rate(c: FeedCandidate): string {
    if (!c.per_month) return ''
    if (c.per_month >= 8) return t('feeds.rate.week', { n: Math.round(c.per_month / 4.3) })
    return t('feeds.rate.month', { n: Math.max(1, Math.round(c.per_month)) })
  }
  function facts(c: FeedCandidate): string {
    const parts = [kindName(c.kind), rate(c)]
    if (c.last) parts.push(t('feeds.last_post', { age: age(c.last, new Date(), locale(), labels) }))
    return parts.filter(Boolean).join(' · ')
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="add" aria-label={replace ? t('feeds.replace.title', { title: replace.title }) : t('feeds.add')} onkeydown={keys}>
  <div class="left">
    {#if replace}<p class="what">{t('feeds.replace.title', { title: replace.title })}</p>{/if}
    <div class="url">
      <Link size={16} />
      <input bind:this={input} bind:value={url} placeholder={t('feeds.add.placeholder')} spellcheck="false" autocomplete="off" inputmode="url" aria-label={t('feeds.add.url')} />
      <button class="find" disabled={!url.trim() || busy || (found.length > 0 && url.trim() === searched)} onclick={find}>
        {busy && !found.length ? t('feeds.add.finding') : t('feeds.add.find')}
      </button>
    </div>
    <p class="hint">
      {#if found.length}{t('feeds.add.found_n', { n: found.length })}{:else}{t('feeds.add.hint')}{/if}
    </p>
    {#if error}<p class="error">{error}</p>{/if}
  </div>

  {#if found.length}
    <div class="found">
      {#if pick}
        <div class="best">
          <Favicon url={pick.site || pick.url} size={28} />
          <div class="what-it-is">
            <strong>{pick.title || pick.url}</strong>
            <span class="facts">{facts(pick)}</span>
          </div>
        </div>
      {/if}
      {#if found.length > 1}
        <ul role="radiogroup" aria-label={t('feeds.add.found')}>
          {#each found as c (c.url)}
            <li>
              <label title={c.url}>
                <input type="radio" name="feed-candidate" value={c.url} bind:group={chosen} />
                <span>{c.title || c.url}</span>
                {#if rate(c)}<span class="facts">· {rate(c)}</span>{/if}
              </label>
            </li>
          {/each}
        </ul>
      {/if}
      {#if preview && pick?.latest?.length}
        <ol class="preview">
          {#each pick.latest as p (p.title + p.url)}
            <li>
              <span class="ptitle">{p.title || t('feeds.untitled')}</span>
              {#if p.published}<span class="facts">{age(p.published, new Date(), locale(), labels)}</span>{/if}
            </li>
          {/each}
        </ol>
      {/if}
    </div>
    <div class="right">
      {#if !replace}
        <div class="folder">
          <span>{t('feeds.folder')}</span>
          <SuggestInput value={folder} options={folders} label={t('feeds.folder')} placeholder={t('feeds.folder.none')} spellcheck={false} onchange={(v) => (folder = v)} />
        </div>
      {/if}
      <button class="primary" disabled={!pick || busy || url.trim() !== searched} onclick={subscribe}>
        {replace ? t('feeds.replace.use') : t('feeds.subscribe')}
      </button>
      {#if pick?.latest?.length}
        <button class="link" onclick={() => (preview = !preview)}>{preview ? t('feeds.preview.hide') : t('feeds.preview')}</button>
      {/if}
    </div>
  {/if}
  <span class="close"><IconButton icon={X} label={t('common.close')} onclick={onclose} size={16} flat /></span>
</section>

<style>
  .add {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    gap: 1rem 1.5rem;
    align-items: flex-start;
    padding: 1rem 2.75rem 1rem 1.25rem;
    border: 2px solid var(--accent);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .left {
    flex: 1 1 22rem;
    min-width: 0;
  }
  .what {
    margin: 0 0 0.5rem;
    font-weight: 600;
  }
  .url {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.3rem 0.3rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    color: var(--fg-faint);
  }
  .url input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    padding: 0.25rem 0;
    color: var(--fg);
    font-family: var(--mono);
    outline: none;
  }
  .hint {
    margin: 0.5rem 0 0;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .error {
    margin: 0.5rem 0 0;
    color: var(--danger);
  }
  .found {
    flex: 1 1 18rem;
    min-width: 0;
  }
  .best {
    display: flex;
    align-items: center;
    gap: 0.7rem;
  }
  .what-it-is {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .what-it-is strong {
    font-size: var(--text-lg);
  }
  .facts {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .found ul,
  .preview {
    margin: 0.6rem 0 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .found label {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
    font-size: var(--text-sm);
    cursor: pointer;
  }
  .found label span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .preview {
    padding-top: 0.5rem;
    border-top: 1px solid var(--border);
  }
  .preview li {
    display: flex;
    gap: 0.5rem;
    font-size: var(--text-sm);
  }
  .ptitle {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .right {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 0.6rem;
  }
  .folder {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--accent);
    font-weight: 600;
    cursor: pointer;
  }
  .close {
    position: absolute;
    top: 0.5rem;
    right: 0.5rem;
  }
  :global(html.mobile) .add {
    padding: 0.9rem;
    padding-right: 2.5rem;
  }
  :global(html.mobile) .right {
    align-items: stretch;
    width: 100%;
  }
</style>
