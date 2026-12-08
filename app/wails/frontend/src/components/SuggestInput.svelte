<script lang="ts">
  // A text input with suggestions under it, for WebKitGTK, which shows no
  // list for <datalist>. Typing filters the options (case ignored, anywhere
  // in the text); arrows move, Enter or a click picks, Escape closes. The
  // value is committed (onchange) on a pick, on Enter and on leaving the
  // field, as an input's change event would.
  import { suggest } from '../lib/suggest'

  let {
    value = '',
    options = [],
    onchange,
    placeholder = '',
    label = '',
    required = false,
    id = undefined,
    spellcheck = true,
  }: {
    value?: string
    options?: string[]
    onchange: (v: string) => void
    placeholder?: string
    label?: string
    required?: boolean
    id?: string
    spellcheck?: boolean
  } = $props()

  const listId = $props.id()
  let text = $state('')
  let open = $state(false)
  let active = $state(-1)
  let committed = ''

  $effect(() => {
    text = value
    committed = value
  })

  let matches = $derived(open ? suggest(options, text) : [])

  function commit(v: string) {
    text = v
    open = false
    active = -1
    if (v !== committed) {
      committed = v
      onchange(v)
    }
  }

  function keydown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      open = true
      const n = matches.length
      if (n) active = e.key === 'ArrowDown' ? (active + 1) % n : active <= 0 ? n - 1 : active - 1
    } else if (e.key === 'Enter') {
      e.preventDefault()
      commit(active >= 0 && matches[active] ? matches[active] : text)
    } else if (e.key === 'Escape' && open) {
      e.stopPropagation()
      open = false
      active = -1
    }
  }
</script>

<div class="suggest">
  <input
    type="text"
    bind:value={text}
    {placeholder}
    {required}
    aria-label={label || undefined}
    {id}
    {spellcheck}
    autocomplete="off"
    role="combobox"
    aria-controls={listId}
    aria-expanded={matches.length > 0}
    aria-autocomplete="list"
    onfocus={() => (open = true)}
    oninput={() => {
      open = true
      active = -1
    }}
    onkeydown={keydown}
    onblur={() => commit(text)}
  />
  {#if matches.length}
    <ul role="listbox" id={listId}>
      {#each matches as m, i (m)}
        <!-- mousedown, not click: it comes before the input's blur -->
        <li
          role="option"
          aria-selected={i === active}
          class:active={i === active}
          onmousedown={(e) => {
            e.preventDefault()
            commit(m)
          }}
        >
          {m}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .suggest {
    position: relative;
  }
  input {
    width: 100%;
    box-sizing: border-box;
    color: var(--fg);
    font-size: 1rem;
  }
  ul {
    position: absolute;
    z-index: 20;
    left: 0;
    right: 0;
    top: calc(100% + 2px);
    margin: 0;
    padding: 0.2rem 0;
    list-style: none;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 4px 14px rgb(0 0 0 / 0.12);
    max-height: 16rem;
    overflow-y: auto;
  }
  li {
    padding: 0.25rem 0.6rem;
    cursor: pointer;
    color: var(--fg);
    font-size: 0.95rem;
  }
  li:hover,
  li.active {
    background: var(--bg-hover);
  }
</style>
