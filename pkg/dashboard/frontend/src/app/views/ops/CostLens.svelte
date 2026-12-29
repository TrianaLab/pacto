<script lang="ts">
  import { isOwnerKey, ownerName } from '../../../lib/team.ts';
  import Empty from '../../kit/Empty.svelte';
  import { figAttrs } from '../../data/figures.ts';
import { costSourceRead } from '../../data/facts.ts';
  import { COST_BY, costBy, costMonthSaid, type Cost, keyName } from '../../data/ax/reads.ts';
  // costLens(): who spends what, one group per currency, from the OpenCost sources (fleet-cost). Pacto never
  // converts or adds two currencies, and a figure no source reports is Unknown, never 0. The window is the address's (7,
  // 30 or 90 days); a source reports one figure per window, so spending over time is unknown.
  import Fig from '../../kit/Fig.svelte';
  import LoadError from '../../kit/LoadError.svelte';
  import { failureOf } from '../../data/errors.ts';
  import Cli from '../../kit/Cli.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { costSpec, promptOf } from '../../kit/prompts.ts';
  import { plural, withQ, pathOf, asOfText, money } from '../../kit/kit.ts';
  import { scope, showTeams } from '../../kit/scope.ts';
  import type { Route } from '../../router.ts';

  let { cost, route }: { cost: Cost | null; route: Route } = $props();
  const own = $derived((void route, showTeams()));
  const group = $derived(costBy(route.query.get('by'), scope.teams.length)[0]);
  const read = $derived((cost?.sources ?? []).filter(costSourceRead));
  const curs = $derived([...new Set((cost?.sources ?? []).flatMap((s) => s.currencies ?? []))]);
  const win = $derived([...new Set([cost?.window, ...read.map((s) => s.window)].map((w) => (w || '').replace(/^(\d+)d$/, (_, n) => (n === '1' ? 'day' : `${n} days`))).filter(Boolean))].join(' and ') || 'window the sources report');
  const asOf = $derived(asOfText(cost?.meta?.asOf));
  // one currency's amount of a server sum (the server sums every row, idle and unallocated spend per currency): a sum
  // that lists no row in that currency spent none in it
  const sum = (xs: readonly { currency: string; amount: number }[] | null | undefined, cur: string) => { const row = xs?.find((x) => x.currency === cur); return row ? row.amount : 0; };
  const srcOf = (cur: string) => (cost?.sources ?? []).filter((s) => s.currencies?.includes(cur)).map((s) => s.id.replace(/^opencost:/, '')).join(' and ');
  // per currency: the rows in that currency, the allocated total and the idle and unallocated shares of everything read
  const G = $derived(curs.map((cur) => {
    const rows = (cost?.items ?? []).map((r) => ({ key: r.key, unknown: !!r.unknown, x: sum(r.amounts, cur) })).filter((r) => r.x > 0).sort((a, b) => b.x - a.x);
    const tot = sum(cost?.allocated, cur), idle = sum(cost?.idle, cur), unal = group === 'team' || group === 'service' ? sum(cost?.unattributed, cur) : 0;
    const all = tot + idle + unal;
    return { cur, tot, idle, unal, all, top: rows.slice(0, 10), mx: rows[0]?.x || 1, src: srcOf(cur) };
  }));
  const pct = (x: number, all: number) => (all ? Math.round((x / all) * 100) + '%' : 'Unknown');
  const each = (f: (g: (typeof G)[number]) => string) => G.map(f).join(' · ');
  // a service key names its domain before the name (registry.pacto.demo%2Fstory/payments): the row reads the name
  const label = (k: string, unknown: boolean) => (unknown ? `(no ${group === 'team' ? 'owner' : group})` : group === 'service' ? keyName(k.replace(/^service:/, '')) : (isOwnerKey(k) ? ownerName(k) : k.replace(/^service:/, '')));
  const apiBy = $derived(COST_BY.find(([m]) => m === group)![1]);
</script>

<!-- the cost lens is Metrics' (cost's one home): its amounts and shares are Metrics' figures here -->
<div data-fig-home="metric">

<!-- R5-13 (RC60): a read that failed says so with Try again; it never claims Pacto reads no OpenCost source -->
{#if cost === null}<LoadError f={failureOf(new Error('Pacto could not read the cost, so who spends what is unknown'))} retry={() => window.dispatchEvent(new CustomEvent('pacto:refresh', { detail: { host: true } }))} data-cost-failed="1" />
{:else if !(cost.sources ?? []).length}
  <Empty title="No cost source" why="This Pacto reads no OpenCost source, so it shows no cost figure, never 0. Connect OpenCost as a data source and this lens shows who spends what, in the currency each source reports." act={{ label: 'Connect a data source', href: '#/sources/connect?step=1' }} />
{:else if !curs.length}
  <!-- the sources answered and report no spend for the teams shown: none read, which is not unknown -->
  <Empty title="No spend reported for" name={own.join(', ') || 'what you show'} why="The OpenCost sources Pacto reads ({(cost.sources ?? []).map((s) => s.id.replace(/^opencost:/, '')).join(' and ')}) report no spend for {own.join(', ') || 'it'} over the last {win}." act={{ label: 'Show everything', href: withQ(pathOf(), { show: 'all' }) }} />
{:else}
  <div class="kpis">
    <div class="kpi"><div class="l">Allocated in the clusters</div><div class="v cost-v">{#each G as g, i (g.cur)}{#if i}<br />{/if}<span data-cur={g.cur}>{money(g.tot, g.cur)}</span>{/each}</div><div class="s">last {win} · {G.length > 1 ? 'one figure per currency, never summed · ' : ''}from OpenCost · as of {asOf}</div></div>
    <div class="kpi"><div class="l">Idle</div><div class="v">{each((g) => pct(g.idle, g.all))}</div><div class="s">{each((g) => money(g.idle, g.cur))} requested, not used · from OpenCost{asOf ? ` · as of ${asOf}` : ''}</div></div>
    <div class="kpi"><div class="l">Unallocated</div><div class="v">{group === 'team' || group === 'service' ? each((g) => pct(g.unal, g.all)) : 'Unknown'}</div><div class="s">{group === 'team' || group === 'service' ? `${each((g) => money(g.unal, g.cur))} on workloads without a Pacto service label · from OpenCost${asOf ? ` · as of ${asOf}` : ''}` : 'grouped by team or service only'}</div></div>
    <div class="kpi"><div class="l">Managed services</div><div class="v">{cost.managed === 'unknown' ? 'Unknown' : cost.managed}</div><div class="s">{#if cost.managed === 'unknown'}no cloud billing export is read; <a href="#/settings">configure Cloud costs</a>{:else}from the cloud bill{/if}</div></div>
  </div>
  {#if costMonthSaid(route.query.get('window'))}<p class="more" data-cost-month>{costMonthSaid(route.query.get('window'))}</p>{/if}
  <div class="grid g2 cost-cur">
    <div>{#each G as g, gi (g.cur)}
      <Fig question="Who spends what in {g.cur}, by {group}?" answer="The largest, last {win}, from OpenCost on {g.src} · as of {asOf}.">
        {#if !gi}<div class="bar cost-by"><span class="seg" role="group" aria-label="Group cost by">{#each COST_BY as [k] (k)}<a class="segb" href={withQ(pathOf(), { by: k })} aria-current={group === k ? 'true' : undefined}>{k[0].toUpperCase() + k.slice(1)}</a>{/each}</span></div>{/if}
        <ol class="bars hb cost-bars" data-cur={g.cur}>{#each g.top as r (r.key)}<li><span class="t1"><bdi>{label(r.key, r.unknown)}</bdi></span><span class="hb-b"><span style="inline-size:{Math.max(2, (r.x / g.mx) * 100)}%"></span></span><span class="r">{money(r.x, g.cur)} <span class="visually-hidden">from OpenCost on {g.src} · as of {asOf}</span></span></li>{/each}</ol>
      </Fig>
    {/each}</div>
    <!-- one trend answer for every currency: each source reports one window, so spending over time is unknown once, not per currency -->
    <Fig question="Is spending going up?" answer="Each OpenCost source reports one window of spend.">
      <Empty title="No spending over time" why="OpenCost on {G.map((g) => g.src).join(' and ')} reports the last {win} as one figure, with no figure per day or week." act={{ label: 'See its data source', href: '#/sources' }} />
    </Fig>
  </div>
  <Cli s="pacto fleet cost --by {apiBy} --window {cost.window}{own.map((o) => ' --owner ' + o).join('')}" mcp="pacto_fleet_cost" />
  <div class="actions"><AgentPrompt spec={promptOf(costSpec(`the fleet by ${group}`, `from OpenCost on ${G.map((g) => g.src).join(' and ')} · as of ${asOf}`, `pacto fleet cost --by ${apiBy} --window ${cost.window}${own.map((o) => ' --owner ' + o).join('')}`, `pacto_fleet_cost {by: ${apiBy}, window: ${cost.window}${own.length ? `, owner: ${JSON.stringify(own)}` : ''}}`))} /></div>
{/if}
</div>
