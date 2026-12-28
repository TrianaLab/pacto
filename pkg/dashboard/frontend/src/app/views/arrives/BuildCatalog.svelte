<script lang="ts">
  import type { FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import { bundleOfRow, entityOfRow, draftOfRow } from '../../data/factRows.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import Act from '../../kit/Act.svelte';
  import { objRef, actMay, when } from '../../kit/acting.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { GP_IS } from './arrives.ts';
  // #/build/catalog, The catalog door (maintainer, 2026-12-17: Build has three doors). What teams can use, at level 2:
  // the offerings and golden paths your platform publishes, each opening its Build page where it is changed and drilled
  // into (how it is made: its interface, adapter and producer); Offer to teams and Save as a golden path start the one
  // create flow; what Pacto found and the starter catalog are brought in from here; and one action, Add to the catalog
  // from a reference, imports an interface, an adapter, a producer or a whole catalog. ?import=<kind> opens that import
  // once (the old Offer something and Golden paths addresses land here with their query).
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import ImportCatalog from './ImportCatalog.svelte';
  import ImportCanonical from './ImportCanonical.svelte';
  import MapReview from './MapReview.svelte';
  import CanonEdit from './CanonEdit.svelte';
  import { doorOf, INSTALL_PRODUCER, COMBINE } from '../../kit/vocab.ts';
  import { cfHref, cfAcceptHref, STARTER_SRC, STARTER_LABEL, fromStarter, readMap,  type PlatformMap } from '../../data/builder/reads.ts';
  import { catalogParts, waitingOf, foundItems, FOUND_KIND_SAID, type FoundItem } from '../../data/builder/catalog.ts';
  import { foundSaid } from '../../data/flows/found.ts';
  import { readPending } from '../../data/builder/drafts.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import Empty from '../../kit/Empty.svelte';
  import type { Component } from 'svelte';
  import { offeringFacts, offeringRowsOf, goldenRowsOf, rowsRead, type Catalog } from '../../data/builder/reads.ts';
  import OfferingCount from '../../kit/OfferingCount.svelte';
  import type { Iface } from '../../data/builder/reads.ts';
  import { hrefFor, type Route } from '../../router.ts';

  let { route, cat = null, ifaces = null }: { route: Route; cat?: Catalog | null; ifaces?: Iface[] | null } = $props();
  const door = doorOf('catalog');
  // R7-08 (RC03): the catalog's parts with their figures, a proposal that waits for review listed as waiting (the one
  // drafts read), never under Not offered yet
  let drafts = $state<Awaited<ReturnType<typeof readPending>>>();
  void readPending().then((l) => (drafts = l));
  const parts = $derived(catalogParts(cat, drafts ?? null));
  const offered = $derived(parts?.offered ?? []);
  const found = $derived(parts?.found ?? []);
  const foundGp = $derived(parts?.foundGp ?? []);
  const starters = $derived(parts?.starters ?? []);
  const foundRows = $derived(foundItems(parts));
  // RC12: the found offerings listed under Not offered yet are the served offerings.found rows (keys), the answer its figure
  // counts, by kind; the catalog read dresses the row it holds. A found template is a golden path, its own population,
  // listed apart under its own heading
  const FO = $derived(fact('offerings.found'));
  const foundTpl = $derived(foundRows.filter((x) => x.kind === 'template'));
  // RC46: what waits for review is the served drafts.pending of the kind: its rows are the list, its total the figure
  const DOff = $derived(fact('drafts.pending', { object: 'offering' })), DGp = $derived(fact('drafts.pending', { object: 'golden-path' }));
  const GF = $derived(fact('catalog.golden')), FA = $derived(fact('offerings.all'));
  // RC12: each list under a figure is FactList over that figure's key; the catalog read only dresses a row it holds
  // a row names its offering itself (data/factRows entityOfRow); the read dresses it with what it says of itself, when held
  const offerOf = (row: FactRow) => offered.find((o) => o.key === entityOfRow(row).key);
  // a found row the catalog read holds is drawn under its kind with what accepting it takes; one it does not hold is named,
  // never filed under a kind or offered for acceptance it was never read for
  const foundOf = (row: FactRow): FoundItem | undefined => foundRows.find((x) => x.key === entityOfRow(row).key);
  // RC12: each waiting list is its figure's served drafts.pending rows ('<id> <kind> <name>'), dressed by why it waits
  const waits = (rows: readonly FactRow[], kind: 'offering' | 'golden-path') => { const why = waitingOf(drafts ?? null, kind); return rows.map((r) => { const { id, name: n } = draftOfRow(r); return { n, why: why.get(n) ?? 'waits for review', d: drafts?.drafts?.find((x) => x.id === id) }; }); };
  // R11-07 (RC02): a waiting proposal offers Withdraw as Pending drafts does (kit/PendingDrafts.svelte): the acting kit's
  // draft-withdraw:, asked of its author, offered only to a person who may withdraw it, never a disabled one
  type Wd = { id: string; kind: string; name?: string; author?: string };
  const withdrawOf = (d: Wd) => ({ act: `draft-withdraw:${d.id}`, ref: objRef(d.kind, d.name ?? ''), by: d.author });
  const mayWithdraw = (d: Wd) => when(actMay(`draft-withdraw:${d.id}`, objRef(d.kind, d.name ?? ''), { by: d.author }), { loading: false, allowed: true, refused: false });
  // the producers section loads with the page's first paint, drawn once its code arrived (no raw {#await} in markup)
  let Producers = $state<Component | null>(null);
  void import('../ops/Producers.svelte').then((m) => (Producers = m.default));
  // what each golden path bundles: the served fact (pkg/facts golden.bundled), as its own page draws it
  // Add to the catalog from a reference: one action, four kinds, each with what it adds
  const REFS: [kind: string, t: string, says: string][] = [
    ['interface', 'An interface', 'the fields a team fills, imported exactly as another installation published it'],
    ['adapter', 'An adapter', 'how this platform builds an interface, imported exactly as published'],
    ['producer', 'A producer', 'a Crossplane package that creates the real resources, installed on a cluster'],
    ['catalog', 'A whole catalog', "another installation's signed offerings and golden paths"],
  ];
  const imp = $derived(route.query.get('import') ?? '');
  // an import the address names opens once: that kind's dialog opens, or its row comes into view with its link focused;
  // a producer stays behind the catalog door on its level-5 row (unified audit round 1, U42): Install a producer goes on
  let opened = '';
  $effect(() => { if (imp && imp !== opened) { opened = imp; requestAnimationFrame(() => { const el = document.querySelector<HTMLElement>(`[data-bk-import="${imp}"] button, [data-bk-import="${imp}"] a`); if (el?.tagName === 'BUTTON') el.click(); else { el?.closest('li')?.scrollIntoView?.({ block: 'center' }); el?.focus({ preventScroll: true }); } }); } });
  // ?open=<section> (an old Golden paths address, an anchor) scrolls to that part of the page
  $effect(() => { const o = route.query.get('open'); if (o && cat) requestAnimationFrame(() => document.getElementById(o)?.scrollIntoView?.({ block: 'start' })); });
  // what each card's block needs and serves (a golden path: what it needs and its stacks), read with the page
  let rows = $state<Record<string, string[] | null>>({});
  const rowsOn = (el: HTMLElement, [k, read]: [string, () => Promise<string[] | null>]) => rowsRead(el, read, (r) => (rows[k] = r));
  let map = $state<PlatformMap>();
  void readMap().then((m) => (map = m));
</script>

<!-- a goal that starts on one level of the catalog names it in the breadcrumb (U42): ?import=producer is level 5 -->
<Crumb parts={imp === 'producer' ? [['Build', '#/build'], [door.t, '#/build/catalog'], ['A producer']] : [['Build', '#/build'], [door.t]]} level={imp === 'producer' ? 5 : undefined} />
<PageHeader title={door.t}>{#snippet actions()}<Act action={{ owner: PLATFORM, verb: 'request', what: 'a new offering' }} class="btn primary" data-bk-newo="1" href={cfHref('offer', 1)}>Offer to teams</Act><Act action={{ owner: PLATFORM, verb: 'request', what: 'a new golden path' }} class="btn" data-bk-newg="1" href={cfHref('golden-path', 1)}>Save as a golden path</Act>{/snippet}</PageHeader>
<p class="purpose">What teams can use. Open an offering to see how it is made.</p>
<!-- the combine door reads as a sentence under the purpose: a third header button wraps and its label sits off center -->
<p class="more" data-bk-combine-says><a data-bk-combine="1" href={COMBINE.h}>{COMBINE.t}</a>, for example {COMBINE.ex}.</p>
{#if !cat}<Empty title="Pacto could not read the catalog" why="Its offerings and golden paths are unknown, not none." act={{ label: 'Try again', onclick: () => location.reload() }} />
{:else}
  {@const OF = offeringFacts()}<section class="sec" aria-labelledby="bk-of"><h2 id="bk-of" class="h4">Offerings <span class="more" {...figAttrs('offerings.all')}><FactFig f={FA} bare /></span></h2><!-- one figure for the section: the heading counts what its sentence below counts (offerings.all, requestable plus not available), as Offerings does --><p class="more" data-off-counts {...figAttrs('offerings.requestable')} data-fig-value={OF.requestable.state === 'known' ? OF.requestable.total : undefined}><OfferingCount all={OF.all} mine={OF.requestable} here={false} /></p>
    <FactList k="offerings.all" page="bop" label="Offerings" cls="cards bk-offs">{#snippet row(r)}{@const n = entityOfRow(r).name}{@const o = offerOf(r)}<li class="card bk-off" data-bk-off={n} use:rowsOn={['off:' + n, () => (o ? offeringRowsOf(o) : Promise.resolve(null))]}><a href="#/build/offer/{encodeURIComponent(n)}"><b>{n}</b></a>{#if o}<span class="more">{fromStarter(o) ? `from the ${STARTER_LABEL}` : o.summary || o.src || `published by ${o.pub || 'your platform team'}`}</span>{:else}<span class="more">open it for what it offers and who publishes it</span>{/if}<span {...figAttrs('offering.consumers', n)} class="more">Used by <FactFig f={fact('offering.consumers', { object: n })} /></span>{#each rows['off:' + n] ?? [] as x, i (i)}<span class="more" data-block-row>{x}</span>{/each}</li>{/snippet}{#snippet none()}<Empty title="No offering yet" why="Teams find what the platform offers here." act={{ label: 'Offer to teams', href: cfHref('offer', 1) }} />{/snippet}</FactList>
    {#if DOff.state === 'known' && DOff.total}<h3 class="h4 more" id="bk-wait">Waiting for review <span class="more" {...figAttrs('drafts.pending', 'offering')}><FactFig f={DOff} bare /></span></h3><FactList k="drafts.pending" at={{ object: 'offering' }} page="bwp" label="offerings waiting for review">{#snippet list(rows)}<ul class="rows" aria-labelledby="bk-wait">{#each waits(rows, 'offering') as w (w.n)}<li data-bk-waiting={w.n}><a class="t1" href="#/build/offer/{encodeURIComponent(w.n)}">{w.n}</a><span class="s more">proposed, not published: it {w.why}</span>{#if w.d && mayWithdraw(w.d)}<span class="r"><Act action={withdrawOf(w.d)} class="btn sm" data-bk-withdraw={w.d.id}>Withdraw</Act></span>{/if}</li>{/each}</ul>{/snippet}</FactList>{/if}
    {#if OF.declared?.state === 'known' && FA.state === 'known' && OF.declared.total > FA.total}<p class="more" {...figAttrs('offerings.declared')}><a href="#/offerings">All <FactFig f={OF.declared} /></a></p>{/if}</section>
  <section class="sec" id="golden" aria-labelledby="bk-gp"><h2 id="bk-gp" class="h4">Golden paths <span class="more" {...figAttrs('catalog.golden')}><FactFig f={GF} bare /></span></h2><p class="more" data-gp-is>{GP_IS}</p>
    <FactList k="catalog.golden" page="bgp" label="Golden paths" cls="cards bk-gps">{#snippet row(r)}{@const gn = entityOfRow(r).name}<li class="card bk-gp" data-bk-gp={gn} use:rowsOn={['gp:' + gn, () => goldenRowsOf(entityOfRow(r).key)]}><a href={`#/build/golden-paths/${encodeURIComponent(gn)}`}><b>{gn}</b></a>
      <FactList k="golden.bundled" at={{ object: gn }} per={12} page="gbp" label="what {gn} bundles" cls="pe-chips">{#snippet row(r)}{@const b = bundleOfRow(r)}<li class="pe-chip"><a class="apv" href="#/build/offer/{encodeURIComponent(b.offering)}">{b.offering}</a></li>{/snippet}{#snippet none()}<span class="more">bundles nothing yet</span>{/snippet}</FactList>{#each rows['gp:' + gn] ?? [] as x, i (i)}<span class="more" data-block-row>{x}</span>{/each}</li>{/snippet}{#snippet none()}<Empty title="No golden path yet" why="A golden path starts new services from blocks you combined." act={{ label: 'Save as a golden path', href: cfHref('golden-path', 1) }} />{/snippet}</FactList>
    <!-- R9-09 (RC03): a golden path proposed waits here, as an offering does, from the one drafts read -->
    {#if DGp.state === 'known' && DGp.total}<h3 class="h4 more" id="bk-wait-gp">Waiting for review <span class="more" {...figAttrs('drafts.pending', 'golden-path')}><FactFig f={DGp} bare /></span></h3><FactList k="drafts.pending" at={{ object: 'golden-path' }} page="bwgp" label="golden paths waiting for review">{#snippet list(rows)}<ul class="rows" aria-labelledby="bk-wait-gp">{#each waits(rows, 'golden-path') as w (w.n)}<li data-bk-waiting-gp={w.n}><a class="t1" href={hrefFor(`/build/golden-paths/${encodeURIComponent(w.n)}`)}>{w.n}</a><span class="s more">proposed, not published: it {w.why}</span>{#if w.d && mayWithdraw(w.d)}<span class="r"><Act action={withdrawOf(w.d)} class="btn sm" data-bk-withdraw={w.d.id}>Withdraw</Act></span>{/if}</li>{/each}</ul>{/snippet}</FactList>{/if}</section>
  <section class="sec" id="bring-in" aria-labelledby="bk-bi"><h2 id="bk-bi" class="h4">Bring in what you already run</h2>
    <!-- R12-30 (RC37): one found list, by kind, each kind with its one flow; the offerings' figure is the served offerings.found -->
    <h3 class="h4 more" data-bk-found-h>Not offered yet <span class="more" {...figAttrs('offerings.found')}><FactFig f={FO} bare /></span></h3>{#snippet foundRow(x: FoundItem)}{@const o = found.find((y) => y.key === x.key)}{@const g = foundGp.find((y) => y.key === x.key)}<li class="inf" data-bk-found={x.flow === 'offer' ? x.n : undefined} data-bk-gp-found={x.flow === 'golden-path' ? x.n : undefined}><span class="t1">{#if g}<a href={`#/build/golden-paths/${encodeURIComponent(x.n)}`}>{x.n}</a>{:else}{x.n}{/if}</span><span class="s more">{o ? foundSaid(o) : `a template found in ${g?.pub || 'a catalog'}: it starts new services, so it is saved as a golden path`}</span>{#if x.acceptable}<span class="r"><a class="btn sm" href={cfAcceptHref(x.flow, x.n)} data-bk-accept={x.flow === 'offer' ? x.n : undefined} data-bk-found-flow={x.flow}>{x.verb}</a></span>{/if}</li>{/snippet}<FactList k="offerings.found" page="bfp" label="what Pacto found running that nobody offers">{#snippet list(rows)}{#each (['release', 'xrd'] as const) as k (k)}{@const items = rows.flatMap((r) => foundOf(r) ?? []).filter((x) => x.kind === k)}{#if items.length}<h4 class="h4 more" data-bk-found-kind={k}>{FOUND_KIND_SAID[k]}</h4><ul class="rows">{#each items as x (x.key)}{@render foundRow(x)}{/each}</ul>{/if}{/each}{@const un = rows.filter((r) => !foundOf(r)).map(entityOfRow)}{#if un.length}<p class="more" data-bk-found-unread>Also found: {#each un as u, i (u.key)}{i ? ', ' : ''}<a href="#/offerings/{encodeURIComponent(u.name)}">{u.name}</a>{/each}. Open each for what offering it takes.</p>{/if}{/snippet}{#snippet none()}<p class="more">Pacto found nothing running that nobody offers.</p>{/snippet}</FactList>
    {#if foundTpl.length}<h3 class="h4 more" data-bk-found-kind="template">{FOUND_KIND_SAID.template}</h3><ul class="rows">{#each foundTpl as x (x.key)}{@render foundRow(x)}{/each}</ul>{/if}
    <!-- cold test 17 M9: no empty fold; a starter catalog with nothing left to offer says so in one line -->
    <h3 class="h4 more">The {STARTER_LABEL}</h3>{#if !starters.length}<p class="more" data-bk-starters-done>Every offering in the {STARTER_LABEL} is offered already.</p>{:else}<details class="md"><summary>Starter catalog</summary><ul class="rows">{#each starters as x (x.name)}<li data-bk-starter={x.name}><span class="t1">{x.name} {x.version}</span><span class="s more">{STARTER_SRC[x.name] ?? 'in the starter catalog Pacto ships'}</span><span class="r"><Act action={{ owner: PLATFORM, verb: 'request', what: `an offering from ${x.name}` }} class="btn sm" href="{cfHref('offer', 1)}&use={encodeURIComponent(x.name)}">Start from it</Act></span></li>{:else}{/each}</ul></details>{/if}</section>
  <section class="sec" id="add-ref" aria-labelledby="bk-ar"><h2 id="bk-ar" class="h4">Add to the catalog from a reference</h2>
    <p class="more">Paste where another installation published it. Pacto copies it into your registry by digest and checks who signed it.</p>
      <ul class="rows">{#each REFS as [k, t, w] (k)}<li data-bk-ref-kind={k} data-bk-focus={imp === k ? '1' : undefined}><span class="t1">{t}</span><span class="s more">{w}</span><span class="r" data-bk-import={k}>{#if k === 'catalog'}<ImportCatalog />{:else if k === 'producer'}<a class="btn" href={INSTALL_PRODUCER}>Install a producer</a>{:else}<ImportCanonical kind={k as 'interface' | 'adapter'} />{/if}</span></li>{/each}</ul></section>
  <!-- R4-32 (RC26): the producer and scope level has one home, here; Data sources links to it -->
  <section class="sec" id="producers" aria-labelledby="bk-pr"><h2 id="bk-pr" class="h4">Producers and their scope</h2>{#if Producers}<Producers />{/if}</section>
  <!-- cold test 11 C24: every interface with the adapters that build it, the list Build > Advanced opens (never a loop back) -->
  <section class="sec" id="adapters" aria-labelledby="bk-ad"><h2 id="bk-ad" class="h4">Interfaces and adapters{#if !ifaces}{' '}<span class="more">unknown</span>{/if}</h2>
    <p class="more">An interface is the fields a team fills; an adapter is how this platform builds it.</p>
    <ul class="rows">{#each ifaces ?? [] as i (i.key)}<li data-bk-iface={i.n}><span class="t1">{i.n} {i.v}</span><span class="s more">{i.adapters.length ? `built by ${i.adapters.map((a) => a.slice(a.lastIndexOf('/') + 1)).join(', ')}` : 'no adapter builds it yet'}{i.offerings.length ? ` · used by ${i.offerings.join(', ')}` : ' · used by no offering yet'}</span><span class="r"><CanonEdit kind="interface" name={i.n} /></span></li>{:else}<li class="more">{ifaces ? 'The catalog holds no interface yet: import one from a reference above.' : 'Pacto could not read the interfaces: unknown, not none.'}</li>{/each}</ul></section>
{/if}
<MapReview map={map ?? null} />
