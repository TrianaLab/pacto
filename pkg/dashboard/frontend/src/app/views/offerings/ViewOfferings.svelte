<script lang="ts">
  import Declare from '../../kit/Declare.svelte';
  import { W } from '../../kit/words.ts';
  // viewOfferings(): the catalog teams request from, offerings and golden paths in two tabs. Each offering is
  // its shape figure; each golden path says how many services were created from it. Inferred items are muted and never
  // requestable. Everything comes from the catalog read (data/api/offerings.ts); a partial read says a missing item is unknown.
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Tabs from '../../kit/Tabs.svelte';
  import Table from '../../kit/Table.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import Shape from './Shape.svelte';
  import PubChip from './PubChip.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { fmt, plural, withQ, detailHref, navTo, pageParam } from '../../kit/kit.ts';
  import type { AuditPage } from '../../../lib/api.ts';
  import Pager from '../../kit/Pager.svelte';
  import Fsegs from '../entity/Fsegs.svelte';
  import { facetsOf, groupsOf } from '../../data/api/canonical.ts';
  import { catalogObjects, factsOf, withFacts, useOfferingHref, LIMIT, type Catalog, type Facts, type Gp } from '../../data/api/offerings.ts';
  import { cfAcceptHref, cfHref } from '../../data/api/arrives.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import type { Route } from '../../router.ts';

  let { catalog, audit = null, route }: { catalog: Catalog; audit?: AuditPage | null; route: Route } = $props();
  const tab = $derived(route.query.get('tab') || 'offerings');
  const gp = $derived(tab === 'golden-paths');
  // a card's users come from its offering's detail, read when the card scrolls into view: never one read per offering
  let facts = $state<Record<string, Facts | null>>({});
  const O = $derived(catalog.offerings.map((o) => withFacts(o, facts[o.key])));
  // (a catalog whose one page holds every offering arrives with them: catalogWithFacts)
  function seen(el: HTMLElement, o: { key: string; prov: string; envs?: string[] }) {
    if (o.prov !== 'declared' || o.envs || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting)) { io.disconnect(); void factsOf([o.key]).then((m) => { facts[o.key] = m.get(o.key) ?? null; }); } });
    io.observe(el);
    return { destroy: () => io.disconnect() };
  }
  const G = $derived(catalog.golden);
  // every adapter the interfaces name, with the interface it implements: the Adapters tab
  const adapters = $derived((catalog.ifaces ?? []).flatMap((i) => i.adapters.map((n) => ({ n, iface: i.n }))));
  // the interface categories and families the filters offer, and the ones the address picks
  const { cats, fams } = $derived(facetsOf(catalog.ifaces ?? null));
  const fcat = $derived(route.query.get('cat') ?? ''), ffam = $derived(route.query.get('fam') ?? '');
  const page = $derived(pageParam('page'));
  // the server's page of declared offerings this tab shows (?pk=), when the catalog declares more than one page holds
  const pk = $derived(pageParam('pk', Infinity, route.query));
  // the service Use an offering started from rides along on every card (#600 M15l D5)
  const svc = $derived(route.query.get('svc') ?? '');
  // a catalog template Pacto may declare, for a person who may declare it: Declare plans it (fleet-declare, serviceKey
  // template:<namespace>/<name>) and publishes it signed by the person, or saves a draft where the host cannot sign
  const declarable = (g: Gp) => g.acceptable && !!frame.caps?.declareTemplate;
  const portalOf = (g: Gp) => g.pub.split(' (')[0] || 'its catalog';
</script>

{#snippet card(o: (typeof O)[number])}<article class="dcard {o.prov === 'inferred' ? 'muted' : ''}" data-ent="off:{o.n}" use:seen={o}><h3><a href={detailHref('off', o.n)}>{o.n}</a> <span class="more">{o.v}</span>{#if o.life === 'deprecated'}{' '}<span class="tag warn">deprecated</span>{/if}</h3>{#if o.iface}<p class="more off-impl">implements <a href="#/interfaces/{encodeURIComponent(o.iface)}">{o.iface}</a></p>{/if}<p><PubChip {o} /> <span class="more">{#if o.xrd}<Term k="xrd" /> <span class="mono">{o.src}</span>{:else}{o.src}{/if}</span></p><Shape {o} />
      <div class="users"><span class="more">{#if o.prov === 'inferred'}not consumable until accepted{:else}{plural(o.consumers, 'service')} {o.consumers === 1 ? 'uses' : 'use'} it{#if o.hidden}, {fmt(o.hidden)} more you cannot see{/if}{/if}</span><span class="tkids">{#each o.cs ?? [] as v (v.n)}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><span class="sq s-{v.st}" data-href={detailHref('svc', v.n)} data-ent="svc:{v.n}" title={v.n} aria-hidden="true" onclick={() => navTo(detailHref('svc', v.n))}></span>{/each}{#if o.cs && o.consumers > o.cs.length}<span class="more">+{fmt(o.consumers - o.cs.length)}</span>{/if}</span></div>
      <div class="actions"><a class="btn" href="#/offerings/{encodeURIComponent(o.n)}" aria-label="Details of {o.n}">Details</a>{#if o.prov === 'inferred'}<a class="btn primary" href={cfAcceptHref('offer', o.n)}>{W.declare}</a>{:else}<a class="btn" href={useOfferingHref(svc, o.n)}>{W.requestThis}</a>{/if}</div></article>{/snippet}

<PageHeader title="Offerings" n="{plural(catalog.offTotal, 'offering')}, {plural(catalog.gpTotal, 'golden path')}" asOf={catalog.asOf || undefined}>
  {#snippet actions()}<a class="btn primary bk-newo" href="#/build/new?goal={gp ? 'golden-path' : 'offer'}&step=1"><span aria-hidden="true">+</span>{' '}New {gp ? 'golden path' : 'offering'}</a>{/snippet}
</PageHeader>
<BuiltBy />
<p class="purpose">The catalog teams request from: offerings and golden paths, ready to use. Platform engineers make them in Build.</p>
<Tabs items={[['Offerings', withQ('#/offerings', { tab: '' }), catalog.offTotal, 'offerings'], ['Golden paths', withQ('#/offerings', { tab: 'golden-paths' }), catalog.gpTotal, 'golden-paths'], ['Interfaces', withQ('#/offerings', { tab: 'interfaces' }), catalog.ifaces?.length ?? null, 'interfaces'], ['Adapters', withQ('#/offerings', { tab: 'adapters' }), catalog.ifaces ? adapters.length : null, 'adapters']]} cur={tab} />
{#if catalog.partial}<p class="more" data-partial="1" title={catalog.limits.join('; ')}>Pacto could not read every source, so an item missing here is unknown.</p>{/if}
{#if tab === 'interfaces' || tab === 'adapters'}{@const ifc = tab === 'interfaces'}
  <!-- interfaces and adapters (#600 M15l D11): the same catalog, one tab each, every row opening its page; Import opens the one create flow of the kind -->
  {#if catalog.ifaces === null}<p class="more">Pacto could not read the interfaces, so {ifc ? 'they are' : 'their adapters are'} unknown.</p>
  {:else if ifc && catalog.ifaces?.length}<ul class="rows" data-cat-list="interfaces">{#each catalog.ifaces as i (i.key)}<li><a class="t1" href={detailHref('iface', i.n)}>{i.n}</a><span class="r">{plural(i.adapters.length, 'adapter')} · {plural(i.offerings.length, 'offering')}</span><span class="s">{i.cat}{i.fam ? ` · ${i.fam}` : ''}{i.v ? ` · ${i.v}` : ''}</span></li>{/each}</ul>
  {:else if !ifc && adapters.length}<ul class="rows" data-cat-list="adapters">{#each adapters as a (a.n)}<li><a class="t1" href={detailHref('adp', a.n)}>{a.n.slice(a.n.lastIndexOf('/') + 1)}</a><span class="r">implements <a href={detailHref('iface', a.iface)}>{a.iface}</a></span><span class="s mono">{a.n}</span></li>{/each}</ul>
  {:else}<div class="empty"><b>No {ifc ? 'interface' : 'adapter'} yet</b><span>{ifc ? 'An interface is what services ask for, the same on every platform.' : 'An adapter implements an interface on this platform.'}</span></div>{/if}
  <div class="actions"><a class="btn" href={cfHref(ifc ? 'interface' : 'adapter', 1)} data-cat-import={ifc ? 'interface' : 'adapter'}>Import an {ifc ? 'interface' : 'adapter'}</a></div>
  <Cli s="pacto fleet entities --kind {ifc ? 'interface' : 'adapter'}" mcp="pacto_fleet_entities" />
{:else if gp}
  <Fig tour="golden-paths" question="Which golden paths created the services in the fleet?" answer="Each path and how many services were created from it. Inferred paths are never offered by Create service.">
    {#if G.length}<div class="cards gpcards">{#each G as g (g.key)}<article class="dcard {g.prov === 'inferred' ? 'muted' : ''}" data-ent="gp:{g.n}"><h3><a href={detailHref('gp', g.n)}>{g.n}</a> <span class="more">{g.v}</span></h3><p>{#if g.prov === 'inferred'}inferred from {g.pub}{:else}declared{g.pub ? `, owner ${g.pub}` : ''} · {#if g.sig === 'signed'}<span class="g g-ok">✓</span> signed{:else}<span class="g g-unknown">?</span> {g.sig}{/if}{/if}</p>
      <div class="tree"><span class="troot">{g.n}</span><span class="tkids">{#if !g.created}<span class="more">no services yet</span>{/if}</span></div>
      <p class="more">{plural(g.created, 'service')} created</p>
      <div class="actions"><a class="btn" href={detailHref('gp', g.n)} aria-label="Details of {g.n}">Details</a>{#if g.prov === 'inferred'}{#if g.url}<a class="btn" href={g.url} target="_blank" rel="noopener">Open in {portalOf(g)}</a>{/if}{#if declarable(g)}<Declare serviceKey={g.key} name={g.n} kind="golden path" auto={route.query.get('accept') === g.key} />{/if}{:else}<a class="btn primary" href="#/golden-paths/{encodeURIComponent(g.n)}/create">Create a service</a>{/if}</div></article>{/each}</div>
    {:else}<div class="empty"><b>No golden paths yet</b><span>A golden path is a template: teams create services from it.</span> <a class="btn primary" href="#/build/new?goal=golden-path&step=1">New golden path</a> <a class="btn" href="#/?lens=inferred">Declare a service Pacto found</a></div>{/if}
  </Fig>
  <Tv n={G.length}><Table label="Golden paths" {page} rows={G} cols={[{ l: 'Golden path', w: '40%', v: (g) => g.n }, { l: 'Owner (team) or where found', w: '30%', v: (g) => g.pub }, { l: 'Signature', w: '30%', v: (g) => (g.prov === 'inferred' ? 'inferred' : g.sig) }]} /></Tv>
  <Cli s="pacto fleet entities --kind service --template" mcp="pacto_fleet_entities" />
{:else}
  <Fig question="What can teams ask the platform for, and what may they tune?" long>
    {#snippet answer()}Each figure shows an offering's shape: <span class="cell tu inl"></span> parameters a consumer may set, nothing else.{#if catalog.inferredOff}{' '}<b>{plural(catalog.inferredOff, 'inferred offering')}</b> wait for review and cannot be requested yet.{/if}{/snippet}
    {#if cats.length || fams.length}<div class="bar off-filt" aria-label="Filter by interface">{#if cats.length}<Fsegs key="cat" opts={cats.map((c) => [c, c])} />{/if}{#if fams.length}<Fsegs key="fam" opts={fams.map((c) => [c, c])} />{/if}</div>{/if}
    {#if O.length === 0 && (fcat || ffam)}<div class="empty"><b>No offering implements {fcat || ffam}</b><span>Pick another category or family, or clear the filter.</span> <a class="btn" href={withQ('#/offerings', { cat: '', fam: '' })}>Clear the filter</a></div>
    {:else if O.length === 0}<div class="empty"><b>No offerings yet</b><span>An offering is something teams request, with closed parameters.</span> <a class="btn primary" href="#/build/new?goal=offer&step=1">New offering</a></div>
    {:else}{#each groupsOf(O) as g (g.label)}{#if g.label || cats.length}<h3 class="h5 off-grp" data-grp={g.label || 'other'}>{g.label || 'Other offerings'} <span class="more">{plural(g.items.length, 'offering')}</span></h3>{/if}<div class="cards offcards">{#each g.items as o (o.prov + o.key)}{@render card(o)}{/each}</div>{/each}{/if}
    <Pager k="pk" n={catalog.offTotal} per={LIMIT} p={pk} label="Offerings" unit="declared offerings" />
  </Fig>
  <Tv n={O.length}><Table label="Offerings" {page} rows={O} cols={[{ l: 'Offering', w: '25%', v: (o) => o.n }, { l: 'Owner (team)', w: '20%', v: (o) => (o.prov === 'inferred' ? 'inferred' : o.owner || 'unknown') }, { l: 'Source', w: '35%', v: (o) => o.src }, { l: 'Consumers', w: '9rem', num: true, v: (o) => fmt(o.consumers) }]} /></Tv>
  <Cli s="pacto fleet entities --kind offering" mcp="pacto_fleet_entities" />
{/if}
<AuditSection page={audit} objs={catalogObjects(catalog)} label="the catalog" ref="catalog/platform" />
