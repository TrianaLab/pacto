<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import { possessive } from '../../kit/words.ts';
  import { fact, factSaid } from '../../data/fact.svelte.ts';
  import WhoCan from '../../kit/WhoCan.svelte';
  import { FOUND_VERB, foundHome } from '../../data/flows/found.ts';
  import { availNote, availStyle } from '../../data/flows/states.ts';
  import { toneOf } from '../../data/states.ts';
  import { ownWant, writeDoor } from '../../kit/acting.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import Act from '../../kit/Act.svelte';
  import { envName } from '../../data/envName.svelte.ts';
  import NotFound from '../../kit/NotFound.svelte';
  import type { Snippet } from 'svelte';
  import { may, door } from '../../data/flows/perm.ts';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  // viewOffering() with what its later wrappers add: who requests the offering and where its resources run,
  // what a consumer may set, its consumers, its cost, the fields the next provider version drops, its Audit log and its
  // History. A declared offering reads fleet-entity-detail; an inferred one is only its catalog card until a person
  // offers it in Build. The Offerings page only reads (#600 M16 phase 13b-2): Request is its one action, and whoever may
  // change the offering gets Edit in Build. Build's page of the same offering (arrives/BuildOfferPage) draws this shell
  // with its editors in edit: the owner, the removals, the accept, the binding editor, availability and pending drafts.
  // The engine that provisions it comes from the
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
  import Metrics from '../../kit/Metrics.svelte';
  import KdHist from './KdHist.svelte';
  import Versions from '../changes/Versions.svelte';
  import { settingsWords, providedBy, type Implementation, offeringCode, offeringOwner, offeringDecides, requestHref, requestResultHref, usedByText, withFacts, worksIn, worksInText, type OfferingPage, starterNote } from '../../data/flows/reads.ts';
  import SetupPanel from '../../kit/SetupPanel.svelte';
  import Impl from './Impl.svelte';
  import { labelOf } from '../../kit/SchemaForm.svelte';
  import StepDown from '../../kit/StepDown.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { plural, withQ, detailHref, asOfText, complianceTone, complianceWord, money, pageParam, stepDownCrumb, stepDownHref, levelOf } from '../../kit/kit.ts';
  import { copyText, type CodeSpec } from '../../ui.svelte.ts';
  import type { Route } from '../../router.ts';

  // Build's editors, drawn in this shell's places (absent on the Offerings page)
  type Edit = { dels: DelItem[]; primary?: Snippet; more?: Snippet; drafts?: Snippet; impl?: Snippet<[Implementation, string, number]>; avail?: Snippet; todo?: Snippet<[Snippet]> };
  let { page, name, route, mine = null, edit = null }: { page: OfferingPage | null; name: string; route: Route; mine?: Set<string> | null; edit?: Edit | null } = $props();
  const tab = $derived(route.query.get('tab') === 'built' ? 'built' : route.query.get('tab') === 'history' ? 'history' : 'overview');
  const seeHref = $derived(`#/offerings/${encodeURIComponent(name)}`), editHref = $derived(`#/build/offer/${encodeURIComponent(name)}`);
  const base = $derived(edit ? editHref : seeHref);
  // the offering with its detail's users, so Used by reads the same here as on its card
  const cs = $derived((page?.d?.offering?.consumers.items ?? []).filter((c, i, all) => all.findIndex((x) => x.consumer.label === c.consumer.label) === i).map((c) => ({ ...c, _muted: false })));
  // Used by and "N services request it" read one count (flow audit B1): the server's distinct services over every row
  // (TODO PR #680: offering.consumers.services), else the services the table lists, once each
  const o0 = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const o = $derived(o0 && page?.d?.offering ? { ...o0, consumers: (page.d.offering.consumers as { services?: number }).services ?? cs.length } : o0);
  const d = $derived(page?.d?.offering);
  const inferred = $derived(o?.prov === 'inferred');
  // the consumers as table rows (the table marks muted rows; a consumer is never muted)
  // each service once, so the table's rows equal Used by (an item per version or environment folds into its service)
  const envs = $derived(d?.availability.byEnvironment ?? []);
  // where it works, in the card's wording: its bindings first, then where it was seen available
  const works = $derived(o ? worksIn(o) : 'unknown');
  // the offering's 30-day cost in each currency an OpenCost source reports for it (none: every figure Unknown)
  const costAm = $derived((page?.cost?.items ?? []).find((r) => !r.unknown && o && (r.key === o.key || r.key.replace(/^offering:/, '').split('/').pop() === o.n))?.amounts ?? []);
  const costSrc = (cur: string) => (page?.cost?.sources ?? []).filter((x) => x.currencies?.includes(cur)).map((x) => x.id.replace(/^opencost:/, '')).join(' and ');
  const prov = $derived(d?.providers.items?.[0]);
  const engine = $derived((page?.engines ?? []).find((e) => /crossplane/i.test(e.name)));
  // the reference a person copies: the declared offering's published one, or the record an inferred one was read from
  const ref = $derived(inferred ? (o?.ref ?? '') : prov?.consume?.ref ? `${prov.consume.ref}:${prov.currentRevision?.version ?? o?.v ?? ''}` : '');
  // what it needs and serves, from block get's summary: the same rows its card reads
  const rows = $derived(page?.block?.rows ?? []);
  const code = $derived<CodeSpec | null>(o?.snippet ? offeringCode(o, page?.decl, `pacto fleet entities --kind offering --text ${o.n}`, 'pacto_fleet_get') : prov?.consume?.yaml ? { title: name, ref: prov.consume.ref ?? '', cmd: `pacto fleet entities --kind offering --text ${name}`, mcp: 'pacto_fleet_get', files: [{ name: 'pacto.yaml', kind: 'what a service adds to its contract', text: prov.consume.yaml }] }
    : page?.record ? { title: name, ref: o?.ref ?? '', cmd: `pacto fleet get ${o?.key ?? name}`, mcp: 'pacto_fleet_get', files: [{ name: 'pacto.yaml', kind: 'the inferred record Pacto read, not accepted', text: page.record }] } : null);
  const left = $derived<FocusNode[]>(cs.map((c) => ({ label: c.consumer.label, sub: [c.compatibility ? `accepts ${c.compatibility}` : '', `the service itself: ${complianceWord(c.consumer.status).toLowerCase()}`].filter(Boolean).join(' · '), tone: complianceTone(c.consumer.status), /* audit r3 W32 (RC40): the mark is the requester's own compliance, said so where it sits, never the range's fit */ ent: 'svc:' + c.consumer.label, href: detailHref('svc', c.consumer.key), edge: { label: 'requests' } })));
  // an inferred offering runs nowhere yet: its one node is where Pacto read it from (the producer and its source object);
  // R7-05 (RC06): a row that names no environment is no environment (runsInEnvs): it only makes the answer partial, never a box
  const right = $derived<FocusNode[]>(inferred ? [{ label: o!.pub || 'a producer', sub: o!.xrd ? 'a definition Pacto found running' : o!.src, tone: 'inferred', href: o!.xrd ? '#/sources?focus=src:crossplane' : undefined, edge: { label: 'read from', style: 'dash' } }] : envs.filter((e) => !!e.environment).map((e) => ({ label: envName(e.environment ?? ''), sub: `${e.reporting} of ${e.targets} reporting${availNote(e.state)}`, tone: toneOf('offeringEnv.state', e.state), edge: { label: 'provisions', style: availStyle(e.state) } })));
  // the environments and the places no environment names are served (pkg/facts offering.runsIn, .unplaced)
  const RI = $derived(fact('offering.runsIn', { object: name })), UP = $derived(fact('offering.unplaced', { object: name }));
  const runsSaid = $derived.by(() => {
    const at = RI.state === 'loading' ? 'where its resources run is being read' : RI.state !== 'known' ? 'where its resources run is unknown' : RI.total ? `resources run in ${RI.rows.map(rowText).map((e) => envName(e) || e).join(', ')}` : 'no environment reports its resources running';
    return UP.state !== 'known' && UP.state !== 'loading' ? `${at}; whether a place no environment names reports them is unknown` : UP.state === 'known' && UP.total ? `${at}; ${factSaid(UP)} Pacto cannot tie to an environment also ${UP.total === 1 ? 'reports' : 'report'} them` : at;
  });
  const answer = $derived(!d ? (inferred ? `Nobody requests ${name} yet: it is not consumable until a person accepts it.` : `Pacto could not read who requests ${name}, so its consumers are unknown.`)
    // the services that request it, once each: the count Used by reads (cold test 2, C10)
    : `${plural(o!.consumers, 'service')} ${o!.consumers === 1 ? 'requests' : 'request'} it${o!.hidden ? ` and ${plural(o!.hidden, 'more')} you cannot see` : ''}; ${runsSaid}${availNote(d.availability.state, ', availability ')}.`);
  // R4-05 (RC06): where its resources run, from the one rule the card reads, environments named from the platform map
  // who may change it gets one link to Build's page of it; an inferred one is offered by the platform team
  // Edit in Build is a door: offered while the answer loads, Build's own actions read it again (RC85)
  const mayEdit = $derived(!!o && door(may({ owner: offeringOwner(o) || '\u0000', verb: 'publish' })));
  const starter = $derived(o ? starterNote(o) : '');
  const pageN = $derived(pageParam('page', Infinity, route.query));
  // U28: Build's How it is built is levels 2 to 5 in place, one at a time (?lv=): the trail, the level's tag and its step
  // down read the one level of the address
  const lv = $derived(edit && tab === 'built' ? levelOf(route.query) : 2);
  const back = $derived(route.query.get('back') ?? ''), from = $derived(route.query.get('from') ?? '');
  const impl0 = $derived(page?.d?.entity.implementation);
  const lvWhat = $derived(lv === 2 ? name : lv === 3 ? impl0?.interface.name ?? '' : lv === 4 ? (impl0 ? providedBy(impl0)[0]?.adapter ?? '' : '') : '');

</script>

<!-- V17 (RC49): each service's request of this offering has one lasting page, linked from every row -->
{#snippet reqCell(c: (typeof cs)[number])}<a href={requestResultHref(c.consumer.label, name)} data-req-result={c.consumer.label}>Is it ready?</a>{/snippet}

{#if !o}
  <NotFound kind="Offering" {name} back={edit ? ['The catalog', '#/build/catalog'] : ['Offerings', '#/offerings']} />
  <!-- R16-07 (RC46): on Build's page (edit), one that exists only as a proposal lists that proposal, the page a draft's See the
       draft opens (data/draftPage.ts ownPage), never only "not live yet" -->
  {@render edit?.drafts?.()}
{:else}
  <Crumb parts={edit ? [['Build', '#/build'], ...stepDownCrumb(route.query, name)] : [['Offerings', '#/offerings'], [name]]} level={edit ? lv : undefined} />
  {#if edit && tab !== 'history' && !inferred && impl0}<!-- R12-33 (RC90): the one How is this made? step down on the offering's overview too, never only behind its tab --><!-- the level shown and its step down stay in view while its part is scrolled to --><div class="lv-bar" data-lv-bar={lv}><StepDown n={lv} what={lvWhat} href={lv < 5 ? stepDownHref(name, back, from, lv + 1) : ''} /></div>{/if}
  <PageHeader title={name} hClass={inferred ? 'inferred-h' : undefined} drafts={edit ? undefined : false} owner={inferred ? undefined : offeringOwner(o)} claims={inferred ? undefined : o.owners} decides={offeringDecides(o)} verdict={inferred ? 'Not available to request until a person accepts it.' : d ? `${usedByText(o, mine)}.` : undefined} {code} dels={edit?.dels ?? []} tabs={{ items: [['Overview', withQ(base, { tab: '' }), null, 'overview'], ['How it is built', withQ(base, { tab: 'built' }), null, 'built'], ['History', withQ(base, { tab: 'history' }), null, 'history']], cur: tab }}>{#snippet status()}<PubChip {o} />{/snippet}{#snippet sub()}offering{/snippet}{#snippet primary()}{#if edit}{@render edit.primary?.()}{:else if !inferred && o.requestable}<Act action={ownWant('edit', `request ${name}`)} class="btn primary" href={requestHref(name, route.query.get('for') ?? route.query.get('svc') ?? '')} data-request={name} title="Adds {name} to one of your services">Request</Act>{:else if !inferred}<!-- R8-11 (RC02): the ask is a working one, a request to a named member of the owning team (WhoCan), never a page that says nothing was sent --><span class="more" data-ask-why data-ask-access={name}>You cannot request {name} yet: team {offeringOwner(o)} grants access.</span> <WhoCan owner={offeringOwner(o)} what="grant me access to {name}" bare />{/if}{/snippet}{#snippet actions()}{#if edit}<a class="btn" href={seeHref} data-see-teams={name}>See it as teams see it</a>{:else if inferred}<!-- R11-29 (RC37): a found offering is offered where every found item is brought in (data/flows/found.ts foundHome), from its own page for every reader: off team platform the offer is a draft they sign --><Act action={writeDoor({ owner: PLATFORM, verb: 'publish', what: name })} class="btn" href={foundHome('offering', name)} data-edit-build={name}>{FOUND_VERB.offering} in Build</Act>{:else if mayEdit}<a class="btn" href={editHref} data-edit-build={name}>Edit in Build</a>{/if}{/snippet}{#snippet more()}{#if !inferred}<a class="ovm-i" href="#/changes?offering={encodeURIComponent(name)}&event=unavailable" title="Who breaks if every provider of {name} goes down at once">Impact if unavailable</a>{/if}{@render edit?.more?.()}{#if ref}<button type="button" class="ovm-i" data-copyref={ref} onclick={() => copyText(ref, 'Reference copied')}>Copy reference</button>{/if}{/snippet}</PageHeader>
  {#if starter}<p class="more" data-starter-note={name}>{starter}</p>{/if}
  {@render edit?.drafts?.()}
  {#if tab === 'built'}
    {#if page?.d?.entity.implementation}{@const impl = page.d.entity.implementation}{@const asks = o.tune.map((t) => labelOf(t.k).toLowerCase()).join(', ')}{#if edit?.impl}{@render edit.impl(impl, asks, lv)}{:else}<Impl {impl} {name} {asks} />{/if}
    {:else}<p class="more" data-impl-none="1">{inferred ? `${name} was found running: how it is built is known once a person accepts it.` : `${name} implements no interface Pacto holds, so what teams ask for is its own parameters.`}</p>{/if}
    <!-- audit r3 W22 (RC26): below the offering's level (?lv=3 to 5) the page shows that level's own view alone -->
    {#if lv === 2}{#if engine}<p class="more off-who">Pacto creates the request; {possessive(engine.name)} <Term k="producer" text="producer" /> creates the resource with its own cloud identity, limited to what this offering allows: the <a href="#off-accounts" data-accounts-link>cloud accounts it may reach</a>{edit ? ', which you change here' : ''}. <a href="#/sources?focus=src:crossplane&offering={encodeURIComponent(name)}" data-identity-link>Each producer's cloud identity</a></p>{/if}
    {#if !inferred}{#if edit?.avail}{@render edit.avail()}{:else}<p class="more" data-works-in={name}>{o ? worksInText(o) : 'Where it works is unknown'}.</p>{/if}
    <section class="card off-gone" aria-labelledby="og-h" data-arrives="510-S10"><h2 class="h4" id="og-h">Fields the next <Term k="producer" text="producer" /> version drops</h2><p class="more">No next version is published yet. Once one is, Pacto compares it with the installed one and lists the fields it drops. Requests keep working on the installed version.</p></section>
    {#if ref}<SetupPanel {ref} tool={name} />{/if}{/if}{/if}
  {:else if tab === 'history'}
    <!-- R12-17 (RC33): the offering's Metrics strip in the slot every object page draws it, before its Audit log: the changes of the services that use it -->
    <Metrics services={cs.map((c) => c.consumer.label)} label={name} /><AuditSection page={page!.audit} objs={[name]} ref="offering/{name}" />
    <KdHist kind="offering" id={name} source={prov?.consume?.ref} />
  {:else}
    {#if o.summary}<p class="purpose" data-owner-text>{o.summary}</p>{/if}
    {#each rows as r, i (i)}<p class="more" data-block-row>{r}</p>{/each}
    <dl class="kv off-over"><dt>What you can choose</dt><dd>{o.tune.length ? o.tune.map((t) => labelOf(t.k)).join(' · ') : 'nothing: the platform fixes every value'}</dd>{#if !inferred}<dt>Works in</dt><dd data-avail>{works}</dd>{/if}</dl>
    {#snippet fig()}<Fig question="Who uses {name}, and where do its resources run?" {answer}>
      <Focus spec={{ center: { label: name, sub: [o.v || (inferred ? 'not accepted' : ''), settingsWords(o.fixed.length, o.tune.length)].filter(Boolean).join(' · '), tone: inferred ? 'inferred' : 'accent', ent: 'off:' + name }, lt: 'Requested by', rt: inferred ? 'Read from' : 'Resources', left, right }} />
    </Fig>{/snippet}
    <!-- Build's page lays its owner's to do rail beside the drawing; the Offerings page draws the drawing alone -->
    {#if edit?.todo && !inferred}{@render edit.todo(fig)}{:else}{@render fig()}{/if}
    <!-- V07 (RC06): the one versions list sits on the Overview, as on a service's: below the drawing, so the list, which draws
         once the server answers it, never pushes the drawing down after the page has drawn -->
    {#if prov?.service}<Versions what="{name} versions" used="in use" note="The version of what runs. The interface it implements keeps its own version, on How it is built." of={prov.service.label} offering={name} />{/if}
    <Tv><Table label="Used by" page={pageN} rows={cs} cols={[{ l: 'Service', w: '40%', v: (c) => c.consumer.label }, { l: 'Accepts', w: '30%', v: (c) => c.compatibility || 'any version' }, { l: 'Request', w: '30%', cell: reqCell }]} /></Tv>
    <div class="folds"><Fold title="What a service may set">{#snippet summary()}{o.tune.length ? 'the parameters below; anything else is refused' : 'nothing: the platform fixes every value'}{/snippet}<Shape {o} big /></Fold></div>
    {#if !inferred}<section class="sec cost-sec" aria-labelledby="cost-h-{name}"><h2 class="h4" id="cost-h-{name}">Cost <span class="more">last 30 days · from OpenCost{d ? ' · as of ' + asOfText(page?.cost?.meta?.asOf || d.availability.asOf || page?.d?.meta.asOf) : ''}</span></h2><ul class="rows">{#each costAm as a (a.currency)}<li><span class="t1">Resources of {name}{costAm.length > 1 ? ' in ' + a.currency : ''}</span><span class="r">{money(a.amount, a.currency)}</span><span class="s">from OpenCost on {costSrc(a.currency)}{page?.cost?.meta?.asOf ? ' · as of ' + asOfText(page.cost.meta.asOf) : ''}</span></li>{:else}{#each envs as e (e.environment)}<li><span class="t1">{e.environment || 'no environment named'} · {plural(e.targets, 'target')}</span><span class="r"><Sw status="unknown" word="Unknown" /></span><span class="s">OpenCost has no price for it</span></li>{/each}{/each}</ul><p class="more">{costAm.length ? 'A figure OpenCost does not report stays Unknown' : 'Every figure is Unknown until OpenCost prices it'}, and Pacto never estimates one. Managed services stay Unknown until <a href="#/settings">Cloud costs</a> is configured.</p></section>{/if}
  {/if}
{/if}

<style>
  .lv-bar { position: sticky; inset-block-start: calc(var(--navbar-h) + var(--story-bar, 0px)); z-index: var(--z-sticky); background: var(--c-bg); padding-block: var(--sp-1); }
</style>
