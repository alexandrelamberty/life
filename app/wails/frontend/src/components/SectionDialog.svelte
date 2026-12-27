<script lang="ts">
  // One site section, edited in a dialog (decision 0128): its path (or
  // name, with a site per section), title, preview port, and for an items
  // section the types and notebooks it takes. Saving writes site.toml at
  // once; the checks are site.toml's (sectionProblems).
  import { t, typesName } from '../lib/i18n.svelte'
  import Dialog from './Dialog.svelte'
  import type { Collection, SiteSection } from '../lib/api'
  import { sectionTypes } from '../lib/route'
  import { isHome, isPage, previewPort, sectionProblems, toggle } from '../lib/website'

  let {
    sections,
    index,
    isNew,
    domains,
    notebooks,
    busy = false,
    onsave,
    onclose,
  }: {
    /** every section, the edited one at index (a new one appended) */
    sections: SiteSection[]
    index: number
    isNew: boolean
    domains: boolean
    notebooks: Collection[]
    busy?: boolean
    onsave: (list: SiteSection[]) => void
    onclose: () => void
  } = $props()

  // svelte-ignore state_referenced_locally
  let s: SiteSection = $state(structuredClone($state.snapshot(sections[index])) as SiteSection)
  let home = $derived(isHome(s, index, domains))
  let list = $derived(sections.map((x, i) => (i === index ? s : x)))
  let problems = $derived(sectionProblems(list, domains))

  /** typeLabel names a section type: whiteboards have no item type of their own. */
  const typeLabel = (ty: string) => (ty === 'whiteboard' ? typesName('board') : typesName(ty))

  function save(e: SubmitEvent) {
    e.preventDefault()
    if (!problems.length) onsave($state.snapshot(list) as SiteSection[])
  }
</script>

<Dialog labelledby="section-title" {onclose} width="34rem" tall>
  <form class="form" onsubmit={save}>
    <h2 id="section-title">{isPage(s) ? t('site.section.page_title') : t('site.section.items_title')}</h2>
    <div class="grid">
      <label>
        {domains ? t('site.name') : t('site.path')}
        <input bind:value={s.name} placeholder="notes" readonly={home} title={home ? t('site.home_title') : undefined} spellcheck="false" />
      </label>
      <label>{t('site.title')} <input bind:value={s.title} placeholder={s.name} /></label>
      {#if domains}
        <label class="port">
          {t('site.port')}
          <input type="number" min="1" max="65535" placeholder={String(previewPort(list, index))}
            value={s.port || ''} oninput={(e) => (s.port = Number(e.currentTarget.value) || 0)} />
        </label>
      {/if}
    </div>
    {#if isPage(s)}
      <p class="muted small">{t('site.section.page_hint')}</p>
    {:else}
      <fieldset>
        <legend>{t('site.types')}</legend>
        <div class="checks">
          {#each sectionTypes as ty (ty)}
            <label class="check">
              <input type="checkbox" checked={(s.types ?? []).includes(ty)} onchange={(e) => (s.types = toggle(s.types, ty, e.currentTarget.checked))} />
              {typeLabel(ty)}
            </label>
          {/each}
        </div>
        {#if !s.types?.length}<span class="muted small">{t('site.every_type')}</span>{/if}
      </fieldset>
      <fieldset>
        <legend>{t('site.notebooks')}</legend>
        <div class="checks">
          {#each notebooks as n (n.slug)}
            <label class="check">
              <input type="checkbox" checked={(s.notebooks ?? []).includes(n.slug)} onchange={(e) => (s.notebooks = toggle(s.notebooks, n.slug, e.currentTarget.checked))} />
              {n.name || n.slug}
            </label>
          {/each}
        </div>
        {#if !s.notebooks?.length}<span class="muted small">{t('site.every_notebook')}</span>{/if}
      </fieldset>
      <label class="check"><input type="checkbox" bind:checked={s.include_archived} /> {t('site.archived')}</label>
      <p class="muted small">{t('site.sections.rule')}</p>
    {/if}
    <!-- Built and published either way; the title still leads home (decision 0133). -->
    <label class="check">
      <input type="checkbox" checked={!s.no_menu} onchange={(e) => (s.no_menu = !e.currentTarget.checked)} />
      {t('site.in_menu')}
    </label>
    {#if s.no_menu}<p class="muted small">{t(home ? 'site.not_in_menu_home' : 'site.not_in_menu_hint')}</p>{/if}
    {#each problems as p (p)}<p class="error small">{p}</p>{/each}
    <div class="buttons">
      <button type="button" onclick={onclose} disabled={busy}>{t('common.cancel')}</button>
      <button class="primary" type="submit" disabled={busy || problems.length > 0}>{isNew ? t('site.section.add') : t('common.save')}</button>
    </div>
  </form>
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  h2 {
    margin: 0;
    font-size: 1.1rem;
  }
  .grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 0.5rem 0.75rem;
  }
  .grid label {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
  }
  .port input {
    max-width: 8rem;
  }
  fieldset {
    border: 1px solid var(--border);
    border-radius: var(--radius, 6px);
    padding: 0.5rem 0.75rem;
    margin: 0;
  }
  .checks {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1rem;
  }
  p {
    margin: 0;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
  }
  label.check {
    display: inline-flex;
    flex-direction: row;
    align-items: center;
    gap: 0.4em;
    color: var(--fg);
    font-size: 1rem;
  }
</style>
