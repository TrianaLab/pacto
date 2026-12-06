<script lang="ts">
  // The mockup's viewSource(): one data source of the snapshot (its SourceState from fleet-providers' meta), what it
  // reads and what it feeds, its state, the namespaces it read, what Pacto cannot see through it and its Audit log
  // section. Every figure is the source's own; a source that is not available makes a missing result unknown.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Sw from './Sw.svelte';
  import Copyable from './Copyable.svelte';
  import PagedList from './PagedList.svelte';
  import AudSection from './AudSection.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { asOfText, fmt, plural, q } from '../../kit/kit.ts';
  import { sourceOf, sourceCode, sourceEditHref } from './ops.ts';
  import DelMenu, { type DelItem } from '../entity/DelMenu.svelte';
  import type { readSources } from '../../data/api/ops.ts';
  import type { AuditPage } from './ops.ts';
  import type { Route } from '../../router.ts';

  let { src, id, aud, route }: { src: Awaited<ReturnType<typeof readSources>>; id: string; aud: AuditPage | null; route: Route } = $props();
  const S = $derived(sourceOf(src, id));
  const lims = $derived(S?.lims ?? []);
  const s = $derived(S?.s);
  const tone = $derived(s?.status === 'available' ? 'ok' : s?.status === 'unavailable' ? 'unknown' : 'warn');
  const read = $derived(s?.lastSuccessfulSync ? asOfText(s.lastSuccessfulSync) : 'never');
  // the fold's summary reads the time of day, as the mockup's; the date is in the fold
  const readAt = $derived(s?.lastSuccessfulSync ? new Date(s.lastSuccessfulSync).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false }) : 'never');
  const nsN = $derived(s ? s.namespacesTotal || (s.namespaces ?? []).length : 0);
  const left = $derived<FocusNode[]>(S?.rows.length ? S.rows.map((r) => ({ label: r.name, sub: 'detected system', tone: 'inferred', edge: { label: 'reads', style: 'dash' } })) : [{ label: s?.cluster?.name || s?.ref || s?.kind || id, sub: s?.cluster ? 'cluster' : 'what it reads', tone: 'inferred', edge: { label: 'reads', style: 'dash' } }]);
  // Edit and Disconnect (#600 M13c2): the next version of the source block, or its delete; the kernel refuses one a
  // source block does not declare (a source the installation reads on its own), with its code
  const editHref = $derived(s ? sourceEditHref(s) : '');
  const dels = $derived<DelItem[]>(s ? [{ key: 'source:' + id, label: 'Disconnect', verb: 'Disconnect', kind: 'data source', name: id, usesLabel: 'Impact', sensitive: true, change: { kind: 'source', name: id, action: 'delete' },
    uses: [`Pacto stops reading ${id} on its next snapshot`, 'what only it showed becomes unknown, never removed from the record', 'the Audit log keeps every read it made'] }] : []);
  const anyQ = (k: string) => { void route; return !!q().get(k); };
</script>

{#if !s}<Crumb parts={[['Data sources', '#/sources'], [id]]} /><div class="ph"><h1>{id}</h1></div><p class="purpose">Where this knowledge comes from.</p><div class="empty"><b>No data source {id}</b>The snapshot holds no source with this id. <a href="#/sources">Show Data sources</a></div>
{:else}
  <Crumb parts={[['Data sources', '#/sources'], [id]]} /><div class="ph"><h1>{id}</h1><Sw status={tone} word={s.status} /><span class="asof">{s.kind}</span><span class="ph-actions">{#if editHref}<a class="btn" data-srcedit="1" href={editHref}>Edit</a>{/if}<DelMenu items={dels} /><button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code: sourceCode(s) })}><span aria-hidden="true">{'{ }'}</span> Code</button></span></div><p class="purpose">Where this knowledge comes from.</p>
  <Fig question="What does {id} tell Pacto?" answer="It feeds {plural(s.revisionCount, 'revision')}.{s.status !== 'available' ? ' Partial: a missing result from it means unknown.' : ''}">
    <Focus spec={{ center: { label: id, sub: s.kind, tone, ent: 'src:' + id }, lt: 'Reads from', rt: 'Feeds', left, right: [{ label: `${fmt(s.revisionCount)} revisions`, sub: 'evidence about them', tone: s.revisionCount ? 'ok' : 'unknown', href: `#/services?ctx=src:${encodeURIComponent(id)}`, edge: { label: 'feeds' } }, ...(s.targetCount ? [{ label: `${fmt(s.targetCount)} targets`, sub: 'where they run', tone: 'ok', edge: { label: 'feeds' } }] : [])] }} />
  </Fig>
  <div class="folds">
    <details class="fold" id="src-state" open><summary><b>State</b><span class="more">last successful sync {readAt}</span></summary><div class="fold-b"><dl class="kvg"><dt>status</dt><dd><Sw status={tone} word={s.status} /></dd><dt>last successful sync</dt><dd>{read}</dd>{#if s.error}<dt>error</dt><dd><span class="mono">{s.error.code}</span> {s.error.message}</dd>{/if}<dt>revisions</dt><dd>{fmt(s.revisionCount)}</dd><dt>targets</dt><dd>{fmt(s.targetCount)}</dd><dt>inferred services</dt><dd>{fmt(s.inferredCount ?? 0)}</dd><dt>advisory</dt><dd>{s.advisory ? 'yes: never makes an answer partial' : 'no'}</dd>{#if s.cautionOnly}<dt>observed edges</dt><dd>from unauthenticated senders: they never corroborate a declared call</dd>{/if}<dt>signer</dt><dd>{#if s.signer}<Copyable full={s.signer} />{:else}none: what it read is unverified{/if}</dd>{#if s.publisher}<dt>publisher</dt><dd>{s.publisher} <span class="more">claimed by the signer</span></dd>{/if}{#if s.ref}<dt>reference</dt><dd><Copyable full={s.ref} /></dd>{/if}</dl></div></details>
    {#if nsN}<details class="fold" id="src-ns" open={anyQ('nsp')}><summary><b>Namespaces</b><span class="more">{plural(nsN, 'namespace')} read</span></summary><div class="fold-b">{#if (s.namespaces ?? []).length}<PagedList items={s.namespaces ?? []} key="nsp" per={30} label="namespaces">{#snippet row(n)}<li><span class="k">{n}</span><span></span><span></span><span></span></li>{/snippet}</PagedList>{/if}{#if nsN > (s.namespaces ?? []).length}<p class="more">{plural(nsN - (s.namespaces ?? []).length, 'namespace')} outside your view.</p>{/if}</div></details>{/if}
    <details class="fold" id="src-lim"><summary><b>What Pacto cannot see</b><span class="more">{lims.length ? plural(lims.length, 'limitation') : 'none'}</span></summary><div class="fold-b">{#if lims.length}<ul class="rows">{#each lims as l, i (l.code + i)}<li><span class="t1 mono">{l.code}</span><span class="s">{l.message}</span></li>{/each}</ul>{:else if s.status === 'available'}<p class="more">This source reports full coverage.</p>{:else}<p class="more">It reports no limitation, but it is {s.status}: a missing result from it means unknown.</p>{/if}</div></details>
  </div>
  <AudSection page={aud} objs={[id]} home="#/sources/{encodeURIComponent(id)}" />
{/if}
