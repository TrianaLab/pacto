<script lang="ts">
  // What renderView appends to every page header's .asof: when the answer was read. One rule for every page (r4 C12):
  // the newest of the page's own asOf and the fleet snapshot's last poll, which re-reads the page (live.tick), so a page
  // never keeps the time of its first read after a later one; no asOf, no text.
  import { asOfText } from './kit.ts';
  import { live } from '../../lib/live.svelte.ts';
  let { asOf }: { asOf?: string } = $props();
  const t = $derived(asOfText([asOf, live.asOf].filter(Boolean).sort((a, b) => Date.parse(b!) - Date.parse(a!))[0]));
</script>

{#if t}{' '}<span class="asoflbl">as of <span class="asof-t">{t}</span></span>{/if}
