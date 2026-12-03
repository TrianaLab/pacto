<script lang="ts">
  // The mockup's costSection: what a scope cost over 30 days, from OpenCost, with the as-of time. A row with no price is
  // Unknown; Pacto never estimates one. Until the cost read arrives (515-S14) every row is Unknown and the note says why.
  import Sw from './Sw.svelte';
  import { asOfText } from '../../kit/kit.ts';
  type CostRow = [label: string, value: number | null, why: string, cur?: string, src?: string];
  let { scope, rows, asOf, unknownWhy = '' }: { scope: string; rows: CostRow[]; asOf?: string; unknownWhy?: string } = $props();
  const src = (c?: string) => `from OpenCost${c ? ' on ' + c : ''}${asOf ? ' · as of ' + asOfText(asOf) : ''}`;
  // the currency is the cost source's (OpenCost's configured currency): a figure without one is Unknown, never a guess
  const money = (v: number, cur: string) => new Intl.NumberFormat(undefined, { style: 'currency', currency: cur, currencyDisplay: 'code', maximumFractionDigits: v < 10 ? 2 : 0 }).format(v);
</script>

<section class="sec cost-sec" aria-labelledby="cost-h-{scope}"><h2 class="h4" id="cost-h-{scope}">Cost <span class="more">last 30 days · {src()}</span></h2><ul class="rows">{#each rows as [l, x, why, cur, s] (l)}<li><span class="t1">{l}</span><span class="r">{#if x == null || !cur}<Sw status="unknown" word="Unknown" />{:else}{money(x, cur)}{/if}</span><span class="s">{why ? why + ' · ' : ''}{x == null ? 'OpenCost has no price for it' : !cur ? 'OpenCost gave no currency for it' : src(s)}</span></li>{/each}</ul>{#if unknownWhy}<p class="more">{unknownWhy}</p>{/if}<p class="more">Managed cloud services stay Unknown until <a href="#/settings">Cloud costs</a> is configured; Pacto never estimates them.</p></section>
