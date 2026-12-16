<script lang="ts">
  // The redesign's components side by side (decision 0098), to check them
  // in both themes. Dev builds only (any --mode but production), at #/ui:
  // production builds leave it out, so its sample texts are not translated.
  import Banner from '../components/ui/Banner.svelte'
  import Chip from '../components/ui/Chip.svelte'
  import CountPill from '../components/ui/CountPill.svelte'
  import EmptyState from '../components/ui/EmptyState.svelte'
  import Popover from '../components/ui/Popover.svelte'
  import Property from '../components/ui/Property.svelte'
  import PropertyGrid from '../components/ui/PropertyGrid.svelte'
  import Section from '../components/ui/Section.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import Tabs from '../components/ui/Tabs.svelte'
  import Toggle from '../components/ui/Toggle.svelte'
  import TypeIcon, { typeIcons } from '../components/ui/TypeIcon.svelte'
  import Columns3 from '@lucide/svelte/icons/columns-3'
  import Eye from '@lucide/svelte/icons/eye'
  import List from '@lucide/svelte/icons/list'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { applyTheme } from '../lib/theme'
  import { collectionColors, paletteNames, paletteVar } from '../lib/colors'
  import IconButton from '../components/IconButton.svelte'

  let tab = $state('overdue')
  let filter = $state('open')
  let mode = $state('read')
  let view = $state('board')
  let prio = $state('1')
  let pinned = $state(true)
  let archived = $state(false)
  let chips = $state(['Notebook: inbox', '#linux', 'Active'])
  let anchor: HTMLButtonElement | undefined = $state()
  let pop = $state(false)
  const notebooks = [
    { id: '01A', slug: 'inbox' },
    { id: '01B', slug: 'work' },
    { id: '01C', slug: 'homelab' },
    { id: '01D', slug: 'reading' },
    { id: '01E', slug: 'custom', color: '#c0392bff' },
  ]
  const nbColors = collectionColors(notebooks)
  let dark = $state(document.documentElement.dataset.theme === 'dark')
</script>

<div class="screen gallery">
  <div class="toolbar">
    <h1>Components <span class="count">decision 0098</span></h1>
    <span class="spacer"></span>
    <Toggle label="Dark" showLabel bind:checked={dark} onchange={(on) => applyTheme(on ? 'dark' : 'light')} />
  </div>

  <div class="cols">
    <section class="card pad">
      <h2>Surfaces and palette</h2>
      <div class="swatches">
        {#each ['sidebar', 'pane', 'page', 'panel', 'control', 'accent', 'accent-soft', 'danger', 'danger-soft', 'warn', 'warn-soft', 'tag', 'tag-bg'] as v (v)}
          <span class="sw"><i style:background="var(--{v})"></i>{v}</span>
        {/each}
      </div>
      <div class="swatches">
        {#each paletteNames as n (n)}<span class="sw"><i style:background={paletteVar(n)}></i>{n}</span>{/each}
      </div>
      <p>
        <span class="muted">Muted text</span> · <span class="count">1 284</span> · <a href="#/ui">a link</a> · <span class="tag">#homelab</span> ·
        <span class="chip">chip</span>
      </p>
      <p class="section-label">Section label</p>
      <div class="row">
        <button class="primary">Save entry</button><button>Resume</button><button class="danger">Delete</button><button disabled>Disabled</button>
        <input placeholder="Filter by title, text or #tag" />
      </div>
    </section>

    <section class="card pad">
      <h2>Tabs and segmented</h2>
      <Tabs
        label="Tasks"
        bind:value={tab}
        tabs={[
          { id: 'overdue', label: 'Overdue', count: 16, danger: true },
          { id: 'today', label: 'Today', count: 0 },
          { id: 'upcoming', label: 'Upcoming', count: 4 },
        ]}
      />
      <p></p>
      <Tabs
        label="Filter"
        variant="pill"
        bind:value={filter}
        tabs={[
          { id: 'open', label: 'Open', count: 24 },
          { id: 'due', label: 'Due today', count: 0 },
          { id: 'overdue', label: 'Overdue', count: 16, danger: true },
          { id: 'done', label: 'Done', count: 31 },
        ]}
      />
      <p></p>
      <div class="row">
        <Segmented
          label="Mode"
          bind:value={mode}
          options={[
            { id: 'read', label: 'Read', icon: Eye },
            { id: 'edit', label: 'Edit', icon: Pencil },
          ]}
        />
        <Segmented
          label="View"
          bind:value={view}
          options={[
            { id: 'board', label: 'Board', icon: Columns3, iconOnly: true },
            { id: 'list', label: 'List', icon: List, iconOnly: true },
          ]}
        />
        <Segmented label="Priority" bind:value={prio} options={['1', '2', '3', '4', '5'].map((p) => ({ id: p, label: 'P' + p }))} />
      </div>
    </section>

    <section class="card pad">
      <h2>Chips, counts, types</h2>
      <div class="row">
        {#each chips as c (c)}<Chip label={c} active onremove={() => (chips = chips.filter((x) => x !== c))} />{/each}
        <Chip label="Tag" onclick={() => (chips = [...chips, '#new' + chips.length])} />
        <Chip label="#editor" tone="tag" />
        <Chip label="16 overdue" tone="danger" icon={TriangleAlert} />
        <Chip label="No events" icon={CalendarDays} />
        <Chip label="1 unsaved edit" tone="warn" />
      </div>
      <p class="row">
        <CountPill n={16} tone="accent" />
        <CountPill n={1284} />
        <CountPill n={4} tone="soft" />
        <CountPill n={3} tone="danger" />
        <CountPill n={0} hideZero />
      </p>
      <p class="row">
        {#each Object.keys(typeIcons) as ty (ty)}<TypeIcon type={ty} boxed label />{/each}
      </p>
      <p class="row">
        {#each notebooks as nb (nb.id)}
          <span class="sw"><i class="dot" style:background={nbColors.get(nb.id)}></i>{nb.slug}</span>
        {/each}
      </p>
    </section>

    <section class="card pad">
      <h2>Sections and properties</h2>
      <Section title="Properties" collapsible>
        <PropertyGrid>
          <Property label="Type">Note</Property>
          <Property label="Notebook">inbox</Property>
          <Property label="Updated">10 Dec 2026, 22:02</Property>
          <Property label="Pinned"><Toggle label="Pinned" bind:checked={pinned} /></Property>
          <Property label="Archived"><Toggle label="Archived" bind:checked={archived} /></Property>
        </PropertyGrid>
      </Section>
      <Section title="Links" count={4} collapsible>
        {#snippet actions()}<IconButton icon={Plus} label="Add a link" size={14} flat onclick={() => {}} />{/snippet}
        <p class="muted">Vim · Lua · PHP · Lua Formatter</p>
      </Section>
    </section>

    <section class="card pad">
      <h2>Banners and empty states</h2>
      <Banner icon={Pencil}>
        <strong>1 unsaved edit</strong> · Untitled note · since Dec 12
        {#snippet actions()}<button class="link">Discard</button><button>Resume</button>{/snippet}
      </Banner>
      <p></p>
      <Banner tone="danger">Sync failed: the server did not answer.</Banner>
      <p></p>
      <EmptyState title="Nothing planned today" dashed><button class="link">+ Add event</button></EmptyState>
      <EmptyState title="Nothing from earlier years yet." hint="Entries from 15 Dec will show here." />
    </section>

    <section class="card pad">
      <h2>Popover</h2>
      <button bind:this={anchor} onclick={() => (pop = !pop)}>Open the popover</button>
      {#if pop && anchor}
        <Popover {anchor} side="right" label="Event" width="20rem" onclose={() => (pop = false)}>
          <h3>Indivision, notary</h3>
          <PropertyGrid labelWidth="5rem">
            <Property label="When">Wed 16 December · 14:00 – 16:00</Property>
            <Property label="Where">Notary office, Namur</Property>
          </PropertyGrid>
          <p class="row"><button class="primary">Edit</button><button>Duplicate</button><button class="danger">Delete</button></p>
        </Popover>
      {/if}
    </section>
  </div>
</div>

<style>
  .gallery {
    background: var(--page);
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(26rem, 1fr));
    gap: 1rem;
  }
  .pad {
    padding: 1rem 1.2rem;
  }
  .swatches {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem 0.9rem;
    margin-bottom: 0.6rem;
  }
  .sw {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: var(--text-sm);
  }
  .sw i {
    width: 1rem;
    height: 1rem;
    border: 1px solid var(--border);
    border-radius: 4px;
  }
  .sw i.dot {
    width: 0.6rem;
    height: 0.6rem;
    border: none;
    border-radius: 50%;
  }
</style>
