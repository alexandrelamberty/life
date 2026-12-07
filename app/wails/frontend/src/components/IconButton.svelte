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
  } = $props()
</script>

<button class="icon-btn {kind}" class:busy class:pressed {onclick} {disabled} title={label} aria-label={label} aria-pressed={pressed}>
  <Icon size={18} />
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
