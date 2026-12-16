<script lang="ts">
  // Notebooks, calendars and address books, and the default ones (decision
  // 0033). Slugs are not renamed here: they are part of the DAV address
  // phones use (`life collections rename` can).
  import { esc, t, tx } from '../lib/i18n.svelte'
  import { CollectionService, SettingsService, message, type CollectionInfo, type DefaultInfo } from '../lib/api'
  import { defaultKeys } from '../lib/config'
  import { calendarPurposes, holdingText, kindLabel, kindOf, lockedHolds, purposeLabel } from '../lib/collections'
  import { app, attempt, confirmDialog } from '../lib/state.svelte'
  import { collectionColors, paletteHex, paletteNames } from '../lib/colors'

  let list: CollectionInfo[] = $state([])
  let defaults: DefaultInfo[] = $state([])
  let error = $state('')

  // The form: a collection being edited (id) or created (kind).
  interface Form {
    id: string
    kind: string
    slug: string
    name: string
    description: string
    color: string
    holds: string[]
    locked: string[]
  }
  let form: Form | null = $state(null)
  let formError = $state('')
  let saving = $state(false)

  $effect(() => {
    void app.version
    Promise.all([CollectionService.List(), CollectionService.Defaults()])
      .then(([l, d]) => {
        list = l ?? []
        defaults = d ?? []
        error = ''
      })
      .catch((e) => (error = message(e)))
  })

  // i18n: collections.group.*
  // i18n: collections.new.*
  // i18n: collections.source.*
  const groups = ['notebook', 'calendar', 'addressbook']

  /** fits lists the collections that can serve a purpose. */
  function fits(p: string): CollectionInfo[] {
    return list.filter(
      (c) => c.kind === kindOf(p) && (c.kind !== 'calendar' || (c.holding ?? []).some((h) => h.purpose === p && h.takes)),
    )
  }

  /** unsetConfig removes a [defaults] key from config.toml, so the choice here applies (decision 0040). */
  async function unsetConfig(p: string) {
    const s = await attempt(SettingsService.SetConfig([{ key: `defaults.${defaultKeys[p]}`, value: null }]), t('collections.removed_config'))
    if (s) app.settings = s
  }

  async function setDefault(p: string, id: string) {
    await attempt(CollectionService.SetDefault(p, id), id ? t('collections.default_set', { purpose: purposeLabel(p) }) : t('collections.default_cleared'))
  }

  function edit(c: CollectionInfo) {
    formError = ''
    form = {
      id: c.id,
      kind: c.kind,
      slug: c.slug,
      name: c.name,
      description: c.description,
      color: c.color,
      holds: (c.holding ?? []).filter((h) => h.takes).map((h) => h.purpose),
      locked: lockedHolds(c.holding ?? []),
    }
  }

  function create(kind: string) {
    formError = ''
    form = {
      id: '',
      kind,
      slug: '',
      name: '',
      description: '',
      color: '',
      holds: kind === 'calendar' ? [...calendarPurposes] : [],
      locked: [],
    }
  }

  function toggle(p: string, on: boolean) {
    if (!form) return
    form.holds = on ? [...form.holds, p] : form.holds.filter((x) => x !== p)
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!form || saving) return
    saving = true
    formError = ''
    const input = {
      kind: form.kind,
      name: form.name,
      description: form.description,
      color: form.color,
      holds: form.kind === 'calendar' ? calendarPurposes.filter((p) => form!.holds.includes(p)) : [],
    }
    try {
      if (form.id) await CollectionService.Update(form.id, input)
      else await CollectionService.Create(input)
      app.notify(form.id ? t('item.saved') : t('collections.created', { kind: kindLabel(form.kind), name: form.name }))
      form = null
      app.changed()
    } catch (err) {
      formError = message(err)
    } finally {
      saving = false
    }
  }

  async function remove(c: CollectionInfo) {
    const ok = await confirmDialog({
      title: t('collections.delete.title', { kind: kindLabel(c.kind), name: c.name }),
      message: t('collections.delete.message'),
      confirm: t('common.delete'),
      danger: true,
    })
    if (!ok) return
    if ((await attempt(CollectionService.Delete(c.id), t('item.deleted'))) !== undefined && form?.id === c.id) form = null
  }

  function sourceText(d: DefaultInfo): string {
    return d.source === 'config' || d.source === 'only' ? tx(`collections.source.${d.source}`) : ''
  }
</script>

<div class="screen">
  <div class="toolbar">
    <h2>{t('collections.title')}</h2>
    <span class="spacer"></span>
    {#each groups as k (k)}<button onclick={() => create(k)}>{tx(`collections.new.${k}`)}</button>{/each}
  </div>
  {#if error}<p class="error">{error}</p>{/if}

  {#if form}
    <form class="form panel" onsubmit={save}>
      <h2>{form.id ? t('collections.edit_kind', { kind: kindLabel(form.kind) }) : t('collections.new_kind', { kind: kindLabel(form.kind) })}</h2>
      <label>{t('common.name')} <input bind:value={form.name} required /></label>
      {#if form.id}
        <p class="muted">
          {@html t('collections.slug_stays', { slug: `<code>${esc(form.slug)}</code>`, cmd: '<code>life collections rename</code>' })}
        </p>
      {/if}
      <label>{t('collections.description')} <input bind:value={form.description} /></label>
      <div class="row">
        <label class="inline colour">
          {t('collections.colour')}
          <input type="color" value={form.color || '#888888'} oninput={(e) => form && (form.color = e.currentTarget.value)} />
        </label>
        <span class="swatches">
          {#each paletteNames as name (name)}
            {@const hex = paletteHex[name]}
            <button
              type="button"
              class="preset"
              class:on={form.color.toLowerCase() === hex}
              style:background={hex}
              title={hex}
              aria-label={hex}
              aria-pressed={form.color.toLowerCase() === hex}
              onclick={() => form && (form.color = hex)}
            ></button>
          {/each}
        </span>
        {#if form.color}<button type="button" class="link" onclick={() => form && (form.color = '')}>{t('collections.no_colour')}</button>{/if}
      </div>
      {#if form.kind === 'calendar'}
        <fieldset>
          <legend>{t('collections.holds')}</legend>
          {#each calendarPurposes as p (p)}
            {@const locked = form.locked.includes(p)}
            <label class="inline" title={locked ? t('collections.locked', { purpose: purposeLabel(p) }) : ''}>
              <input
                type="checkbox"
                checked={form.holds.includes(p)}
                disabled={locked}
                onchange={(e) => toggle(p, e.currentTarget.checked)}
              />
              {purposeLabel(p)}
            </label>
          {/each}
          <p class="muted small">{t('collections.holds.help')}</p>
        </fieldset>
      {/if}
      {#if formError}<p class="error" role="alert">{formError}</p>{/if}
      <div class="row">
        <button type="button" onclick={() => (form = null)}>{t('common.cancel')}</button>
        <button class="primary" type="submit" disabled={saving}>{form.id ? t('common.save') : t('common.create')}</button>
      </div>
    </form>
  {/if}

  <section>
    <h2>{t('collections.defaults')}</h2>
    <p class="muted">{t('collections.defaults.help')}</p>
    <table>
      <tbody>
        {#each defaults as d (d.purpose)}
          {@const options = fits(d.purpose)}
          <tr>
            <th scope="row">{purposeLabel(d.purpose)}</th>
            <td>
              {#if d.source === 'config'}
                <code>{d.config_slug}</code>
                {#if !d.collection}<span class="error">{t('collections.missing')}</span>{/if}
                <button class="link" onclick={() => unsetConfig(d.purpose)}>{t('collections.remove_config')}</button>
              {:else}
                <select
                  value={d.source === 'stored' ? (d.collection?.id ?? '') : ''}
                  onchange={(e) => setDefault(d.purpose, e.currentTarget.value)}
                  aria-label={t('collections.default_for', { purpose: purposeLabel(d.purpose) })}
                >
                  <option value="">
                    {#if d.purpose === 'notebook'}{t('collections.inbox_builtin')}{:else if d.collection}{t('collections.only_one', { name: d.collection.name })}{:else}{t(
                        'collections.ask_each',
                      )}{/if}
                  </option>
                  {#each options as c (c.id)}
                    <option value={c.id}>{c.name}</option>
                  {/each}
                </select>
              {/if}
            </td>
            <td class="muted">{sourceText(d)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if defaults.some((d) => d.source === 'config')}
      <p class="muted small">{@html t('collections.config_wins', { section: '<code>[defaults]</code>' })}</p>
    {/if}
  </section>

  {#each groups as g (g)}
    {@const items = list.filter((c) => c.kind === g)}
    {@const colors = collectionColors(items)}
    <section>
      <h2>{tx(`collections.group.${g}`)}</h2>
      {#if items.length === 0}
        <p class="muted">{t('common.none')}</p>
      {:else}
        <ul>
          {#each items as c (c.id)}
            <li>
              <span class="swatch" style:background={colors.get(c.id)}></span>
              <span class="name">
                {c.name}
                {#if c.name !== c.slug}<span class="muted">{c.slug}</span>{/if}
                {#each c.default_for ?? [] as p (p)}<span class="chip" title={t('collections.default_new', { purpose: purposeLabel(p) })}
                    >{t('collections.default_chip', { purpose: purposeLabel(p) })}</span
                  >{/each}
                <br />
                <span class="muted small">
                  {#if c.kind === 'calendar'}{holdingText(c.holding ?? []) || t('collections.empty')}{:else}{t(c.kind === 'notebook' ? 'collections.items' : 'collections.contacts', {
                      n: c.count,
                    })}{/if}
                  {#if c.description}· {c.description}{/if}
                </span>
              </span>
              <span class="actions">
                <button class="link" onclick={() => edit(c)}>{t('common.edit')}</button>
                <button
                  class="link danger"
                  onclick={() => remove(c)}
                  disabled={c.count > 0}
                  title={c.count > 0 ? t('collections.not_empty') : ''}>{t('common.delete')}</button
                >
              </span>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/each}
</div>

<style>
  .form .row > label.colour {
    flex: none;
  }
  .swatches {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .preset {
    width: 1.25rem;
    height: 1.25rem;
    min-height: 0;
    padding: 0;
    border-radius: 50%;
    border: 2px solid transparent;
    box-shadow: 0 0 0 1px var(--border);
  }
  .preset.on {
    border-color: var(--panel);
    box-shadow: 0 0 0 2px var(--fg);
  }
  section {
    margin-bottom: 1.75rem;
    max-width: 48rem;
  }

  /* Wide screens (1920×1080): the content takes the full width. */
  @media (min-width: 1600px) {
    section {
      max-width: none;
    }
  }
  h2 {
    font-size: 1rem;
    margin: 0 0 0.5rem;
  }
  .panel {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    padding: 1rem;
    margin-bottom: 1.5rem;
  }
  fieldset {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    display: flex;
    gap: 1rem;
    flex-wrap: wrap;
  }
  label.inline {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 0.4rem;
    color: var(--fg);
  }
  table {
    border-collapse: collapse;
  }
  th {
    text-align: left;
    font-weight: normal;
    padding: 0.25rem 1rem 0.25rem 0;
    white-space: nowrap;
  }
  td {
    padding: 0.25rem 0.75rem 0.25rem 0;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    gap: 0.6rem;
    align-items: flex-start;
    padding: 0.45rem 0;
    border-bottom: 1px solid var(--border);
  }
  .swatch {
    width: 0.75rem;
    height: 0.75rem;
    border-radius: 50%;
    margin-top: 0.35rem;
    border: 1px solid var(--border);
    flex: none;
  }
  .name {
    flex: 1;
  }
  .chip {
    margin-left: 0.35rem;
  }
  .actions {
    display: flex;
    gap: 0.75rem;
  }
  button.link.danger {
    color: var(--danger);
  }
  .small {
    font-size: 0.85em;
  }
</style>
