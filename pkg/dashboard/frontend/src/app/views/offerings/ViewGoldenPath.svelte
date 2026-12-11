<script lang="ts">
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  // viewGoldenPath() with what its later wrappers add: what a golden path starts from (the offerings it
  // requests and the requirements its template leaves unresolved) and the services created from it, how a developer
  // uses it, its Audit log and its History. Everything reads fleet-entity-detail of the template service; the command a
  // developer runs is the server's.
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Waffle from '../../kit/Waffle.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import KdHist from './KdHist.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import Bundled from './Bundled.svelte';
  import { gpDel } from '../../kit/del.ts';
  import { plural, withQ, detailHref, complianceTone, pageParam } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { openDialog, copyText, type CodeSpec } from '../../ui.svelte.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import { W } from '../../kit/words.ts';
  import { sigOf, type GoldenPathPage, type InferredGoldenPath } from '../../data/api/offerings.ts';
  import { cfAcceptHref, followsWords, type PlatformMap } from '../../data/api/arrives.ts';

  let { gp: page, name, map = null }: { gp: GoldenPathPage | InferredGoldenPath | null; name: string; map?: PlatformMap } = $props();
  // the ladder a service created from it follows: the platform map's assignment, never a copy in the template
  const follows = $derived(followsWords(map));
  const gp = $derived(page && 'd' in page ? page : null);
  // an inferred golden path is its catalog card: where it was found, Open in its portal and Accept (catalog-19)
  const inf = $derived(page && 'inferred' in page ? page.inferred : null);
  const portal = $derived(inf?.pub.split(' (')[0] || 'its catalog');
  // Accept opens the one accept flow, the create flow with the template picked (#600 M15l D1)
  const acceptHref = $derived(inf?.acceptable && frame.caps?.declareTemplate ? cfAcceptHref('golden-path', inf.n) : '');
  const t = $derived(gp?.d.service.template);
  const ver = $derived(gp?.d.service.currentRevision?.version ?? '');
  const sig = $derived(sigOf(t?.signature?.status));
  const owner = $derived(gp?.d.service.ownership?.owner ?? '');
  const kids = $derived(t?.createdServices?.items ?? []);
  const nKids = $derived(t?.createdServices?.total ?? kids.length);
  const gaps = $derived(t?.unresolvedRequirements?.items ?? []);
  const cmd = $derived(t?.instantiate?.cli ?? '');
  const code = $derived<CodeSpec | null>(gp?.contract && t?.instantiate ? { title: name, ref: t.instantiate.ref, digest: gp.digest, cmd: t.instantiate.cli, mcp: t.instantiate.mcp, files: [{ name: 'pacto.yaml', kind: 'golden path contract', text: gp.contract }, ...(gp.files ?? [])] } : null);
  const left = $derived<FocusNode[]>([
    ...(t?.requirements.items ?? []).map((r) => ({ label: r.offering ?? r.provider?.label ?? '', sub: 'offering', tone: complianceTone(r.provider?.status), ent: 'off:' + r.offering, href: detailHref('off', r.offering ?? ''), edge: { label: 'requests' } })),
    ...gaps.map((r) => ({ label: r.ref, sub: 'unresolved in the template', tone: 'warn', edge: { label: 'gap', style: 'dash' as const, tone: 'warn' } })),
  ]);
  const right = $derived<FocusNode[]>(kids.slice(0, 7).map((v) => ({ label: v.label, sub: v.status, tone: complianceTone(v.status), ent: 'svc:' + v.label, href: detailHref('svc', v.label), edge: { label: 'init --from' } })));
  const answer = $derived(`${plural(nKids, 'service')} ${nKids === 1 ? 'was' : 'were'} created from it${t?.hiddenCreatedServices ? `, and ${plural(t.hiddenCreatedServices, 'more')} you cannot see` : ''}.${gaps.length ? ` Its gaps travel with them: ${plural(gaps.length, 'requirement')} the template leaves unresolved.` : ''}`);
  const ap = $derived(t?.instantiate ? promptOf({ kind: 'new service', name: 'my-service', goal: `Start a new service from the golden path ${name} ${ver}`, cmd: t.instantiate.cli, mcp: t.instantiate.mcp, ev: [t.instantiate.cli], steps: ['Ask for the service name and owning team.', 'Run pacto init with the golden path reference.', 'Push to a new repository; CI publishes the first contract.'] }) : null);
</script>

{#if inf && page}
  <Crumb parts={[['Offerings', '#/offerings'], ['Golden paths', withQ('#/offerings', { tab: 'golden-paths' })], [name]]} />
  <PageHeader title={name}>{#snippet sub()}inferred from {inf.pub}{/snippet}{#snippet actions()}{#if inf.url}<a class="btn" href={inf.url} target="_blank" rel="noopener">Open in {portal}</a>{/if}{#if acceptHref}<a class="btn primary" href={acceptHref}>{W.declare}</a>{/if}{/snippet}</PageHeader>
  <p class="purpose">A template Pacto found in {portal}. It is not a golden path until a person accepts it, so Create service does not offer it and no service records it.</p>
  <div class="folds"><Fold title="Every service it created" summary="unknown until it is accepted"><p class="more">Pacto cannot tell which services came from an inferred template.</p></Fold></div>
  <AuditSection page={page.audit} objs={[name]} ref="golden-path/{name}" />
{:else if !gp || !t}
  <Crumb parts={[['Offerings', '#/offerings'], ['Golden paths', withQ('#/offerings', { tab: 'golden-paths' })], [name]]} />
  <div class="empty"><b>No golden path named {name}</b><span>It is not declared, or you cannot see it.</span> <a class="btn" href={withQ('#/offerings', { tab: 'golden-paths' })}>Back to golden paths</a></div>
{:else}
  <Crumb parts={[['Offerings', '#/offerings'], ['Golden paths', withQ('#/offerings', { tab: 'golden-paths' })], [name]]} />
  <PageHeader title={name}>{#snippet sub()}{ver}{owner ? ` · owner ${owner}` : ''} · {sig}{/snippet}{#snippet actions()}<a class="btn primary" href="#/golden-paths/{encodeURIComponent(name)}/create" title="Start a service from {name}; its contract records the golden path">Create a service</a><OwnerEdit kind="golden-path" {name} summary={gp?.d.entity.summary ?? ''} team={owner} /><DelMenu items={gpDel(name, kids.map((v) => v.label), nKids, ver)} />{#if code}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}{/snippet}</PageHeader>
  <BuiltBy />
  <PendingDrafts kind="golden-path" {name} />
  <p class="purpose">A golden path and what came from it.</p>
  <Fig question="What does {name} start from, and what did it create?" {answer}>
    <Focus spec={{ center: { label: name, sub: `${ver} · ${sig}`, tone: sig === 'signed' ? 'accent' : 'unknown' }, lt: 'Builds on', rt: 'Created', left, right }} />
  </Fig>
  {#if cmd}<section class="card gp-use" aria-labelledby="gpu-h"><h2 class="h4" id="gpu-h">How a developer uses it</h2><p class="more gp-ladder">{follows ?? 'Which ladder a new service follows is unknown: Pacto could not read the platform map.'}</p><div class="su-cmd"><pre class="code">{cmd}</pre><button type="button" class="btn sm" data-copytext={cmd} onclick={() => copyText(cmd, 'Copied the command')}>Copy</button></div><p class="more">After that, CI works on the service's contract: pacto-actions checks, publishes and gates every change.</p><p class="more">Who uses it: {plural(nKids, 'service')} created from it.</p><div class="actions">{#if ap}<AgentPrompt spec={ap} />{/if}</div></section>{/if}
  <Bundled {name} gpKey={gp.d.entity.key} />
  <div class="folds"><Fold title="Every service it created">{#snippet summary()}{plural(nKids, 'service')}, one square each{/snippet}{#if kids.length}<Waffle list={kids.map((v) => ({ name: v.label, state: complianceTone(v.status), items: 1 }))} page={pageParam('wpage')} />{:else}<p class="more">No service was created from it yet that you can see.</p>{/if}</Fold></div>
  <AuditSection page={gp.audit} objs={[name]} ref="golden-path/{name}" />
  <KdHist kind="golden-path" id={name} source={t.instantiate?.ref.split('@')[0]} />
{/if}
