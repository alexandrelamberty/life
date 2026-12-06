<script lang="ts">
  // Backlinks and outgoing links of an object (section 13: a backlinks
  // panel on every item).
  import { ItemService, type LinkedObject } from '../lib/api'
  import { routeFor } from '../lib/route'
  import { app } from '../lib/state.svelte'

  let { refId, item = false }: { refId: string; item?: boolean } = $props()

  let back: LinkedObject[] = $state([])
  let out: LinkedObject[] = $state([])

  $effect(() => {
    void app.version
    const r = refId
    ItemService.Backlinks(r).then((v) => r === refId && (back = v ?? []))
    if (item) ItemService.Outgoing(r).then((v) => r === refId && (out = v ?? []))
  })
</script>

{#snippet links(title: string, list: LinkedObject[])}
  <section>
    <h3>{title}</h3>
    {#if list.length === 0}
      <p class="muted">None</p>
    {:else}
      <ul>
        {#each list as l (l.ref + l.via)}
          {@const to = routeFor(l.kind, l.id)}
          <li>
            {#if to}<a href={to}>{l.title || l.ref}</a>{:else}<span class="error" title="not found">{l.ref}</span>{/if}
            <span class="muted">· {l.kind || 'missing'}{l.via && l.via !== 'wikilink' ? ` · ${l.via}` : ''}</span>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
{/snippet}

{@render links('Linked from', back)}
{#if item}{@render links('Links to', out)}{/if}

<style>
  ul {
    margin: 0;
    padding-left: 1rem;
  }
  p {
    margin: 0;
  }
  section + section {
    margin-top: 1rem;
  }
  h3 {
    font-size: 0.8rem;
    text-transform: uppercase;
    color: var(--fg-muted);
  }
</style>
