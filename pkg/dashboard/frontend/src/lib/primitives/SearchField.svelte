<script lang="ts">
  // The one search box (#600 P22b): a themed type="search" field. Pages never draw a raw
  // search input; a field that suggests as you type is EntityCombobox, which uses this.
  // Every other attribute (oninput, onkeydown, role, aria-*) passes through.
  interface Props {
    value?: string;
    /** The accessible name; omit it only inside a <label>. */
    label?: string;
    placeholder?: string;
    id?: string;
    testid?: string;
    [attr: string]: unknown;
  }
  let { value = $bindable(''), label = undefined, placeholder = 'Search', id = undefined, testid = undefined, ...rest }: Props = $props();
</script>

<input bind:value type="search" class="input sf" {id} {placeholder} aria-label={label} data-testid={testid} {...rest} />

<style>
  .sf { min-inline-size: 0; max-inline-size: 100%; }
</style>
