<script lang="ts">
  // The mockup's viewRuns(): the signed run records behind one Metrics figure, on get-stats-records. The server pages
  // and filters (a verdict, a bucket of the window); ?run= opens one record in the drawer.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import PagedList from './PagedList.svelte';
  import Sw from './Sw.svelte';
  import Copyable from './Copyable.svelte';
  import { plural, withQ, pathOf, detailHref } from '../../kit/kit.ts';
  import { RUN_PER } from '../../data/api/ops.ts';
  import { verdictTone, type StatsRecords, type RunRecord } from './ops.ts';
  import type { Route } from '../../router.ts';

  let { runs, metric, weekLabel, route }: { runs: StatsRecords | null; metric: string; weekLabel: string; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, p: Record<string, string>) => withQ(b, p); });
  const p = $derived(route.query);
  const R = $derived((runs?.items ?? []).map((x) => x.record));
  const one = $derived(p.get('run') ? R.find((r) => r.id === p.get('run')) ?? null : null);
  const verdict = (r: RunRecord) => r.gate?.verdict || '';
  const consumers = (r: RunRecord) => { const c = r.consumers; return c ? c.compatible + c.incompatible + c.blocking + c.unclassified + c.unknown : null; };
  const runName = (r: RunRecord) => `${r.type || r.kind} ${r.service} ${r.newRevision || r.version}`;
  const sub = (r: RunRecord) => [consumers(r) == null ? 'consumers unknown' : plural(consumers(r)!, 'consumer'), r.coverage ? `coverage ${r.coverage.completeness}` : '', r.heldFor ? 'held ' + r.heldFor : ''].filter(Boolean).join(' · ');
  const cols: Col<RunRecord & { _muted?: boolean }>[] = [{ l: 'Run', w: '30%', v: runName }, { l: 'Verdict', w: '15%', v: (r) => verdict(r) || 'Unknown' }, { l: 'Outcome', w: '15%', v: (r) => r.outcome || 'Unknown' }, { l: 'When', w: '20%', v: (r) => r.recordedAt.slice(0, 16).replace('T', ' ') }, { l: 'Consumers', w: '10%', num: true, v: (r) => consumers(r) ?? 'Unknown' }];
  const close = $derived(wq(pathOf(), { run: '' }));
</script>

<Crumb parts={[['Metrics', '#/metrics'], ['Run records']]} /><PageHeader title="Run records" n={runs ? plural(runs.total, 'record') : ''} asOf={runs?.asOf} purpose="What Pacto caught, over time." />
<div class="hchips"><a class="fchip" href={wq(pathOf(), { verdict: '', metric: '' })}>{metric} ×</a>{#if weekLabel}<a class="fchip" href={wq(pathOf(), { week: '' })}>{weekLabel} ×</a>{/if}</div>
{#if !runs}
  <div class="empty" role="status"><b>Run records are unknown</b>This Pacto reads no run records repository.</div>
{:else}
  {#snippet row(r: RunRecord)}<li><span class="k"><a href={wq(pathOf(), { run: r.id })}>{runName(r)}</a></span><span><Sw status={verdictTone(verdict(r))} word={verdict(r) || 'unknown'} /></span><span>{r.outcome || 'outcome unknown'} · {r.actorClass || 'actor unknown'}</span><span class="more">{r.recordedAt.slice(0, 16).replace('T', ' ')}</span><span class="sub">{sub(r)}{#if r.images?.[0]} · <Copyable full={r.images[0]} shown="image" />{:else if r.to} · <Copyable full={r.to} shown="artifact" />{/if}{#if r.ciRunUrl} · <Copyable full={r.ciRunUrl} shown="CI run" />{/if}</span></li>{/snippet}
  <Fig question="Which runs make up this figure?" answer="Each record is signed by the recorder: what ran, the gate verdict, the consumers it judged and the images it shipped.">
    {#if R.length}<PagedList items={R} {row} key="rrp" per={RUN_PER} total={runs.total} label="run records" />{:else}<p class="empty">No run record makes up this figure.</p>{/if}
  </Fig>
  <Tv n="{R.length} rows"><Table {cols} rows={R} label="Run records" page={+(p.get('page') || 1)} /></Tv>
  {#if one}
    <div class="drawer-bg" data-close={close}></div><div class="drawer" role="dialog" aria-modal="true" aria-label="Run record {one.id}"><header><h2>Run record {one.id}</h2><a class="icon-btn" href={close} aria-label="Close">✕</a></header><div class="body"><dl class="kvg"><dt>kind</dt><dd>{one.type || one.kind}</dd><dt>service</dt><dd><a href={detailHref('svc', one.service)}>{one.service}</a></dd>{#if one.newRevision}<dt>revision</dt><dd><a href="#/services/{encodeURIComponent(one.service)}/v/{encodeURIComponent(one.newRevision)}">{one.newRevision}</a></dd>{/if}<dt>outcome</dt><dd>{one.outcome || 'Unknown'}</dd><dt>gate verdict</dt><dd><Sw status={verdictTone(verdict(one))} word={verdict(one) || 'unknown'} /></dd><dt>classification</dt><dd>{one.classification || 'Unknown'}</dd><dt>consumers judged</dt><dd>{consumers(one) ?? 'Unknown'}</dd>{#if one.images?.length}<dt>images</dt><dd>{#each one.images as i (i)}<Copyable full={i} />{/each}</dd>{/if}{#if one.ciRunUrl}<dt>CI run</dt><dd><Copyable full={one.ciRunUrl} /></dd>{/if}<dt>actor</dt><dd>{one.actorClass || 'Unknown'}{one.delegated ? ', delegated' : ''}</dd><dt>coverage</dt><dd>{one.coverage?.completeness || 'Unknown'}</dd><dt>signature</dt><dd><Sw status="unknown" word={runs.provenance} /></dd></dl></div><footer><a class="btn" href={close}>Close</a></footer></div>
  {/if}
{/if}
