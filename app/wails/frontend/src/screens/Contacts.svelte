<script lang="ts">
  import IconButton from '../components/IconButton.svelte'
  // Contacts (v0.9 phase H, decision 0102). The list: the title with the
  // count and New, a search by name, e-mail, phone or company, filters
  // (All, Starred, one per address book; contacts dropped on a book move
  // there, decision 0079), letter headers, avatars, one line under each
  // name and the A–Z rail. The contact: avatar, name and star, role and
  // company, address book and tags; Call, Message, E-mail, Directions,
  // Share vCard; the duplicate check; fields grouped by kind with their
  // type and the primary one marked; beside it what is linked, the next
  // birthday and the same company. The map preview is *later*. On the
  // phone, the list or one contact; phone numbers and e-mail addresses open
  // the dialer or the mail app. Ctrl/Shift+click selects contacts to move.
  import type { Snippet } from 'svelte'
  import { locale, t, tx } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Copy from '@lucide/svelte/icons/copy'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import GitMerge from '@lucide/svelte/icons/git-merge'
  import Mail from '@lucide/svelte/icons/mail'
  import MapPin from '@lucide/svelte/icons/map-pin'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Phone from '@lucide/svelte/icons/phone'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import Share from '@lucide/svelte/icons/share'
  import Star from '@lucide/svelte/icons/star'
  import CollectionChips from '../components/CollectionChips.svelte'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import SelectionBar from '../components/SelectionBar.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Banner from '../components/ui/Banner.svelte'
  import CompareDialog from '../components/contacts/CompareDialog.svelte'
  import ContactAvatar from '../components/contacts/ContactAvatar.svelte'
  import ContactForm from '../components/contacts/ContactForm.svelte'
  import Dialog from '../components/Dialog.svelte'
  import ContactSide from '../components/contacts/ContactSide.svelte'
  import { showList } from '../lib/columns'
  import { ContactService, UI, message, type Collection, type Contact, type ContactDuplicate, type ContactSummary, type ContactValue } from '../lib/api'
  import {
    addressLines,
    birthday,
    byLetter,
    dial,
    filterContacts,
    jumpLetter,
    mapURL,
    markNotSame,
    notSame,
    pairKey,
    railLetters,
    sortContacts,
    subtitle,
    typeKey,
    vcardName,
    websiteHref,
    websiteLabel,
    type ContactFilter,
  } from '../lib/contacts'
  import { debounce } from '../lib/debounce'
  import { dragged, kept, moveData, moveMessage, moveType, mods, none, select, selecting, type Selection } from '../lib/move'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, go, openDraft } from '../lib/state.svelte'

  let { id = '' }: { id?: string } = $props()

  let list: ContactSummary[] = $state([])
  let books: Collection[] = $state([])
  let query = $state('')
  let contact: Contact | null = $state(null)
  let editing = $state(false)
  let error = $state('')
  let today = $state(new Date())
  // Hidden by Ctrl+B while a contact is open (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, !!id, app.mobile))
  let listWidth = $derived(app.columnWidths['contacts.list'])
  let shown = '' // the contact id the detail pane last loaded
  let filter: ContactFilter = $state({ kind: 'all' })
  let sel: Selection = $state(none)
  let rows = $derived(sortContacts(filterContacts(list, filter), locale()))
  let groups = $derived(byLetter(rows))
  let present = $derived(groups.map((g) => g.letter))
  let order = $derived(rows.map((c) => c.id))
  let listEl: HTMLElement | undefined = $state()
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  let dismissed = $state(notSame(localStorage))
  let comparing = $state('')
  // The first duplicate not dismissed on this device.
  let duplicate = $derived.by(() => {
    const c = contact as Contact | null
    return c ? ((c.duplicates ?? []).find((d) => !dismissed.has(pairKey(c.id, d.id))) ?? null) : null
  })
  let bday = $derived.by(() => {
    const c = contact as Contact | null
    return c?.birthday.date ? birthday(c.birthday.date, today) : null
  })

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

  const search = debounce((q: string) => {
    ContactService.Search(q).then((v) => q === query && (list = v ?? []))
  }, 150)

  $effect(() => {
    void app.version
    search(query)
    ContactService.Books().then((v) => (books = v ?? []))
  })

  $effect(() => {
    void app.version
    const want = id
    today = new Date()
    // Only a change of contact resets the form, not a sync (app.version).
    const moved = want !== shown
    shown = want
    if (!want || want === 'new') {
      contact = null
      // The desktop makes a new contact in a dialog (newDialog).
      if (moved) editing = want === 'new' && app.mobile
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

  function jump(letter: string) {
    const to = jumpLetter(letter, present)
    if (to) listEl?.querySelector(`[data-letter="${to === '#' ? 'hash' : to}"]`)?.scrollIntoView({ block: 'start' })
  }

  // A new contact on the desktop: a dialog over the contact shown (+, or #/contacts/new).
  let creating = $state(false)
  let newDialog = $derived(!app.mobile && (creating || id === 'new'))
  function closeNew() {
    if (app.chooser || app.confirm) return
    if (creating) creating = false
    else history.back()
  }

  function saved(c: Contact) {
    creating = false
    editing = false
    contact = c
    go(href('contacts', c.id))
  }

  async function remove() {
    if (!contact) return
    if (!(await confirmDialog({ title: t('contacts.delete.title', { name: contact.name }), message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    if ((await attempt(ContactService.Delete(contact.id), t('item.deleted'))) !== undefined) go(href('contacts'))
  }

  async function star() {
    if (!contact) return
    const c = await attempt(ContactService.Star(contact.id, !contact.starred))
    if (c) contact = c
  }

  function open(url: string) {
    UI.OpenURL(url).catch((e) => app.notify(message(e), true))
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text)
      app.notify(t('contacts.copied', { value: text.length > 40 ? text.slice(0, 40) + '…' : text }))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function share() {
    if (!contact) return
    if (app.mobile) {
      const raw = await attempt(ContactService.VCard(contact.id))
      if (raw !== undefined) {
        await navigator.clipboard.writeText(raw)
        app.notify(t('contacts.vcard.copied'))
      }
      return
    }
    const name = vcardName(contact.name)
    if (await attempt(UI.SaveVCard(contact.id, name))) app.notify(t('contacts.vcard.saved', { name }))
  }

  function more(e: MouseEvent) {
    if (!contact) return
    const c = contact
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const moves: MenuEntry[] = books.filter((b) => b.slug !== c.book).map((b) => ({ label: t('contacts.move_to', { name: b.name || b.slug }), action: () => moveTo([c.id], b) }))
    menu = {
      x: r.right - 220,
      y: r.bottom + 4,
      entries: [
        { label: t('event.edit_text'), action: () => openDraft(ContactService.Edit(c.id)) },
        ...(moves.length ? [null, ...moves] : []),
        null,
        { label: t('common.delete'), action: remove, danger: true },
      ],
    }
  }

  function notSameAs(d: ContactDuplicate) {
    if (!contact) return
    dismissed = markNotSame(localStorage, contact.id, d.id)
    comparing = ''
    app.notify(t('contacts.duplicate.dismissed'))
  }

  const preferred = (vs: ContactValue[] | null | undefined) => vs?.find((v) => v.pref)?.value ?? vs?.[0]?.value ?? ''
  const bookName = (slug: string) => books.find((b) => b.slug === slug)?.name || slug
  const valueType = (v: ContactValue, kind: 'phone' | 'email') => {
    const k = typeKey(v.type, kind)
    return k ? tx(k) : v.type
  }
  const reasons: Record<string, string> = {
    get phone() {
      return t('contacts.duplicate.phone')
    },
    get email() {
      return t('contacts.duplicate.email')
    },
    get name() {
      return t('contacts.duplicate.name')
    },
  }
  const longDate = $derived(new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'long', year: 'numeric' }))
  const monthDay = $derived(new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'long' }))
  const shortDate = $derived(new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', year: 'numeric' }))
</script>

<svelte:window onkeydown={onKey} />

{#snippet starredChip()}
  <button
    class="chip-btn"
    class:active={filter.kind === 'starred'}
    aria-pressed={filter.kind === 'starred'}
    onclick={() => (filter = filter.kind === 'starred' ? { kind: 'all' } : { kind: 'starred' })}
  >
    <Star size={12} />{t('contacts.starred')}
  </button>
{/snippet}

{#snippet field(label: string, children: Snippet)}
  <div class="field">
    <div class="flabel">{label}</div>
    <div class="fvals">{@render children()}</div>
  </div>
{/snippet}

<div class="split" class:open={!!id} class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
    <nav>
      {#if !app.mobile}<Splitter column="contacts.list" label={t('journal.resize')} />{/if}
      <header class="listhead">
        <h1>{t('contacts.title')}</h1>
        <span class="total">{list.length}</span>
        <span class="spacer"></span>
        <IconButton kind="primary" icon={Plus} label={t('contacts.new')} onclick={() => (app.mobile ? go(href('contacts', 'new')) : (creating = true))} />
      </header>
      <div class="searchbox">
        <Search size={15} />
        <input bind:value={query} placeholder={t('contacts.search')} aria-label={t('contacts.search.label')} />
      </div>
      <div class="filters">
        <CollectionChips
          collections={books}
          active={filter.kind === 'book' ? filter.slug : ''}
          allActive={filter.kind === 'all'}
          allCount={list.length}
          kind="contact"
          label={t('contacts.books')}
          onpick={(s) => (filter = s ? { kind: 'book', slug: s } : { kind: 'all' })}
          onmove={moveTo}
          lead={starredChip}
        />
      </div>
      <div class="listwrap">
        <ul class="clist" bind:this={listEl}>
          {#each groups as g (g.letter)}
            <li class="letter" data-letter={g.letter === '#' ? 'hash' : g.letter}>{g.letter}</li>
            {#each g.rows as c (c.id)}
              <li class:selected={c.id === id} class:picked={sel.ids.includes(c.id)}>
                <a href={href('contacts', c.id)} onclick={(e) => rowClick(e, c.id)} draggable={!app.mobile} ondragstart={(e) => dragStart(e, c.id)}>
                  <ContactAvatar id={c.id} name={c.name} />
                  <span class="who">
                    <strong>{c.name}</strong>
                    {#if subtitle(c)}<span class="muted sub">{subtitle(c)}</span>{/if}
                  </span>
                  {#if c.starred}<span class="star" title={t('contacts.starred')}><Star size={14} /></span>{/if}
                </a>
              </li>
            {/each}
          {:else}
            <li class="empty">{t('contacts.none')}</li>
          {/each}
        </ul>
        {#if rows.length}
          <div class="rail" role="navigation" aria-label={t('contacts.rail')}>
            {#each railLetters as l (l)}
              <button class:dim={!present.includes(l)} onclick={() => jump(l)} tabindex="-1">{l}</button>
            {/each}
          </div>
        {/if}
      </div>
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
      {#key contact?.id ?? 'new'}
        <ContactForm {contact} {books} onsaved={saved} oncancel={() => (contact ? (editing = false) : history.back())} />
      {/key}
    {:else if contact}
      {@const c = contact}
      {@const phone = preferred(c.phones)}
      {@const email = preferred(c.emails)}
      {@const addr = c.addresses?.[0]}
      <div class="contact">
        <header class="head">
          <ContactAvatar id={c.id} name={c.name} size={app.mobile ? 4 : 6} />
          <div class="ident">
            <h1>
              {c.name}
              <button class="starbtn" class:on={c.starred} onclick={star} aria-pressed={c.starred} title={c.starred ? t('contacts.unstar') : t('contacts.star')} aria-label={c.starred ? t('contacts.unstar') : t('contacts.star')}>
                <Star size={22} />
              </button>
            </h1>
            {#if c.title || c.org}<p class="role">{[c.title, c.org].filter(Boolean).join(' · ')}</p>{/if}
            <div class="tags">
              <span class="chip book">{bookName(c.book)}</span>
              {#each c.tags ?? [] as tag (tag)}<span class="chip tag">#{tag}</span>{/each}
            </div>
          </div>
          <span class="spacer"></span>
          {#if !app.mobile}<PanelToggles panels={['list']} />{/if}
        </header>

        <div class="actions">
          <button class="primary" disabled={!phone} onclick={() => open('tel:' + dial(phone))}><Phone size={16} />{t('contacts.call')}</button>
          <button disabled={!phone} onclick={() => open('sms:' + dial(phone))}><MessageSquare size={16} />{t('contacts.message')}</button>
          <button disabled={!email} onclick={() => open('mailto:' + email)}><Mail size={16} />{t('contacts.email')}</button>
          <button disabled={!addr} onclick={() => addr && open(mapURL(addr, app.mobile))}><MapPin size={16} />{t('contacts.directions')}</button>
          <button onclick={share}><Share size={16} />{t('contacts.share')}</button>
          <span class="spacer"></span>
          <button onclick={() => (editing = true)}><Pencil size={15} />{t('common.edit')}</button>
          <button class="more" onclick={more} title={t('item.more')} aria-label={t('item.more')}><Ellipsis size={16} /></button>
        </div>

        {#if duplicate}
          {@const d = duplicate}
          <Banner tone="warn" icon={GitMerge}>
            <strong>{t('contacts.duplicate.title')}</strong> · {t('contacts.duplicate.text', { name: d.name, book: bookName(d.book), what: reasons[d.reason] ?? d.reason })}
            {#snippet actions()}
              <button class="flat" onclick={() => notSameAs(d)}>{t('contacts.duplicate.not_same')}</button>
              <button onclick={() => (comparing = d.id)}>{t('contacts.duplicate.compare')}</button>
            {/snippet}
          </Banner>
        {/if}

        <div class="body">
          <div class="card fields">
            {#if c.phones?.length}
              {#snippet phones()}
                {#each c.phones ?? [] as p, i (i)}
                  <div class="val">
                    <span class="vtype">{valueType(p, 'phone')}</span>
                    <a href="tel:{dial(p.value)}" onclick={(ev) => (ev.preventDefault(), open('tel:' + dial(p.value)))}>{p.value}</a>
                    {#if p.pref && c.phones!.length > 1}<span class="pill">{t('contacts.primary')}</span>{/if}
                    <span class="hover">
                      <button title={t('contacts.call')} aria-label={t('contacts.call')} onclick={() => open('tel:' + dial(p.value))}><Phone size={15} /></button>
                      <button title={t('contacts.message')} aria-label={t('contacts.message')} onclick={() => open('sms:' + dial(p.value))}><MessageSquare size={15} /></button>
                      <button title={t('contacts.copy')} aria-label={t('contacts.copy')} onclick={() => copy(p.value)}><Copy size={15} /></button>
                    </span>
                  </div>
                {/each}
              {/snippet}
              {@render field(t('contacts.phone'), phones)}
            {/if}
            {#if c.emails?.length}
              {#snippet emails()}
                {#each c.emails ?? [] as m, i (i)}
                  <div class="val">
                    <span class="vtype">{valueType(m, 'email')}</span>
                    <a href="mailto:{m.value}" onclick={(ev) => (ev.preventDefault(), open('mailto:' + m.value))}>{m.value}</a>
                    {#if m.pref && c.emails!.length > 1}<span class="pill">{t('contacts.primary')}</span>{/if}
                    <span class="hover">
                      <button title={t('contacts.email')} aria-label={t('contacts.email')} onclick={() => open('mailto:' + m.value)}><Mail size={15} /></button>
                      <button title={t('contacts.copy')} aria-label={t('contacts.copy')} onclick={() => copy(m.value)}><Copy size={15} /></button>
                    </span>
                  </div>
                {/each}
              {/snippet}
              {@render field(t('contacts.email'), emails)}
            {/if}
            {#if c.addresses?.length}
              {#snippet addresses()}
                {#each c.addresses ?? [] as a, i (i)}
                  <div class="val top">
                    <span class="vtype">{a.type ? (typeKey(a.type, 'phone') ? tx(typeKey(a.type, 'phone')) : a.type) : ''}</span>
                    <span class="addr">
                      {#each addressLines(a) as line (line)}<span>{line}</span>{/each}
                      <a href={mapURL(a, app.mobile)} onclick={(ev) => (ev.preventDefault(), open(mapURL(a, app.mobile)))}>{t('contacts.open_map')}</a>
                    </span>
                    <span class="hover"><button title={t('contacts.copy')} aria-label={t('contacts.copy')} onclick={() => copy(addressLines(a).join('\n'))}><Copy size={15} /></button></span>
                  </div>
                {/each}
              {/snippet}
              {@render field(t('contacts.address'), addresses)}
            {/if}
            {#if c.urls?.length}
              {#snippet urls()}
                {#each c.urls ?? [] as u (u)}
                  <div class="val">
                    <span class="vtype"></span>
                    <a href={websiteHref(u)} onclick={(ev) => (ev.preventDefault(), open(websiteHref(u)))}>{websiteLabel(u)}</a>
                  </div>
                {/each}
              {/snippet}
              {@render field(t('contacts.website'), urls)}
            {/if}
            {#if c.birthday.date}
              {#snippet bdayField()}
                <div class="val">
                  <span class="vtype"></span>
                  <span>{bday ? (bday.year ? longDate : monthDay).format(new Date(bday.year || 2000, bday.month - 1, bday.day)) : c.birthday.date}</span>
                  {#if bday}
                    <span class="pill neutral">
                      {bday.turns ? `${t('contacts.birthday.turns_short', { n: bday.turns })} ` : ''}{bday.days === 0 ? t('contacts.birthday.today') : t('contacts.birthday.in', { n: bday.days })}
                    </span>
                  {/if}
                </div>
              {/snippet}
              {@render field(t('contacts.birthday'), bdayField)}
            {/if}
            {#if c.note_html.trim()}
              {#snippet note()}<div class="note"><Markdown html={c.note_html} /></div>{/snippet}
              {@render field(t('contacts.note'), note)}
            {/if}
            <footer>
              <span class="muted">{t('contacts.footer', { book: bookName(c.book), date: shortDate.format(new Date(c.updated)), version: c.version || '?' })}</span>
              <button class="flat linkish" onclick={() => openDraft(ContactService.Edit(c.id))} title={t('event.edit_text.title')}>{t('event.edit_text')}</button>
            </footer>
          </div>
          <ContactSide contact={c} {today} />
        </div>
      </div>
      {#if comparing}
        <CompareDialog
          a={c}
          otherId={comparing}
          {books}
          onopen={(other) => ((comparing = ''), go(href('contacts', other)))}
          onnotsame={() => duplicate && notSameAs(duplicate)}
          onclose={() => (comparing = '')}
        />
      {/if}
    {:else}
      <p class="empty">{t('contacts.select')}</p>
    {/if}
  </section>
</div>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

{#if newDialog}
  <Dialog labelledby="contact-form-title" onclose={closeNew} width="46rem" tall>
    <ContactForm contact={null} {books} onsaved={saved} oncancel={closeNew} />
  </Dialog>
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, 24rem) minmax(0, 1fr);
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: minmax(0, 1fr);
  }

  /* Wide screens (1920×1080): a wider list. */
  @media (min-width: 1600px) {
    .split {
      grid-template-columns: var(--list-w, 26rem) minmax(0, 1fr);
    }
    .split.nolist {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  /* ── The list ── */
  nav {
    position: relative;
    border-right: 1px solid var(--border);
    background: var(--pane);
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
  }
  .listhead {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 1.1rem 1rem 0.6rem;
  }
  .listhead h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  /* The phone: the same title size as the item lists (app.css .toolbar h1). */
  :global(html.mobile) .listhead h1 {
    font-size: 1.25rem;
  }
  .total {
    color: var(--fg-faint);
    font-variant-numeric: tabular-nums;
  }
  .listhead .spacer {
    flex: 1;
  }
  .searchbox {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin: 0 1rem;
    padding: 0 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .searchbox input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    box-shadow: none;
    outline: none;
    padding: 0.45rem 0;
  }
  .searchbox:focus-within {
    border-color: var(--accent);
  }
  .filters {
    padding: 0.7rem 1rem 0.6rem;
    border-bottom: 1px solid var(--border);
  }
  .filters :global(.chip-btn) {
    padding: 0.25em 0.85em;
    font-size: var(--text-sm);
  }
  .listwrap {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
  }
  /* min-width 0 (and minmax(0, 1fr) columns): a long name or line ends in
     … instead of widening the list past the phone's edge. */
  .clist {
    flex: 1;
    min-width: 0;
    overflow-y: auto;
    margin: 0;
    padding: 0 1.6rem 1rem 0.5rem;
    list-style: none;
  }
  .letter {
    position: sticky;
    top: 0;
    z-index: 1;
    padding: 0.6rem 0.6rem 0.2rem;
    background: var(--pane);
    color: var(--accent);
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .clist a {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.45rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
  }
  .clist a:hover {
    background: var(--bg-hover);
  }
  .clist li.selected > a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .clist li.picked > a {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
  }
  .who {
    display: flex;
    flex-direction: column;
    min-width: 0;
    flex: 1;
  }
  .who strong,
  .sub {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sub {
    font-size: var(--text-sm);
  }
  .star {
    display: inline-flex;
    color: var(--warn);
  }
  .empty {
    padding: 1rem;
  }
  .rail {
    position: absolute;
    top: 0.3rem;
    right: 0.25rem;
    bottom: 0.3rem;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    align-items: center;
    max-height: 40rem;
  }
  .rail button {
    border: none;
    background: none;
    padding: 0 0.3rem;
    min-height: 0;
    font-size: 0.68rem;
    line-height: 1.2;
    color: var(--fg-muted);
  }
  .rail button:hover {
    color: var(--accent);
  }
  .rail button.dim {
    color: var(--fg-faint);
    opacity: 0.6;
  }
  .selbar {
    padding: 0.75rem 1rem;
    border-top: 1px solid var(--border);
  }

  /* ── One contact ── */
  .contact {
    display: flex;
    flex-direction: column;
    gap: 1.1rem;
    width: 100%;
    max-width: 72rem;
    /* Wide screens: centred, like Journal. */
    margin: 0 auto;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 1.4rem;
  }
  .ident {
    min-width: 0;
  }
  .ident h1 {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0;
    font-size: 2rem;
    line-height: 1.2;
  }
  .starbtn {
    display: inline-flex;
    border: none;
    background: none;
    padding: 0.2rem;
    color: var(--fg-faint);
  }
  .starbtn:hover,
  .starbtn.on {
    color: var(--warn);
  }
  .starbtn.on :global(svg) {
    fill: currentColor;
  }
  .role {
    margin: 0.2rem 0 0.5rem;
    color: var(--fg-muted);
    font-size: var(--text-md);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .chip {
    padding: 0.1rem 0.6rem;
    border-radius: 999px;
    font-size: var(--text-sm);
  }
  .chip.book {
    background: var(--control);
    color: var(--fg-muted);
  }
  .chip.tag {
    background: var(--tag-bg);
    color: var(--tag);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .actions button {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.45rem 0.85rem;
    font-weight: 500;
  }
  .actions .more {
    padding: 0.45rem 0.55rem;
  }
  .spacer {
    flex: 1;
  }
  .body {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(18rem, 26rem);
    gap: 1.1rem;
    align-items: start;
  }
  @media (max-width: 1400px) {
    .body {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .card {
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .fields {
    padding: 0.4rem 1.3rem 0.9rem;
  }
  .field {
    display: grid;
    grid-template-columns: 9rem minmax(0, 1fr);
    gap: 0.75rem;
    padding: 0.85rem 0;
    border-bottom: 1px solid var(--border);
  }
  .flabel {
    padding-top: 0.3rem;
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--fg-muted);
  }
  .fvals {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    min-width: 0;
  }
  .val {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.3rem 0.5rem;
    margin: 0 -0.5rem;
    border-radius: var(--radius);
    min-width: 0;
  }
  .val.top {
    align-items: flex-start;
  }
  .val:hover {
    background: var(--bg-alt);
  }
  .vtype {
    flex: none;
    width: 5.5rem;
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .val a {
    overflow-wrap: anywhere;
  }
  .addr {
    display: flex;
    flex-direction: column;
  }
  .addr a {
    margin-top: 0.15rem;
    font-weight: 600;
  }
  .pill {
    flex: none;
    padding: 0.05rem 0.5rem;
    border-radius: 999px;
    font-size: var(--text-xs);
    background: var(--accent-soft);
    color: var(--accent);
  }
  .pill.neutral {
    background: var(--control);
    color: var(--fg-muted);
  }
  .hover {
    margin-left: auto;
    display: inline-flex;
    gap: 0.15rem;
    visibility: hidden;
  }
  .val:hover .hover,
  .hover:focus-within {
    visibility: visible;
  }
  .hover button {
    display: inline-flex;
    border: none;
    background: none;
    padding: 0.2rem;
    color: var(--fg-muted);
  }
  .hover button:hover {
    color: var(--accent);
  }
  .note :global(p:first-child) {
    margin-top: 0;
  }
  .note :global(p:last-child) {
    margin-bottom: 0;
  }
  footer {
    display: flex;
    align-items: center;
    gap: 1rem;
    padding-top: 0.9rem;
    font-size: var(--text-sm);
  }
  .linkish {
    margin-left: auto;
    color: var(--link);
    font-weight: 600;
  }
  .flat {
    border: none;
    background: none;
  }
  .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    margin-bottom: 0.5rem;
  }

  /* The phone: the list, or one contact with a way back. */
  :global(html.mobile) .split {
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .split.open > nav,
  :global(html.mobile) .split:not(.open) > section {
    display: none;
  }
  :global(html.mobile) nav {
    border-right: none;
  }
  :global(html.mobile) .head {
    gap: 0.9rem;
  }
  :global(html.mobile) .ident h1 {
    font-size: 1.5rem;
  }
  :global(html.mobile) .actions button {
    padding: 0.45rem 0.65rem;
  }
  :global(html.mobile) .body {
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .field {
    grid-template-columns: minmax(0, 1fr);
    gap: 0.3rem;
  }
  :global(html.mobile) .hover {
    visibility: visible;
  }
</style>
