<script lang="ts" generics="T">
  // The one legend (visual direction A, maintainer feedback 10): a wrapping grid of key/label pairs, every pair the same
  // structure (the sample left in a fixed box, the label right, on one line), with the column and row gaps of the
  // spacing tokens (kit.css .legend). Every legend in the app draws through it: the fleet map, the iso scenes, the
  // figures, the ladders and the charts.
  import type { Snippet } from 'svelte';
  type Props = { items: readonly T[]; sample: Snippet<[T]>; label: Snippet<[T]>; aria?: string; cls?: string; key?: (it: T, i: number) => string; total?: number; unit?: [one: string, many?: string]; fact?: string };
  // key names each pair (data-leg) as well as keying it; total: the sum the labels' [data-legend-n] figures add up to
  // (R11-24, RC40) unit: what the labels' figures count; with a total the legend says the sum in that unit, so a legend's
  // figures never read as bare numbers beside a card that counts something else; fact: the registry key of
  // that sum (data/facts.registry.ts), so stress.spec holds it to the fact's other surfaces
  let { items, sample, label, aria, cls = '', key = (_, i) => String(i), total, unit, fact }: Props = $props();
  import { plural } from './kit.ts';
</script>

<ul class="legend {cls}" aria-label={aria} data-legend-total={total}>{#each items as it, i (key(it, i))}<li data-leg={key(it, i)}><span class="legend-s" aria-hidden="true">{@render sample(it)}</span><span class="legend-l">{@render label(it)}</span></li>{/each}{#if unit && total != null}<li class="legend-u more" data-legend-unit data-fact={fact} data-fact-value={total}>{plural(total, unit[0], unit[1])} in all</li>{/if}</ul>
