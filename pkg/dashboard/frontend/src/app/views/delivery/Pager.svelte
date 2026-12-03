<script lang="ts">
  // The mockup's pager (pagedList and the History pager): the range shown, previous and next, written to the address.
  import { fmt, withQ, pathOf } from '../../kit/kit.ts';
  // unit: the word after the range, the label unless given (the mockup's History pager reads the range alone)
  let { k, n, per, p, label, unit = label }: { k: string; n: number; per: number; p: number; label: string; unit?: string } = $props();
  const pages = $derived(Math.max(1, Math.ceil(n / per)));
  const go = (i: number) => (location.hash = withQ(pathOf(), { [k]: i }));
</script>

{#if pages > 1}<div class="pager" data-key={k}><span>{fmt((p - 1) * per + 1)}–{fmt(Math.min(n, p * per))} of {fmt(n)}{unit ? ` ${unit}` : ''}</span><span class="sp" role="navigation" aria-label="{label} pages"><button type="button" data-page={p - 1} data-pager={k} data-step="prev" disabled={p === 1} aria-label="Previous page" onclick={() => go(p - 1)}>‹</button><span>page {p} of {pages}</span><button type="button" data-page={p + 1} data-pager={k} data-step="next" disabled={p === pages} aria-label="Next page" onclick={() => go(p + 1)}>›</button></span></div>{/if}
