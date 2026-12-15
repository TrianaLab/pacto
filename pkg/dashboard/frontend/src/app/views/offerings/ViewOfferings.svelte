<script lang="ts">
  // viewOfferings() (#600 M16 phase 10): the consumer catalog, in two tabs. Add to a service shows a card only for an
  // offering you can request, each with its shape, who runs it, Used by (the same count its page shows) and Request; the
  // ones you cannot request fold under Not available to you, naming who to ask. Start a new service shows the golden
  // paths, each with Start from it. Making offerings and golden paths is Build's (one link at the foot). A partial read
  // says a missing item is unknown.
  import PageHeader from '../../PageHeader.svelte';
  import Tabs from '../../kit/Tabs.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Shape from './Shape.svelte';
  import Pager from '../../kit/Pager.svelte';
  import Fsegs from '../entity/Fsegs.svelte';
  import { fmt, plural, withQ, detailHref, pageParam } from '../../kit/kit.ts';
  import { facetsOf, groupsOf } from '../../data/api/canonical.ts';
  import { factsOf, withFacts, requestHref, usedByText, teamOf, LIMIT, type Catalog, type Facts, type Off } from '../../data/api/offerings.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { fromStarter, STARTER_LABEL } from '../../data/api/arrives.ts';
  import type { Route } from '../../router.ts';

  let { catalog, mine = null, route }: { catalog: Catalog; mine?: Set<string> | null; route: Route } = $props();
  const tab = $derived(route.query.get('tab') === 'start' ? 'start' : 'add');
  // a card's users come from its offering's detail, read when the card scrolls into view: never one read per offering
  let facts = $state<Record<string, Facts | null>>({});
  const O = $derived(catalog.offerings.map((o) => withFacts(o, facts[o.key])));
  function seen(el: HTMLElement, o: Off) {
    if (o.prov !== 'declared' || o.envs || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting)) { io.disconnect(); void factsOf([o.key]).then((m) => { facts[o.key] = m.get(o.key) ?? null; }); } });
    io.observe(el);
    return { destroy: () => io.disconnect() };
  }
  // a card only where Request works; every other offering folds under Not available to you
  const can = $derived(O.filter((o) => o.prov === 'declared' && o.requestable));
  const cannot = $derived(O.filter((o) => !(o.prov === 'declared' && o.requestable)));
  const G = $derived(catalog.golden.filter((g) => g.prov === 'declared'));
  const { cats, fams } = $derived(facetsOf(catalog.ifaces ?? null));
  const fcat = $derived(route.query.get('cat') ?? ''), ffam = $derived(route.query.get('fam') ?? '');
  const pk = $derived(pageParam('pk', Infinity, route.query));
  // one grid for every card, sorted by kind, each naming its kind (cold test 2, M1: a heading per kind left one card a row)
  // the service Request a resource started from rides along on every card
  const svc = $derived(route.query.get('for') ?? route.query.get('svc') ?? '');
  const why = (o: Off) => (o.prov === 'inferred' ? `found running, not offered yet: ask team ${PLATFORM} to offer it` : `ask ${teamOf(o)} for access`);
</script>

{#snippet card(o: Off, kind: string)}<article class="dcard" data-ent="off:{o.n}" use:seen={o}><p class="more off-kind" data-grp={kind || undefined}>{kind || 'other'}</p><h3><a href={detailHref('off', o.n)}>{o.n}</a>{#if o.life === 'deprecated'}{' '}<span class="tag warn">deprecated</span>{/if}</h3>{#if o.summary}<p class="more" data-owner-text>{o.summary}</p>{/if}<Shape {o} />
    <p class="more" data-used-by={o.consumers}>Run by {teamOf(o)}{#if fromStarter(o)}{' '}<span data-starter={o.n}>· from the {STARTER_LABEL}</span>{/if} · {usedByText(o, mine)}</p>
    <div class="actions"><a class="btn primary" href={requestHref(o.n, svc)} data-request={o.n}>Request</a></div></article>{/snippet}

<PageHeader title="Offerings" asOf={catalog.asOf || undefined} />
<p class="purpose">Add a database, cache or queue to a service, or start a new service.</p>
<Tabs items={[['Add to a service', withQ('#/offerings', { tab: '' }), can.length, 'add'], ['Start a new service', withQ('#/offerings', { tab: 'start' }), G.length, 'start']]} cur={tab} />
{#if svc && tab === 'add'}<p class="callout" role="status" data-adding-to={svc}>Adding to <b>{svc}</b>: pick an offering, then Request. <a href={withQ('#/offerings', { for: '', svc: '' })}>Browse without a service</a></p>{/if}
{#if catalog.partial}<p class="more" data-partial="1" title={catalog.limits.join('; ')}>Pacto could not read every source, so an item missing here may still exist. <a href="#/sources">See which sources did not answer</a>, or ask your platform team.</p>{/if}
{#if tab === 'start'}
  <header class="gp-h"><h2 class="vh">Golden paths</h2><p class="more">A golden path is a template for starting a new service.</p></header>
  {#if G.length}<div class="cards gpcards">{#each G as g (g.key)}<article class="dcard" data-ent="gp:{g.n}"><h3><a href={detailHref('gp', g.n)}>{g.n}</a> <span class="more">{g.v}</span></h3><p data-gp-what>{g.summary || 'Open it to see what it gives a new service.'}</p><p class="more">Run by team {g.pub || PLATFORM} · {plural(g.created, 'service')} started from it</p>
    <div class="actions"><a class="btn primary" href="#/golden-paths/{encodeURIComponent(g.n)}/create" data-gp-start={g.n}>Start from it</a></div></article>{/each}</div>
  {:else}<div class="empty"><b>No golden path yet</b><span>Your platform team adds them in Build.</span></div>{/if}
  <Cli s="pacto fleet entities --kind service --template" mcp="pacto_fleet_entities" />
{:else}
  {#if cats.length || fams.length}<div class="bar off-filt" aria-label="Filter by interface">{#if cats.length}<div class="off-fr"><span class="off-fl">Category</span><Fsegs key="cat" opts={cats.map((c) => [c, c])} /></div>{/if}{#if fams.length}<div class="off-fr"><span class="off-fl">Type</span><Fsegs key="fam" opts={fams.map((c) => [c, c])} /></div>{/if}</div>{/if}
  {#if can.length === 0 && (fcat || ffam)}<div class="empty"><b>No offering implements {fcat || ffam}</b><span>Pick another category or family, or clear the filter.</span> <a class="btn" href={withQ('#/offerings', { cat: '', fam: '' })}>Clear the filter</a></div>
  {:else if can.length === 0}<div class="empty"><b>Nothing to request yet</b><span>Your platform team offers databases, caches and queues in Build.</span></div>
  {:else}<h2 class="vh">Offerings you can add</h2><div class="cards offcards">{#each groupsOf(can) as g (g.label)}{#each g.items as o (o.key)}{@render card(o, g.label)}{/each}{/each}</div>{/if}
  <Pager k="pk" n={catalog.offTotal} per={LIMIT} p={pk} label="Offerings" unit="declared offerings" />
  {#if cannot.length}<details class="md" data-not-available={cannot.length}><summary>Not available to you ({fmt(cannot.length)})</summary><ul class="rows">{#each cannot as o (o.prov + o.key)}<li class={o.prov === 'inferred' ? 'muted' : ''}><a class="t1" href={detailHref('off', o.n)}>{o.n}</a><span class="s">{why(o)}</span></li>{/each}</ul></details>{/if}
  <Cli s="pacto fleet entities --kind offering" mcp="pacto_fleet_entities" />
{/if}
<p class="more off-foot">An offering is a database, cache or queue the platform team runs that you can add to a service. Platform team? <a href="#/build/offer">Manage offerings in Build</a></p>
