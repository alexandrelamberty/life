<script lang="ts">
  import { setLang, t } from './lib/i18n.svelte'
  import { onMount } from 'svelte'
  import ChooseCollection from './components/ChooseCollection.svelte'
  import ConfirmDialog from './components/ConfirmDialog.svelte'
  import Dialog from './components/Dialog.svelte'
  import ConflictBanner from './components/ConflictBanner.svelte'
  import MoreSheet from './components/MoreSheet.svelte'
  import Notice from './components/Notice.svelte'
  import SearchPalette from './components/SearchPalette.svelte'
  import DrawingPad from './components/DrawingPad.svelte'
  import CaptureDialog from './components/CaptureDialog.svelte'
  import AddBookmarkDialog from './components/bookmarks/AddBookmarkDialog.svelte'
  import Sidebar from './components/Sidebar.svelte'
  import TabBar from './components/TabBar.svelte'
  import Calendar from './screens/Calendar.svelte'
  import Capture from './screens/Capture.svelte'
  import TrayMenu from './screens/TrayMenu.svelte'
  import QuickList from './screens/QuickList.svelte'
  import QuickView from './screens/QuickView.svelte'
  import QuickFile from './screens/QuickFile.svelte'
  import QuickShareFile from './screens/QuickShareFile.svelte'
  import QuickPalette from './screens/QuickPalette.svelte'
  import Conflicts from './screens/Conflicts.svelte'
  import Contacts from './screens/Contacts.svelte'
  import Bookmarks from './screens/Bookmarks.svelte'
  import Website from './screens/Website.svelte'
  import Feeds from './screens/Feeds.svelte'
  import Files from './screens/Files.svelte'
  import Edit from './screens/Edit.svelte'
  import Entry from './screens/Entry.svelte'
  import Event from './screens/Event.svelte'
  import Items from './screens/Items.svelte'
  import Journal from './screens/Journal.svelte'
  import Settings from './screens/Settings.svelte'
  import Shopping from './screens/Shopping.svelte'
  import Tasks from './screens/Tasks.svelte'
  import Today from './screens/Today.svelte'
  import Whiteboards from './screens/Whiteboards.svelte'
  import { ItemService, SettingsService, SyncService, UI, events, message, on } from './lib/api'
  import { debounce } from './lib/debounce'
  import { app, go } from './lib/state.svelte'
  import { sketchpad } from './lib/sketchpad.svelte'
  import { capturepad } from './lib/capturepad.svelte'
  import { boardsRedirect, feedsRedirect, href, itemHref, parseRoute, type Route } from './lib/route'
  import { bookmarksRedirect } from './lib/bookmarks'
  import { filesPlace, quickShareFile as quickShareFileOf } from './lib/files'
  import { applyTheme } from './lib/theme'
  import { keyboardHeight, safeAreaVars } from './lib/platform'

  let r = $derived(app.route)

  // A new event on the desktop is a dialog over the screen it was asked from
  // (#/event/new keeps its address): that screen stays behind it.
  let eventDialog = $derived(!app.mobile && r.name === 'event' && r.params[0] === 'new')
  let behind: { route: Route; hash: string } | null = null
  let s = $derived.by(() => {
    if (eventDialog) return behind?.route ?? parseRoute('#/calendar')
    behind = { route: r, hash: location.hash }
    return r
  })
  function closeEvent() {
    if (app.chooser || app.confirm) return
    location.hash = behind?.hash || href('calendar')
  }

  // #/collections (older links, --open collections): it is a page of Settings now.
  $effect(() => {
    if (r.name === 'collections') location.replace(href('settings', 'collections'))
  })

  // #/items/board (older links, the menu before v0.9): the Whiteboards screen (decision 0108).
  $effect(() => {
    const to = boardsRedirect(r)
    if (to) location.replace(to)
  })

  // #/items/bookmark (v0.10's first builds, Android's shared links): the Bookmarks screen (decision 0119).
  $effect(() => {
    const to = bookmarksRedirect(r)
    if (to) location.replace(to)
  })

  // #/items/feed (the Edit of a feed before v0.10.0): Manage feeds, at the feed (decision 0122).
  $effect(() => {
    const to = feedsRedirect(r)
    if (to) location.replace(to)
  })

  // #/item/<id> (--open, older links): open the item in its type's list instead.
  let itemError = $state('')
  $effect(() => {
    if (r.name !== 'item') return
    const id = r.params[0] ?? ''
    itemError = ''
    ItemService.Get(id)
      .then((it) => it && location.replace(itemHref(it.type, id)))
      .catch((e) => (itemError = message(e)))
  })
  // A screen is built anew only when the screen changes. List screens follow
  // their selection (a contact, a task, a day, a section) through their props,
  // so a click in the list keeps the list, its scroll and its search.
  const followsSelection = ['items', 'boards', 'tasks', 'task', 'calendar', 'journal', 'contacts', 'bookmarks', 'feeds', 'files', 'settings']
  let screenKey = $derived(
    (s.name === 'task' ? 'tasks' : s.name) + '/' + (followsSelection.includes(s.name) ? '' : s.params.join('/')),
  )
  let capture = $derived(r.name === 'capture')
  // The XEmbed tray's menu window (decision 0046): like capture, a window of its own.
  let trayMenu = $derived(r.name === 'tray-menu')
  // The quick list and viewer (decision 0047): windows of their own too.
  let quickList = $derived(r.name === 'quick-list')
  let quickView = $derived(r.name === 'quick-view')
  // An attachment popped out of the text (decision 0063).
  let quickFile = $derived(r.name === 'quick-file')
  // A file of a share popped out of Files (decision 0076).
  let quickShareFile = $derived(r.name === 'quick-sharefile')
  // The command palette window (decision 0048).
  let quickPalette = $derived(r.name === 'quick-palette')
  let bare = $derived(capture || trayMenu || quickList || quickView || quickFile || quickShareFile || quickPalette)
  let mobile = $derived(app.mobile)

  // The phone layout: html.mobile for the shared styles, and the room the
  // system bars take (the app draws edge to edge on Android 15).
  $effect(() => {
    document.documentElement.classList.toggle('mobile', mobile)
    if (!mobile) return
    const fit = () =>
      UI.SafeArea()
        .then((i) => {
          for (const [k, v] of Object.entries(safeAreaVars(i, devicePixelRatio))) document.documentElement.style.setProperty(k, v)
        })
        .catch(() => {})
    fit()
    addEventListener('resize', fit)
    return () => removeEventListener('resize', fit)
  })

  // The keyboard covers the bottom of the page (edge to edge, the page is not
  // resized): while it is up, the layout ends above it and the tabs hide, so
  // the editor's toolbar sits on the keyboard.
  let keyboard = $state(0)
  $effect(() => {
    if (!mobile) return
    const off = on('common:keyboard', (k) => (keyboard = keyboardHeight(k, devicePixelRatio, window.screen.height - innerHeight)))
    return () => {
      off()
      keyboard = 0
    }
  })

  // A new route closes the phone's More sheet and the search.
  $effect(() => {
    void r
    app.moreOpen = false
    app.searchOpen = false
  })

  const refreshStatus = debounce(async () => {
    try {
      app.status = await SyncService.Status()
    } catch {
      // the status bar keeps the last status
    }
  }, 100)

  // The language follows the settings wherever they are loaded again (decision 0097).
  $effect(() => {
    if (app.settings?.language) setLang(app.settings.language)
  })

  onMount(() => {
    // The web view's languages first, so Go knows the system's (Android).
    SettingsService.SetSystemLanguages([...(navigator.languages ?? [navigator.language])])
      .catch(() => {})
      .then(() => SettingsService.Get())
      .then((s) => {
        app.settings = s
        applyTheme(s?.prefs.theme ?? 'system')
      })
    refreshStatus()
    const offs = [
      on(events.dataChanged, () => {
        app.changed()
        refreshStatus()
      }),
      on(events.syncStarted, () => {
        if (app.status) app.status.state = 'syncing'
      }),
      on(events.syncFinished, refreshStatus),
      on(events.syncConflict, (n: number) => {
        app.notify(t('sync.conflicts_found', { n }), true)
        refreshStatus()
      }),
      on(events.navigate, (route: string) => {
        if (!bare) go(route)
      }),
    ]
    const tick = setInterval(refreshStatus, 60_000)
    return () => {
      offs.forEach((off) => off())
      clearInterval(tick)
    }
  })

  function keys(e: KeyboardEvent) {
    if (bare) return
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      app.searchOpen = !app.searchOpen
    }
    // Ctrl+B: the list column, Ctrl+Alt+B: the details column (decision 0060).
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && e.key.toLowerCase() === 'b' && !app.mobile) {
      e.preventDefault()
      app.togglePanel(e.altKey ? 'details' : 'list')
    }
  }
</script>

<svelte:window onkeydown={keys} />

{#snippet screen()}
  {#key screenKey}
    {#if s.name === 'today'}
      <Today />
    {:else if s.name === 'items'}
      {#if !boardsRedirect(s) && !bookmarksRedirect(s)}<Items type={s.params[0] ?? ''} />{/if}
    {:else if s.name === 'boards'}
      <Whiteboards id={s.params[0] ?? ''} />
    {:else if s.name === 'item'}
      {#if itemError}<div class="screen"><p class="error">{itemError}</p></div>{/if}
    {:else if s.name === 'edit'}
      <Edit id={s.params[0]} />
    {:else if s.name === 'tasks' || s.name === 'task'}
      <Tasks selected={s.name === 'task' ? s.params[0] : ''} />
    {:else if s.name === 'calendar'}
      <Calendar view={s.params[0]} date={s.params[1]} />
    {:else if s.name === 'event'}
      <Event id={s.params[0]} />
    {:else if s.name === 'journal'}
      <Journal date={s.params[0]} />
    {:else if s.name === 'entry'}
      <Entry id={s.params[0]} />
    {:else if s.name === 'contacts'}
      <Contacts id={s.params[0]} />
    {:else if s.name === 'website'}
      <Website />
    {:else if s.name === 'bookmarks'}
      <Bookmarks params={s.params} query={s.query} />
    {:else if s.name === 'feeds'}
      <Feeds params={s.params} query={s.query} />
    {:else if s.name === 'files'}
      <Files {...filesPlace(s.params, s.query)} />
    {:else if s.name === 'shopping'}
      <Shopping />
    {:else if s.name === 'conflicts'}
      <Conflicts />
    {:else if s.name === 'collections'}
      <!-- redirected to settings/collections above -->
    {:else if s.name === 'settings'}
      <Settings section={s.params[0]} />
    {:else if import.meta.env.MODE !== 'production' && s.name === 'ui'}
      <!-- The components of decision 0098, in dev builds only (#/ui; MODE, as
           vite build --mode development leaves DEV false). -->
      {#await import('./screens/UiGallery.svelte') then m}<m.default />{/await}
    {:else}
      <div class="screen"><p class="error">{t('app.unknown_page', { name: s.name })}</p></div>
    {/if}
  {/key}
{/snippet}

{#if trayMenu}
  <TrayMenu />
{:else if capture}
  <Capture />
{:else if quickList}
  <QuickList type={r.params[0] ?? 'memo'} />
{:else if quickView}
  <QuickView id={r.params[0] ?? ''} />
{:else if quickFile}
  <QuickFile id={r.params[0] ?? ''} />
{:else if quickShareFile}
  <QuickShareFile {...quickShareFileOf(r.params)} />
{:else if quickPalette}
  <QuickPalette />
{:else if mobile}
  <div class="phone" class:keyboard={keyboard > 0} style:--keyboard="{keyboard}px">
    <ConflictBanner />
    <main>{@render screen()}</main>
    <TabBar />
  </div>
  {#if app.moreOpen}<MoreSheet />{/if}
  {#if app.searchOpen}<SearchPalette />{/if}
{:else}
  <div class="shell" class:folded={app.sidebarFolded}>
    <Sidebar />
    <main>{@render screen()}</main>
  </div>
  {#if app.searchOpen}<SearchPalette />{/if}
{/if}
{#if sketchpad.request}{#key sketchpad.request}<DrawingPad request={sketchpad.request} onclose={() => (sketchpad.request = null)} />{/key}{/if}
{#if app.addBookmark}<AddBookmarkDialog {...app.addBookmark} onclose={() => (app.addBookmark = null)} />{/if}
{#if capturepad.request}{#key capturepad.request}<CaptureDialog request={capturepad.request} onclose={() => (capturepad.request = null)} />{/key}{/if}
{#if eventDialog}
  <Dialog labelledby="event-dialog-title" onclose={closeEvent} width="40rem" tall>
    <Event id="new" dialog onclose={closeEvent} />
  </Dialog>
{/if}
{#if app.chooser}<ChooseCollection chooser={app.chooser} />{/if}
{#if app.confirm}{#key app.confirm}<ConfirmDialog request={app.confirm} />{/key}{/if}
<Notice />

<style>
  .shell {
    display: grid;
    grid-template-columns: 13.5rem 1fr;
    height: 100%;
  }
  .shell.folded {
    grid-template-columns: 3.25rem 1fr;
  }
  .shell > :global(nav) {
    grid-row: 1;
  }
  .phone {
    display: grid;
    grid-template-rows: auto 1fr auto;
    height: 100%;
    padding: var(--safe-top, 0px) var(--safe-right, 0px) 0 var(--safe-left, 0px);
  }
  /* Fixed rows: the banner is often absent and must not shift the others. */
  .phone > main {
    grid-row: 2;
  }
  .phone > :global(nav.tabs) {
    grid-row: 3;
  }
  .phone.keyboard {
    padding-bottom: var(--keyboard);
  }
  .phone.keyboard > :global(nav.tabs) {
    display: none;
  }
  main {
    min-width: 0;
    min-height: 0;
    overflow: hidden;
  }
</style>
