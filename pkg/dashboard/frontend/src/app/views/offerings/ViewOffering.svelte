<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  // The mockup's viewOffering() with what its later wrappers add: who requests the offering and where its resources run,
  // what a consumer may set, its consumers, its cost, the fields the next provider version drops, its Audit log and its
  // History. A declared offering reads fleet-entity-detail; an inferred one is only its catalog card until a person
  // accepts it (?accept=1, through fleet-declare and fleet-declare-accept). The engine that provisions it comes from the
  // fleet's provider detection. Cost and the next provider version's fields are Unknown until a source answers them:
  // both say so and show nothing invented.
  import { untrack } from 'svelte';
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
  import BuiltBy from './BuiltBy.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { offeringDelItems } from '../../kit/del.ts';
  import ContractEdit from './ContractEdit.svelte';
  import Impl from './Impl.svelte';
  import { plural, withQ, pathOf, detailHref, asOfText, complianceTone, money, pageParam } from '../../kit/kit.ts';
  import { openDialog, toast, copyText, type CodeSpec } from '../../ui.svelte.ts';
  import { scope } from '../../kit/scope.ts';
  import { api, type DeclareAcceptAnswer } from '../../../lib/api.ts';
  import { runSignedWrite, resumeSignedWrite } from '../../data/signedWrite.ts';
  import { offeringCode, type OfferingPage } from '../../data/api/offerings.ts';
  import type { Route } from '../../router.ts';

  let { page, name, route }: { page: OfferingPage | null; name: string; route: Route } = $props();
  const o = $derived(page?.o);
  const d = $derived(page?.d?.offering);
  const inferred = $derived(o?.prov === 'inferred');
  const accept = $derived(route.query.get('accept') === '1');
  // the consumers as table rows (the table marks muted rows; a consumer is never muted)
  const cs = $derived((d?.consumers.items ?? []).map((c) => ({ ...c, _muted: false })));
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
  const left = $derived<FocusNode[]>(cs.slice(0, 7).map((c) => ({ label: c.consumer.label, sub: c.compatibility ? `accepts ${c.compatibility}` : '', tone: complianceTone(c.consumer.status), ent: 'svc:' + c.consumer.label, href: detailHref('svc', c.consumer.label), edge: { label: 'requests' } })));
  // an inferred offering runs nowhere yet: its one node is where Pacto read it from (the producer and its source object)
  const right = $derived<FocusNode[]>(inferred ? [{ label: o!.pub || 'a producer', sub: o!.xrd ? `XRD ${o!.src}` : o!.src, tone: 'inferred', href: o!.xrd ? '#/sources?focus=src:crossplane' : undefined, edge: { label: 'read from', style: 'dash' } }] : envs.map((e) => ({ label: e.environment || 'unnamed environment', sub: `${e.reporting} of ${e.targets} reporting${e.state === 'available' ? '' : ' · ' + e.state}`, tone: ENV_TONE[e.state] ?? 'unknown', edge: { label: 'provisions', style: e.state === 'available' ? 'solid' : 'dash' } })));
  const answer = $derived(!d ? (inferred ? `Nobody requests ${name} yet: it is not consumable until a person accepts it.` : `Pacto could not read who requests ${name}, so its consumers are unknown.`)
    : `${plural(d.consumers.total, 'service')} ${d.consumers.total === 1 ? 'requests' : 'request'} it${d.hiddenConsumers ? ` and ${plural(d.hiddenConsumers, 'more')} you cannot see` : ''}; resources run in ${plural(envs.length, 'environment')}${d.availability.state === 'available' ? '' : `, availability ${d.availability.state}`}.`);
  const del = $derived(o ? offeringDelItems(o.n, o.v, cs.map((c) => c.consumer.label)) : []);
  const pageN = $derived(pageParam('page', Infinity, route.query));

  // Accept an inferred offering as a declared one: the server plans the record (fleet-declare), then publishes it signed
  // by the person's fresh login, or saves it as a draft a person signs later where the host has no signing login.
  let version = $state('1.0.0');
  let owner = $state(untrack(() => scope.teams[0] ?? ''));
  let busy = $state(false);
  let error = $state('');
  let refusal = $state<{ code: string; message?: string } | null>(null);
  let done = $state<DeclareAcceptAnswer | null>(null);
  const body = () => ({ serviceKey: o!.key, offeringAcceptance: { version: version.trim(), owner: owner.trim() || undefined } });
  const keep = (intent: string) => `pacto-accept-offering:${intent}`;
  async function run(f: () => Promise<void>) {
    if (busy) return;
    busy = true; error = ''; refusal = null;
    try { await f(); } catch (e) { error = (e as Error).message || 'Pacto did not answer'; } finally { busy = false; }
  }
  async function write(mode: 'sign' | 'draft', intentDigest: string) {
    const out = await api.fleetDeclareAccept({ ...body(), intentDigest, mode });
    if (out.refusal) { refusal = out.refusal; return; }
    done = out;
    toast(out.draft ? `Saved the acceptance of ${name} as a draft` : `Accepted ${name} as version ${version.trim()}`);
  }
  const acceptSign = () => run(async () => {
    const p = await api.fleetDeclare(body());
    if (p.refusal) { refusal = p.refusal; return; }
    error = (await runSignedWrite(p, { verb: 'accept', key: keep, keep: { version, owner }, back: (i) => `#/offerings/${encodeURIComponent(name)}?accept=1&signed=${encodeURIComponent(i)}`, draft: (i) => write('draft', i) })) ?? '';
  });
  // Back from the signing login: the inputs kept for that intent, planned again and signed when the plan still matches.
  $effect(() => {
    const signed = route.query.get('signed');
    if (!signed || !o || !inferred) return;
    untrack(() => run(async () => {
      error = (await resumeSignedWrite<{ version: string; owner: string }>(signed, { verb: 'accept', key: keep, replan: (k) => { ({ version, owner } = k); return api.fleetDeclare({ ...body(), intentDigest: signed }); }, sign: () => write('sign', signed) })) ?? '';
    }));
  });
</script>

{#if !o}
  <div class="empty"><b>No offering named {name}</b><span>It is not in the catalog, or you cannot see it.</span> <a class="btn primary" href="#/build/new?goal=offer&step=1">New offering</a></div>
{:else}
  <Crumb parts={[['Offerings', '#/offerings'], [name]]} />
  <PageHeader title={name} hClass={inferred ? 'inferred-h' : undefined}>{#snippet status()}<PubChip {o} />{/snippet}{#snippet sub()}{o.xrd ? `Crossplane, made by ${o.src}` : o.src}{/snippet}{#snippet actions()}{#if !inferred}<a class="btn primary" href="#/offerings/{encodeURIComponent(name)}/create?step=1" title="A claim adds {name} to the service's contract, pinned by digest">Use in a service</a><a class="btn" href="#/changes?offering={encodeURIComponent(name)}&event=unavailable" data-tour="offering-whatif" title="Who breaks if every provider of {name} goes down at once">What if it becomes unavailable?</a>{:else}<a class="btn primary" href={withQ(pathOf(), { accept: '1' })}>Review and accept</a>{/if}{#if !inferred}<ContractEdit kind="offering" name={o.n} summary={o.summary} team={o.owner} />{/if}<DelMenu items={del}>{#snippet extra()}{#if ref}<button type="button" class="ovm-i" data-copyref={ref} onclick={(e) => { e.currentTarget.closest('details')?.removeAttribute('open'); copyText(ref, 'Reference copied'); }}>Copy reference</button>{/if}<a class="ovm-i" href={withQ('#/audit', { obj: name })}>Show in Audit log</a>{/snippet}</DelMenu>{#if code}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}{/snippet}</PageHeader>
  <BuiltBy />
  <p class="purpose">What platform teams offer.</p>
  <!-- the mockup's wrapper inserts the provisioning line after the answer's paragraph, inside the Why? disclosure -->
  {#snippet why()}{#if engine}<p class="more off-who">Pacto creates the request; {engine.name}'s <Term k="provider" text="provider" /> creates the resource with its own cloud identity, limited to what this offering allows. <a href="#/sources?focus=src:crossplane">Producers and cloud identity</a></p>{/if}{/snippet}
  <Fig tour="offering-users" question="Who uses {name}, and where do its resources run?" {answer} {why}>
    <Focus spec={{ center: { label: name, sub: [o.v || (inferred ? 'not accepted' : ''), `${o.fixed.length} fixed, ${o.tune.length} tunable`].filter(Boolean).join(' · '), tone: inferred ? 'inferred' : 'accent', ent: 'off:' + name }, lt: 'Requested by', rt: inferred ? 'Read from' : 'Resources', left, right }} />
  </Fig>
  <div class="folds"><Fold open title="What a consumer may set">{#snippet summary()}{plural(o.tune.length, 'parameter')}; anything else is refused{/snippet}<Shape {o} big /></Fold></div>
  {#if page?.d?.entity.implementation}<Impl impl={page.d.entity.implementation} {name} />{/if}
  <Tv n={cs.length}><Table label="Consumers" page={pageN} rows={cs} cols={[{ l: 'Service', w: '50%', v: (c) => c.consumer.label }, { l: 'Accepts', w: '50%', v: (c) => c.compatibility || 'any version' }]} /></Tv>
  {#if !inferred}<section class="sec cost-sec" aria-labelledby="cost-h-{name}"><h2 class="h4" id="cost-h-{name}">Cost <span class="more">last 30 days · from OpenCost{d ? ' · as of ' + asOfText(page?.cost?.meta?.asOf || d.availability.asOf || page?.d?.meta.asOf) : ''}</span></h2><ul class="rows">{#each costAm as a (a.currency)}<li><span class="t1">Resources of {name}{costAm.length > 1 ? ' in ' + a.currency : ''}</span><span class="r">{money(a.amount, a.currency)}</span><span class="s">from OpenCost on {costSrc(a.currency)}{page?.cost?.meta?.asOf ? ' · as of ' + asOfText(page.cost.meta.asOf) : ''}</span></li>{:else}{#each envs as e (e.environment)}<li><span class="t1">{e.environment || 'unnamed environment'} · {plural(e.targets, 'target')}</span><span class="r"><Sw status="unknown" word="Unknown" /></span><span class="s">OpenCost has no price for it</span></li>{/each}{/each}</ul><p class="more">{costAm.length ? 'A figure OpenCost does not report stays Unknown' : 'Every figure is Unknown until OpenCost prices it'}, and Pacto never estimates one. Managed services stay Unknown until <a href="#/settings">Cloud costs</a> is configured.</p></section>
  <section class="card off-gone" aria-labelledby="og-h" data-arrives="510-S10"><h2 class="h4" id="og-h">Fields the next <Term k="provider" text="provider" /> version drops</h2><p class="more">Which fields the next version drops is unknown until a next version is published: Pacto then compares it with the installed one. Requests keep working on the installed version.</p></section>{/if}
  <AuditSection page={page!.audit} objs={[name]} ref="offering/{name}" />
  {#if !inferred && ref}<SetupPanel {ref} tool={name} />{/if}
  <KdHist kind="offering" id={name} source={prov?.consume?.ref} />
  {#if accept}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <Drawer title="Accept {name}" closeHref={withQ(pathOf(), { accept: '' })}>{#if inferred}<p class="lede">Accepting turns the inferred offering into a declared one: one signed record, published to the registry.</p><div class="form"><label class="fld"><span>Version</span><input bind:value={version} autocomplete="off" spellcheck="false"></label><label class="fld"><span>Owner</span><input bind:value={owner} autocomplete="off" spellcheck="false" placeholder="the team that owns it"></label></div>
        {#if error}<p class="callout warn" role="alert">{error}</p>{/if}{#if refusal}<p class="callout warn" role="alert"><b class="mono">{refusal.code}</b> {refusal.message ?? ''}</p>{/if}{#if done}<p class="callout ok" role="status">{done.draft ? `Saved as ${done.tag}: a person signs the draft before it publishes` : `Published ${done.published ?? name}${done.signed ? ', signed by you' : ''}`}.</p>{/if}
        {:else}<p class="lede">{name} is already declared: there is nothing to accept.</p>{/if}{#snippet foot()}<div class="actions">{#if inferred}<button class="btn primary" type="button" disabled={busy || !!done} onclick={acceptSign}>Accept and sign</button>{/if}<a class="btn" href={withQ(pathOf(), { accept: '' })}>Cancel</a></div>{/snippet}</Drawer>
  {/if}
{/if}
