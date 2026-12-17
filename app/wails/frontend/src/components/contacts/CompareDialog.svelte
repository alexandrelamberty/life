<script lang="ts">
  // Two contacts that look like the same person, side by side (decision
  // 0102): the fields of each, a way to open the other, and "Not the
  // same". Merging them is *later*: edit one and delete the other.
  import { t } from '../../lib/i18n.svelte'
  import Dialog from '../Dialog.svelte'
  import ContactAvatar from './ContactAvatar.svelte'
  import { ContactService, type Contact, type Collection } from '../../lib/api'
  import { addressLines } from '../../lib/contacts'
  import { app } from '../../lib/state.svelte'

  let {
    a,
    otherId,
    books,
    onopen,
    onnotsame,
    onclose,
  }: {
    a: Contact
    otherId: string
    books: Collection[]
    onopen: (id: string) => void
    onnotsame: () => void
    onclose: () => void
  } = $props()

  let b: Contact | null = $state(null)
  $effect(() => {
    void app.version
    const id = otherId
    ContactService.Get(id).then((v) => id === otherId && (b = v))
  })

  const bookName = (slug: string) => {
    const c = books.find((x) => x.slug === slug)
    return c?.name || slug
  }

  function rows(c: Contact): [string, string[]][] {
    return [
      [t('contacts.book'), [bookName(c.book)]],
      [t('contacts.org'), [c.org, c.title].filter(Boolean)],
      [t('contacts.phone'), (c.phones ?? []).map((p) => p.value)],
      [t('contacts.email'), (c.emails ?? []).map((e) => e.value)],
      [t('contacts.address'), (c.addresses ?? []).map((x) => addressLines(x).join(', '))],
      [t('contacts.birthday'), c.birthday.date ? [c.birthday.date] : []],
      [t('contacts.updated'), [c.updated.slice(0, 10)]],
    ]
  }
</script>

<Dialog labelledby="compare-title" {onclose} width="46rem">
  <h2 id="compare-title">{t('contacts.compare.title')}</h2>
  <div class="cols">
    {#each [a, b] as c, i (i)}
      <div class="col">
        {#if c}
          <div class="who">
            <ContactAvatar id={c.id} name={c.name} size={2.5} />
            <strong>{c.name}</strong>
          </div>
          <dl>
            {#each rows(c) as [label, vals] (label)}
              <dt>{label}</dt>
              <dd>{vals.length ? vals.join('\n') : '—'}</dd>
            {/each}
          </dl>
          {#if i === 1}<button onclick={() => onopen(c.id)}>{t('contacts.compare.open', { name: c.name })}</button>{/if}
        {:else}
          <p class="muted">…</p>
        {/if}
      </div>
    {/each}
  </div>
  <p class="muted small">{t('contacts.compare.merge_later')}</p>
  <div class="buttons">
    <button onclick={onnotsame}>{t('contacts.duplicate.not_same')}</button>
    <button class="primary" onclick={onclose}>{t('common.close')}</button>
  </div>
</Dialog>

<style>
  h2 {
    margin: 0 0 1rem;
    font-size: var(--text-lg);
  }
  .cols {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1.25rem;
  }
  .col {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    align-items: flex-start;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.35rem 0.75rem;
    margin: 0;
    width: 100%;
  }
  dt {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  dd {
    margin: 0;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .small {
    font-size: var(--text-sm);
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
    margin-top: 1rem;
  }
  :global(html.mobile) .cols {
    grid-template-columns: 1fr;
  }
</style>
