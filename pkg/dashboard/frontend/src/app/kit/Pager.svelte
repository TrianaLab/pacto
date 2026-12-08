<script lang="ts">
  // The mockup's pager (pagedList and the History pager): the range shown, previous and next, written to the address. A
  // page past either end reads the nearest page there is.
  import { fmt, withQ, pathOf, clampPage } from './kit.ts';
  // unit: the word after the range, the label unless given (the mockup's History pager reads the range alone)
  let { k, n, per, p, label, unit = label }: { k: string; n: number; per: number; p: number; label: string; unit?: string } = $props();
  const pages = $derived(Math.max(1, Math.ceil(n / per)));
  const pc = $derived(clampPage(p, pages));
  const go = (i: number) => (location.hash = withQ(pathOf(), { [k]: i }));
</script>

{#if pages > 1}<div class="pager" data-key={k}><span>{fmt((pc - 1) * per + 1)}–{fmt(Math.min(n, pc * per))} of {fmt(n)}{unit ? ` ${unit}` : ''}</span><span class="sp" role="navigation" aria-label="{label} pages"><button type="button" data-page={pc - 1} data-pager={k} data-step="prev" disabled={pc === 1} aria-label="Previous page" onclick={() => go(pc - 1)}>‹</button><span>page {pc} of {pages}</span><button type="button" data-page={pc + 1} data-pager={k} data-step="next" disabled={pc === pages} aria-label="Next page" onclick={() => go(pc + 1)}>›</button></span></div>{/if}
