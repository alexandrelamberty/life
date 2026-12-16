<script lang="ts">
  // An on/off switch (decision 0098): Pinned, Archived, Hide empty. A
  // button with role switch; label is what a screen reader says (and the
  // text beside it when shown).
  let {
    checked = $bindable(false),
    label,
    showLabel = false,
    disabled = false,
    onchange,
  }: { checked?: boolean; label: string; showLabel?: boolean; disabled?: boolean; onchange?: (on: boolean) => void } = $props()

  function flip() {
    checked = !checked
    onchange?.(checked)
  }
</script>

<button type="button" class="toggle" role="switch" aria-checked={checked} aria-label={showLabel ? undefined : label} {disabled} onclick={flip}>
  <span class="track"><span class="knob"></span></span>
  {#if showLabel}<span class="text">{label}</span>{/if}
</button>

<style>
  .toggle {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0;
    border: none;
    background: none;
    color: inherit;
    font-weight: 400;
  }
  .toggle:hover:not(:disabled) {
    background: none;
  }
  .track {
    position: relative;
    flex: none;
    width: 2.1rem;
    height: 1.2rem;
    border-radius: 999px;
    background: var(--border-strong);
    transition: background 0.15s;
  }
  .knob {
    position: absolute;
    top: 0.15rem;
    left: 0.15rem;
    width: 0.9rem;
    height: 0.9rem;
    border-radius: 50%;
    background: #fff;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.25);
    transition: transform 0.15s;
  }
  [aria-checked='true'] .track {
    background: var(--accent);
  }
  [aria-checked='true'] .knob {
    transform: translateX(0.9rem);
  }
  @media (prefers-reduced-motion: reduce) {
    .track,
    .knob {
      transition: none;
    }
  }
</style>
