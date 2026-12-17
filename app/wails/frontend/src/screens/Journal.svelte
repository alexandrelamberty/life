<script lang="ts">
  // The journal (v0.9 phase G, decision 0101). Left: search by text, the
  // month with filled days, stats, entries by month. Middle: the day's
  // entry, written in place and saved as you type (no "Write one" step),
  // with mood, tags, a formatting bar and section prompts; Read shows it
  // rendered. Right: "This day" (activity, links, on this day, last entry).
  // On the phone the entry comes first, then This day, then the list.
  import { locale, t, tx, upperFirst } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Eye from '@lucide/svelte/icons/eye'
  import PanelRightOpen from '@lucide/svelte/icons/panel-right-open'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Search from '@lucide/svelte/icons/search'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import PlainEditor from '../components/PlainEditor.svelte'
  import Sheet from '../components/Sheet.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Chip from '../components/ui/Chip.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import JournalMonth from '../components/journal/JournalMonth.svelte'
  import ThisDay from '../components/journal/ThisDay.svelte'
  import { showList } from '../lib/columns'
  import { JournalService, message, type Journal, type JournalSummary } from '../lib/api'
  import { isoDate, parseDate, type WeekStart } from '../lib/dates'
  import { debounce } from '../lib/debounce'
  import { wordCount } from '../lib/itemview'
  import { activity, appendSection, byMonth, missing, moods, shiftDay, stats, type Day, type Section } from '../lib/journal'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, openDraft, withCollection } from '../lib/state.svelte'

  let { date = '' }: { date?: string } = $props()

  let today = $state(isoDate(new Date()))
  let day = $derived(/^\d{4}-\d{2}-\d{2}$/.test(date) ? date : today)
  let ws = $derived((app.settings?.week_start || 'monday') as WeekStart)

  // The list column (Ctrl+B) and This day (Ctrl+Alt+B) hide on the desktop (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, true, app.mobile))
  let dayShown = $derived(!app.mobile && !app.hiddenPanels.details)
  let listWidth = $derived(app.columnWidths['journal.list'])
  let dayWidth = $derived(app.columnWidths['journal.details'])
  let aside: HTMLElement | undefined = $state()
  let daySheet = $state(false)

  // ── The list: every entry, or those the search finds. ──
  let entries: JournalSummary[] = $state([])
  let query = $state('')
  let found: JournalSummary[] | null = $state(null)
  $effect(() => {
    void app.version
    JournalService.List('', '').then((v) => (entries = v ?? []))
  })
  const search = debounce((q: string) => {
    if (!q.trim()) return (found = null)
    JournalService.Search(q).then((v) => q === query && (found = v ?? []))
  }, 200)
  $effect(() => {
    void app.version
    search(query)
  })
  let filled = $derived(new Set(entries.map((e) => e.date)))
  let st = $derived(stats([...filled], today))
  let groups = $derived(byMonth(found ?? entries))

  // ── The entry of the day. ──
  let entry: Journal | null = $state(null)
  let loaded = $state('') // the day entry and text are for
  let text = $state('')
  let savedText = '' // the text as last saved or loaded: text differs while there are unsaved changes
  let mode = $state<'write' | 'read'>('write')
  let status = $state<'saved' | 'saving' | 'unsaved' | 'error'>('saved')
  let error = $state('')
  let editor: PlainEditor | undefined = $state()
  // The entry of each day seen, by its ID: a save still pending for a day left
  // since (or one that made its entry) changes that entry, never a new one.
  const ids = new Map<string, string>()

  $effect(() => {
    void app.version
    const d = day
    JournalService.ForDate(d)
      .then((j) => {
        if (d !== day) return
        error = ''
        if (j) ids.set(d, j.id)
        if (loaded !== d) {
          // Another day: its text, in the editor straight away, unless it is an older entry to read.
          loaded = d
          entry = j
          text = savedText = j?.body ?? ''
          mode = j && d < today ? 'read' : 'write'
          status = 'saved'
          return
        }
        entry = j
        // Changed elsewhere (a sync, the full editor): shown unless being typed over.
        if (j && text === savedText && j.body !== text) {
          text = savedText = j.body
          editor?.set(j.body)
        }
      })
      .catch((e) => (error = message(e)))
  })

  interface Change {
    day: string
    body: string
    summary: string
    mood?: string
    tags?: string[]
  }

  // Saves go one after the other, so a new entry is made once.
  let chain: Promise<unknown> = Promise.resolve()
  function persist(c: Change) {
    chain = chain.then(() => write(c))
    return chain
  }

  async function write(c: Change) {
    const id = ids.get(c.day) ?? ''
    if (!id && !c.body.trim() && !c.mood && !c.tags?.length) return
    if (c.day === day) status = 'saving'
    const saved = await attempt(
      withCollection((journal) =>
        JournalService.Save({ id, journal: id ? '' : journal, date: c.day, summary: c.summary, body: c.body, mood: c.mood, tags: c.tags }),
      ),
    )
    if (c.day !== day) return
    if (!saved) {
      status = 'error'
      return
    }
    ids.set(c.day, saved.id)
    entry = saved
    savedText = c.body
    status = text === c.body ? 'saved' : 'unsaved'
  }

  const autosave = debounce((c: Change) => persist(c), 800)

  function changed(v: string) {
    text = v
    status = 'unsaved'
    autosave({ day, body: v, summary: entry?.summary ?? '' })
  }

  // Leaving a day saves what is pending for it.
  $effect(() => {
    void day
    return () => autosave.flush()
  })

  function setMood(m: string) {
    autosave.cancel()
    const mood = entry?.mood === m ? '' : m
    if (entry) entry.mood = mood
    persist({ day, body: text, summary: entry?.summary ?? '', mood })
  }

  let tagInput = $state('')
  let addingTag = $state(false)
  function setTags(tags: string[]) {
    autosave.cancel()
    if (entry) entry.tags = tags
    persist({ day, body: text, summary: entry?.summary ?? '', tags })
  }
  function addTag() {
    const tag = tagInput.trim().replace(/^#/, '')
    tagInput = ''
    addingTag = false
    if (tag && !(entry?.tags ?? []).includes(tag)) setTags([...(entry?.tags ?? []), tag])
  }

  /** put appends a section to the text, in the editor (the undo keeps it). */
  function put(section: string) {
    const r = appendSection(text, section)
    if (mode === 'write' && editor) editor.edit(0, text.length, r.text)
    else mode = 'write' // the editor opens on the new text
    changed(r.text)
  }

  // i18n: journal.prompt.*
  const heading = (s: Section) => tx(`journal.prompt.${s}`)
  // i18n: journal.mood.*
  let prompts = $derived(missing(text, heading))

  function insertActivity(d: Day) {
    const md = activity(d, {
      heading: t('journal.activity.heading'),
      done: t('journal.activity.done'),
      edited: t('journal.activity.edited'),
      memos: t('journal.activity.memos'),
      events: t('journal.activity.events'),
    })
    if (md) put(md)
  }

  async function remove() {
    if (!entry) return
    if (!(await confirmDialog({ title: t('journal.delete.title', { date: entry.date }), message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    autosave.cancel()
    const id = entry.id
    if ((await attempt(JournalService.Delete(id), t('item.deleted'))) === undefined) return
    ids.delete(day)
    entry = null
    text = savedText = ''
    loaded = ''
    mode = 'write'
  }

  async function fullEditor() {
    autosave.flush()
    await chain
    if (entry) openDraft(JournalService.Edit(entry.id))
  }

  // The ⋯ menu opens under its button.
  let moreAt: HTMLElement | undefined = $state()
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  function more() {
    if (!moreAt) return
    const r = moreAt.getBoundingClientRect()
    const items: MenuEntry[] = [{ label: t('journal.menu.full_editor'), action: fullEditor, disabled: !entry }]
    items.push(null, { label: t('common.delete'), action: remove, danger: true, disabled: !entry })
    menu = { x: r.right - 200, y: r.bottom + 4, entries: items }
  }

  let words = $derived(wordCount(text))
  let statusText = $derived(
    status === 'saving' ? t('journal.status.saving') : status === 'unsaved' ? t('journal.status.unsaved') : status === 'error' ? t('journal.status.error') : entry ? t('journal.status.saved') : '',
  )

  const shown = $derived(parseDate(day))
  const weekday = $derived(shown.toLocaleDateString(locale(), { weekday: 'long' }))
  const long = $derived(upperFirst(shown.toLocaleDateString(locale(), { day: 'numeric', month: 'long', year: 'numeric' })))
  const monthName = (m: string) => upperFirst(parseDate(`${m}-01`).toLocaleDateString(locale(), { month: 'long', year: m.slice(0, 4) === today.slice(0, 4) ? undefined : 'numeric' }))
  const dayNum = (s: string) => parseDate(s).getDate()
  const wd = (s: string) => parseDate(s).toLocaleDateString(locale(), { weekday: 'short' })

  // Keys: Alt+← and Alt+→ page the days, Alt+Home goes to today.
  function keys(e: KeyboardEvent) {
    if (!e.altKey || e.ctrlKey || e.metaKey) return
    const to = e.key === 'ArrowLeft' ? shiftDay(day, -1) : e.key === 'ArrowRight' ? shiftDay(day, 1) : e.key === 'Home' ? today : ''
    if (!to) return
    e.preventDefault()
    location.hash = href('journal', to)
  }
  // The day turns at midnight.
  $effect(() => {
    const id = setInterval(() => (today = isoDate(new Date())), 60_000)
    return () => clearInterval(id)
  })
</script>

<svelte:window onkeydown={keys} />

{#snippet thisDay(close: boolean)}
  <ThisDay
    {day}
    entryId={entry?.id ?? ''}
    oninsert={insertActivity}
    onclose={close ? () => app.togglePanel('details', true) : undefined}
  />
{/snippet}

<div
  class="journal"
  class:nolist={!listShown}
  class:noday={!dayShown}
  style:--list-w={listWidth ? `${listWidth}px` : null}
  style:--day-w={dayWidth ? `${dayWidth}px` : null}
>
  {#if listShown}
    <nav class="side" aria-label={t('nav.journal')}>
      {#if !app.mobile}<Splitter column="journal.list" label={t('journal.resize')} />{/if}
      <div class="scroll">
        <label class="search">
          <Search size={16} />
          <input type="search" bind:value={query} placeholder={t('journal.search')} aria-label={t('journal.search')} />
        </label>
        {#if !query.trim()}
          <JournalMonth {day} {today} {filled} {ws} />
          <dl class="stats">
            <div><dt>{t('journal.stats.entries', { n: st.year })}</dt><dd>{st.year}</dd></div>
            <div><dt>{t('journal.stats.streak')}</dt><dd>{st.best}</dd></div>
            <div><dt>{t('journal.stats.since')}</dt><dd>{st.since === null ? '–' : t('journal.stats.days', { n: st.since })}</dd></div>
          </dl>
        {/if}
        {#each groups as g (g.month)}
          <h3 class="section-label month">{monthName(g.month)}</h3>
          <ul class="entries">
            {#each g.entries as e (e.id)}
              <li>
                <a href={href('journal', e.date)} class:selected={e.date === day} aria-current={e.date === day ? 'page' : undefined}>
                  <span class="date"><strong>{dayNum(e.date)}</strong><small>{wd(e.date)}</small></span>
                  <span class="body">
                    <span class="excerpt">{e.summary || e.excerpt || t('journal.no_text')}</span>
                    <small class="muted">{[e.mood ? tx(`journal.mood.${e.mood}`) : '', t('journal.words', { n: e.words })].filter(Boolean).join(' · ')}</small>
                  </span>
                </a>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="empty">{query.trim() ? t('journal.search_none') : t('journal.empty')}</p>
        {/each}
      </div>
    </nav>
  {/if}

  <article class="main">
    <div class="toolbar">
      <nav class="pager" aria-label={t('journal.pages')}>
        <a class="icon-link" href={href('journal', shiftDay(day, -1))} aria-label={t('journal.previous')} title={t('journal.previous')}><ChevronLeft size={18} /></a>
        <a class="icon-link" href={href('journal', shiftDay(day, 1))} aria-label={t('journal.next')} title={t('journal.next')}><ChevronRight size={18} /></a>
        <a class="today-btn" class:on={day === today} href={href('journal', today)}>{t('journal.today')}</a>
      </nav>
      <span class="spacer"></span>
      <span class="status muted" aria-live="polite">{[statusText, words ? t('journal.words', { n: words }) : ''].filter(Boolean).join(' · ')}</span>
      <Segmented
        label={t('journal.mode')}
        value={mode}
        options={[
          { id: 'write', label: t('journal.mode.write'), icon: Pencil, iconOnly: true },
          { id: 'read', label: t('journal.mode.read'), icon: Eye, iconOnly: true },
        ]}
        onchange={(m) => {
          autosave.flush()
          mode = m as 'write' | 'read'
        }}
      />
      <span class="more" bind:this={moreAt}><IconButton icon={Ellipsis} label={t('journal.more')} onclick={more} /></span>
      {#if app.mobile}<IconButton icon={PanelRightOpen} label={t('journal.day.title')} onclick={() => (daySheet = true)} />{/if}
      <PanelToggles panels={['list', 'details']} />
    </div>

    <div class="page">
      {#if error}<p class="error">{error}</p>{/if}
      <header class="head">
        <p class="weekday">{weekday}</p>
        <h1>{long}</h1>
        {#if entry?.summary}<p class="summary">{entry.summary}</p>{/if}
        <div class="meta">
          <div class="moods" role="group" aria-label={t('journal.mood')}>
            <span class="label">{t('journal.mood')}</span>
            <div class="track">
              {#each moods as m (m)}
                <button type="button" aria-pressed={entry?.mood === m} class:on={entry?.mood === m} onclick={() => setMood(m)}>{tx(`journal.mood.${m}`)}</button>
              {/each}
            </div>
          </div>
          <div class="tags" role="list" aria-label={t('journal.tags')}>
            {#each entry?.tags ?? [] as tag (tag)}
              <span role="listitem"><Chip tone="tag" label={`#${tag}`} onremove={() => setTags((entry?.tags ?? []).filter((x) => x !== tag))} /></span>
            {/each}
            {#if addingTag}
              <!-- svelte-ignore a11y_autofocus -->
              <input
                class="tag-input"
                bind:value={tagInput}
                autofocus
                placeholder={t('journal.tag_placeholder')}
                aria-label={t('journal.add_tag')}
                onkeydown={(e) => {
                  if (e.key === 'Enter') addTag()
                  else if (e.key === 'Escape') (tagInput = ''), (addingTag = false)
                }}
                onblur={addTag}
              />
            {:else}
              <button type="button" class="add-tag" onclick={() => (addingTag = true)}>+ {t('journal.tag')}</button>
            {/if}
          </div>
        </div>
      </header>

      {#if loaded === day}
        {#if mode === 'write'}
          {#key day}
            <div class="editor">
              <PlainEditor
                bind:this={editor}
                variant="page"
                value={text}
                onchange={changed}
                onsave={() => autosave.flush()}
                placeholder={t('journal.placeholder')}
                label={t('journal.label', { date: long })}
                hint={app.mobile ? '' : t('journal.link_hint')}
                autofocus={day === today}
              />
            </div>
          {/key}
        {:else if entry?.html.trim()}
          <div class="read"><Markdown html={entry.html} /></div>
        {:else}
          <p class="muted read">{t('journal.no_text')}</p>
        {/if}
        {#if prompts.length}
          <div class="prompts">
            <span class="muted">{t('journal.add_section')}</span>
            {#each prompts as p (p)}
              <button type="button" class="chip-btn" onclick={() => put(`## ${heading(p)}\n`)}>+ {heading(p)}</button>
            {/each}
          </div>
        {/if}
      {/if}
    </div>
  </article>

  {#if dayShown}
    <Splitter column="journal.details" label={t('journal.resize_day')} gridColumn={listShown ? '3' : '2'} target={aside} />
    <aside bind:this={aside} aria-label={t('journal.day.title')}>
      {@render thisDay(true)}
    </aside>
  {/if}
</div>

{#if app.mobile && daySheet}
  <Sheet title={t('journal.day.title')} onclose={() => (daySheet = false)}>
    <div class="sheet">{@render thisDay(false)}</div>
  </Sheet>
{/if}
{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .journal {
    position: relative;
    display: grid;
    grid-template-columns: var(--list-w, 20rem) minmax(0, 1fr) var(--day-w, 19rem);
    grid-template-rows: minmax(0, 1fr);
    height: 100%;
  }
  .journal.nolist {
    grid-template-columns: minmax(0, 1fr) var(--day-w, 19rem);
  }
  .journal.noday {
    grid-template-columns: var(--list-w, 20rem) minmax(0, 1fr);
  }
  .journal.nolist.noday {
    grid-template-columns: minmax(0, 1fr);
  }
  /* A small window: narrower columns, so the entry keeps its room. */
  @media (max-width: 1400px) {
    .journal {
      grid-template-columns: var(--list-w, 16rem) minmax(0, 1fr) var(--day-w, 16rem);
    }
    .journal.nolist {
      grid-template-columns: minmax(0, 1fr) var(--day-w, 16rem);
    }
    .journal.noday {
      grid-template-columns: var(--list-w, 16rem) minmax(0, 1fr);
    }
    .journal.nolist.noday {
      grid-template-columns: minmax(0, 1fr);
    }
    .page {
      padding: 1.5rem 1.5rem 1rem;
    }
    .head h1 {
      font-size: 1.75rem;
    }
    .track button {
      padding: 0.3rem 0.55rem;
    }
  }
  @media (min-width: 1600px) {
    .journal {
      grid-template-columns: var(--list-w, 22rem) minmax(0, 1fr) var(--day-w, 24rem);
    }
    .journal.nolist {
      grid-template-columns: minmax(0, 1fr) var(--day-w, 24rem);
    }
    .journal.noday {
      grid-template-columns: var(--list-w, 22rem) minmax(0, 1fr);
    }
    .journal.nolist.noday {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  /* The list column. */
  .side {
    position: relative;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--pane);
  }
  .scroll {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    height: 100%;
    padding: 1rem;
    overflow-y: auto;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .search input {
    flex: 1;
    min-width: 0;
    padding: 0.5rem 0;
    border: none !important;
    background: none;
    outline: none !important;
    box-shadow: none !important;
  }
  .search:focus-within {
    border-color: var(--accent);
  }
  .stats {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    margin: 0;
    padding-bottom: 1rem;
    border-bottom: 1px solid var(--border);
  }
  .stats div {
    display: flex;
    flex-direction: column-reverse;
  }
  .stats dd {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 700;
  }
  .stats dt {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
  .month {
    margin: 0.25rem 0 -0.5rem;
  }
  .entries {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .entries a {
    display: flex;
    gap: 0.85rem;
    padding: 0.6rem 0.75rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
  }
  .entries a:hover {
    background: var(--bg-hover);
  }
  .entries a.selected {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .date {
    display: flex;
    flex: none;
    flex-direction: column;
    align-items: center;
    width: 2rem;
  }
  .date strong {
    font-size: var(--text-lg);
    line-height: 1.2;
  }
  .selected .date strong {
    color: var(--accent);
  }
  .date small {
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-weight: 600;
    text-transform: uppercase;
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    min-width: 0;
  }
  .excerpt {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-size: var(--text-sm);
    line-height: 1.4;
  }
  .body small {
    font-size: var(--text-xs);
  }
  .selected .body small {
    color: var(--accent);
  }
  .empty {
    color: var(--fg-muted);
  }

  /* The entry. */
  .main {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--panel);
  }
  .toolbar {
    gap: 0.4rem;
    padding: 0.6rem 1rem;
    border-bottom: 1px solid var(--border);
  }
  .pager {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }
  .icon-link {
    display: grid;
    width: 2rem;
    height: 2rem;
    place-items: center;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--fg);
  }
  .icon-link:hover {
    background: var(--bg-hover);
  }
  .today-btn {
    padding: 0.3rem 0.8rem;
    border-radius: var(--radius);
    color: var(--fg);
    font-weight: 600;
    text-decoration: none;
  }
  .today-btn.on {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .status {
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .more {
    display: inline-flex;
  }
  .page {
    display: flex;
    flex: 1;
    flex-direction: column;
    width: 100%;
    max-width: 58rem;
    min-height: 0;
    margin: 0 auto;
    padding: 2.5rem 3rem 1.5rem;
    overflow-y: auto;
  }
  .weekday {
    margin: 0;
    color: var(--accent);
    font-size: var(--text-sm);
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .head h1 {
    margin: 0.2rem 0 0.4rem;
    font-size: 2.2rem;
    letter-spacing: -0.01em;
  }
  .summary {
    margin: 0 0 0.5rem;
    color: var(--fg-muted);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem 1.5rem;
    margin: 0.75rem 0 1.25rem;
  }
  .moods {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  .label {
    color: var(--fg-muted);
  }
  .track {
    display: flex;
    flex-wrap: wrap;
    padding: 0.2rem;
    border-radius: var(--radius);
    background: var(--control);
  }
  .track button {
    padding: 0.3rem 0.9rem;
    border: none;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg-muted);
  }
  .track button:hover {
    color: var(--fg);
  }
  .track button.on {
    background: var(--panel);
    box-shadow: var(--shadow-sm);
    color: var(--accent);
    font-weight: 600;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }
  .add-tag {
    padding: 0.15rem 0.4rem;
    border: none;
    background: none;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .add-tag:hover {
    color: var(--fg);
  }
  .tag-input {
    width: 9rem;
    padding: 0.15rem 0.5rem;
    font-size: var(--text-sm);
  }
  .editor {
    display: flex;
    flex-direction: column;
  }
  .read {
    padding-top: 1rem;
  }
  .prompts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    padding-top: 1rem;
  }
  .prompts .muted {
    margin-right: 0.5rem;
    font-size: var(--text-sm);
  }
  .chip-btn {
    padding: 0.2rem 0.7rem;
    border: none;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .chip-btn:hover {
    background: var(--bg-hover);
    color: var(--fg);
  }

  /* This day. */
  aside {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    min-height: 0;
    padding: 1rem 1.25rem 1.5rem;
    overflow-y: auto;
    border-left: 1px solid var(--border);
    background: var(--pane);
  }
  .sheet {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  /* The phone: the entry first, the list under it, one scroll. */
  :global(html.mobile) .journal {
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }
  :global(html.mobile) .main {
    order: -1;
    min-height: auto;
  }
  :global(html.mobile) .page {
    padding: 1rem;
    overflow: visible;
  }
  :global(html.mobile) .head h1 {
    font-size: 1.5rem;
  }
  :global(html.mobile) .track button {
    padding: 0.45rem 0.6rem;
  }
  :global(html.mobile) .side {
    border-right: none;
    border-top: 1px solid var(--border);
  }
  :global(html.mobile) .scroll {
    height: auto;
    overflow: visible;
  }
</style>
