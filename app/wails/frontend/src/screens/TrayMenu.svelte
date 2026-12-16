<script lang="ts">
  // The tray menu on X11 panels with an XEmbed tray only (polybar, i3bar,
  // tint2; decision 0046): a small frameless window that the right click on
  // the tray icon opens under the pointer. It hides when it loses the focus
  // or on Escape (Wails), and after an entry runs. Its size is set in
  // tray_linux.go (trayMenuWidth, trayMenuHeight).
  import { t, typesName } from '../lib/i18n.svelte'
  import { UI, message } from '../lib/api'

  const entries = $derived([
    { label: t('tray.search'), action: 'palette' },
    { label: t('tray.new_memo'), action: 'capture' },
    { label: typesName('memo'), action: 'memos' },
    { label: typesName('note'), action: 'notes' },
    { label: t('tray.open'), action: 'open' },
    { label: t('sync.now'), action: 'sync' },
    null,
    { label: t('tray.quit'), action: 'quit' },
  ])

  let menu: HTMLElement
  let error = $state('')

  const buttons = () => [...menu.querySelectorAll('button')]

  async function run(action: string) {
    error = ''
    try {
      await UI.TrayMenu(action)
    } catch (e) {
      error = message(e)
    }
  }

  function keys(e: KeyboardEvent) {
    const all = buttons()
    const i = all.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'ArrowDown') all[(i + 1) % all.length].focus()
    else if (e.key === 'ArrowUp') all[(i - 1 + all.length) % all.length].focus()
    else return
    e.preventDefault()
  }
</script>

<!-- Each time the window shows it gets the focus: start on the first entry. -->
<svelte:window onfocus={() => buttons()[0]?.focus()} onkeydown={keys} />

<nav class="tray-menu" bind:this={menu} aria-label="Life">
  {#each entries as e, i (i)}
    {#if e}
      <button onclick={() => run(e.action)}>{e.label}</button>
    {:else}
      <hr />
    {/if}
  {/each}
  {#if error}<p class="error">{error}</p>{/if}
</nav>

<style>
  .tray-menu {
    position: fixed;
    inset: 0;
    display: flex;
    flex-direction: column;
    padding: 8px;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    overflow: hidden;
  }
  button {
    height: 36px;
    flex: none;
    text-align: left;
    border: none;
    background: none;
    padding: 0 0.75rem;
    border-radius: var(--radius);
  }
  button:hover,
  button:focus-visible {
    background: var(--bg-hover);
    outline: none;
  }
  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 4px 0;
  }
  .error {
    margin: 0.25rem 0.75rem 0;
    font-size: 0.85em;
  }
</style>
