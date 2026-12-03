<script>
  import Listbox from '../lib/primitives/Listbox.svelte';
  // The order a paged list is in. The server sorts before it pages, so every page
  // agrees with the order, and the choice lives in the URL through href(sort).
  let { value, href, options = [['name', 'Name'], ['health', 'Least healthy first']], testid = 'list-sort' } = $props();
</script>

<span class="ls">
  <span aria-hidden="true">Order</span>
  <Listbox label="Order" {value} options={options.map(([v, text]) => ({ value: v, label: text }))} onchange={(v) => { location.hash = href(v); }} {testid} />
</span>

<style>
  .ls { display: flex; flex-direction: column; gap: 2px; font-size: var(--text-xs); color: var(--c-text-3); }
</style>
