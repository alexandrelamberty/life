<script lang="ts">
  // The library's view options on this device (decision 0119): where the
  // bookmarks come from (the browser roots, the folders outside them, no
  // folder) with how many each holds and a switch for each root, and
  // whether the roots show as folders or merge at the top. A change saves
  // at once; onchange tells the screen to load again.
  import { t } from '../../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Folder from '@lucide/svelte/icons/folder'
  import Folders from '@lucide/svelte/icons/folders'
  import Inbox from '@lucide/svelte/icons/inbox'
  import Menu from '@lucide/svelte/icons/menu'
  import PanelTop from '@lucide/svelte/icons/panel-top'
  import Smartphone from '@lucide/svelte/icons/smartphone'
  import Dialog from '../Dialog.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import { BookmarkService, message, type LibrarySource, type LibraryView } from '../../lib/api'
  import { setLibraryView } from '../../lib/libraryview.svelte'
  import { app } from '../../lib/state.svelte'

  let { onclose, onchange }: { onclose: () => void; onchange: () => void } = $props()

  let v = $state<LibraryView | null>(null)
  let busy = $state(false)
  let error = $state('')

  onMount(async () => {
    try {
      v = await BookmarkService.LibraryOptions()
    } catch (e) {
      error = message(e)
    }
  })

  const icons = { Toolbar: PanelTop, Menu, Other: Folder, Mobile: Smartphone, outside: Folders, none: Inbox } as const
  const key = (s: LibrarySource) => (s.kind === 'root' ? s.root : s.kind) as keyof typeof icons

  let hidden = $derived(v?.hidden ?? [])
  let shownRoots = $derived((v?.sources ?? []).filter((s) => s.kind === 'root' && !s.hidden).map((s) => s.root))

  async function save(root_folders: boolean, hide: string[]) {
    busy = true
    error = ''
    try {
      v = await BookmarkService.SetLibraryOptions({ root_folders, hidden: hide })
      setLibraryView(v)
      onchange()
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  const show = (root: string, on: boolean) =>
    save(v?.root_folders ?? false, on ? hidden.filter((r) => r !== root) : [...hidden, root])

  const counts = (s: LibrarySource) =>
    [t('bookmarks.options.count', { n: s.count }), ...(s.kind === 'none' ? [] : [t('bookmarks.options.folders', { n: s.folders })])].join(' · ')

  // i18n: bookmarks.options.source.*
  const about = (s: LibrarySource) => t(`bookmarks.options.source.${key(s).toLowerCase()}` as 'bookmarks.options.source.toolbar')
  const name = (s: LibrarySource) => (s.kind === 'root' ? s.root : t(`bookmarks.options.source.${s.kind}.name` as 'bookmarks.options.source.none.name'))
</script>

<Dialog labelledby="library-view-title" {onclose} width="38rem" tall>
  <h2 id="library-view-title">{t('bookmarks.options.title')}</h2>
  <p class="muted">{t('bookmarks.options.intro')}</p>
  {#if v}
    <h3>{t('bookmarks.options.sources')}</h3>
    <p class="muted small">{t('bookmarks.options.sources.hint')}</p>
    <ul class="sources">
      {#each v.sources ?? [] as s (key(s))}
        {@const Icon = icons[key(s)]}
        <li class:off={s.hidden}>
          <span class="icon"><Icon size={18} /></span>
          <div class="grow">
            <div class="line">
              <span class="name">{name(s)}</span>
              <span class="muted small">{counts(s)}</span>
            </div>
            <span class="muted small">{about(s)}</span>
          </div>
          {#if s.kind === 'root'}
            <span class="state small" class:muted={s.hidden} class:phone={app.mobile}>{s.hidden ? t('bookmarks.options.hidden') : t('bookmarks.options.shown')}</span>
            <Toggle checked={!s.hidden} label={t('bookmarks.options.show', { name: s.root })} disabled={busy} onchange={(on) => show(s.root, on)} />
          {:else}
            <span class="state small muted">{t('bookmarks.options.always')}</span>
          {/if}
        </li>
      {/each}
    </ul>

    <h3>{t('bookmarks.options.roots')}</h3>
    <Segmented
      label={t('bookmarks.options.roots')}
      value={v.root_folders ? 'folders' : 'merge'}
      options={[
        { id: 'merge', label: t('bookmarks.options.roots.merge') },
        { id: 'folders', label: t('bookmarks.options.roots.folders') },
      ]}
      onchange={(id) => save(id === 'folders', hidden)}
    />
    <p class="muted small">
      {#if v.root_folders}
        {t('bookmarks.options.roots.folders.hint')}
      {:else}
        {t('bookmarks.options.roots.merge.hint', { roots: shownRoots.join(', ') || '—' })}
      {/if}
    </p>
    <p class="muted small">{t('bookmarks.options.device')}</p>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row actions">
    <button class="primary" onclick={onclose}>{t('common.close')}</button>
  </div>
</Dialog>

<style>
  h3 {
    margin: 1rem 0 0.3rem;
    font-size: var(--text-sm);
  }
  p {
    margin: 0.3rem 0;
  }
  .sources {
    display: flex;
    flex-direction: column;
    margin: 0.5rem 0;
    padding: 0;
    list-style: none;
  }
  .sources li {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.55rem 0;
    border-bottom: 1px solid var(--border);
  }
  .sources li:last-child {
    border-bottom: none;
  }
  .icon {
    display: flex;
    flex: none;
    color: var(--fg-muted);
  }
  .off .icon,
  .off .name {
    opacity: 0.55;
  }
  .grow {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 0.1rem;
    min-width: 0;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: 0.5rem;
  }
  .line .small {
    white-space: nowrap;
  }
  .name {
    font-weight: 600;
  }
  .state {
    flex: none;
  }
  .state.phone {
    display: none;
  }
  .muted {
    color: var(--fg-muted);
  }
  .small {
    font-size: var(--text-sm);
  }
  .error {
    color: var(--danger);
  }
  .actions {
    justify-content: flex-end;
    margin-top: 1rem;
  }
</style>
