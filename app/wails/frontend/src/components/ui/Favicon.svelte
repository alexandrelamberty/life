<script lang="ts">
  // A bookmark's site icon (decision 0114): /favicon/<host>, which the app
  // fetches once and keeps on this device; a globe when the site has none,
  // the URL is not a web address, or app.favicons is off.
  import Globe from '@lucide/svelte/icons/globe'
  import { app } from '../../lib/state.svelte'
  import { faviconHost } from '../../lib/bookmarks'

  let { url, size = 16 }: { url: string; size?: number } = $props()

  let host = $derived(app.settings?.config?.favicons === false ? '' : faviconHost(url))
  let failed = $state(false)
  $effect(() => {
    void host
    failed = false
  })
</script>

<span class="favicon" style:--s={`${size}px`} aria-hidden="true">
  {#if host && !failed}
    <img src={`/favicon/${host}`} alt="" loading="lazy" width={size} height={size} onerror={() => (failed = true)} />
  {:else}
    <Globe size={size - 2} />
  {/if}
</span>

<style>
  .favicon {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: var(--s);
    height: var(--s);
    color: var(--fg-faint);
  }
  img {
    width: var(--s);
    height: var(--s);
    object-fit: contain;
    border-radius: 3px;
  }
</style>
