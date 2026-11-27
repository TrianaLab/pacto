<script>
  // The one picker for a list the page already holds, over the themed Listbox: past
  // `max` options it carries a search field that matches anywhere in a label, so a list
  // of hundreds of services or versions stays usable. '' is the placeholder choice.
  import Listbox from '../lib/primitives/Listbox.svelte';

  let {
    value = '', options = [], label, placeholder = 'Type to search', id, testid = 'search-pick',
    onpick, disabled = false, max = 25,
  } = $props();
</script>

<Listbox {id} {testid} {value} {disabled} {label} {placeholder} searchable={options.length > max}
  options={[{ value: '', label: placeholder }, ...options]} onchange={onpick} />
