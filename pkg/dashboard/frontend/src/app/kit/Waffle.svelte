<script lang="ts">
  // waffle(): a unit chart grouped by state, one square per service, labelled groups, paged past 400.
  // A square opens its service; the squares are hidden from assistive tech (the table view carries the list).
  // f: the served fact the squares draw (golden.services); the pager's total is its total, never the rows counted here
  import { ORDER, G, STL, fmt, detailHref, navTo, withQ, pathOf } from './kit.ts';
  import FactFig from './FactFig.svelte';
  import type { Fact } from '../data/fact.svelte.ts';
  type Unit = { name: string; state: string; items: number };
  let { list, f, page = 1, per = 400 }: { list: Unit[]; f: Fact | null; page?: number; per?: number } = $props();
  const sorted = $derived(list.slice().sort((a, b) => ORDER.indexOf(a.state as never) - ORDER.indexOf(b.state as never) || b.items - a.items));
  const pages = $derived(Math.max(1, Math.ceil((f?.total ?? 0) / per)));
  const p = $derived(Math.min(pages, page));
  const groups = $derived.by(() => { const sl = sorted.slice((p - 1) * per, p * per); return ORDER.map((k) => [k, sl.filter((v) => v.state === k)] as const).filter(([, a]) => a.length); });
  const go = (i: number) => (location.hash = withQ(pathOf(), { wpage: i }));
</script>

<div class="waffle">{#each groups as [k, a] (k)}<div class="wg"><span class="wl"><span class="g g-{k}">{G[k]}</span>{STL[k]}</span><span class="wsq">{#each a as v, i (i)}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><span class="sq s-{k}" data-href={detailHref('svc', v.name)} data-ent="svc:{v.name}" title="{v.name}: {STL[k]}" aria-hidden="true" onclick={() => navTo(detailHref('svc', v.name))}></span>{/each}</span></div>{/each}</div>
{#if pages > 1}<div class="pager" data-key="wpage"><span>{fmt((p - 1) * per + 1)}–{fmt(Math.min(f?.total ?? 0, p * per))} of <FactFig {f} />, worst first</span><span class="sp"><button type="button" data-page={p - 1} disabled={p === 1} aria-label="Previous page" onclick={() => go(p - 1)}>‹</button><span>{p} of {pages}</span><button type="button" data-page={p + 1} disabled={p === pages} aria-label="Next page" onclick={() => go(p + 1)}>›</button></span></div>{/if}
