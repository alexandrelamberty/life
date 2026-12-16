<script lang="ts">
  // Contacts: the list and one contact; on the phone, one at a time, and
  // phone numbers and e-mail addresses open the dialer or the mail app.
  // Address book chips filter the list, Ctrl/Shift+click selects contacts,
  // and the selection moves by Move to… or a drop on a chip (decision 0079).
  import { t } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import CollectionChips from '../components/CollectionChips.svelte'
  import SelectionBar from '../components/SelectionBar.svelte'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Splitter from '../components/Splitter.svelte'
  import { showList } from '../lib/columns'
  import { ContactService, UI, message, type Collection, type Contact, type ContactSummary } from '../lib/api'
  import { debounce } from '../lib/debounce'
  import { dragged, kept, moveData, moveMessage, moveType, mods, none, select, selecting, type Selection } from '../lib/move'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, go, openDraft, withCollection } from '../lib/state.svelte'

  let { id = '' }: { id?: string } = $props()

  let list: ContactSummary[] = $state([])
  let books: Collection[] = $state([])
  let query = $state('')
  let contact: Contact | null = $state(null)
  let editing = $state(false)
  let form = $state(empty())
  let error = $state('')
  // Hidden by Ctrl+B while a contact is open (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, !!id, app.mobile))
  let listWidth = $derived(app.columnWidths['contacts.list'])
  let shown = '' // the contact id the detail pane last loaded
  /** The address book shown alone ('' = all), and the selected contacts. */
  let book = $state('')
  let sel: Selection = $state(none)
  let rows = $derived(book ? list.filter((c) => c.book === book) : list)
  let order = $derived(rows.map((c) => c.id))

  // A contact no longer listed (a search, a filter, a sync) leaves the selection.
  $effect(() => {
    const k = kept(sel, order)
    if (k !== sel) sel = k
  })

  function rowClick(e: MouseEvent, id: string) {
    const m = mods(e)
    if (!selecting(m) || app.mobile) {
      sel = none
      return
    }
    e.preventDefault()
    sel = select(sel, id, order, m)
  }

  function dragStart(e: DragEvent, id: string) {
    e.dataTransfer?.setData(moveType('contact'), moveData('contact', dragged(sel, id)))
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
  }

  async function moveTo(ids: string[], to: Collection) {
    const n = await attempt(ContactService.Move(ids, to.slug))
    if (n === undefined) return
    app.notify(moveMessage(n, ids.length, to.name || to.slug))
    sel = none
    if (contact && ids.includes(contact.id)) contact = { ...contact, book: to.slug }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape' && sel.ids.length && !e.defaultPrevented) sel = none
  }

  function empty() {
    return { book: '', name: '', given: '', family: '', org: '', title: '', emails: [''], phones: [''], birthday: '', note: '' }
  }

  const search = debounce((q: string) => {
    ContactService.Search(q).then((v) => (list = v ?? []))
  }, 150)

  $effect(() => {
    void app.version
    search(query)
    ContactService.Books().then((v) => (books = v ?? []))
  })

  $effect(() => {
    void app.version
    const want = id
    // Only a change of contact resets the form, not a sync (app.version).
    const moved = want !== shown
    shown = want
    if (!want || want === 'new') {
      contact = null
      if (moved) {
        editing = want === 'new'
        if (editing) form = empty()
      }
      return
    }
    if (moved) editing = false
    ContactService.Get(want)
      .then((c) => {
        if (want !== id || !c) return
        contact = c
        error = ''
      })
      .catch((e) => (error = message(e)))
  })

  function edit() {
    if (!contact) return
    const c = contact
    form = {
      book: c.book,
      name: c.name,
      given: c.given,
      family: c.family,
      org: c.org,
      title: c.title,
      emails: c.emails?.length ? [...c.emails] : [''],
      phones: c.phones?.length ? [...c.phones] : [''],
      birthday: c.birthday.date,
      note: c.note,
    }
    editing = true
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    const saved = await attempt(
      withCollection(
        (book) => ContactService.Save({ id: contact?.id ?? '', ...form, book, addresses: contact?.addresses ?? [] }),
        form.book,
      ),
      t('item.saved'),
    )
    if (saved) {
      editing = false
      contact = saved
      go(href('contacts', saved.id))
    }
  }

  async function remove() {
    if (!contact) return
    if (!(await confirmDialog({ title: t('contacts.delete.title', { name: contact.name }), message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    if ((await attempt(ContactService.Delete(contact.id), t('item.deleted'))) !== undefined) go(href('contacts'))
  }

  /** dial is a phone number as a tel: link wants it: digits, + * #, no spaces. */
  function dial(p: string): string {
    return p.replace(/[^\d+*#,;]/g, '')
  }

  function address(a: NonNullable<Contact['addresses']>[number]): string {
    return [a.pobox, a.extended, a.street, [a.code, a.locality].filter(Boolean).join(' '), a.region, a.country].filter(Boolean).join(', ')
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="split" class:open={!!id} class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
  <nav>
    {#if !app.mobile}<Splitter column="contacts.list" label={t('journal.resize')} />{/if}
    <div class="row top">
      <input bind:value={query} placeholder={t('contacts.search')} aria-label={t('contacts.search.label')} />
      <button class="primary" onclick={() => go(href('contacts', 'new'))}>{t('calendar.new')}</button>
    </div>
    {#if books.length > 1}
      <div class="filters">
        <CollectionChips collections={books} active={book} kind="contact" label={t('contacts.books')} onpick={(s) => (book = s)} onmove={moveTo} />
      </div>
    {/if}
    <ul class="list">
      {#each rows as c (c.id)}
        <li class:selected={c.id === id} class:picked={sel.ids.includes(c.id)}>
          <a
            href={href('contacts', c.id)}
            onclick={(e) => rowClick(e, c.id)}
            draggable={!app.mobile}
            ondragstart={(e) => dragStart(e, c.id)}
          >
            <strong>{c.name}</strong>
            <div class="muted small">{[c.org, c.email, c.phone].filter(Boolean).join(' · ')}</div>
          </a>
        </li>
      {:else}
        <li class="empty">{t('contacts.none')}</li>
      {/each}
    </ul>
    {#if sel.ids.length}
      <!-- At the bottom, so the rows do not move while Shift+clicking. -->
      <div class="selbar">
        <SelectionBar count={sel.ids.length} collections={books} onmove={(to) => moveTo(sel.ids, to)} onclear={() => (sel = none)} />
      </div>
    {/if}
  </nav>
  {/if}
  <section class="screen">
    {#if app.mobile}<a class="back" href={href('contacts')}><ChevronLeft size={20} />{t('contacts.title')}</a>{/if}
    {#if error}
      <p class="error">{error}</p>
    {:else if editing}
      <form class="form" onsubmit={save}>
        <h1>{contact ? t('contacts.edit') : t('contacts.new')}</h1>
        <label>{t('contacts.display_name')} <input bind:value={form.name} required /></label>
        <div class="row">
          <label>{t('contacts.given')} <input bind:value={form.given} /></label>
          <label>{t('contacts.family')} <input bind:value={form.family} /></label>
        </div>
        <div class="row">
          <label>{t('contacts.org')} <input bind:value={form.org} /></label>
          <label>{t('contacts.job')} <input bind:value={form.title} /></label>
        </div>
        {#each form.emails as _, i (i)}
          <label>{t('contacts.email')} <input type="email" bind:value={form.emails[i]} /></label>
        {/each}
        <button type="button" class="link" onclick={() => form.emails.push('')}>{t('contacts.add_email')}</button>
        {#each form.phones as _, i (i)}
          <label>{t('contacts.phone')} <input type="tel" bind:value={form.phones[i]} /></label>
        {/each}
        <button type="button" class="link" onclick={() => form.phones.push('')}>{t('contacts.add_phone')}</button>
        <div class="row">
          <label>{t('contacts.birthday')} <input bind:value={form.birthday} placeholder={t('contacts.birthday.placeholder')} /></label>
          {#if !contact}
            <label>
              {t('contacts.book')}
              <select bind:value={form.book}>
                <option value="">{t('event.default', { name: books.find((b) => b.default)?.name ?? t('event.ask') })}</option>
                {#each books as b (b.slug)}<option value={b.slug}>{b.name || b.slug}</option>{/each}
              </select>
            </label>
          {/if}
        </div>
        <label>{t('contacts.note')} <textarea rows="4" bind:value={form.note}></textarea></label>
        <div class="row">
          <button class="primary" type="submit">{t('common.save')}</button>
          <button type="button" onclick={() => (contact ? (editing = false) : history.back())}>{t('common.cancel')}</button>
        </div>
      </form>
    {:else if contact}
      <div class="toolbar">
        <h1>{contact.name}</h1>
        <span class="spacer"></span>
        <button onclick={() => openDraft(ContactService.Edit(contact!.id))} title={t('event.edit_text.title')}>{t('event.edit_text')}</button>
        <button class="primary" onclick={edit}>{t('common.edit')}</button>
        <button class="danger" onclick={remove}>{t('common.delete')}</button>
        <PanelToggles panels={['list']} />
      </div>
      {#if contact.org || contact.title}<p>{[contact.title, contact.org].filter(Boolean).join(', ')}</p>{/if}
      <dl>
        {#each contact.emails ?? [] as e (e)}<dt>{t('contacts.email')}</dt><dd><a href="mailto:{e}" onclick={(ev) => (ev.preventDefault(), UI.OpenURL('mailto:' + e))}>{e}</a></dd>{/each}
        {#each contact.phones ?? [] as p (p)}
          <dt>{t('contacts.phone')}</dt>
          <dd><a href="tel:{dial(p)}" onclick={(ev) => (ev.preventDefault(), UI.OpenURL('tel:' + dial(p)))}>{p}</a></dd>
        {/each}
        {#each contact.addresses ?? [] as a, i (i)}<dt>{a.type ? t('contacts.address_typed', { type: a.type }) : t('contacts.address')}</dt><dd>{address(a)}</dd>{/each}
        {#if contact.birthday.date}<dt>{t('contacts.birthday')}</dt><dd>{contact.birthday.date}</dd>{/if}
        <dt>{t('contacts.book')}</dt>
        <dd>
          {#if books.length > 1}
            <select
              value={contact.book}
              aria-label={t('contacts.book.move')}
              onchange={(e) => {
                const to = books.find((b) => b.slug === e.currentTarget.value)
                if (to && contact) moveTo([contact.id], to)
              }}
            >
              {#each books as b (b.slug)}<option value={b.slug}>{b.name || b.slug}</option>{/each}
            </select>
          {:else}
            {books.find((b) => b.slug === contact?.book)?.name ?? contact.book}
          {/if}
        </dd>
      </dl>
      {#if contact.note_html.trim()}<Markdown html={contact.note_html} />{/if}
      <hr />
      <Links refId={contact.id} />
    {:else}
      <p class="empty">{t('contacts.select')}</p>
    {/if}
  </section>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, 24rem) 1fr;
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: 1fr;
  }

  /* Wide screens (1920×1080): a wider list. */
  @media (min-width: 1600px) {
    .split {
      grid-template-columns: var(--list-w, 28rem) 1fr;
    }
    .split.nolist {
      grid-template-columns: 1fr;
    }
  }
  nav {
    position: relative;
    border-right: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .top {
    padding: 1rem;
    flex-wrap: nowrap;
  }
  .top input {
    flex: 1;
    min-width: 0;
  }
  .filters {
    padding: 0 1rem 0.75rem;
  }
  .selbar {
    margin-top: auto;
    padding: 0.75rem 1rem;
    border-top: 1px solid var(--border);
  }
  li.picked > a {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
  }
  ul {
    overflow-y: auto;
    border-top: 1px solid var(--border);
  }
  .small {
    font-size: 0.85em;
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.3rem 1rem;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    margin: 0;
  }
  form .link {
    justify-self: start;
  }
  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 1.5rem 0;
  }
  .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    margin-bottom: 0.5rem;
  }

  /* The phone: the list, or one contact with a way back. */
  :global(html.mobile) .split {
    grid-template-columns: 1fr;
  }
  :global(html.mobile) .split.open > nav,
  :global(html.mobile) .split:not(.open) > section {
    display: none;
  }
  :global(html.mobile) nav {
    border-right: none;
  }
  :global(html.mobile) .top {
    padding: 0.75rem 0.9rem;
  }
  :global(html.mobile) dl {
    grid-template-columns: 1fr;
    gap: 0 0;
  }
  :global(html.mobile) dd {
    margin-bottom: 0.6rem;
  }
</style>
