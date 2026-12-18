<script lang="ts">
  // Triage of the unsorted bookmarks (decision 0119): work through the pile
  // with its progress and today's count. One by one: the queue (oldest
  // first, with where each came from), the bookmark's page picture, title,
  // address, link check, when it was added and whether it was ever opened;
  // a copy of the same address with Merge, or a bookmark of the same site;
  // folders suggested from where its site's bookmarks are (keys 1–3, F for
  // any folder) and tags to accept; the others like it to file with it;
  // then one key per decision: Enter files it, L read later, A archive,
  // D delete, S skip; Ctrl+Z undoes. Batch: the queue grouped by its best
  // folder, each group filed at once.
  import Archive from '@lucide/svelte/icons/archive'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Clock from '@lucide/svelte/icons/clock'
  import Copy from '@lucide/svelte/icons/copy'
  import Folder from '@lucide/svelte/icons/folder'
  import SkipForward from '@lucide/svelte/icons/skip-forward'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import Trash from '@lucide/svelte/icons/trash'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import PromptDialog from '../PromptDialog.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import { BookmarkService, ItemService, UI, message, type BookmarkRow, type TriageCard, type TriageGroup } from '../../lib/api'
  import {
    countSorted,
    folderCrumbs,
    folderPath,
    origin,
    shownFolder,
    shownFolders,
    sortedToday,
    triageHref,
    undoExprs,
    type TriageMode,
    type Undoable,
  } from '../../lib/bookmarks'
  import { locale, t } from '../../lib/i18n.svelte'
  import { app, attempt, confirmDialog, goReplace } from '../../lib/state.svelte'

  let { query, folders }: { query: Record<string, string>; folders: string[] } = $props()

  const mode: TriageMode = $derived(query.mode === 'batch' ? 'batch' : 'one')
  let queue: BookmarkRow[] = $state([])
  let loaded = $state(false)
  let card = $state<TriageCard | null>(null)
  let groups: TriageGroup[] = $state([])
  let picked = $state(0) // the suggested folder picked: 0–2, or -1 for chosen
  let chosen = $state('') // a folder chosen with F
  let accepted: string[] = $state([]) // suggested tags taken
  let others: string[] = $state([]) // similar bookmarks ticked to file with this one
  let skipped: string[] = $state([])
  let sorted = $state(sortedToday(new Date()))
  let choosing = $state(false)
  let busy = $state(false)
  let previewFailed = $state(false)
  let undo: { label: string; items: { before: Undoable; tags: string[] }[]; counted: number; skip?: string }[] = []

  // The queue in the order worked through: skipped ones go last.
  const order = $derived([...queue.filter((r) => !skipped.includes(r.id)), ...queue.filter((r) => skipped.includes(r.id))])
  const current = $derived(order.find((r) => r.id === query.id) ?? order[0] ?? null)
  const folder = $derived(picked >= 0 ? (card?.folders?.[picked] ?? '') : chosen)
  const remaining = $derived(queue.length)
  const progress = $derived(sorted + remaining > 0 ? sorted / (sorted + remaining) : 0)
  const date = (s: string) => (s ? new Date(s).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' }) : '')

  // i18n: bookmarks.via.*
  function fromLabel(via: string): string {
    const o = origin(via)
    if (o.kind === 'import') return t('bookmarks.via.import', { browser: o.browser })
    return o.kind ? t(`bookmarks.via.${o.kind}` as 'bookmarks.via.app') : ''
  }

  async function loadQueue() {
    try {
      const page = await BookmarkService.Library({
        view: 'unsorted', folder: '', exact: false, tag: '', site: '', status: '', added: '', query: '', notebook: '', sort: 'added', desc: false, offset: 0, limit: 0,
      })
      queue = page?.rows ?? []
      loaded = true
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function loadGroups() {
    try {
      groups = (await BookmarkService.TriageGroups()) ?? []
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  $effect(() => {
    void app.version
    void loadQueue()
    if (mode === 'batch') void loadGroups()
  })

  // The bookmark shown: its card, the first suggestion picked, its likes ticked.
  let cardFor = ''
  $effect(() => {
    const id = mode === 'one' ? (current?.id ?? '') : ''
    if (!id || id === cardFor) return
    cardFor = id
    card = null
    picked = 0
    chosen = ''
    accepted = []
    previewFailed = false
    BookmarkService.Triage(id)
      .then((c) => {
        if (cardFor !== id) return
        card = c
        others = (c?.similar ?? []).map((r) => r.id)
      })
      .catch((e) => app.notify(message(e), true))
  })

  const before = (r: BookmarkRow): Undoable => ({ id: r.id, category: r.category, read_status: r.read_status, archived: r.archived, tags: r.tags ?? [] })

  /** act applies exprs to rows, keeps what undoes it, and moves on. */
  async function act(rows: BookmarkRow[], exprs: string[], label: string, counts: boolean, tags: string[] = [], stays = false) {
    if (busy || !rows.length) return
    busy = true
    try {
      const ids = rows.map((r) => r.id)
      if ((await attempt(ItemService.SetMany(ids, exprs))) === undefined) return
      undo.push({ label, items: rows.map((r) => ({ before: before(r), tags })), counted: counts ? rows.length : 0 })
      if (counts) sorted = countSorted(new Date(), rows.length)
      if (!stays) queue = queue.filter((r) => !ids.includes(r.id))
      if (query.id && ids.includes(query.id)) goReplace(triageHref({ mode }))
      app.notify(label)
      app.changed()
    } finally {
      busy = false
    }
  }

  function fileCurrent(withOthers = false) {
    if (!current || !folder) return
    const rows = withOthers ? [current, ...queue.filter((r) => others.includes(r.id))] : [current]
    const exprs = ['category=' + folder]
    if (accepted.length) exprs.push('tags+=' + accepted.join(','))
    void act(rows, exprs, t('bookmarks.triage.filed', { n: rows.length, folder: shownFolder(folder) }), true, accepted)
  }

  function later() {
    if (!current) return
    // Read later keeps it unsorted: it goes to the end of this session's pile.
    const id = current.id
    void act([current], ['read_status=unread'], t('bookmarks.triage.later_done'), false, [], true).then(() => {
      queue = queue.map((r) => (r.id === id ? { ...r, read_status: 'unread' } : r))
      skipped = [...skipped.filter((x) => x !== id), id]
    })
  }

  function archive() {
    if (current) void act([current], ['archived=true'], t('bookmarks.triage.archived'), true)
  }

  async function remove() {
    if (!current) return
    const r = current
    const ok = await confirmDialog({ title: t('bookmarks.delete.title', { n: 1 }), message: t('bookmarks.delete.one', { title: r.title }), confirm: t('bookmarks.delete'), danger: true })
    if (!ok) return
    if ((await attempt(ItemService.DeleteMany([r.id]))) === undefined) return
    sorted = countSorted(new Date(), 1)
    queue = queue.filter((x) => x.id !== r.id)
    app.notify(t('bookmarks.deleted', { n: 1 }))
    app.changed()
  }

  function skip() {
    if (!current) return
    const id = current.id
    skipped = [...skipped.filter((x) => x !== id), id]
    undo.push({ label: t('bookmarks.triage.skip'), items: [], counted: 0, skip: id })
    if (query.id) goReplace(triageHref({ mode }))
  }

  async function undoLast() {
    const u = undo.pop()
    if (!u) return
    if (u.skip) {
      skipped = skipped.filter((x) => x !== u.skip)
      goReplace(triageHref({ id: u.skip }))
      return
    }
    for (const it of u.items) {
      if ((await attempt(ItemService.SetMany([it.before.id], undoExprs(it.before, it.tags)))) === undefined) return
    }
    if (u.counted) sorted = countSorted(new Date(), -u.counted)
    app.notify(t('bookmarks.triage.undone', { what: u.label }))
    app.changed()
    if (u.items.length) goReplace(triageHref({ id: u.items[0].before.id }))
  }

  async function merge() {
    const keep = card?.detail?.copies?.[0]
    if (!current || !keep) return
    if ((await attempt(BookmarkService.Merge(keep.id, [current.id]))) === undefined) return
    sorted = countSorted(new Date(), 1)
    queue = queue.filter((x) => x.id !== current?.id)
    app.notify(t('bookmarks.merged'))
    app.changed()
  }

  function move(dir: 1 | -1) {
    const i = order.findIndex((r) => r.id === current?.id)
    const next = order[i + dir]
    if (next) goReplace(triageHref({ id: next.id }))
  }

  async function open() {
    if (!current) return
    UI.OpenURL(current.url).catch((e) => app.notify(message(e), true))
    void BookmarkService.Opened([current.id])
  }

  function fileGroup(g: TriageGroup, folderName: string) {
    void act(g.rows ?? [], ['category=' + folderName], t('bookmarks.triage.filed', { n: (g.rows ?? []).length, folder: shownFolder(folderName) }), true).then(loadGroups)
  }

  let groupFolder: Record<string, string> = $state({})
  let pickingGroup: TriageGroup | null = $state(null)

  function onKey(e: KeyboardEvent) {
    if (mode !== 'one' || choosing || e.defaultPrevented || e.altKey || app.mobile) return
    const el = e.target as HTMLElement
    if (el.closest('input, textarea, select, [contenteditable], [role=dialog]')) return
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z') {
      e.preventDefault()
      void undoLast()
      return
    }
    if (e.ctrlKey || e.metaKey) return
    switch (e.key) {
      case 'Enter':
        if (el.closest('a, button')) return
        fileCurrent()
        break
      case '1':
      case '2':
      case '3': {
        const i = Number(e.key) - 1
        if (!card?.folders?.[i]) return
        picked = i
        break
      }
      case 'f':
        choosing = true
        break
      case 'l':
        later()
        break
      case 'a':
        archive()
        break
      case 'd':
        void remove()
        break
      case 's':
        skip()
        break
      case 'j':
        move(1)
        break
      case 'k':
        move(-1)
        break
      case 'o':
        void open()
        break
      default:
        return
    }
    e.preventDefault()
  }

  const modes = $derived([
    { id: 'one', label: t('bookmarks.triage.one') },
    { id: 'batch', label: t('bookmarks.triage.batch') },
  ])
  const sameSite = $derived(card?.same_site?.[0] ?? null)
  const copy = $derived(card?.detail?.copies?.[0] ?? null)
</script>

<svelte:window onkeydown={onKey} />

<section class="triage" aria-labelledby="triage-title">
  <header class="head">
    {#if app.mobile}<a class="back" href="#/bookmarks" aria-label={t('bookmarks.title')}><ChevronLeft size={20} /></a>{/if}
    <h1 id="triage-title">{t('bookmarks.view.unsorted')}</h1>
    <span class="left">{t('bookmarks.triage.to_sort', { n: remaining })}</span>
    <span class="bar" aria-hidden="true"><span style:width="{Math.round(progress * 100)}%"></span></span>
    <span class="done">{t('bookmarks.triage.sorted_today', { n: sorted })}</span>
    <span class="spacer"></span>
    <Segmented options={modes} value={mode} label={t('bookmarks.triage.mode')} onchange={(id) => goReplace(triageHref({ mode: id as TriageMode }))} />
  </header>

  {#if loaded && !queue.length}
    <div class="empty"><EmptyState title={t('bookmarks.triage.empty')} hint={t('bookmarks.triage.empty_hint')} /></div>
  {:else if mode === 'one'}
    <div class="one">
      {#if !app.mobile}
        <aside class="queue" aria-label={t('bookmarks.triage.next')}>
          <div class="label"><span>{t('bookmarks.triage.next')}</span><span class="faint">{t('bookmarks.triage.oldest')}</span></div>
          <ul>
            {#each order.slice(0, 12) as r (r.id)}
              <li class:on={r.id === current?.id} class:skipped={skipped.includes(r.id)}>
                <a href={triageHref({ id: r.id })}>
                  <Favicon url={r.url} size={18} />
                  <span class="names">
                    <strong>{r.title}</strong>
                    <span class="faint">{r.host || r.url}{fromLabel(r.added_via) ? ` · ${fromLabel(r.added_via)}` : ''}</span>
                  </span>
                </a>
              </li>
            {/each}
          </ul>
          {#if order.length > 12}<p class="more">{t('bookmarks.triage.more', { n: order.length - 12 })}</p>{/if}
        </aside>
      {/if}

      {#if current}
        <div class="card">
          <div class="shot">
            <div class="chrome"><span></span><span></span><span></span><code>{current.host || current.url}</code></div>
            <div class="pic">
              {#if card?.detail?.preview && !previewFailed}
                <img src={`/preview/${current.id}`} alt="" onerror={() => (previewFailed = true)} />
              {:else}
                <span class="tile"><Favicon url={current.url} size={40} /><span class="faint">{card?.detail?.description ?? ''}</span></span>
              {/if}
            </div>
          </div>

          <h2><Favicon url={current.url} size={22} />{current.title}</h2>
          <p class="facts">
            <a href={current.url} onclick={(e) => (e.preventDefault(), open())}><code>{current.url}</code></a>
            {#if current.broken}<span class="chip bad">{current.code ? t('bookmarks.link.gone_short', { code: current.code }) : t('bookmarks.link.error_short')}</span>
            {:else if current.link === 'ok' || current.link === 'restricted'}<span class="ok"><span class="dot"></span>{t('bookmarks.link.ok_long')}</span>{/if}
            <span class="faint">
              {fromLabel(current.added_via) ? t('bookmarks.triage.added_from', { date: date(current.created), from: fromLabel(current.added_via) }) : t('bookmarks.meta.created', { date: date(current.created) })}
              · {current.opened ? t('bookmarks.meta.visited', { date: date(current.opened) }) : t('bookmarks.meta.never_opened')}
            </span>
          </p>

          {#if copy}
            <p class="warnbox">
              <Copy size={16} />{t('bookmarks.triage.same_url', { title: copy.title, folder: folderCrumbs(copy.category).join(' › ') || t('bookmarks.folder.none') })}
              <button class="link" onclick={merge}>{t('bookmarks.merge')}</button>
            </p>
          {:else if sameSite}
            <p class="infobox">
              <Copy size={16} />{t('bookmarks.triage.same_site', { title: sameSite.title, folder: folderCrumbs(sameSite.category).join(' › ') })}
            </p>
          {/if}

          <div class="label"><span>{t('bookmarks.triage.file_into')}</span>{#if card?.folders?.length}<span class="hint"><Sparkles size={13} />{t('bookmarks.triage.suggested')}</span>{/if}</div>
          <div class="folders">
            {#each card?.folders ?? [] as f, i (f)}
              <button class="pick" class:on={picked === i} onclick={() => (picked = i)} title={f}>
                <kbd>{i + 1}</kbd><Folder size={15} />{folderCrumbs(f).slice(-2).join(' › ')}
              </button>
            {/each}
            <button class="pick other" class:on={picked === -1} onclick={() => (choosing = true)}>
              {picked === -1 && chosen ? folderCrumbs(chosen).slice(-2).join(' › ') : t('bookmarks.triage.other_folder')}<kbd>F</kbd>
            </button>
          </div>

          {#if card?.tags?.length || current.tags?.length}
            <div class="tagsline">
              <span class="label inline">{t('bookmarks.col.tags')}</span>
              {#each current.tags as tag (tag)}<span class="tag">#{tag}</span>{/each}
              {#each card?.tags ?? [] as tag (tag)}
                <button class="addtag" class:on={accepted.includes(tag)} onclick={() => (accepted = accepted.includes(tag) ? accepted.filter((x) => x !== tag) : [...accepted, tag])}>
                  {accepted.includes(tag) ? '#' : '+ #'}{tag}
                </button>
              {/each}
            </div>
          {/if}

          {#if card?.similar?.length && folder}
            <div class="similar">
              <div class="simhead">
                <div>
                  <strong>{t('bookmarks.triage.similar', { n: card.similar.length })}</strong>
                </div>
                <button class="fileall" onclick={() => fileCurrent(true)} disabled={busy}>
                  {t('bookmarks.triage.file_all', { n: others.length + 1, folder: folderCrumbs(folder).slice(-2).join(' › ') })}
                </button>
              </div>
              <div class="simgrid">
                {#each card.similar as r (r.id)}
                  <label>
                    <input type="checkbox" checked={others.includes(r.id)} onchange={() => (others = others.includes(r.id) ? others.filter((x) => x !== r.id) : [...others, r.id])} />
                    <Favicon url={r.url} size={18} />
                    <span class="names"><strong>{r.title}</strong><span class="faint">{r.host}</span></span>
                  </label>
                {/each}
              </div>
            </div>
          {/if}

          <div class="actions">
            <button class="primary" onclick={() => fileCurrent()} disabled={!folder || busy}>
              <CircleCheck size={17} />{folder ? t('bookmarks.triage.file_in', { folder: folderCrumbs(folder).slice(-2).join(' › ') }) : t('bookmarks.triage.pick_folder')}<kbd>Enter</kbd>
            </button>
            <button onclick={later} disabled={busy}><Clock size={17} />{t('bookmarks.status.later')}<kbd>L</kbd></button>
            <button onclick={archive} disabled={busy}><Archive size={17} />{t('bookmarks.archive')}<kbd>A</kbd></button>
            <button class="danger" onclick={remove} disabled={busy}><Trash size={17} />{t('bookmarks.delete')}<kbd>D</kbd></button>
            <button onclick={skip}><SkipForward size={17} />{t('bookmarks.triage.skip')}<kbd>S</kbd></button>
          </div>
          {#if !app.mobile}<p class="keys">{t('bookmarks.triage.keys')}</p>{/if}
        </div>
      {/if}
    </div>
  {:else}
    <div class="batch">
      {#each groups as g (g.folder)}
        {@const target = groupFolder[g.folder] ?? g.folder}
        <section class="group">
          <header>
            <Folder size={16} />
            <strong>{target ? folderCrumbs(target).join(' › ') : t('bookmarks.triage.no_suggestion')}</strong>
            <span class="faint">{t('bookmarks.count', { n: (g.rows ?? []).length })}</span>
            <span class="spacer"></span>
            <button class="link" onclick={() => (pickingGroup = g)}>{t('bookmarks.triage.other_folder')}</button>
            <button class="primary" disabled={!target || busy} onclick={() => fileGroup(g, target)}>
              {t('bookmarks.triage.file_all', { n: (g.rows ?? []).length, folder: folderCrumbs(target).slice(-2).join(' › ') || '…' })}
            </button>
          </header>
          <ul>
            {#each (g.rows ?? []).slice(0, 8) as r (r.id)}
              <li><Favicon url={r.url} size={16} /><a href={triageHref({ id: r.id })}>{r.title}</a><span class="faint">{r.host}</span></li>
            {/each}
            {#if (g.rows ?? []).length > 8}<li class="faint">{t('bookmarks.triage.more', { n: (g.rows ?? []).length - 8 })}</li>{/if}
          </ul>
        </section>
      {/each}
    </div>
  {/if}
</section>

{#if choosing}
  <PromptDialog
    title={t('bookmarks.triage.other_folder')}
    action={t('bookmarks.move')}
    options={shownFolders(folders)}
    onanswer={(text) => {
      choosing = false
      if (text) {
        chosen = folderPath(text, folders)
        picked = -1
      }
    }}
  />
{/if}
{#if pickingGroup}
  {@const g = pickingGroup}
  <PromptDialog
    title={t('bookmarks.triage.other_folder')}
    action={t('bookmarks.move')}
    options={shownFolders(folders)}
    value={shownFolder(groupFolder[g.folder] ?? g.folder)}
    onanswer={(text) => {
      pickingGroup = null
      if (text) groupFolder[g.folder] = folderPath(text, folders)
    }}
  />
{/if}

<style>
  .triage {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }
  .head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem 0.9rem;
    padding: 1.1rem 1.5rem 0.9rem;
    border-bottom: 1px solid var(--border);
  }
  .head h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  .back {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .left {
    color: var(--fg-faint);
    font-size: var(--text-md);
  }
  .bar {
    width: 12rem;
    height: 0.4rem;
    border-radius: 999px;
    background: var(--control);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--accent);
  }
  .done {
    color: var(--accent);
    font-weight: 600;
  }
  .spacer {
    flex: 1;
  }
  .empty {
    padding: 3rem 1.5rem;
  }
  .one {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(16rem, 26rem) minmax(0, 1fr);
  }
  :global(html.mobile) .one {
    grid-template-columns: minmax(0, 1fr);
  }
  .queue {
    overflow-y: auto;
    padding: 0.75rem 0.5rem;
    border-right: 1px solid var(--border);
  }
  .label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    padding: 0.3rem 0.6rem;
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .label .faint,
  .label .hint {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    letter-spacing: 0;
    text-transform: none;
    font-weight: 400;
    font-size: var(--text-sm);
  }
  .label .hint {
    margin-right: auto;
    color: var(--fg-faint);
  }
  .label.inline {
    padding: 0;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .queue a {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.6rem 0.7rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
  }
  .queue a:hover {
    background: var(--bg-hover);
  }
  .queue li.on a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .queue li.skipped strong {
    color: var(--fg-muted);
  }
  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .names strong,
  .names span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .names strong {
    font-weight: 500;
  }
  .faint {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .more {
    margin: 0.5rem 0.8rem;
    color: var(--fg-faint);
  }
  .card {
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 1.25rem 2rem 2rem;
    max-width: 64rem;
  }
  :global(html.mobile) .card {
    padding: 0.75rem 0.9rem 6rem;
  }
  .shot {
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .chrome {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.5rem 0.8rem;
    border-bottom: 1px solid var(--border);
    background: var(--bg-alt);
  }
  .chrome > span {
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 50%;
    background: var(--border-strong);
  }
  .chrome code {
    margin-left: 0.8rem;
    padding: 0.1rem 0.8rem;
    border-radius: 999px;
    background: var(--panel);
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
  .pic {
    position: relative;
    height: 15rem;
  }
  :global(html.mobile) .pic {
    height: 9rem;
  }
  .pic img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .tile {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    height: 100%;
    padding: 1rem 3rem;
    text-align: center;
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin: 0.25rem 0 0;
    font-size: var(--text-lg);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.3rem 0.8rem;
    margin: 0;
  }
  .facts code {
    color: var(--link);
    font-family: var(--mono);
    font-size: var(--text-sm);
  }
  .ok {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
    background: var(--accent);
  }
  .chip.bad {
    padding: 0 0.45rem;
    border-radius: 999px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: var(--text-xs);
  }
  .warnbox,
  .infobox {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin: 0;
    padding: 0.6rem 0.9rem;
    border-radius: var(--radius);
    background: var(--warn-soft);
    color: var(--fg);
  }
  .infobox {
    background: var(--bg-alt);
    color: var(--fg-muted);
  }
  .warnbox :global(svg) {
    color: var(--warn);
  }
  .link {
    margin-left: auto;
    padding: 0;
    border: none;
    background: none;
    color: var(--accent);
    font-weight: 600;
    cursor: pointer;
  }
  .folders {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
  }
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.55rem 0.8rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius);
    background: var(--panel);
    font-weight: 600;
  }
  .pick.on {
    border: 2px solid var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
  }
  .pick :global(svg) {
    color: var(--c-orange);
  }
  .pick.other {
    min-width: 12rem;
    justify-content: space-between;
    border-style: dashed;
    color: var(--fg-muted);
    font-weight: 400;
  }
  kbd {
    padding: 0 0.35rem;
    border-radius: var(--radius-sm);
    background: var(--control);
    color: var(--fg-muted);
    font-family: var(--font);
    font-size: var(--text-xs);
    font-weight: 600;
  }
  .pick.on kbd {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .tagsline {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }
  .addtag {
    padding: 0.1rem 0.55rem;
    border: 1px dashed var(--border-strong);
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .addtag.on {
    border-style: solid;
    border-color: transparent;
    background: var(--tag-bg);
    color: var(--tag);
  }
  .similar {
    padding: 0.9rem 1.1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
  }
  .simhead {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 0.6rem;
  }
  .fileall {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .simgrid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.6rem 1.5rem;
  }
  :global(html.mobile) .simgrid {
    grid-template-columns: minmax(0, 1fr);
  }
  .simgrid label {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    min-width: 0;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
    margin-top: 0.75rem;
    padding-top: 1rem;
    border-top: 1px solid var(--border);
  }
  .actions button {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.6rem 0.9rem;
    font-weight: 600;
  }
  .actions .primary kbd {
    background: rgb(255 255 255 / 0.2);
    color: inherit;
  }
  .danger {
    color: var(--danger);
  }
  :global(html.mobile) .actions {
    position: sticky;
    bottom: 0;
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.4rem;
    margin: 0 -0.9rem;
    padding: 0.6rem 0.9rem;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }
  /* The phone: File across, the others in one row, icon above label. */
  :global(html.mobile) .actions .primary {
    grid-column: 1 / -1;
    justify-content: center;
  }
  :global(html.mobile) .actions button:not(.primary) {
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.4rem 0.2rem;
    font-size: var(--text-xs);
  }
  :global(html.mobile) kbd {
    display: none;
  }
  .keys {
    margin: 0;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .batch {
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding: 1rem 1.5rem 3rem;
  }
  .group {
    padding: 0.8rem 1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .group header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.5rem;
  }
  .group header :global(svg) {
    color: var(--c-orange);
  }
  .group header .link {
    margin-left: 0;
  }
  .group li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.2rem 0;
  }
  .group li a {
    color: var(--fg);
    text-decoration: none;
  }
</style>
