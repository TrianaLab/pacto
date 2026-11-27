<script lang="ts">
  // The one themed dropdown (#600 P22b, amendment 2026-11-24g): no native <select>
  // popup and no datalist anywhere. A button names the current choice; it opens a
  // listbox drawn with the design tokens in both themes. A long list (or searchable)
  // carries a search field that matches anywhere in a label. Keyboard: Enter, Space and
  // the arrows open it; the arrows, Home and End move; Enter (and Space on a short list)
  // picks; Escape and Tab close; a click outside closes. onchange(value) fires only on a different value.
  import { tick } from 'svelte';

  export type Option = { value: string; label: string; disabled?: boolean };
  interface Props {
    value?: string;
    options?: (string | Option)[];
    /** The accessible name of the control. */
    label?: string;
    placeholder?: string;
    onchange?: (value: string) => void;
    id?: string;
    testid?: string;
    disabled?: boolean;
    /** Defaults to more than 10 options. */
    searchable?: boolean;
  }
  let {
    value = '', options = [], label, placeholder = 'Select', onchange, id = undefined,
    testid = undefined, disabled = false, searchable = undefined,
  }: Props = $props();

  // A rendered list past this many matches asks the reader to narrow it.
  const SHOWN = 100;
  const uid = `lb-${Math.random().toString(36).slice(2, 9)}`;
  const triggerId = $derived(id ?? `${uid}-trigger`);
  const norm: Option[] = $derived(options.map((o) => (typeof o === 'string' ? { value: o, label: o } : o)));
  const search = $derived(searchable ?? norm.length > 10);
  const current = $derived(norm.find((o) => o.value === value));

  let open = $state(false);
  let query = $state('');
  let active = $state(0);
  let root: HTMLElement | undefined = $state();
  let trigger: HTMLButtonElement | undefined = $state();
  let list: HTMLElement | undefined = $state();
  let field: HTMLInputElement | undefined = $state();

  const matches = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return q ? norm.filter((o) => o.label.toLowerCase().includes(q)) : norm;
  });
  const shown = $derived(matches.slice(0, SHOWN));
  const activeId = $derived(shown[active] ? `${uid}-o${active}` : undefined);

  async function show() {
    if (disabled) return;
    query = '';
    active = Math.max(0, norm.findIndex((o) => o.value === value));
    open = true;
    await tick();
    // A short list keeps focus on the combobox (aria-activedescendant names the option);
    // a searchable one moves it into its search field.
    if (search) field?.focus();
    list?.querySelector(`#${uid}-o${active}`)?.scrollIntoView?.({ block: 'nearest' });
  }
  function hide(refocus = true) {
    open = false;
    if (refocus) trigger?.focus();
  }
  function pick(o: Option | undefined) {
    if (!o || o.disabled) return;
    hide();
    if (o.value !== value) onchange?.(o.value);
  }
  async function move(to: number) {
    active = Math.min(Math.max(to, 0), shown.length - 1);
    await tick();
    list?.querySelector(`#${uid}-o${active}`)?.scrollIntoView?.({ block: 'nearest' });
  }
  function onTriggerKey(e: KeyboardEvent) {
    if (open && !search) { onPopKey(e); return; }
    if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) { e.preventDefault(); show(); }
  }
  function onPopKey(e: KeyboardEvent) {
    const keys: Record<string, () => void> = {
      ArrowDown: () => move(active + 1), ArrowUp: () => move(active - 1),
      Home: () => move(0), End: () => move(shown.length - 1),
      Enter: () => pick(shown[active]), Escape: () => hide(),
    };
    if (e.key === 'Tab') { hide(false); return; }
    if (e.key === ' ' && !search) { e.preventDefault(); pick(shown[active]); return; }
    if (!keys[e.key]) return;
    e.preventDefault();
    e.stopPropagation();
    keys[e.key]();
  }
  function outside(e: PointerEvent) {
    if (open && root && !root.contains(e.target as Node)) hide(false);
  }
</script>

<svelte:window onpointerdown={outside} />

<div class="lb" bind:this={root} data-listbox data-value={value} data-testid={testid}>
  <!-- The select-only combobox pattern: the name is the label, the value is what it shows. -->
  <button bind:this={trigger} type="button" role="combobox" id={triggerId} class="lb-trigger" {disabled} aria-haspopup="listbox" aria-expanded={open}
    aria-controls={open ? `${uid}-list` : undefined} aria-activedescendant={open && !search ? activeId : undefined}
    aria-label={label} title={current?.label ?? placeholder}
    onclick={() => (open ? hide() : show())} onkeydown={onTriggerKey}>
    <span class="lb-value" class:lb-placeholder={!current}><bdi>{current?.label ?? placeholder}</bdi></span>
    <span class="lb-caret" aria-hidden="true">▾</span>
  </button>
  {#if open}
    <div class="lb-pop" role="presentation" onkeydown={(e) => { if (search) onPopKey(e); }}>
      {#if search}
        <input bind:this={field} bind:value={query} type="search" class="lb-search" role="combobox" aria-expanded="true"
          aria-controls={`${uid}-list`} aria-autocomplete="list" aria-activedescendant={activeId} autocomplete="off"
          aria-label={`Search: ${label}`} placeholder="Type to search" oninput={() => { active = 0; }} />
      {/if}
      <ul bind:this={list} id={`${uid}-list`} role="listbox" aria-labelledby={triggerId}>
        {#each shown as o, i (i)}
          <!-- svelte-ignore a11y_click_events_have_key_events (the listbox owns the keys) -->
          <li id={`${uid}-o${i}`} role="option" aria-selected={o.value === value} aria-disabled={o.disabled || undefined}
            class:lb-active={i === active} data-value={o.value} title={o.label}
            onpointermove={() => { active = i; }} onclick={() => pick(o)}><bdi>{o.label}</bdi></li>
        {:else}
          <li class="lb-none" role="presentation">No match</li>
        {/each}
      </ul>
      {#if matches.length > shown.length}
        <p class="lb-more">{matches.length - shown.length} more: type to narrow the list</p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .lb { position: relative; display: inline-flex; min-inline-size: 0; max-inline-size: 100%; }
  .lb-trigger {
    display: inline-flex; align-items: center; gap: var(--sp-2);
    min-inline-size: 0; max-inline-size: 100%; min-block-size: var(--touch-min);
    padding: var(--sp-1) var(--sp-3);
    border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    background: var(--c-surface); color: var(--c-text);
    font: inherit; font-size: var(--text-sm); text-align: start; cursor: pointer;
    transition: var(--motion-feedback); transition-property: var(--motion-tint);
  }
  .lb-trigger:hover:not(:disabled) { border-color: var(--c-accent-border); }
  .lb-trigger:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .lb-trigger:disabled { cursor: not-allowed; color: var(--c-text-3); }
  .lb-value { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-inline-size: 0; }
  .lb-placeholder { color: var(--c-text-3); }
  .lb-caret { color: var(--c-text-3); }
  .lb-pop {
    position: absolute; inset-block-start: calc(100% + var(--sp-1)); inset-inline-start: 0; z-index: var(--z-dropdown);
    display: flex; flex-direction: column; gap: var(--sp-1);
    min-inline-size: 100%; inline-size: max-content; max-inline-size: min(28rem, calc(100vw - var(--sp-5)));
    padding: var(--sp-1);
    border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    background: var(--c-surface-raised); box-shadow: var(--shadow-md);
  }
  .lb-search {
    min-block-size: var(--touch-min); padding: var(--sp-1) var(--sp-2);
    border: 1px solid var(--c-border); border-radius: var(--radius-xs);
    background: var(--c-surface); color: var(--c-text); font: inherit; font-size: var(--text-sm);
  }
  .lb-search:focus { outline: 2px solid var(--c-accent); outline-offset: 0; }
  ul { list-style: none; margin: 0; padding: 0; max-block-size: 18rem; overflow-y: auto; }
  ul:focus { outline: none; }
  li {
    padding: var(--sp-2) var(--sp-3); border-radius: var(--radius-xs);
    color: var(--c-text); font-size: var(--text-sm); cursor: pointer; overflow-wrap: anywhere;
  }
  li.lb-active { background: var(--c-surface-hover); }
  li[aria-selected='true'] { color: var(--c-accent); font-weight: var(--weight-medium); }
  li[aria-disabled] { color: var(--c-text-3); cursor: not-allowed; }
  li.lb-none, .lb-more { color: var(--c-text-3); cursor: default; }
  .lb-more { margin: 0; padding: var(--sp-1) var(--sp-3); font-size: var(--text-xs); }
</style>
