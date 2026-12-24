<script lang="ts">
  // viewExternal: who depends on an outside system and how Pacto sees it. An external nobody owns routes
  // changes to no reviewer; Take ownership opens Declare with the owner team to plan, then sign or save a draft.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Fold from '../../kit/Fold.svelte';
  import OwnerEdit from './OwnerEdit.svelte';
  import Declare from '../../kit/Declare.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { W } from '../../kit/words.ts';
  import EntCause from '../../kit/EntCause.svelte';
  import { plural, detailHref, STL, q } from '../../kit/kit.ts';
  import type { ExternalModel } from '../../data/shell/entity.ts';
  import { listOf } from '../../data/facts.registry.ts';
  let { m }: { m: ExternalModel } = $props();
  // a workload Pacto saw but no contract names reads as namespace/kind/name, never its cluster UID
  const short = (n: string) => n.replace(/^k8s:[0-9a-f-]{36}\//, '');
  const callers = $derived(listOf(m.consumers));
  const vendorSvc = $derived(m.vendor?.service ? m.vendor.service.split('/').pop() ?? '' : '');
  const seen = $derived([...new Map(m.sources.map((s) => [`${s.kind} ${s.match}`, s])).values()]);
  const spec = $derived({
    center: { label: m.label, sub: m.cls, tone: 'reference', ent: 'ext:' + m.name },
    lt: 'Calls it', rt: 'Reported by',
    left: m.consumers.map((c) => ({ label: short(c.name), sub: STL[c.state] ?? 'Unknown', tone: c.state, ent: 'svc:' + c.name, href: detailHref('svc', c.name), edge: { label: c.prov === 'declared' ? 'declared' : 'observed only', style: (c.prov === 'declared' ? 'solid' : 'dot') as 'solid' | 'dot' } })),
    right: seen.map((s) => ({ label: s.kind, sub: `${s.match} · ${short(s.service)}`, tone: s.prov === 'inferred' ? 'inferred' : 'ok', edge: { label: 'reports', style: (s.prov === 'inferred' ? 'dash' : 'solid') as 'dash' | 'solid' } })),
  });
</script>

{#snippet more()}{#if m.owner}<OwnerEdit name={m.name} team={m.owner} menu />{/if}{#if m.cls !== 'legacy'}<a class="ovm-i" href="#/externals/{encodeURIComponent(m.name)}/changes">Impact of a change</a>{/if}{/snippet}
<Crumb parts={[['External systems', '#/?fold=externals'], [m.label]]} />
<PageHeader title={m.label} bdi asOf={m.meta.asOf} code={m.code} verdict={seen.length ? "Pacto can't check this yet: no contract validation." : "Pacto can't check this yet: no contract validation, no runtime signal."} owner={m.owner || undefined} more={m.owner || m.cls !== 'legacy' ? more : undefined}>{#snippet status()}{#if m.cls}<span class="tag">{m.cls}</span>{/if}{#if m.vendor}<span class="tag" data-ext-vendor>Run by its vendor</span>{:else if !m.owner}<span class="tag dash">{W.noOwner}</span>{/if}<EntCause kind="external" keys={[m.name]} />{/snippet}{#snippet sub()}{m.name}{/snippet}{#snippet primary()}{#if !m.owner}<span><Declare serviceKey="external:{m.name}" name={m.name} kind="external system" label={W.takeOwnership} auto={q().get('accept') === '1'} /></span>{/if}{/snippet}</PageHeader>
<Fig question="Who depends on {m.label}, and how does Pacto see it?" answer="{plural(callers.total, 'service calls', 'services call')} it. {m.owner ? `Owned by ${m.owner}.` : m.vendor ? `Its vendor runs it: ${m.vendor.service ? `the contract of ${m.vendor.service}` : 'a contract'} names ${m.vendor.owner} as its owner. No team here has claimed it, so changes to it reach no reviewer.` : 'Nobody has claimed it, so changes to it reach no reviewer.'}"><Focus {spec} /></Fig>
<!-- R11-17 (RC84): one entity per outside system: the vendor's own contract links here and back, and the services that
     call it are listed among this system's callers (the server joins them, pkg/fleet joinVendorCallers) -->
{#if vendorSvc}<p class="more" data-ext-vendor-link>{m.label} also has a contract run by its vendor: <a href={detailHref('svc', vendorSvc)}>{vendorSvc}</a>. The services that call {vendorSvc} are listed below as callers of {m.label}.</p>{/if}
<div class="folds">{#if m.change}<Fold title="Inferred contract" summary="changed {m.change.from} → {m.change.to}, {m.change.checked ? 'checked' : 'unchecked'}"><p class="more">{m.change.checked ? 'A source checked these revisions.' : 'The OpenAPI document moved; no source checked these revisions.'} <a href="#/externals/{encodeURIComponent(m.name)}/changes" data-ext-changes>Who this change reaches</a></p></Fold>{/if}</div>
<!-- its own quiet Audit log section (flow audit C11); an external system has no run records, so no Metrics strip -->
<AuditSection objs={[m.name]} ref="external/{m.name}" label={m.label} read />
<Tv n={callers.total}><Table cols={[{ l: 'Consumer', w: '50%', v: (c) => short(c.name) }, { l: 'Seen as', w: '50%', v: (c) => c.prov }]} rows={m.consumers} label="Consumers" /></Tv>
