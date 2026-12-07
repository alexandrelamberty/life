<script lang="ts">
  // The phone has no menu to carry the conflicts badge (section 12, "conflict
  // banner"): a line at the top of the screen while conflicts are open or
  // the server rejected changes.
  import GitCompareArrows from '@lucide/svelte/icons/git-compare-arrows'
  import { href } from '../lib/route'
  import { app } from '../lib/state.svelte'

  let conflicts = $derived(app.status?.open_conflicts ?? 0)
  let rejected = $derived(app.status?.rejected?.length ?? 0)
  let text = $derived(
    [conflicts && `${conflicts} conflict${conflicts === 1 ? '' : 's'}`, rejected && `${rejected} rejected`].filter(Boolean).join(' · '),
  )
</script>

{#if text && app.route.name !== 'conflicts'}
  <a class="banner" href={href('conflicts')}>
    <GitCompareArrows size={16} />
    <span>{text}: tap to resolve</span>
  </a>
{/if}

<style>
  .banner {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem 0.9rem;
    background: color-mix(in srgb, var(--warn) 18%, var(--panel));
    color: var(--fg);
    border-bottom: 1px solid var(--border);
    font-size: 0.9rem;
  }
  .banner:hover {
    text-decoration: none;
  }
</style>
