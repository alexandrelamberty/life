<script lang="ts">
  // One row of a PropertyGrid: its label, then its value (text, a select,
  // a toggle). With wide, the value takes the whole row under the label.
  import type { Snippet } from 'svelte'

  let { label, children, wide = false }: { label: string; children: Snippet; wide?: boolean } = $props()
</script>

<dt class:wide>{label}</dt>
<dd class:wide>{@render children()}</dd>

<style>
  dt {
    padding: 0.3rem 0;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  dd {
    min-width: 0;
    margin: 0;
    padding: 0.3rem 0;
    overflow-wrap: anywhere;
  }
  dt.wide,
  dd.wide {
    grid-column: 1 / -1;
  }
  dd.wide {
    padding-top: 0;
  }
  :global(html.mobile) dt {
    padding-bottom: 0;
  }
  :global(html.mobile) dd {
    padding-top: 0;
  }
</style>
