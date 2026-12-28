<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  import { joinParts } from '../../../lib/format.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { metricFact } from '../../data/facts.registry.ts';
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { RUN_PER, METRICS, ageWords, windowWords } from '../../data/ax/reads.ts';
  // viewRuns(): the signed run records behind one Metrics figure, on get-stats-records. The server pages
  // and filters (a verdict, a bucket of the window); ?run= opens one record in the drawer.
  import PageHeader from '../../PageHeader.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import { plural, withQ, pathOf, detailHref, pageParam, short, localStamp } from '../../kit/kit.ts';
  import { metricLabel, chipsOf, recordsHeader, runEnvWord, runGateWord, runOutcomeWord, runValueWord } from '../../data/metrics.ts';
  import { recordHref } from '../../data/ax/events.ts';
  import { verdictTone, type StatsRecords, type RunRecord } from './ops.ts';
  import type { Route } from '../../router.ts';

  let { runs, metric, weekLabel, route }: { runs: StatsRecords | null; metric: string; weekLabel: string; route: Route; unknown?: string } = $props();
  const wq = $derived.by(() => { void route; return (b: string, p: Record<string, string>) => withQ(b, p); });
  const p = $derived(route.query);
  const R = $derived((runs?.items ?? []).map((x) => x.record));
  // R7-03: each row shows the value it adds to its figure (behind lead time, its own lead time)
  const valueOf = $derived(new Map((runs?.items ?? []).map((x) => [x.record.id, runValueWord(x, metric)])));
  const one = $derived(p.get('run') ? R.find((r) => r.id === p.get('run')) ?? null : null);
  const verdict = (r: RunRecord) => r.gate?.verdict || '';
  const consumers = (r: RunRecord) => { const c = r.consumers; return c ? c.compatible + c.incompatible + c.blocking + c.unclassified + c.unknown : null; };
  // a revision that is a bundle digest shows its first 12 hex digits, as the short revisions; the title keeps it whole
  const rev = (r: RunRecord) => short(r.newRevision || '');
  // the kind and the service; the short revision beside it is Code, never copy
  const runLabel = (r: RunRecord) => [r.type || r.kind, r.service].filter(Boolean).join(' ');
  const runName = (r: RunRecord) => [runLabel(r), rev(r)].filter(Boolean).join(' · ');
  // the classification in the server's words (pkg/facts States change.classification)
  const words = (x?: string) => wordOf('change.classification', x, x || 'Unknown');
  const actor = (r: RunRecord) => (r.actorClass ? ` · ${r.actorClass}${r.delegated ? ', delegated' : ''}` : '');
  const sub = (r: RunRecord) => joinParts([consumers(r) == null ? 'consumers unknown' : plural(consumers(r)!, 'consumer'), r.coverage ? `coverage ${r.coverage.completeness}` : '', r.heldFor ? 'waited ' + ageWords(r.heldFor) : '']);
  const total = $derived(runs?.total ?? 0);
  // R6-06 (RC13): the records carry the window and the object of the figure they make up, as chips, and a header that says
  // the same count the figure's tile says (data/metrics.ts)
  const win = $derived(p.get('window') || '90');
  const obj = $derived({ service: p.get('svc') || '', env: p.get('env') || '', services: p.get('svcs')?.split(',').filter(Boolean) ?? null, domain: p.get('dom') || '', cluster: p.get('clu') || '', box: p.get('box') || '' });
  const chips = $derived([...chipsOf(obj, win, p.get('show') === 'all' || !p.get('show') ? '' : p.get('show')!, p.get('envs') ? p.get('envs')!.split(',') : runs?.environments ?? []), ...(obj.service || obj.services?.length || obj.domain || obj.cluster ? [] : ['every service you see'])]);
  const header = $derived(runs && METRICS.includes(metric as never) ? recordsHeader(metric as never, total, chips, runs.leadTime) : '');
  const page = $derived(pageParam('rrp', Infinity, p));
  const cols: Col<RunRecord & { _muted?: boolean }>[] = [{ l: 'Run', w: '25%', v: runName }, { l: 'Environment', w: '10%', v: runEnvWord }, { l: 'Verdict', w: '15%', v: (r) => (r.gate ? verdict(r) || 'Unknown' : runGateWord(r)) }, { l: 'Outcome', w: '15%', v: (r) => runOutcomeWord(r, metric) }, { l: 'When', w: '20%', v: (r) => localStamp(r.recordedAt) }, { l: 'Consumers', w: '10%', num: true, v: (r) => consumers(r) ?? 'Unknown' }];
  const close = $derived(wq(pathOf(), { run: '' }));
</script>

<!-- the way back keeps the window and the Showing the figure was read in (unified audit round 1, U14) -->
<Crumb parts={[['Metrics', wq('#/metrics', { window: p.get('window') || '', show: p.get('show') || '' })], ['Run records']]} /><PageHeader title="Run records" n={runs ? plural(runs.total, 'record') : ''} asOf={runs?.asOf} purpose="Every run Pacto recorded, over time." />
<!-- R4-10 (RC13): the figure the records make up is always shown and chosen in one control, the bare page's default too
     (it was silently "changes checked" beside a lead-time list of another size) -->
<div class="hchips"><label class="fld inline" data-runs-metric><span>Records of</span><select value={metric} onchange={(e) => (location.hash = wq(pathOf(), { metric: e.currentTarget.value, verdict: '', rrp: '' }))}>{#each METRICS as m (m)}<option value={m}>{metricLabel(m!)}</option>{/each}</select></label>{#each chips as c (c)}<span class="fchip" data-runs-chip>{c}</span>{/each}{#if weekLabel}<a class="fchip" href={wq(pathOf(), { week: '', rrp: '' })}>{weekLabel} ×</a>{/if}</div>
{#if header}<p class="lead" data-runs-header {...(metricFact(metric) ? figAttrs(metricFact(metric)!, p.get('envs') || obj.env || obj.service) : {})} data-fig-value={runs?.leadTime && metric === 'leadTime' ? runs.leadTime.joined : total}>{header}</p>{/if}
{#if !runs}
  <Empty title="Run records are unknown" why="This Pacto reads no run records repository: set --stats-registry to read the records your CI signs." act={{ label: 'See the data sources', href: hrefFor('/sources') }} />
{:else}
  {#snippet row(r: RunRecord)}<li><span class="k"><a href={wq(pathOf(), { run: r.id })} title={r.newRevision || undefined}>{runLabel(r)}{#if r.newRevision}{' · '}<code class="mono">{rev(r)}</code>{/if}</a></span><span>{#if r.gate}<Sw status={verdictTone(verdict(r))} word={verdict(r) || 'unknown'} />{:else}<span class="more">{runGateWord(r)}</span>{/if}</span><span>{runOutcomeWord(r, metric)}{#if r.environment}{' in '}<span data-run-env>{r.environment}</span>{/if}{actor(r)}{#if valueOf.get(r.id)}{' · '}<b data-run-value>{valueOf.get(r.id)}</b>{/if}</span><span class="more">{localStamp(r.recordedAt)} · <a href={recordHref(r.id)} data-run-audit>its Audit record</a></span><span class="sub">{sub(r)}{#if r.images?.[0]}{' · '}<Copyable full={r.images[0]} shown="image" />{:else if r.to}{' · '}<Copyable full={r.to} shown="artifact" />{:else if /^sha256:/.test(r.newRevision || '')}{' · '}<Copyable full={r.newRevision!} shown="revision" />{/if}{#if r.ciRunUrl}{' · '}<Copyable full={r.ciRunUrl} shown="CI run" />{/if}</span></li>{/snippet}
  <Fig question="Which runs make up this figure?" answer="Each record is signed by the recorder: what ran, the gate verdict, the consumers it judged and the images it shipped.">
    {#if R.length}<PagedList items={R} {row} key="rrp" per={RUN_PER} total={runs.total} label="run records" />{:else}<!-- R14-13 (RC60): the empty state offers the wider window it names, never "widen the window" with no control --><Empty title="No run record makes up this figure" why={`The figure counts 0 ${windowWords(win)} in this scope.${win === '90' ? ' 90 days is the widest window Metrics offer.' : ' A wider window may hold older records.'}`} act={win === '90' ? null : { label: 'Show the last 90 days', href: wq(pathOf(), { window: '90', page: '' }) }} />{/if}
  </Fig>
  <Tv><Table {cols} rows={R} label="Run records" {total} {page} pageKey="rrp" per={RUN_PER} /></Tv>
  {#if one}
    <Drawer title={runLabel(one)} closeHref={close} hint={one.id}><dl class="kvg"><dt>kind</dt><dd>{one.type || one.kind}</dd><dt>service</dt><dd><a href={detailHref('svc', one.service)}>{one.service}</a></dd>{#if one.newRevision}<dt>revision</dt><dd><a href="#/services/{encodeURIComponent(one.service)}/v/{encodeURIComponent(one.newRevision)}" title={one.newRevision}><code class="mono">{rev(one)}</code></a></dd>{/if}<dt>environment</dt><dd data-run-env>{runEnvWord(one)}</dd><dt>outcome</dt><dd>{runOutcomeWord(one, metric)}</dd><dt>record</dt><dd><a href={recordHref(one.id)} data-run-audit>Open its Audit record</a></dd><dt>gate verdict</dt><dd>{#if one.gate}<Sw status={verdictTone(verdict(one))} word={verdict(one) || 'unknown'} />{:else}<span data-run-gates>{runGateWord(one)}</span>{/if}</dd><dt>classification</dt><dd>{words(one.classification)}</dd><dt>consumers judged</dt><dd>{consumers(one) ?? 'Unknown'}</dd>{#if one.images?.length}<dt>images</dt><dd>{#each one.images as i (i)}<Copyable full={i} />{/each}</dd>{/if}{#if one.ciRunUrl}<dt>CI run</dt><dd><Copyable full={one.ciRunUrl} /></dd>{/if}<dt>actor</dt><dd>{one.actorClass || 'Unknown'}{one.delegated ? ', delegated' : ''}</dd><dt>coverage</dt><dd>{one.coverage?.completeness || 'Unknown'}</dd><dt>signature</dt><dd><Sw status="unknown" word={runs.provenance} /></dd></dl>{#snippet foot()}<a class="btn" href={close}>Close</a>{/snippet}</Drawer>
  {/if}
{/if}
