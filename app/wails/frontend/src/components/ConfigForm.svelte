<script lang="ts">
  // Settings → Configuration: config.toml's keys as a form (decision 0040).
  // Each field saves when it changes; the Go side changes only that key's
  // lines in the file, checks the result and applies it at once. A field
  // the file sets has a button that removes it, so its default applies.
  import { esc, locale, t } from '../lib/i18n.svelte'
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
  let plays = $derived(!!s.platform?.player)

  let errors: Record<string, string> = $state({})
  let saved = $state('')
  let savedTimer: ReturnType<typeof setTimeout> | undefined
  let format = $state('')
  let newLang = $state('')
  let newCmd = $state('')
  let langError = $state('')
  const allZones = zones()
  const weekdays = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']
  /** dayName is a weekday's name in the app's language (5 January 2026 was a Monday). */
  function dayName(i: number): string {
    const n = new Date(2026, 0, 5 + i).toLocaleDateString(locale(), { weekday: 'long' })
    return n[0].toUpperCase() + n.slice(1)
  }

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
      ? t('config.bad_language')
      : cmd.length === 0
        ? t('config.need_program')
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
    return v.timezone ? '' : t('config.automatic', { zone: s.timezone || v.system_zone || t('config.systems') })
  }
</script>

{#snippet reset(key: string)}
  {#if isSet(v, key)}
    <IconButton flat icon={RotateCcw} size={14} label={t('config.reset')} onclick={() => save(key, null)} />
  {/if}
  {#if saved === key}<span class="saved" aria-live="polite"><Check size={14} /> {t('config.saved')}</span>{/if}
{/snippet}

{#snippet problem(key: string)}
  {#if errors[key]}<p class="error small">{errors[key]}</p>{/if}
{/snippet}

<div class="config">
  <p class="muted">
    {@html t(app.mobile ? 'config.saved_in.device' : 'config.saved_in.computer', { file: `<code>${esc(s.config_file)}</code>` })}
  </p>
  {#if v.error}
    <p class="error">{t('config.has_error', { error: v.error })}</p>
  {/if}

  <fieldset disabled={!!v.error}>
    <section>
      <h3>{t('config.dates')}</h3>
      <div class="field">
        <label for="cfg-date">{t('config.date_format')}</label>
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
          {@html t('config.date_format.hint', { y: '<code>2006</code>', m: '<code>01</code>', d: '<code>02</code>', mon: '<code>Jan</code>', wd: '<code>Mon</code>', ex1: '<code>02.01.2006</code>', ex2: '<code>Jan 2, 2006</code>' })}
        </p>
        {@render problem('date_format')}
      </div>
      <div class="field">
        <label for="cfg-week">{t('config.week_start')}</label>
        <div class="row">
          <select id="cfg-week" value={v.week_start} onchange={text('week_start')}>
            {#each weekdays as d, i (d)}<option value={d}>{dayName(i)}</option>{/each}
          </select>
          {@render reset('week_start')}
        </div>
        <p class="hint">{t('config.week_start.hint')}</p>
        {@render problem('week_start')}
      </div>
      <div class="field">
        <label for="cfg-zone">{t('config.zone')}</label>
        <div class="row">
          <div class="zone">
            <SuggestInput
              id="cfg-zone"
              value={v.timezone ?? ''}
              options={allZones}
              placeholder={t('config.automatic_ph')}
              spellcheck={false}
              onchange={(x) => save('timezone', x.trim() === '' ? null : x.trim())}
            />
          </div>
          {@render reset('timezone')}
        </div>
        <p class="hint">
          {app.mobile ? t('config.zone.hint.mobile') : t('config.zone.hint.desktop')}
          {zoneHint()}
        </p>
        {@render problem('timezone')}
      </div>
      <div class="field">
        <label for="cfg-hours">{t('config.hours')}</label>
        <div class="row">
          <input
            id="cfg-hours"
            value={v.calendar_hours ?? ''}
            placeholder={t('config.hours.ph')}
            onchange={text('app.calendar.hours')}
            spellcheck="false"
          />
          {@render reset('app.calendar.hours')}
        </div>
        <p class="hint">
          {@html t('config.hours.hint', { ex: '<code>06:00-22:00</code>' })}
        </p>
        {@render problem('app.calendar.hours')}
      </div>
    </section>

    {#if desktop}
      <section>
        <h3>{t('config.editors')}</h3>
        <div class="field">
          <label for="cfg-app-editor">{t('config.app_editor')}</label>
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
            {@html t('config.app_editor.hint', { ex1: '<code>foot -e nvim</code>', ex2: '<code>kitty nvim</code>', ex3: '<code>code --wait</code>' })}
          </p>
          {@render problem('app.editor')}
        </div>
        <div class="field">
          <label for="cfg-editor">{t('config.cli_editor')}</label>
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
          <p class="hint">{@html t('config.cli_editor.hint', { cmd: '<code>life note edit</code>', visual: '<code>$VISUAL</code>', editor: '<code>$EDITOR</code>' })}</p>
          {@render problem('editor')}
        </div>
      </section>
    {/if}

    <section>
      <h3>{t('config.sync')}</h3>
      <div class="field">
        <label for="cfg-att">{t('config.attachments')}</label>
        <div class="row">
          <select id="cfg-att" value={v.sync_attachments} onchange={text('sync.attachments')}>
            <option value="lazy">{t('config.att.lazy')}</option>
            <option value="all">{t('config.att.all')}</option>
          </select>
          {@render reset('sync.attachments')}
        </div>
        <p class="hint">{t('config.att.hint')}</p>
        {@render problem('sync.attachments')}
      </div>
      {#if desktop}
        <div class="field">
          <label class="check">
            <input type="checkbox" checked={v.sync_auto} onchange={(e) => save('sync.auto', e.currentTarget.checked)} />
            {t('config.sync_auto')}
            {@render reset('sync.auto')}
          </label>
          <p class="hint">{t('config.sync_auto.hint')}</p>
          {@render problem('sync.auto')}
        </div>
      {/if}
      <div class="field">
        <label for="cfg-server">{@html t('config.server', { cmd: '<code>life login</code>' })}</label>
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
        <p class="hint">{@html t('config.server.hint', { link: `<a href="${href('settings', 'sync')}">${t('config.sync_link')}</a>` })}</p>
        {@render problem('server_url')}
      </div>
    </section>

    {#if runs}
      <section>
        <h3>{t('config.code')}</h3>
        <div class="field">
          <label class="check">
            <input type="checkbox" checked={v.run_enabled} onchange={(e) => save('app.run.enabled', e.currentTarget.checked)} />
            {@html t('config.run', { mark: '<code>```bash run</code>' })}
            {@render reset('app.run.enabled')}
          </label>
          <p class="hint">
            {t('config.run.hint')}
          </p>
          {@render problem('app.run.enabled')}
        </div>
        <div class="field">
          <label for="cfg-timeout">{t('config.timeout')}</label>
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
          <p class="hint">{@html t('config.timeout.hint', { a: '<code>30s</code>', b: '<code>5m</code>', c: '<code>1h</code>' })}</p>
          {@render problem('app.run.timeout')}
        </div>

        <h4>{t('config.languages')}</h4>
        <table class="langs">
          <thead>
            <tr><th>{t('config.col.on')}</th><th>{t('config.col.language')}</th><th>{t('config.col.program')}</th><th></th></tr>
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
                    aria-label={t('config.run_lang', { name: l.name })}
                    onchange={(e) => save(key, e.currentTarget.checked ? null : [])}
                  />
                </td>
                <td><code>{l.name}</code></td>
                <td>
                  <input
                    value={l.off ? '' : joinCommand(l.command)}
                    placeholder={l.off ? t('config.off') : ''}
                    aria-label={t('config.program_for', { name: l.name })}
                    spellcheck="false"
                    onchange={(e) => save(key, splitCommand(e.currentTarget.value))}
                  />
                  {@render problem(key)}
                </td>
                <td class="actions">
                  {#if l.source === 'changed'}
                    <IconButton flat icon={RotateCcw} size={14} label={t('config.builtin_back')} onclick={() => save(key, null)} />
                  {:else if l.source === 'added'}
                    <IconButton flat kind="danger" icon={Trash2} size={14} label={t('config.remove_lang', { name: l.name })} onclick={() => save(key, null)} />
                  {:else}
                    <span class="muted small">{t('config.builtin')}</span>
                  {/if}
                  {#if saved === key}<span class="saved"><Check size={14} /></span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        <form class="row add" onsubmit={addLanguage}>
          <input bind:value={newLang} placeholder={t('config.new_lang.ph')} aria-label={t('config.new_lang')} spellcheck="false" class="short" />
          <input bind:value={newCmd} placeholder={t('config.new_cmd.ph')} aria-label={t('config.new_cmd')} spellcheck="false" />
          <!-- a button in a form submits it -->
          <IconButton icon={Plus} size={14} label={t('config.add_lang')} onclick={() => {}} />
        </form>
        {#if langError}<p class="error small">{langError}</p>{/if}
      </section>
    {/if}

    {#if plays && v.player}
      {@const p = v.player}
      <section>
        <h3>{t('config.player')}</h3>
        <div class="field">
          <label class="check">
            <input type="checkbox" checked={p.enabled} onchange={(e) => save('player.enabled', e.currentTarget.checked)} />
            {t('config.player.on')}
            {@render reset('player.enabled')}
          </label>
          <p class="hint">{t('config.player.on.hint')}</p>
          {@render problem('player.enabled')}
        </div>
        <div class="field">
          <label for="cfg-player">{t('config.player.command')}</label>
          <div class="row">
            <input
              id="cfg-player"
              value={joinCommand(p.command ?? [])}
              placeholder={joinCommand(p.default_command ?? [])}
              spellcheck="false"
              onchange={(e) => {
                const cmd = splitCommand(e.currentTarget.value)
                save('player.command', cmd.length ? cmd : null)
              }}
            />
            {@render reset('player.command')}
          </div>
          <p class="hint">{@html t('config.player.command.hint', { a: '<code>mpv --fs --profile=feeds</code>' })}</p>
          {@render problem('player.command')}
        </div>
        <div class="field"><p class="hint">{t('config.player.mpv_only')}</p></div>
        <div class="field">
          <label for="cfg-quality">{t('config.player.quality')}</label>
          <div class="row">
            <select
              id="cfg-quality"
              value={p.quality || 'best'}
              onchange={(e) => save('player.quality', e.currentTarget.value === 'best' ? null : e.currentTarget.value)}
            >
              {#each p.qualities ?? [] as q (q)}
                <option value={q}>
                  {q === 'best'
                    ? t('config.player.quality.best')
                    : q === 'audio'
                      ? t('config.player.quality.audio')
                      : t('config.player.quality.height', { h: q })}
                </option>
              {/each}
            </select>
            {@render reset('player.quality')}
          </div>
          <p class="hint">{t('config.player.quality.hint')}</p>
          {@render problem('player.quality')}
        </div>
        <div class="field">
          <label for="cfg-ytdl-format">{t('config.player.ytdl_format')}</label>
          <div class="row">
            <input id="cfg-ytdl-format" value={p.ytdl_format} spellcheck="false" onchange={text('player.ytdl_format')} />
            {@render reset('player.ytdl_format')}
          </div>
          <p class="hint">{@html t('config.player.ytdl_format.hint', { a: '<code>bestvideo[height&lt;=?720]+bestaudio/best</code>' })}</p>
          {@render problem('player.ytdl_format')}
        </div>
        <div class="field">
          <label for="cfg-ytdl-path">{t('config.player.ytdl_path')}</label>
          <div class="row">
            <input id="cfg-ytdl-path" value={p.ytdl_path} placeholder="~/.local/bin/yt-dlp" spellcheck="false" onchange={text('player.ytdl_path')} />
            {@render reset('player.ytdl_path')}
          </div>
          <p class="hint">{t('config.player.ytdl_path.hint')}</p>
          {@render problem('player.ytdl_path')}
        </div>
        <div class="field">
          <label for="cfg-mpv-dir">{t('config.player.config_dir')}</label>
          <div class="row">
            <input id="cfg-mpv-dir" value={p.config_dir} placeholder="~/.config/mpv-feeds" spellcheck="false" onchange={text('player.config_dir')} />
            {@render reset('player.config_dir')}
          </div>
          <p class="hint">{t('config.player.config_dir.hint')}</p>
          {@render problem('player.config_dir')}
        </div>
      </section>
    {/if}

    {#if Object.keys(v.defaults ?? {}).length}
      <section>
        <h3>{t('config.defaults')}</h3>
        <p class="hint">
          {@html t('config.defaults.hint', {
            list: Object.entries(v.defaults ?? {})
              .map(([k, slug]) => `<code>${esc(k)} = ${esc(String(slug))}</code>`)
              .join(', '),
            link: `<a href="${href('settings', 'collections')}">${t('collections.title')}</a>`,
          })}
        </p>
      </section>
    {/if}
  </fieldset>

  <section>
    <h3>{t('config.files')}</h3>
    <dl>
      <dt>{t('config.config_file')}</dt><dd><code>{s.config_file}</code></dd>
      <dt>{t('config.database')}</dt><dd><code>{s.database}</code></dd>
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
