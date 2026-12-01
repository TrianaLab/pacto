<script lang="ts">
  // What the mockup's renderView appends to every page header's .asof: when the answer was read. The page's own asOf
  // first, else the fleet snapshot's; no asOf, no text.
  import { asOfText } from '../../kit/kit.ts';
  import { live } from '../../../lib/live.svelte.ts';
  let { asOf }: { asOf?: string } = $props();
  const t = $derived(asOfText(asOf || live.asOf));
</script>

{#if t}{' '}<span class="asoflbl">as of <span class="asof-t">{t}</span></span>{/if}
