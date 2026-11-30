<script lang="ts">
  // The mockup's fsegs(): filter segments in the URL; selecting the current one clears it and its page.
  import { fmt, q, withQ, pathOf } from '../../kit/kit.ts';
  let { key, opts }: { key: string; opts: [value: string, label: string, n?: number][] } = $props();
</script>

<span class="agg">{#each opts as [v, l, n] (v)}<a class="aggb" href={withQ(pathOf(), { [key]: q().get(key) === v ? '' : v, [key + 'p']: '' })} aria-current={q().get(key) === v ? 'true' : undefined}>{l}{#if n != null}{' '}<b>{fmt(n)}</b>{/if}</a>{/each}</span>
