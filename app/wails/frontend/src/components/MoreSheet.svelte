<script lang="ts">
  // The phone's More tab: the screens without a tab of their own, the item
  // types with a "new" button each, conflicts, settings, and the sync state
  // with "sync now" (the desktop has these in its menu).
  import { locale, t, typeName, typesName } from '../lib/i18n.svelte'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import Cloud from '@lucide/svelte/icons/cloud'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Contact from '@lucide/svelte/icons/contact'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import FileText from '@lucide/svelte/icons/file-text'
  import FolderKanban from '@lucide/svelte/icons/folder-kanban'
  import GitCompareArrows from '@lucide/svelte/icons/git-compare-arrows'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Settings from '@lucide/svelte/icons/settings'
  import StickyNote from '@lucide/svelte/icons/sticky-note'
  import Bookmark from '@lucide/svelte/icons/bookmark'
  import Rss from '@lucide/svelte/icons/rss'
  import Globe from '@lucide/svelte/icons/globe'
  import Sheet from './Sheet.svelte'
  import { ItemService, SyncService, message } from '../lib/api'
  import { href, webTypes as webTypeList, type ItemType } from '../lib/route'
  import { typeIcons } from './ui/TypeIcon.svelte'
  import Presentation from '@lucide/svelte/icons/presentation'
  import { newBoard } from '../lib/boards'
  import { app, openDraft } from '../lib/state.svelte'
  import { syncLabel } from '../lib/sync'

  const types: { type: ItemType | 'board'; icon: typeof Cloud }[] = [
    { type: 'memo', icon: StickyNote },
    { type: 'note', icon: FileText },
    { type: 'project', icon: FolderKanban },
    { type: 'idea', icon: Lightbulb },
    { type: 'board', icon: Presentation },
  ]
  // The website types (decision 0128), under Website.
  const webTypes: { type: ItemType; icon: typeof Cloud }[] = webTypeList.map((type) => ({ type, icon: typeIcons[type] }))

  let s = $derived(app.status)
  let last = $derived(s?.last_sync ? new Date(s.last_sync).toLocaleString(locale()) : '')
  let conflicts = $derived(s?.open_conflicts ?? 0)

  function close() {
    app.moreOpen = false
  }

  async function syncNow() {
    try {
      await SyncService.SyncNow(false)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<Sheet title={t('nav.more')} onclose={close}>
  <div class="grid">
    <a href={href('journal')}><BookOpen size={20} />{t('nav.journal')}</a>
    <a href={href('contacts')}><Contact size={20} />{t('nav.contacts')}</a>
    <a href={href('bookmarks')}><Bookmark size={20} />{typesName('bookmark')}</a>
    <a href={href('feeds')}><Rss size={20} />{typesName('feed')}</a>
    <a href={href('files')}><FolderOpen size={20} />{t('nav.files')}</a>
    <a href={href('conflicts')}>
      <GitCompareArrows size={20} />{t('nav.conflicts')}
      {#if conflicts}<span class="badge">{conflicts}</span>{/if}
    </a>
    <a href={href('settings')}><Settings size={20} />{t('nav.settings')}</a>
  </div>

  <h3>{t('nav.items')}</h3>
  <ul class="types">
    {#each types as ty (ty.type)}
      <li>
        <a href={ty.type === 'board' ? href('boards') : href('items', ty.type)}><ty.icon size={18} />{typesName(ty.type)}</a>
        <button aria-label={t('nav.new', { type: typeName(ty.type) })} onclick={() => (close(), ty.type === 'board' ? newBoard() : openDraft(ItemService.New(ty.type, '')))}><Plus size={18} /></button>
      </li>
    {/each}
  </ul>

  <h3><a href={href('website')} class="head-link"><Globe size={16} />{t('nav.website')}</a></h3>
  <ul class="types">
    {#each webTypes as ty (ty.type)}
      <li>
        <a href={href('items', ty.type)}><ty.icon size={18} />{typesName(ty.type)}</a>
        <button aria-label={t('nav.new', { type: typeName(ty.type) })} onclick={() => (close(), openDraft(ItemService.New(ty.type, '')))}><Plus size={18} /></button>
      </li>
    {/each}
  </ul>

  {#if s}
    <h3>{t('settings.page.sync')}</h3>
    {#if s.state === 'not-paired'}
      <a class="sync" href={href('settings', 'sync')}><CloudOff size={18} />{t('nav.not_paired')}</a>
    {:else if s.state === 'local'}
      <a class="sync" href={href('settings', 'backup')}><HardDrive size={18} />{t('nav.device_only')}</a>
    {:else}
      <div class="sync" class:error={s.state === 'error'}>
        <span class="icon" class:spin={s.state === 'syncing'}>
          {#if s.state === 'syncing'}<RefreshCw size={18} />{:else}<Cloud size={18} />{/if}
        </span>
        <span class="text">
          {syncLabel(s.state)}{#if s.pending}<span class="muted"> · {t('sync.waiting', { n: s.pending })}</span>{/if}
          {#if last}<br /><span class="muted small">{t('sync.last', { when: last })}</span>{/if}
          {#if s.last_error}<br /><span class="error small">{s.last_error}</span>{/if}
        </span>
        <button onclick={syncNow} disabled={s.state === 'syncing'}>{t('sync.now')}</button>
      </div>
      {#if s.rejected?.length}<a href={href('conflicts')}>{s.rejected.length} rejected</a>{/if}
    {/if}
  {/if}
</Sheet>

<style>
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.5rem;
  }
  .grid a {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.3rem;
    padding: 0.8rem 0.5rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--fg);
  }
  .grid a :global(svg),
  .types a :global(svg) {
    color: var(--accent);
  }
  a:hover {
    text-decoration: none;
  }
  .badge {
    position: absolute;
    top: 0.4rem;
    right: 0.5rem;
    padding: 0 0.45em;
    border-radius: 999px;
    background: var(--danger);
    color: #fff;
    font-size: 0.75rem;
  }
  h3 {
    margin: 1.1rem 0 0.4rem;
    color: var(--fg-muted);
    font-size: 0.85rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .head-link {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    color: inherit;
    text-decoration: none;
  }
  .types {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .types li {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--border);
  }
  .types a {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.7rem 0.25rem;
    color: var(--fg);
  }
  .types button {
    background: none;
    border: none;
    color: var(--fg-muted);
  }
  .sync {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    color: var(--fg);
  }
  .sync .text {
    flex: 1;
  }
  .sync.error .icon {
    color: var(--danger);
  }
  .small {
    font-size: 0.85em;
  }
  .spin {
    display: flex;
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
