<script lang="ts">
  import { DOOR_TITLE } from '../../kit/doors.ts';
  import { readPending, pendingNames } from '../../data/builder/drafts.ts';
  import { possessive } from '../../kit/words.ts';
  import { docsAt } from '../../kit/docs.ts';
  import { joinedClusterNames } from '../../data/sources.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import { PLATFORM, actor } from '../../../lib/session.svelte.ts';
  import Refusal from '../../kit/Refusal.svelte';
  import Act from '../../kit/Act.svelte';
  import { writeDoor } from '../../kit/acting.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  // viewConnect(): one Connect pattern, What → Choices → Review and publish. The kinds and their states are
  // the snapshot's (srcModel), what Pacto found are the detected providers no connected source reads yet. Each kind fills
  // its source block's closed fields (SRC_DOC); Review and publish is the one ChangeFlow (R5-04, RC50): it plans the block
  // (POST /api/block/plan, kind source), which checks the document, the allowed hosts and applier overlaps, and Publish
  // writes the plan you reviewed by its intent digest after a fresh sign-in. The result's address carries the reference,
  // so a reload lands on it.
  import { untrack } from 'svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { withQ, pathOf } from '../../kit/kit.ts';
  import { hrefFor } from '../../router.ts';
  import { srcModel, srcFound, SRC_DOC, sourceDoc, sourceName, connectCode, sourceQueryOf, srcLabel, srcField, connectHeld } from './ops.ts';
  import { claimsOf, unplacedSaid } from '../../data/flows/connect.ts';
  import { listBlocks, planChange, readAllowedHosts, draftHref, type readSources } from '../../data/flows/reads.ts';
  import { ApiError } from '../../data/shell/session.ts';
  import { HOST_KEYS, SHELL_KEYS } from '../../data/urlParams.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import type { Route } from '../../router.ts';
  import SrcSetup from './SrcSetup.svelte';
  import { validation, form, isPending } from '../../kit/validation.ts';
  import { FieldCheck, CHECKING } from '../../kit/fieldCheck.svelte.ts';
  import { draftSaid, DRAFT_HREF, SOURCE_MCP } from '../../kit/vocab.ts';
  import { andList } from '../../kit/kit.ts';

  let { src, route }: { src: Awaited<ReturnType<typeof readSources>>; route: Route } = $props();
  // q: the address with what is being typed laid over it, so every check (the endpoint's shape and host, the required
  // fields) reads each key as it is typed, not on blur (round 3 W04); a field still writes the address on change
  let live = $state<Record<string, string>>({});
  // R5-12 (RC05): every link the form draws (Continue, the step pills, Back) carries the live input, so the step it opens
  // reads what was typed, never the address as it was before the typing (an enabled Continue that lost the endpoint).
  // Each is marked data-keeps-input: stepping back or on loses nothing, so the unsaved-input guard never asks (kit/keep.ts)
  const wq = $derived.by(() => { void route; const l = { ...live }; return (b: string, o: Record<string, string | number>) => withQ(b, { ...l, ...o }); });
  let liveAt = '';
  $effect.pre(() => { const h = route.query.toString(); if (h !== liveAt) { liveAt = h; live = {}; } });
  const p = $derived.by(() => { const q = new URLSearchParams(route.query); for (const [f, v] of Object.entries(live)) q.set(f, v); return q; });
  const STEPS = ['What', 'Choices', 'Review and publish'];
  const KINDS = $derived(srcModel(src).filter((k) => SRC_DOC[k.id]));
  const k = $derived(KINDS.find((x) => x.id === p.get('kind')));
  const doc = $derived(k ? SRC_DOC[k.id] : null);
  const done = $derived(p.get('step') === 'done' && !!k);
  // a step opens only once the steps before it pass (path coverage, root cause 2; the check runs from step 1, so a link that
  // carries its values, ?ep=, holds the Review pill there too): Review and publish with a choice that
  // does not pass stays on Choices, where the field says what to fix beside the disabled primary
  const asked = $derived(done ? 4 : !k ? 1 : Math.max(1, Math.min(3, +(p.get('step') || 1) || 1)));
  const ep = $derived(p.get('ep') ?? '');
  const CL = $derived(src.clusters);
  const hubName = $derived(CL?.hub.name || 'hub');
  // the hub and every approved member, from the one joined-clusters selector (data/sources.ts)
  const members = $derived([...new Set([...(CL ? [hubName] : []), ...(joinedClusterNames(CL) ?? [])])]);
  const nss = $derived(['*', ...new Set((src.providers.meta.sources ?? []).flatMap((s) => s.namespaces ?? []))]);
  // the names of the sources already connected, so a new connection is a new instance (sourceName)
  // R9-07 (RC05): the source blocks themselves, read once, for the names they hold and the cluster and namespace each
  // applier source claims (data/flows/connect.ts, the server's own overlap rule)
  let blocks = $state<{ name: string; values?: Record<string, unknown> | null }[]>([]);
  $effect(() => { void listBlocks({ kind: 'source' }).then((l) => (blocks = (l.blocks ?? []) as typeof blocks), () => {}); });
  const taken = $derived(p.get('edit') ? [] : blocks.map((b) => b.name));
  const claims = $derived(claimsOf(blocks));
  // R6-27 (RC37): every name a connected source holds, the source blocks and the sources the snapshot reads, so a new
  // connection is proposed under a free name and a typed name that is taken is flagged before Review
  // R8-16 (RC05): and every name Data sources lists (an applier the installation runs, argocd), from the one read (connectHeld)
  const H = $derived(connectHeld(src));
  // R14-08 (RC46): and every name a pending source draft holds (yours included), so the default never repeats a draft
  let drafted = $state<string[]>([]);
  $effect(() => { void readPending().then((l) => (drafted = pendingNames(l, 'source'))); });
  const held = $derived([...new Set([...taken, ...H.names, ...(p.get('edit') ? [] : drafted)])]);
  const name = $derived(k ? sourceName(k.id, p, members[0] || '', p.get('edit') ? [] : held) : '');
  // R9-07, R15-forms: the scope is what the person picked, else the free scope the source plan answers (pkg/block
  // ScopesOf: asked with the clusters and namespaces the form offers, from the instances it judges ApplierOverlap
  // against), else the first member and every namespace. Which scope another applier holds and which source holds it are
  // that answer too: the form marks and links them, and judges none itself
  const self = $derived(p.get('edit') ? name : '');
  let scopes = $state<{ held: { cluster: string; namespace: string; by: string; type: string }[]; free?: { cluster: string; namespace: string } } | null>(null);
  const scl = $derived(p.get('scl') || scopes?.free?.cluster || members[0] || '');
  // R16-08 (RC05): the namespace offered for the cluster shown is the free one the overlap rule answers there (ScopesOf
  // tries the shown cluster first), never every namespace (*) picked unchecked when a cluster was chosen
  const sns = $derived(p.get('sns') || (scopes?.free && scopes.free.cluster === scl ? scopes.free.namespace : '*'));
  // the namespaces of the shown cluster another applier holds, and the source holding the scope shown
  const nsTaken = $derived((scopes?.held ?? []).filter((x) => x.cluster === scl).map((x) => x.namespace));
  const holder = $derived((scopes?.held ?? []).find((x) => x.cluster === scl && x.namespace === sns));
  const holderHref = (x: { by: string; type: string }) => hrefFor('/build/path/sources/connect', { kind: Object.keys(SRC_DOC).find((id) => SRC_DOC[id].type === x.type) ?? '', step: 2, name: x.by, edit: 1 });
  // round 9 decision: an applier whose cluster Pacto cannot read is not counted as overlapping, and the form says so
  const unplaced = $derived(unplacedSaid(claims, H.appliers, self));
  // R7-30 (RC05): the allowed hosts, said beside the field before anything is typed
  // undefined while it reads (the line names no list yet), null once Pacto could not read it (the link to Settings)
  let allowed = $state<string[] | null>();
  $effect(() => { void readAllowedHosts().then((h) => (allowed = h)); });
  // R15-forms (RC05): the one field validator is the source check itself (POST /api/block/plan, kind source: the name, a
  // new connection's name that another holds, every field of the type's schema named by its label, the allowed hosts and
  // the applier overlaps), run as the person types (kit/fieldCheck.svelte.ts); each refusal shows at the field its path
  // names (srcField). The plan also gives the document's intent digest, which the Code view names.
  let choiceDigest = $state('');
  const fc = new FieldCheck(() => { if (asked > 3 || !k || !doc) return null; const c = { ...change(), ...(doc.scope === 'ns' ? { scopes: { clusters: members, namespaces: nss } } : {}) }; const read = (r: { intentDigest?: string; scopes?: { held?: { cluster: string; namespace: string; by: string; type: string }[] | null; free?: { cluster: string; namespace: string } } }) => { choiceDigest = r.intentDigest ?? ''; scopes = r.scopes ? { held: r.scopes.held ?? [], free: r.scopes.free } : null; };
    // R16-08 (RC05): a plan refused for the scope shown still answers the free scope, so the form moves to it
    return () => planChange(c).then((r) => { read(r); return r.refusals ?? []; }, (e) => { if (e instanceof ApiError && e.blockPlan) read(e.blockPlan as never); throw e; }); }, (path) => (doc ? srcField(doc, path) : ''));
  const OK = validation([]);
  const v = $derived(k ? fc.result : null);
  // the first refusal, with its code: a refusal Review stands on, and the step pills' reason
  const first = $derived((fc.refusals ?? [])[0]);
  const bad = $derived(v && !v.ok ? { code: first?.code ?? '', msg: v.why, field: v.reasons[0].field } : null);
  const codeOf = (f: string) => fc.at(f)[0]?.code;
  let left = $state<Record<string, boolean>>({});
  // R17-07 (RC05): before the person typed in or left the field, an empty required field is the next step to take, never
  // an error: "Fill in the endpoint to continue"; what the check refuses about a value they gave reads as the fix
  const labelOf = (f: string) => { if (!doc) return f; const l = f === 'ep' ? srcLabel(doc.type, doc.ep === 'account' ? 'account' : doc.ep ?? '') : f === 'name' ? 'Name' : srcLabel(doc.type, doc.f.find(([x]) => x === f)?.[2] ?? f); return /^[A-Z][a-z]/.test(l) ? l[0].toLowerCase() + l.slice(1) : l; };
  // empty combo (R17-07): when the server's free-scope answer (ScopesOf) names no free cluster and namespace, the scope the
  // form shows is no default the person chose wrong: it says what to do (edit the holder, or connect on another cluster)
  // as the next step, never as an error, until they change the scope
  const noFree = $derived(!!scopes && !scopes.free);
  const fullScope = $derived(!!bad && bad.field === 'scl' && noFree && !left.scl && !left.sns);
  const stop = $derived(!bad ? '' : bad.msg === CHECKING ? CHECKING : fullScope ? `Every namespace Pacto reads on ${scl} has an applier already: pick another cluster, or edit ${holder?.by ?? 'the one that holds it'} to share it.` : isPending(bad) && !left[bad.field] ? `Fill in the ${labelOf(bad.field)} to continue.` : `Fix this before you continue: ${bad.msg}`);
  // checking: the source check has not answered yet. A re-check keeps its last answer drawn (R17-11, RC106): the Review
  // drawer and its sign-in stay open while it runs, and a refusal it lands moves the step back as it did
  const checking = $derived(!fc.answered);
  const step = $derived(asked === 3 && bad && !checking ? 2 : asked);
  const found = $derived(srcFound(src));
  // the endpoint's own error shows once something is typed there; an empty endpoint (a cloud prefix alone too) is told
  // by the step's Fix this line
  // a field's refusal as the field shows it: a wrong value as it is typed, a missing one once the person left the field
  const atField = (f: string) => (left[f] || !isPending(fc.at(f)[0] ?? {}) ? fc.of(f) : '');
  // the document carries the scope the form shows (the free default included), so the command, the code and the review
  // name what is on screen
  const values = $derived.by(() => { if (!k) return {}; const q = new URLSearchParams(p); if (!q.get('scl') && scl) q.set('scl', scl); if (doc?.scope === 'ns' && !q.get('sns')) q.set('sns', sns); return sourceDoc(k.id, q, members[0] || ''); });
  // Edit opens the source block as published: an endpoint or Secret the address does not carry is read from the newest
  // version of the block it names, so Review and publish replans the same document (#600 M15l)
  let filled = '';
  $effect(() => {
    if (!p.get('edit') || !k || !doc || step !== 2 || filled === k.id + '/' + name) return;
    const want = name, kind = k.id; filled = kind + '/' + want;
    void listBlocks({ kind: 'source', q: want }).then((l) => {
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
  // R9-07: a value the page sets for the person (the provider tab's account prefix) is kept like a typed one
  const setLive = (f: string, v: string) => { live = { ...live, [f]: v }; history.replaceState(history.state, '', withQ(pathOf(), { ...Object.fromEntries(new URLSearchParams(route.query)), ...live, page: '' })); };
  const onProv = (pv: string) => { if (doc?.ep !== 'account' || pv === 'generic') return; const i = ep.indexOf(':'); setLive('ep', `${pv}:${i < 0 ? ep : ep.slice(i + 1)}`); };
  const key = (e: KeyboardEvent) => { if (e.key === 'Enter') { e.preventDefault(); setF(e.target); } };
  $effect(() => { void step; requestAnimationFrame(() => document.querySelector<HTMLElement>('#app h1')?.focus({ preventScroll: true })); });

  // Review and publish: the one ChangeFlow over the source block. A data source is the platform team's: who signs in off it
  // sends the connection to them as a draft they review (kit/propose.ts), read once the sign-in says who they are
  const change = () => ({ kind: 'source', name, values, ...(p.get('edit') ? {} : { action: 'create' as const }) });
  const flow = createBlockFlow(() => [change()], { propose: () => (actor().name ? proposalOf(PLATFORM, 'the data sources Pacto reads')?.team ?? '' : '') });
  const plan = $derived(flow.plan);
  const code = $derived(k && step < 4 ? { ...connectCode(k.id, name, values), digest: (step === 3 ? plan?.intentDigest : choiceDigest) || undefined } : null);
  let planned = '';
  $effect(() => {
    if (step !== 3 || !k || bad) { if (planned) { planned = ''; flow.reset(); } return; }
    // never replan while a publish is on its way: its read-back makes the name held, and a replan would swap the plan the
    // done address names for the next free name's
    if (flow.published.length || flow.busy) return;
    const sig = JSON.stringify(change());
    if (sig === planned) return;
    planned = sig; void flow.preview();
  });
  // the result's reference rides in the address (replaced, no navigation), so a reload lands on the done page it names
  // R6-12 (RC50): the one Result, the same in the session and after a reload: once the write reads back the page moves to
  // the done step its address names (object, revision, scope and who it waits on), so nothing differs on a reload. The
  // name rides too, the one the plan published: once the write reads back the source is one of the held names, so a name
  // derived again is the next free one (argocd-2), never the one published.
  // R12-08 (RC88): the move is one-shot, made where the publish answers (land, below), never from an effect: an effect that
  // read the publish's outcome and moved the route re-ran on what it changed into effect_update_depth_exceeded. The write
  // path already emptied the cache, so nothing here forgets it again. The done address carries only what the done step
  // reads (kind, name, revision, who it waits on and the scope), so it shows no "setting this page does not use" notice.
  const doneHref = (r: { ref: string; draft?: boolean }) => {
    const cur = new URLSearchParams(location.hash.split('?')[1] ?? ''), n = new URLSearchParams();
    for (const [key, val] of cur) if (HOST_KEYS.includes(key) || SHELL_KEYS.includes(key)) n.set(key, val);
    const set = { kind: k?.id ?? '', step: 'done', name: flow.plans[0]?.c.name ?? name, ref: r.ref, draft: r.draft ? '1' : '', to: flow.proposed || '', scl, sns: doc?.scope === 'ns' ? sns : '' };
    for (const [key, val] of Object.entries(set)) if (val) n.set(key, val);
    return `#${pathOf()}?${n}`;
  };
  const publish0 = flow.publish;
  flow.publish = async (signedIn?: boolean) => {
    const ok = await publish0(signedIn);
    const r = flow.published[0];
    if (ok && r && !flow.refused && !flow.unconfirmed.length) location.replace(doneHref(r));
    return ok;
  };
  // R6-12 (RC64): one connection is one change: the review's one sentence holds every value the form collected, in words
  const said = $derived(k && doc ? chosenWords(doc, values) : '');
  const sentences = $derived(k ? [{ text: `Connect ${k.t} as source ${name}${said ? `, ${said}` : ''}` }] : []);
  // scope: where it reads, the Result's and the review's one line
  const scopeOf = (d: Record<string, unknown>) => [d.member || d.cluster ? `cluster ${d.member || d.cluster}` : '', d.namespace ? (d.namespace === '*' ? 'every namespace' : `namespace ${d.namespace}`) : ''].filter(Boolean).join(', ');
  function chosenWords(d: NonNullable<typeof doc>, x: Record<string, unknown>): string {
    const ep = d.ep === 'account' ? (x.provider ? `${x.provider} account ${x.account ?? ''}`.trim() : '') : d.ep ? String(x[d.ep] ?? '') : '';
    const fields = d.f.map(([, , key]) => (x[key] == null ? '' : `${srcLabel(d.type, key).toLowerCase()} ${Array.isArray(x[key]) ? (x[key] as string[]).join(', ') : String(x[key])}`)).filter(Boolean);
    const tok = x.token ? 'with a read-only token from a Secret reference' : '';
    return andList([ep ? `reading ${ep}` : '', scopeOf(x) ? `on ${scopeOf(x)}` : '', ...fields, tok].filter(Boolean));
  }
</script>

{#snippet nav(lbl: string | null)}<div class="actions flow-nav"><a class="btn" href={step === 1 ? '#/build/path/sources' : wq(pathOf(), { step: step - 1 })} data-keeps-input={step === 1 ? undefined : ''}>Back</a>{#if lbl}<Act action={writeDoor({ owner: PLATFORM, verb: 'publish', what: `source ${name}` })} class="btn primary" data-next="1" data-keeps-input href={wq(pathOf(), { step: step + 1 })} why={stop}>{lbl}</Act>{/if}<AgentPrompt {spec} /></div>{/snippet}

<Crumb parts={[[DOOR_TITLE.platform, '#/build/path'], ['Data sources', '#/build/path/sources'], [p.get('edit') ? `Edit ${name}` : 'Connect a data source']]} /><PageHeader title={p.get('edit') && k ? `Edit ${name}` : `Connect ${k ? k.t : 'a data source'}`} focusable {code} purpose="A system Pacto reads, never writes, to see what runs and who owns it." />
<!-- a step's number is the list's own (a CSS counter), never a figure drawn in the text -->
<ol class="pipe" aria-label="Steps">{#each STEPS as l, i (l)}<li class={i + 1 < step ? 'done' : i + 1 === step ? 'cur' : ''}>{#if i + 1 > step && (!k || (bad && i + 1 > 2))}<span aria-disabled="true" title={!k ? 'Pick a kind first' : stop}><span class="pn" aria-hidden="true"></span>{l}</span>{:else}<a href={wq(pathOf(), { step: i + 1 })} data-keeps-input aria-current={i + 1 === step ? 'step' : undefined}><span class="pn" aria-hidden="true">{i + 1 < step ? '✓' : ''}</span>{l}</a>{/if}</li>{/each}</ol>
{#if done && k}
  {@const to = p.get('to')}{@const ref = p.get('ref') || ''}{@const at = scopeOf(values)}
  <section class="peak" role="status" data-cf-result={to ? 'Proposed' : p.get('draft') ? 'Needs a second signature' : 'Published'}><h2><span class="g g-ok" aria-hidden="true">✓</span> {to ? `Source ${name} waits in team ${possessive(to)} Review` : p.get('draft') ? `Source ${name} waits for a person to accept it` : `Source ${name} is connected`}</h2>
    <p>{to ? `Sent to team ${to} for review: they publish it, and Pacto reads ${k.t} from then on.` : p.get('draft') ? draftSaid(ref || `source ${name}`) : `Pacto reads ${k.t} on its next snapshot.`}{at ? ` It reads ${at}.` : ''}</p>{#if ref}<p class="more">Revision <span class="mono aud-dig">{ref.replace(/@sha256:.*$/, '')}</span></p>{/if}
    <div class="actions"><a class="btn primary" href={to || p.get('draft') ? draftHref({ kind: 'source', name }) : '#/build/path/sources'} data-cf-see-draft={to || p.get('draft') ? name : undefined}>{to || p.get('draft') ? 'See the draft in Data sources' : 'Back to Data sources'}</a><a class="btn" href={withQ(DRAFT_HREF, { q: ref.match(/sha256:[0-9a-f]+/)?.[0] || name })} data-cf-audit="1">See in Audit log</a></div></section>
{:else if step === 1 || !k}
  <section class="sec"><p class="more">Argo CD, a registry or a cloud account, for example. Connecting one publishes a signed declaration your team can review.</p>{#if found.length}<h2 class="h4">Found around the installation</h2><ul class="cards">{#each found as f (f.id + f.where)}<li><a class="dcard pick" href="#/build/path/sources/connect?kind={f.id}&step=2"><h3>{f.t}</h3><p class="more">found {f.where ? `in cluster ${f.where}` : 'around the installation'}</p></a></li>{/each}</ul>{/if}<h2 class="h4">Every kind</h2><ul class="cards">{#each KINDS as x (x.id)}<li><a class="dcard pick" href="#/build/path/sources/connect?kind={x.id}&step=2"><h3>{x.t}</h3><p class="more">{x.g}</p></a></li>{/each}</ul></section>{@render nav(null)}
{:else if step === 2 && doc}
  <p class="more schema-src"><Term k="schema" /> from the {doc.type} source block schema · read from Pacto{frame.version ? ` ${frame.version}` : ''} · <a href={docsAt('contract-reference/index.md', 'data-sources-are-source-blocks')} target="_blank" rel="noopener">Reference</a></p>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="form scr" use:form={v ?? OK} onchange={(e) => setF(e.target)} oninput={(e) => { const el = e.target as HTMLInputElement; if (el?.dataset?.f) live = { ...live, [el.dataset.f]: el.value }; }} onkeydown={key} onfocusout={(e) => { const f = (e.target as HTMLElement)?.dataset?.f; if (f && !left[f]) left = { ...left, [f]: true }; }}>
    <!-- R6-27 (RC37): the connection is named here, proposed free of every name a connected source holds -->
    <label class="fld"><span>Name <b class="req" aria-hidden="true">*</b></span><input data-f="name" data-field="name" value={name} readonly={!!p.get('edit')} spellcheck="false" autocomplete="off" aria-describedby="src-name-e"><small>How Data sources and the Audit log name this connection.</small><p class="ferr" id="src-name-e" hidden={!v?.of('name')} data-code={codeOf('name')}>{v?.of('name')}</p></label>
    {#if doc.ep}<label class="fld"><span>{srcLabel(doc.type, doc.ep === 'account' ? 'account' : doc.ep)} <b class="req" aria-hidden="true">*</b></span><input data-f="ep" value={ep} placeholder={doc.ep === 'ref' ? 'ghcr.io/<org>' : doc.ep === 'account' ? 'aws:<account>' : 'https://…'} spellcheck="false" autocomplete="off" aria-describedby="src-ep-e" aria-invalid={v?.invalid('ep', !!atField('ep'))}><small data-src-allowed>Where Pacto reads it from.{#if doc.ep !== 'account'}{' '}Pacto connects only to hosts on this installation's allowed hosts list{#if allowed?.length}: <span class="mono" data-src-hosts>{allowed.join(', ')}</span>{:else if allowed}, which is empty: a person on team platform adds a host in <a href="#/settings?q=allowed%20hosts">Settings</a>{:else if allowed === null}: <a href="#/settings?q=allowed%20hosts">see the list in Settings</a>{/if}.{/if}</small><p class="ferr" id="src-ep-e" hidden={!atField('ep')} data-code={atField('ep') ? codeOf('ep') : undefined}>{atField('ep')}</p></label>{/if}
    {#if doc.scope === 'ns'}<fieldset class="fld src-scope"><legend>Scope it applies <b class="req" aria-hidden="true">*</b></legend><label class="fld"><span>Member cluster</span><select data-f="scl" data-field="scl">{#each members as c (c)}<option value={c} selected={c === scl}>{c}{c === hubName ? ' (control plane)' : ''}</option>{/each}</select></label><label class="fld"><span>Namespace</span><select data-f="sns" data-field="sns">{#each nss as n (n)}<option value={n} selected={n === sns} data-taken={nsTaken.includes(n) ? '1' : undefined}>{n === '*' ? 'every namespace (*)' : n}{nsTaken.includes(n) ? ' (taken)' : ''}</option>{/each}</select></label><small>one applier per cluster and namespace</small>{#if unplaced}<small class="src-unplaced" data-src-unplaced>{unplaced}</small>{/if}<p class="ferr" id="src-scl-e" hidden={!v?.of('scl') || fullScope} data-code={codeOf('scl')}>{v?.of('scl')}</p>{#if fullScope}<p class="more" data-src-full>{stop}</p>{/if}{#if holder && v?.of('scl')}<p class="more"><a href={holderHref(holder)} data-src-edit-over={holder.by}>Edit {holder.by}</a></p>{/if}</fieldset>
    {:else if doc.scope}<label class="fld"><span>Member cluster <b class="req" aria-hidden="true">*</b></span><select data-f="scl" data-field="scl">{#each members as c (c)}<option value={c} selected={c === scl}>{c}{c === hubName ? ' (control plane)' : ''}</option>{/each}</select><small>joined members only{doc.scope === 'member' ? '; Pacto reads workloads, mesh edges and egress there' : ''}. Not listed? <a href="#/build/path/clusters/add">Add a cluster</a></small><p class="ferr" hidden={!v?.of('scl')} data-code={codeOf('scl')}>{v?.of('scl')}</p></label>{/if}
    <!-- R4-25: a field says what it is in words, never the raw values key it sets -->
    {#each doc.f as [f, ph, key, opts, opt] (f)}<label class="fld"><span>{srcLabel(doc.type, key)}{#if !opt}{' '}<b class="req" aria-hidden="true">*</b>{/if}</span>{#if opts}<select data-f={f} data-field={f}>{#each opts as o (o)}<option value={o} selected={(p.get(f) || '') === o}>{o}</option>{/each}</select>{:else}<input data-f={f} data-field={f} value={p.get(f) ?? ''} placeholder={ph} spellcheck="false" autocomplete="off">{/if}<p class="ferr" hidden={!atField(f)} data-code={atField(f) ? codeOf(f) : undefined}>{atField(f)}</p></label>{/each}
    {#if doc.token === true}<label class="fld"><span>Read as</span><select data-f="auth" data-field="auth"><option value="" selected={p.get('auth') !== 'static'}>its own identity (federated, no key)</option><option value="static" selected={p.get('auth') === 'static'}>a read-only token from a Secret reference</option></select></label>{/if}
    {#if doc.token === 'required' || (doc.token && p.get('auth') === 'static')}<label class="fld"><span>{srcLabel(doc.type, 'token')} <b class="req" aria-hidden="true">*</b></span><input data-f="secret" value={p.get('secret') ?? ''} placeholder="secret-name/key" spellcheck="false" autocomplete="off" aria-invalid={v?.invalid('secret', !!atField('secret'))}><small>Pacto reads the Secret in the cluster; the token never passes through Pacto's UI or an agent</small><p class="ferr" hidden={!atField('secret')} data-code={atField('secret') ? codeOf('secret') : undefined}>{atField('secret')}</p></label>{/if}
  </div>
  <p class="more" data-src-path>Review and publish below connects it.</p><details class="md" data-src-cli><summary>Or from a terminal</summary><Cli s="pacto block plan source/{name} --values-json '{JSON.stringify(values)}'" mcp="pacto_block_plan" /></details><SrcSetup kind={k?.id ?? ''} {ep} onpick={onProv} cluster={CL?.hub.name ?? ''} point="pacto block plan source/{name} --values-json '{JSON.stringify(values)}'" />{@render nav('Review and publish')}
{:else if k}
  {#if checking}<p class="more" role="status" data-src-checking>{CHECKING}</p>
  {:else if bad}<Refusal r={{ code: bad.code, message: bad.msg }} /><p><a href={wq(pathOf(), { step: 2 })} data-keeps-input>Back to the choices</a></p>
  {:else}<ChangeFlow {flow} kind="source" owner={PLATFORM} {name} home="#/build/path/sources" {sentences} steps={false} drawer what="source {name}" keep={wq(pathOf(), { step: 2 })} notes={[`Pacto starts reading ${k.g}. Read only: Pacto never writes to ${k.t}, and no service changes state until Pacto reads it.`, `Pacto checks ${andList(['the document', 'the allowed hosts', ...(doc?.scope === 'ns' ? ['the other appliers'] : [])])}. Publishing signs the source declaration and addresses it by its digest. No Git commit.`]} done={`${k.t} is connected: Pacto reads it on its next snapshot.`} after={{ text: 'Every connected source is listed in Data sources.', href: '#/build/path/sources', act: 'Back to Data sources' }}>{#snippet edit()}{/snippet}</ChangeFlow>{/if}
{/if}
