<script lang="ts">
  import NotFound from '../../kit/NotFound.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Declare from '../../kit/Declare.svelte';
  // viewOffering() with what its later wrappers add: who requests the offering and where its resources run,
  // what a consumer may set, its consumers, its cost, the fields the next provider version drops, its Audit log and its
  // History. A declared offering reads fleet-entity-detail; an inferred one is only its catalog card until a person
  // declares it (Declare; ?accept=1 opens it). The engine that provisions it comes from the
  // fleet's provider detection. Cost and the next provider version's fields are Unknown until a source answers them:
  // both say so and show nothing invented.
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Table from '../../kit/Table.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Term from '../../kit/Term.svelte';
  import Shape from './Shape.svelte';
  import PubChip from './PubChip.svelte';
  import Sw from '../../kit/Sw.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import KdHist from './KdHist.svelte';
  import SetupPanel from '../../kit/SetupPanel.svelte';
  import { offeringDelItems } from '../../kit/del.ts';
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import Impl from './Impl.svelte';
  import { plural, withQ, detailHref, asOfText, complianceTone, money, pageParam } from '../../kit/kit.ts';
  import { copyText, type CodeSpec } from '../../ui.svelte.ts';
  import { offeringCode, requestHref, usedByText, withFacts, type OfferingPage } from '../../data/api/offerings.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import AvailEdit from '../arrives/AvailEdit.svelte';
  import type { Route } from '../../router.ts';

  let { page, name, route, map = null, mine = null }: { page: OfferingPage | null; name: string; route: Route; map?: PlatformMap; mine?: Set<string> | null } = $props();
  const tab = $derived(route.query.get('tab') === 'built' ? 'built' : route.query.get('tab') === 'history' ? 'history' : 'overview');
  const base = $derived(`#/offerings/${encodeURIComponent(name)}`);
  // the offering with its detail's users, so Used by reads the same here as on its card
  const o = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const d = $derived(page?.d?.offering);
  const inferred = $derived(o?.prov === 'inferred');
  const accept = $derived(route.query.get('accept') === '1');
  // the consumers as table rows (the table marks muted rows; a consumer is never muted)
  // each service once, so the table's rows equal Used by (an item per version or environment folds into its service)
  const cs = $derived((d?.consumers.items ?? []).filter((c, i, all) => all.findIndex((x) => x.consumer.label === c.consumer.label) === i).map((c) => ({ ...c, _muted: false })));
  const envs = $derived(d?.availability.byEnvironment ?? []);
  // the offering's 30-day cost in each currency an OpenCost source reports for it (none: every figure Unknown)
  const costAm = $derived((page?.cost?.items ?? []).find((r) => !r.unknown && o && (r.key === o.key || r.key.replace(/^offering:/, '').split('/').pop() === o.n))?.amounts ?? []);
  const costSrc = (cur: string) => (page?.cost?.sources ?? []).filter((x) => x.currencies?.includes(cur)).map((x) => x.id.replace(/^opencost:/, '')).join(' and ');
  const prov = $derived(d?.providers.items?.[0]);
  const engine = $derived((page?.engines ?? []).find((e) => /crossplane/i.test(e.name)));
  // the reference a person copies: the declared offering's published one, or the record an inferred one was read from
  const ref = $derived(inferred ? (o?.ref ?? '') : prov?.consume?.ref ? `${prov.consume.ref}:${prov.currentRevision?.version ?? o?.v ?? ''}` : '');
  const code = $derived<CodeSpec | null>(o?.snippet ? offeringCode(o, page?.decl, `pacto fleet entities --kind offering --text ${o.n}`, 'pacto_fleet_get') : prov?.consume?.yaml ? { title: name, ref: prov.consume.ref ?? '', cmd: `pacto fleet entities --kind offering --text ${name}`, mcp: 'pacto_fleet_get', files: [{ name: 'pacto.yaml', kind: 'what a service adds to its contract', text: prov.consume.yaml }] }
    : page?.record ? { title: name, ref: o?.ref ?? '', cmd: `pacto fleet get ${o?.key ?? name}`, mcp: 'pacto_fleet_get', files: [{ name: 'pacto.yaml', kind: 'the inferred record Pacto read, not accepted', text: page.record }] } : null);
  const ENV_TONE: Record<string, string> = { available: 'ok', unavailable: 'err' };
  const left = $derived<FocusNode[]>(cs.map((c) => ({ label: c.consumer.label, sub: c.compatibility ? `accepts ${c.compatibility}` : '', tone: complianceTone(c.consumer.status), ent: 'svc:' + c.consumer.label, href: detailHref('svc', c.consumer.label), edge: { label: 'requests' } })));
  // an inferred offering runs nowhere yet: its one node is where Pacto read it from (the producer and its source object)
  const right = $derived<FocusNode[]>(inferred ? [{ label: o!.pub || 'a producer', sub: o!.xrd ? `XRD ${o!.src}` : o!.src, tone: 'inferred', href: o!.xrd ? '#/sources?focus=src:crossplane' : undefined, edge: { label: 'read from', style: 'dash' } }] : envs.map((e) => ({ label: e.environment || 'unnamed environment', sub: `${e.reporting} of ${e.targets} reporting${e.state === 'available' ? '' : ' · ' + e.state}`, tone: ENV_TONE[e.state] ?? 'unknown', edge: { label: 'provisions', style: e.state === 'available' ? 'solid' : 'dash' } })));
  const answer = $derived(!d ? (inferred ? `Nobody requests ${name} yet: it is not consumable until a person accepts it.` : `Pacto could not read who requests ${name}, so its consumers are unknown.`)
    : `${plural(d.consumers.total, 'service')} ${d.consumers.total === 1 ? 'requests' : 'request'} it${d.hiddenConsumers ? ` and ${plural(d.hiddenConsumers, 'more')} you cannot see` : ''}; resources run in ${plural(envs.length, 'environment')}${d.availability.state === 'available' ? '' : `, availability ${d.availability.state}`}.`);
  const del = $derived(o ? offeringDelItems(o.n, o.v, cs.map((c) => c.consumer.label)) : []);
  const pageN = $derived(pageParam('page', Infinity, route.query));

</script>

{#if !o}
  <NotFound kind="Offering" {name} back={['Offerings', '#/offerings']} />
{:else}
  <Crumb parts={[['Offerings', '#/offerings'], [name]]} />
  <PageHeader title={name} hClass={inferred ? 'inferred-h' : undefined} owner={inferred ? undefined : o.owner || PLATFORM} claims={inferred ? undefined : o.owners} verdict={inferred ? 'Not available to request until a person accepts it.' : d ? `${usedByText(o, mine)}.` : undefined} {code} dels={del} tabs={{ items: [['Overview', withQ(base, { tab: '' }), null, 'overview'], ['How it is built', withQ(base, { tab: 'built' }), null, 'built'], ['History', withQ(base, { tab: 'history' }), null, 'history']], cur: tab }}>{#snippet status()}<PubChip {o} />{/snippet}{#snippet sub()}offering{/snippet}{#snippet primary()}{#if !inferred}<a class="btn primary" href={requestHref(name, route.query.get('for') ?? route.query.get('svc') ?? '')} data-request={name} title="Adds {name} to one of your services">Request</a>{:else}<Declare serviceKey={o.key} {name} kind="offering" primary auto={accept} />{/if}{/snippet}{#snippet more()}{#if !inferred}<a class="ovm-i" href="#/changes?offering={encodeURIComponent(name)}&event=unavailable" title="Who breaks if every provider of {name} goes down at once">Impact if unavailable</a><OwnerEdit kind="offering" name={o.n} summary={o.summary ?? ''} team={o.owner} menu />{/if}{#if ref}<button type="button" class="ovm-i" data-copyref={ref} onclick={() => copyText(ref, 'Reference copied')}>Copy reference</button>{/if}<a class="ovm-i" href={withQ('#/audit', { obj: name })}>Show in Audit log</a>{/snippet}</PageHeader>
  <!-- an inferred offering an agent drafted a declaration for lists that draft too -->
  <PendingDrafts kind="offering" {name} />
  {#if tab === 'built'}
    {#if page?.d?.entity.implementation}<Impl impl={page.d.entity.implementation} {name} bind={route.query.get('bind')} asks={o.tune.map((t) => t.k).join(', ')} />
    {:else}<p class="more" data-impl-none="1">{inferred ? `${name} was found running: how it is built is known once a person accepts it.` : `${name} implements no interface Pacto holds, so what teams ask for is its own parameters.`}</p>{/if}
    {#if engine}<p class="more off-who">Pacto creates the request; {engine.name}'s <Term k="producer" text="producer" /> creates the resource with its own cloud identity, limited to what this offering allows. <a href="#/sources?focus=src:crossplane">Producers and cloud identity</a></p>{/if}
    {#if !inferred}<div class="folds"><Fold id="off-avail" title="Where teams can use it">{#snippet summary()}{plural(envs.length, 'environment')} now; changes go through the platform map draft{/snippet}<AvailEdit {name} {map} /></Fold></div>
    <section class="card off-gone" aria-labelledby="og-h" data-arrives="510-S10"><h2 class="h4" id="og-h">Fields the next <Term k="producer" text="producer" /> version drops</h2><p class="more">Which fields the next version drops is unknown until a next version is published: Pacto then compares it with the installed one. Requests keep working on the installed version.</p></section>
    {#if ref}<SetupPanel {ref} tool={name} />{/if}{/if}
  {:else if tab === 'history'}
    <AuditSection page={page!.audit} objs={[name]} ref="offering/{name}" />
    <KdHist kind="offering" id={name} source={prov?.consume?.ref} />
  {:else}
    {#if o.summary}<p class="purpose">{o.summary}</p>{/if}
    <dl class="kv off-over"><dt>What you can choose</dt><dd>{o.tune.length ? o.tune.map((t) => t.k).join(' · ') : 'nothing: the platform fixes every value'}</dd>{#if !inferred}<dt>Available in</dt><dd data-avail>{envs.length ? envs.map((e) => e.environment || 'unnamed environment').join(' · ') : d ? 'no environment yet' : 'unknown'}</dd>{/if}</dl>
    <Fig question="Who uses {name}, and where do its resources run?" {answer}>
      <Focus spec={{ center: { label: name, sub: [o.v || (inferred ? 'not accepted' : ''), `${o.fixed.length} fixed, ${o.tune.length} tunable`].filter(Boolean).join(' · '), tone: inferred ? 'inferred' : 'accent', ent: 'off:' + name }, lt: 'Requested by', rt: inferred ? 'Read from' : 'Resources', left, right }} />
    </Fig>
    <Tv n={cs.length}><Table label="Used by" page={pageN} rows={cs} cols={[{ l: 'Service', w: '50%', v: (c) => c.consumer.label }, { l: 'Accepts', w: '50%', v: (c) => c.compatibility || 'any version' }]} /></Tv>
    <div class="folds"><Fold title="What a service may set">{#snippet summary()}{plural(o.tune.length, 'parameter')}; anything else is refused{/snippet}<Shape {o} big /></Fold></div>
    {#if !inferred}<section class="sec cost-sec" aria-labelledby="cost-h-{name}"><h2 class="h4" id="cost-h-{name}">Cost <span class="more">last 30 days · from OpenCost{d ? ' · as of ' + asOfText(page?.cost?.meta?.asOf || d.availability.asOf || page?.d?.meta.asOf) : ''}</span></h2><ul class="rows">{#each costAm as a (a.currency)}<li><span class="t1">Resources of {name}{costAm.length > 1 ? ' in ' + a.currency : ''}</span><span class="r">{money(a.amount, a.currency)}</span><span class="s">from OpenCost on {costSrc(a.currency)}{page?.cost?.meta?.asOf ? ' · as of ' + asOfText(page.cost.meta.asOf) : ''}</span></li>{:else}{#each envs as e (e.environment)}<li><span class="t1">{e.environment || 'unnamed environment'} · {plural(e.targets, 'target')}</span><span class="r"><Sw status="unknown" word="Unknown" /></span><span class="s">OpenCost has no price for it</span></li>{/each}{/each}</ul><p class="more">{costAm.length ? 'A figure OpenCost does not report stays Unknown' : 'Every figure is Unknown until OpenCost prices it'}, and Pacto never estimates one. Managed services stay Unknown until <a href="#/settings">Cloud costs</a> is configured.</p></section>{/if}
  {/if}
{/if}
