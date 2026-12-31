<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import { hrefFor } from '../../router.ts';
  import { isPending, validation, form } from '../../kit/validation.ts';
import { memberState } from '../../data/facts.ts';
  import { wordOf } from '../../data/states.ts';
  import { joinedClusterNames, missingOn, isMissing } from '../../data/sources.ts';
  import { accountOf, withAccount, readClusters, audAbout, type Aud, readSources, crossplaneBare, readBlock, listBlocks } from '../../data/ax/reads.ts';
  import Cli from '../../kit/Cli.svelte';
  import Empty from '../../kit/Empty.svelte';
  import { whoSaid, PLATFORM } from '../../../lib/session.svelte.ts';
  import { type Refusal as RefusalT } from '../../data/errors.ts';
  import PlanFields from '../../kit/PlanFields.svelte';
  import { planFields, filled } from '../../kit/planFields.ts';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { planChange } from '../../data/flows/reads.ts';
  // The Crossplane inspector's provider management, producersPanel() (#600 M13c2, D-205), on the kernel:
  // one page of GET /api/block/list?kind=producer, each producer's install detail per member (GET /api/block/get?
  // detail=install: whether the member holds it, the cloud identity it runs under and the policy generated from the
  // offerings that use it). Every write is a block plan (POST /api/block/plan, the call pacto block plan and
  // pacto_block_plan make), reviewed and published in the one Review and publish (kit/ChangeFlow, R5-04) by the plan's
  // intent digest, as you or saved as a draft a person accepts: Install a producer (a package by reference on the clusters you choose), Install on missing clusters, Upgrade, Edit, Delete and
  // the binding of a cloud identity. Pacto never holds a credential. A read that fails is unknown, never "no producer".
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { removal } from '../../kit/del.ts';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Term from '../../kit/Term.svelte';
  import Sw from '../../kit/Sw.svelte';
  import { openDialog, type CodeSpec } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { BlockList, BlockChangeBody } from '../../../lib/api.ts';
  import type { components } from '../../../lib/generated/schema.ts';
  import { untrack } from 'svelte';
  type Detail = components['schemas']['Block.InstallDetail'];
  type Ident = components['schemas']['Block.CloudIdentity'];

  // bare: the joined clusters no Crossplane instance covers (Data sources reads them), where Install it starts an install;
  // offering: the offering a page deep-links from (builder round 10 C25): the producer it uses is picked and its cloud
  // identity scrolled to
  // code: every producer declaration as published, for the page header's Code button (unified audit round 1, RC31): a
  // page never shows generated declarations inline beside a header without it
  let { bare: bareIn, offering = '', code = $bindable(null) }: { bare?: string[]; offering?: string; code?: CodeSpec | null } = $props();
  // a page that does not pass them (Build > The catalog, their one home) reads them from the one selector
  let bareRead = $state<string[]>([]);
  $effect(() => { if (!bareIn) void readSources().then(crossplaneBare, () => []).then((b) => (bareRead = b)); });
  const bare = $derived(bareIn ?? bareRead);
  let page = $state<BlockList | null | undefined>(undefined);
  let err = $state('');
  // each producer's install detail by name; null: Pacto could not read it, so its clusters are unknown
  let det = $state<Record<string, Detail | null>>({});
  // the clusters a producer installs on: the hub and the joined members, never a pending or found cluster
  let cls = $state<string[] | null>(null);
  let hub = $state('');
  let aud = $state<Aud | null>();
  $effect(() => {
    listBlocks({ kind: 'producer' }).then((p) => {
      page = p;
      if (p.blocks?.length) void readCode(p.blocks);
      for (const b of p.blocks ?? []) readBlock({ ref: b.ref, detail: 'install' }).then((d) => (det[b.name] = d.install ?? null), () => (det[b.name] = null));
      void audAbout((p.blocks ?? []).map((b) => `producer/${b.name}`), 'Crossplane').then((a) => (aud = a));
    }, (e) => { page = null; err = (e as Error)?.message || 'Pacto did not answer'; });
    readClusters().then((l) => { hub = l?.hub?.name ?? ''; cls = joinedClusterNames(l); }, () => (cls = null));
  });
  const missing = (d: Detail | null | undefined) => missingOn(d);

  // every write of this panel is a block flow (data/blockFlow) its one Review and publish (kit/ChangeFlow) plans and publishes
  // R15-forms (H4): each field states its invalidity from the plan its flow answers, at the field the refusal's path names
  const prfField = (p: string) => (p.includes('package') || p === 'version' ? 'package' : p.includes('type') ? 'type' : p.includes('principal') || p.includes('arn') || p.includes('identity') ? 'arn' : p.includes('mode') || p.includes('source') ? 'mode' : p.includes('cluster') || p.includes('member') || p.includes('install') ? 'cl' : p.includes('provider') ? 'prov' : '');
  // the plan of a form's change as it is typed: its refusals, each at the field its path names
  const checkOf = (change: () => Record<string, unknown>, live: () => boolean) => new FieldCheck(() => { const c = $state.snapshot(change()); return live() ? () => planChange(c as never).then((r) => r.refusals ?? []) : null; }, prfField);
  const flowOf = (change: () => Record<string, unknown>) => createBlockFlow(() => [$state.snapshot(change()) as unknown as BlockChangeBody]);
  const HOME = hrefFor('/build/catalog', { open: 'producers' });
  const applies = (n: string) => `${n} is published: the producer installer applies it.`;

  // Install a producer: any Crossplane package by reference, pinned by digest, on the clusters you choose; the kernel
  // refuses a tag (it can move) or a publisher the settings do not trust, at the field
  let ref = $state('');
  let pick = $state<string[] | null>(null);
  const chosen = $derived(pick ?? (hub ? [hub] : []));
  const nameOf = (r: string) => r.split('/').pop()?.split(/[:@]/)[0] ?? '';
  const typeOf = (r: string, n: string) => (/\/charts?\//.test(r) ? 'chart' : /^function-/.test(n) ? 'function' : /^configuration-/.test(n) ? 'configuration' : 'provider');
  const inst = flowOf(() => instChange);
  const instC = checkOf(() => instChange, () => !!ref.trim());
  // its form's one validation result (use:form): the refusals its check answered, which hold its ChangeFlow (blocked)
  const instV = $derived(validation([...instC.refused]));
  // Install a producer in Build's Create opens here with ?install=1 (#600 M15l D3): the one install flow
  let instOpen = $state(new URLSearchParams(location.hash.split('?')[1] ?? '').get('install') === '1');
  const instChange = $derived({ kind: 'producer', name: nameOf(ref.trim()), values: { type: typeOf(ref.trim(), nameOf(ref.trim())), package: ref.trim(), install: chosen.map((member) => ({ member })) } });
  const instCli = $derived(`pacto block plan producer/${nameOf(ref.trim()) || '<name>'} --values-json '${JSON.stringify({ package: ref.trim(), install: chosen.map((member) => ({ member })) })}'`);
  const toggle = (c: string, on: boolean) => { pick = on ? [...new Set([...chosen, c])] : chosen.filter((x) => x !== c); inst.reset(); };
  const instSentences = $derived<Sentence[]>(ref.trim() ? [{ text: `Install ${nameOf(ref.trim())} on ${chosen.join(', ') || 'no cluster'}`, remove: () => (ref = '') }] : []);
  function missingInstall(name: string) {
    const d = det[name]; if (!d) return;
    ref = d.package ?? ''; pick = [...new Set([...(d.clusters ?? []).map((c) => c.member)])]; instOpen = true;
    requestAnimationFrame(() => document.querySelector<HTMLElement>('.prod-inst')?.scrollIntoView({ block: 'start' }));
    void inst.preview();
  }
  // Crossplane is not seen on a joined cluster: the install starts there, with the package you name
  function installOn(c: string) { pick = [c]; instOpen = true; inst.reset(); requestAnimationFrame(() => { document.querySelector<HTMLElement>('.prod-inst')?.scrollIntoView({ block: 'start' }); document.querySelector<HTMLElement>('[data-pi="ref"]')?.focus(); }); }
  const instSpec = $derived(promptOf({ kind: 'producer', name: nameOf(ref.trim()) || 'a producer', goal: `Install ${nameOf(ref.trim()) || 'a Crossplane package'} on ${chosen.join(', ') || 'a cluster'}, pinned by digest`, cmd: instCli, mcp: 'pacto_block_plan {kind: producer}, then pacto_block_publish', person: true, personAct: 'publish the install',
    steps: ['Plan the producer install with pacto_block_plan; the package must be pinned by digest and its publisher trusted.', 'A person publishes it; the producer installer applies it on every chosen cluster.', 'Read the install detail with pacto_block_get {detail: install}: the producer is installed on every chosen cluster.'] }));

  // Edit (its type and the clusters it installs on, as form fields like Install, over the newest declaration: #600 M15l
  // D14) and Upgrade (a new package by reference)
  let cur = $state<{ name: string; ref: string; upgrade: boolean } | null>(null);
  let pkg = $state('');
  let edType = $state(''), edCls = $state<string[]>([]);
  let was = { type: '', cls: '' };
  let published = $state<string | null>(null);
  // only what changed is set; nothing changed is no plan
  const parsed = $derived.by(() => { const v: Record<string, unknown> = {}; if (edType && edType !== was.type) v.type = edType; if (edCls.length && [...edCls].sort().join() !== was.cls) v.install = edCls.map((member) => ({ member })); return Object.keys(v).length ? v : null; });
  const edChange = $derived(cur?.upgrade ? { kind: 'producer', name: cur.name, values: { package: pkg.trim() } } : { kind: 'producer', name: cur?.name ?? '', values: parsed ?? {} });
  const ed = flowOf(() => edChange);
  const edC = checkOf(() => edChange, () => !!cur && (cur.upgrade ? !!pkg.trim() : !!parsed));
  // its form's one validation result (use:form): the refusals its check answered, which hold its ChangeFlow (blocked)
  const edV = $derived(validation([...edC.refused]));
  // the change in sentences: an upgrade's new package, an edit's type and clusters, each taken out on its own
  const edSentences = $derived.by((): Sentence[] => {
    if (!cur) return [];
    if (cur.upgrade) return pkg.trim() ? [{ text: `Upgrade ${cur.name} to ${pkg.trim()}` }] : [];
    const out: Sentence[] = [];
    if (parsed?.type) out.push({ text: `Type: ${was.type || 'as published'} → ${edType}`, remove: () => (edType = was.type) });
    if (parsed?.install) out.push({ text: `Clusters: ${edCls.join(', ')}`, remove: () => (edCls = was.cls ? was.cls.split(',') : []) });
    return out;
  });
  const edCli = $derived(cur?.upgrade ? `pacto block plan producer/${cur.name} --values-json '${JSON.stringify({ package: pkg.trim() })}'` : `pacto block plan producer/${cur?.name ?? '<name>'} --values-json '${JSON.stringify(parsed ?? {})}'`);
  function open(x: { name: string; ref: string }, mode: 'edit' | 'upgrade') {
    member = null; cur = { ...x, upgrade: mode === 'upgrade' }; published = null; ed.reset();
    pkg = det[x.name]?.package ?? '';
    const d0 = det[x.name]; edType = d0?.package ? typeOf(d0.package, x.name) : ''; edCls = (d0?.clusters ?? []).map((c) => c.member); was = { type: edType, cls: [...edCls].sort().join() };
    openDialog({ kind: 'custom', label: mode === 'upgrade' ? `Upgrade ${x.name}` : `Edit producer ${x.name}`, body: dlg });
    if (mode === 'upgrade') void ed.preview();
    else if (x.ref) readBlock({ ref: x.ref, detail: 'code' }).then((d) => (published = d.declarations ?? ''), () => (published = ''));
  }
  const verOf = (n: string) => det[n]?.version ?? '';
  // the upgrade plans again a moment after the package changes, so what it shows is always the plan of what is typed
  const replan = () => ed.previewSoon(400);
  // Code: every producer declaration as published (pacto block get --detail code), shown by the header's Code button
  async function readCode(blocks: NonNullable<BlockList['blocks']>) {
    const texts = await Promise.all(blocks.map((b) => readBlock({ ref: b.ref, detail: 'code' }).then((d) => d.declarations ?? '', () => `# Pacto could not read ${b.ref}, so its declaration is unknown here.`).then((t) => `# ${b.ref}\n${t.trim()}`)));
    code = { title: 'Producers', ref: 'producer', cmd: 'pacto block list --kind producer', mcp: 'pacto_block_list {"kind":"producer"}', files: [{ name: 'producers.yaml', kind: 'as published', text: texts.join('\n---\n') }] };
  }
  // one producer on one member: its state, the manifests at the govern level and what an agent does there
  let member = $state<{ name: string; c: NonNullable<Detail['clusters']>[number] } | null>(null);
  const openMember = (name: string, c: NonNullable<Detail['clusters']>[number]) => { cur = null; member = { name, c }; openDialog({ kind: 'custom', label: `${name} on ${c.member}`, body: dlg }); };
  const edSpec = $derived(promptOf({ kind: 'producer', name: cur?.name ?? 'a producer', goal: cur?.upgrade ? `Prepare this upgrade: upgrade ${cur.name} from v${verOf(cur.name)}` : `Change the producer ${cur?.name ?? ''}`, cmd: edCli, mcp: 'pacto_block_plan, then pacto_block_publish', person: true, personAct: cur?.upgrade ? 'publish the upgrade' : 'publish the producer',
    steps: [cur?.upgrade ? 'Plan the upgrade with pacto_block_plan; the kernel refuses a version that drops a field an offering binds or strands a stored version.' : 'Plan the producer with pacto_block_plan (kind producer, the values you set).', 'Show the plan and its refusals to a person.', 'A person publishes the plan you reviewed by its intent digest.'] }));

  // Cloud identity: each provider's ServiceAccount binds to a workload identity per member through its ProviderConfig
  const SOURCES: Record<string, [string, string][]> = { aws: [['IRSA', 'AWS IRSA role ARN'], ['PodIdentity', 'EKS Pod Identity role ARN']], gcp: [['InjectedIdentity', 'GKE Workload Identity service account']], azure: [['OIDCTokenFile', 'Azure Workload Identity client ID']] };
  const PRINCIPAL: Record<string, string> = { aws: 'Role ARN', gcp: 'Service account', azure: 'Client ID' };
  const used = $derived([...new Set(Object.values(det).flatMap((d) => d?.usedBy ?? []))]);
  const withId = $derived(Object.entries(det).filter(([, d]) => d?.clusters?.some((c) => c.identity)).map(([n]) => n));
  let ciProv = $state(''), ciCl = $state('');
  const prov = $derived(ciProv in det ? ciProv : withId.find((n) => !!offering && det[n]?.usedBy?.includes(offering)) ?? withId[0] ?? '');
  let scrolled = false;
  $effect(() => { if (offering && prov && !scrolled && det[prov]?.usedBy?.includes(offering)) { scrolled = true; requestAnimationFrame(() => document.getElementById('pi-ci')?.scrollIntoView({ block: 'start' })); } });
  const idCls = $derived((det[prov]?.clusters ?? []).filter((c) => c.identity).map((c) => c.member));
  const cl = $derived(idCls.includes(ciCl) ? ciCl : idCls[0] ?? '');
  const id = $derived<Ident | undefined>(det[prov]?.clusters?.find((c) => c.member === cl)?.identity);
  let src = $state(''), principal = $state('');
  const ci = flowOf(() => ciChange);
  const ciC = checkOf(() => ciChange, () => !!prov);
  // its form's one validation result (use:form): the refusals its check answered, which hold its ChangeFlow (blocked)
  const ciV = $derived(validation([...ciC.refused]));
  // the refusals of the last identity plan, kept once the review goes back to the form: a value the plan requires that the
  // section draws no field for becomes one (kit/planFields, round 9 B6), and a plan refused only for such values goes
  // straight back to the form to draw them
  let ciAll = $state<RefusalT[]>([]);
  $effect(() => { if (!ci.plans.length || ci.busy) return; const e = ci.errs; ciAll = e; if (e.length && e.every((r) => isPending(r) && !!r.path)) untrack(() => ci.reset()); });
  $effect(() => { src = id?.source ?? ''; principal = id?.principal ?? ''; ci.reset(); ciAll = []; ciExtra = {}; checked = ''; });
  let ciExtra = $state<Record<string, string>>({});
  const ciFields = $derived(planFields(ciAll, ['identity', 'identity.source', 'identity.principal'], ciExtra));
  // the policy and the account follow the principal as typed: an ARN names its account (round 9 B6: the policy kept
  // 123456789012 after the Role ARN said 999999999999)
  const ciAccount = $derived(accountOf(principal) || id?.account || '');
  const ciPolicy = $derived(id?.policy ? withAccount(id.policy, id.account ?? '', ciAccount) : null);
  let checked = $state('');
  const ciChange = $derived({ kind: 'producer', name: prov, values: { ...filled(ciExtra), identity: (det[prov]?.clusters ?? []).filter((c) => c.identity).map((c) => ({ member: c.member, cloud: c.identity!.cloud, source: c.member === cl ? src : c.identity!.source, ...(c.member === cl ? (principal.trim() ? { principal: principal.trim() } : {}) : c.identity!.principal ? { principal: c.identity!.principal } : {}) })) } });
  const changed = $derived(!!id && (src !== id.source || principal.trim() !== (id.principal ?? '')));
  const ciSentences = $derived<Sentence[]>(changed || ciFields.length ? [{ text: `${prov} on ${cl} binds to ${SOURCES[id?.cloud ?? '']?.find(([v]) => v === src)?.[1] ?? (src === 'Secret' ? 'a static credential' : src)}${principal.trim() ? `: ${principal.trim()}` : ''}`, remove: () => { src = id?.source ?? ''; principal = id?.principal ?? ''; } }] : []);
  const ciSpec = $derived(promptOf({ kind: 'cloud identity', name: `${prov} on ${cl}`, goal: `Bind ${prov} on cluster ${cl} to a workload identity with the generated least-privilege policy`, ev: [`policy generated from the offerings that use ${prov}`, `cluster ${cl}`], cmd: `pacto block get producer/${prov} --detail install --cluster ${cl} -o yaml`, mcp: 'pacto_block_get {detail: install}',
    steps: [`Read the generated policy and ProviderConfig for ${cl} with pacto_block_get {detail: install}.`, 'Ask a person to attach the policy in that cloud account; Pacto never holds the credential.', `Run ${id?.check ?? 'pacto block test'}: the identity can do exactly what the offerings allow.`] }));
</script>

<!-- a plan refusal of a value shows at its field (det3 rule: the field it names, while it holds the send): each form says its
     check's refusals here, and its ChangeFlow waits on them (blocked) -->
{#snippet said(c: FieldCheck, ks: string[])}{#each ks as k (k)}{#if c.of(k)}<p class="ferr" data-ferr={k} data-code={c.at(k)[0]?.code}>{c.of(k)}</p>{/if}{/each}{/snippet}
{#snippet edCode()}<details class="md"><summary>Code</summary><pre class="code">{ed.plan?.declarations || edCli}</pre></details>{/snippet}
{#snippet edForm()}<div class="form" use:form={edV}><label class="fld"><span>Type</span><select data-prf="type" bind:value={edType} aria-invalid={edC.invalid('type')} onchange={() => ed.reset()}>{#if !edType}<option value="">as published</option>{/if}{#each ['provider', 'function', 'configuration', 'chart'] as t2 (t2)}<option value={t2}>{t2 === 'provider' ? 'Crossplane provider' : t2 === 'chart' ? 'Helm chart' : `Crossplane ${t2}`}</option>{/each}</select></label>{@render said(edC, ['type'])}
      <fieldset class="fld"><legend>Clusters: hub and members</legend>{#if cls}{#each cls as c (c)}<label class="chk"><input type="checkbox" data-prf-cl={c} checked={edCls.includes(c)} onchange={(e) => { edCls = e.currentTarget.checked ? [...new Set([...edCls, c])] : edCls.filter((x) => x !== c); ed.reset(); }}> {c}{c === hub ? ' (control plane)' : ''}</label>{/each}{:else}<p class="more">Pacto could not read the clusters, so where it can install is unknown.</p>{/if}</fieldset></div>
    {#if !parsed}<p class="more">Change the type or the clusters to plan the next declaration. A new package is an Upgrade.</p>{/if}{@render edCode()}{/snippet}
{#snippet instForm()}<div class="form" use:form={instV}><label class="fld"><span>Add by reference</span><input data-pi="ref" bind:value={ref} aria-invalid={instC.invalid('package')} oninput={() => inst.reset()} placeholder="xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0@sha256:…" autocomplete="off" spellcheck="false"><small>any OCI package (xpkg.upbound.io, ghcr.io or a private registry), pinned by <Term k="digest" text="digest" />, from a trusted publisher</small></label>{@render said(instC, ['package'])}
    <fieldset class="fld"><legend>Clusters: hub and members</legend>{#if cls}{#each cls as c (c)}<label class="chk"><input type="checkbox" data-pic={c} checked={chosen.includes(c)} onchange={(e) => toggle(c, e.currentTarget.checked)}> {c}{c === hub ? ' (control plane)' : ''}</label>{/each}{:else}<p class="more">Pacto could not read the clusters, so where it can install is unknown.</p>{/if}</fieldset></div>
  <Cli s={instCli} />{/snippet}
{#snippet ciForm()}<PlanFields fields={ciFields} bind:values={ciExtra} onchange={() => ci.reset()} />{/snippet}

{#snippet dlg()}{#if cur}
  {#if cur.upgrade}{@const lbl = `Upgrade ${cur.name} from v${verOf(cur.name)}`}{@const uses = det[cur.name]?.usedBy ?? []}<h2 tabindex="-1">{lbl} <span class="more">{cur.name}</span></h2>
    <h3 class="h4">Impact</h3>{#if uses.length}<ul class="rows del-uses">{#each uses as u (u)}<li><span class="t1">{u}</span><span class="more">renders through it</span></li>{/each}</ul>{:else}<Empty title="No offering renders through it" why="so the upgrade changes no running offering." act={null}><a class="btn" href={hrefFor('/build/catalog', { open: 'offerings' })}>Open the offerings</a></Empty>{/if}
    <!-- the package stays editable while its plan shows: the upgrade plans again a moment after it changes -->
    <div class="form"><label class="fld"><span>New package, by reference</span><input data-prf="package" bind:value={pkg} aria-invalid={edC.invalid('package')} oninput={replan} disabled={!!ed.published.length} autocomplete="off" spellcheck="false"><small>pinned by its digest; the kernel refuses a version that drops a field an offering binds or strands a stored version</small></label>{@render said(edC, ['package'])}</div>
    <ChangeFlow flow={ed} kind="producer" name={cur.name} home={HOME} sentences={edSentences} edit={edCode} what={`the upgrade of ${cur.name}`} next="Plan the upgrade" owner={PLATFORM} done={applies(cur.name)} />
    <div class="actions"><AgentPrompt spec={edSpec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {:else}<h2 tabindex="-1">Edit producer <span class="more">{cur.name}</span></h2>
    <details class="md"><summary>As published</summary><pre class="code">{published ?? 'Pacto is reading the published declaration…'}{#if published === ''}Pacto could not read the published declaration, so it is unknown here.{/if}</pre></details><p class="more">Only the fields you set change; everything else stays as published.</p>
    <ChangeFlow flow={ed} blocked={edV.why} kind="producer" name={cur.name} home={HOME} sentences={edSentences} edit={edForm} what="the producer" next="Plan the change" owner={PLATFORM} done={applies(cur.name)} />
    <div class="actions"><AgentPrompt spec={edSpec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {/if}
{:else if member}{@const m = member}<h2 tabindex="-1">{m.name} on {m.c.member} <span class="more">{memberState(m.c.state).word}</span></h2>
  <dl class="kv"><dt>state</dt><dd>{memberState(m.c.state).tone === 'unknown' ? `unknown: Pacto could not read what ${m.c.member} has` : m.c.state}{m.c.code ? ` (${m.c.code})` : ''}</dd><dt>level</dt><dd>{det[m.name]?.level}: {wordOf('producer.applies', det[m.name]?.level)}</dd><dt>read it</dt><dd><code class="mono">{m.c.next}</code></dd></dl>
  {#if m.c.manifests}<details class="md" open><summary>Code</summary><pre class="code">{m.c.manifests}</pre></details>{/if}
  <div class="actions">{#if isMissing(m.c)}<button type="button" class="btn primary" data-dclose="1" onclick={() => missingInstall(m.name)}>Install it</button>{/if}<AgentPrompt spec={promptOf({ kind: 'producer install', name: `${m.name} on ${m.c.member}`, goal: m.c.prompt, cmd: m.c.next, mcp: 'pacto_block_get {detail: install}', person: true, personAct: 'install the producer', steps: [m.c.prompt] })} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/if}{/snippet}

<h3 class="h4">Producers <span class="more">{page ? 'installed' + (page.hidden ? ', and some you cannot see' : '') : ''}</span></h3>
{#if page === undefined}<p class="more" role="status" aria-busy="true">Pacto is reading the producers it installs…</p>
{:else if page === null}<p class="more" role="status">The producers Pacto installs are unknown: {err}.</p>
{:else if page.blocks?.length}<ul class="rows prod-l2">{#each page.blocks as b (b.ref)}{@const d = det[b.name]}{@const miss = missing(d)}<li>
  <span class="t1"><b>{b.name}</b> <span class="mono more" title={d?.producer ?? b.ref}>{d?.version ?? ''}</span></span>
  {#if d}<span class="more" title={d.signer ? `signed by ${whoSaid(d.signer.replace(/^oidc:/, ''))}` : 'no verified signature'}>used by {d.usedBy?.length ? d.usedBy.join(', ') : 'no offering'}</span>
    <span class="more prod-cl" aria-label="{b.name} per cluster">{#each d.clusters ?? [] as c (c.member)}{@const t = memberState(c.state).tone}<Sw status={t}><button type="button" class="linkb" data-prcl="{b.name}|{c.member}" onclick={() => openMember(b.name, c)}>{c.member}</button>: {memberState(c.state).health}</Sw>{' '}{/each}</span>
    {#if miss.length}<span class="more" title="{d.usedBy?.length ? d.usedBy.join(', ') : 'Its offerings'} render where it installs: {miss.join(', ')} still {miss.length > 1 ? 'need' : 'needs'} it">{miss.join(', ')} still {miss.length > 1 ? 'need' : 'needs'} it</span>{/if}
  {:else if d === null}<span class="more">Pacto could not read where it is installed, so its clusters are unknown.</span>{/if}
  <span class="actions">{#if miss.length}<button type="button" class="btn sm primary" data-pimiss={b.name} onclick={() => missingInstall(b.name)}>Install on missing clusters</button>{/if}<button type="button" class="btn sm" data-predit={b.name} onclick={() => open({ name: b.name, ref: b.ref }, 'edit')}>Edit</button><button type="button" class="btn sm" data-prup={b.name} disabled={!d?.package} onclick={() => open({ name: b.name, ref: b.ref }, 'upgrade')}>Upgrade</button><DelMenu items={[{ key: `producer:${b.name}`, label: 'Delete', heading: 'Delete producer', verb: 'Delete', kind: 'producer', name: b.name, uses: d?.usedBy ?? [], usesLabel: 'What uses it', change: removal('producer', b.name, 'Delete') }]} owner={PLATFORM} sm /></span></li>{/each}</ul>{#if page.nextCursor}<p class="more">More producers than one page: an unlisted one is unknown here (pacto block list --kind producer).</p>{/if}
{:else}<p class="more">Pacto installs no producer yet.</p>{/if}
{#if bare.length}<ul class="rows" aria-label="Clusters with no Crossplane">{#each bare as c (c)}<li><span class="t1"><Sw status="unknown" word="Crossplane is not seen on {c}" /></span><span class="r"><button type="button" class="btn sm" data-xpinst={c} onclick={() => installOn(c)}>Install it</button></span></li>{/each}</ul>{/if}
<p class="more">Any Crossplane package works when it is pinned by <Term k="digest" text="digest" /> and its publisher is trusted. <a href="#/settings?q=publishers">Add a trusted publisher in Settings</a></p>

<details class="md prod-inst" bind:open={instOpen}><summary data-prinstall="1">Install a producer</summary><p class="more">Any Crossplane package, from any OCI registry, on any connected cluster.</p>
  <ChangeFlow flow={inst} blocked={instV.why} kind="producer" name={nameOf(ref.trim())} home={HOME} sentences={instSentences} edit={instForm} what={`the install of ${nameOf(ref.trim()) || 'the producer'}`} next="Plan the install" owner={PLATFORM} done={applies(nameOf(ref.trim()))} />
  <div class="actions"><AgentPrompt spec={instSpec} /></div>
</details>

<h3 class="h4" id="pi-ci">Cloud identity <span class="more">Pacto keeps no cloud credentials</span></h3><p class="more">Each <Term k="producer" text="producer" />'s ServiceAccount is bound to a workload identity through its ProviderConfig. Pacto generates the least-privilege policy from what the offerings that use it allow. Identity is set for each one on each cluster: members can run in other accounts or projects.</p>
{#if !withId.length}{@const reading = !(page && Object.keys(det).length === (page.blocks?.length ?? 0))}{#if reading}<p class="more" aria-busy={page !== null ? 'true' : undefined}>Pacto is reading the cloud identity of each producer…</p>{:else}<Empty title="No producer names a cloud identity yet" why="Its ProviderConfig binds none, so the producer acts with no workload identity." act={{ label: 'Open the producers', href: hrefFor('/build/catalog', { open: 'producers' }) }} />{/if}
{:else}
  <div class="form ci-pick" use:form={ciV}><label class="fld"><span><Term k="producer" text="Producer" /></span><select data-ci="prov" value={prov} aria-invalid={ciC.invalid('prov')} onchange={(e) => (ciProv = e.currentTarget.value)}>{#each Object.keys(det) as n (n)}<option value={n}>{n}</option>{/each}</select></label><label class="fld"><span>Cluster</span><select data-ci="cl" value={cl} aria-invalid={ciC.invalid('cl')} onchange={(e) => (ciCl = e.currentTarget.value)}>{#each idCls as c (c)}<option value={c}>{c}</option>{/each}</select></label>{@render said(ciC, ['prov', 'cl'])}</div>
  {#if !id}<p class="more">{prov} names no cloud identity{det[prov] === null ? ' Pacto could read' : ''}: it runs under the cluster's own identity, or its install detail is unknown.</p>{:else}<div class="ci-box">
    <div class="form" use:form={ciV}><label class="fld"><span>{prov} on {cl} binds to</span><select data-ci="mode" bind:value={src} aria-invalid={ciC.invalid('mode')} onchange={() => ci.reset()}>{#each SOURCES[id.cloud] ?? [] as [v, l] (v)}<option value={v}>{l}</option>{/each}<option value="Secret">a static credential (not recommended)</option></select></label><label class="fld"><span>{PRINCIPAL[id.cloud] ?? 'Principal'}</span><input data-ci="arn" bind:value={principal} aria-invalid={ciC.invalid('arn')} oninput={() => ci.reset()} autocomplete="off" spellcheck="false"></label>{@render said(ciC, ['mode', 'arn'])}</div>
    {#if src === 'Secret'}<p class="callout warn"><b>Long-lived secret; prefer workload identity.</b> The key comes from your secrets store, never from Pacto, and the ProviderConfig reads it as a Secret reference.</p>{/if}
    <h4 class="h4">Generated policy <span class="more">{det[prov]?.usedBy?.length ? `from ${det[prov]!.usedBy!.join(', ')}: only what they allow` : 'no offering uses it yet: it allows nothing'}{ciAccount ? ` · account ${ciAccount}` : ''}</span></h4>{#if id.excluded?.length}<p class="more" data-ci-excluded={id.excluded.join(' ')}>Left out: {id.excluded.join(', ')} {id.excluded.length > 1 ? 'allow' : 'allows'} other cloud accounts only, so this policy grants nothing for {id.excluded.length > 1 ? 'them' : 'it'}.</p>{/if}{#if ciPolicy}<pre class="code ci-pol" data-ci-account={ciAccount}>{JSON.stringify(ciPolicy, null, 2)}</pre>{:else}<p class="more">The policy is unknown: {id.unknown?.join('; ') || 'Pacto could not generate it'}.</p>{/if}
    <details class="md"><summary>ProviderConfig on {cl}</summary><pre class="code">{id.providerConfig}</pre></details>
    <details class="md"><summary>Terraform and CLI</summary><pre class="code">{[id.snippets.Terraform, id.snippets.CLI].filter(Boolean).join('\n\n')}</pre></details>
    <ChangeFlow flow={ci} blocked={ciV.why} kind="producer" name={prov} home={HOME} sentences={ciSentences} edit={ciForm} what={`the identity binding on ${cl}`} next="Plan the identity binding" owner={PLATFORM} done={applies(prov)} />
    <div class="actions"><button type="button" class="btn" data-cicheck="{prov}|{cl}" onclick={() => (checked = id!.check)}>Check the identity</button><AgentPrompt spec={ciSpec} /></div>
    {#if checked}<p class="more ci-res" role="status">Export the policy attached to the identity on {cl} as attached.json, then run <code>{checked}</code>: it compares it with the generated one, action by action.</p>{/if}
  </div>{/if}
{/if}
<h3 class="h4">Pacto's own access</h3><p class="more">Pacto may create only the <Term k="claim" text="claims" /> of accepted offerings{used.length ? ` (${used.join(', ')})` : ''}: a ClusterRole limited to those kinds; Crossplane's <Term k="producer" text="producers" /> create the cloud resources with their own identity.</p>
<dl class="kv prod-inst-id"><dt>installer</dt><dd><span class="mono">pacto-producer-installer</span>: a separate role a person grants; it applies the producers a person published</dd><dt>agents</dt><dd>an agent prepares the install; a person with the role confirms it</dd></dl>
{#if aud}<AuditSection {...aud} ref="source/crossplane" fold />{/if}
