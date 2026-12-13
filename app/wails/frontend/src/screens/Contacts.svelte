<script lang="ts">
  // Contacts: the list and one contact; on the phone, one at a time, and
  // phone numbers and e-mail addresses open the dialer or the mail app.
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Splitter from '../components/Splitter.svelte'
  import { showList } from '../lib/columns'
  import { ContactService, UI, message, type Collection, type Contact, type ContactSummary } from '../lib/api'
  import { debounce } from '../lib/debounce'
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
      'Saved',
    )
    if (saved) {
      editing = false
      contact = saved
      go(href('contacts', saved.id))
    }
  }

  async function remove() {
    if (!contact) return
    if (!(await confirmDialog({ title: `Delete ${contact.name}?`, message: 'It is deleted on every device at the next sync.', confirm: 'Delete', danger: true }))) return
    if ((await attempt(ContactService.Delete(contact.id), 'Deleted')) !== undefined) go(href('contacts'))
  }

  /** dial is a phone number as a tel: link wants it: digits, + * #, no spaces. */
  function dial(p: string): string {
    return p.replace(/[^\d+*#,;]/g, '')
  }

  function address(a: NonNullable<Contact['addresses']>[number]): string {
    return [a.pobox, a.extended, a.street, [a.code, a.locality].filter(Boolean).join(' '), a.region, a.country].filter(Boolean).join(', ')
  }
</script>

<div class="split" class:open={!!id} class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
  <nav>
    {#if !app.mobile}<Splitter column="contacts.list" label="Resize the list" />{/if}
    <div class="row top">
      <input bind:value={query} placeholder="Search name, e-mail, phone" aria-label="Search contacts" />
      <button class="primary" onclick={() => go(href('contacts', 'new'))}>New</button>
    </div>
    <ul class="list">
      {#each list as c (c.id)}
        <li class:selected={c.id === id}>
          <a href={href('contacts', c.id)}>
            <strong>{c.name}</strong>
            <div class="muted small">{[c.org, c.email, c.phone].filter(Boolean).join(' · ')}</div>
          </a>
        </li>
      {:else}
        <li class="empty">No contacts.</li>
      {/each}
    </ul>
  </nav>
  {/if}
  <section class="screen">
    {#if app.mobile}<a class="back" href={href('contacts')}><ChevronLeft size={20} />Contacts</a>{/if}
    {#if error}
      <p class="error">{error}</p>
    {:else if editing}
      <form class="form" onsubmit={save}>
        <h1>{contact ? 'Edit contact' : 'New contact'}</h1>
        <label>Display name <input bind:value={form.name} required /></label>
        <div class="row">
          <label>Given name <input bind:value={form.given} /></label>
          <label>Family name <input bind:value={form.family} /></label>
        </div>
        <div class="row">
          <label>Organisation <input bind:value={form.org} /></label>
          <label>Job title <input bind:value={form.title} /></label>
        </div>
        {#each form.emails as _, i (i)}
          <label>E-mail <input type="email" bind:value={form.emails[i]} /></label>
        {/each}
        <button type="button" class="link" onclick={() => form.emails.push('')}>+ e-mail</button>
        {#each form.phones as _, i (i)}
          <label>Phone <input type="tel" bind:value={form.phones[i]} /></label>
        {/each}
        <button type="button" class="link" onclick={() => form.phones.push('')}>+ phone</button>
        <div class="row">
          <label>Birthday <input bind:value={form.birthday} placeholder="1815-12-10 or --12-10" /></label>
          {#if !contact}
            <label>
              Address book
              <select bind:value={form.book}>
                <option value="">{books.find((b) => b.default)?.name ?? 'ask'} (default)</option>
                {#each books as b (b.slug)}<option value={b.slug}>{b.name || b.slug}</option>{/each}
              </select>
            </label>
          {/if}
        </div>
        <label>Note <textarea rows="4" bind:value={form.note}></textarea></label>
        <div class="row">
          <button class="primary" type="submit">Save</button>
          <button type="button" onclick={() => (contact ? (editing = false) : history.back())}>Cancel</button>
        </div>
      </form>
    {:else if contact}
      <div class="toolbar">
        <h1>{contact.name}</h1>
        <span class="spacer"></span>
        <button onclick={() => openDraft(ContactService.Edit(contact!.id))} title="Every property, as text">Edit as text</button>
        <button class="primary" onclick={edit}>Edit</button>
        <button class="danger" onclick={remove}>Delete</button>
        <PanelToggles panels={['list']} />
      </div>
      {#if contact.org || contact.title}<p>{[contact.title, contact.org].filter(Boolean).join(', ')}</p>{/if}
      <dl>
        {#each contact.emails ?? [] as e (e)}<dt>E-mail</dt><dd><a href="mailto:{e}" onclick={(ev) => (ev.preventDefault(), UI.OpenURL('mailto:' + e))}>{e}</a></dd>{/each}
        {#each contact.phones ?? [] as p (p)}
          <dt>Phone</dt>
          <dd><a href="tel:{dial(p)}" onclick={(ev) => (ev.preventDefault(), UI.OpenURL('tel:' + dial(p)))}>{p}</a></dd>
        {/each}
        {#each contact.addresses ?? [] as a, i (i)}<dt>Address{a.type ? ` (${a.type})` : ''}</dt><dd>{address(a)}</dd>{/each}
        {#if contact.birthday.date}<dt>Birthday</dt><dd>{contact.birthday.date}</dd>{/if}
        <dt>Address book</dt><dd>{contact.book}</dd>
      </dl>
      {#if contact.note_html.trim()}<Markdown html={contact.note_html} />{/if}
      <hr />
      <Links refId={contact.id} />
    {:else}
      <p class="empty">Select a contact.</p>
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
