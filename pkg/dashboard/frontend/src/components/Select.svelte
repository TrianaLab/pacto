<script>
  import Listbox from '../lib/primitives/Listbox.svelte';

  // A labelled filter facet over the themed Listbox. Past a short list it carries a
  // search field. onchange keeps the event shape its callers read.
  let { label = undefined, value, options = [], onchange, ariaLabel = undefined, searchable = undefined } = $props();

  const pick = (v) => onchange({ target: { value: v }, currentTarget: { value: v } });
  const placeholder = $derived(options.map((o) => (typeof o === 'string' ? { value: o, label: o } : o)).find((o) => o.value === '')?.label ?? 'Any');
</script>

{#if label}
  <span class="filter-select">
    <span aria-hidden="true">{label}</span>
    <Listbox {value} {options} {placeholder} {searchable} label={ariaLabel || label} onchange={pick} />
  </span>
{:else}
  <Listbox {value} {options} {placeholder} {searchable} label={ariaLabel} onchange={pick} />
{/if}

<style>
  .filter-select {
    display: inline-flex;
    align-items: center;
    gap: var(--sp-2);
    font-size: var(--text-xs);
    color: var(--c-text-3);
    min-width: 0; max-width: 100%;
  }
</style>
