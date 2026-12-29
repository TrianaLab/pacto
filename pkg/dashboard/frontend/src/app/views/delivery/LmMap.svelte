<script lang="ts">
  // R12-29 (RC32): every environment fact here reads the page's one Showing state (the address's show=)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  import type { Fact } from '../../data/fact.svelte.ts';
  // lmMap() with a ladder order: the metro map in live mode. A station holds its targets as dots, the changes
  // verifying there and the changes parked at the gate into it. Each ladder's marker on a step sits on its own line and holds
  // that ladder's gates there (more than MT_GFIT fold into one "N gates" chip) and how many of its changes wait; a step shared
  // by several ladders also carries one step chip that mtPlace shows instead when their markers do not fit. Zoomed, the card
  // shows the environment or the ladder.
  import MetroCore from './MetroCore.svelte';
  import LmCard from './LmCard.svelte';
  import StepGates from './StepGates.svelte';
  import TokChip from './TokChip.svelte';
  import EnvDots from './EnvDots.svelte';
  import type { Snippet } from 'svelte';
  import { mFHref, stationHeight, MT_GFIT, leadOf, type MapX, type MFocus } from './delivery.ts';
  import { stepGates } from '../../data/delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { ladderChecks, type CheckCount } from '../../data/verdict.ts';
  import type { Gate, Ladder, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, F, ongate, ontok }: { X: MapX; F: MFocus; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const idx = $derived(new Map(X.rungs.map((r, i) => [r.id, i])));
  const nodeT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'n');
  const parkT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'c');
  // the ladders that take the step a → b, its gates on one ladder, and the changes of that ladder waiting there (a change of
  // a ladder that does not take this step counts on the first one that does)
  const ownOf = (a: string, b: string) => X.ladders.filter((x) => x.path.some((y, i) => i && x.path[i - 1] === a && y === b));
  // (convergence round 3, item 9) a step's gates on one ladder are the served ladder.checks (data/delivery.ts stepGates)
  const gatesAt = (l: Ladder, a: string, b: string) => stepGates(l.name, a, b);
  // the changes waiting for a person at a step, served (pkg/facts step.waiting: the decisions into b of the ladder's services;
  // gate.holdsNow: every decision into b), never counted from the map's tokens
  const waitAt = (l: Ladder, a: string, b: string) => fact('step.waiting', { ...shownSc(), object: `${l.name}/${a}>${b}` });
  const attnOf = (r: Rung) => fact('environment.attention', { object: r.name });
  const midOf = (own: Ladder[]) => own[Math.floor((own.length - 1) / 2)];
  // a station's first height (layout only, measured once drawn): never a figure read
  const estH = (r: Rung) => stationHeight(r);
</script>

{#snippet station(r: Rung)}{@const inN = nodeT(r)}{@const park = parkT(r)}{@const attn = attnOf(r)}<h3 class="lm-nh"><button type="button" class="lm-nb mt-sb" id="lmn-{r.id}" data-mst={r.id} title={r.name}>{r.name}</button></h3><EnvDots {r} lead={leadOf(r, inN)} />{#if inN.length}<div class="lm-tks" role="group" aria-label="The changes in {r.name}">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}{#if park.length}<div class="lm-park" role="group" aria-label="At the gate into {r.name}">{#each park as t (t.id)}<TokChip {t} from onopen={ontok} />{/each}</div>{/if}{@const ok = fact('environment.verifiedToday', { object: r.id })}<p class="lm-nf"><span class="lm-nc" {...figAttrs('delivery.targets', r.id)}><FactFig f={fact('delivery.targets', { ...shownSc(), object: r.id })} /></span>{#if ok.state !== 'loading' && (ok.state !== 'known' || ok.total)}<span title="verified into {r.name} today" {...figAttrs('environment.verifiedToday', r.id)}><span class="g g-ok" aria-hidden="true">✓</span><FactFig f={ok} bare /> passed today</span>{/if}{#if attn.state !== 'loading' && (attn.state !== 'known' || attn.total)}<a class="lm-attn" href={mFHref('env:' + r.id)} data-attn={r.id} title="Open the Stages to look at in {r.name}"><span class="g g-warn" aria-hidden="true">▲</span><FactFig f={attn} bare /> to look at</a>{/if}</p>{/snippet}
{#snippet wt(w: Fact)}{#if w.state !== 'loading' && (w.state !== 'known' || w.total)}<span class="mt-wait" title="{factSaid(w)} waiting">⧗ <FactFig f={w} bare /></span>{/if}{/snippet}
<!-- a step's annotation names its gates, never counts them: how many is the Stage's and the path to production's figure (one figure, one place) -->
{#snippet fold(cc: CheckCount, r: Rung, body: Snippet, label = 'gates', w: Fact | null = null)}<details class="mt-gfold"><summary data-checks={cc.text}>{label}<span class="visually-hidden">: {cc.said} into {r.name}{w && (w.state !== 'known' || w.total) ? `, ${factSaid(w)} waiting` : ''}</span></summary><div class="mt-gl">{@render body()}</div></details>{/snippet}
{#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{#if idx.has(b)}{@const r = X.rungs[idx.get(b)!]}{@const own = ownOf(a, b)}{@const gs = gatesAt(l, a, b)}{@const wait = waitAt(l, a, b)}
  {#snippet list()}<StepGates {gs} {r} from={a} ladder={l.name} onopen={ongate} />{/snippet}
  {#snippet steplist()}{#each own as x (x.id)}<p class="mt-gll"><b>{x.name}</b><StepGates gs={gatesAt(x, a, b)} {r} from={a} ladder={x.name} onopen={ongate} />{@render wt(waitAt(x, a, b))}</p>{/each}{/snippet}
  {#if gs.state !== 'loading' && (gs.state !== 'known' || gs.gates.length) || wait.state !== 'loading' && (wait.state !== 'known' || wait.total)}<div data-mseg={mseg} class="lm-port mt-mk l{k % 6}" data-edge="{a}>{b}" role="group" aria-label="{l.name}: {a} promotes to {r.name}" style={pos}>{#if gs.state === 'known' && gs.gates.length > MT_GFIT}{@render fold(ladderChecks(l.name, a, b), r, list)}{:else}<StepGates {gs} {r} from={a} hideLabel onopen={ongate} />{/if}{@render wt(wait)}</div>{/if}
  <!-- the step chip, one per step: its gates' count in one small chip. hidden stays a static attribute, so only mtPlace shows it -->
  {#if first}{@const cc = ladderChecks(midOf(own).name, a, b)}{@const tg = cc.all.state !== 'loading' && (cc.all.state !== 'known' || cc.all.total > 0)}{@const tw = fact('gate.holdsNow', { ...shownSc(), object: b })}{#if tg || tw.state !== 'loading' && (tw.state !== 'known' || tw.total)}<div hidden data-sfold="{a}>{b}" data-mseg="{midOf(own).id}|{a}>{b}" class="lm-port mt-mk mt-sfold" data-edge="{a}>{b}" role="group" aria-label="{factSaid(fact('step.ladders', { object: `${a}>${b}` }))}: {a} promotes to {r.name}" style={pos}>{@render fold(cc, r, steplist, tg ? 'gates' : '⧗ waits', tw)}</div>{/if}{/if}
{/if}{/snippet}
{#snippet card(f: NonNullable<MFocus>)}<LmCard {X} F={f} {ongate} {ontok} />{/snippet}

<MetroCore G={{ rungs: X.rungs, lads: X.ladders }} {F} mode="live" root="All environments" top={12} gapY={46} {estH}
  stationCls={(r) => ` lm-n${r.source === 'inferred' ? ' inf' : ''}`} stationAttrs={(r) => ({ 'data-env': r.id, role: 'group', 'aria-labelledby': `lmn-${r.id}` })}
  {station} {marker} {card} legendMeta={(l) => (X.toks.some((t) => t.lad === l.id) ? 'changes on it' : 'no change on it')}
  listMeta={(r) => `${factSaid(fact('delivery.envChanges', { ...shownSc(), object: r.id }))} · ${factSaid(fact('delivery.targets', { ...shownSc(), object: r.id }))}`} />
