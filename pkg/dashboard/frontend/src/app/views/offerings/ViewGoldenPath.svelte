<script lang="ts">
  import { toneOf } from '../../data/states.ts';
  import { svcKeyOfRow } from '../../data/factRows.ts';
  import FactList from '../../kit/FactList.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid, type Fact, type FactRow } from '../../data/fact.svelte.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { gpSignature } from '../../data/flows/states.ts';
  import Act from '../../kit/Act.svelte';
  import { ownWant } from '../../kit/acting.ts';
  import { EMPTY_LINE } from '../../data/flows/words.ts';
  import { FOUND_VERB } from '../../data/flows/found.ts';
  import { eventSignature } from '../../data/flows/states.ts';
  import NotFound from '../../kit/NotFound.svelte';
  import ModelRail from '../../kit/ModelRail.svelte';
  import type { Snippet } from 'svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { may, door } from '../../data/flows/perm.ts';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  // viewGoldenPath() with what its later wrappers add: what a golden path starts from (the offerings it
  // requests and the requirements its template leaves unresolved) and the services created from it, how a developer
  // uses it, its Audit log and its History. Everything reads fleet-entity-detail of the template service; the command a
  // developer runs is the server's. The Offerings page only reads (#600 M16 phase 13b-2): Start from it is its one action
  // and whoever may change the golden path gets Edit in Build. Build's page of it (arrives/BuildGoldenPage) draws this
  // shell with its editors in edit: the owner, the removals, the accept, what it bundles and pending drafts.
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Waffle from '../../kit/Waffle.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import KdHist from './KdHist.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { plural, withQ, detailHref, complianceTone, complianceWord } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import { W } from '../../kit/words.ts';
  import { sigWord, type GoldenPathPage, type InferredGoldenPath, cfAcceptHref, followsWords, type PlatformMap } from '../../data/flows/reads.ts';
  import { startHref } from '../../router.ts';
  import { GP_IS } from '../arrives/arrives.ts';

  // Build's editors, drawn in this shell's places (absent on the Offerings page); dels gets the services created from it
  type Edit = { dels: (kids: string[], created: Fact, version: string) => DelItem[]; more?: Snippet; drafts?: Snippet; bundled?: Snippet<[string]> };
  let { gp: page, name, map = null, edit = null }: { gp: GoldenPathPage | InferredGoldenPath | null; name: string; map?: PlatformMap; edit?: Edit | null } = $props();
  const seeHref = $derived(`#/golden-paths/${encodeURIComponent(name)}`), editHref = $derived(`#/build/golden-paths/${encodeURIComponent(name)}`);
  const crumb = $derived<[string, string?][]>(edit ? [['Build', '#/build'], ['The catalog', '#/build/catalog?open=golden'], [name]] : [['Offerings', '#/offerings'], ['Start a new service', withQ('#/offerings', { tab: 'start' })], [name]]);
  // the ladder a service created from it follows: the platform map's assignment, never a copy in the template
  const follows = $derived(followsWords(map));
  const gp = $derived(page && 'd' in page ? page : null);
  // an inferred golden path is its catalog card: where it was found, Open in its portal and Accept (catalog-19)
  const inf = $derived(page && 'inferred' in page ? page.inferred : null);
  const portal = $derived(inf?.pub.split(' (')[0] || 'its catalog');
  // Accept opens the one accept flow, the create flow with the template picked (#600 M15l D1)
  const acceptHref = $derived(inf?.acceptable && frame.caps?.declareTemplate ? cfAcceptHref('golden-path', inf.n) : '');
  const t = $derived(gp?.d.service.template);
  // what it needs and the stacks created from it, the rows its card reads
  const rows = $derived(t?.rows ?? []);
  const ver = $derived(gp?.d.service.currentRevision?.version ?? '');
  // one answer for its signature (flow audit B4): the template's own status, else the newest Audit log record of it, which
  // the History tab draws (a page once said "signature Unknown" above a log that showed it signed)
  const newest = $derived(gp?.audit?.events?.[0]);
  const sigStatus = $derived(gpSignature(t, newest)), sig = $derived(sigWord(sigStatus));
  const owner = $derived(gp?.d.service.ownership?.owner ?? '');
  // Edit in Build is a door: offered while the answer loads, Build's own actions read it again (RC85)
  const mayEdit = $derived(door(may({ owner: owner || PLATFORM, verb: 'publish' })));
  const kids = $derived(t?.createdServices?.items ?? []);
  // how many services were created from it: the served golden.services (pkg/facts), the one figure the header, the answer,
  // the fold and Delete say; kids is only the preview the drawing and the waffle list
  const GS = $derived(fact('golden.services', { object: name }));
  const gaps = $derived(t?.unresolvedRequirements?.items ?? []);
  const cmd = $derived(t?.instantiate?.cli ?? '');
  const code = $derived<CodeSpec | null>(gp?.contract && t?.instantiate ? { title: name, ref: t.instantiate.ref, digest: gp.digest, cmd: t.instantiate.cli, mcp: t.instantiate.mcp, files: [{ name: 'pacto.yaml', kind: 'golden path contract', text: gp.contract }, ...(gp.files ?? [])] } : null);
  const left = $derived<FocusNode[]>([
    // audit r3 W18 (RC40): a mark says what it means where it sits: an offering it requests names its own state beside ▲ or ?
    // cold test W8: a requirement on a canonical interface names the offering the platform map serves it with (the served
    // offering), or the interface itself when the map names none, never an unnamed box or the interface's NotEvaluated
    ...(t?.requirements.items ?? []).map((r) => (!r.offering
      ? { label: r.provider?.label ?? '', sub: 'interface it requests: the platform map names no offering for it yet', tone: 'unknown', edge: { label: 'requests' } }
      : r.provider?.label && r.provider.label !== r.offering
        ? { label: r.offering, sub: `offering the platform map serves ${r.provider.label} with`, tone: 'ok', ent: 'off:' + r.offering, href: detailHref('off', r.offering), edge: { label: 'requests' } }
        : { label: r.offering, sub: complianceTone(r.provider?.status) === 'ok' ? 'offering it requests' : `offering it requests: ${complianceWord(r.provider?.status)}`, tone: complianceTone(r.provider?.status), ent: 'off:' + r.offering, href: detailHref('off', r.offering), edge: { label: 'requests' } })),
    // R7-36: a slot the template leaves open is no problem (Review finds none): it is drawn plain, said as the choice it is
    ...gaps.map((r) => ({ label: r.ref, sub: 'you choose it when you start from it', tone: 'ok', edge: { label: 'left open, chosen at start', style: 'dash' as const } })),
  ]);
  // RC12: the services drawn as created are a page of the served golden.services rows the answer counts (kit/FactList),
  // each dressed by the page's read of it
  const rightOf = (rows: readonly FactRow[]): FocusNode[] => rows.map(svcKeyOfRow).map(({ name }) => ({ name, v: kids.find((v) => v.label === name) ?? ({ label: name, status: 'Unknown' } as (typeof kids)[number]) })).map(({ name, v }) => ({ label: v.label, sub: complianceWord(v.status), tone: complianceTone(v.status), ent: 'svc:' + v.label, href: detailHref('svc', name), edge: { label: 'created from it' } }));
  const answer = $derived(`Created from it: ${factSaid(GS)}.${gaps.length ? ` Its gaps travel with them: the requirements the template leaves unresolved.` : ''}`);
  const ap = $derived(t?.instantiate ? promptOf({ kind: 'new service', name: 'my-service', goal: `Start a new service from the golden path ${name} ${ver}`, cmd: t.instantiate.cli, mcp: t.instantiate.mcp, ev: [t.instantiate.cli], steps: ['Ask for the service name and owning team.', 'Run pacto init with the golden path reference.', 'Push to a new repository; CI publishes the first contract.'] }) : null);
</script>

{#if inf && page}
  <Crumb parts={crumb} level="golden-path" />
  <PageHeader title={name}>{#snippet sub()}inferred from {inf.pub}{/snippet}{#snippet actions()}{#if inf.url}<a class="btn" href={inf.url} target="_blank" rel="noopener">Open in {portal}</a>{/if}{#if acceptHref && edit}<a class="btn primary" href={acceptHref}>{FOUND_VERB['golden path']}</a>{:else if acceptHref && mayEdit}<a class="btn" href={editHref} data-edit-build={name}>{FOUND_VERB['golden path']} in Build</a>{/if}{/snippet}</PageHeader>
  <p class="purpose">A template Pacto found in {portal}. It is not a golden path until a person accepts it, so Create service does not offer it and no service records it.</p>
  <div class="folds"><Fold title="Every service it created" summary="unknown until it is accepted"><p class="more">Pacto cannot tell which services came from an inferred template.</p></Fold></div>
  <AuditSection page={page.audit} objs={[name]} ref="golden-path/{name}" />
{:else if !gp || !t}
  <NotFound kind="Golden path" {name} back={edit ? ['The catalog', '#/build/catalog?open=golden'] : ['Offerings', withQ('#/offerings', { tab: 'start' })]} />
  <!-- R16-07 (RC46): on Build's page (edit), one that exists only as a proposal lists that proposal, the page a draft's See the
       draft opens (data/draftPage.ts ownPage), never only "not live yet" -->
  {@render edit?.drafts?.()}
{:else}
  <Crumb parts={crumb} level="golden-path" />
  <PageHeader title={name} owner={edit ? owner || PLATFORM : undefined} verdict="Created from it: {factSaid(GS)}." {code} dels={edit?.dels(kids.map((v) => v.label), GS, ver) ?? []} more={edit?.more}>{#snippet sub()}{ver}{owner ? ` · owner ${owner}` : ''} · {sig}{/snippet}{#snippet primary()}{#if !edit}<Act action={ownWant('request', `a new service from ${name}`)} class="btn primary" href={startHref(name)} title="Start a service from {name}; its contract records the golden path" data-gp-start={name}>Start from it</Act>{/if}{/snippet}{#snippet actions()}{#if edit}<a class="btn" href={seeHref} data-see-teams={name}>See it as teams see it</a>{:else if mayEdit}<a class="btn" href={editHref} data-edit-build={name}>Edit in Build</a>{/if}{/snippet}</PageHeader>
  <BuiltBy owner={owner || PLATFORM} from={t?.importedFrom ?? []} />
  {@render edit?.drafts?.()}
  <!-- audit r3 W18: one definition of a golden path, the one the builder's start list reads (GP_IS) -->
  <p class="purpose" data-gp-is>{GP_IS}{edit ? '' : ` Start from it to get a service with what it brings; the platform team keeps it up to date.`}</p>
  {#each rows as r, i (i)}<p class="more" data-block-row>{r}</p>{/each}
  {#snippet use()}<section class="gp-use" aria-labelledby="gpu-h"><h2 class="h4" id="gpu-h">How a developer uses it</h2><p class="more gp-ladder">{follows ?? 'Which ladder a new service follows is unknown: Pacto could not read the platform map.'}</p><!-- R8-23 (RC67): one way forward on the page, Start from it; the raw command stays behind Code (PageHeader) -->{#if !edit}<p class="more" data-gp-how>Start from it names the service and its team, then publishes its first contract; {cmd ? 'the same command is under Code, for a terminal' : 'Pacto read no command for a terminal'}.</p>{/if}<p class="more">After that, CI works on the service's contract: pacto-actions checks, publishes and gates every change.</p><p {...figAttrs('golden.services', name)} class="more">Who uses it: <FactFig f={GS} /> created from it.</p><div class="actions">{#if ap}<AgentPrompt spec={ap} />{/if}</div></section>{/snippet}{#snippet fig()}
  {#snippet drawn(right: FocusNode[])}<Focus spec={{ center: { label: name, sub: `${ver} · ${sig}`, tone: toneOf('signature.verdict', sigStatus) === 'ok' ? 'accent' : 'unknown' }, lt: 'Builds on', rt: 'Created', left, right }} />{/snippet}
  <Fig question="What does it start from, and what did it create?" {answer}>
    <FactList k="golden.services" at={{ object: name }} per={7} page="gsp" label="the services created from {name}">{#snippet list(rows)}{@render drawn(rightOf(rows))}{/snippet}{#snippet none()}{@render drawn([])}{/snippet}</FactList>
  </Fig>
  {/snippet}
  <ModelRail label="How a developer uses {name}" acts={cmd ? use : null} drawing={fig} />
  {@render edit?.bundled?.(gp.d.entity.key)}
  <div class="folds"><Fold title="Every service it created">{#snippet summary()}<FactFig f={GS} />, one square each{/snippet}{#if GS.state === 'known' && !GS.total}<p class="more">{EMPTY_LINE.created}</p>{:else}<Waffle k="golden.services" at={{ object: name }} dress={new Map(kids.map((v) => [v.label, { name: v.label, state: complianceTone(v.status), items: 1 }]))} label="services created from {name}" />{/if}</Fold></div>
  <AuditSection page={gp.audit} objs={[name]} ref="golden-path/{name}" />
  <KdHist kind="golden-path" id={name} source={t.instantiate?.ref.split('@')[0]} />
{/if}
