<script lang="ts">
  // Properties as a label / value grid (decision 0098): the note's Details,
  // a file's details, an event's popover. Its rows are Property components.
  import type { Snippet } from 'svelte'

  let { children, labelWidth = '7.5rem' }: { children: Snippet; labelWidth?: string } = $props()
</script>

<dl class="props" style:--label-w={labelWidth}>
  {@render children()}
</dl>

<style>
  .props {
    display: grid;
    grid-template-columns: var(--label-w) minmax(0, 1fr);
    align-items: center;
    gap: 0.15rem 0.75rem;
    margin: 0;
  }
  /* The phone: labels over values, the panel is narrow. */
  :global(html.mobile) .props {
    grid-template-columns: minmax(0, 1fr);
    gap: 0.1rem;
  }
</style>
