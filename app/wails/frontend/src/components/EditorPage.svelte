<script lang="ts">
  // Settings → Editor: Vim keys (app.vim, decision 0095); spell checking
  // on or off, the default language ([app.spell] in config.toml), the
  // dictionaries and your words (decision 0094).
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import { SettingsService, SpellService, message, type Dictionary, type Settings, type SpellSettings } from '../lib/api'
  import { toBase64 } from '../lib/attach'
  import { spell } from '../lib/spell/checker'
  import { languageName, pairFiles } from '../lib/spell/names'
  import { app, attempt } from '../lib/state.svelte'

  let { s }: { s: Settings } = $props()

  let st = $state<SpellSettings | null>(null)
  let dicts = $state<Dictionary[]>([])
  let folder = $state('')
  let error = $state('')
  let saved = $state('')
  let newWord = $state('')
  let adding = $state(false)
  let picker: HTMLInputElement | undefined = $state()
  let savedTimer: ReturnType<typeof setTimeout> | undefined

  const sources: Record<string, string> = { yours: 'yours', system: 'the system’s', bundled: 'in the app' }

  async function load() {
    try {
      const [a, b, c] = await Promise.all([SpellService.Settings(), SpellService.Dictionaries(), SpellService.Folder()])
      st = a
      dicts = b ?? []
      folder = c
    } catch (e) {
      error = message(e)
    }
  }

  $effect(() => {
    void app.version
    void load()
  })

  // The choices of the default language: each dictionary, and the language
  // alone (fr for fr_FR: any French dictionary).
  let languages = $derived.by(() => {
    const out = new Map<string, string>()
    for (const d of dicts) {
      const primary = d.lang.split(/[_-]/)[0]
      if (!out.has(primary)) out.set(primary, languageName(primary))
      out.set(d.lang, languageName(d.lang))
    }
    if (st && !out.has(st.language)) out.set(st.language, `${st.language} (no dictionary)`)
    return [...out].sort((a, b) => a[1].localeCompare(b[1]))
  })

  function done(key: string) {
    saved = key
    clearTimeout(savedTimer)
    savedTimer = setTimeout(() => (saved = ''), 1500)
  }

  async function save(key: string, value: unknown) {
    error = ''
    try {
      const next = await SettingsService.SetConfig([{ key, value }])
      if (next) app.settings = next
      spell().reset()
      await load()
      done(key)
    } catch (e) {
      error = message(e)
    }
  }

  async function addFiles(list: FileList | null) {
    const files = Array.from(list ?? [])
    if (picker) picker.value = ''
    if (!files.length) return
    const pair = pairFiles(files)
    if ('error' in pair) {
      error = pair.error
      return
    }
    error = ''
    adding = true
    try {
      const [aff, dic] = await Promise.all([pair.aff.arrayBuffer(), pair.dic.arrayBuffer()])
      await SpellService.AddDictionary(pair.name, toBase64(new Uint8Array(aff)), toBase64(new Uint8Array(dic)))
      spell().reset()
      await load()
      app.notify(`Added ${languageName(pair.name)}`)
    } catch (e) {
      error = message(e)
    } finally {
      adding = false
    }
  }

  async function removeDict(d: Dictionary) {
    if ((await attempt(SpellService.RemoveDictionary(d.lang))) === undefined) return
    spell().reset()
    await load()
  }

  async function addWord(e: SubmitEvent) {
    e.preventDefault()
    const w = newWord.trim()
    if (!w) return
    error = ''
    try {
      await spell().addWord(w)
      newWord = ''
      await load()
    } catch (err) {
      error = message(err)
    }
  }

  async function removeWord(w: string) {
    if ((await attempt(SpellService.RemoveWord(w))) === undefined) return
    await spell().removeWord(w)
    await load()
  }
</script>

<h2>Editor</h2>
{#if app.mobile}
  <p class="muted">On the phone and tablet, the keyboard checks your spelling.</p>
{:else if st}
  <h3 class="first">Keys</h3>
  <label class="check">
    <input type="checkbox" checked={!!s.config.vim} onchange={(e) => save('app.vim', e.currentTarget.checked)} />
    Vim keys
    <span class="muted">— normal, insert and visual modes; <code>:w</code> saves, <code>:q</code> leaves, <code>:q!</code> drops the changes</span>
    {#if saved === 'app.vim'}<span class="saved">saved</span>{/if}
  </label>
  <p class="muted">
    <kbd>Ctrl</kbd>+<kbd>N</kbd> or <kbd>Ctrl</kbd>+<kbd>P</kbd> completes the word you are typing from the text's
    words and the dictionary; <kbd>Ctrl</kbd>+<kbd>Space</kbd> too.
  </p>

  <h3>Spelling</h3>
  <p class="muted">
    The editor underlines words its dictionary does not know; right-click one for suggestions or to add it to your
    words. Code, links, tags and the frontmatter are not checked. An item with <code>lang: fr</code> in its
    frontmatter is checked in French.
  </p>
  <label class="check">
    <input type="checkbox" checked={st.enabled} onchange={(e) => save('app.spell.enabled', e.currentTarget.checked)} />
    Check spelling in the editor
    {#if saved === 'app.spell.enabled'}<span class="saved">saved</span>{/if}
  </label>
  <div>
    <label class="row">
      Language of items without a <code>lang</code> field
      <select value={st.language} disabled={!st.enabled} onchange={(e) => save('app.spell.language', e.currentTarget.value)}>
        {#each languages as [code, name] (code)}<option value={code}>{name}</option>{/each}
      </select>
      {#if saved === 'app.spell.language'}<span class="saved">saved</span>{/if}
    </label>
  </div>

  <h3>Dictionaries</h3>
  <ul class="list">
    {#each dicts as d (d.lang)}
      <li>
        <span>{languageName(d.lang)}</span>
        <code class="muted">{d.lang}</code>
        <span class="muted">{sources[d.source] ?? d.source}</span>
        {#if d.source === 'yours'}
          <button class="icon" title="Remove {d.lang}" aria-label="Remove {d.lang}" onclick={() => removeDict(d)}><Trash2 size={15} /></button>
        {/if}
      </li>
    {/each}
  </ul>
  <p class="muted">
    LibreOffice and Hunspell dictionaries work: pick a dictionary's two files, its <code>.aff</code> and its
    <code>.dic</code> (in a LibreOffice extension, an <code>.oxt</code> file, they are inside: it is a zip). They are
    kept in <code>{folder}</code>; files you put there yourself count too.
  </p>
  <input bind:this={picker} type="file" accept=".aff,.dic" multiple hidden onchange={(e) => addFiles(e.currentTarget.files)} />
  <button disabled={adding} onclick={() => picker?.click()}>{adding ? 'Adding…' : 'Add a dictionary…'}</button>

  <h3>Your words</h3>
  <p class="muted">Right in every language. Kept in <code>words.txt</code> beside <code>{s.config_file}</code>.</p>
  <form class="add" onsubmit={addWord}>
    <input bind:value={newWord} placeholder="A word" aria-label="A word to add" spellcheck="false" autocomplete="off" />
    <button type="submit" disabled={!newWord.trim()}>Add</button>
  </form>
  {#if !st.words?.length}
    <p class="muted">None yet.</p>
  {:else}
    <ul class="words">
      {#each st.words ?? [] as w (w)}
        <li>{w} <button class="icon" title="Remove {w}" aria-label="Remove {w}" onclick={() => removeWord(w)}><Trash2 size={13} /></button></li>
      {/each}
    </ul>
  {/if}
{/if}
{#if error}<p class="error">{error}</p>{/if}

<style>
  h3 {
    margin-top: 1.6rem;
  }
  h3.first {
    margin-top: 0.5rem;
  }
  label.row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4em;
    align-items: center;
    color: var(--fg);
  }
  label.row select {
    width: auto;
    min-width: 14rem;
  }
  label.check {
    display: flex;
    gap: 0.3em;
    align-items: center;
    color: var(--fg);
    margin-bottom: 0.6rem;
  }
  .list {
    list-style: none;
    padding: 0;
    margin: 0 0 0.75rem;
    display: grid;
    gap: 0.3rem;
  }
  .list li {
    display: flex;
    gap: 0.75rem;
    align-items: center;
  }
  .add {
    display: flex;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  .words {
    list-style: none;
    padding: 0;
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .words li {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.1rem 0.2rem 0.1rem 0.55rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  button.icon {
    background: none;
    border: none;
    padding: 0.15rem;
    color: var(--muted);
    cursor: pointer;
  }
  button.icon:hover {
    color: var(--danger, #d33);
  }
</style>
