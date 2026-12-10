<script lang="ts">
  // The mockup's dlvHistoryView(): what shipped where and who signed it, newest first, grouped by day, filtered by
  // environment; the table is the searchable alternative.
  import DlvHead from './DlvHead.svelte';
  import DlvEntry from './DlvEntry.svelte';
  import Pager from '../../kit/Pager.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { fmt, withQ, pathOf, localStamp } from '../../kit/kit.ts';
  import { HIST_PER, historyBucket, type HEntry, type HistoryBucket } from '../../data/api/delivery.ts';
  import type { DeliveryPage, DeliveryHistory } from '../../../lib/api.ts';
  import type { Route } from '../../router.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  // page: the server's page of changes across every Stage, and counts how all of them ended (absent in a test that hands every
  // entry at once)
  let { H: all, page = null, counts = null, envs, asOf, code = null, route, teams = null }: { H: HEntry[]; page?: DeliveryPage | null; counts?: DeliveryHistory['counts'] | null; envs: string[]; asOf: string; code?: CodeSpec | null; route: Route; teams?: string[] | null } = $props();
  const env = $derived(route.query.get('env') || '');
  const corr = $derived(route.query.get('correlationID') || '');
  // the server filters by environment (the page, its total and the counts follow it); the decisions signed here are kept to it too
  const H = $derived(all.filter((h) => !env || h.env === env));
  const per = $derived(page?.limit || HIST_PER);
  const pg = $derived(page ? Math.floor(page.offset / per) + 1 : 1);
  const days = $derived.by(() => { const out: [string, HEntry[]][] = []; for (const h of H) { const d = h.at.slice(0, 10); if (out.at(-1)?.[0] !== d) out.push([d, []]); out.at(-1)![1].push(h); } return out; });
  const today = localStamp(new Date().toISOString()).slice(0, 10), yday = localStamp(new Date(Date.now() - 864e5).toISOString()).slice(0, 10);
  const dayName = (d: string) => { const m = new Date(d + 'T00:00:00Z').toLocaleString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' }); return d === today ? `Today, ${m}` : d === yday ? `Yesterday, ${m}` : d; };
  // the header counts every change, as the pager does; without the server's page, the changes handed in
  const total = $derived(page ? page.total : H.length);
  const c = (b: HistoryBucket) => (counts ? counts[b] ?? 0 : H.filter((h) => historyBucket(h.outcome) === b).length);
</script>

<DlvHead cur="history" purpose="What shipped where, and who signed it." {asOf} {code} shown={!!teams} />
<!-- the server pages changes: the line, the pager and the rows count the same changes -->
<p class="lm-sum"><span><b>{fmt(total)}</b> {total === 1 ? 'change' : 'changes'}</span><span><span class="g g-ok" aria-hidden="true">✓</span>{fmt(c('verified'))} verified</span><span><span class="g g-warn" aria-hidden="true">▲</span>{fmt(c('unverified'))} not verified</span><span><span class="g g-err" aria-hidden="true">✕</span>{fmt(c('refused'))} failed or refused</span>{#if c('ended')}<span><span class="g g-unknown" aria-hidden="true">?</span>{fmt(c('ended'))} ended without a result</span>{/if}{#if c('unfinished')}<span><span class="g g-wait" aria-hidden="true">⧗</span>{fmt(c('unfinished'))} not finished</span>{/if}</p>
<div class="bar"><span class="seg" role="group" aria-label="Environment">{#each [['', 'All'], ...envs.map((e) => [e, e])] as [k, l] (k)}<a class="segb" href={withQ(pathOf(), { env: k, hp: '' })} aria-current={env === k ? 'true' : undefined}>{l}</a>{/each}</span></div>
{#if corr}<p class="more" data-tour="history-ticket">Only the changes of ticket <b class="mono">{corr}</b>. <a href={withQ(pathOf(), { correlationID: '', hp: '' })}>Show every change</a></p>{/if}
<div class="card" data-tour="history">{#if H.length}{#each days as [d, list] (d)}<h2 class="hday">{dayName(d)}</h2><ol class="hl3">{#each list as h, i (i)}<DlvEntry {h} />{/each}</ol>{/each}{:else}<p class="calm">Nothing in this environment yet.</p>{/if}<Pager k="hp" n={page?.total ?? 0} {per} p={pg} label="changes" unit="" /></div>
<Tv n={H.length}><Table cols={[{ l: 'When', w: '9rem', v: (h: HEntry) => h.at.slice(5) }, { l: 'Change', w: '40%', v: (h: HEntry) => h.text }, { l: 'Signed by', w: '25%', v: (h: HEntry) => (h.auto ? 'automatic' : h.by) }, { l: 'Digest', w: '20%', v: (h: HEntry) => h.digest }]} rows={H} per={Math.max(1, H.length)} label="History" /><!-- the page's pager above pages the list and this table together --></Tv>
<Cli s="pacto delivery history" mcp="pacto_delivery_history" />
