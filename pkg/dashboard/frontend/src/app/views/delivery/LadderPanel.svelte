<script lang="ts">
  import { canChange, PLATFORM } from '../../../lib/session.svelte.ts';
  // One ladder, seen and edited in one place (#600 M15i). Build's ladder chip, each ladder of Build › Environments and
  // Delivery's ladder zoom all draw this panel; first only picks whether the definition opens. It shows the steps in order
  // with the gates on the way into each and, where Delivery's map reads them, the changes on each step; the definition
  // (its name, who follows it, Retire and Delete) folds under them. Each edit goes into the shared ladder
  // draft that Build's Review and publish plans and publishes (pacto block plan ladder/platform-map).
  import GateBtn from './GateBtn.svelte';
  import GateDialog from './GateDialog.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { GATE_WORDS, MAP_WORDS } from '../../kit/vocab.ts';
  import TokChip from './TokChip.svelte';
  import { edgeGate, mFHref, PATH_HREF, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { readMap, edLoad, edSave, edGraph, edDiff, edRenameLadder, edLadderPath, edLadderRule, edRetireLadder, edDeleteLadder, type EdDraft, type EdErr, type EdRule, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Gate, Rung, Tok } from '../../data/api/delivery.ts';

  type Props = {
    id: string; X?: MapX | null; map?: PlatformMap; draft?: EdDraft | null; first?: 'definition' | 'live'; place?: 'card' | 'inline' | 'dialog';
    ongate?: (g: Gate, r: Rung, from: string) => void; ontok?: (t: Tok) => void; onedit?: (x: EdDraft) => void;
    // ro: read-only (Delivery): the steps and what moves on them; the edit is Build's
    ro?: boolean;
  };
  let { id, X = null, map, draft = null, first = 'live', place = 'dialog', ongate, ontok, onedit, ro = false }: Props = $props();

  let read = $state<PlatformMap>(null);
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
  const services = $derived(M?.ladders.find((x) => x.id === id)?.services ?? l?.services ?? 0);
  const nm = (u: string) => rungs.find((r) => r.id === u)?.name ?? u;
  const pending = $derived(M && D ? edDiff(M, D).length : 0);
  const path = $derived(d?.path ?? l?.path ?? []);
  const RULES: [EdRule['k'], string][] = [['default', 'everything else'], ['domain', 'domain ='], ['team', 'team ='], ['label', 'label =']];

  let err = $state<EdErr | null>(null);
  function edit(fn: (x: EdDraft) => EdErr | null | void, focus?: string) {
    if (!D) return;
    const x = $state.snapshot(D) as EdDraft; const bad = fn(x);
    if (bad) { err = bad; return; }
    err = null; edSave(x); if (draft && onedit) onedit(x); else own = x;
    if (focus) requestAnimationFrame(() => document.querySelector<HTMLElement>(focus)?.focus());
  }
  const step = (p: string[], focus?: string) => edit((x) => edLadderPath(x, id, p), focus);
  const move = (i: number, dir: number) => { const p = [...path]; [p[i], p[i + dir]] = [p[i + dir], p[i]]; step(p, `[data-ld-mv="${id}|${i + dir}|${dir}"]`); };
  const toks = (i: number) => (X ? X.toks.filter((t) => t.lad === id && t.pi === i) : []);
  // the gates on one step, the one step view (GateDialog with a step): opened over this panel, editing the same draft
  let stepAt = $state<{ r: Rung; from: string } | null>(null);
  const LX = $derived<MapX | null>(X ?? (G ? { rungs: G.rungs, ladders: G.ladders, toks: [], flat: false } : null));
  const openStep = (r: Rung, from: string) => { stepAt = { r, from }; openDialog({ kind: 'custom', label: `Gates on the way into ${r.name}`, body: stepPanel }); };
  const gatesIn = (i: number): Gate[] => { if (!i || !l) return []; const r = rungs.find((x) => x.id === path[i]); return X && r ? edgeGate(X, r, path[i - 1], l) : l.gates[`${path[i - 1]}>${path[i]}`] ?? []; };
</script>

{#snippet head(t: string, sub: string)}{#if place === 'card'}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{t} <span class="more">{sub}</span></h3>{:else if place === 'inline'}<h3 class="lm-nh" id="edl-{id}">{t}</h3>{:else}<h2 tabindex="-1">{t} <span class="more">{sub}</span></h2>{/if}{/snippet}
<div class="ladp" data-ladp={id} aria-busy={!M && !X ? 'true' : undefined}>
{#if l || d}{@const name = d?.name ?? l?.name ?? id}{@render head(name, `Ladder · ${plural(services, 'service')}`)}
  <div class="fld ladp-steps"><h4 class="h4" id="edp-{id}">Steps, in order</h4><ol class="mt-steps ed-path" aria-labelledby="edp-{id}">{#each path as sid, i (sid)}{@const gs = gatesIn(i)}{@const r = rungs.find((x) => x.id === sid)}<li class="ed-chip" data-ld-step="{i ? path[i - 1] : ''}>{sid}" tabindex="-1"><span class="t1">{nm(sid)}</span>{#if i}<span class="mt-gw">{#if place === 'card' && !ongate}<a href={mFHref(`env:${sid}/gate:${id}:${path[i - 1]}>${sid}`)} data-gstep="{id}|{path[i - 1]}">Gates on the way in</a>:{:else if r}<button type="button" class="linkb" data-gstep="{id}|{path[i - 1]}" aria-haspopup="dialog" onclick={() => openStep(r, path[i - 1])}>Gates on the way in</button>:{:else}<span class="more">Gates on the way in:</span>{/if} {#if ongate && r}{#each gs as g (g.type)}<GateBtn {g} {r} from={path[i - 1]} onopen={ongate} />{:else}<span class="more">none</span>{/each}{:else}{gs.map((g) => GATE_WORDS[g.type]?.short ?? g.type).join(', ') || 'none'}{/if}</span>{/if}
      {#if X && ontok}<span class="lm-tks">{#each toks(i) as t (t.id)}<TokChip {t} onopen={ontok} />{:else}<span class="more">quiet</span>{/each}</span>{/if}{#if d}<span class="ed-cb mt-sa"><button type="button" class="icon-btn" data-ld-mv="{id}|{i}|-1" data-mlmv="{id}:{i}:-1" aria-label="Move {nm(sid)} earlier" disabled={!i} onclick={() => move(i, -1)}>←</button><button type="button" class="icon-btn" data-ld-mv="{id}|{i}|1" data-mlmv="{id}:{i}:1" aria-label="Move {nm(sid)} later" disabled={i === path.length - 1} onclick={() => move(i, 1)}>→</button>{#if canChange(PLATFORM)}<button type="button" class="icon-btn" data-mlrm="{id}:{i}" aria-label="Remove {nm(sid)} from {name}" onclick={() => step(path.filter((_, k) => k !== i), `[data-ld-add="${id}"]`)}>✕</button>{/if}</span>{/if}</li>{:else}<li class="more">No steps yet.</li>{/each}</ol>
      {#if d}{#key path.join('|')}<label class="ed-add"><span class="visually-hidden">Add an environment to {name}</span><select data-ld-add={id} value="" onchange={(e) => { const v = e.currentTarget.value; if (v) step([...path, v], `[data-ld-add="${id}"]`); }}><option value="">+ add a step</option>{#each D?.envs ?? [] as e (e.id)}<option value={e.id}>{e.name}{path.includes(e.id) ? ' (already here)' : ''}</option>{/each}</select></label>{/key}{/if}</div>
  <details class="md ladp-def" open={first === 'definition'}><summary>Definition</summary>
    {#if d}<label class="fld"><span>Name</span><input data-ld-name={id} data-mren={id} aria-label="Name" aria-describedby="ladp-nh-{id}" value={name} autocomplete="off" spellcheck="false" onchange={(e) => edit((x) => edRenameLadder(x, id, e.currentTarget.value))}><small id="ladp-nh-{id}">Lowercase, digits and dashes</small></label>{/if}
    {#if err}<p class="ed-bad mp-ref" role="alert"><span class="g g-err" aria-hidden="true">✕</span><span class="mono">{err[0]}</span> {err[1]}</p>{/if}
    <h4 class="h4">Who follows it</h4><p class="ed-pv"><b>{plural(services, 'service')}</b> <span class="more">follow it · {l?.provenance ?? 'new'}{l?.source ? ` from ${l.source}` : ''}</span></p>
    {#if d}<div class="ed-rule"><label class="fld"><span>Services that follow it</span><select data-ld-rk={id} value={d.rule?.k ?? ''} onchange={(e) => edit((x) => edLadderRule(x, id, e.currentTarget.value))}>{#if !d.rule}<option value="">as published</option>{/if}{#each RULES as [k, t] (k)}<option value={k}>{t}</option>{/each}</select></label>{#if d.rule && d.rule.k !== 'default'}{@const rk = d.rule.k}<label class="fld"><span>Value</span><input data-ld-rv={id} value={d.rule.v ?? ''} placeholder={rk === 'label' ? 'tier=edge' : rk === 'team' ? 'web-team' : 'analytics'} autocomplete="off" spellcheck="false" onchange={(e) => edit((x) => edLadderRule(x, id, rk, e.currentTarget.value))}></label>{/if}</div>
      <div class="actions ladp-acts">{#if canChange(PLATFORM)}<button type="button" class="btn" data-ld-retire={id} onclick={() => edit((x) => edRetireLadder(x, id))}>Retire ladder</button><button type="button" class="btn" data-ld-del={id} onclick={() => edit((x) => edDeleteLadder(x, id, M?.ladders.find((y) => y.id === id)?.services ?? 0), `[data-ld-del="${id}"]`)}>Delete ladder</button>{/if}{#if pending}<a class="btn primary" href="#/build/environments?step=3" data-ld-review={id}>{MAP_WORDS.review} · {plural(pending, 'change')}</a>{/if}</div>
    {:else if ro}<p class="more"><a href={PATH_HREF}>Edit in Path to production</a></p>{:else if !M}<p class="more">Pacto could not read the platform map: this ladder cannot be edited here now.</p>{/if}
  </details>
{:else}{@render head(id, 'Ladder')}<p class="more">{M || X ? `Pacto reads no ladder ${id} on the platform map.` : 'Pacto is reading the platform map.'}</p>{/if}
{#if place === 'dialog'}<div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
</div>
{#snippet stepPanel()}{#if stepAt && LX}<GateDialog X={LX} r={stepAt.r} from={stepAt.from} lad={id} draft={draft} {onedit} {ro} />{/if}{/snippet}
