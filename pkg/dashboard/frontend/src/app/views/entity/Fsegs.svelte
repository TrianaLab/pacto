<script lang="ts">
  // The mockup's fsegs(): filter segments in the URL; selecting the current one clears it and its page.
  import { fmt, q, withQ, pathOf } from '../../kit/kit.ts';
  import { nav } from '../../ui.svelte.ts';
  let { key, opts }: { key: string; opts: [value: string, label: string, n?: number][] } = $props();
  // the selection follows the address (nav.hash), so a cached answer still redraws the current segment
  const cur = $derived((void nav.hash, q().get(key)));
</script>

<span class="agg">{#each opts as [v, l, n] (v)}<a class="aggb" href={withQ(pathOf(), { [key]: cur === v ? '' : v, [key + 'p']: '' })} aria-current={cur === v ? 'true' : undefined}>{l}{#if n != null}{' '}<b>{fmt(n)}</b>{/if}</a>{/each}</span>
