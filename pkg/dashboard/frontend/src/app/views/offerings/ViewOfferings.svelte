<script lang="ts">
  import type { FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import { entityOfRow, draftOfRow } from '../../data/factRows.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { hrefFor } from '../../router.ts';
  import { cfHref } from '../../data/builder/reads.ts';
  import Empty from '../../kit/Empty.svelte';
  import { may, door } from '../../data/flows/perm.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { offeringFacts } from '../../data/figures.ts';
  import OfferingCount from '../../kit/OfferingCount.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { ownWant } from '../../kit/acting.ts';
  import Act from '../../kit/Act.svelte';
  import { pendingOfKind, pendingSaid, draftsAsked, type AskedDraft } from '../../data/facts.ts';
  import { GP_IS } from '../arrives/arrives.ts';
  // viewOfferings() (#600 M16 phase 10): the consumer catalog, in two tabs. Add to a service shows a card only for an
  // offering you can request, each led by its isometric model (phase 13c), with its category, who runs it, where it is
  // available, Used by (the same count its page shows), What you can choose folded and Request; every category in one
  // dense grid, filtered by category and then by family. The ones you cannot request fold under Not available to you,
  // naming who to ask. Start a new service shows the golden
  // paths, each with Start from it. Making offerings and golden paths is Build's (one link at the foot). A partial read
  // says a missing item is unknown.
  import PageHeader from '../../PageHeader.svelte';
  import Tabs from '../../kit/Tabs.svelte';
  import Shape from './Shape.svelte';
  import Pager from '../../kit/Pager.svelte';
  import Fsegs from '../entity/Fsegs.svelte';
  import { fmt, plural, withQ, detailHref, pageParam } from '../../kit/kit.ts';
  import { facetsOf, groupsOf, famLabel, factsOf, withFacts, offeringRowsOf, goldenRowsOf, rowsRead, worksInText, requestHref, usedByText, teamOf, LIMIT, type Catalog, type Facts, type Off, fromStarter, STARTER_LABEL } from '../../data/flows/reads.ts';
  import IsoModel from '../../iso/IsoModel.svelte';
  import { kindOfOffering } from '../../iso/geo.ts';
  import { goalHref } from '../../data/goals.ts';
  import { PLATFORM, actor } from '../../../lib/session.svelte.ts';
  import { sameOwner } from '../../../lib/team.ts';
  import { startHref, type Route } from '../../router.ts';

  let { catalog, mine = null, route }: { catalog: Catalog; mine?: Set<string> | null; route: Route } = $props();
  const tab = $derived(route.query.get('tab') === 'start' ? 'start' : 'add');
  // a card's users come from its offering's detail, read for the cards of the page drawn (one served page: never one read
  // per offering of the catalog). RC99: the read follows the page, so an answer that lands after the first render draws its card
  let facts = $state<Record<string, Facts | null>>({});
  const O = $derived(catalog.offerings.map((o) => withFacts(o, facts[o.key])));
  // a card only where Request works, one page of them; every other offering folds under Not available to you
  const isReq = (o: Off) => o.prov === 'declared' && o.requestable;
  // the page of cards is the server's requestable page (the catalog's requestable rows before it answers); how many there
  // are is only ever the served offerings.requestable over the filter, never a count of these cards
  const can = $derived((catalog.req?.offerings ?? O.filter(isReq)).map((o) => withFacts(o, facts[o.key])));
  const unread = $derived((catalog.req?.offerings ?? catalog.offerings.filter(isReq)).filter((o) => o.prov === 'declared' && !o.envs).slice(0, LIMIT).map((o) => o.key));
  $effect(() => { const ks = unread; void factsOf(ks).then((m) => { for (const [k, f] of m) facts[k] = f; }); });
  const fcat = $derived(route.query.get('cat') ?? ''), ffam = $derived(route.query.get('fam') ?? '');
  // the category and family the page filters by apply to Not available too (U37, RC32: one filter state for the page)
  const inFilter = (o: Off) => (!fcat || o.cat === fcat) && (!ffam || o.fam === ffam);
  const G = $derived(catalog.golden.filter((g) => g.prov === 'declared'));
  const GF = $derived(fact('catalog.golden'));
  // R5-01 (RC03): a publish that waits for a person, or is not read back yet, is listed here as pending with who accepts
  // it, from the one write path's registry, until the catalog lists it live
  // and a change asked of the platform (the server's drafts, which every person and tab reads), listed once by name
  let asked = $state<{ offering: AskedDraft[]; gp: AskedDraft[] }>({ offering: [], gp: [] });
  $effect(() => { void Promise.all([draftsAsked('offering'), draftsAsked('golden-path')]).then(([o, g]) => (asked = { offering: o ?? [], gp: g ?? [] })); });
  type W = { id: string; name: string; said: string };
  const merge = (a: W[], b: W[], live: (n: string) => boolean) => [...new Map([...a, ...b].filter((p) => !live(p.name)).map((p) => [p.name, p])).values()];
  const waitAll = $derived(merge(pendingOfKind('offering').map((p) => ({ id: p.id, name: p.name, said: pendingSaid(p) })), asked.offering, (n) => catalog.offerings.some((o) => o.n === n && o.prov === 'declared')));
  // R10-21 (RC37): a found offering already proposed (an agent's draft, a person's ask) is listed once, under Waiting to be
  // offered with its one status (data/flows/found.ts foundSaid's precedence), never again as found running here
  const proposedNames = $derived(new Set(waitAll.map((w) => w.name)));
  // every declared offering you cannot request, past the one page read here, and what Pacto found: the fold counts them
  // all; under a filter the fold counts what the filter keeps
  // the fold counts the declared offerings you cannot add (the registry's offerings.unavailable, so the sentence above and
  // the fold sum to the declared total) and names what Pacto found running apart; under a filter, what the filter keeps
  // R6-04 (RC12): the count sentence counts what the filter keeps, from the one count selector
  // the served catalog figures over the page's filter (pkg/facts offerings.*), never a count of the rows read here
  const OF = $derived(offeringFacts(fcat, ffam));
  // Not available to you: the served offerings.notAvailable (pkg/facts: the declared ones you cannot add, then what Pacto
  // found running) over the filter, drawn with its two parts; its list is that fact's rows, paged (kit/FactList)
  const naAt = $derived(fcat || ffam ? { object: `${fcat}|${ffam}` } : {});
  const NA = $derived(fact('offerings.notAvailable', naAt));
  const offOf = $derived(new Map(O.map((o) => [o.key, o] as const)));
  const waitGpAll = $derived(merge(pendingOfKind('golden-path').map((p) => ({ id: p.id, name: p.name, said: pendingSaid(p) })), asked.gp, (n) => G.some((g) => g.n === n)));
  // RC46: what waits to be offered is the server's pending drafts of the kind (drafts.pending, the one answer Settings,
  // Build, the bar, the drawer and the palette read): its rows are the list and its total the figure. A publish of this
  // browser the server holds no draft for yet is named apart, with no figure.
  const DGp = $derived(fact('drafts.pending', { object: 'golden-path' })), DOff = $derived(fact('drafts.pending', { object: 'offering' }));
  const DAll = $derived(fact('drafts.pending', { object: 'golden-path,offering' }));
  // R17-06 (RC46): a draft shows in its scope: what waits to be offered is the platform team's own work (Build lists it),
  // so the catalog other teams consume from shows it only to a person on team platform, never another team's s3-bucket draft
  const mineToOffer = $derived(actor().teams.some((t) => sameOwner(t, PLATFORM)));
  // RC12: each pending list is its figure's served drafts.pending rows ('<id> <kind> <name>'), dressed by the page's read
  const served = (rows: readonly FactRow[], all: W[]) => rows.map((r) => { const { id, name } = draftOfRow(r); return all.find((w) => w.name === name) ?? { id, name, said: 'waits for review' }; });
  // null while the server's drafts are read or when Pacto cannot tell them: whether each is read back is then unknown, never "on its way"
  const onWay = (all: W[], F: typeof DGp) => (F.state === 'known' ? all.filter((w) => !F.rows.some((r) => draftOfRow(r).name === w.name)).map((w) => w.name) : null);
  // one filter row: the categories, then the families of the chosen one (or the family an address already names)
  const cats = $derived(facetsOf(catalog.ifaces ?? null).cats);
  const fams = $derived(fcat || ffam ? facetsOf((catalog.ifaces ?? []).filter((i) => !fcat || i.cat === fcat)).fams : []);
  // R17-14 (one state per page): a category or family no interface names is a filter that matches nothing, said once by the
  // no-match line; the counts it would refuse (the server answers 422 for it) are not drawn beside it as unknown
  const noSuch = $derived(!!catalog.ifaces && ((!!fcat && !cats.includes(fcat)) || (!!ffam && !facetsOf(catalog.ifaces).fams.includes(ffam))));
  // a card names its category only: the family is a filter word (key value, relational), which a card leaves out (flow audit C15)
  const catOf = (o: Off) => o.cat || '';
  // nobody using an offering yet reads as that, never as a bare 0 (flow audit C15)
  const usedBy = (o: Off) => usedByText(o, mine);
  // shown once its bindings or its detail are read, so an unread card never says unknown
  // (envsPartial is set once its facts are read: an unknown answer then reads unknown)
  // a card whose detail is still on its way says nothing yet: its bindings alone would word where resources run as unknown
  const where = (o: Off) => (facts[o.key] === undefined && unread.includes(o.key) ? '' : o.bound || o.envs || o.envsPartial ? worksInText(o) : '');
  const pk = $derived(pageParam('pk', Infinity, route.query));
  // one grid for every card, sorted by kind, each naming its kind (cold test 2, M1: a heading per kind left one card a row)
  // the service Request a resource started from rides along on every card
  const svc = $derived(route.query.get('for') ?? route.query.get('svc') ?? '');
  // what each card's block needs and serves (a golden path: what it needs and its stacks), read with the page
  let rows = $state<Record<string, string[] | null>>({});
  const rowsOn = (el: HTMLElement, [k, read]: [string, () => Promise<string[] | null>]) => rowsRead(el, read, (r) => (rows[k] = r));
  const why = (o: Off) => (o.prov === 'inferred' ? `found running, not offered yet: ask team ${PLATFORM} to offer it` : `ask ${teamOf(o)} for access`);
</script>

{#snippet card(o: Off)}<article class="dcard ocard" data-ent="off:{o.n}" use:rowsOn={['off:' + o.key, () => offeringRowsOf(o)]}><div class="ocard-fig"><IsoModel kind={kindOfOffering(o.n, o.fam)} warn={o.life === 'deprecated'} /></div><!-- the label line is always there, so titles in one row line up --><span class="ocard-cat" data-cat={catOf(o) || undefined}>{catOf(o) || 'no interface'}</span><h3><a href={detailHref('off', o.n)}>{o.n}</a>{#if o.life === 'deprecated'}{' '}<span class="tag warn">deprecated</span>{/if}</h3>{#if o.summary}<p class="more ocard-sum" title={o.summary} data-owner-text>{o.summary}</p>{/if}
    <p class="more" data-used-by={o.consumers}>Run by {teamOf(o)}{#if fromStarter(o)}{' '}<span data-starter={o.n}>· from the {STARTER_LABEL}</span>{/if} · {usedBy(o)}</p>{#if where(o)}<p class="more" data-avail={o.n}>{where(o)}</p>{/if}{#each rows['off:' + o.key] ?? [] as r, i (i)}<p class="more" data-block-row>{r}</p>{/each}
    <details class="md ocard-ch"><summary>What you can choose</summary><Shape {o} /></details>
    <div class="actions"><Act action={ownWant('edit', `request ${o.n}`)} class="btn primary" href={requestHref(o.n, svc)} data-request={o.n}>Request</Act></div></article>{/snippet}

<PageHeader title="Offerings" asOf={catalog.asOf || undefined} />
<p class="purpose">Add a database, cache or queue to a service, or start a new service.</p>
<!-- the way to offer something sits under the purpose, where a platform team looks first (cold test 9, C18); each tab names
     its own kind (flow audit M8: Start a new service once showed the offerings one) -->
{#if tab === 'start'}<p class="more off-foot" data-foot="start">To offer a golden path to other teams, go to Build: <a href="#/build/catalog?open=golden">Manage golden paths in Build</a></p>{:else}<p class="more off-foot" data-foot="add">To offer something to other teams, go to Build: <a href="#/build/catalog">Manage offerings in Build</a></p>{/if}
<p class="more" data-goal="my-requests"><a href={goalHref('my-requests')}>Your requests</a>: what your services asked for and where each stands</p>
{#if !noSuch}<p class="more" data-off-counts data-fig="offerings.requestable" data-fig-scope="person" data-fig-value={OF.requestable.state === 'known' ? OF.requestable.total : undefined}><OfferingCount all={OF.all} mine={OF.requestable} label={fcat || ffam ? fcat || famLabel(ffam) : ''} /></p>{/if}
<Tabs items={[['Add to a service', withQ('#/offerings', { tab: '' }), OF.requestable.state === 'known' ? OF.requestable.total : null, 'add', 'offerings.requestable'], ['Start a new service', withQ('#/offerings', { tab: 'start' }), GF.state === 'known' ? GF.total : null, 'start', 'catalog.golden']]} cur={tab} />
{#if svc && tab === 'add'}<p class="callout" role="status" data-adding-to={svc}>Adding to <b>{svc}</b>: pick an offering, then Request. <a href={withQ('#/offerings', { for: '', svc: '' })}>Browse without a service</a></p>{/if}
{#if catalog.partial}<p class="more" data-partial="1" title={catalog.limits.join('; ')}>Pacto could not read every source, so an item missing here is unknown. <a href="#/sources">See which sources did not answer</a>, or ask your platform team.</p>{/if}
{#if tab === 'start'}
  <!-- R6-20 (RC32): one filter state for the page: what waits to be offered names no category yet, so under a filter it is
       counted with the way back, never listed as if the filter kept it -->
  {#if mineToOffer && (fcat || ffam) && (DAll.state !== 'loading' && (DAll.state !== 'known' || DAll.total))}<p class="more" data-pending-hidden {...figAttrs('drafts.pending', 'golden-path,offering')}>Waiting to be offered and not in a category yet: <FactFig f={DAll} />. <a href={withQ(hrefFor('/offerings'), { cat: '', fam: '' })}>Clear the filter to see them</a></p>{/if}
  {#if mineToOffer && DGp.state === 'known' && DGp.total && !fcat && !ffam}<section class="card" data-pending-list="golden-path" aria-labelledby="pend-golden-path"><h2 class="h4" id="pend-golden-path">Waiting to be offered <span class="more" {...figAttrs('drafts.pending', 'golden-path')} data-fig-value={DGp.state === 'known' ? DGp.total : undefined}><FactFig f={DGp} many={'golden paths'} /></span></h2><FactList k="drafts.pending" at={{ object: 'golden-path' }} page="pgp" label="golden paths waiting to be offered">{#snippet list(rows)}<ul class="rows">{#each served(rows, waitGpAll) as p (p.id)}<li data-pending={p.name}><a class="t1" href={detailHref('gp', p.name)}>{p.name}</a> <span class="tag">pending</span><span class="s">{p.said}</span></li>{/each}</ul>{/snippet}</FactList></section>{/if}
  {#if !fcat && !ffam}{@const ow = onWay(waitGpAll, DGp)}{#if ow?.length}<p class="more" data-on-way="golden-path">On its way, not read back yet: {ow.join(', ')}</p>{:else if !ow && waitGpAll.length}<p class="more" data-on-way-unknown="golden-path">{DGp.state === 'loading' ? 'Reading whether the server holds' : 'Pacto cannot tell whether the server holds'} {waitGpAll.map((w) => w.name).join(', ')} yet</p>{/if}{/if}
  <header class="gp-h"><h2 class="vh">Golden paths</h2><p class="more" data-gp-is>{GP_IS}</p></header>
  {#if G.length}<div class="cards gpcards">{#each G as g (g.key)}<article class="dcard ocard" data-ent="gp:{g.n}" use:rowsOn={['gp:' + g.key, () => goldenRowsOf(g.key)]}><div class="ocard-fig"><IsoModel kind={g.shape ? `golden-path-${g.shape}` : 'golden-path'} /></div><h3><a href={detailHref('gp', g.n)}>{g.n}</a> <span class="more">{g.v}</span></h3><p data-gp-what>{g.summary || 'Open it to see what it gives a new service.'}</p><p {...figAttrs('golden.services', g.n)} class="more">Run by team {g.pub || PLATFORM} · <FactFig f={fact('golden.services', { object: g.n })} /> started from it</p>{#each rows['gp:' + g.key] ?? [] as r, i (i)}<p class="more" data-block-row>{r}</p>{/each}
    <div class="actions"><Act action={ownWant('request', `a new service from ${g.n}`)} class="btn primary" href={startHref(g.n)} data-gp-start={g.n}>Start from it</Act></div></article>{/each}</div>
  {:else}<Empty title="No golden path yet" why="Your platform team adds them in Build." act={door(may({ owner: PLATFORM, verb: 'publish' })) ? { label: 'Add one in Build', href: cfHref('golden-path', 1) } : null} />{/if}
{:else}
  {#if mineToOffer && DOff.state === 'known' && DOff.total && !fcat && !ffam}<section class="card" data-pending-list="offering" aria-labelledby="pend-offering"><h2 class="h4" id="pend-offering">Waiting to be offered <span class="more" {...figAttrs('drafts.pending', 'offering')} data-fig-value={DOff.state === 'known' ? DOff.total : undefined}><FactFig f={DOff} many={'offerings'} /></span></h2><FactList k="drafts.pending" at={{ object: 'offering' }} page="pop" label="offerings waiting to be offered">{#snippet list(rows)}<ul class="rows">{#each served(rows, waitAll) as p (p.id)}<li data-pending={p.name}><a class="t1" href={detailHref('off', p.name)}>{p.name}</a> <span class="tag">pending</span><span class="s">{p.said}</span></li>{/each}</ul>{/snippet}</FactList></section>{/if}
  {#if !fcat && !ffam}{@const ow = onWay(waitAll, DOff)}{#if ow?.length}<p class="more" data-on-way="offering">On its way, not read back yet: {ow.join(', ')}</p>{:else if !ow && waitAll.length}<p class="more" data-on-way-unknown="offering">{DOff.state === 'loading' ? 'Reading whether the server holds' : 'Pacto cannot tell whether the server holds'} {waitAll.map((w) => w.name).join(', ')} yet</p>{/if}{/if}
  {#if cats.length || fams.length}<div class="bar off-filt" aria-label="Filter by interface">{#if cats.length}<div class="off-fr"><span class="off-fl">Category</span><Fsegs key="cat" opts={cats.map((c) => [c, c])} /></div>{/if}{#if fams.length}<div class="off-fr off-fam"><span class="off-fl">Type</span><Fsegs key="fam" opts={fams.map((c) => [c, famLabel(c)])} /></div>{/if}</div>{/if}
  {#if can.length === 0 && (fcat || ffam)}<Empty title="No offering implements" name={fcat || famLabel(ffam)} why="Pick another category or family, or clear the filter." act={{ label: 'Clear the filter', href: withQ(hrefFor('/offerings'), { cat: '', fam: '' }) }} />
  {:else if can.length === 0}<Empty title="Nothing to request yet" why="Your platform team offers databases, caches and queues in Build." act={{ label: 'Offer something in Build', href: hrefFor('/build/catalog') }} />
  {:else}<h2 class="vh">Offerings you can add</h2><div class="cards offcards">{#each groupsOf(can).flatMap((g) => g.items) as o (o.key)}{@render card(o)}{/each}</div>{/if}
  {#if OF.requestable.state === 'known'}<Pager k="pk" n={OF.requestable.total} per={LIMIT} p={pk} label="Offerings" unit="offerings you can request" />{/if}
  {#if !noSuch && (NA.state !== 'known' || NA.total)}<details class="md" data-not-available={NA.state === 'known' ? NA.total : NA.state}><summary>Not available to you: <span {...figAttrs('offerings.notAvailable')}><FactFig f={NA} /> (<FactFig f={OF.unavailable} bare /> declared{#if OF.found.state !== 'loading' && (OF.found.state !== 'known' || OF.found.total)}, <FactFig f={OF.found} bare /> Pacto found running{/if})</span></summary><!-- RC12: the fold lists the rows of the very fact its summary counts (offerings.notAvailable), paged on the server --><FactList k="offerings.notAvailable" at={naAt} per={25} page="nap" label="offerings not available to you" cls="rows">{#snippet row(r)}{@const e = entityOfRow(r)}{@const o = offOf.get(e.key)}{@const n = o?.n ?? e.name}{#if o}<li class={o.prov === 'inferred' ? 'muted' : ''}><a class="t1" href={detailHref('off', n)}>{n}</a><span class="s">{why(o)}</span></li>{:else}<li><a class="t1" href={detailHref('off', n)}>{n}</a><span class="s">open it for why it is not available to you</span></li>{/if}{/snippet}</FactList></details>{/if}
{/if}
