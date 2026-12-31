<script lang="ts">
  // fsegs(): filter segments in the URL; selecting the current one clears it and its page. clear: the other facets a
  // selection clears, so the list under them is one fact's rows (a state's or a cluster's, never both at once). A segment
  // is a word, never a count (one figure, one place, 2026-12-29): how many it keeps is the list's own figure under it
  import { q, withQ, pathOf } from '../../kit/kit.ts';
  import { nav } from '../../ui.svelte.ts';
  let { key, opts, clear = [] }: { key: string; opts: [value: string, label: string][]; clear?: string[] } = $props();
  // the selection follows the address (nav.hash), so a cached answer still redraws the current segment
  const cur = $derived((void nav.hash, q().get(key)));
</script>

<span class="agg">{#each opts as [v, l] (v)}<a class="aggb" href={withQ(pathOf(), { [key]: cur === v ? '' : v, [key + 'p']: '', ...Object.fromEntries(clear.map((c) => [c, ''])) })} aria-current={cur === v ? 'true' : undefined}>{l}</a>{/each}</span>
