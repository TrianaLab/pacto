<script module lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import { edGraph, edDropGate, blockFor, mapRefusals, type EdDraft, type PlatformMap, gateUnknown } from '../../data/delivery.ts';
</script>

<script lang="ts">
  import { mapReading } from '../../kit/words.ts';
  import { atHomeOf } from '../../data/facts.registry.ts';
  // R12-29 (RC32): every environment fact here reads the page's one Showing state (the address's show=)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid, factMore } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Calm from '../../kit/Calm.svelte';
  import Empty from '../../kit/Empty.svelte';
  import { actor, PLATFORM } from '../../../lib/session.svelte.ts';
  import Refusal from '../../kit/Refusal.svelte';
  import Act from '../../kit/Act.svelte';
  import { writeDoor } from '../../data/flows/perm.ts';
  // One gate, and the gates on one step, seen and edited in one place (#600 M15i, M15l, M16 phase 9). A gate on Delivery's
  // map, on a ladder's step, on an environment and Build's diamond all open it. With a step (r, from) and no gate it is that
  // step: each ladder's platform checks with their effective value and Remove, the checks services added as read-only
  // links to their Stages, and + Add a gate, where a kind the step cannot take says why. With a gate on a step it is that
  // gate there; without a step it is the gate block itself, where it is used and its delete. Edit gate, Add a gate and
  // Set on the platform map edit the rule here (GateRule: an approval's approvers picked from the real teams and
  // prefilled from the published block), into the shared ladder draft the unsaved changes bar publishes.
  import Gico from './Gico.svelte';
  import { mFHref, PATH_HREF, type MapX } from './delivery.ts';
  import { stepGates, knownGates, gatesOfStep, gatesSaid, type StepGatesRead } from '../../data/delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { gateName, MAP_WORDS, advIds, isDrafted } from '../../kit/vocab.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { closeDialog, nav } from '../../ui.svelte.ts';
  import type { Gate, Rung, Ladder, MapLadder } from '../../data/api/delivery.ts';
  import { vulnWords, sevWords, scanAgeWords, ruleSaid } from '../../data/delivery.ts';
  import { mapPlan, mapCount } from '../../data/builder/mapReview.ts';
  import { readMap, edLoad, edSave, gateEdit, gateLift, slugName, type EditRule } from '../../data/delivery.ts';
  import { checkKinds, effectiveOf, approversOf, edCheck, NEW_RULE, type MapStepGate } from '../../data/delivery.ts';
  import { CHECKING, FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import type { Validation } from '../../kit/validation.ts';
  import { ladderChecks } from '../../data/verdict.ts';
  import { byGroup } from '../../data/delivery.ts';
  import GateRule from './GateRule.svelte';
  // ro: read-only (Delivery, a service or a Stage page): who owns the gate, what waits there now and Edit in Path to production
  type Props = { X: MapX; g?: Gate | null; r?: Rung | null; from?: string; lad?: string; place?: 'dialog' | 'card'; draft?: EdDraft | null; onedit?: (x: EdDraft) => void; ro?: boolean };
  let { X, g = null, r = null, from = '', lad = '', place = 'dialog', draft = null, onedit, ro = false }: Props = $props();
  // the sections sit one level under the title: h2 in a dialog, h3 in a card
  const subH = $derived(place === 'card' ? 'h4' : 'h3');
  const subH2 = $derived(place === 'card' ? 'h5' : 'h4');
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;

  // the whole published platform map (never the page's view of it, which a team filter narrows) and the shared draft
  let full = $state<PlatformMap>();
  $effect(() => { void readMap().then((m) => (full = m)); });
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (full && !draft && !own) own = edLoad(full); });
  const D = $derived(ro ? null : draft ?? own);
  const DG = $derived(full && D ? edGraph(full, D) : null);
  // R11-07 (RC46): the one planned change of the map (mapPlan), the figure the unsaved bar, its drawer and Send read
  const pending = $derived(full && D ? mapCount(mapPlan(full, D)).objects : 0);
  let said = $state('');
  // every edit goes into the draft as the person made it; the draft edits judge nothing (R15-forms, RC05)
  function edit(fn: (x: EdDraft) => void, done = '') {
    if (!D) return;
    const x = $state.snapshot(D) as EdDraft; fn(x);
    said = done; edSave(x); if (draft && onedit) onedit(x); else own = x;
  }

  // a gate picked on the step opens here; Back returns to the step
  let cur = $state<Gate | null>(null);
  const G = $derived(g ?? cur);
  // the ladders that take the step from → r (one when the host names it), drawn from the draft when Pacto read the map
  const L = $derived(DG?.ladders ?? X.ladders);
  const seg = $derived(`${from}>${r?.id ?? ''}`);
  const stepLads = $derived(r && from ? L.filter((l) => (!lad || l.id === lad) && l.path.some((x, i) => i && x === r.id && l.path[i - 1] === from)) : []);
  // R15-forms (RC05): the platform map plan's refusals of the draft on this step (a second gate of one kind there,
  // GateAlreadyOnStep at ladders.<ladder>.gates.<from>><to>), shown under that ladder's gates: the server's, never a copy
  const docSeg = $derived(`${slugName(nm(from))}>${slugName(r?.name ?? '')}`);
  // the plan's step gates (BlockPlan stepGates): where each gate kind on each step stands, published, added by this draft or
  // held by the reader's open ask; what Add a gate says of a kind already there (checkKinds)
  let planGates = $state<MapStepGate[] | null>(null);
  const fc = new FieldCheck(() => (full && D && r && from ? mapRefusals(full, D, (p) => (planGates = p.stepGates ?? [])) : null), (p) => stepLads.find((l) => p === `ladders.${slugName(l.name)}.gates.${docSeg}`)?.id ?? '');
  // (round 3, item 9) a ladder's gates on this step: the served ladder.checks (data/delivery.ts stepGates); a draft of the map
  // draws its own, which nobody has published yet
  const gatesOn = (l: Ladder | MapLadder): StepGatesRead => gatesAt(l, from, r?.id ?? '');
  // what one gate holds on this step, as the server counts it: the changes its step judgement fails or waits on (holds)
  // a count the server did not write is unknown, as is a gate Pacto cannot judge that holds none it can see (RC60)
  const heldOf = (x: Gate): string => (x.holds == null || (gateUnknown(x) && !x.holds) ? 'unknown' : String(x.holds));
  const ownerOf = (x: Gate) => (x.block ? `the gate block ${x.block} on the ${MAP_WORDS.doc}` : isDrafted(x.state) ? `the gate block ${blockFor(full ?? {}, x.type)}, in this draft` : x.stages ? `the ${plural(x.stages, 'Stage')} into ${r?.name ?? ''}` : `the Stages into ${r?.name ?? ''}`);
  // a gate the platform map sets (a gate block, or one this draft adds) is taken off here; one only a Stage sets is the Stage's
  const mapSet = (x: Gate) => !!x.block || isDrafted(x.state);
  let pick = $state<Record<string, string>>({});
  // one validation result for Add a gate (round 3 W04, RC05): a kind already on the step (or one it cannot take) keeps the
  // button off with that reason beside it, read every time the step changes, never a stale pick
  // (R15-fields) a step the plan refuses waits on that refusal first: fix the gates already there before adding another
  const addWhy = (key: string, kinds: { kind: string; label: string; why: string }[], lid = '') => { const k = kinds.find((x) => x.kind === pick[key]); return fc.of(lid) || (!k ? 'Pick a kind first.' : k.why ? `${k.label}: ${k.why}` : editing ? 'Finish or cancel the gate being edited first.' : ''); };

  const k = $derived(r ? X.rungs.indexOf(r) : -1);
  const waitHere = $derived(r ? X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)) : []);
  const here = $derived(r && G ? X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)) : []);
  // every step that names this gate, over every ladder
  // RC60/RC10 (lane factunion debt): a step's gates come from one reader, gatesAt: the draft's own (known by construction)
  // while a draft is open, else the served step's (stepGates, pkg/facts ladder.checks). A step whose gates are still read or
  // that Pacto cannot tell is never a step without this gate: Where it is used says so
  const gatesAt = (l: Ladder | MapLadder, a: string, b: string): StepGatesRead => gatesOfStep(l, a, b);
  const steps = $derived(G ? L.flatMap((l) => l.path.slice(1).map((b, i) => ({ l, a: l.path[i], b, gs: gatesAt(l, l.path[i], b) }))) : []);
  const uses = $derived(G ? steps.flatMap(({ l, a, b, gs }) => (gs.state === 'known' ? [gs] : []).flatMap((k) => k.gates.filter((y) => y.type === G.type).slice(0, 1)).map((x) => ({ key: `${l.id}:${a}>${b}`, lid: l.id, name: l.name, a, b, g: x }))) : []);
  const usesOpen = $derived(steps.some((s) => s.gs.state !== 'known'));
  // the vulnerability gate's threshold and scan age: the fields the server serves (RC10), the installation's when absent
  const into = $derived(r?.name ?? 'production');
  const vSpec = $derived(promptOf({ kind: 'gate', name: `vulnerabilities into ${into}`, goal: `Explain why each change waits at the vulnerability gate into ${into}`, payoff: 'owners know whether to upgrade, record a VEX statement or ask for an exception', ev: [G ? ruleSaid(G.rule) : '', ...here.map((t) => `${t.svc} ${t.ver}: waits at the gate`)], codes: ['VulnerabilityBlocksPromotion', 'VulnerabilityUnknown', 'ScanTooOld'], cmd: 'pacto delivery explain', mcp: 'pacto_delivery_explain, then pacto_fleet_affected', steps: ['Read each verdict with pacto_delivery_explain.', 'For a block, name the advisory and the fixed version with pacto_fleet_affected.', 'Report per change: upgrade, VEX statement or exception, and who decides.'] }));
  // Edit gate: every gate a block sets is edited here, its rule prefilled from the block's own values (an approval's
  // approvers from the block, else the teams its rule names), into the shared draft (#600 M16 phase 9)
  const ed = $derived(G && !ro ? gateEdit(G, G.block ? full?.bvals?.[G.block] : undefined) : null);
  // Set on the platform map (#600 M15p): a waves or error budget gate only the Stages set becomes a progressive gate block
  // on this step, for every Stage into it, through the same rule fields and the shared draft
  const lift = $derived(G && r && !ro ? gateLift(G, r.id) : null);
  // the rule being edited: an existing gate's (name set), a lift onto the step, or a new check on a ladder's step
  let editing = $state<{ name?: string; lid: string; seg: string; rule: EditRule } | null>(null);
  // an editor opened (again) takes the focus at its first field, so pressing Edit gate with its editor already open still
  // takes the person to it (path graph: the second press set the same editor and nothing moved)
  const openEd = (e: NonNullable<typeof editing>) => { editing = e; requestAnimationFrame(() => document.querySelector<HTMLElement>('[data-gr-ed] :is(input, select, textarea)')?.focus()); };
  const editGate = () => { if (!ed || !G) { said = 'This step holds no gate to edit any more: read the step again.'; return; } const rule = $state.snapshot(ed.rule) as EditRule; if (rule.t === 'approval' && !rule.who) rule.who = approversOf(G, G.block ? full?.bvals?.[G.block] : undefined).join(', '); openEd({ name: ed.name, lid: lad || stepLid(), seg: r ? `${from || stepFrom()}>${r.id}` : '', rule }); };
  const liftGate = () => { if (!lift || !r) { said = 'This step has no gate to lift any more: read the step again.'; return; } const lid = lad || stepLid(); openEd({ lid, seg: `${from || stepFrom(lid)}>${r.id}`, rule: $state.snapshot(lift.rule) as EditRule }); };
  const stepFrom = (lid = lad || stepLid()) => { const l = L.find((x) => x.id === lid); const i = l && r ? l.path.indexOf(r.id) : -1; return l && i > 0 ? l.path[i - 1] : ''; };
  // prevent, do not report: Add to draft waits on the rule's one validation result, the plan check of its gate block
  // (GateRule, R15-09): a refusal, a check still running or one that failed keeps it off with the reason beside it
  let ruleV = $state<Validation | undefined>(undefined);
  const lacks = $derived(editing ? (ruleV ? ruleV.why : CHECKING) : '');
  const save = () => { const e = editing; if (!e || !full) { said = e ? mapReading('Add to draft') : 'The gate editor is closed: open it again to add the gate.'; return; } edit((x) => edCheck(x, e.lid, e.seg, e.rule, e.name), `${gateName(e.rule.t)} is set in this draft.`); editing = null; };
  const stepLid = () => (r && G ? steps.find((s) => s.b === r.id && (!from || s.a === from) && s.gs.state === 'known' && s.gs.gates.some((y) => y.type === G.type))?.l.id ?? '' : '');
  // Remove: the gate leaves each step it is on (this step, or the one picked under Where it is used) in the draft
  const removeAt = (steps: { lid: string; a: string; b: string; g: Gate }[]) => { const t = G!.type; edit((x) => { for (const s of steps) edDropGate(x, s.lid, `${s.a}>${s.b}`, t, s.g.block); }, `${gateName(t)} is off ${steps.length === 1 ? 'that step' : 'those steps'} in this draft.`); };
  const onStep = $derived(G && r ? uses.filter((u) => u.b === r.id && (!from || u.a === from) && (!lad || u.lid === lad)) : []);
  const bn = $derived(G ? ed?.name ?? (G.block || slugName(G.type)) : '');
  // R9 (gb:check): only a gate a gate block sets can be deleted: the contract check and a gate each Stage sets offer no Delete,
  // so no Ask to delete is drawn for what nothing removes
  const del = $derived<DelItem | null>(G && !r && !ro && G.type !== 'check' && !!ed ? { key: 'gateblock:' + G.type, label: 'Delete gate', verb: 'Delete', kind: 'gate', name: bn, uses: uses.map((u) => `on the way into ${nm(u.b)} in ladder ${u.name}`), usesLabel: 'Where it is used', change: { kind: 'policy', name: bn, action: 'delete' } } : null);
  // a gate no block sets: who sets it, and the Stages to open to change it
  const stageOwned = $derived(!!G && !ed && G.type !== 'check');
  const low = (t: string) => gateName(t).replace(/^./, (c) => c.toLowerCase());
  const fixed = $derived(!G ? '' : G.type === 'check' ? 'Every promotion runs the contract check; no gate block sets it, so there is nothing to edit or remove.'
    : lift ? `Each Stage sets its own ${low(G.type)}. Set on the platform map puts a ${low('waves')} gate block with this rule on this step, for every Stage into ${r?.name ?? ''}, through your platform map draft; each Stage's own setting keeps applying beside it.`
    : G.type === 'vuln' ? "Each Stage turns on its own vulnerability check and may only tighten the installation's threshold and scan age: change those for every Stage in Settings."
    : stageOwned ? `Each Stage sets its own ${low(G.type)}: open a Stage to see it.` : '');
  // without a step: what it would hold now over every step it guards; unknown when one of its verdicts there is
  // the environments this gate guards the way into (its steps on every ladder): the scope of the served decisions it keeps
  // waiting now (pkg/facts gate.holdsNow), each decision once, never a sum of per-step counts drawn here
  // (the served steps, stepGates, whatever draft is open: what it holds now is the published map's)
  const served = $derived(G ? X.ladders.flatMap((l) => l.path.slice(1).map((b, i) => ({ b, gs: stepGates(l.name, l.path[i], b) }))) : []);
  const guardedUnknown = $derived(served.some((s) => s.gs.state !== 'known' && s.gs.state !== 'loading'));
  const guarded = $derived(G && served.every((s) => s.gs.state === 'known') ? [...new Set(served.filter((s) => s.gs.state === 'known' && s.gs.gates.some((y) => y.type === G.type)).map((s) => s.b))].sort().join(',') : '');
  const holdsNow = $derived(guarded ? fact('gate.holdsNow', { ...shownSc(), object: guarded }) : null);
  // the services a gate into r would hold: those with a Stage there (pkg/facts services.staged)
  const svcsHere = $derived(r ? fact('services.staged', { ...shownSc(), object: r.id }) : null);
  // the first three of them, named inline before "and N more": one page of three of the served rows, never a cut of the default page
  const first3 = $derived(r ? fact('services.staged', { ...shownSc(), object: r.id, offset: 0, rows: 3 }) : null);
  // null while the first rows are read or when Pacto cannot tell them: the sentence then says so, never names none
  const stages = $derived(first3?.state === 'known' ? first3.rows.map(rowText) : null);
  const per = $derived(from && r ? X.ladders.filter((l) => l.path.some((x, i) => i && l.path[i - 1] === from && x === r.id)) : []);
</script>

{#snippet head()}{#if G}<Gico k={G.type} /> {from && G.type !== 'readiness' ? gateName(G.type) : G.label === G.type ? gateName(G.type) : G.label} <span class="more">{r ? `${from ? `${nm(from)} → ` : 'into '}${r.name}` : `gate · ${gateName(G.type)}`}</span>{:else}Gates on the way into {r?.name ?? ''} <span class="more">from {nm(from)}</span>{/if}{/snippet}
{#snippet roLine()}A gate is what a change must pass on this step. {G && !G.block ? `Set by ${ownerOf(G)}` : 'Owned by team platform'}. Waiting here now: {waitHere.map((t) => `${t.svc} ${t.ver}`).join(', ') || 'nothing'}. <a href={PATH_HREF} data-gpath="1" onclick={() => closeDialog()}>Edit in Path to production</a>{/snippet}
{#snippet review()}<p class="more" role="status" data-map-pending={pending}>{said}{#if said && pending}{' '}The unsaved changes bar reviews and publishes it.{/if}</p>{/snippet}
{#snippet ruleEd(id: string)}{#if editing}{@const on = r ? `${nm(from)} → ${r.name}` : 'this step'}<div class="gr-ed" data-gr-ed={id}>
  <!-- a gate's form is titled with what it adds where, and says whom it would hold before it is added (U33, RC29) -->
  <h4 class="h4" data-gr-title>{editing.name ? `Change ${gateName(editing.rule.t)}` : `New gate: ${gateName(editing.rule.t)}`} <span class="more">on {on}</span></h4>
  <p class="more" data-gr-holds>{#if !svcsHere || svcsHere.state === 'loading'}…{:else if svcsHere.state !== 'known'}Pacto cannot tell which services have a Stage in {r?.name ?? 'this environment'}: unknown.{:else if svcsHere.total}{`It would hold every promotion into ${r?.name} of ${factSaid(svcsHere)}: ${stages ? stages.join(', ') : first3?.state === 'loading' ? '…' : 'which ones is unknown'}${svcsHere.more && stages ? ` and ${plural(factMore(svcsHere, stages.length), 'more service')}` : ''}.`}{:else}{`No service has a Stage in ${r?.name ?? 'this environment'} yet, so nothing waits at it until one does.`}{/if}</p>
  <GateRule bind:r={editing.rule} {id} name={editing.name ?? ''} bind:result={ruleV} /><div class="actions"><Act action={writeDoor({ owner: PLATFORM, verb: 'publish', what: 'the platform map' })} class="btn primary" data-gr-save={id} why={lacks} onclick={save}>Add to draft</Act><button type="button" class="btn" onclick={() => { editing = null; }}>Cancel</button></div></div>{/if}{/snippet}
{#if place === 'card'}<h3 class="h4 mt-ch lm-dh" id="mtc-h" tabindex="-1">{@render head()}</h3>{:else}<h2 tabindex="-1" class="lm-dh">{@render head()}</h2>{/if}
{#if !G && r}
  {#each stepLads as l (l.id)}{@const sg = gatesOn(l)}{#if sg.state !== 'known'}<svelte:element this={subH} class="h4">{l.name} <span class="more" data-gates-unread={l.id}>{sg.state === 'loading' ? 'Reading the gates of this step…' : 'Pacto cannot tell the gates of this step.'}</span></svelte:element>{:else}{@const gs = sg.gates}{@const key = `${l.id}|${seg}`}{@const sp = byGroup(gs)}{@const kinds = checkKinds(gs, planGates && planGates.filter((x) => x.ladder === slugName(l.name) && x.step === docSeg))}{@const cc = ladderChecks(l.name, from, r.id, sp.proposed.map((g) => g.label || g.type))}
    <svelte:element this={subH} class="h4">{l.name} <span class="more" data-checks={cc.text} title={cc.said}>{G ? '' : 'Owned by team platform.'}</span></svelte:element>
    <svelte:element this={subH2} class="h4 more">Platform gates</svelte:element>
    {#each fc.at(l.id) as x, i (i)}<div class="ed-bad" data-ferr="step:{l.id}"><Refusal r={x} /></div>{/each}
    <ul class="rows mt-cgates" data-gplat={l.id}>{#each sp.platform as x (x.type)}<li><span class="t1"><button type="button" class="linkb" data-gopen="{l.id}|{x.type}" onclick={() => (cur = x)}><Gico k={x.type} /> {gateName(x.type)}</button>{#if ro}<span data-geff="{l.id}|{x.type}">: {effectiveOf(x, x.block ? full?.bvals?.[x.block] : undefined)} · owned by team platform</span>{:else}{' '}<span class="more" data-geff="{l.id}|{x.type}">effective: {effectiveOf(x, x.block ? full?.bvals?.[x.block] : undefined)}</span>{/if}</span><span class="s"><span class="more" title="waiting here: {heldOf(x)}">{x.holds ? 'changes waiting' : heldOf(x) === 'unknown' ? '' : 'nothing waiting'}</span></span>{#if D && mapSet(x)}<span class="r"><Act action={{ owner: PLATFORM, verb: 'remove', what: `${gateName(x.type)} from ${l.name}` }} class="btn sm" data-grm="{l.id}|{x.type}" aria-label="Remove {gateName(x.type)} from {l.name}: {nm(from)} → {r.name}" onclick={() => edit((y) => edDropGate(y, l.id, seg, x.type, x.block), `${gateName(x.type)} is off this step in this draft.`)}>Remove</Act></span>{/if}</li>{:else}<li><Empty title="No platform gate yet" why="Changes pass straight through this step: add a gate to hold them for a check or a person." act={null} /></li>{/each}</ul>
    <!-- R6-02 (RC03): a gate only this draft adds is proposed: listed apart, with who publishes it, never as a gate in force -->
    {#if sp.proposed.length}<svelte:element this={subH2} class="h4 more">Proposed, not published yet</svelte:element><ul class="rows mt-cprop" data-gprop={l.id}>{#each sp.proposed as x (x.type)}<li data-gproposed="{l.id}|{x.type}"><span class="t1"><Gico k={x.type} /> {gateName(x.type)}</span><span class="s"><span class="more">in your draft of the platform map; it takes effect once team platform publishes it</span></span></li>{/each}</ul>{/if}
    {#if sp.services.length}<svelte:element this={subH2} class="h4 more">Added by services</svelte:element><ul class="rows mt-csvc" data-gsvc={l.id}>{#each sp.services as x (x.type)}<li><span class="t1"><button type="button" class="linkb" data-gopen="{l.id}|{x.type}" onclick={() => (cur = x)}><Gico k={x.type} /> {gateName(x.type)}</button> <span class="more">effective: {effectiveOf(x)}</span></span><span class="s">{#if !stages}<span data-gstages-unread>{first3 ? factSaid(first3) : '…'}</span>{:else}{#each stages.slice(0, 3) as sv, i (sv)}{#if i}, {/if}<a href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}" data-gstage={sv}>{sv}</a>{/each}{/if}{#if svcsHere?.state === 'known' && svcsHere.total > 3}{' '}and {factMore(svcsHere, 3)} more{/if}{#if stages && !stages.length}{@const GS = fact('gate.stages', { object: `${r.id}/${x.type}` })}<span {...figAttrs('gate.stages', `${r.id}/${x.type}`)} data-fig-value={GS?.state === 'known' ? GS.total : undefined} class="more">set by <FactFig f={GS} /> into {r.name}</span>{/if}</span></li>{/each}</ul>{/if}
    {#if sp.after.length}<svelte:element this={subH2} class="h4 more" title="These judge a release once it lands, so none is a check before the move">After release</svelte:element><ul class="rows" data-gafter={l.id}>{#each sp.after as x (x.type)}<li><span class="t1"><Gico k={x.type} /> {gateName(x.type)} <span class="more">effective: {effectiveOf(x)}</span></span></li>{/each}</ul>{/if}
    {#if D && full && !actor().agent}{#if editing && !editing.name && editing.lid === l.id}{@render ruleEd(key)}{:else}<div class="mt-add"><label class="fld"><span>Kind of gate</span><select data-gsel={key} aria-invalid={fc.invalid(l.id)} value={pick[key] ?? ''} onchange={(e) => (pick[key] = e.currentTarget.value)}><option value="">Pick a kind</option>{#each kinds as k (k.kind)}<option value={k.kind} disabled={!!k.why}>{k.label}{k.why ? ` (${k.why.split(':')[0].replace(/\.$/, '').toLowerCase()})` : ''}</option>{/each}</select></label><Act action="local" class="btn sm" data-gadd={key} why={addWhy(key, kinds, l.id)} onclick={() => { const k = pick[key]; if (k) { openEd({ lid: l.id, seg, rule: { ...(NEW_RULE[k] ?? { t: k }) } }); pick[key] = ''; } }}>Add a gate</Act></div><ul class="more mt-onstep" aria-label="Kinds this step cannot take">{#each kinds.filter((k) => k.why) as k (k.kind)}<li data-gwhy={k.kind}>{k.label}: {k.why}</li>{/each}</ul>{/if}{/if}
  {/if}{:else}<p class="more">No ladder takes the step from {nm(from)} into {r.name}.</p>{/each}
  {#if !full && !ro}<p class="more">Pacto is reading the {MAP_WORDS.doc}: gates are added and removed here once it answers.</p>{/if}
  {#if ro}<p class="more">{@render roLine()}</p>{/if}
  {@render review()}
  {#if place === 'dialog'}<div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
{:else if G}
  {#if cur && !g}<p><button type="button" class="btn sm" data-gback="1" onclick={() => (cur = null)}>← The step</button></p>{/if}
  <ul class="rows"><li><span class="t1">{G.rule || G.label}</span></li>{#if G.type === 'vuln'}<li><span class="more">{vulnWords(G.threshold)}</span></li>{/if}</ul>
  {#if r}<dl class="kvg"><dt>Effective here</dt><dd data-geff="{G.type}">{effectiveOf(G, G.block ? full?.bvals?.[G.block] : undefined)}</dd><dt>Set in</dt><dd>{G.block ? `the gate block ${G.block} on the ${MAP_WORDS.doc}${G.stages ? `, run by the ${plural(G.stages, 'Stage')} into ${r.name}` : ''}` : G.stages ? `the ${plural(G.stages, 'Stage')} into ${r.name}` : `the Stages into ${r.name}`}</dd>{#if G.type === 'vuln'}<dt>Scans</dt><dd>Judged on the signed SBOM, scan and VEX statements attached to each image: an open vulnerability at the threshold blocks the change; an image with no SBOM or a scan too old waits for a person.</dd>{/if}{#if per.length}<dt>Per ladder</dt><dd>{#each per as l, i (l.id)}{#if i}<br>{/if}{l.name}: {gatesSaid(stepGates(l.name, from, r.id))}{/each}</dd>{/if}{#if fixed}<dt>Change it</dt><dd>{fixed}{#if stageOwned && svcsHere?.state === 'known' && svcsHere.total} {#if !stages}<span data-gstages-unread>{first3 ? factSaid(first3) : '…'}</span>{:else}{#each stages.slice(0, 3) as sv, i (sv)}{#if i}, {/if}<a href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}" data-gstage={sv}>{sv} → {r.name}</a>{/each}{/if}{#if svcsHere.total > 3}{' '}and {factMore(svcsHere, 3)} more{/if}{/if}</dd>{/if}<dt>Here now</dt><dd>{here.length ? here.map((t) => `${t.svc} ${t.ver}`).join(', ') : 'nothing'}</dd></dl>
    {#if G.type === 'vuln'}<h3 class="h4">Verdicts <span class="more">severity {sevWords(G.threshold)}, scans within {scanAgeWords(G.threshold)}</span></h3><ul class="rows vg-rows">{#each here as t (t.id)}<li><span class="t1"><a href="#/services/{encodeURIComponent(t.svc)}">{t.svc}</a> {t.ver}</span><span class="s">{t.why}{#each advIds(t.why) as id (id)}{' · '}<a href="#/vulnerabilities/{encodeURIComponent(id)}?do=exception" data-gexc={id}>{id}: add an exception</a>{/each}</span></li>{:else}<li><Calm>Every change passed this gate: none waits here.</Calm></li>{/each}</ul>{/if}
  {:else}<!-- what a gate holds now is Delivery's figure: elsewhere (Build's map) the dialog links there -->{#if !atHomeOf('gate.holdsNow', (nav.hash, location.hash || '#/'))}<p class="more"><a href="#/delivery">What waits at it now, in Delivery</a></p>{:else}<p {...figAttrs('gate.holdsNow')} class="more">Would keep {guardedUnknown ? 'an unknown number of changes' : !holdsNow || holdsNow.state === 'loading' ? '…' : holdsNow.state !== 'known' ? 'an unknown number of changes' : factSaid(holdsNow)} waiting now.</p>{/if}<svelte:element this={subH} class="h4">Where it is used <span class="more">the environments whose way in it guards</span></svelte:element><ul class="rows">{#each uses as u (u.key)}<li><a class="t1" href={mFHref(`env:${u.b}/gate:${u.key}`)}>on the way into {nm(u.b)} in ladder {u.name}</a>{#if D && mapSet(u.g)}<span class="r"><Act action={{ owner: PLATFORM, verb: 'remove', what: `${gateName(G.type)} from ${u.name}` }} class="btn sm" data-grm="{u.lid}|{G.type}" aria-label="Remove from {nm(u.a)} → {nm(u.b)} in {u.name}" onclick={() => removeAt([u])}>Remove</Act></span>{/if}</li>{:else}<li class="more">{steps.some((x) => x.gs.state === 'loading') ? 'Reading which steps it is on…' : usesOpen ? 'Pacto cannot tell which steps carry it.' : 'Not on any ladder yet: drag it onto a line.'}</li>{/each}</ul>{#if usesOpen && uses.length}<p class="more" data-guses-open>Pacto cannot tell yet whether every step carries it.</p>{/if}{#if fixed}<p class="more">{fixed}</p>{/if}{/if}
  {@render review()}
  {#if ro}<p class="more">{@render roLine()}</p>{/if}
  {#if editing && (editing.name || lift)}{@render ruleEd('g')}{/if}
  <div class="actions">{#if lift}<button type="button" class="btn" data-glift="{r?.id ?? ''}|{G.type}|{from}" onclick={liftGate}>Set on the platform map</button>{/if}{#if G.type === 'vuln' && !G.block && !ro}<a class="btn" href="#/settings?q=vulnerabilities" data-gvset="1" onclick={() => closeDialog()}>Change the threshold</a>{/if}{#if ed}<button type="button" class="btn" data-gedit="{r?.id ?? ''}|{G.type}|{from}" onclick={editGate}>Edit gate</button>{#if r && D && onStep.some((u) => mapSet(u.g))}<Act action={{ owner: PLATFORM, verb: 'remove', what: `${gateName(G.type)} from this step` }} class="btn" data-gremove="{r.id}|{G.type}|{from}" onclick={() => removeAt(onStep.filter((u) => mapSet(u.g)))}>Remove from this step</Act>{/if}{/if}{#if del}<DelMenu items={[del]} owner={PLATFORM} />{/if}{#if G.type === 'vuln'}<a class="btn" href="#/?show=all&lens=security">Open vulnerabilities</a><AgentPrompt spec={vSpec} />{/if}{#if place === 'dialog'}<button type="button" class="btn" data-dclose="1">Close</button>{/if}</div>
{/if}
