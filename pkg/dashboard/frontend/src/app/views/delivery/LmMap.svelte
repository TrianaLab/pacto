<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { rungFigs, waitingAt, waitingOnStep } from '../../data/delivery.ts';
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
  import { edgeGate, gatesOf, stationHeight, stepFact, stepObject, segObject, MT_GFIT, type MapX, type MFocus } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import type { Fact } from '../../data/fact.svelte.ts';
  import type { Gate, Ladder, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, F, ongate, ontok }: { X: MapX; F: MFocus; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const idx = $derived(new Map(X.rungs.map((r, i) => [r.id, i])));
  const nodeT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'n');
  const parkT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'c');
  // the ladders that take the step a → b, its gates on one ladder, and the changes of that ladder waiting there (a change of
  // a ladder that does not take this step counts on the first one that does)
  const ownOf = (a: string, b: string) => X.ladders.filter((x) => x.path.some((y, i) => i && x.path[i - 1] === a && y === b));
  const gatesAt = (l: Ladder, a: string, b: string) => { const r = X.rungs[idx.get(b)!]; return r ? edgeGate(X, r, a, l) : []; };
  const waitAt = (l: Ladder, a: string, b: string) => waitingAt(X.toks, idx.get(b), ownOf(a, b), l.id, a);
  const midOf = (own: Ladder[]) => own[Math.floor((own.length - 1) / 2)];
  const estH = (r: Rung) => stationHeight(r, nodeT(r).length + parkT(r).length, gatesOf(X, r).length > 0);
</script>

{#snippet station(r: Rung)}{@const inN = nodeT(r)}{@const park = parkT(r)}{@const rf = rungFigs(r)}{@const attn = rf.attention}{@const g0 = r.ups.length ? [] : gatesOf(X, r)}<h3 class="lm-nh"><button type="button" class="lm-nb mt-sb" id="lmn-{r.id}" data-mst={r.id} title={r.name}>{r.name}</button><span class="lm-nc" {...figAttrs('delivery.targets', r.id)}><FactFig f={fact('delivery.targets', { object: r.id })} /></span></h3>{#if g0.length}<StepGates gs={g0} {r} onopen={ongate} />{/if}<EnvDots {r} toks={inN} />{#if inN.length}<div class="lm-tks">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}{#if park.length}<div class="lm-park" aria-label="At the gate into {r.name}">{#each park as t (t.id)}<TokChip {t} from onopen={ontok} />{/each}</div>{/if}{@const ok = X.passed?.[r.id] ?? 0}<p class="lm-nf">{#if ok}<span title="verified into {r.name} today"><span class="g g-ok" aria-hidden="true">✓</span>{ok} passed</span>{/if}{#if attn}<span><span class="g g-warn" aria-hidden="true">▲</span>{attn} to look at</span>{/if}</p>{/snippet}
{#snippet wt(w: number)}{#if w}<span class="mt-wait" title="{plural(w, 'change')} waiting">⧗ {w}</span>{/if}{/snippet}
<!-- a step's fold: its figure is the served step.gates (or step.allGates over every ladder that takes the step), never a count of its chips -->
{#snippet fold(f: Fact | null, r: Rung, body: Snippet, label = '', w = 0)}<details class="mt-gfold"><summary data-checks={f?.known ? String(f.total) : undefined}>{#if label}{label}{:else}<FactFig {f} bare />{/if}<span class="visually-hidden">: <FactFig {f} /> into {r.name}{w ? `, ${plural(w, 'change')} waiting` : ''}</span></summary><div class="mt-gl">{@render body()}</div></details>{/snippet}
{#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{#if idx.has(b)}{@const r = X.rungs[idx.get(b)!]}{@const own = ownOf(a, b)}{@const gs = gatesAt(l, a, b)}{@const wait = waitAt(l, a, b)}
  {#snippet list()}<StepGates {gs} {r} from={a} step={stepObject(l, a, b, X.rungs)} onopen={ongate} />{/snippet}
  {#snippet steplist()}{#each own as x (x.id)}<p class="mt-gll"><b>{x.name}</b><StepGates gs={gatesAt(x, a, b)} {r} from={a} step={stepObject(x, a, b, X.rungs)} onopen={ongate} />{@render wt(waitAt(x, a, b))}</p>{/each}{/snippet}
  {#if gs.length || wait}<div data-mseg={mseg} class="lm-port mt-mk l{k % 6}" data-edge="{a}>{b}" role="group" aria-label="{l.name}: {a} promotes to {r.name}" style={pos}>{#if gs.length > MT_GFIT}{@render fold(stepFact(l, a, b, X.rungs), r, list)}{:else}<StepGates {gs} {r} from={a} step={stepObject(l, a, b, X.rungs)} hideLabel onopen={ongate} />{/if}{@render wt(wait)}</div>{/if}
  <!-- the step chip, one per step: its gates' count in one small chip. hidden stays a static attribute, so only mtPlace shows it -->
  {#if first}{@const sf = fact('step.allGates', { object: segObject(a, b, X.rungs) })}{@const tg = own.some((x) => gatesAt(x, a, b).length > 0)}{@const tw = waitingOnStep(X.toks, idx.get(b), a)}{#if tg || tw}<div hidden data-sfold="{a}>{b}" data-mseg="{midOf(own).id}|{a}>{b}" class="lm-port mt-mk mt-sfold" data-edge="{a}>{b}" role="group" aria-label="{factSaid(fact('step.ladders', { object: `${a}>${b}` }))}: {a} promotes to {r.name}" style={pos}>{@render fold(sf, r, steplist, tg ? '' : `⧗ ${tw}`, tw)}</div>{/if}{/if}
{/if}{/snippet}
{#snippet card(f: NonNullable<MFocus>)}<LmCard {X} F={f} {ongate} {ontok} />{/snippet}

<MetroCore G={{ rungs: X.rungs, lads: X.ladders }} {F} mode="live" root="All environments" top={12} gapY={46} {estH}
  stationCls={(r) => ` lm-n${r.source === 'inferred' ? ' inf' : ''}`} stationAttrs={(r) => ({ 'data-env': r.id, role: 'group', 'aria-labelledby': `lmn-${r.id}` })}
  {station} {marker} {card} legendMeta={(l) => (X.toks.some((t) => t.lad === l.id) ? 'changes on it' : 'no change on it')}
  listMeta={(r) => `${factSaid(fact('delivery.envChanges', { object: r.id }))} · ${factSaid(fact('delivery.targets', { object: r.id }))}`} />
