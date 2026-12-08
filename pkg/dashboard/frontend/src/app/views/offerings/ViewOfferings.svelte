<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  // The mockup's viewOfferings(): the catalog teams request from, offerings and golden paths in two tabs. Each offering is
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
  import { fmt, plural, q, withQ, detailHref, navTo, pageParam } from '../../kit/kit.ts';
  import { api } from '../../../lib/api.ts';
  import { forget } from '../../data/core.ts';
  import { whyText } from '../../data/errors.ts';
  import { runSignedWrite, resumeSignedWrite } from '../../data/signedWrite.ts';
  import { untrack } from 'svelte';
  import { toast } from '../../ui.svelte.ts';
  import type { AuditPage } from '../../../lib/api.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import Pager from '../../kit/Pager.svelte';
  import Fsegs from '../entity/Fsegs.svelte';
  import { facetsOf, groupsOf } from '../../data/api/canonical.ts';
  import ImportCanonical from './ImportCanonical.svelte';
  import { catalogObjects, factsOf, withFacts, LIMIT, type Catalog, type Facts, type Gp } from '../../data/api/offerings.ts';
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
  // the interface categories and families the filters offer, and the ones the address picks
  const { cats, fams } = $derived(facetsOf(catalog.ifaces ?? null));
  const fcat = $derived(route.query.get('cat') ?? ''), ffam = $derived(route.query.get('fam') ?? '');
  const page = $derived(pageParam('page'));
  // the server's page of declared offerings this tab shows (?pk=), when the catalog declares more than one page holds
  const pk = $derived(pageParam('pk', Infinity, route.query));
  // a catalog template Pacto may accept, for a person who may accept it: the drawer plans the declaration (fleet-declare,
  // serviceKey template:<namespace>/<name>) and publishes it signed by the person, or saves a draft where the host cannot sign
  const acceptHref = (g: Gp) => (g.acceptable && frame.caps?.declareTemplate ? withQ('#/offerings', { tab: 'golden-paths', accept: g.key }) : '');
  // Accept as golden path signs in place, as the mockup's button does, and toasts what it wrote; a shared ?accept= opens
  // the drawer that says the same
  const accepting = $derived(gp ? G.find((g) => g.key === route.query.get('accept') && g.prov === 'inferred') : undefined);
  let busy = $state(false);
  let result = $state<{ ok: boolean; text: string; code?: string } | null>(null);
  // the write the plan allows: signed by the person after a fresh sign-in that comes back here with ?signed=, else a draft
  const keepGp = (intent: string) => `pacto-accept-gp:${intent}`;
  async function accepted(g: Gp, intentDigest: string, mode: 'sign' | 'draft') {
    const r = await api.fleetDeclareAccept({ serviceKey: g.key, intentDigest, mode });
    if (r.refusal) { result = { ok: false, code: r.refusal.code, text: r.refusal.message || 'Pacto refused it' }; return; }
    forget();
    result = { ok: true, text: r.draft ? `Saved as ${r.tag || 'a draft'}: a person signs it before ${g.n} is a golden path` : `${g.n} is a declared golden path, signed by you${r.published ? `: ${r.published}` : ''}` };
  }
  async function runAccept(f: () => Promise<string | null>) {
    busy = true; result = null;
    try { const stop = await f(); if (stop) result = { ok: false, text: stop }; } catch (e) { result = { ok: false, text: whyText(e) }; } finally { busy = false; if (result) toast(`${result.code ? result.code + ': ' : ''}${result.text}`, 6000); }
  }
  const acceptGp = (g: Gp) => runAccept(async () => {
    const p = await api.fleetDeclare({ serviceKey: g.key });
    if (p.refusal || !p.plan) { result = { ok: false, code: p.refusal?.code, text: p.refusal?.message || 'Pacto has no plan to accept it' }; return null; }
    return runSignedWrite(p, { verb: 'accept', key: keepGp, keep: { key: g.key }, back: (i) => withQ('#/offerings', { tab: 'golden-paths', accept: g.key, signed: i }), draft: (i) => accepted(g, i, 'draft') });
  });
  // back from the signing login: planned again and signed only when the person is signed in and the plan still matches
  $effect(() => {
    const signed = route.query.get('signed'), g = accepting;
    if (!signed || !g) return;
    untrack(() => runAccept(() => resumeSignedWrite(signed, { verb: 'accept', key: keepGp, replan: () => api.fleetDeclare({ serviceKey: g.key, intentDigest: signed }), sign: () => accepted(g, signed, 'sign') })));
  });
  const portalOf = (g: Gp) => g.pub.split(' (')[0] || 'its catalog';
</script>

{#snippet card(o: (typeof O)[number])}<article class="dcard {o.prov === 'inferred' ? 'muted' : ''}" data-ent="off:{o.n}" use:seen={o}><h3><a href={detailHref('off', o.n)}>{o.n}</a> <span class="more">{o.v}</span>{#if o.life === 'deprecated'}{' '}<span class="tag warn">deprecated</span>{/if}</h3>{#if o.iface}<p class="more off-impl">implements <a href="#/interfaces/{encodeURIComponent(o.iface)}">{o.iface}</a></p>{/if}<p><PubChip {o} /> <span class="more">{#if o.xrd}<Term k="xrd" /> <span class="mono">{o.src}</span>{:else}{o.src}{/if}</span></p><Shape {o} />
      <div class="users"><span class="more">{#if o.prov === 'inferred'}not consumable until accepted{:else}{plural(o.consumers, 'service')} {o.consumers === 1 ? 'uses' : 'use'} it{#if o.hidden}, {fmt(o.hidden)} more you cannot see{/if}{/if}</span><span class="tkids">{#each o.cs ?? [] as v (v.n)}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><span class="sq s-{v.st}" data-href={detailHref('svc', v.n)} data-ent="svc:{v.n}" title={v.n} aria-hidden="true" onclick={() => navTo(detailHref('svc', v.n))}></span>{/each}{#if o.cs && o.consumers > o.cs.length}<span class="more">+{fmt(o.consumers - o.cs.length)}</span>{/if}</span></div>
      <div class="actions"><a class="btn" href="#/offerings/{encodeURIComponent(o.n)}" aria-label="Details of {o.n}">Details</a>{#if o.prov === 'inferred'}<a class="btn primary" href="#/offerings/{encodeURIComponent(o.n)}?accept=1">Review and accept</a>{:else}<a class="btn" href="#/offerings/{encodeURIComponent(o.n)}/create?step=1">Request (preview)</a>{/if}</div></article>{/snippet}

<PageHeader title="Offerings" n="{plural(catalog.offTotal, 'offering')}, {plural(catalog.gpTotal, 'golden path')}" asOf={catalog.asOf || undefined}>
  {#snippet actions()}<a class="btn primary bk-newo" href="#/build/new?goal={gp ? 'golden-path' : 'offer'}&step=1"><span aria-hidden="true">+</span>{' '}New {gp ? 'golden path' : 'offering'}</a>{/snippet}
</PageHeader>
<BuiltBy />
<p class="purpose">The catalog teams request from: offerings and golden paths, ready to use. Platform engineers make them in Build.</p>
<Tabs items={[['Offerings', withQ('#/offerings', { tab: '' }), catalog.offTotal, 'offerings'], ['Golden paths', withQ('#/offerings', { tab: 'golden-paths' }), catalog.gpTotal, 'golden-paths']]} cur={tab} />
{#if catalog.partial}<p class="more" data-partial="1" title={catalog.limits.join('; ')}>Pacto could not read every source, so an item missing here is unknown.</p>{/if}
{#if gp}
  <Fig question="Which golden paths created the services in the fleet?" answer="Each path and how many services were created from it. Inferred paths are never offered by Create service.">
    {#if G.length}<div class="cards gpcards">{#each G as g (g.key)}<article class="dcard {g.prov === 'inferred' ? 'muted' : ''}"><h3>{g.n} <span class="more">{g.v}</span></h3><p>{#if g.prov === 'inferred'}inferred from {g.pub}{:else}declared{g.pub ? `, owner ${g.pub}` : ''} · {#if g.sig === 'signed'}<span class="g g-ok">✓</span> signed{:else}<span class="g g-unknown">?</span> {g.sig}{/if}{/if}</p>
      <div class="tree"><span class="troot">{g.n}</span><span class="tkids">{#if !g.created}<span class="more">no services yet</span>{/if}</span></div>
      <p class="more">{plural(g.created, 'service')} created</p>
      <div class="actions">{#if g.prov === 'inferred'}{#if g.url}<a class="btn" href={g.url} target="_blank" rel="noopener">Open in {portalOf(g)}</a>{/if}{#if acceptHref(g)}<button class="btn" type="button" disabled={busy} onclick={() => acceptGp(g)}>Accept as golden path</button>{/if}{:else}<a class="btn primary" href="#/golden-paths/{encodeURIComponent(g.n)}/create">Create service</a>{/if}</div></article>{/each}</div>
    {:else}<div class="empty"><b>No golden paths yet</b><span>A golden path is a template: teams create services from it.</span> <a class="btn primary" href="#/build/new?goal=golden-path&step=1">New golden path</a></div>{/if}
  </Fig>
  <Tv n={G.length}><Table label="Golden paths" {page} rows={G} cols={[{ l: 'Golden path', w: '40%', v: (g) => g.n }, { l: 'Owner or source', w: '30%', v: (g) => g.pub }, { l: 'Signature', w: '30%', v: (g) => (g.prov === 'inferred' ? 'inferred' : g.sig) }]} /></Tv>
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
  {#if catalog.ifaces?.length}<div class="folds"><Fold id="off-ifaces" title="Interfaces">{#snippet summary()}{plural(catalog.ifaces?.length ?? 0, 'interface')} services ask for, each implemented by adapters{/snippet}<ul class="rows">{#each catalog.ifaces as i (i.key)}<li><a class="t1" href="#/interfaces/{encodeURIComponent(i.n)}">{i.n}</a><span class="r">{plural(i.adapters.length, 'adapter')} · {plural(i.offerings.length, 'offering')}</span><span class="s">{i.cat}{i.fam ? ` · ${i.fam}` : ''}{i.v ? ` · ${i.v}` : ''}</span></li>{/each}</ul><div class="actions"><ImportCanonical kind="interface" /></div></Fold></div>{:else if catalog.ifaces === null}<p class="more">Pacto could not read the interfaces, so they are unknown.</p>{:else}<p class="more">No interface yet. <ImportCanonical kind="interface" /></p>{/if}
  <Tv n={O.length}><Table label="Offerings" {page} rows={O} cols={[{ l: 'Offering', w: '25%', v: (o) => o.n }, { l: 'Publisher', w: '20%', v: (o) => o.pub || 'inferred' }, { l: 'Source', w: '35%', v: (o) => o.src }, { l: 'Consumers', w: '9rem', num: true, v: (o) => fmt(o.consumers) }]} /></Tv>
  <Cli s="pacto fleet entities --kind offering" mcp="pacto_fleet_entities" />
{/if}
<AuditSection page={audit} objs={catalogObjects(catalog)} label="the catalog" ref="catalog/platform" />
{#if accepting}{@const close = withQ('#/offerings', { tab: 'golden-paths', accept: '' })}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="drawer-bg" data-close={close} onclick={() => (location.hash = close)}></div><div class="drawer" role="dialog" aria-modal="true" aria-label="Accept {accepting.n} as a golden path"><header><h2>Accept {accepting.n} as a golden path</h2><a class="icon-btn" href={close} aria-label="Close">✕</a></header>
    <div class="body"><p class="lede">Accepting declares the template {portalOf(accepting)} holds as a golden path: one signed contract, published to the registry. Create service then offers it.</p>
      {#if result}<p class="callout {result.ok ? 'ok' : 'warn'}" role={result.ok ? 'status' : 'alert'}>{#if result.code}<b class="mono">{result.code}</b> {/if}{result.text}.</p>{/if}</div>
    <footer><div class="actions"><button class="btn primary" type="button" disabled={busy || !!result?.ok} onclick={() => acceptGp(accepting)}>Accept and sign</button><a class="btn" href={close}>Cancel</a></div></footer></div>
{/if}
