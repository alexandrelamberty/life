<script lang="ts">
  // Notebooks, calendars and address books, and the default ones (decision
  // 0033). Slugs are not renamed here: they are part of the DAV address
  // phones use (`life collections rename` can).
  import { CollectionService, SettingsService, message, type CollectionInfo, type DefaultInfo } from '../lib/api'
  import { defaultKeys } from '../lib/config'
  import { calendarPurposes, holdingText, kindLabel, kindOf, lockedHolds, purposeLabel } from '../lib/collections'
  import { app, attempt, confirmDialog } from '../lib/state.svelte'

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

  const groups = [
    { kind: 'notebook', title: 'Notebooks' },
    { kind: 'calendar', title: 'Calendars' },
    { kind: 'addressbook', title: 'Address books' },
  ]

  /** fits lists the collections that can serve a purpose. */
  function fits(p: string): CollectionInfo[] {
    return list.filter(
      (c) => c.kind === kindOf(p) && (c.kind !== 'calendar' || (c.holding ?? []).some((h) => h.purpose === p && h.takes)),
    )
  }

  /** unsetConfig removes a [defaults] key from config.toml, so the choice here applies (decision 0040). */
  async function unsetConfig(p: string) {
    const s = await attempt(SettingsService.SetConfig([{ key: `defaults.${defaultKeys[p]}`, value: null }]), 'Removed from config.toml')
    if (s) app.settings = s
  }

  async function setDefault(p: string, id: string) {
    await attempt(CollectionService.SetDefault(p, id), id ? `Default for ${purposeLabel(p)} set` : 'Default cleared')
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
      app.notify(form.id ? 'Saved' : `Created ${kindLabel(form.kind)} “${form.name}”`)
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
      title: `Delete the ${kindLabel(c.kind)} “${c.name}”?`,
      message: 'Only an empty one can be deleted. It is deleted on every device at the next sync.',
      confirm: 'Delete',
      danger: true,
    })
    if (!ok) return
    if ((await attempt(CollectionService.Delete(c.id), 'Deleted')) !== undefined && form?.id === c.id) form = null
  }

  function sourceText(d: DefaultInfo): string {
    switch (d.source) {
      case 'config':
        return 'set in config.toml'
      case 'only':
        return 'the only one'
    }
    return ''
  }
</script>

<div class="screen">
  <div class="toolbar">
    <h2>Collections</h2>
    <span class="spacer"></span>
    <button onclick={() => create('notebook')}>New notebook</button>
    <button onclick={() => create('calendar')}>New calendar</button>
    <button onclick={() => create('addressbook')}>New address book</button>
  </div>
  {#if error}<p class="error">{error}</p>{/if}

  {#if form}
    <form class="form panel" onsubmit={save}>
      <h2>{form.id ? `Edit ${kindLabel(form.kind)}` : `New ${kindLabel(form.kind)}`}</h2>
      <label>Name <input bind:value={form.name} required /></label>
      {#if form.id}
        <p class="muted">
          Address name <code>{form.slug}</code> stays: phones and other calendar apps use it
          (<code>life collections rename</code> changes it).
        </p>
      {/if}
      <label>Description <input bind:value={form.description} /></label>
      <div class="row">
        <label class="inline">
          Colour
          <input type="color" value={form.color || '#888888'} oninput={(e) => form && (form.color = e.currentTarget.value)} />
        </label>
        {#if form.color}<button type="button" class="link" onclick={() => form && (form.color = '')}>No colour</button>{/if}
      </div>
      {#if form.kind === 'calendar'}
        <fieldset>
          <legend>Holds</legend>
          {#each calendarPurposes as p (p)}
            {@const locked = form.locked.includes(p)}
            <label class="inline" title={locked ? `It holds ${purposeLabel(p)}: move or delete them first` : ''}>
              <input
                type="checkbox"
                checked={form.holds.includes(p)}
                disabled={locked}
                onchange={(e) => toggle(p, e.currentTarget.checked)}
              />
              {purposeLabel(p)}
            </label>
          {/each}
          <p class="muted small">Only these can be added to it. A kind it still has entries of cannot be removed.</p>
        </fieldset>
      {/if}
      {#if formError}<p class="error" role="alert">{formError}</p>{/if}
      <div class="row">
        <button type="button" onclick={() => (form = null)}>Cancel</button>
        <button class="primary" type="submit" disabled={saving}>{form.id ? 'Save' : 'Create'}</button>
      </div>
    </form>
  {/if}

  <section>
    <h2>Defaults on this device</h2>
    <p class="muted">Where new entries go when you do not choose. The CLI on this computer uses them too.</p>
    <table>
      <tbody>
        {#each defaults as d (d.purpose)}
          {@const options = fits(d.purpose)}
          <tr>
            <th scope="row">{purposeLabel(d.purpose)}</th>
            <td>
              {#if d.source === 'config'}
                <code>{d.config_slug}</code>
                {#if !d.collection}<span class="error">missing</span>{/if}
                <button class="link" onclick={() => unsetConfig(d.purpose)}>Remove from config.toml</button>
              {:else}
                <select
                  value={d.source === 'stored' ? (d.collection?.id ?? '') : ''}
                  onchange={(e) => setDefault(d.purpose, e.currentTarget.value)}
                  aria-label="Default for {purposeLabel(d.purpose)}"
                >
                  <option value="">
                    {#if d.purpose === 'notebook'}inbox (built in){:else if d.collection}{d.collection.name} (the only one){:else}Ask
                      each time{/if}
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
      <p class="muted small">A default set in config.toml (<code>[defaults]</code>) wins; remove it to choose here.</p>
    {/if}
  </section>

  {#each groups as g (g.kind)}
    {@const items = list.filter((c) => c.kind === g.kind)}
    <section>
      <h2>{g.title}</h2>
      {#if items.length === 0}
        <p class="muted">None.</p>
      {:else}
        <ul>
          {#each items as c (c.id)}
            <li>
              <span class="swatch" style:background={c.color || 'transparent'}></span>
              <span class="name">
                {c.name}
                {#if c.name !== c.slug}<span class="muted">{c.slug}</span>{/if}
                {#each c.default_for ?? [] as p (p)}<span class="chip" title="The default for new {purposeLabel(p)}"
                    >default · {purposeLabel(p)}</span
                  >{/each}
                <br />
                <span class="muted small">
                  {#if c.kind === 'calendar'}{holdingText(c.holding ?? []) || 'empty'}{:else}{c.count}
                    {c.kind === 'notebook' ? 'items' : 'contacts'}{/if}
                  {#if c.description}· {c.description}{/if}
                </span>
              </span>
              <span class="actions">
                <button class="link" onclick={() => edit(c)}>Edit</button>
                <button
                  class="link danger"
                  onclick={() => remove(c)}
                  disabled={c.count > 0}
                  title={c.count > 0 ? 'Not empty: move or delete what it holds first' : ''}>Delete</button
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
