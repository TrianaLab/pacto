<script lang="ts">
  // The mockup's viewWelcome() (#600, M10b): what Pacto found at install, before any contract. The counts come from the
  // fleet overview and the detected providers; Build your first block opens the create flow; the suggestions start from
  // what Pacto found; Who would a real change break previews the service most others call and its callers. Move your Argo CD
  // and Flux objects to OCI lists the objects that declare a step, from the declared adoptions.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Sw from '../entity/Sw.svelte';
  import CodeBtn from '../entity/CodeBtn.svelte';
  import { toYaml } from '../../data/api/delivery.ts';
  import { fmt, plural, asOfText } from '../../kit/kit.ts';
  import { copyText, type CodeSpec } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import CreateMenu from './CreateMenu.svelte';
  import { cfHref, type Found, type Breaks, type Adopt } from '../../data/api/arrives.ts';
  import type { FoundCatalog } from '../../data/api/offerings.ts';

  let { found = null, breaks = null, cat = null, adopt = null }: { found?: Found; breaks?: Breaks; cat?: FoundCatalog | null; adopt?: Adopt } = $props();
  // Move your Argo CD and Flux objects to OCI: the mockup's adoptBlock() over the declared adoptions
  const AK: Record<string, string> = { Application: 'Argo CD Application', ApplicationSet: 'Argo CD ApplicationSet', Kustomization: 'Flux Kustomization', HelmRelease: 'Flux HelmRelease' };
  const adoptRows = $derived(adopt?.adoptions ?? []);
  const fromGit = $derived(adoptRows.filter((x) => x.step !== 'oci'));
  const adoptPay = 'Declare them so every deploy is a signed artifact the gate checks; Pacto never needs Git write';
  const adoptSpec = $derived(promptOf({ kind: 'delivery sources', name: fromGit.map((x) => `${AK[x.object.kind] ?? x.object.kind} ${x.object.name}`).join(', ') || 'the Git-backed objects', goal: 'Declare the Argo CD Applications and Flux objects that read from Git so Pacto moves them to OCI', payoff: 'every deploy becomes a signed artifact the gate checks; Pacto never needs Git write',
    ev: adoptRows.map((x) => `${AK[x.object.kind] ?? x.object.kind} ${x.object.namespace}/${x.object.name}: ${x.step === 'oci' ? 'reads from OCI' : 'reads from Git'}`), codes: [], cmd: `pacto block plan adoption/${fromGit[0]?.object.name ?? '<name>'} --step oci`, mcp: 'pacto_block_plan',
    steps: ['List the Git-backed objects and their owners.', 'Propose the declaration for each: the annotation pacto.trianalab.io/declare: "true" or adoption.declare in the chart values.', 'Preview what moves to OCI and who is affected; stop for a person to apply it.', 'The operator reconciles: it publishes the artifact and points the source at an OCIRepository. Removing the declaration reverts.'] }));
  // the report as Markdown, from the same answer the page shows
  const report = (f: NonNullable<Found>) => `## What Pacto reads and what it gives our teams\n\n- Services Pacto reads: ${fmt(f.services)}\n- Services with no contract yet: ${fmt(f.inferred)}\n- Golden paths: ${fmt(f.goldenPaths)}\n\nAs of ${asOfText(f.asOf)}; completeness: ${f.completeness}. Counts come from Pacto's contract records.`;
  // the Code view: the mockup's adoption code, the declarations that move the Git-backed objects to OCI (the annotation
  // on each object, or the chart values that name them), and what Pacto found beside them. Nothing is published yet.
  const declOf = (x: NonNullable<NonNullable<Adopt>['adoptions']>[number]) => x.object.kind.startsWith('Application')
    ? `# ${AK[x.object.kind] ?? x.object.kind} ${x.object.name}\napiVersion: argoproj.io/v1alpha1\nkind: ${x.object.kind}\nmetadata:\n  name: ${x.object.name}\n  namespace: ${x.object.namespace}\n  annotations:\n    pacto.trianalab.io/declare: "true"`
    : `# ${AK[x.object.kind] ?? x.object.kind} ${x.object.name}\napiVersion: ${x.object.kind === 'HelmRelease' ? 'helm.toolkit.fluxcd.io/v2' : 'kustomize.toolkit.fluxcd.io/v1'}\nkind: ${x.object.kind}\nmetadata:\n  name: ${x.object.name}\n  namespace: ${x.object.namespace}\n  annotations:\n    pacto.trianalab.io/declare: "true"`;
  const adoptYaml = $derived(fromGit.length ? fromGit.map(declOf).join('\n---\n') + '\n---\n# Or, in the Pacto chart values\nadoption:\n  declare:\n' + fromGit.map((x) => `    - ${x.object.kind.startsWith('Application') ? 'argocd' : 'flux'}/${x.object.name}`).join('\n') + '\n'
    : `# ${adopt ? 'No Argo CD or Flux object reads from Git: nothing to declare' : 'Pacto could not read the Argo CD and Flux objects: unknown, not none'}\n`);
  const code = $derived<CodeSpec>({ title: 'adoption', ref: 'not published yet', digest: '—', cmd: 'pacto block list --found -o yaml', mcp: 'pacto_block_list',
    files: [{ name: 'adoption.yaml', kind: 'adoption annotations and values', text: adoptYaml },
      ...(found ? [{ name: 'found.yaml', kind: 'what Pacto read, before any contract', text: `# What Pacto found; nothing is written yet${toYaml({ asOf: found.asOf, completeness: found.completeness, services: found.services, servicesWithNoContract: found.inferred, goldenPaths: found.goldenPaths,
        providers: found.providers.map((p) => ({ name: p.name, status: p.status })), inferredOfferings: (cat?.offerings ?? []).filter((o) => o.prov === 'inferred').map((o) => ({ name: o.n, readFrom: o.src || undefined, ref: o.ref })) })}\n` }] : [])] });
  const spec = promptOf({ kind: 'platform', name: 'what Pacto found', goal: 'Propose which services to describe with a contract first', cmd: 'pacto fleet overview', mcp: 'pacto_fleet_overview', scope: 'read-only',
    steps: ['Read the overview and the services with no contract yet.', 'Propose which to describe first and why; change nothing.'] });

  // the suggestions: an offering Pacto found running, a production gate and agent authoring, each opening its create goal
  const offer = $derived(cat?.offerings.find((o) => o.prov === 'inferred' && o.ref));
  const breakText = $derived(breaks ? `A change like ${breaks.name} ${breaks.next} stops before it breaks ${breaks.consumers.slice(0, 3).map((c) => c.name).join(', ') || plural(breaks.total, 'consumer')}` : 'A breaking change stops before production');
  const sug = $derived<[id: string, t: string, pay: string, use: string, href: string, kind: string][]>([
    ...(offer ? [[offer.n, `Offer ${offer.n} to your teams`, 'Teams request it with closed parameters through a plan; no ticket', offer.n, cfHref('offer', 1) + '&use=' + encodeURIComponent(offer.n), 'offering'] as [string, string, string, string, string, string]] : []),
    ['prod-gate', 'Put a gate on production', breakText, 'Production gate', cfHref('gate', 1), 'policy'],
    ['mcp-author', 'Let agents build through Pacto', 'Agents read the contract map and draft blocks under their own identity; people approve', 'Authoring scope', cfHref('agent', 1), 'agent-access'],
  ]);
  const sugSpec = (t: string, kind: string, name: string) => promptOf({ kind, name, goal: t, cmd: `pacto block plan ${kind}`, mcp: 'pacto_block_plan', steps: [`Plan the ${kind} with pacto_block_plan: it writes nothing.`, 'Show who it affects.', 'Stop before publishing: a person publishes it.'] });

</script>

<PageHeader title="Pacto found your platform's raw materials" asOf={found?.asOf || undefined}>{#snippet actions()}<AgentPrompt {spec} /><CodeBtn {code} />{/snippet}</PageHeader><p class="purpose">Read from what runs; nothing is written yet.</p>
<!-- a partial read says so in the figure's answer line, so the figure keeps the mockup's height above the fold -->
<Fig question="What can you build from?" answer={found && found.completeness !== 'complete' ? 'Found at install, before any contract. Partial: what Pacto did not read is unknown, not absent.' : 'Found at install, before any contract.'}>
  {#if found}<div class="flow"><Station name="{fmt(found.services)} running workloads" sub="{fmt(found.inferred)} with no contract yet" state="inferred" />{#each found.providers.slice(0, 3) as p, i (i)}<span class="arrow dash" aria-hidden="true"></span><Station name={p.name} sub={p.status} state={p.status === 'available' ? 'inferred' : 'unknown'} />{/each}{#if found.providers.length > 3}<span class="arrow dash" aria-hidden="true"></span><Station name="{fmt(found.providers.length - 3)} more providers" sub="in Data sources" state="inferred" />{/if}<span class="arrow dash" aria-hidden="true"></span><Station name="Templates" sub={plural(found.goldenPaths, 'golden path')} state="inferred" /></div>
  {:else}<p class="more">Pacto could not read what runs: unknown, not empty.</p>{/if}
</Fig>
<section class="welcome-cta" aria-labelledby="wc-h"><h2 class="h2" id="wc-h">Build your first block</h2><div class="actions"><CreateMenu /></div></section>

<h3 class="h4">Suggested from what Pacto found</h3>
<div class="cards welcome-sug">{#each sug as [id, t, pay, use, href, kind] (id)}<article class="dcard"><h3>{t}</h3><span class="payoff pay-i" title={pay}><span aria-hidden="true">ⓘ why</span><span class="visually-hidden">{pay}</span></span><div class="actions"><a class="btn" {href}>Use {use}</a><AgentPrompt spec={sugSpec(t, kind, use)} /></div></article>{/each}</div>
<div class="folds">
  {#if breaks}<details class="fold"><summary><b>Who would a real change break?</b><span class="more">{breaks.name} {breaks.next}, previewed before it ships</span></summary><div class="fold-b">
    <Fig question="Who would a real change break?" answer="{breaks.name} {breaks.next} would reach {plural(breaks.total, 'service')} that call it. With a production gate it stops here.">
      <Focus spec={{ center: { label: `${breaks.name} ${breaks.next}`, sub: 'proposed change', tone: 'err' }, lt: 'Would break', rt: '', left: breaks.consumers.slice(0, 5).map((c) => ({ label: c.name, href: c.href, edge: { label: 'calls it', tone: 'err' } })), right: [{ label: 'production', sub: 'a gate would hold it here', tone: 'err', pk: `checks:${breaks.name}:deps`, edge: { label: 'stopped', tone: 'err' } }] }} />
    </Fig></div></details>{/if}
  <section class="card report" aria-labelledby="vr-h"><h2 id="vr-h">What you built and what it gives your teams</h2>{#if found}<dl class="kv"><dt>Services Pacto reads</dt><dd>{fmt(found.services)}</dd><dt>Services with no contract yet</dt><dd>{fmt(found.inferred)}</dd><dt>Golden paths</dt><dd>{fmt(found.goldenPaths)}</dd></dl>{:else}<p class="more">Unknown: Pacto could not read the fleet.</p>{/if}<p class="more">From contract records{found ? `, ${asOfText(found.asOf)}` : ''}.</p>{#if found}<div class="actions"><button type="button" class="btn" data-copyreport="1" onclick={() => copyText(report(found!), 'Report copied')}>Copy as Markdown</button></div>{/if}</section>
</div>
<details class="fold"><summary><b>Move your Argo CD and Flux objects to OCI</b><span class="more">{adopt ? `${fromGit.length} read from Git today` : 'unknown: Pacto could not read them'}</span></summary><div class="fold-b"><section class="card adopt2" aria-labelledby="ad-h"><h2 id="ad-h">Your Argo CD Applications and Flux objects</h2>{#if !adopt}<p class="lede">Unknown: Pacto could not read the declared objects.</p>{:else}<p class="lede">{fromGit.length} read from Git today. Declare them and Pacto moves them to OCI.</p>{#if adopt.completeness === 'partial' && adopt.unlisted?.length}<p class="more">Partial: you may not list {adopt.unlisted.join(', ')}, so their objects are left out.</p>{:else if !adoptRows.length && adopt.reason}<p class="more">{adopt.reason}.</p>{/if}
   <ul class="rows">{#each adoptRows as x (x.object.kind + '/' + x.object.namespace + '/' + x.object.name)}<li><span class="t1">{x.object.name}</span><span class="more">{AK[x.object.kind] ?? x.object.kind}</span><span class="r">{#if x.step === 'oci'}<Sw status="ok" word="reads from OCI" />{:else}<Sw status="unknown" word="reads from Git" />{/if}</span><span class="s">namespace {x.object.namespace} · {x.revert}</span></li>{/each}</ul>{/if}
   <ol class="trace"><li>Annotate the object with <span class="mono">pacto.trianalab.io/declare: "true"</span>, or set <span class="mono">adoption.declare</span> in the chart values</li><li>Preview what moves to OCI and who it affects</li><li>The operator reconciles: it publishes the artifact and points the source at an OCIRepository</li><li>Remove the declaration to revert</li></ol>
   <span class="payoff pay-i" title={adoptPay}><span aria-hidden="true">ⓘ why</span><span class="visually-hidden">{adoptPay}</span></span><div class="actions"><a class="btn" href="#/build/registry">Where your platform lives</a><AgentPrompt spec={adoptSpec} /></div></section></div></details>
<p class="more"><a href="#/">Open the contract map of every service</a> · <a href="#/build">Open your platform</a> · <a href="#/build/registry">Where your platform lives</a></p>
