<script lang="ts">
  import { send } from '../../data/write.ts';
  import { publishSigned } from '../../data/freshSignIn.ts';
  import { proposalOf, propose } from '../../kit/propose.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { refusalOf, personLine } from '../../data/errors.ts';
  import Refusal from '../../kit/Refusal.svelte';
  import Act from '../../kit/Act.svelte';
  // viewConnect(): one Connect pattern, What → Choices → Review and publish. The kinds and their states are
  // the snapshot's (srcModel), what Pacto found are the detected providers no connected source reads yet. Each kind fills
  // its source block's closed fields (SRC_DOC); Review and publish plans the block (POST /api/block/plan, kind source),
  // which checks the document, the allowed hosts and applier overlaps, and Publish writes the plan you reviewed by its
  // intent digest. The result's address carries the reference, so it survives a reload.
  import { untrack } from 'svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { withQ, pathOf } from '../../kit/kit.ts';
  import { srcModel, srcFound, SRC_DOC, connectCheck, connectRules, sourceDoc, sourceName, connectCode, sourceQueryOf } from './ops.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { forget } from '../../data/core.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import type { readSources } from '../../data/api/ops.ts';
  import type { Route } from '../../router.ts';
  import SrcSetup from './SrcSetup.svelte';
  import { validation, form } from '../../kit/validation.ts';
  import { draftSaid, DRAFT_HREF, SOURCE_MCP } from '../../kit/vocab.ts';

  let { src, route }: { src: Awaited<ReturnType<typeof readSources>>; route: Route } = $props();
  // q: the address with what is being typed laid over it, so every check (the endpoint's shape and host, the required
  // fields) reads each key as it is typed, not on blur (round 3 W04); a field still writes the address on change
  let live = $state<Record<string, string>>({});
  // R5-12 (RC05): every link the form draws (Continue, the step pills, Back) carries the live input, so the step it opens
  // reads what was typed, never the address as it was before the typing (an enabled Continue that lost the endpoint)
  const wq = $derived.by(() => { void route; const l = { ...live }; return (b: string, o: Record<string, string | number>) => withQ(b, { ...l, ...o }); });
  let liveAt = '';
  $effect.pre(() => { const h = route.query.toString(); if (h !== liveAt) { liveAt = h; live = {}; } });
  const p = $derived.by(() => { const q = new URLSearchParams(route.query); for (const [f, v] of Object.entries(live)) q.set(f, v); return q; });
  const STEPS = ['What', 'Choices', 'Review and publish'];
  const KINDS = $derived(srcModel(src).filter((k) => SRC_DOC[k.id]));
  const k = $derived(KINDS.find((x) => x.id === p.get('kind')));
  const doc = $derived(k ? SRC_DOC[k.id] : null);
  const done = $derived(p.get('step') === 'done' && !!k);
  // a step opens only once the steps before it pass (path coverage, root cause 2): Review and publish with a choice that
  // does not pass stays on Choices, where the field says what to fix beside the disabled primary
  const asked = $derived(done ? 4 : !k ? 1 : Math.max(1, Math.min(3, +(p.get('step') || 1) || 1)));
  const ep = $derived(p.get('ep') ?? '');
  const CL = $derived(src.clusters);
  const hubName = $derived(CL?.hub.name || 'hub');
  const members = $derived([...(CL ? [hubName] : []), ...(CL?.clusters ?? []).filter((c) => c.state === 'approved').map((c) => c.name || c.uid)]);
  const nss = $derived(['*', ...new Set((src.providers.meta.sources ?? []).flatMap((s) => s.namespaces ?? []))]);
  const scl = $derived(p.get('scl') || members[0] || '');
  const sns = $derived(p.get('sns') || '*');
  // the names of the sources already connected, so a new connection is a new instance (sourceName)
  let taken = $state<string[]>([]);
  $effect(() => { if (!p.get('edit')) void api.blockList({ kind: 'source' }).then((l) => (taken = (l.blocks ?? []).map((b) => b.name)), () => {}); });
  const name = $derived(k ? sourceName(k.id, p, members[0] || '', p.get('edit') ? [] : taken) : '');
  let epRef = $state<{ code: string; message: string } | null>(null);
  let epSeq = 0;
  // one validation result (RC05): the name, every required field (the conditional Secret reference too) and the host
  // Pacto refused; it drives the field messages, Review and publish, the step pills and the Review refusal
  const OK = validation([]);
  const v = $derived(k ? validation([['name', !/^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/.test(name), 'Name it in lower-case letters, digits and dashes.'], ...connectRules(k.id, p, scl), ['ep', !!epRef, epRef?.message ?? '']]) : null);
  const codeOf = (f: string) => (f === 'name' ? 'NameInvalid' : f === 'ep' ? (connectCheck(ep, doc?.ep)?.code ?? epRef?.code ?? 'ParameterOutOfRange') : 'ParameterRequired');
  const bad = $derived(v && !v.ok ? { code: codeOf(v.reasons[0].field), msg: v.why, field: v.reasons[0].field } : null);
  const step = $derived(asked === 3 && bad ? 2 : asked);
  const found = $derived(srcFound(src));
  // the endpoint's own error shows once something is typed there; an empty endpoint is told by the step's Fix this line
  const epBad = $derived(!!v?.of('ep') && !!ep.trim());
  // Choices: once the endpoint has the shape the schema states, Pacto checks it (POST /api/block/plan, kind source), so a
  // host outside the installation's sources.allowedHosts is refused at its field with its code, not first at Review
  // The plan also gives the document's intent digest, which the Code view names.
  let choiceDigest = $state('');
  $effect(() => {
    const my = ++epSeq;
    void values;
    if (step !== 2 || !k || (doc?.ep && connectCheck(ep, doc.ep))) { epRef = null; choiceDigest = ''; return; }
    // the endpoint's refusal: one at its path, or HostNotAllowed, which the plan may answer as a refused request
    const at = 'values.' + (doc?.ep === 'account' ? 'account' : doc?.ep);
    const mine = (rs: { code: string; path?: string; message: string }[], dig = '') => { if (my !== epSeq) return; choiceDigest = dig; epRef = doc?.ep ? rs.find((x) => x.path === at || x.code === 'HostNotAllowed') ?? null : null; };
    api.blockPlan(untrack(change)).then((r) => mine(r.refusals ?? [], r.intentDigest ?? ''), (e) => mine([refusalOf(e)]));
  });
  const values = $derived(k ? sourceDoc(k.id, p, members[0] || '') : {});
  // Edit opens the source block as published: an endpoint or Secret the address does not carry is read from the newest
  // version of the block it names, so Review and publish replans the same document (#600 M15l)
  let filled = '';
  $effect(() => {
    if (!p.get('edit') || !k || !doc || step !== 2 || filled === k.id + '/' + name) return;
    const want = name, kind = k.id; filled = kind + '/' + want;
    void api.blockList({ kind: 'source', q: want }).then((l) => {
      const v = (l.blocks ?? []).find((b) => b.name === want)?.values as Record<string, unknown> | undefined;
      if (!v || want !== name || kind !== k?.id) return;
      const add = sourceQueryOf(kind, v, p);
      if (Object.keys(add).length) location.replace(withQ(pathOf(), add));
    }, () => {});
  });
  // ap() on the flow: plan the connection, show what it reads, a person publishes
  const spec = $derived(promptOf({ kind: 'data source', name: k ? k.t : 'a data source', goal: `Connect ${k ? k.t : 'a data source'} to Pacto`, payoff: k ? k.g : 'Pacto sees more of what runs', ev: [k ? (ep ? `endpoint ${ep}` : `source/${name}`) : 'pick a kind'], codes: bad ? [bad.code] : [], cmd: `pacto block plan source/${k ? name : '<type>'} --values-json '${JSON.stringify(values)}'`, mcp: SOURCE_MCP, steps: ['Plan the connection with pacto_block_plan, kind source.', 'Show what Pacto will read and what changes for services.', 'A person publishes; credentials stay in the cluster.'] }));
  // R4-13 (RC05): a field kept in the address as it changes, without navigating: a hash change re-rendered the form under
  // the pointer and reset the typed values, so a click on Review right after typing (no Tab) lost the endpoint. The live
  // values (live) stay what the form reads; the address keeps them for a reload or a shared link
  const setF = (t: EventTarget | null) => { const el = t as HTMLInputElement | HTMLSelectElement | null; if (!el?.dataset?.f) return; live = { ...live, [el.dataset.f]: el.value }; history.replaceState(history.state, '', withQ(pathOf(), { ...Object.fromEntries(new URLSearchParams(route.query)), ...live, page: '' })); };
  const key = (e: KeyboardEvent) => { if (e.key === 'Enter') { e.preventDefault(); setF(e.target); } };
  $effect(() => { void step; requestAnimationFrame(() => document.querySelector<HTMLElement>('#app h1')?.focus({ preventScroll: true })); });

  // Review and publish: Pacto's plan of the source block, then the publish of the plan you reviewed
  let plan = $state<BlockPlan | null>(null);
  let refusals = $state<{ code: string; path?: string; message: string }[]>([]);
  let busy = $state(false);
  const code = $derived(k && step < 4 ? { ...connectCode(k.id, name, values), digest: (step === 3 ? plan?.intentDigest : choiceDigest) || undefined } : null);
  const change = () => ({ kind: 'source', name, values });
  let planned = '';
  $effect(() => {
    if (step !== 3 || !k || bad) return;
    const sig = JSON.stringify(change());
    if (sig === planned) return;
    planned = sig; plan = null; refusals = []; busy = true;
    api.blockPlan(change()).then((r) => { plan = r; refusals = (r.refusals ?? []).map((x) => ({ code: x.code, path: x.path, message: x.message })); }, (e) => (refusals = [refusalOf(e)])).finally(() => (busy = false));
  });
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    // a data source is the platform team's: who signs in off it sends the connection to them as a draft they review
    // (kit/propose.ts), read once the sign-in says who they are
    try { const p = plan, r = await publishSigned([p], async () => { const pr = proposalOf(PLATFORM, 'the data sources Pacto reads'); if (pr) { await propose([change()]); location.hash = wq(pathOf(), { step: 'done', ref: '', draft: '1' }); return null; } return send('blockPublish', { ...change(), intentDigest: p.intentDigest! }); }); if (!r) return; forget(); location.hash = wq(pathOf(), { step: 'done', ref: r.ref, draft: r.draft ? '1' : '' }); } catch (e) { refusals = [refusalOf(e)]; } finally { busy = false; }
  }
</script>

{#snippet nav(lbl: string | null)}<div class="actions flow-nav"><a class="btn" href={step === 1 ? '#/sources' : wq(pathOf(), { step: step - 1 })}>Back</a>{#if lbl}<Act action="local" class="btn primary" data-next="1" href={wq(pathOf(), { step: step + 1 })} why={bad ? `Fix this before you continue: ${bad.msg}` : ''}>{lbl}</Act>{/if}<AgentPrompt {spec} /></div>{/snippet}

<Crumb parts={[['Data sources', '#/sources'], [p.get('edit') ? `Edit ${name}` : 'Connect a data source']]} /><PageHeader title={p.get('edit') && k ? `Edit ${name}` : `Connect ${k ? k.t : 'a data source'}`} focusable {code} purpose="Pacto reads it, never writes to it; the connection is a signed declaration." />
<ol class="pipe" aria-label="Steps">{#each STEPS as l, i (l)}<li class={i + 1 < step ? 'done' : i + 1 === step ? 'cur' : ''}>{#if i + 1 > step && (!k || bad)}<span aria-disabled="true" title={!k ? 'Pick a kind first' : `Fix this before you continue: ${bad?.msg}`}><span class="pn">{i + 1}</span>{l}</span>{:else}<a href={wq(pathOf(), { step: i + 1 })} aria-current={i + 1 === step ? 'step' : undefined}><span class="pn">{i + 1 < step ? '✓' : i + 1}</span>{l}</a>{/if}</li>{/each}</ol>
{#if done && k}
  <section class="peak"><h2><span class="g g-ok" aria-hidden="true">✓</span> {p.get('draft') ? `${k.t} waits for a person to accept it` : `${k.t} is connected`}</h2><p>{#if p.get('draft')}{draftSaid(p.get('ref') || 'the source block')} <a href={DRAFT_HREF}>Open the Audit log</a>{:else}Published as <span class="mono aud-dig">{p.get('ref') || 'a signed source block'}</span>. Pacto reads it on its next snapshot.{/if}</p><div class="actions"><a class="btn primary" href="#/sources">Back to Data sources</a></div></section>
{:else if step === 1 || !k}
  <section class="sec">{#if found.length}<h2 class="h4">Found around the installation</h2><div class="cards">{#each found as f (f.id + f.where)}<a class="dcard pick" href="#/sources/connect?kind={f.id}&step=2"><h3>{f.t}</h3><p class="more">found {f.where ? `in cluster ${f.where}` : 'around the installation'}</p></a>{/each}</div>{/if}<h2 class="h4">Every kind</h2><div class="cards">{#each KINDS as x (x.id)}<a class="dcard pick" href="#/sources/connect?kind={x.id}&step=2"><h3>{x.t}</h3><p class="more">{x.g}</p></a>{/each}</div></section>{@render nav(null)}
{:else if step === 2 && doc}
  <p class="more schema-src"><Term k="schema" /> from the {doc.type} source block schema · read from Pacto{frame.version ? ` ${frame.version}` : ''} · <a href="https://pacto.run/latest/building-blocks/#data-sources-are-source-blocks" target="_blank" rel="noopener">Reference</a></p>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="form scr" use:form={v ?? OK} onchange={(e) => setF(e.target)} oninput={(e) => { const el = e.target as HTMLInputElement; if (el?.dataset?.f) live = { ...live, [el.dataset.f]: el.value }; }} onkeydown={key}>
    {#if doc.ep}<label class="fld"><span>{doc.ep === 'account' ? 'Cloud account' : doc.ep === 'ref' ? 'Registry' : 'Endpoint'} <b class="req" aria-hidden="true">*</b></span><input data-f="ep" value={ep} placeholder={doc.ep === 'ref' ? 'ghcr.io/<org>' : doc.ep === 'account' ? 'aws:<account>' : 'https://…'} spellcheck="false" autocomplete="off" aria-describedby="src-ep-e" aria-invalid={epBad ? 'true' : undefined}><small data-src-allowed>Where Pacto reads it from.{#if doc.ep !== 'account'} Pacto connects only to hosts on this installation's allowed hosts list: <a href="#/settings?q=allowed%20hosts">see the list in Settings</a>.{/if}</small><p class="ferr" id="src-ep-e" hidden={!epBad} data-code={epBad ? codeOf('ep') : undefined}>{#if epBad}{v?.of('ep')}{/if}</p></label>{/if}
    {#if doc.scope === 'ns'}<fieldset class="fld src-scope"><legend>Scope it applies <b class="req" aria-hidden="true">*</b></legend><label class="fld"><span>Member cluster</span><select data-f="scl">{#each members as c (c)}<option value={c} selected={c === scl}>{c}{c === hubName ? ' (control plane)' : ''}</option>{/each}</select></label><label class="fld"><span>Namespace</span><select data-f="sns">{#each nss as n (n)}<option value={n} selected={n === sns}>{n === '*' ? 'every namespace (*)' : n}</option>{/each}</select></label><small>one applier per cluster and namespace</small></fieldset>
    {:else if doc.scope}<label class="fld"><span>Member cluster <b class="req" aria-hidden="true">*</b></span><select data-f="scl">{#each members as c (c)}<option value={c} selected={c === scl}>{c}{c === hubName ? ' (control plane)' : ''}</option>{/each}</select><small>joined members only{doc.scope === 'member' ? '; Pacto reads workloads, mesh edges and egress there' : ''}. Not listed? <a href="#/sources/add-cluster">Add a cluster</a></small></label>{/if}
    <!-- R4-25: a field says what it is in words, never the raw values key it sets -->
    {#each doc.f as [f, l, ph, , opts, opt] (f)}<label class="fld"><span>{l}{#if !opt} <b class="req" aria-hidden="true">*</b>{/if}</span>{#if opts}<select data-f={f}>{#each opts as o (o)}<option value={o} selected={(p.get(f) || '') === o}>{o}</option>{/each}</select>{:else}<input data-f={f} value={p.get(f) ?? ''} placeholder={ph} spellcheck="false" autocomplete="off">{/if}</label>{/each}
    {#if doc.token === true}<label class="fld"><span>Read as</span><select data-f="auth"><option value="" selected={p.get('auth') !== 'static'}>its own identity (federated, no key)</option><option value="static" selected={p.get('auth') === 'static'}>a read-only token from a Secret reference</option></select></label>{/if}
    {#if doc.token === 'required' || (doc.token && p.get('auth') === 'static')}<label class="fld"><span>Secret reference <b class="req" aria-hidden="true">*</b></span><input data-f="secret" value={p.get('secret') ?? ''} placeholder="secret-name/key" spellcheck="false" autocomplete="off" aria-invalid={v?.of('secret') && (p.get('secret') ?? '').trim() ? 'true' : undefined}><small>Pacto reads the Secret in the cluster; the token never passes through Pacto's UI or an agent</small></label>{/if}
  </div>
  <Cli s="pacto block plan source/{name} --values-json '{JSON.stringify(values)}'" mcp="pacto_block_plan" /><SrcSetup kind={k?.id ?? ''} {ep} point="pacto block plan source/{name} --values-json '{JSON.stringify(values)}'" />{@render nav('Review and publish')}
{:else if k}
  <section class="card"><h2 class="h4">What changes</h2><ul class="rows"><li><span class="t1">Pacto starts reading {k.g}</span></li><li><span class="t1">Answers get more complete; no service changes state until Pacto reads it</span></li><li><span class="t1">Read only: Pacto never writes to {k.t}</span></li></ul></section>
  <section class="card" data-src-chosen><h2 class="h4">What you chose</h2><ul class="rows">{#each Object.entries(values) as [f, x] (f)}<li><span class="t1">{f}</span><span class="r mono">{typeof x === 'string' ? x : JSON.stringify(x)}</span></li>{/each}</ul><p><a href={wq(pathOf(), { step: 2 })}>Change the choices</a></p></section>
  <section class="card" aria-busy={busy && !plan}><h2 class="h4">Publish the connection</h2>
    {#if bad}<Refusal r={{ code: bad.code, message: bad.msg }} /><p><a href={wq(pathOf(), { step: 2 })}>Back to the choices</a></p>
    {:else if busy && !plan}<p class="more" role="status">Pacto is checking the connection…</p>
    {:else if refusals.length}{#each refusals as r, i (i)}<Refusal {r} />{/each}<p><a href={wq(pathOf(), { step: 2 })}>Back to the choices</a></p>
    {:else if plan}<p>Pacto checked it: the document, the allowed hosts{doc?.scope === 'ns' ? ' and the other appliers' : ''}. Publishing signs the source declaration as you and addresses it by its <Term k="digest" text="digest" />. No Git commit.</p>{#if personLine(plan)}<p class="more">{personLine(plan)}</p>{/if}<div class="actions"><a class="btn primary" data-srcpub="1" href={wq(pathOf(), { step: 'done' })} aria-disabled={busy ? 'true' : undefined} onclick={(e) => { e.preventDefault(); if (!busy) publish(); }}>Publish</a></div>{/if}
  </section>{@render nav(null)}
{/if}
