<script lang="ts">
  // A button that shows an icon; its label is the tooltip and what a screen
  // reader says. kind: primary (the main action), danger, or plain.
  import type Plus from '@lucide/svelte/icons/plus'

  let {
    icon: Icon,
    label,
    onclick,
    kind = '',
    disabled = false,
    busy = false,
    pressed,
    size = 18,
    flat = false,
  }: {
    icon: typeof Plus
    label: string
    onclick: () => void
    kind?: '' | 'primary' | 'danger'
    disabled?: boolean
    /** an action in progress: the icon turns */
    busy?: boolean
    /** a toggle's state; leave it out for a plain button */
    pressed?: boolean
    size?: number
    /** no border or background until hovered: actions in a row of a list */
    flat?: boolean
  } = $props()
</script>

<button class="icon-btn {kind}" class:busy class:pressed class:flat {onclick} {disabled} title={label} aria-label={label} aria-pressed={pressed}>
  <Icon {size} />
</button>

<style>
  .icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 0.35em;
    line-height: 0;
  }
  .pressed {
    background: var(--bg-hover);
  }
  .flat {
    border-color: transparent;
    background: none;
    padding: 0.2em;
    color: var(--fg-muted);
  }
  .flat.danger {
    color: var(--danger);
  }
  .flat:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .flat.danger:hover:not(:disabled) {
    color: var(--danger);
  }
  .icon-btn:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .busy :global(svg) {
    animation: turn 1.2s linear infinite;
  }
  @keyframes turn {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .busy :global(svg) {
      animation: none;
    }
  }
</style>
