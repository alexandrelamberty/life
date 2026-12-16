<script lang="ts">
  // A count (decision 0098): beside a menu entry, a tab or a category.
  // plain is grey text, accent and danger are filled pills (Today's 16).
  import { locale } from '../../lib/i18n.svelte'

  let { n, tone = 'plain', hideZero = false, label }: { n: number; tone?: 'plain' | 'soft' | 'accent' | 'danger'; hideZero?: boolean; label?: string } = $props()
  let text = $derived(n.toLocaleString(locale()))
</script>

{#if !(hideZero && n === 0)}
  <span class="pill {tone}" title={label} aria-label={label}>{text}</span>
{/if}

<style>
  .pill {
    display: inline-block;
    min-width: 1.5em;
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    line-height: 1.5;
    text-align: right;
  }
  .soft,
  .accent,
  .danger {
    padding: 0 0.45em;
    border-radius: 999px;
    font-size: var(--text-xs);
    font-weight: 600;
    text-align: center;
  }
  .soft {
    background: var(--control);
    color: var(--fg-muted);
  }
  .accent {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .danger {
    background: var(--danger-soft);
    color: var(--danger);
  }
</style>
