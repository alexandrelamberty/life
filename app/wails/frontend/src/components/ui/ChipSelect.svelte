<script lang="ts" module>
  /** A choice of a ChipSelect: its value, label, an optional count, and a
   * depth for nested choices (categories). */
  export interface ChipOption {
    value: string
    label: string
    count?: number
    depth?: number
  }
</script>

<script lang="ts">
  // A filter as a chip (decision 0107): "Notebook ▾" opens its choices in a
  // popover; once one is picked the chip shows it, tinted, with × to take
  // it away. With many choices the popover has a field to narrow them.
  // Arrows move, Enter picks, Escape closes.
  import { t } from '../../lib/i18n.svelte'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import Chip from './Chip.svelte'
  import Popover from './Popover.svelte'

  let {
    label,
    value,
    options,
    onpick,
    removable = true,
  }: {
    /** what it filters by: Notebook, Tag… */
    label: string
    /** the value picked; "" for none */
    value: string
    options: ChipOption[]
    onpick: (value: string) => void
    /** × takes the pick away (a filter with a default may not have it) */
    removable?: boolean
  } = $props()

  let anchor: HTMLElement | undefined = $state()
  let open = $state(false)
  let narrow = $state('')
  let at = $state(0)
  let picked = $derived(options.find((o) => o.value === value))
  let searchable = $derived(options.length > 8)
  let shown = $derived(narrow ? options.filter((o) => o.label.toLowerCase().includes(narrow.trim().toLowerCase())) : options)

  function toggle() {
    open = !open
    narrow = ''
    at = Math.max(0, options.findIndex((o) => o.value === value))
  }

  function pick(v: string) {
    open = false
    onpick(v)
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') at = Math.min(at + 1, shown.length - 1)
    else if (e.key === 'ArrowUp') at = Math.max(at - 1, 0)
    else if (e.key === 'Enter' && shown[at]) pick(shown[at].value)
    else return
    e.preventDefault()
  }

  /** focus puts the cursor in the field, or on the list. */
  function focus(el: HTMLElement) {
    el.focus()
  }
</script>

<span class="chip-select" bind:this={anchor}>
  {#if value}
    <Chip active label={picked?.label ?? value} onclick={toggle} onremove={removable ? () => onpick('') : undefined} title={label} />
  {:else}
    <Chip onclick={toggle} title={label}>
      <span class="label">{label}</span><ChevronDown size={13} />
    </Chip>
  {/if}
</span>

{#if open && anchor}
  <Popover {anchor} {label} onclose={() => (open = false)}>
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div class="choices" role="listbox" aria-label={label} tabindex="-1" onkeydown={key} use:focus>
      {#if searchable}
        <input use:focus bind:value={narrow} oninput={() => (at = 0)} placeholder={t('chips.narrow', { what: label.toLowerCase() })} aria-label={t('chips.narrow', { what: label.toLowerCase() })} />
      {/if}
      <ul>
        {#each shown as o, i (o.value)}
          <li role="option" aria-selected={o.value === value}>
            <button type="button" class:at={i === at} class:on={o.value === value} style:padding-left="{0.6 + (o.depth ?? 0) * 0.9}rem" onclick={() => pick(o.value)} onmouseenter={() => (at = i)}>
              <span class="what">{o.label}</span>
              {#if o.count !== undefined}<span class="n">{o.count}</span>{/if}
            </button>
          </li>
        {:else}
          <li class="none">{t('common.none')}</li>
        {/each}
      </ul>
    </div>
  </Popover>
{/if}

<style>
  .chip-select {
    display: inline-flex;
    max-width: 100%;
  }
  .label {
    margin-right: 0.15rem;
  }
  .choices {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    min-width: 12rem;
    max-width: 22rem;
    outline: none;
  }
  input {
    width: 100%;
  }
  ul {
    max-height: 18rem;
    overflow-y: auto;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  button {
    display: flex;
    gap: 0.75rem;
    width: 100%;
    padding: 0.3rem 0.6rem;
    border: none;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--fg);
    font-weight: normal;
    text-align: left;
  }
  button.at {
    background: var(--bg-hover);
  }
  button.on {
    color: var(--accent);
    font-weight: 600;
  }
  .what {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .n {
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }
  .none {
    padding: 0.3rem 0.6rem;
    color: var(--fg-muted);
  }
</style>
