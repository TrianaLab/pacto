<script lang="ts">
import { sourceTone } from '../../data/facts.ts';
  import { sourceAnswers, feedsTone } from '../../data/sources.ts';
  import NotFound from '../../kit/NotFound.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import EntCause from '../../kit/EntCause.svelte';
  // viewSource(): one data source of the snapshot (its SourceState from fleet-providers' meta), what it
  // reads and what it feeds, its state, the namespaces it read, what Pacto cannot see through it and its Audit log
  // section. Every figure is the source's own; a source that is not available makes a missing result unknown.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact } from '../../data/fact.svelte.ts';
  import { rowText } from '../../data/factRows.ts';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { asOfText, fmt, plural, q, localTime } from '../../kit/kit.ts';
  import { sourceOf, sourceCode, sourceEditHref, sourceDel } from './ops.ts';
  import type { DelItem } from '../../kit/del.ts';
  import type { readSources } from '../../data/api/ops.ts';
  import type { AuditPage } from './ops.ts';
  import type { Route } from '../../router.ts';

  let { src, id, aud, route }: { src: Awaited<ReturnType<typeof readSources>>; id: string; aud: AuditPage | null; route: Route } = $props();
  const S = $derived(sourceOf(src, id));
  const lims = $derived(S?.lims ?? []);
  const s = $derived(S?.s);
  const tone = $derived(sourceTone(s?.status));
  const read = $derived(s?.lastSuccessfulSync ? asOfText(s.lastSuccessfulSync) : 'never');
  // the fold's summary reads the time of day; the date is in the fold
  const readAt = $derived(s?.lastSuccessfulSync ? localTime(Date.parse(s.lastSuccessfulSync)) : 'never');
  // RC12: the namespaces it read are the served source.namespaces, counted and paged as one answer; the sources read only
  // says whether it reads a list of namespaces at all (every namespace when it reads none)
  const listsNs = $derived(!!s && ((s.namespacesTotal ?? 0) > 0 || (s.namespaces ?? []).length > 0));
  const NS = $derived(fact('source.namespaces', { object: id }));
  const left = $derived<FocusNode[]>(S?.rows.length ? S.rows.map((r) => ({ label: r.name, sub: 'detected system', tone: 'inferred', edge: { label: 'reads', style: 'dash' } })) : [{ label: s?.cluster?.name || s?.ref || s?.kind || id, sub: s?.cluster ? 'cluster' : 'what it reads', tone: 'inferred', edge: { label: 'reads', style: 'dash' } }]);
  // Edit and Disconnect (#600 M13c2): the next version of the source block, or its delete; the kernel refuses one a
  // source block does not declare (a source the installation reads on its own), with its code
  const editHref = $derived(s ? sourceEditHref(s) : '');
  const dels = $derived<DelItem[]>(s ? [sourceDel(id, s.kind)] : []);
  const anyQ = (k: string) => { void route; return !!q().get(k); };
</script>

{#if !s}<NotFound kind="Data source" name={id} back={['Data sources', '#/sources']} />
{:else}
  <Crumb parts={[['Data sources', '#/sources'], [id]]} /><PageHeader title={id} asOf={src?.providers?.meta.asOf} code={sourceCode(s)} owner={PLATFORM} {dels} verdict={tone === 'ok' ? 'Pacto reads it.' : tone === 'warn' ? 'Pacto reads only part of it.' : 'Pacto cannot read it now, so what it reports may be out of date.'}>{#snippet status()}<Sw status={tone} word={s.status} />{/snippet}{#snippet sub()}{s.kind}{/snippet}{#snippet actions()}<EntCause kind="source" keys={[id]} />{/snippet}{#snippet primary()}{#if editHref}<a class="btn primary" data-srcedit="1" href={editHref}>Edit</a>{/if}{/snippet}</PageHeader><p class="purpose">Where this knowledge comes from.</p>
  <Fig question="What does {id} tell Pacto?" answer="What it reads from on the left and the revisions it feeds on the right.{!sourceAnswers(s) ? ' Partial: a missing result from it means unknown.' : ''}">
    <Focus spec={{ center: { label: id, sub: s.kind, tone, ent: 'src:' + id }, lt: 'Reads from', rt: 'Feeds', left, right: [{ label: plural(s.revisionCount, 'revision'), sub: 'evidence about them', tone: feedsTone(s.revisionCount), href: `#/services?ctx=src:${encodeURIComponent(id)}`, edge: { label: 'feeds' } }, ...(s.targetCount ? [{ label: `${fmt(s.targetCount)} targets`, sub: 'where they run', tone: 'ok', edge: { label: 'feeds' } }] : [])] }} />
  </Fig>
  <div class="folds">
    <Fold id="src-state" open title="State">{#snippet summary()}last successful sync {readAt}{/snippet}<dl class="kvg"><dt>status</dt><dd><Sw status={tone} word={s.status} /></dd><dt>last successful sync</dt><dd>{read}</dd>{#if s.error}<dt>error</dt><dd data-code={s.error.code}>{s.error.message}</dd>{/if}<dt>revisions</dt><dd>{fmt(s.revisionCount)}</dd><dt>targets</dt><dd>{fmt(s.targetCount)}</dd><dt>inferred services</dt><dd>{fmt(s.inferredCount ?? 0)}</dd><dt>advisory</dt><dd>{s.advisory ? 'yes: never makes an answer partial' : 'no'}</dd>{#if s.cautionOnly}<dt>observed edges</dt><dd>from unauthenticated senders: they never corroborate a declared call</dd>{/if}<dt>signer</dt><dd>{#if s.signer}<Copyable full={s.signer} />{:else}none: what it read is unverified{/if}</dd>{#if s.publisher}<dt>publisher</dt><dd>{s.publisher} <span class="more">claimed by the signer</span></dd>{/if}{#if s.ref}<dt>reference</dt><dd><Copyable full={s.ref} /></dd>{/if}</dl></Fold>
    {#if listsNs}<Fold id="src-ns" open={anyQ('nsp')} title="Namespaces">{#snippet summary()}<FactFig f={NS} /> you may see{/snippet}<FactList k="source.namespaces" at={{ object: id }} per={30} page="nsp" label="the namespaces {id} read">{#snippet row(r)}<li><span class="k">{rowText(r)}</span><span></span><span></span><span></span></li>{/snippet}</FactList>{#if NS.state === 'known' && (s.namespacesTotal ?? 0) > NS.total}<p class="more">{plural((s.namespacesTotal ?? 0) - NS.total, 'more namespace')} it read {(s.namespacesTotal ?? 0) - NS.total === 1 ? 'is' : 'are'} outside your view.</p>{/if}</Fold>{/if}
    <Fold id="src-lim" title="What Pacto cannot see">{#snippet summary()}{lims.length ? 'what it cannot see, listed below' : 'none'}{/snippet}{#if lims.length}<ul class="rows">{#each lims as l, i (l.code + i)}<li><span class="t1 mono">{l.code}</span><span class="s">{l.message}</span></li>{/each}</ul>{:else if sourceAnswers(s)}<p class="more">This source reports full coverage.</p>{:else}<p class="more">It reports no limitation, but it is {s.status}: a missing result from it means unknown.</p>{/if}</Fold>
  </div>
  <AuditSection page={aud} objs={[id]} ref={id} home="#/sources/{encodeURIComponent(id)}" />
{/if}
