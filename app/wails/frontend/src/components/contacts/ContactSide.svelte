<script lang="ts">
  // Beside a contact (decision 0102): what links to it and what it links
  // to (tasks, events, notes, journal days), with a search to link a note
  // or another item to it; the next birthday; the other people at the same
  // company. The birthday's reminder is *later*.
  import { locale, t, typeName } from '../../lib/i18n.svelte'
  import Cake from '@lucide/svelte/icons/cake'
  import Plus from '@lucide/svelte/icons/plus'
  import ContactAvatar from './ContactAvatar.svelte'
  import TypeIcon from '../ui/TypeIcon.svelte'
  import { ItemService, SearchService, type Contact, type LinkedObject, type SearchResult } from '../../lib/api'
  import { birthday } from '../../lib/contacts'
  import { debounce } from '../../lib/debounce'
  import { mergeLinks } from '../../lib/itemview'
  import { linkQuery, viaLabel } from '../../lib/links'
  import { href, itemTypes, routeFor } from '../../lib/route'
  import { app, attempt } from '../../lib/state.svelte'

  let { contact, today }: { contact: Contact; today: Date } = $props()

  let out: LinkedObject[] = $state([])
  let back: LinkedObject[] = $state([])
  let links = $derived(mergeLinks(out, back, locale()))
  let adding = $state(false)
  let query = $state('')
  let found: SearchResult[] = $state([])
  let selected = $state(0)
  let input: HTMLInputElement | undefined = $state()
  let bday = $derived(contact.birthday.date ? birthday(contact.birthday.date, today) : null)

  $effect(() => {
    void app.version
    const id = contact.id
    ItemService.Outgoing(id).then((v) => id === contact.id && (out = v ?? []))
    ItemService.Backlinks(id).then((v) => id === contact.id && (back = v ?? []))
  })

  // Only items can hold a link to a contact (their links field).
  const search = debounce(async (text: string) => {
    const q = linkQuery(text)
    if (!q) return (found = [])
    try {
      const rs = (await SearchService.Query(q, 12)) ?? []
      found = rs.filter((r) => (itemTypes as readonly string[]).includes(r.kind)).slice(0, 8)
      selected = 0
    } catch {
      found = []
    }
  }, 150)

  async function link(r: SearchResult) {
    query = ''
    found = []
    adding = false
    await attempt(ItemService.Link(r.ref, contact.ref), t('links.linked', { title: r.title }))
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      ;(query = ''), (found = []), (adding = false)
      return
    }
    if (!found.length) return
    if (e.key === 'ArrowDown') selected = Math.min(selected + 1, found.length - 1)
    else if (e.key === 'ArrowUp') selected = Math.max(selected - 1, 0)
    else if (e.key === 'Enter') link(found[selected])
    else return
    e.preventDefault()
  }

  function openAdd() {
    adding = true
    queueMicrotask(() => input?.focus())
  }

  const dayFmt = $derived(new Intl.DateTimeFormat(locale(), { weekday: 'short', day: 'numeric', month: 'long' }))
</script>

<aside class="side">
  <section class="card">
    <header>
      <h2>{t('contacts.linked')}</h2>
      <span class="count">{links.length}</span>
      <button class="icon" title={t('contacts.link.add')} aria-label={t('contacts.link.add')} onclick={openAdd}><Plus size={16} /></button>
    </header>
    {#if links.length}
      <ul class="rows">
        {#each links as m (m.link.ref)}
          {@const l = m.link}
          {@const to = routeFor(l.kind, l.id)}
          {@const via = viaLabel(l.via)}
          <li>
            <TypeIcon type={l.kind} boxed size={15} />
            <span class="what">
              {#if to}<a href={to}>{l.title || l.ref}</a>{:else}<span class="error" title={t('links.not_found')}>{l.ref}</span>{/if}
              <span class="muted small">{l.kind ? typeName(l.kind) : t('links.not_found')}{via ? ` · ${via}` : ''}</span>
            </span>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted small">{t('contacts.linked.none')}</p>
    {/if}
    <div class="add">
      {#if adding}
        <input
          bind:this={input}
          bind:value={query}
          oninput={() => search(query)}
          onkeydown={key}
          onblur={() => setTimeout(() => !query && (adding = false), 150)}
          placeholder={t('contacts.link.search')}
          aria-label={t('contacts.link.add')}
          autocomplete="off"
        />
        {#if found.length}
          <ul class="found" role="listbox">
            {#each found as r, i (r.ref)}
              <li role="option" aria-selected={i === selected}>
                <button class:selected={i === selected} onmousedown={(e) => e.preventDefault()} onclick={() => link(r)}>
                  <TypeIcon type={r.kind} size={14} />
                  <span class="title">{r.title || r.ref}</span>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      {:else}
        <button class="link-btn" onclick={openAdd}>+ {t('contacts.link.add')}</button>
      {/if}
    </div>
  </section>

  {#if bday}
    <section class="card">
      <header><h2>{t('contacts.upcoming')}</h2></header>
      <div class="upcoming">
        <span class="cake"><Cake size={18} /></span>
        <span class="what">
          <strong>{t('contacts.birthday.on', { date: dayFmt.format(bday.next) })}</strong>
          <span class="muted small">
            {bday.days === 0 ? t('contacts.birthday.today') : t('contacts.birthday.in', { n: bday.days })}{bday.turns ? ` · ${t('contacts.birthday.turns_short', { n: bday.turns })}` : ''}
          </span>
        </span>
      </div>
    </section>
  {/if}

  {#if contact.same_company?.length}
    <section class="card">
      <header><h2>{t('contacts.same_company')}</h2></header>
      <ul class="rows">
        {#each contact.same_company as p (p.id)}
          <li>
            <ContactAvatar id={p.id} name={p.name} size={2} />
            <span class="what">
              <a href={href('contacts', p.id)}>{p.name}</a>
              {#if p.title}<span class="muted small">{p.title}</span>{/if}
            </span>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
</aside>

<style>
  .side {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    min-width: 0;
  }
  .card {
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    padding: 1rem 1.1rem;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  h2 {
    margin: 0;
    font-size: var(--text-md);
    font-weight: 600;
  }
  .count {
    color: var(--fg-faint);
  }
  .icon {
    margin-left: auto;
    display: inline-flex;
    border: none;
    background: none;
    color: var(--accent);
    padding: 0.2rem;
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.7rem;
  }
  .rows li,
  .upcoming {
    display: flex;
    align-items: center;
    gap: 0.7rem;
  }
  .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .what a {
    font-weight: 600;
  }
  .small {
    font-size: var(--text-sm);
  }
  p {
    margin: 0;
  }
  .add {
    position: relative;
    margin-top: 0.85rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border);
  }
  .add input {
    width: 100%;
  }
  .link-btn {
    border: none;
    background: none;
    padding: 0;
    color: var(--fg-muted);
  }
  .link-btn:hover {
    color: var(--accent);
  }
  .found {
    position: absolute;
    left: 0;
    right: 0;
    z-index: 10;
    list-style: none;
    padding: 0.25rem;
    margin: 0.2rem 0 0;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
  }
  .found button {
    display: flex;
    align-items: center;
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
  .cake {
    display: inline-flex;
    padding: 0.55rem;
    border-radius: var(--radius);
    background: var(--warn-soft);
    color: var(--warn);
  }
</style>
