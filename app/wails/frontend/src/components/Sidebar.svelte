<script lang="ts">
  // The menu: screens at the top, item types, then sync, conflicts and
  // settings at the bottom. Folded, it shows only the icons.
  import { locale, t, typeName, typesName } from '../lib/i18n.svelte'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import Cloud from '@lucide/svelte/icons/cloud'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Contact from '@lucide/svelte/icons/contact'
  import FileText from '@lucide/svelte/icons/file-text'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import FolderKanban from '@lucide/svelte/icons/folder-kanban'
  import GitCompareArrows from '@lucide/svelte/icons/git-compare-arrows'
  import Layers from '@lucide/svelte/icons/layers'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import Newspaper from '@lucide/svelte/icons/newspaper'
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close'
  import PanelLeftOpen from '@lucide/svelte/icons/panel-left-open'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Settings from '@lucide/svelte/icons/settings'
  import SquareCheck from '@lucide/svelte/icons/square-check'
  import StickyNote from '@lucide/svelte/icons/sticky-note'
  import Sun from '@lucide/svelte/icons/sun'
  import { ItemService, SyncService, message } from '../lib/api'
  import { href, type ItemType } from '../lib/route'
  import Presentation from '@lucide/svelte/icons/presentation'
  import { newBoard } from '../lib/boards'
  import { app, openDraft } from '../lib/state.svelte'
  import { syncLabel } from '../lib/sync'

  const screens = [
    { name: 'today', label: () => t('nav.today'), icon: Sun, also: [] as string[] },
    { name: 'tasks', label: () => t('nav.tasks'), icon: SquareCheck, also: ['task'] },
    { name: 'calendar', label: () => t('nav.calendar'), icon: CalendarDays, also: ['event'] },
    { name: 'journal', label: () => t('nav.journal'), icon: BookOpen, also: ['entry'] },
    { name: 'contacts', label: () => t('nav.contacts'), icon: Contact, also: [] },
    { name: 'files', label: () => t('nav.files'), icon: FolderOpen, also: [] },
  ]
  const types: { type: ItemType | 'board'; icon: typeof Sun }[] = [
    { type: 'memo', icon: StickyNote },
    { type: 'note', icon: FileText },
    { type: 'project', icon: FolderKanban },
    { type: 'idea', icon: Lightbulb },
    { type: 'article', icon: Newspaper },
    { type: 'board', icon: Presentation },
  ]

  let folded = $derived(app.sidebarFolded)
  let r = $derived(app.route)
  let s = $derived(app.status)
  let last = $derived(s?.last_sync ? new Date(s.last_sync).toLocaleString(locale()) : '')
  let conflicts = $derived(s?.open_conflicts ?? 0)

  function active(name: string, also: string[] = []): boolean {
    return r.name === name || also.includes(r.name)
  }

  async function syncNow() {
    try {
      await SyncService.SyncNow(false)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<nav class:folded aria-label={t('nav.menu')}>
  <div class="top">
    {#if !folded}<span class="app-name">Life</span>{/if}
    <button class="icon-btn" onclick={() => app.foldSidebar(!folded)} title={folded ? t('nav.show_menu') : t('nav.fold_menu')}>
      {#if folded}<PanelLeftOpen size={14} />{:else}<PanelLeftClose size={14} />{/if}
    </button>
  </div>

  {#each screens as sc (sc.name)}
    <a class="item" href={href(sc.name)} class:active={active(sc.name, sc.also)} title={folded ? sc.label() : undefined}>
      <sc.icon size={16} />
      {#if !folded}<span class="label">{sc.label()}</span>{/if}
    </a>
  {/each}

  {#if folded}<hr />{:else}<h3>{t('nav.items')}</h3>{/if}
  <a class="item" href={href('items')} class:active={r.name === 'items' && !r.params[0]} title={folded ? t('nav.all_items') : undefined}>
    <Layers size={16} />
    {#if !folded}<span class="label">{t('nav.all')}</span>{/if}
  </a>
  {#each types as ty (ty.type)}
    <div class="with-add">
      <a class="item" href={href('items', ty.type)} class:active={r.name === 'items' && r.params[0] === ty.type} title={folded ? typesName(ty.type) : undefined}>
        <ty.icon size={16} />
        {#if !folded}<span class="label">{typesName(ty.type)}</span>{/if}
      </a>
      {#if !folded}
        <button class="add" title={t('nav.new', { type: typeName(ty.type) })} onclick={() => (ty.type === 'board' ? newBoard() : openDraft(ItemService.New(ty.type, '')))}><Plus size={14} /></button>
      {/if}
    </div>
  {/each}

  <span class="spacer"></span>

  <div class="bottom">
    {#if s}
      <div class="sync" class:error={s.state === 'error'}>
        {#if s.state === 'not-paired'}
          <a class="item" href={href('settings', 'sync')} title={folded ? t('nav.not_paired') : undefined}>
            <CloudOff size={16} />
            {#if !folded}<span class="label">{t('nav.not_paired')}</span>{/if}
          </a>
        {:else if s.state === 'local'}
          <a class="item" href={href('settings', 'backup')} title={folded ? t('nav.device_only.title') : undefined}>
            <HardDrive size={16} />
            {#if !folded}<span class="label">{t('nav.device_only')}</span>{/if}
          </a>
        {:else}
          <button
            class="item"
            onclick={syncNow}
            disabled={s.state === 'syncing'}
            title={[syncLabel(s.state), last && t('sync.last', { when: last }), s.last_error, t('sync.now')].filter(Boolean).join(' · ')}
          >
            <span class="sync-icon" class:spin={s.state === 'syncing'}>
              {#if s.state === 'syncing'}<RefreshCw size={16} />{:else}<Cloud size={16} />{/if}
            </span>
            {#if !folded}
              <span class="label">
                {syncLabel(s.state)}
                {#if s.pending}<span class="muted"> · {t('sync.waiting', { n: s.pending })}</span>{/if}
                {#if last}<span class="muted small">{last}</span>{/if}
              </span>
            {/if}
            {#if s.pending && folded}<span class="dot"></span>{/if}
          </button>
          {#if s.rejected?.length && !folded}
            <a class="rejected" href={href('conflicts')}>{t('sync.rejected', { n: s.rejected.length })}</a>
          {/if}
        {/if}
      </div>
    {/if}

    <a class="item" href={href('conflicts')} class:active={active('conflicts')} title={folded ? t('nav.conflicts') : undefined}>
      <GitCompareArrows size={16} />
      {#if !folded}<span class="label">{t('nav.conflicts')}</span>{/if}
      {#if conflicts}<span class="badge">{conflicts}</span>{/if}
    </a>
    <a class="item" href={href('settings')} class:active={active('settings', ['collections'])} title={folded ? t('nav.settings') : undefined}>
      <Settings size={16} />
      {#if !folded}<span class="label">{t('nav.settings')}</span>{/if}
    </a>
  </div>
</nav>

<style>
  nav {
    display: flex;
    flex-direction: column;
    gap: 1px;
    padding: 0.75rem 0.5rem;
    background: var(--bg-alt);
    border-right: 1px solid var(--border);
    height: 100%;
    overflow-y: auto;
    overflow-x: hidden;
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 0.1rem 0 0.6rem;
    margin-bottom: 0.5rem;
    min-height: 1.6rem;
  }
  nav.folded .top {
    padding: 0;
  }
  .app-name {
    font-weight: 700;
    font-size: 1.05em;
    letter-spacing: 0.02em;
  }
  nav.folded .top {
    justify-content: center;
  }
  h3 {
    margin: 1rem 0.5rem 0.25rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--fg-muted);
  }
  hr {
    width: 100%;
    border: none;
    border-top: 1px solid var(--border);
    margin: 0.5rem 0;
  }
  .item {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.35rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
    background: none;
    border: none;
    font: inherit;
    text-align: left;
    width: 100%;
    min-width: 0;
  }
  .item > :global(svg) {
    flex: none;
    color: var(--fg-muted);
  }
  .item:hover:not(:disabled) {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .item.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
  .item.active > :global(svg) {
    color: var(--accent);
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  nav.folded .item {
    justify-content: center;
    padding: 0.45rem 0;
  }
  .icon-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    background: none;
    color: var(--fg-muted);
    padding: 0.2rem;
    border-radius: var(--radius);
  }
  .icon-btn:hover {
    background: var(--bg-hover);
  }
  .with-add {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
  }
  /* A square as tall as the row, with the menu's hover colour. */
  .add {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: center;
    height: 100%;
    aspect-ratio: 1;
    margin-left: 1px;
    visibility: hidden;
    border: none;
    border-radius: var(--radius);
    background: none;
    padding: 0;
    color: var(--fg-muted);
  }
  .add:hover {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .with-add:hover .add,
  .add:focus-visible {
    visibility: visible;
  }
  /* Sync, conflicts and settings: one group under a line, at the menu's size. */
  .bottom {
    display: flex;
    flex-direction: column;
    gap: 1px;
    border-top: 1px solid var(--border);
    padding-top: 0.5rem;
    margin-top: 0.5rem;
  }
  .sync .label {
    white-space: normal;
  }
  .sync.error .label,
  .sync.error .sync-icon {
    color: var(--danger);
  }
  .sync-icon {
    display: flex;
    color: var(--fg-muted);
  }
  .spin {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .small {
    display: block;
    font-size: 0.85em;
  }
  .rejected {
    display: block;
    padding: 0 0.6rem 0.3rem 2.2rem;
    color: var(--danger);
    font-size: 0.9em;
  }
  .badge {
    background: var(--danger);
    color: #fff;
    border-radius: 999px;
    padding: 0 0.45em;
    font-size: 0.75em;
  }
  nav.folded .badge {
    position: absolute;
    top: 0;
    right: 0.1rem;
  }
  .dot {
    position: absolute;
    top: 0.3rem;
    right: 0.5rem;
    width: 0.45rem;
    height: 0.45rem;
    border-radius: 50%;
    background: var(--warn);
  }
</style>
