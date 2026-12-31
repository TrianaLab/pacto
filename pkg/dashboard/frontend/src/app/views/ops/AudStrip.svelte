<script lang="ts">
  // R10-09 (RC33): an empty log has one empty state, the log's own (ViewAudit), which reads the filters; the strip draws
  // only days that hold events and says nothing of its own when none do
  // audStrip(): events per day for the log's span, stacked by kind of action, with the shared range
  // selector over it. The per-day counts are the server's buckets for the filters (every filter but time), each split by
  // kind of action on the server (Bucket.groups); the key's count per kind is the served part audit.events.<group> of the
  // page's served total audit.events, over the page's filters, so nothing here adds counts up.
  import Fig from '../../kit/Fig.svelte';
  import Rsel from '../../kit/Rsel.svelte';
  import Legend from '../../kit/Legend.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact } from '../../data/facts.registry.ts';
  import { factsSettled } from '../../data/fact.svelte.ts';
  import { fmt, withQ, tzLabel, localStampAt } from '../../kit/kit.ts';
  import { AUD_GROUPS, audIso, type AuditPage } from './ops.ts';
  // filters: the page's filters as get-audit's query string (data/api/ops.ts auditFilters), the object of the key's facts
  let { page, lo, hi, rangeTxt, filters = '' }: { page: AuditPage; lo: number; hi: number; rangeTxt: string; filters?: string } = $props();
  const W = 1000, H = 120;
  const B = $derived(page.buckets ?? []);
  // each bar: the day's served count per kind, stacked in the key's order, scaled to the busiest day's served count
  const D = $derived(B.map((b) => AUD_GROUPS.map(([k]) => b.groups?.find((g) => g.value === k)?.count ?? 0)));
  const max = $derived(Math.max(1, ...B.map((b) => b.count)));
  const bw = $derived(W / Math.max(1, B.length));
  // a bar is at most CAP wide, centred on its day, so one day of events never fills the chart (cold test 2, C9)
  const CAP = 40;
  const cw = $derived(Math.min(bw - 4, CAP));
  // the key's total is the served audit.events over the page's filters, stated once it and its parts come from one answer
  // (one request, one read of the log): a total and parts read at two moments of a live log never draw side by side
  const sc = $derived({ object: filters });
  const KEYS = ['audit.events', ...AUD_GROUPS.map(([k]) => `audit.events.${k}`)];
  const settled = $derived(factsSettled(KEYS, sc));
  const FT = $derived(fact('audit.events', sc));
  const total = $derived(settled && FT?.state === 'known' ? FT.total : undefined);
  const day0 = $derived(B.length ? Date.parse(B[0].day) : 0);
  const n = $derived(B.length * 4);
  const SIX = 6 * 36e5;
  const cl = (i: number) => Math.max(0, Math.min(n - 1, i));
  const f = localStampAt; // the one time format (cold test 15 M3)
  const stack = (col: number[]) => { let y = H; return col.map((c) => { const h2 = (c / max) * (H - 6); y -= h2; return { c, y, h2 }; }); };
</script>

<Fig question="When did things happen, and what kind?" answer="Events per day by kind, {rangeTxt}, times in {tzLabel()}, newest first; the key counts each kind. Drag the handles or the window to choose a range; double-click resets." key={false}>
  {#if B.length}
    <div class="aud-rs" data-rsel="audit"><svg class="aud-strip" viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label="Events per day, stacked by kind; {fmt(page.total)} in all">{#each D as col, d (d)}<g class="aud-d" data-day={d}>{#each stack(col) as s, k (k)}{#if s.c}<rect class="aud-{AUD_GROUPS[k][0]}" x={d * bw + (bw - cw) / 2} y={s.y} width={cw} height={s.h2} />{/if}{/each}<rect class="aud-hit" x={d * bw} y="0" width={bw} height={H} /></g>{/each}</svg><Rsel id="audit" {n} lo={cl(Math.floor((lo - day0) / SIX))} hi={cl(Math.ceil((hi - day0) / SIX) - 1)} x0={(i) => i / n} x1={(i) => (i + 1) / n} at={(fr) => cl(Math.floor(fr * n))} big={4} text={(i) => `${f(day0 + i * SIX)} – ${f(day0 + (i + 1) * SIX).split(', ').pop()}`} commit={(a, b) => (location.hash = withQ('#/audit', { range: 'custom', from: audIso(new Date(day0 + a * SIX)), to: audIso(new Date(day0 + (b + 1) * SIX - 60e3)), ap: '', focus: '' }))} reset={() => (location.hash = withQ('#/audit', { range: '', from: '', to: '', ap: '', focus: '' }))} /></div>
    <p class="aud-axis more"><span>{B[0].day.slice(0, 10)}</span><span>{B[B.length - 1].day.slice(0, 10)}</span></p><Legend cls="aud-key" {total} items={AUD_GROUPS.map(([k, l]) => ({ k, l }))} key={(x) => x.k}>{#snippet sample(x)}<i class="aud-sw aud-{x.k}"></i>{/snippet}{#snippet label(x)}{x.l} <b data-legend-n><FactFig f={fact(`audit.events.${x.k}`, sc)} bare /></b>{/snippet}</Legend>
  {/if}
</Fig>
