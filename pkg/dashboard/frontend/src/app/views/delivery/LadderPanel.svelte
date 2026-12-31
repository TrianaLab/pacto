<script lang="ts">
  import { FieldCheck, ruleCheck, type PlanCheck } from '../../kit/fieldCheck.svelte.ts';
  import Empty from '../../kit/Empty.svelte';
  import Act from '../../kit/Act.svelte';
  import { actor, PLATFORM } from '../../../lib/session.svelte.ts';
  import Refusal from '../../kit/Refusal.svelte';
  import { ApiError } from '../../data/shell/session.ts';
  // One ladder, seen and edited in one place (#600 M15i, M16 phase 9). Path to production's ladder and Delivery's ladder
  // zoom draw this panel; first only picks whether the definition opens. Its title is its steps in order. The steps run
  // as one horizontal strip with the gates on the way into each and, where Delivery's map reads them, the changes on each
  // step; editing, a '+' sits between every two steps and at both ends (it opens the environment panel's create mode),
  // and a step moves by dragging it or with Alt+Left and Alt+Right. The definition (its name, who follows it, Retire and
  // Delete) folds under them. Each edit goes into the shared ladder draft the unsaved changes bar publishes.
  import StepGates from './StepGates.svelte';
  import { byGroup } from '../../data/delivery.ts';
  import GateDialog from './GateDialog.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { MAP_WORDS } from '../../kit/vocab.ts';
  import TokChip from './TokChip.svelte';
  import { mFHref, PATH_HREF, type MapX } from './delivery.ts';
  import { knownGates, gatesOfStep, type StepGatesRead } from '../../data/delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { followsLine } from '../../data/delivery.ts';
  import { readMap, edLoad, edSave, edGraph, edRenameLadder, edLadderPath, edLadderRule, edRetireLadder, edDeleteLadder, mapRefusals, slugName, type EdDraft, type EdRule, type PlatformMap } from '../../data/delivery.ts';
  import type { Gate, Rung, Tok } from '../../data/api/delivery.ts';

  type Props = {
    id: string; X?: MapX | null; map?: PlatformMap; draft?: EdDraft | null; first?: 'definition' | 'live'; place?: 'card' | 'inline' | 'dialog';
    ongate?: (g: Gate, r: Rung, from: string) => void; ontok?: (t: Tok) => void; onedit?: (x: EdDraft) => void;
    // ro: read-only (Delivery): the steps and what moves on them; the edit is Build's
    ro?: boolean;
  };
  let { id, X = null, map, draft = null, first = 'live', place = 'dialog', ongate, ontok, onedit, ro = false }: Props = $props();

  let read = $state<PlatformMap>();
  $effect(() => { if (map === undefined && !read) void readMap().then((m) => (read = m)); });
  const M = $derived(map ?? read);
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (M && !draft && !own) own = edLoad(M); });
  const D = $derived(ro ? null : draft ?? own);
  const G = $derived(M && D ? edGraph(M, D) : ro && M ? { rungs: M.rungs, ladders: M.ladders } : null);
  const d = $derived(D?.ladders.find((l) => l.id === id));
  // the drawn ladder: the draft's graph, else Delivery's map
  const l = $derived(G?.ladders.find((x) => x.id === id) ?? X?.ladders.find((x) => x.id === id));
  const rungs = $derived(G?.rungs ?? X?.rungs ?? []);
  // R17-01: who follows a ladder is the served ladders.followers (the Review's and the legend's one answer, by the rule
  // LadderInUse counts with), never the map read's own count (27 on the chip beside 35 in the Review)
  const LS = $derived(fact('ladders.followers', { object: (d?.name ?? l?.name ?? id) }));
  const nm = (u: string) => rungs.find((r) => r.id === u)?.name ?? u;
  const path = $derived(d?.path ?? l?.path ?? []);
  // the place after the last step, where + adds an environment at the end (an index, no figure)
  // the index a new step is inserted at (the end of the path): an address part, no figure
  const pathEnd = $derived.by(() => path.length);
  const RULES: [EdRule['k'], string][] = [['default', 'everything else'], ['domain', 'domain ='], ['team', 'team ='], ['label', 'label =']];

  // every edit goes into the draft as the person made it; the draft edits judge nothing (R15-forms, RC05)
  function edit(fn: (x: EdDraft) => void, focus?: string) {
    if (!D) return;
    const x = $state.snapshot(D) as EdDraft; fn(x);
    edSave(x); if (draft && onedit) onedit(x); else own = x;
    if (focus) requestAnimationFrame(() => document.querySelector<HTMLElement>(focus)?.focus());
  }
  // R15-forms (RC05): the server's verdict on the draft, at the field: a new name by the name rule (the draft's other ladder
  // names held), and the platform map plan's refusals of this ladder (a step twice, a step into an environment the draft
  // deleted, two ladders of one name, a ladder services still follow) at its path and at the ladder (mapRefusals)
  // a published ladder the draft deletes stays drawn, so the plan's refusal of the delete (LadderInUse) shows at it
  const pubL = $derived(M?.ladders.find((x) => x.id === id));
  const gone = $derived(!!D && !!pubL && !d);
  const at = $derived(`ladders.${slugName(d?.name ?? pubL?.name ?? '')}`);
  const fc = new FieldCheck(() => {
    if (!M || !D || (!d && !gone)) return null;
    const jobs: PlanCheck[] = [mapRefusals(M, D)];
    if (d && d.name !== pubL?.name) jobs.push(ruleCheck('name', 'ladder', d.name, '#name', { held: D.ladders.filter((o) => o.id !== id).map((o) => o.name) }));
    return () => Promise.all(jobs.map((j) => j())).then((r) => r.flat());
  }, (p) => (p === '#name' ? 'name' : p === `${at}.path` ? 'path' : p === at ? 'ladder' : ''));
  const step = (p: string[], focus?: string) => edit((x) => edLadderPath(x, id, p), focus);
  const swapped = (i: number, dir: number) => { const p = [...path]; [p[i], p[i + dir]] = [p[i + dir], p[i]]; return p; };
  const move = (i: number, dir: number) => step(swapped(i, dir), `[data-ld-mv="${id}|${i + dir}|${dir}"]`);
  // prevent, do not report (owner decision 2026-12-30): a move that would make the environments take their versions from
  // each other is held before the press with the server's reason. Each swap of two neighbours (i and i+1, the same swap
  // for "i later" and "i+1 earlier") is planned as the draft it makes (mapRefusals, the path to production plan's LadderCycle);
  // a cycle the draft holds already is the panel's own refusal, not the move's
  let cyc = $state<Record<number, string>>({});
  $effect(() => {
    const m = M, lid = id, base = D && d ? ($state.snapshot(D) as EdDraft) : null, p = [...path];
    if (!m || !base || p.length < 2) { cyc = {}; return; }
    let live = true;
    // a plan the server does not answer (ApiError) holds no move: Review plans the same draft and says it; any other throw is a
    // fault and stays loud, never read as "no cycle"
    const cycles = (x: EdDraft) => mapRefusals(m, x)().then((rs) => rs.filter((r) => r.code === 'LadderCycle').map((r) => r.message ?? ''), (e: unknown) => { if (e instanceof ApiError) return [] as string[]; throw e; });
    void cycles(base).then((had) => Promise.all(p.slice(0, -1).map((_, i) => { const x = structuredClone(base); const q = [...p]; [q[i], q[i + 1]] = [q[i + 1], q[i]]; edLadderPath(x, lid, q); return cycles(x).then((c) => [i, c.find((w) => !had.includes(w)) ?? ''] as const); })))
      .then((r) => { if (live) cyc = Object.fromEntries(r.filter(([, w]) => w)); });
    return () => { live = false; };
  });
  const cycWhy = (i: number) => (cyc[i] ? `Not this way: ${cyc[i]}.` : '');
  // drag a step onto another, or Alt+Left and Alt+Right on a focused step, to reorder
  let dragI = -1;
  const dropAt = (j: number) => { const i = dragI; dragI = -1; if (i < 0 || i === j) return; const p = [...path]; p.splice(j, 0, ...p.splice(i, 1)); step(p, `[data-ld-step-i="${id}|${j}"]`); };
  const altKey = (e: KeyboardEvent, i: number) => { if (!e.altKey || !d) return; const dir = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0; if (!dir || i + dir < 0 || i + dir >= path.length) return; e.preventDefault(); const p = [...path]; [p[i], p[i + dir]] = [p[i + dir], p[i]]; step(p, `[data-ld-step-i="${id}|${i + dir}"]`); };
  const title = $derived(path.map(nm).join(' → '));
  const toks = (i: number) => (X ? X.toks.filter((t) => t.lad === id && t.pi === i) : []);
  // the gates on one step, the one step view (GateDialog with a step): opened over this panel, editing the same draft
  let stepAt = $state<{ r: Rung; from: string } | null>(null);
  const LX = $derived<MapX | null>(X ?? (G ? { rungs: G.rungs, ladders: G.ladders, gateHolds: M?.gateHolds, toks: [], flat: false } : null));
  const openStep = (r: Rung, from: string) => { stepAt = { r, from }; openDialog({ kind: 'custom', label: `Gates on the way into ${r.name}`, body: stepPanel }); };
  // (round 3, item 9) a step's gates are the served ladder.checks of this ladder (data/delivery.ts stepGates)
  // (a draft of the map, edited here with no live map, draws its own gates)
  const gatesIn = (i: number): StepGatesRead => (!i || !l ? knownGates([]) : gatesOfStep(l, path[i - 1], path[i]));
  // a fold opens as the panel first draws and then keeps what the person chose: a re-render never closes the one they opened
  const openAt = (node: HTMLDetailsElement, v: boolean) => { node.open = v; };
</script>

{#snippet refused(f: string)}{#each fc.at(f) as x, i (i)}<div class="ed-bad mp-ref" data-ferr={f}><Refusal r={x} /></div>{/each}{/snippet}
{#snippet head(t: string, sub: string)}{#if place === 'card'}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{t} <span class="more">{sub}</span></h3>{:else if place === 'inline'}<h3 class="lm-nh" id="edl-{id}">{t}</h3>{:else}<h2 tabindex="-1">{t} <span class="more">{sub}</span></h2>{/if}{/snippet}
<div class="ladp" data-ladp={id} aria-busy={!M && !X ? 'true' : undefined}>
{#if l || d}{@const name = d?.name ?? l?.name ?? id}{@render head(title || name, `Ladder ${name} · ${factSaid(LS, 'services', 'service')}`)}
  <div class="fld ladp-steps"><h4 class="h4" id="edp-{id}">Steps, in order</h4><ol class="mt-steps ed-path" aria-labelledby="edp-{id}">{#each path as sid, i (`${i}:${sid}`)}{@const gs = gatesIn(i)}{@const r = rungs.find((x) => x.id === sid)}{#if d && !actor().agent}<li class="ld-ins"><a class="ld-plus" href={mFHref(`ins:${id}:${i}`)} data-ld-ins="{id}|{i}" title="Add an environment {i ? `between ${nm(path[i - 1])} and ${nm(sid)}` : `before ${nm(sid)}`} on {name}"><span aria-hidden="true">+</span><span class="visually-hidden">Add an environment {i ? `between ${nm(path[i - 1])} and ${nm(sid)}` : `before ${nm(sid)}`} on {name}</span></a></li>{/if}<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions --><li class="ed-chip" data-ld-step="{i ? path[i - 1] : ''}>{sid}" data-ld-step-i="{id}|{i}" tabindex={d ? 0 : -1} draggable={!!d} ondragstart={() => (dragI = i)} ondragover={(e) => { if (dragI >= 0) e.preventDefault(); }} ondrop={(e) => { e.preventDefault(); dropAt(i); }} onkeydown={(e) => altKey(e, i)} aria-keyshortcuts={d ? 'Alt+ArrowLeft Alt+ArrowRight' : undefined}><span class="t1">{nm(sid)}</span>{#if i}<span class="mt-gw">{#if place === 'card' && !ongate}<a href={mFHref(`env:${sid}/gate:${id}:${path[i - 1]}>${sid}`)} data-gstep="{id}|{path[i - 1]}">Gates on the way in</a>{:else if r}<button type="button" class="linkb" data-gstep="{id}|{path[i - 1]}" aria-haspopup="dialog" onclick={() => openStep(r, path[i - 1])}>Gates on the way in</button>{:else}<span class="more">Gates on the way in</span>{/if}<!-- R6-40: the label and its value stay one phrase, never "Gates on the way in" over ": none" --><span>:&nbsp;{#if gs.state === 'loading'}<span class="more">…</span>{:else if gs.state !== 'known'}<span class="more">unknown</span>{:else if !gs.gates.length}<span class="more">none</span>{:else if ongate && r}<StepGates {gs} {r} from={path[i - 1]} onopen={ongate} />{:else}{((p) => [...p.platform, ...p.services])(byGroup(gs.gates)).map((g) => g.label).join(', ')}{/if}</span></span>{/if}
      {#if X && ontok}<span class="lm-tks">{#each toks(i) as t (t.id)}<TokChip {t} onopen={ontok} />{:else}<span class="more">quiet</span>{/each}</span>{/if}{#if d}<span class="ed-cb mt-sa">{#if i}<Act action="local" class="icon-btn" data-ld-mv="{id}|{i}|-1" data-mlmv="{id}:{i}:-1" aria-label="Move {nm(sid)} earlier" why={cycWhy(i - 1)} onclick={() => move(i, -1)}>←</Act>{/if}{#if i < path.length - 1}<Act action="local" class="icon-btn" data-ld-mv="{id}|{i}|1" data-mlmv="{id}:{i}:1" aria-label="Move {nm(sid)} later" why={cycWhy(i)} onclick={() => move(i, 1)}>→</Act>{/if}<Act action={{ owner: PLATFORM, verb: 'remove', what: `${nm(sid)} from ${name}` }} class="icon-btn" data-mlrm="{id}:{i}" aria-label="Remove {nm(sid)} from {name}" title="Remove {nm(sid)}" whyId="ladp-why-{id}" whyShared onclick={() => step(path.filter((_, k) => k !== i), `[data-ladp="${id}"] .ld-plus`)}>✕</Act></span>{/if}</li>{:else}<li><Empty title="No steps yet" why="This ladder names no environment: add the first one to start it." act={null} /></li>{/each}{#if d && !actor().agent && path.length}<li class="ld-ins"><a class="ld-plus" href={mFHref(`ins:${id}:${pathEnd}`)} data-ld-ins="{id}|{pathEnd}" title="Add an environment after {nm(path[path.length - 1])} on {name}"><span aria-hidden="true">+</span><span class="visually-hidden">Add an environment after {nm(path[path.length - 1])} on {name}</span></a></li>{/if}</ol>{#if d}<p class="more ld-hint">'+' adds an environment there. Drag a step, or press Alt+Left or Alt+Right on it, to reorder.</p>{/if}{@render refused('path')}
      </div>
  <details class="md ladp-def" use:openAt={first === 'definition'}><summary>Definition</summary>
    {#if d}<label class="fld"><span>Name</span><input data-ld-name={id} data-mren={id} aria-label="Name" value={name} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('name')} onchange={(e) => { const v = e.currentTarget.value; edit((x) => edRenameLadder(x, id, v)); }}></label>{@render refused('name')}{/if}
    <h4 class="h4">Who follows it</h4><p class="ed-pv"><b><FactFig f={LS} /></b> <span class="more">follow it · {l?.provenance ?? 'new'}{l?.source ? ` from ${l.source}` : ''}</span></p>{#if D}<p class="more" data-ld-follows={id}>{followsLine(id, D.ladders)}</p>{/if}
    {#if d}<div class="ed-rule"><label class="fld"><span>Services that follow it</span><select data-ld-rk={id} value={d.rule?.k ?? ''} onchange={(e) => edit((x) => edLadderRule(x, id, e.currentTarget.value))}>{#if !d.rule}<option value="">as published</option>{/if}{#each RULES as [k, t] (k)}<option value={k}>{t}</option>{/each}</select></label>{#if d.rule && d.rule.k !== 'default'}{@const rk = d.rule.k}<label class="fld"><span>Value</span><input data-ld-rv={id} value={d.rule.v ?? ''} placeholder={rk === 'label' ? 'tier=edge' : rk === 'team' ? 'web-team' : 'analytics'} autocomplete="off" spellcheck="false" onchange={(e) => edit((x) => edLadderRule(x, id, rk, e.currentTarget.value))}></label>{/if}</div>
      <div class="actions ladp-acts"><Act action={{ owner: PLATFORM, verb: 'remove', what: `the ladder ${name}` }} class="btn" data-ld-retire={id} whyId="ladp-why-{id}" onclick={() => edit((x) => edRetireLadder(x, id))}>Retire ladder</Act><Act action={{ owner: PLATFORM, verb: 'remove', what: `the ladder ${name}` }} class="btn" data-ld-del={id} whyId="ladp-why-{id}" whyShared onclick={() => edit((x) => edDeleteLadder(x, id), `[data-ld-del="${id}"]`)}>Delete ladder</Act></div>{@render refused('ladder')}
    {:else if ro}<p class="more"><a href={PATH_HREF}>Edit in Path to production</a></p>{:else if !M}<p class="more">Pacto could not read the platform map: this ladder cannot be edited here now.</p>{/if}
  </details>
{:else if gone && pubL}{@render head(pubL.name, `Ladder ${pubL.name} · ${factSaid(LS, 'services', 'service')}`)}<p class="more" data-ld-gone={id}>Deleted in this draft: the unsaved changes bar reviews and publishes it, or Discard keeps it.</p>{@render refused('ladder')}
{:else}{@render head(id, 'Ladder')}<p class="more">{M || X ? `Pacto reads no ladder ${id} on the platform map.` : 'Pacto is reading the platform map.'}</p>{/if}
{#if place === 'dialog'}<div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
</div>
{#snippet stepPanel()}{#if stepAt && LX}<GateDialog X={LX} r={stepAt.r} from={stepAt.from} lad={id} draft={draft} {onedit} {ro} />{/if}{/snippet}
