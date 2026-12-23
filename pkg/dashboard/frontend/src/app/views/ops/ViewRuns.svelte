<script lang="ts">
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
  import { RUN_PER } from '../../data/api/ops.ts';
  import { ageWords } from '../../data/api/vulns.ts';
  import { verdictTone, type StatsRecords, type RunRecord } from './ops.ts';
  import type { Route } from '../../router.ts';

  import { words as inWords } from '../../data/refusal.ts'; // a metric key reads in words: leadTime is lead time (flow audit B6)
  let { runs, metric, weekLabel, route }: { runs: StatsRecords | null; metric: string; weekLabel: string; route: Route; unknown?: string } = $props();
  const wq = $derived.by(() => { void route; return (b: string, p: Record<string, string>) => withQ(b, p); });
  const p = $derived(route.query);
  const R = $derived((runs?.items ?? []).map((x) => x.record));
  const one = $derived(p.get('run') ? R.find((r) => r.id === p.get('run')) ?? null : null);
  const verdict = (r: RunRecord) => r.gate?.verdict || '';
  const consumers = (r: RunRecord) => { const c = r.consumers; return c ? c.compatible + c.incompatible + c.blocking + c.unclassified + c.unknown : null; };
  // a revision that is a bundle digest shows its first 12 hex digits, as the short revisions; the title keeps it whole
  const rev = (r: RunRecord) => short(r.newRevision || '');
  // the kind and the service; the short revision beside it is Code, never copy
  const runLabel = (r: RunRecord) => [r.type || r.kind, r.service].filter(Boolean).join(' ');
  const runName = (r: RunRecord) => [runLabel(r), rev(r)].filter(Boolean).join(' · ');
  // the classification enum in words: NON_BREAKING reads non-breaking
  const words = (x?: string) => (x ? x.toLowerCase().replace(/_/g, '-') : 'Unknown');
  const actor = (r: RunRecord) => (r.actorClass ? ` · ${r.actorClass}${r.delegated ? ', delegated' : ''}` : '');
  const sub = (r: RunRecord) => [consumers(r) == null ? 'consumers unknown' : plural(consumers(r)!, 'consumer'), r.coverage ? `coverage ${r.coverage.completeness}` : '', r.heldFor ? 'held ' + ageWords(r.heldFor) : ''].filter(Boolean).join(' · ');
  // the filter the page shows: the verdict or metric the address names; a bare page lists every change and has no chip
  const filt = $derived(p.get('verdict') || p.get('metric') ? metric : '');
  const total = $derived(runs?.total ?? 0);
  const page = $derived(pageParam('rrp', Infinity, p));
  const cols: Col<RunRecord & { _muted?: boolean }>[] = [{ l: 'Run', w: '30%', v: runName }, { l: 'Verdict', w: '15%', v: (r) => (r.gate ? verdict(r) || 'Unknown' : 'no gate verdict') }, { l: 'Outcome', w: '15%', v: (r) => r.outcome || 'Unknown' }, { l: 'When', w: '20%', v: (r) => localStamp(r.recordedAt) }, { l: 'Consumers', w: '10%', num: true, v: (r) => consumers(r) ?? 'Unknown' }];
  const close = $derived(wq(pathOf(), { run: '' }));
</script>

<!-- the way back keeps the window and the Showing the figure was read in (unified audit round 1, U14) -->
<Crumb parts={[['Metrics', wq('#/metrics', { window: p.get('window') || '', show: p.get('show') || '' })], ['Run records']]} /><PageHeader title="Run records" n={runs ? plural(runs.total, 'record') : ''} asOf={runs?.asOf} purpose="What Pacto caught, over time." />
<!-- R4-17 (RC52): the default is a visible filter (every change), and a figure the address names that Pacto does not know is
     said once, by RenderView's notice (the page's values), never here a second time -->
<div class="hchips">{#if filt}<a class="fchip" href={wq(pathOf(), { verdict: '', metric: '', rrp: '' })}>{inWords(filt)} ×</a>{:else}<span class="fchip" data-default-filter>Showing every change</span>{/if}{#if weekLabel}<a class="fchip" href={wq(pathOf(), { week: '', rrp: '' })}>{weekLabel} ×</a>{/if}</div>
{#if !runs}
  <div class="empty" role="status"><b>Run records are unknown</b>This Pacto reads no run records repository.</div>
{:else}
  {#snippet row(r: RunRecord)}<li><span class="k"><a href={wq(pathOf(), { run: r.id })} title={r.newRevision || undefined}>{runLabel(r)}{#if r.newRevision}{' · '}<code class="mono">{rev(r)}</code>{/if}</a></span><span>{#if r.gate}<Sw status={verdictTone(verdict(r))} word={verdict(r) || 'unknown'} />{:else}<span class="more">no gate verdict: {r.type || r.kind}</span>{/if}</span><span>{r.outcome || 'outcome unknown'}{actor(r)}</span><span class="more">{localStamp(r.recordedAt)}</span><span class="sub">{sub(r)}{#if r.images?.[0]}{' · '}<Copyable full={r.images[0]} shown="image" />{:else if r.to}{' · '}<Copyable full={r.to} shown="artifact" />{:else if /^sha256:/.test(r.newRevision || '')}{' · '}<Copyable full={r.newRevision!} shown="revision" />{/if}{#if r.ciRunUrl}{' · '}<Copyable full={r.ciRunUrl} shown="CI run" />{/if}</span></li>{/snippet}
  <Fig question="Which runs make up this figure?" answer="Each record is signed by the recorder: what ran, the gate verdict, the consumers it judged and the images it shipped.">
    {#if R.length}<PagedList items={R} {row} key="rrp" per={RUN_PER} total={runs.total} label="run records" />{:else}<p class="empty">No run record makes up this figure.</p>{/if}
  </Fig>
  <Tv n={plural(total, 'row')}><Table {cols} rows={R} label="Run records" {total} {page} pageKey="rrp" per={RUN_PER} /></Tv>
  {#if one}
    <Drawer title={runLabel(one)} closeHref={close} hint={one.id}><dl class="kvg"><dt>kind</dt><dd>{one.type || one.kind}</dd><dt>service</dt><dd><a href={detailHref('svc', one.service)}>{one.service}</a></dd>{#if one.newRevision}<dt>revision</dt><dd><a href="#/services/{encodeURIComponent(one.service)}/v/{encodeURIComponent(one.newRevision)}" title={one.newRevision}><code class="mono">{rev(one)}</code></a></dd>{/if}<dt>outcome</dt><dd>{one.outcome || 'Unknown'}</dd><dt>gate verdict</dt><dd><Sw status={verdictTone(verdict(one))} word={verdict(one) || 'unknown'} /></dd><dt>classification</dt><dd>{words(one.classification)}</dd><dt>consumers judged</dt><dd>{consumers(one) ?? 'Unknown'}</dd>{#if one.images?.length}<dt>images</dt><dd>{#each one.images as i (i)}<Copyable full={i} />{/each}</dd>{/if}{#if one.ciRunUrl}<dt>CI run</dt><dd><Copyable full={one.ciRunUrl} /></dd>{/if}<dt>actor</dt><dd>{one.actorClass || 'Unknown'}{one.delegated ? ', delegated' : ''}</dd><dt>coverage</dt><dd>{one.coverage?.completeness || 'Unknown'}</dd><dt>signature</dt><dd><Sw status="unknown" word={runs.provenance} /></dd></dl>{#snippet foot()}<a class="btn" href={close}>Close</a>{/snippet}</Drawer>
  {/if}
{/if}
