<script lang="ts" generics="T">
  // The one legend (visual direction A, maintainer feedback 10): a wrapping grid of key/label pairs, every pair the same
  // structure (the sample left in a fixed box, the label right, on one line), with the column and row gaps of the
  // spacing tokens (kit.css .legend). Every legend in the app draws through it: the fleet map, the iso scenes, the
  // figures, the ladders and the charts.
  import type { Snippet } from 'svelte';
  type Props = { items: readonly T[]; sample: Snippet<[T]>; label: Snippet<[T]>; aria?: string; cls?: string; key?: (it: T, i: number) => string; total?: number };
  // key names each pair (data-leg) as well as keying it; total: the sum the labels' [data-legend-n] figures add up to
  let { items, sample, label, aria, cls = '', key = (_, i) => String(i), total }: Props = $props();
</script>

<ul class="legend {cls}" aria-label={aria} data-legend-total={total}>{#each items as it, i (key(it, i))}<li data-leg={key(it, i)}><span class="legend-s" aria-hidden="true">{@render sample(it)}</span><span class="legend-l">{@render label(it)}</span></li>{/each}</ul>
