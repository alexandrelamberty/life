<script lang="ts">
  // A task's round check (decision 0100): a ring in its priority's colour,
  // filled with a tick when done. A button: Space or a click toggles, and
  // nothing around it (a card's or an event's link) takes the click.
  import Check from '@lucide/svelte/icons/check'

  let {
    done,
    tone = '',
    label,
    size = 18,
    onclick,
  }: { done: boolean; tone?: string; label: string; size?: number; onclick: () => void } = $props()
</script>

<button
  type="button"
  class="check {tone}"
  class:done
  role="checkbox"
  aria-checked={done}
  aria-label={label}
  style:--size={`${size}px`}
  onclick={(e) => (e.preventDefault(), e.stopPropagation(), onclick())}
>
  {#if done}<Check size={Math.round(size * 0.65)} strokeWidth={3} />{/if}
</button>

<style>
  .check {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: var(--size);
    height: var(--size);
    /* Round on the phone too, where buttons get a min-height (app.css). */
    min-height: 0;
    position: relative;
    margin-top: 0.05rem;
    padding: 0;
    border: 1.5px solid var(--border-strong);
    border-radius: 50%;
    background: transparent;
    color: var(--accent-fg, #fff);
    cursor: pointer;
  }
  /* The phone: a finger-sized tap area around the small circle. */
  :global(html.mobile) .check::before {
    content: '';
    position: absolute;
    inset: -0.6rem;
  }
  .check:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--fg-muted);
  }
  .check.p1 {
    border-color: var(--danger);
  }
  .check.p2 {
    border-color: var(--warn);
  }
  .check.p3 {
    border-color: var(--accent);
  }
  .check.done,
  .check.done:hover {
    border-color: var(--accent);
    background: var(--accent);
  }
</style>
