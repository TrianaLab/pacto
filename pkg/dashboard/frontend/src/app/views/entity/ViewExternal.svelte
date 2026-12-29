<script lang="ts">
  // home: change-owner (an outside system is its own object, and its owner editor is offered on its own page)
  import { is, toneOf, toneWord } from '../../data/states.ts';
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
  import { plural, detailHref, q } from '../../kit/kit.ts';
  import type { ExternalModel } from '../../data/shell/entity.ts';
  let { m }: { m: ExternalModel } = $props();
  // a workload Pacto saw but no contract names reads as namespace/kind/name, never its cluster UID
  const short = (n: string) => n.replace(/^k8s:[0-9a-f-]{36}\//, '');
  // the owner as Pacto knows it: a team, nobody (the one state that offers Take ownership) or unknown (never read as nobody)
  const team = $derived(m.owner.state === 'known' ? m.owner.team : null);
  const nobody = $derived(m.owner.state === 'known' && !m.owner.team);
  const seen = $derived([...new Map(m.sources.map((s) => [`${s.kind} ${s.match}`, s])).values()]);
  const spec = $derived({
    center: { label: m.label, sub: m.cls, tone: 'reference', ent: 'ext:' + m.name },
    lt: 'Calls it', rt: 'Reported by',
    left: m.consumers.map((c) => ({ label: short(c.name), sub: toneWord(c.state), tone: c.state, ent: 'svc:' + c.name, href: detailHref('svc', c.name), edge: { label: c.prov === 'declared' ? 'declared' : 'observed only', style: (c.prov === 'declared' ? 'solid' : 'dot') as 'solid' | 'dot' } })),
    right: seen.map((s) => ({ label: s.kind, sub: `${s.match} · ${short(s.service)}`, tone: toneOf('evidence.provenance', s.prov), edge: { label: 'reports', style: (is('evidence.provenance', s.prov, 'inferred') ? 'dash' : 'solid') as 'dash' | 'solid' } })),
  });
</script>

{#snippet more()}{#if team}<OwnerEdit name={m.name} team={team} menu />{/if}{#if m.cls !== 'legacy'}<a class="ovm-i" href={detailHref('ext', m.name) + '/changes'}>Impact of a change</a>{/if}{/snippet}
<Crumb parts={[['External systems', '#/?fold=externals'], [m.label]]} />
<PageHeader title={m.label} bdi asOf={m.meta.asOf} code={m.code} verdict={seen.length ? "Pacto can't check this yet: no contract validation." : "Pacto can't check this yet: no contract validation, no runtime signal."} owner={team ?? undefined} more={team || m.cls !== 'legacy' ? more : undefined}>{#snippet status()}{#if m.cls}<span class="tag">{m.cls}</span>{/if}{#if m.vendor}<span class="tag" data-ext-vendor>Run by its vendor</span>{:else if nobody}<span class="tag dash">{W.noOwner}</span>{:else if !team}<span class="tag dash" data-ext-owner-unknown>{W.ownerUnknown}</span>{/if}<EntCause kind="external" keys={[m.name]} />{/snippet}{#snippet sub()}{m.name}{/snippet}{#snippet primary()}{#if nobody}<span><Declare serviceKey="external:{m.name}" name={m.name} kind="external system" label={W.takeOwnership} auto={q().get('accept') === '1'} /></span>{/if}{/snippet}</PageHeader>
<!-- R12-32 (RC84): one outside system, one page: the contract its vendor publishes is linked from here, and Take ownership on
     a vendor's system says what claiming it means -->
<!-- one short sentence a line: the page's first line stays under 15 words (lexicon lint) -->
{#if m.vendor}{#if m.vendor.service}<p class="more" data-ext-vendor-line>Its vendor's contract is <a href={detailHref('svc', m.vendor.service)} data-ext-vendor-svc>{m.vendor.service}</a>, published under the vendor {m.vendor.owner}.</p>{/if}{#if nobody}<p class="more" data-ext-vendor-claim>Taking ownership makes your team review how your services call {m.label}.</p>{/if}{/if}
<Fig question="Who depends on {m.label}, and how does Pacto see it?" answer="{m.consumers.length ? 'The services on the left call it.' : 'Pacto sees no service call it.'} {team ? `Owned by ${team}.` : !nobody ? `Pacto cannot tell who owns it, so it cannot say who reviews a change to it${m.vendor ? `; its vendor ${m.vendor.owner} runs it` : ''}.` : m.vendor ? `Its vendor runs it: ${m.vendor.service ? `the contract of ${m.vendor.service}` : 'a contract'} is published under the vendor ${m.vendor.owner}. No team here has claimed it, so changes to it reach no reviewer.` : 'Nobody has claimed it, so changes to it reach no reviewer.'}"><Focus {spec} /></Fig>
<div class="folds">{#if m.change}<Fold title="Inferred contract" summary="changed {m.change.from} → {m.change.to}, {m.change.checked ? 'checked' : 'unchecked'}"><p class="more">{m.change.checked ? 'A source checked these revisions.' : 'The OpenAPI document moved; no source checked these revisions.'} <a href={detailHref('ext', m.name) + '/changes'} data-ext-changes>Who this change reaches</a></p></Fold>{/if}</div>
<!-- its own quiet Audit log section (flow audit C11); an external system has no run records, so no Metrics strip -->
<!-- R18-12 (RC84): every name of the one record (its identity, the contract that claims it, its vendor's), so a claim is its event -->
<AuditSection objs={m.objs ?? [m.name]} ref="external/{m.name}" label={m.label} read />
<Tv><Table cols={[{ l: 'Consumer', w: '50%', v: (c) => short(c.name) }, { l: 'Seen as', w: '50%', v: (c) => c.prov }]} rows={m.consumers} label="Consumers" /></Tv>
