<script lang="ts">
  // Settings → Configuration: config.toml's keys as a form (decision 0040).
  // Each field saves when it changes; the Go side changes only that key's
  // lines in the file, checks the result and applies it at once. A field
  // the file sets has a button that removes it, so its default applies.
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Plus from '@lucide/svelte/icons/plus'
  import Check from '@lucide/svelte/icons/check'
  import IconButton from './IconButton.svelte'
  import SuggestInput from './SuggestInput.svelte'
  import { SettingsService, message, type Settings } from '../lib/api'
  import { goFormat, isSet, joinCommand, languages, splitCommand, validLanguage, zones } from '../lib/config'
  import { href } from '../lib/route'
  import { app } from '../lib/state.svelte'

  let { s }: { s: Settings } = $props()
  let v = $derived(s.config)
  let desktop = $derived(!!s.platform?.external_editor)
  let runs = $derived(!!s.platform?.run_code)

  let errors: Record<string, string> = $state({})
  let saved = $state('')
  let savedTimer: ReturnType<typeof setTimeout> | undefined
  let format = $state('')
  let newLang = $state('')
  let newCmd = $state('')
  let langError = $state('')
  const allZones = zones()
  const weekdays = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']

  $effect(() => {
    format = v.date_format
  })

  const languagePrefix = 'app.run.languages.'

  /** save sets key to value (null: remove it) and shows the result. */
  async function save(key: string, value: unknown): Promise<boolean> {
    errors = { ...errors, [key]: '' }
    try {
      const next = await SettingsService.SetConfig([{ key, value }])
      if (next) app.settings = next
      app.changed()
      saved = key
      clearTimeout(savedTimer)
      savedTimer = setTimeout(() => (saved = ''), 1500)
      return true
    } catch (e) {
      errors = { ...errors, [key]: message(e) }
      return false
    }
  }

  /** text saves a text field; empty removes the key. */
  function text(key: string) {
    return (e: Event & { currentTarget: HTMLInputElement | HTMLSelectElement }) => {
      const x = e.currentTarget.value.trim()
      save(key, x === '' ? null : x)
    }
  }

  async function addLanguage(e: SubmitEvent) {
    e.preventDefault()
    const name = newLang.trim()
    const cmd = splitCommand(newCmd)
    langError = !validLanguage(name)
      ? 'A language is a-z, 0-9, _, + or -, at most 32 characters'
      : cmd.length === 0
        ? 'Type the program that runs it, e.g. node -e'
        : ''
    if (langError) return
    if (await save(languagePrefix + name, cmd)) {
      newLang = ''
      newCmd = ''
    } else {
      langError = errors[languagePrefix + name]
    }
  }

  function zoneHint(): string {
    return v.timezone ? '' : `Automatic: ${s.timezone || v.system_zone || 'the system’s'}`
  }
</script>

{#snippet reset(key: string)}
  {#if isSet(v, key)}
    <IconButton flat icon={RotateCcw} size={14} label="Remove from config.toml (use the default)" onclick={() => save(key, null)} />
  {/if}
  {#if saved === key}<span class="saved" aria-live="polite"><Check size={14} /> saved</span>{/if}
{/snippet}

{#snippet problem(key: string)}
  {#if errors[key]}<p class="error small">{errors[key]}</p>{/if}
{/snippet}

<div class="config">
  <p class="muted">
    Saved in <code>{s.config_file}</code>, which the CLI on this {app.mobile ? 'device' : 'computer'} reads too; only the
    changed lines are written, your comments stay. Changes apply at once.
  </p>
  {#if v.error}
    <p class="error">config.toml has an error, so the settings below are the ones in use: {v.error}. Fix the file to change them here.</p>
  {/if}

  <fieldset disabled={!!v.error}>
    <section>
      <h3>Dates and times</h3>
      <div class="field">
        <label for="cfg-date">Date format</label>
        <div class="row">
          <input
            id="cfg-date"
            value={v.date_format}
            oninput={(e) => (format = e.currentTarget.value)}
            onchange={text('date_format')}
            spellcheck="false"
          />
          <span class="muted">{goFormat(format || '2006-01-02', new Date())}</span>
          {@render reset('date_format')}
        </div>
        <p class="hint">
          A Go layout: <code>2006</code> year, <code>01</code> month, <code>02</code> day, <code>Jan</code>, <code>Mon</code>
          (<code>02.01.2006</code>, <code>Jan 2, 2006</code>). Dates you type may use it too.
        </p>
        {@render problem('date_format')}
      </div>
      <div class="field">
        <label for="cfg-week">Week starts on</label>
        <div class="row">
          <select id="cfg-week" value={v.week_start} onchange={text('week_start')}>
            {#each weekdays as d (d)}<option value={d}>{d[0].toUpperCase() + d.slice(1)}</option>{/each}
          </select>
          {@render reset('week_start')}
        </div>
        <p class="hint">The calendar's first column, and the first day of “this week” and “next week”.</p>
        {@render problem('week_start')}
      </div>
      <div class="field">
        <label for="cfg-zone">Time zone</label>
        <div class="row">
          <div class="zone">
            <SuggestInput
              id="cfg-zone"
              value={v.timezone ?? ''}
              options={allZones}
              placeholder="automatic"
              spellcheck={false}
              onchange={(x) => save('timezone', x.trim() === '' ? null : x.trim())}
            />
          </div>
          {@render reset('timezone')}
        </div>
        <p class="hint">
          For times you type without a zone. Empty: {app.mobile ? 'the phone’s, which follows it when it travels' : 'the system’s'}.
          {zoneHint()}
        </p>
        {@render problem('timezone')}
      </div>
      <div class="field">
        <label for="cfg-hours">Calendar hours</label>
        <div class="row">
          <input
            id="cfg-hours"
            value={v.calendar_hours ?? ''}
            placeholder="the whole day"
            onchange={text('app.calendar.hours')}
            spellcheck="false"
          />
          {@render reset('app.calendar.hours')}
        </div>
        <p class="hint">
          The part of the day the day and week views show, such as <code>06:00-22:00</code>; events outside it are counted at
          the edges, and “Whole day” shows the rest. Empty: the whole day.
        </p>
        {@render problem('app.calendar.hours')}
      </div>
    </section>

    {#if desktop}
      <section>
        <h3>Editors</h3>
        <div class="field">
          <label for="cfg-app-editor">Edit in the external editor</label>
          <div class="row">
            <input
              id="cfg-app-editor"
              value={v.app_editor}
              placeholder={v.editor || v.env_editor || 'vi'}
              onchange={text('app.editor')}
              spellcheck="false"
            />
            {@render reset('app.editor')}
          </div>
          <p class="hint">
            The app has no terminal: a terminal editor needs one around it (<code>foot -e nvim</code>, <code>kitty nvim</code>); a
            GUI editor needs its wait flag (<code>code --wait</code>). Empty: the CLI's editor below.
          </p>
          {@render problem('app.editor')}
        </div>
        <div class="field">
          <label for="cfg-editor">The CLI's editor</label>
          <div class="row">
            <input
              id="cfg-editor"
              value={v.editor}
              placeholder={v.env_editor || 'vi'}
              onchange={text('editor')}
              spellcheck="false"
            />
            {@render reset('editor')}
          </div>
          <p class="hint">For <code>life note edit</code> and the others. Empty: <code>$VISUAL</code>, then <code>$EDITOR</code>, then vi.</p>
          {@render problem('editor')}
        </div>
      </section>
    {/if}

    <section>
      <h3>Sync</h3>
      <div class="field">
        <label for="cfg-att">Attachment files</label>
        <div class="row">
          <select id="cfg-att" value={v.sync_attachments} onchange={text('sync.attachments')}>
            <option value="lazy">When first needed</option>
            <option value="all">All, after every sync</option>
          </select>
          {@render reset('sync.attachments')}
        </div>
        <p class="hint">“All” keeps every file on this device, for working offline.</p>
        {@render problem('sync.attachments')}
      </div>
      {#if desktop}
        <div class="field">
          <label class="check">
            <input type="checkbox" checked={v.sync_auto} onchange={(e) => save('sync.auto', e.currentTarget.checked)} />
            The CLI syncs after each command that changes something
            {@render reset('sync.auto')}
          </label>
          <p class="hint">The app syncs by itself either way.</p>
          {@render problem('sync.auto')}
        </div>
      {/if}
      <div class="field">
        <label for="cfg-server">Server URL for <code>life login</code></label>
        <div class="row">
          <input
            id="cfg-server"
            value={v.server_url}
            placeholder="https://life.example.org"
            onchange={text('server_url')}
            spellcheck="false"
          />
          {@render reset('server_url')}
        </div>
        <p class="hint">Only fills in the pairing form; the paired server is on the <a href={href('settings', 'sync')}>Sync</a> page.</p>
        {@render problem('server_url')}
      </div>
    </section>

    {#if runs}
      <section>
        <h3>Code blocks</h3>
        <div class="field">
          <label class="check">
            <input type="checkbox" checked={v.run_enabled} onchange={(e) => save('app.run.enabled', e.currentTarget.checked)} />
            Run code blocks marked <code>```bash run</code>
            {@render reset('app.run.enabled')}
          </label>
          <p class="hint">
            A Run button on those blocks; the code runs in your home folder with your rights, and its output shows below it. Only
            on this computer: a synced note cannot turn it on.
          </p>
          {@render problem('app.run.enabled')}
        </div>
        <div class="field">
          <label for="cfg-timeout">Stop a block after</label>
          <div class="row">
            <input
              id="cfg-timeout"
              class="short"
              value={v.run_timeout}
              placeholder={v.default_timeout}
              onchange={text('app.run.timeout')}
              spellcheck="false"
            />
            {@render reset('app.run.timeout')}
          </div>
          <p class="hint">A duration such as <code>30s</code>, <code>5m</code> or <code>1h</code>; at most 24h.</p>
          {@render problem('app.run.timeout')}
        </div>

        <h4>Languages</h4>
        <table class="langs">
          <thead>
            <tr><th>On</th><th>Language</th><th>Program; the code is its last argument</th><th></th></tr>
          </thead>
          <tbody>
            {#each languages(v) as l (l.name)}
              {@const key = languagePrefix + l.name}
              <tr class:off={l.off}>
                <td>
                  <input
                    type="checkbox"
                    checked={!l.off}
                    disabled={l.off && l.source === 'added'}
                    aria-label="Run {l.name} blocks"
                    onchange={(e) => save(key, e.currentTarget.checked ? null : [])}
                  />
                </td>
                <td><code>{l.name}</code></td>
                <td>
                  <input
                    value={l.off ? '' : joinCommand(l.command)}
                    placeholder={l.off ? 'off' : ''}
                    aria-label="Program for {l.name}"
                    spellcheck="false"
                    onchange={(e) => save(key, splitCommand(e.currentTarget.value))}
                  />
                  {@render problem(key)}
                </td>
                <td class="actions">
                  {#if l.source === 'changed'}
                    <IconButton flat icon={RotateCcw} size={14} label="Back to the built-in command" onclick={() => save(key, null)} />
                  {:else if l.source === 'added'}
                    <IconButton flat kind="danger" icon={Trash2} size={14} label="Remove {l.name}" onclick={() => save(key, null)} />
                  {:else}
                    <span class="muted small">built in</span>
                  {/if}
                  {#if saved === key}<span class="saved"><Check size={14} /></span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        <form class="row add" onsubmit={addLanguage}>
          <input bind:value={newLang} placeholder="language, e.g. node" aria-label="New language" spellcheck="false" class="short" />
          <input bind:value={newCmd} placeholder="program, e.g. node -e" aria-label="Its program" spellcheck="false" />
          <!-- a button in a form submits it -->
          <IconButton icon={Plus} size={14} label="Add the language" onclick={() => {}} />
        </form>
        {#if langError}<p class="error small">{langError}</p>{/if}
      </section>
    {/if}

    {#if Object.keys(v.defaults ?? {}).length}
      <section>
        <h3>Collection defaults</h3>
        <p class="hint">
          config.toml sets
          {#each Object.entries(v.defaults ?? {}) as [k, slug], i (k)}{i ? ', ' : ''}<code>{k} = {slug}</code>{/each}; that wins over the
          <a href={href('settings', 'collections')}>Collections</a> page, where you can remove it.
        </p>
      </section>
    {/if}
  </fieldset>

  <section>
    <h3>Files</h3>
    <dl>
      <dt>Config file</dt><dd><code>{s.config_file}</code></dd>
      <dt>Database</dt><dd><code>{s.database}</code></dd>
    </dl>
  </section>
</div>

<style>
  .config {
    display: grid;
    gap: 0.5rem;
    max-width: 48rem;
  }
  fieldset {
    border: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  section {
    border-top: 1px solid var(--border);
    padding-top: 0.75rem;
    margin-bottom: 0.75rem;
  }
  h3 {
    margin: 0 0 0.75rem;
    font-size: 1.05em;
  }
  h4 {
    margin: 1rem 0 0.4rem;
    font-size: 0.95em;
    color: var(--fg-muted);
  }
  .field {
    margin-bottom: 1rem;
  }
  .field > label:not(.check) {
    display: block;
    margin-bottom: 0.25rem;
  }
  .field .row > input {
    flex: 1;
    min-width: 12rem;
    max-width: 26rem;
  }
  .field .row > .zone {
    flex: 1;
    min-width: 12rem;
    max-width: 26rem;
  }
  .field .row > input.short {
    flex: 0 1 8rem;
    min-width: 6rem;
  }
  label.check {
    display: flex;
    flex-direction: row;
    gap: 0.4em;
    align-items: center;
    color: var(--fg);
    font-size: 1rem;
  }
  .hint {
    margin: 0.3rem 0 0;
    color: var(--fg-muted);
    font-size: 0.85em;
  }
  .small {
    font-size: 0.85em;
    margin: 0.25rem 0 0;
  }
  .saved {
    display: inline-flex;
    align-items: center;
    gap: 0.2em;
    color: var(--ok, var(--accent));
    font-size: 0.85em;
  }
  table.langs {
    border-collapse: collapse;
    width: 100%;
    max-width: 44rem;
  }
  .langs th {
    text-align: left;
    font-weight: normal;
    color: var(--fg-muted);
    font-size: 0.85em;
    padding: 0 0.5rem 0.3rem 0;
  }
  .langs td {
    padding: 0.2rem 0.5rem 0.2rem 0;
    vertical-align: middle;
  }
  .langs td input:not([type='checkbox']) {
    width: 100%;
    font-family: var(--mono, monospace);
  }
  .langs tr.off code {
    color: var(--fg-muted);
    text-decoration: line-through;
  }
  .langs .actions {
    white-space: nowrap;
    width: 1%;
  }
  form.add {
    margin-top: 0.5rem;
    max-width: 44rem;
  }
  form.add input:not(.short) {
    flex: 1;
    font-family: var(--mono, monospace);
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
    overflow-wrap: anywhere;
  }
  :global(html.mobile) dl {
    grid-template-columns: 1fr;
    gap: 0;
  }
  :global(html.mobile) .field .row > input {
    min-width: 0;
  }
</style>
