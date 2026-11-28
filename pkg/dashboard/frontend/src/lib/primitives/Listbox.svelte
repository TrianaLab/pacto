<script lang="ts">
  // The one themed dropdown (#600 P22b, amendment 2026-11-24g): no native <select>
  // popup and no datalist anywhere. A button names the current choice; it opens a
  // listbox drawn with the design tokens in both themes. A long list (or searchable)
  // carries a search field that matches anywhere in a label. Keyboard: Enter, Space and
  // the arrows open it; the arrows, Home and End move; Enter (and Space on a short list)
  // picks; Escape and Tab close; a click outside closes. onchange(value) fires only on a different value.
  // Multi mode (amendment 26i, `multiple`): checkboxes, an Everything row that clears, a
  // "Select all n matching" row while searching, "Only this" on a row (or Shift+Enter),
  // removable chips beside the control and a label that sums the choice up. Enter and
  // Space toggle and the list stays open; in a search field Space toggles until the
  // reader has typed, then it types. onchangeValues(values) fires on every change.
  import { tick } from 'svelte';
  import { plainIds } from '../format.ts';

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
    /** Multi mode: several values, `values` and `onchangeValues` in place of value and onchange. */
    multiple?: boolean;
    values?: string[];
    onchangeValues?: (values: string[]) => void;
    /** Multi mode: the row that clears the choice, and the label of an empty choice. */
    everything?: string;
  }
  let {
    value = '', options = [], label, placeholder = 'Select', onchange, id = undefined,
    testid = undefined, disabled = false, searchable = undefined,
    multiple = false, values = [], onchangeValues, everything = 'Everything',
  }: Props = $props();

  // A rendered list past this many matches asks the reader to narrow it.
  const SHOWN = 100;
  const uid = `lb-${Math.random().toString(36).slice(2, 9)}`;
  const triggerId = $derived(id ?? `${uid}-trigger`);
  const norm: Option[] = $derived(options.map((o) => (typeof o === 'string' ? { value: o, label: o } : o)));
  const search = $derived(searchable ?? norm.length > 10);
  const current = $derived(norm.find((o) => o.value === value));
  const chosen = $derived(new Set(values));
  // A value the options do not list still shows, under its own name.
  const picked: Option[] = $derived(values.map((v) => norm.find((o) => o.value === v) ?? { value: v, label: v }));
  // ponytail: three chips, then a count; the open list shows the rest.
  const CHIPS = 3;
  const summary = $derived(multiple
    ? (picked.length === 0 ? everything : picked.length === 1 ? picked[0].label : `${picked[0].label} and ${picked.length - 1} more`)
    : (current?.label ?? placeholder));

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
  // A row is an option, or in multi mode the Everything row or the select-all-matching row.
  type Row = Option & { kind: 'option' | 'everything' | 'matching' };
  const rows: Row[] = $derived([
    ...(multiple ? [{ kind: 'everything' as const, value: '', label: everything }] : []),
    ...(multiple && query.trim() && matches.length > 1 ? [{ kind: 'matching' as const, value: '', label: `Select all ${matches.length} matching` }] : []),
    ...matches.slice(0, SHOWN).map((o) => ({ ...o, kind: 'option' as const })),
  ]);
  const optionCount = $derived(rows.filter((r) => r.kind === 'option').length);
  const activeId = $derived(rows[active] ? `${uid}-o${active}` : undefined);
  const isSelected = (r: Row) => (r.kind === 'everything' ? values.length === 0 : r.kind === 'option' && (multiple ? chosen.has(r.value) : r.value === value));

  async function show() {
    if (disabled) return;
    query = '';
    active = multiple ? 0 : Math.max(0, norm.findIndex((o) => o.value === value));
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
  function pick(r: Row | undefined, only = false) {
    if (!r || r.disabled) return;
    if (multiple) { choose(r, only); return; }
    hide();
    if (r.value !== value) onchange?.(r.value);
  }
  function choose(r: Row, only: boolean) {
    if (r.kind === 'everything') return set([]);
    if (r.kind === 'matching') return set([...values, ...matches.filter((o) => !o.disabled && !chosen.has(o.value)).map((o) => o.value)]);
    if (only) return set([r.value]);
    set(chosen.has(r.value) ? values.filter((v) => v !== r.value) : [...values, r.value]);
  }
  function set(next: string[]) {
    if (next.length === values.length && next.every((v, i) => v === values[i])) return;
    onchangeValues?.(next);
  }
  async function move(to: number) {
    active = Math.min(Math.max(to, 0), rows.length - 1);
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
      Home: () => move(0), End: () => move(rows.length - 1),
      Enter: () => pick(rows[active], e.shiftKey), Escape: () => hide(),
    };
    if (e.key === 'Tab') { hide(false); return; }
    if (e.key === ' ' && (!search || (multiple && !query))) { e.preventDefault(); e.stopPropagation(); pick(rows[active]); return; }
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

<div class="lb" bind:this={root} data-listbox data-value={multiple ? values.join(',') : value} data-testid={testid}>
  <span class="lb-anchor">
  <!-- The select-only combobox pattern: the name is the label, the value is what it shows. -->
  <button bind:this={trigger} type="button" role="combobox" id={triggerId} class="lb-trigger" {disabled} aria-haspopup="listbox" aria-expanded={open}
    aria-controls={open ? `${uid}-list` : undefined} aria-activedescendant={open && !search ? activeId : undefined}
    aria-label={label} title={multiple ? picked.map((o) => o.label).join(', ') || everything : summary}
    onclick={() => (open ? hide() : show())} onkeydown={onTriggerKey}>
    <span class="lb-value" class:lb-placeholder={!multiple && !current}><bdi>{plainIds(summary)}</bdi></span>
    <span class="lb-caret" aria-hidden="true">▾</span>
  </button>
  {#if open}
    <div class="lb-pop" role="presentation" onkeydown={(e) => { if (search) onPopKey(e); }}>
      {#if search}
        <input bind:this={field} bind:value={query} type="search" class="lb-search" role="combobox" aria-expanded="true"
          aria-controls={`${uid}-list`} aria-autocomplete="list" aria-activedescendant={activeId} autocomplete="off"
          aria-label={`Search: ${label}`} placeholder="Type to search" oninput={() => { active = 0; }} />
      {/if}
      <!-- A click on a row keeps focus where the keys are read, so Escape still closes a list that stays open. -->
      <ul bind:this={list} id={`${uid}-list`} role="listbox" aria-labelledby={triggerId} aria-multiselectable={multiple || undefined}
        onmousedown={(e) => e.preventDefault()}>
        {#each rows as o, i (i)}
          <!-- svelte-ignore a11y_click_events_have_key_events (the listbox owns the keys) -->
          <li id={`${uid}-o${i}`} role="option" aria-selected={isSelected(o)} aria-disabled={o.disabled || undefined}
            class:lb-active={i === active} class:lb-action={o.kind !== 'option'} data-value={o.kind === 'matching' ? undefined : o.value} data-row={o.kind}
            title={o.label} onpointermove={() => { active = i; }} onclick={() => pick(o)}
            >{#if multiple}<span class="lb-check" aria-hidden="true">{isSelected(o) ? '✓' : ''}</span>{/if}<bdi>{plainIds(o.label)}</bdi
            >{#if multiple && o.kind === 'option' && !o.disabled}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (Shift+Enter is its key) --><span
              class="lb-only" data-only aria-hidden="true" title="Only this (Shift+Enter)" onclick={(e) => { e.stopPropagation(); pick(o, true); }}>Only this</span>{/if}</li>
        {/each}
        {#if optionCount === 0}<li class="lb-none" role="presentation">No match</li>{/if}
      </ul>
      {#if matches.length > optionCount}
        <p class="lb-more">{matches.length - optionCount} more: type to narrow the list</p>
      {/if}
    </div>
  {/if}
  </span>
  {#if multiple && picked.length}
    <span class="lb-chips">
      {#each picked.slice(0, CHIPS) as o (o.value)}
        <span class="lb-chip" data-chip={o.value} title={o.label}><bdi>{o.label}</bdi><button type="button" class="lb-chip-x" aria-label={`Remove ${o.label}`} title={`Remove ${o.label}`}
          onclick={() => set(values.filter((v) => v !== o.value))} {disabled}>×</button></span>
      {/each}
      {#if picked.length > CHIPS}<span class="lb-chip-more">+{picked.length - CHIPS}</span>{/if}
    </span>
  {/if}
</div>

<style>
  .lb { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); min-inline-size: 0; max-inline-size: 100%; }
  .lb-anchor { position: relative; display: inline-flex; min-inline-size: 0; max-inline-size: 100%; }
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
  [aria-multiselectable] li { display: flex; align-items: center; gap: var(--sp-2); }
  [aria-multiselectable] li[aria-selected='true'] { color: var(--c-text); font-weight: inherit; }
  li.lb-action { color: var(--c-text-2); }
  .lb-check {
    display: inline-grid; place-items: center; flex: none; inline-size: 1rem; block-size: 1rem;
    border: 1px solid var(--c-border); border-radius: var(--radius-xs); color: var(--c-on-accent); font-size: var(--text-xs);
  }
  li[aria-selected='true'] .lb-check { border-color: var(--c-accent); background: var(--c-accent); }
  [aria-multiselectable] li bdi { flex: 1; min-inline-size: 0; }
  .lb-only { padding-inline-start: var(--sp-3); color: var(--c-accent); font-size: var(--text-xs); visibility: hidden; }
  li.lb-active .lb-only { visibility: visible; }
  .lb-chips { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); min-inline-size: 0; }
  .lb-chip {
    display: inline-flex; align-items: center; gap: var(--sp-1); min-inline-size: 0; max-inline-size: 12rem;
    padding-inline-start: var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-pill);
    background: var(--c-surface-inset); color: var(--c-text); font-size: var(--text-xs);
  }
  .lb-chip bdi { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .lb-chip-x {
    border: 0; border-radius: var(--radius-pill); padding: 0 var(--sp-2); background: none;
    color: var(--c-text-2); font: inherit; cursor: pointer; min-block-size: 1.5rem; min-inline-size: 1.5rem;
  }
  @media (pointer: coarse) { .lb-chip-x { min-block-size: var(--touch-min); min-inline-size: var(--touch-min); } }
  .lb-chip-x:hover:not(:disabled) { color: var(--c-text); }
  .lb-chip-x:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 0; }
  .lb-chip-more { color: var(--c-text-3); font-size: var(--text-xs); }
</style>
