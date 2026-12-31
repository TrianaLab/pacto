<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { fact } from '../../data/facts.registry.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { WINDOW_OF, factSeconds } from '../../data/metrics.ts';
  import type { Fact, FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import { countedRow, rowText } from '../../data/factRows.ts';
  import { windowWords, windowOf, windowSince, ENV_UNKNOWN } from '../../data/ax/reads.ts';
  // viewMetrics() with its postRender reframe (delivery outcomes first, the coverage charts in #m-fold), on
  // get-stats. Every figure is the server's: a bucket without records draws nothing, a figure the answer leaves out reads
  // Unknown, never 0. The Cost lens reads the OpenCost sources (fleet-cost).
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Legend from '../../kit/Legend.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import LineChart from './LineChart.svelte';
  import CostLens from './CostLens.svelte';
  import ShowChip from '../home/ShowChip.svelte';
  import HomeFigs from './HomeFigs.svelte';
  import type { FleetMapAnswer } from '../../../lib/api.ts';
  import { fmt, plural, withQ, pathOf, detailHref } from '../../kit/kit.ts';
  import type { Route } from '../../router.ts';
  import { matchOfCoverage } from '../../../lib/fleetHeadline.ts';
  import { hoursText } from '../../../lib/format.ts';
  import { bucketLabels, hours, trendOf, bucketUnit, NO_DATA, type Stats } from './ops.ts';
  import type { Cost } from '../../data/api/ops.ts';
  import Lbx from '../../kit/Lbx.svelte';

  type Groups = NonNullable<FleetMapAnswer['groups']>;
  type Figs = { map: FleetMapAnswer | null; by: { team: Groups | null; environment: Groups | null; domain: Groups | null } };
  let { stats, cost = null, route, teams = [], figs = null }: { stats: Stats | null; cost?: Cost | null; route: Route; teams?: string[]; figs?: Figs | null } = $props();
  const p = $derived(route.query);
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const w = $derived(['7', '30', '90', 'month'].includes(p.get('window') || '') ? p.get('window')! : '90');
  const lensC = $derived(p.get('lens') === 'cost');

  const B = $derived(stats?.buckets ?? []);
  const labels = $derived(bucketLabels(B));
  const T = $derived(stats?.totals);
  const cov = $derived(stats?.coverageNow ?? stats?.coverage);
  // match and completeness now read the one selector Home and the figure sections below read: the fleet map in the
  // Showing scope (unified audit round 1, U14: 21% beside 29% came from a fleet-wide coverage record beside a scoped map);
  // the coverage record is the fallback when the map is unread, and the trend's history
  const M = $derived(figs?.map?.match?.percent != null ? { percent: figs.map.match.percent } : matchOfCoverage(cov?.match));
  const C = $derived(figs?.map?.knowledge?.contractCompleteness ?? cov?.contracts);
  const U = 'Unknown';
  // a bucket: its verdicts once every one of its facts is known, else the state it is in (RC60: a bucket still read or
  // unknown carries no count, so no bar, no table cell and no stopped week can draw it as an empty week)
  type Wk = { _muted?: boolean; i: number } & ({ state: 'known'; c: number; u: number; b: number; t: number } | { state: 'loading' | 'unknown' });
  type WkK = Extract<Wk, { state: 'known' }>;
  const isK = (x: Wk): x is WkK => x.state === 'known';
  // the answer counts what the bars and the table draw: a change with no gate verdict draws no bar, and a change gated in
  // two buckets is a bar in each (metrics-15)
  // the verdict chart: stacked bars per bucket, status colours, direct labels on the last bar naming each part only: the
  // legend's figures are the window's, the one count the answer reads (R8-02: Clear 62 in the legend beside Clear 42 on the
  // last bar); a bar's own count is in its title and its drill
  // drawn at its cell's width, as LineChart is, so its text stays 11px
  let vcw = $state(640);
  const VW = $derived(Math.max(320, Math.round(vcw))), VH = 220, VL = 34, VB = 26, VR = 104;
  // geo: the chart's scale over the buckets it draws
  const geo = (wk: Wk[]) => {
    const vmax = Math.max(1, ...wk.filter(isK).map((x) => x.t)) * 1.1, bw = (VW - VL - VR) / Math.max(1, wk.length) - 6;
    const vy = (v: number) => VH - VB - (v / vmax) * (VH - VB - 10), bx = (i: number) => VL + 4 + i * (bw + 6);
    // an axis label every few bars, at least 64px apart and never crowding the last one (a narrow chart overlaps them otherwise)
    const every = Math.max(3, Math.ceil(64 / Math.max(1, bw + 6)));
    const tick = (i: number) => { const n = wk.length - 1; return i === n || (i % every === 0 && bx(n) - bx(i) >= 64); };
    return { vmax, bw, vy, bx, tick, ticks: [0, 25, 50, 75, 100].filter((t) => t < vmax) };
  };
  const KS = [['c', 'var(--c-ok)', 'Clear', 'clear'], ['u', 'url(#hatch)', 'Unverified', 'unverified'], ['b', 'var(--c-err)', 'Blocked', 'blocked']] as const;

  // the newest bucket holds now: without a coverage record of its own it takes the snapshot's coverage the tiles show
  const nowAt = (i: number) => i === B.length - 1;
  const mPts = $derived(B.map((b, i) => matchOfCoverage(b.coverage?.match)?.percent ?? (nowAt(i) ? M?.percent ?? null : null)));
  // completeness is the share of judged services fully described, so the line agrees with the tile's percent
  const full = (c?: { judged?: number; fullyDescribed?: number } | null) => (c?.judged ? Math.round((100 * (c.fullyDescribed ?? 0)) / c.judged) : null);
  const cPts = $derived(B.map((b, i) => full(b.coverage?.contracts) ?? (nowAt(i) ? full(C) : null)));
  const hasLine = $derived([...mPts, ...cPts].some((x) => x != null));

  const envs = $derived((T?.environments ?? []).filter((e) => e.leadTime.p50Seconds != null && e.leadTime.p90Seconds != null));
  // the lead time axis runs from 0 to a round number of hours above the slowest 90th percentile, so no dot sits on the end
  const emax = $derived.by(() => { const h = Math.max(1, ...envs.map((e) => e.leadTime.p90Seconds! / 3600)) * 1.15; const step = h <= 5 ? 1 : h <= 10 ? 2 : h <= 50 ? 10 : h <= 100 ? 20 : 50; return Math.ceil(h / step) * step * 3600; });
  const cell = (x: Wk, k: 'c' | 'u' | 'b') => (isK(x) ? x[k] : x.state === 'loading' ? '…' : U);
  const colsOf = (W: { labels: string[]; unit: 'week' | 'day' }): Col<Wk>[] => [{ l: W.unit === 'week' ? 'Week' : 'Day', w: '9rem', v: (x) => W.labels[x.i] }, { l: 'Clear', num: true, v: (x) => cell(x, 'c') }, { l: 'Unverified', num: true, v: (x) => cell(x, 'u') }, { l: 'Blocked', num: true, v: (x) => cell(x, 'b') }];
  // Time to prod first (#600 M16 phase 11): the lead time of the chain-end environments per week and its verdict
  const ttpG = $derived((stats?.leadTimeGroups ?? []).find((g) => g.key === 'chain-end') ?? (stats?.leadTimeGroups ?? []).find((g) => g.key === 'all'));
  const ttpPts = $derived((ttpG?.buckets ?? []).map((b) => (b.p50Seconds != null ? hours(b.p50Seconds) : null)));
  const trend = $derived(trendOf(ttpPts));
  // R6-06: the line's end label names its week, so its figure never reads as the tile's, the median of the whole window
  // the typical and slowest figures, the slowest only when it differs (one figure read twice says nothing)
  // RC13: the answer is the tile's served metric.leadTime and metric.promotions, never the stats answer's delivery figures
  const ttpAns = $derived.by(() => { if (promoted === 0) return `${NO_DATA}: no promotion ${windowWords(w)}.`; if (ttpS == null) return !FLT ? `No one figure: ${POOL}.` : FLT.state === 'loading' ? 'Reading the lead time…' : FLT.state === 'known' ? `${NO_DATA}: no promotion reached prod with a publish record.` : 'Unknown: Pacto could not read the lead time.'; return `Typical ${hoursText(ttpS)}, per ${bucketUnit(B)}.`; });
  // match and completeness now, each with what it reads (completeness with its fraction, so the two agree)
  // R11-02 (RC13): the answer reads the points the chart draws, so a line is never drawn under "Unknown": with no figure
  // now it names the newest point drawn and its bucket, and says unknown only of a series with no point at all
  const newest = (pts: (number | null)[]) => { for (let i = pts.length - 1; i >= 0; i--) if (pts[i] != null) return { v: pts[i]!, at: labels[i] ?? '' }; return null; };
  // one figure, one place: the drawing draws the percents, its answer says how to read them and what is unknown now
  const covAns = $derived(M?.percent != null && full(C) != null ? 'Match and completeness per bucket, the newest point now.' : `${[M?.percent == null ? 'Match' : '', full(C) == null ? 'Completeness' : ''].filter(Boolean).join(' and ')} unknown now: ${newest(mPts) || newest(cPts) ? 'its line ends at the newest record that carries it' : 'no record carries it'}.`);
  // one set for the delivery figures (W09): the tiles, the charts and their drills read the run records of this window and scope
  // (R10-02) one environment set for the lead time, the promotions and the change failure rate, named on each tile
  // R11-02 (RC13): the promotions, the lead time and the change failure rate are the answer's delivery, counted by the
  // server function a page's Metrics section's records read counts with, over the environments the chart pools
  const D = $derived(stats?.delivery);
  const envWords = $derived(D?.environments?.length ? ` in ${D.environments.join(', ')}` : '');
  // (R12, lane facts, RC13) the legend, its answer and Changes stopped are the window's served metric facts (pkg/facts
  // metric.clear, .unverified, .blocked, .changes: one change once, by its newest verdict) over the page's scope and the one
  // environment the delivery figures pool; several environments at once have no one served figure, so they read unknown
  const FW = $derived(WINDOW_OF[w] as '7d' | '30d' | '90d' | 'month' | undefined);
  const denv = $derived(D?.environments ?? []);
  const msc = $derived({ ...homeScope(), ...(p.get('svc') ? { service: p.get('svc')! } : {}), ...(denv.length === 1 ? { env: denv[0] } : {}), window: FW });
  const served = $derived(!!FW && denv.length <= 1);
  // R17-13 (rule 7, metric.leadTime<metric.promotions): the lead time is taken over the promotions that joined a publish
  // record, said as a share of the Promotions tile's figure ("over 80 of 114 promotions"), never "over 80" beside "114"
  const FLT = $derived(served ? fact('metric.leadTime', msc) : null), FP = $derived(served ? fact('metric.promotions', msc) : null);
  const FCF = $derived(served ? fact('metric.changeFailures', msc) : null);
  // RC13: the tiles are the served metrics only (no /api/stats fallback); several environments at once have no one served
  // figure, which a tile says in words: why it is unknown, under a value that already says Unknown, so the state is never
  // said twice (R16-14: "Unknown: unknown: several environments")
  const POOL = 'several environments have no one figure: pick one environment';
  const ttpS = $derived(FLT ? factSeconds(FLT) : null);
  // whether any promotion counts in the window: the served metric.promotions (null while read or unknown)
  const promoted = $derived(FP?.state === 'known' ? FP.total : null);
  const cf = $derived(FCF?.state === 'known' && FP?.state === 'known' ? { bad: FCF.total, of: FP.total, rate: FP.total ? Math.round((100 * FCF.total) / FP.total) : null } : null);
  // a gate verdict belongs to the environment of the step it gated, so the verdict figures are the all-environments view,
  // the one the chart's buckets and its table count: a change whose gate record names no environment counts here and in
  // the labelled environment unknown bucket (stats.EnvironmentUnknown), never under the pooled environment and never as 0
  const vsc = $derived({ ...homeScope(), ...(p.get('svc') ? { service: p.get('svc')! } : {}), window: FW });
  // RC13: a bucket's verdicts are metric.clear, .unverified and .blocked over that bucket (window <window>/<n>, the very
  // facts the tiles read over the window), so a bar and the tile above it are one definition, never the stats answer's
  // buckets beside the facts; a bucket a fact of which is still read or unknown draws its own mark, never an empty week
  const bucketFacts = $derived(FW ? B.map((_, i) => { const at = { ...vsc, window: `${FW}/${i}` as const }; return [fact('metric.clear', at), fact('metric.unverified', at), fact('metric.blocked', at)] as const; }) : []);
  const W = $derived.by(() => {
    const wk = bucketFacts.map(([c, u, b], i): Wk => (c.state === 'known' && u.state === 'known' && b.state === 'known' ? { i, state: 'known', c: c.total, u: u.total, b: b.total, t: c.total + u.total + b.total } : { i, state: [c, u, b].some((f) => f.state === 'loading') ? 'loading' : 'unknown' }));
    return { wk, labels, unit: bucketUnit(B) };
  });
  const G = $derived(geo(W.wk));
  // the weeks Changes stopped lists: each with a stop, and each Pacto could not read, which it says so of
  const stopWk = $derived(W.wk.filter((x) => !isK(x) || x.b));
  const bmax = $derived(Math.max(1, ...W.wk.filter(isK).map((y) => y.b)));
  const lastK = $derived(W.wk.length && isK(W.wk[W.wk.length - 1]) ? (W.wk[W.wk.length - 1] as WkK) : null);

  const FB = $derived(FW ? fact('metric.blocked', vsc) : null), FCL = $derived(FW ? fact('metric.clear', vsc) : null);
  // the consumers the blocked changes held back, over the very scope the Changes stopped figure reads (RC13)
  const FCP = $derived(FW ? fact('metric.consumersProtected', vsc) : null);
  const FUV = $derived(FW ? fact('metric.unverified', vsc) : null), FCH = $derived(FW ? fact('metric.changes', vsc) : null);
  const FUK = $derived(FW ? fact('metric.changes', { ...vsc, env: ENV_UNKNOWN }) : null);
  // the legend's parts, only when every one is known (RC13, RC60: an unknown part is never drawn as 0)
  const wsum = $derived(FCL?.state === 'known' && FUV?.state === 'known' && FB?.state === 'known' && FCH?.state === 'known' ? { c: FCL.total, u: FUV.total, b: FB.total, t: FCH.total } : null);
  const said = (f: Fact | null) => (!f ? 'unknown' : f.state === 'loading' ? 'Reading the changes…' : 'How many changes were checked is unknown.');
  const TABS = $derived<[string, string, null, string][]>([['Speed and safety', wq(pathOf(), { lens: '' }), null, 'speed'], ['Cost', wq(pathOf(), { lens: 'cost' }), null, 'cost']]);
  // the services Metrics can narrow to: a page of the served services in the Showing scope (kit/FactList, paged on the
  // server, never the stats answer's first 25), and the one the address names (U14)
  const svcOpts = (rows: readonly FactRow[]) => [...new Set([...rows.map(rowText), ...(p.get('svc') ? [p.get('svc')!] : [])])].sort().map((v): [string, string] => [v, v]);
  // the Cost lens keeps This month too (R9-02): fleet-cost counts whole days back, so it reads the last 30 days and says so
  const WINS = [['7', 'Last 7 days'], ['30', 'Last 30 days'], ['90', 'Last 90 days'], ['month', 'This month']];
  // a drill into the run records keeps the page's Showing, so the records are the ones the bar counts
  const runsHref = (o: Record<string, string | number>) => { const u = new URLSearchParams(Object.entries(o).filter(([, v]) => v !== '').map(([k, v]) => [k, String(v)])); const sh = p.get('show'); if (sh) u.set('show', sh); return '#/metrics/runs?' + u; };
</script>

{#snippet winBar()}<div class="bar"><span class="seg" role="group" aria-label="Window">{#each WINS as [v, l] (v)}<a class="segb" href={wq(pathOf(), { window: v })} aria-current={w === v ? 'true' : undefined}>{l}</a>{/each}</span>{#if !lensC}<FactList k="services" at={homeScope()} per={200} page="msvp" label="the services Metrics can narrow to" tag="div" cls="">{#snippet list(rows)}<Lbx id="m-svc" key="svc" label="Service" all="Every service" ph="Find a service" groups={[['', svcOpts(rows)]]} />{/snippet}</FactList>{/if}</div>{/snippet}

{#if lensC}
  <!-- fleet-cost answers the spend of the teams Showing names (owner=), over the window you pick -->
  <PageHeader title="Metrics" n="Who spends what, from OpenCost." asOf={cost?.meta?.asOf} tabs={{ items: TABS, cur: 'cost' }}>{#snippet mid()}<ShowChip {teams} row={false} />{/snippet}</PageHeader>
  {@render winBar()}<CostLens {cost} {route} />
{:else}
  <PageHeader title="Metrics" n="Is shipping getting faster and safer?" asOf={stats?.asOf} tabs={{ items: TABS, cur: 'speed' }}>{#snippet mid()}<ShowChip {teams} row={false} />{/snippet}</PageHeader>
  {@render winBar()}
  {#if !stats}
    <Empty title="Metrics are unknown" why="This Pacto reads no run records repository. Set --stats-registry and every figure here comes from the records your CI signs." act={{ label: 'See the data sources', href: hrefFor('/build/path/sources') }} />
  {:else}
    <!-- Speed and safety (maintainer, 2026-12-14): three key figures, then every chart in a two-column grid, none folded -->
    <!-- the key figures are Metrics' own (their home): their values and shares are the metric family's -->
    <div class="kpis met-kpis">
      <div class="kpi" id="m-ttp"><div class="l">Lead time to production</div><div class="v" data-ttp={ttpS ?? ''}>{!FLT ? U : FP?.state === 'known' && FP.total === 0 ? NO_DATA : ttpS != null ? hoursText(ttpS) : FLT.state === 'loading' ? '…' : U}</div><div class="s">{#if !FLT}{POOL}{:else if FP?.state === 'known' && FP.total === 0}no promotion {windowWords(w)}{:else}median {windowWords(w)}{envWords} over <span {...figAttrs('metric.leadTime')} data-fig-value={FLT.state === 'known' ? FLT.total : undefined}><FactFig f={FLT} bare={!!FP} /></span>{#if FP} of <FactFig f={FP} /> (those that joined a publish record){/if} · <b data-trend={trend.tone}>{trend.word}</b>{#if FLT.state === 'known' && FLT.total} · <a data-ttp-drill href={runsHref({ window: w, metric: 'leadTime', group: 'chain-end', svc: p.get('svc') || '' })}>see which</a>{/if}{/if}</div></div>
      <div class="kpi" id="m-cfr"><div class="l">Change failures</div><div class="v" data-cfr={cf?.rate ?? ''}>{#if !cf}{FCF?.state === 'loading' || FP?.state === 'loading' ? '…' : U}{:else if cf.rate == null}{NO_DATA}{:else}<FactFig f={FCF!} bare />{/if}</div><div class="s">{#if !FCF}{POOL}{:else if cf && cf.of}of <FactFig f={FP!} /> failed or rolled back{envWords} · <a href={runsHref({ window: w, metric: 'changeFailures', group: 'chain-end', svc: p.get('svc') || '' })}>see which</a>{:else if cf}no promotion {windowWords(w)}{:else}<FactFig f={FCF} /> of <FactFig f={FP!} />{/if}</div></div>
      <div class="kpi" id="m-stop"><div class="l">Changes stopped</div><div class="v">{#if FB && (FB.state === 'known' || FB.state === 'loading')}<span {...figAttrs('metric.blocked')} data-fig-value={FB.state === 'known' ? FB.total : undefined}><FactFig f={FB} bare /></span>{:else}{U}{/if}</div><div class="s">{#if FCP}before they reached <FactFig f={FCP} />{/if}{#if FB?.state === 'known' && FB.total} · <a data-stop-drill href={runsHref({ window: w, metric: 'blocked', svc: p.get('svc') || '' })}>see which</a>{/if}{#if !T && !FB}Pacto read no gate verdict{/if}</div></div>
      <div class="kpi" id="m-prom"><div class="l">Promotions</div><div class="v">{#if FP && (FP.state === 'known' || FP.state === 'loading')}<b data-promoted={FP.state === 'known' ? FP.total : FP.state} {...figAttrs('metric.promotions')} data-fig-value={FP.state === 'known' ? FP.total : undefined}><FactFig f={FP} bare /></b>{:else}{U}{/if}</div><div class="s">{#if !FP}{POOL}{:else}{windowWords(w)}{envWords}{#if FP.state === 'known' && FP.total} · <a href={runsHref({ window: w, metric: 'promotions', group: 'chain-end', svc: p.get('svc') || '' })}>see which</a>{/if}{/if}</div></div>
    </div>
    <div class="grid g2 mgrid">
      <Fig fig="metric.leadTime metric.promotions" question="How long does a change take to reach prod?" answer={ttpAns}>
        {#if promoted !== 0 && ttpPts.some((x) => x != null)}<LineChart id="ttp" series={[{ name: 'Lead time to production', col: 'var(--c-accent)', pts: ttpPts, end: ttpS != null ? hours(ttpS) : null }]} {labels} yfmt={(v) => v + ' h'} />{:else}<p class="empty">No promotion reached prod with a publish record in this window, so there is no time to prod to draw.</p>{/if}
      </Fig>
      <Fig fig="metric.changes metric.clear metric.blocked metric.unverified" question="Each change by its newest gate verdict" answer={!wsum ? said(FCH) : wsum.t ? `Each bar is one ${bucketUnit(B)} of changes by verdict, and opens its run records.` : 'Pacto read zero changes in this window.'}>
        {#if wsum}<Legend cls="legend2" total={wsum.t} unit="change" fact="metric.changes" items={[['ok', 'Clear', FCL!], ['unknown', 'Unverified', FUV!], ['err', 'Blocked', FB!]] as const} key={(x) => x[0]}>{#snippet sample(x)}<i class="sw s-{x[0]}"></i>{/snippet}{#snippet label(x)}{x[1]} <b data-legend-n><FactFig f={x[2]} bare /></b>{/snippet}</Legend>{/if}
        {#if FUK?.state === 'known' && FUK.total}<p class="more" data-env-unknown {...figAttrs('metric.changes', ENV_UNKNOWN)}><FactFig f={FUK} /> of them name no environment: they count under environment unknown</p>{/if}
        <div class="lc-w" bind:clientWidth={vcw}><svg class="fig" viewBox="0 0 {VW} {VH}" width={VW} height={VH} style="display:block;max-inline-size:100%" role="group" aria-label="Changes per bucket by newest gate verdict, {windowWords(w)}; each bar opens its run records"><defs><pattern id="hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="6" height="6" fill="var(--c-surface)" /><line x1="0" y1="0" x2="0" y2="6" stroke="var(--c-neutral)" stroke-width="3" /></pattern></defs>{#each G.ticks as t (t)}<line x1={VL} x2={VW - VR} y1={G.vy(t)} y2={G.vy(t)} stroke="var(--c-border)" /><text x={VL - 6} y={G.vy(t) + 4} text-anchor="end" font-size="11" fill="var(--c-text-3)">{t}</text>{/each}{#each W.wk as x (x.i)}{#if isK(x)}{#each KS as [k, fill, lab, vd], j (k)}{@const base = KS.slice(0, j).reduce((a, [kk]) => a + x[kk], 0)}{@const h = (x[k] / G.vmax) * (VH - VB - 10)}{#if x[k]}<a href={runsHref({ window: w, week: x.i, verdict: vd })} aria-label="{W.labels[x.i]}: {lab} {x[k]}, open the run records"><rect x={G.bx(x.i)} y={G.vy(base + x[k]) + 1} width={G.bw} height={Math.max(0, h - 2)} {fill} stroke={k === 'u' ? 'var(--c-neutral)' : undefined} stroke-width={k === 'u' ? 1 : undefined} rx={k === 'b' ? 3 : 0} class="vbar"><title>{W.labels[x.i]}: {lab} {x[k]} of {x.t}. Open the run records</title></rect></a>{/if}{/each}{:else}<g data-bucket-unknown={x.state}><rect x={G.bx(x.i)} y={VH - VB - 22} width={G.bw} height={20} fill="none" stroke="var(--c-neutral)" stroke-dasharray="3 3" /><text x={G.bx(x.i) + G.bw / 2} y={VH - VB - 8} text-anchor="middle" font-size="11" fill="var(--c-text-2)">{x.state === 'loading' ? '…' : '?'}</text><title>{W.labels[x.i]}: {x.state === 'loading' ? 'still reading its verdicts' : 'its verdicts are unknown'}</title></g>{/if}{#if G.tick(x.i)}<text x={G.bx(x.i) + G.bw / 2} y={VH - 8} text-anchor="middle" font-size="11" fill="var(--c-text-3)">{W.labels[x.i]}</text>{/if}{/each}{#if lastK}{@const l = lastK}{@const lx = G.bx(W.wk.length - 1) + G.bw + 6}<text x={lx} y={G.vy(l.c / 2) + 4} font-size="11" fill="var(--c-text-2)">Clear</text><text x={lx} y={G.vy(l.c + l.u / 2) + 4} font-size="11" fill="var(--c-text-2)">Unverified</text><text x={lx} y={G.vy(l.t) - 2} font-size="11" fill="var(--c-text-2)">Blocked</text>{/if}</svg></div>
      </Fig>
      <Fig fig="metric.breakingByService metric.breaking" question="Which services had the most breaking changes caught?" answer="The services with the most, {windowWords(w)}. Select one to follow it.">
        <FactList k="metric.breakingByService" at={vsc} per={8} page="mbsp" label="the services whose breaking changes Pacto caught" tag="div" cls="">{#snippet list(rows)}{@const xs = rows.map(countedRow)}{@const tmax = Math.max(1, ...xs.flatMap((x) => (x.n == null ? [] : [x.n])))}<ol class="bars hb">{#each xs as x (x.id)}<li data-ent="svc:{x.id}"><a href={detailHref('svc', x.id)}><bdi>{x.id}</bdi></a><span class="bar">{#if x.n != null}<i style="inline-size:{(x.n / tmax) * 100}%"></i>{/if}</span><span class="v">{x.n ?? 'unknown'}</span></li>{/each}</ol>{/snippet}{#snippet none()}<p class="empty">No breaking change caught in the last {w} days.</p>{/snippet}</FactList>
      </Fig>
      <Fig fig="match complete" question="Is the fleet getting easier to check?" answer={covAns}>
        {#if hasLine}<div class="legend2"><span><span class="ln solid" style="--bd:var(--c-accent)"></span>Match</span>{' '}<span><span class="ln dash" style="--bd:var(--c-text-2)"></span>Completeness</span></div><LineChart series={[{ name: 'Match', col: 'var(--c-accent)', pts: mPts }, { name: 'Completeness', col: 'var(--c-text-2)', dash: true, pts: cPts }]} {labels} />{:else}<p class="empty">No coverage record in this window, so there is no match or completeness over time to draw.</p>{/if}
      </Fig>
      <Fig fig="metric.leadTime" question="How long from publish to promotion?" answer="Dot at the median, line to the 90th percentile, in hours.">
        {#if envs.length}<div class="dl">{#each envs as e (e.environment)}{@const p50 = e.leadTime.p50Seconds!}{@const p90 = e.leadTime.p90Seconds!}<div class="dlr" data-ent="cl:{e.environment}"><span>{e.environment}</span><span class="dlt" title="{e.environment}: median {hours(p50)} h, 90th percentile {hours(p90)} h"><i class="ln2" style="left:{(p50 / emax) * 100}%;width:{((p90 - p50) / emax) * 100}%"></i><i class="dot2" style="left:{(p50 / emax) * 100}%"></i></span><span class="more">{hours(p50)} h · {hours(p90)} h</span></div>{/each}<div class="dlr ax"><span></span><span class="dlt axis"><b style="left:0">0{'\u00a0'}h</b><b style="left:50%">{hours(emax / 2)}{'\u00a0'}h</b><b style="left:100%">{hours(emax)}{'\u00a0'}h</b></span><span></span></div></div>{:else}<p class="empty">No promotion joined a publish record in this window, so there is no lead time to draw.</p>{/if}
      </Fig>
      <Fig fig="metric.blocked metric.unverified" question="Changes stopped before they reached consumers" answer={FB?.state === 'known' ? `The weeks with a stop ${windowWords(w)}, each opening the changes it stopped; Changes stopped above counts them.` : FB?.state === 'loading' ? 'Reading the changes stopped…' : 'Unknown: Pacto read no gate verdict.'}>
        {#if stopWk.length}<ol class="bars hb">{#each stopWk as x (x.i)}{#if isK(x)}<li><a href={runsHref({ window: w, week: x.i, verdict: 'blocked' })}>{W.labels[x.i]}</a><span class="bar"><i style="inline-size:{(x.b / bmax) * 100}%"></i></span><span class="v">{x.b}</span></li>{:else}<li data-bucket-unknown={x.state}><span>{W.labels[x.i]}</span><span class="bar"></span><span class="v">{x.state === 'loading' ? '…' : 'unknown'}</span></li>{/if}{/each}</ol>{:else}<p class="empty">No change was stopped in the last {w} days.</p>{/if}
        {#if FUV?.state === 'known' && FUV.total}<p class="more" data-cant="1" {...figAttrs('metric.unverified')}>Couldn't check <FactFig f={FUV} bare />: <a href={runsHref({ window: w, verdict: 'unverified' })}>see which</a></p>{/if}
      </Fig>
    </div>
    <Tv><Table cols={colsOf(W)} rows={W.wk} label="Verdicts per {W.unit}" /></Tv>
  {/if}
  {#if figs}<HomeFigs map={figs.map} by={figs.by} {stats} {labels} focus={p.get('fig') ?? ''} />{/if}
  <Cli s="pacto stats --since {windowSince(windowOf(w))}" mcp="pacto_stats" />
{/if}
