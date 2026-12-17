<script lang="ts">
  // The contact form (decision 0102): names, company, phones and e-mail
  // addresses with their type and the primary one, websites, birthday, tags
  // and the note. Addresses are edited as text (Edit as text). Saving
  // rewrites only the vCard lines that changed.
  import { t, tx } from '../../lib/i18n.svelte'
  import X from '@lucide/svelte/icons/x'
  import { untrack } from 'svelte'
  import { ContactService, type Collection, type Contact, type ContactValue } from '../../lib/api'
  import { emailTypes, phoneTypes, setPrimary, splitTags, typeKey } from '../../lib/contacts'
  import { attempt, withCollection } from '../../lib/state.svelte'

  let {
    contact,
    books,
    onsaved,
    oncancel,
  }: { contact: Contact | null; books: Collection[]; onsaved: (c: Contact) => void; oncancel: () => void } = $props()

  const blank = (type: string): ContactValue => ({ value: '', type, pref: false })
  const copy = (vs: ContactValue[] | null | undefined, type: string) => (vs?.length ? vs.map((v) => ({ ...v })) : [blank(type)])

  // The form starts from the contact it opens on; the screen remounts it
  // for another one.
  const c0 = untrack(() => contact)
  let form = $state({
    book: c0?.book ?? '',
    name: c0?.name ?? '',
    given: c0?.given ?? '',
    family: c0?.family ?? '',
    org: c0?.org ?? '',
    title: c0?.title ?? '',
    phones: copy(c0?.phones, 'cell'),
    emails: copy(c0?.emails, 'home'),
    urls: c0?.urls?.length ? [...c0.urls] : [''],
    birthday: c0?.birthday.date ?? '',
    tags: (c0?.tags ?? []).map((x) => `#${x}`).join(' '),
    note: c0?.note ?? '',
  })

  /** A type the card has that the form does not offer stays selectable. */
  function options(base: string[], current: string): string[] {
    return current && !base.includes(current) ? [...base, current] : base
  }

  function label(type: string, kind: 'phone' | 'email'): string {
    const k = typeKey(type, kind)
    return k ? tx(k) : type || t('contacts.type.none')
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    const saved = await attempt(
      withCollection(
        (book) =>
          ContactService.Save({
            id: contact?.id ?? '',
            book,
            name: form.name,
            given: form.given,
            family: form.family,
            org: form.org,
            title: form.title,
            phones: form.phones,
            emails: form.emails,
            urls: form.urls,
            addresses: contact?.addresses ?? [],
            birthday: form.birthday,
            tags: splitTags(form.tags),
            starred: contact?.starred ?? false,
            note: form.note,
          }),
        form.book,
      ),
      t('item.saved'),
    )
    if (saved) onsaved(saved)
  }
</script>

{#snippet values(kind: 'phone' | 'email', list: ContactValue[], types: string[], set: (vs: ContactValue[]) => void)}
  <fieldset>
    <legend>{kind === 'phone' ? t('contacts.phone') : t('contacts.email')}</legend>
    {#each list as v, i (i)}
      <div class="value">
        <select bind:value={v.type} aria-label={t('contacts.type.label')}>
          {#each options(types, v.type) as ty (ty)}<option value={ty}>{label(ty, kind)}</option>{/each}
          {#if v.type}<option value="">{t('contacts.type.none')}</option>{/if}
        </select>
        <input type={kind === 'phone' ? 'tel' : 'email'} bind:value={v.value} aria-label={kind === 'phone' ? t('contacts.phone') : t('contacts.email')} />
        <label class="pref" title={t('contacts.primary.title')}>
          <input type="radio" name="{kind}-primary" checked={v.pref} onchange={() => set(setPrimary(list, i))} />
          {t('contacts.primary')}
        </label>
        <button type="button" class="x" aria-label={t('contacts.value.remove')} title={t('contacts.value.remove')} onclick={() => set(list.filter((_, j) => j !== i))}><X size={14} /></button>
      </div>
    {/each}
    <button type="button" class="link" onclick={() => set([...list, blank(types[0])])}>{kind === 'phone' ? t('contacts.add_phone') : t('contacts.add_email')}</button>
  </fieldset>
{/snippet}

<form class="form" onsubmit={save}>
  <h1 id="contact-form-title">{contact ? t('contacts.edit') : t('contacts.new')}</h1>
  <label>{t('contacts.display_name')} <input bind:value={form.name} required /></label>
  <div class="row">
    <label>{t('contacts.given')} <input bind:value={form.given} /></label>
    <label>{t('contacts.family')} <input bind:value={form.family} /></label>
  </div>
  <div class="row">
    <label>{t('contacts.org')} <input bind:value={form.org} /></label>
    <label>{t('contacts.job')} <input bind:value={form.title} /></label>
  </div>
  {@render values('phone', form.phones, phoneTypes, (vs) => (form.phones = vs))}
  {@render values('email', form.emails, emailTypes, (vs) => (form.emails = vs))}
  <fieldset>
    <legend>{t('contacts.website')}</legend>
    {#each form.urls as _, i (i)}
      <div class="value">
        <input type="url" bind:value={form.urls[i]} placeholder="https://" aria-label={t('contacts.website')} />
        <button type="button" class="x" aria-label={t('contacts.value.remove')} title={t('contacts.value.remove')} onclick={() => (form.urls = form.urls.filter((_, j) => j !== i))}><X size={14} /></button>
      </div>
    {/each}
    <button type="button" class="link" onclick={() => form.urls.push('')}>{t('contacts.add_website')}</button>
  </fieldset>
  <div class="row">
    <label>{t('contacts.birthday')} <input bind:value={form.birthday} placeholder={t('contacts.birthday.placeholder')} /></label>
    <label>{t('contacts.tags')} <input bind:value={form.tags} placeholder={t('contacts.tags.placeholder')} /></label>
  </div>
  {#if !contact}
    <label>
      {t('contacts.book')}
      <select bind:value={form.book}>
        <option value="">{t('event.default', { name: books.find((b) => b.default)?.name ?? t('event.ask') })}</option>
        {#each books as b (b.slug)}<option value={b.slug}>{b.name || b.slug}</option>{/each}
      </select>
    </label>
  {/if}
  <label>{t('contacts.note')} <textarea rows="4" bind:value={form.note}></textarea></label>
  <div class="row">
    <button class="primary" type="submit">{t('common.save')}</button>
    <button type="button" onclick={oncancel}>{t('common.cancel')}</button>
  </div>
</form>

<style>
  .form {
    max-width: 44rem;
    margin: 0 auto;
  }
  fieldset {
    border: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
  }
  legend {
    padding: 0;
    margin-bottom: 0.3rem;
    color: var(--fg-muted);
  }
  .value {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  /* As tall as the labelled fields (app.css: label > input). */
  .value select,
  .value input:not([type='radio']) {
    font-size: 1rem;
  }
  .value select {
    flex: none;
    width: 8.5rem;
  }
  .value input:not([type='radio']) {
    flex: 1;
    min-width: 0;
  }
  .pref {
    display: inline-flex;
    flex-direction: row;
    align-items: center;
    gap: 0.25rem;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .x {
    display: inline-flex;
    border: none;
    background: none;
    padding: 0.25rem;
    color: var(--fg-muted);
  }
  .link {
    align-self: flex-start;
  }
  :global(html.mobile) .value {
    flex-wrap: wrap;
  }
  :global(html.mobile) .value select {
    width: auto;
  }
</style>
