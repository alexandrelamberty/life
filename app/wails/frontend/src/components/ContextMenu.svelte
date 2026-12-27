<script lang="ts" module>
  import type Plus from '@lucide/svelte/icons/plus'
  /** An entry of a context menu; null draws a separator. icon and keys
   * (its shortcut, shown on the right) are optional (decision 0109). */
  export type MenuEntry = { label: string; action: () => void; danger?: boolean; disabled?: boolean; icon?: typeof Plus; keys?: string } | null
</script>

<script lang="ts">
  // A right-click menu at the pointer (decision 0082). Arrows move, Enter
  // or a click picks, Escape or a click elsewhere closes. It stays inside
  // the window.
  import { onMount } from 'svelte'

  let { x, y, entries, onclose }: { x: number; y: number; entries: MenuEntry[]; onclose: () => void } = $props()

  let menu: HTMLDivElement | undefined = $state()
  let left = $state(0)
  let top = $state(0)

  onMount(() => {
    if (!menu) return
    const r = menu.getBoundingClientRect()
    left = Math.max(4, Math.min(x, window.innerWidth - r.width - 4))
    top = Math.max(4, Math.min(y, window.innerHeight - r.height - 4))
    menu.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus()
  })

  function pick(e: MenuEntry) {
    if (!e || e.disabled) return
    onclose()
    e.action()
  }

  function keys(e: KeyboardEvent) {
    if (!menu) return
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const all = [...menu.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')]
    const i = all.indexOf(document.activeElement as HTMLButtonElement)
    const next = e.key === 'ArrowDown' ? (i + 1) % all.length : (i - 1 + all.length) % all.length
    all[next]?.focus()
  }

  function outside(e: PointerEvent) {
    if (menu && !menu.contains(e.target as Node)) onclose()
  }
</script>

<svelte:window onkeydowncapture={keys} onpointerdowncapture={outside} onblur={onclose} />

<div bind:this={menu} class="menu" role="menu" tabindex="-1" style:left="{left}px" style:top="{top}px" oncontextmenu={(e) => e.preventDefault()}>
  {#each entries as e, i (i)}
    {#if e}
      <button role="menuitem" class:danger={e.danger} disabled={e.disabled} aria-keyshortcuts={e.keys || undefined} onclick={() => pick(e)}>
        {#if e.icon}<span class="icon"><e.icon size={15} /></span>{/if}
        <span class="label">{e.label}</span>
        {#if e.keys}<kbd>{e.keys}</kbd>{/if}
      </button>
    {:else}
      <hr />
    {/if}
  {/each}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 30;
    min-width: 12rem;
    max-height: calc(100vh - 8px);
    overflow-y: auto;
    padding: 0.25rem 0;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    display: flex;
    flex-direction: column;
  }
  button {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    border: none;
    border-radius: 0;
    background: transparent;
    text-align: left;
    padding: 0.3rem 0.8rem;
    color: var(--fg);
  }
  .icon {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .danger .icon {
    color: inherit;
  }
  .label {
    flex: 1;
  }
  kbd {
    margin-left: 1.5rem;
    color: var(--fg-faint);
    font: inherit;
    font-size: var(--text-xs);
  }
  button:hover:not(:disabled),
  button:focus-visible {
    background: var(--bg-hover);
    outline: none;
  }
  button.danger {
    color: var(--danger);
  }
  hr {
    margin: 0.25rem 0;
    border: none;
    border-top: 1px solid var(--border);
  }
</style>
