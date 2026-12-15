<script lang="ts">
  // viewCreateService(): the first contract of a new service from a declared golden path, under your
  // identity. Publish asks the server for the plan (fleet-create-service), then publishes it signed by a fresh login or,
  // where the host has no signing login, saves it as a draft a person signs later (fleet-create-service-accept). Every
  // refusal shows with its code. The commands and the Code view are the server's.
  import NotFound from '../../kit/NotFound.svelte';
  import { untrack } from 'svelte';
  import Fig from '../../kit/Fig.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Station from '../../kit/Station.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { withQ, pathOf } from '../../kit/kit.ts';
  import { toast, type CodeSpec } from '../../ui.svelte.ts';
  import { scope } from '../../kit/scope.ts';
  import { api, type CreateServiceAnswer, type CreateServiceAcceptAnswer } from '../../../lib/api.ts';
  import { createFieldError, templateVariables } from '../../../lib/createService.ts';
  import { runSignedWrite, resumeSignedWrite } from '../../data/signedWrite.ts';
  import { zip } from '../../../lib/zip.ts';
  import { sigOf, type GoldenPath } from '../../data/api/offerings.ts';
  import { remember, keepFiles } from '../../data/created.ts';
  import { followsWords, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Route } from '../../router.ts';

  let { gp, name, route, map = null }: { gp: GoldenPath | null; name: string; route: Route; map?: PlatformMap } = $props();
  const t = $derived(gp?.d.service.template);
  const ver = $derived(gp?.d.service.currentRevision?.version ?? '');
  const sig = $derived(sigOf(t?.signature?.status));
  // the signature in plain words where Pacto read one (cold test 2, C11): an unread signature says nothing here, its
  // golden path's page explains it
  const sigNote = $derived(sig === 'signed' ? 'signed by its publisher' : sig === 'unsigned' ? 'not signed' : '');
  const crumbs = $derived<[string, string?][]>([['Offerings', '#/offerings'], ['Start a new service', withQ('#/offerings', { tab: 'start' })], [gp?.d.entity.label ?? name]]);

  // a name to start from, as the form starts on one: the person renames it before publishing
  let svc = $state('');
  // the owner is your team, taken from who you are; only when Pacto cannot tell your one team does the
  // form ask for it. The namespace is the service's name
  const oneTeam = untrack(() => (scope.teams.length === 1 ? scope.teams[0] : ''));
  let owner = $state(untrack(() => scope.teams[0] ?? ''));
  let nsKept = $state('');
  const namespace = $derived(nsKept || svc.trim());
  let repository = $state('');
  // the golden path's template variables, one name=value a line; the server checks them against its variables schema
  let vars = $state('');
  const tv = $derived(templateVariables(vars));
  // the skeletons the golden path offers (pacto init --from --language); none means its only one
  const skels = $derived(t?.skeletons ?? []);
  let language = $state(untrack(() => t?.skeletons?.[0]?.id ?? ''));
  // the offerings the golden path requests that the person turned off: the service is created without them
  let without = $state<string[]>([]);
  let busy = $state(false);
  let error = $state('');
  let plan = $state<CreateServiceAnswer | null>(null);
  let done = $state<CreateServiceAcceptAnswer | null>(null);
  const field = $derived(createFieldError(svc.trim(), owner.trim(), namespace.trim()));
  // the files only a person approves (CI, code owners, a Dockerfile or a secret reference): the first Publish stops on them
  const sensitive = $derived(plan?.plan?.sensitive ?? []);
  let reviewed = '';
  const refusals = $derived([...(plan?.refusal ? [plan.refusal] : []), ...(plan?.refusals ?? [])]);
  const code = $derived<CodeSpec | null>(!gp ? null : plan?.plan?.contract.text
    ? { title: plan.plan.service, ref: plan.plan.bundleRepo, cmd: plan.plan.initCli, mcp: 'pacto_block_plan', files: [{ name: 'pacto.yaml', kind: 'contract of the new service', text: plan.plan.contract.text },
      ...(plan.plan.files ?? []).map((f) => ({ name: f.path, kind: sensitive.includes(f.path) ? 'sensitive: a person reviews this file' : 'file it publishes', text: f.text }))] }
    : gp.contract && t?.instantiate ? { title: gp.d.entity.label, ref: t.instantiate.ref, digest: gp.digest, cmd: t.instantiate.cli, mcp: t.instantiate.mcp, files: [{ name: 'pacto.yaml', kind: 'golden path contract', text: gp.contract }, ...(gp.files ?? [])] } : null);

  const ap = $derived(t?.instantiate ? promptOf({ kind: 'new service', name: svc.trim() || 'my-service', goal: `Create a new service from the golden path ${gp!.d.entity.label} ${ver}`, cmd: t.instantiate.cli, mcp: t.instantiate.mcp, ev: [`golden path ${gp!.d.entity.label} ${ver}, ${sig}`, ...(t.requirements.items ?? []).map((r) => `requests ${r.offering}`)], steps: ['Ask for the service name and the owning team.', 'Run the command with the golden path reference.', 'A person publishes the first contract; CI publishes every change after it.'] }) : null);
  const inputs = (name = svc.trim(), ns = namespace.trim()) => ({ path: gp!.d.entity.key, name, owner: owner.trim() || undefined, namespace: ns, repository: repository.trim() || undefined, language: language || undefined, variables: tv.values, without: without.length ? without : undefined });
  const keep = (intent: string) => `pacto-create:${intent}`;

  async function ask(intentDigest?: string, over?: { name: string; ns: string }) {
    plan = await api.fleetCreateService({ ...inputs(over?.name, over?.ns), intentDigest });
    return plan;
  }
  async function write(mode: 'sign' | 'draft', p: CreateServiceAnswer) {
    const out = await api.fleetCreateServiceAccept({ ...inputs(), revision: p.plan?.revision, intentDigest: p.plan?.intentDigest, mode });
    if (out.refusal?.code === 'PlanStale' && out.plan) { plan = out.plan; error = 'The plan changed since you read it. Read it and publish again'; return; }
    if (out.refusal || out.refusals?.length) { plan = { ...p, refusal: out.refusal, refusals: out.refusals }; return; }
    done = out;
    // the new service resolves at once (#600 M16 phase 10): its page draws what was written and the next step until the
    // fleet reads its contract; a draft a person reviews first stays here with its Review the draft
    const n = p.plan?.service ?? svc.trim();
    keepFiles(n, out.files);
    remember({ name: n, from: gp!.d.entity.label, version: '0.1.0', ref: out.published || '', draft: !!out.draft, cli: out.initCli || p.plan?.initCli || t?.instantiate?.cli || '' });
    location.hash = out.acceptUrl ? withQ(pathOf(), { step: 'done', svc: n, ref: out.published || '', draft: out.draft ? '1' : '', signed: '' }) : `#/services/${encodeURIComponent(n)}`;
  }
  // the result read back from the address after a reload: what was written, without the plan's files
  const fromQ = $derived<CreateServiceAcceptAnswer | null>(route.query.get('step') === 'done' ? { published: route.query.get('ref') || undefined, draft: route.query.get('draft') === '1' } as CreateServiceAcceptAnswer : null);
  const res = $derived(done ?? fromQ);
  const resSvc = $derived(plan?.plan?.service ?? (svc.trim() || route.query.get('svc') || ''));
  async function run(f: () => Promise<void>) {
    if (busy) return;
    busy = true;
    error = '';
    try { await f(); } catch (e) { error = (e as Error).message || 'Pacto did not answer'; } finally { busy = false; }
  }

  // Publish: the plan, then the write it allows. A fresh signing login leaves the page and comes back with ?signed.
  const publish = () => run(async () => {
    if (field.field) { error = field.message; return; }
    if (tv.error) { error = tv.error; return; }
    done = null;
    const p = await ask();
    if (!p.plan?.intentDigest || p.refusal || p.refusals?.length) return;
    if (p.plan.sensitive?.length && reviewed !== p.plan.intentDigest) { reviewed = p.plan.intentDigest; return; }
    error = (await runSignedWrite(p, { verb: 'publish', key: keep, keep: { svc, owner, namespace, repository, language, vars, without }, back: (i) => `#/golden-paths/${encodeURIComponent(name)}/create?signed=${encodeURIComponent(i)}`, draft: () => write('draft', p) })) ?? '';
  });

  // Back from the signing login: the inputs kept for that intent, planned again and signed when the plan still matches.
  $effect(() => {
    const signed = route.query.get('signed');
    if (!signed || !gp) return;
    untrack(() => run(async () => {
      let p: CreateServiceAnswer | null = null;
      error = (await resumeSignedWrite<{ svc: string; owner: string; namespace: string; repository: string; language?: string; vars?: string; without?: string[] }>(signed, { verb: 'publish', key: keep,
        replan: async (kept) => { ({ svc, owner, repository } = kept); nsKept = kept.namespace; language = kept.language ?? language; vars = kept.vars ?? ''; without = kept.without ?? []; return (p = await ask(signed)); },
        sign: () => write('sign', p!) })) ?? '';
    }));
  });

  // Download zip: the files the plan generates, without publishing anything. It writes nothing, so an empty name
  // downloads as the placeholder's service (catalog-16), and an empty namespace takes the name.
  const download = () => run(async () => {
    const n = svc.trim() || 'my-service';
    const ns = namespace.trim() || n;
    const f = createFieldError(n, owner.trim(), ns);
    if (f.field) { error = f.message; return; }
    if (tv.error) { error = tv.error; return; }
    const files = done?.files?.length ? done.files : (await ask(undefined, { name: n, ns })).plan?.files ?? [];
    if (!files.length) { toast('Pacto returned no files for this plan'); return; }
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([zip(files) as BlobPart], { type: 'application/zip' }));
    a.download = `${n}.zip`;
    a.click();
    toast('Downloaded the generated repository as a zip');
  });
</script>

{#if !gp || !t}
  <NotFound kind="Golden path" {name} back={['Offerings', withQ('#/offerings', { tab: 'start' })]} />
{:else if res}
  <Crumb parts={crumbs} />
  <PageHeader title="Start from {gp.d.entity.label}" {code} />
  <BuiltBy />
  <section class="peak"><h2><span class="g g-ok" aria-hidden="true">✓</span> {res.draft ? 'Service saved as a draft' : 'Service created'}: {resSvc} 0.1.0</h2><p>Created from {gp.d.entity.label} {ver}; {#if res.published}its contract is in <span class="mono">{res.published}</span>{res.signed ? ', signed by you' : ''}{:else if res.draft}a person signs the draft before it publishes{/if}. Nothing is delivered yet.{#if res.appearsWithin}{' '}The fleet shows it within {res.appearsWithin}.{/if}</p><div class="actions">{#if res.acceptUrl}<a class="btn primary" href={res.acceptUrl}>Review the draft</a>{:else}<a class="btn primary" href="#/services/{encodeURIComponent(plan?.plan?.service ?? svc)}">Open {resSvc}</a>{/if}{#if res.files?.length}<button type="button" class="btn" onclick={download}>Download zip</button>{/if}<a class="btn" href="#/golden-paths/{encodeURIComponent(name)}">Back to {gp.d.entity.label}</a></div></section>
  <Cli s={res.initCli || plan?.plan?.initCli || t.instantiate?.cli || ''} mcp="pacto_block_plan" />
{:else}
  <Crumb parts={crumbs} />
  <PageHeader title="Start from {gp.d.entity.label}" {code} />
  <BuiltBy />
  <Fig question="What will exist after you publish?" answer="The first contract of a new service, under your identity: declared at 0.1.0 with nothing delivered.">
    <div class="flow"><Station name="{gp.d.entity.label} {ver}" sub="golden path{sigNote ? ` · ${sigNote}` : ''}" state={sig === 'signed' ? 'ok' : 'unknown'} /><span class="arrow"></span><Station name="{svc.trim() || 'your service'} 0.1.0" sub="contract in {plan?.plan?.bundleRepo || repository.trim() || 'the registry'}" state="inferred" /><span class="arrow dash"></span><Station name="Stages" sub="nothing delivered yet" state="unknown" /></div>
  </Fig>
  <div class="card"><div class="form"><label class="fld"><span>Golden path</span><select><option>{gp.d.entity.label} {ver}{sigNote ? ` (${sigNote})` : ''}</option></select></label><label class="fld"><span>Name (required)</span><input bind:value={svc} aria-required="true" autocomplete="off" spellcheck="false" placeholder="e.g. orders-api"><small>Lowercase letters, digits and dashes</small></label><label class="fld"><span>Language</span><select data-gplang="1" bind:value={language} title={skels.length ? undefined : 'This golden path declares no skeletons: the service starts from its own files'}>{#each skels as k (k.id)}<option value={k.id}>{k.name || k.id}</option>{:else}<option value="">the golden path's own files</option>{/each}</select><small>From the skeletons this path offers</small></label>{#if !oneTeam}<label class="fld"><span>Owner (required)</span><input bind:value={owner} aria-required="true" autocomplete="off" spellcheck="false" placeholder="your team"><small>Pacto cannot tell your one team, so name it; you must belong to it</small></label>{/if}<label class="fld gp-repo"><span>Repository (optional)</span><input bind:value={repository} autocomplete="off" spellcheck="false" placeholder="registry.example.com/team/{svc.trim() || 'orders-api'}"><small>Where its contract is stored. Empty stores it in this installation's registry, under the service name</small></label><details class="md"><summary>Template variables</summary><label class="fld"><span>Variables</span><textarea data-gpvars="1" bind:value={vars} rows="3" spellcheck="false" placeholder="replicas=3"></textarea><small>One name=value a line, checked against the golden path's template/variables.schema.json</small></label></details></div><p class="more gp-ladder">{followsWords(map) ?? 'Which environments the service moves through is unknown: Pacto could not read the Path to production.'}</p><dl class="kv gp-where"><dt>Namespace</dt><dd>{namespace || 'the service name'}. Pacto checks that you may create services there</dd>{#if oneTeam}<dt>Owner</dt><dd>{oneTeam}</dd>{/if}<dt>Generates</dt><dd>{(t.plugins ?? []).map((p) => p.name).join(', ') || 'the contract only'}</dd><dt>Comes with</dt><dd data-gp-comes>{#if t.requirements.items?.length}{#each t.requirements.items ?? [] as r (r.offering)}<label class="chk"><input type="checkbox" data-gp-keep={r.offering} checked={!without.includes(r.offering)} onchange={(e) => { without = e.currentTarget.checked ? without.filter((x) => x !== r.offering) : [...without, r.offering]; }}> {r.offering}</label>{/each}<p class="more">This golden path adds these. Clear one to create the service without it; you can add it later in its builder.</p>{:else}nothing else: add what it needs later in its builder{/if}</dd></dl>
    {#if error}<p class="callout warn" role="alert">{error}</p>{/if}
    {#if sensitive.length && !refusals.length}<p class="callout warn" role="alert" data-testid="create-sensitive-files">Sensitive files a person reviews before signing (CI, code owners, a Dockerfile or a secret reference): {#each sensitive as n, i (n)}{i ? ', ' : ''}<bdi class="mono">{n}</bdi>{/each}. Read them under Code, then Publish again.</p>{/if}
    {#if refusals.length}<ul class="callout warn" role="alert">{#each refusals as r, i (i)}<li><b class="mono">{r.code}</b> {r.message}{#if r.closest}{' '}(closest: {r.closest}){/if}</li>{/each}</ul>{/if}
    <div class="actions" style="margin-top:var(--sp-3)"><button class="btn primary" type="button" data-gpub="1" disabled={busy} onclick={publish}>Publish 0.1.0</button><button class="btn" type="button" disabled={busy} onclick={download}>Download zip</button>{#if ap}<AgentPrompt spec={ap} />{/if}</div>
    <!-- why this publish may open a sign-in when a change to a published service does not (cold test 3 M23) -->
    <p class="more" data-gp-signs>Publishing signs the first contract of the new service as you, so Pacto may ask you to sign in again first.</p></div>
  <details class="md"><summary>Start from your terminal instead</summary><pre class="code">{t.instantiate?.cli ?? ''}</pre></details>
  <Cli s={t.instantiate?.cli ?? ''} mcp={t.instantiate?.mcp} />
{/if}
