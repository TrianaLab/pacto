<script lang="ts">
  // The mockup's lmMap() with a ladder order: the metro map in live mode. A station holds its targets as dots, the changes
  // verifying there and the changes parked at the gate into it; a segment marker holds that step's gates, one per type,
  // and how many changes wait there. Zoomed, the card shows the environment or the ladder.
  import MetroCore from './MetroCore.svelte';
  import LmCard from './LmCard.svelte';
  import GateBtn from './GateBtn.svelte';
  import TokChip from './TokChip.svelte';
  import EnvDots from './EnvDots.svelte';
  import { edgeGate, gatesOf, type MapX, type MFocus } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import type { Gate, Ladder, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, F, ongate, ontok }: { X: MapX; F: MFocus; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const idx = $derived(new Map(X.rungs.map((r, i) => [r.id, i])));
  const nodeT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'n');
  const parkT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'c');
  const ladOf = (a: string, b: string) => X.ladders.find((x) => x.path.some((y, i) => i && x.path[i - 1] === a && y === b)) ?? null;
  const edgeGates = (a: string, b: string) => { const r = X.rungs[idx.get(b)!]; return r ? edgeGate(X, r, a, ladOf(a, b)) : []; };
  const waitAt = (a: string, b: string) => X.toks.filter((t) => t.k === idx.get(b) && t.at === 'c' && t.from === a).length;
  const estH = (r: Rung) => { const g = new Map<string, number>(); r.envs.forEach((e) => g.set(e.group, (g.get(e.group) || 0) + 1)); const rows = [...g.values()].sort((x, y) => y - x).slice(0, 4).reduce((n, c) => n + Math.ceil(c / 10), 0); return 80 + rows * 20 + (nodeT(r).length + parkT(r).length) * 50 + (gatesOf(X, r).length && !r.ups.length ? 34 : 0); };
  const markH = (a: string, b: string) => { const n = edgeGates(a, b).length + (waitAt(a, b) ? 1 : 0); return Math.ceil(Math.max(1, n) / (n > 1 ? 2 : 1)) * 28; };
</script>

{#snippet station(r: Rung)}{@const inN = nodeT(r)}{@const park = parkT(r)}{@const attn = r.envs.filter((e) => e.st === 'held' || e.st === 'unknown').length}{@const g0 = r.ups.length ? [] : gatesOf(X, r)}<h3 class="lm-nh"><button type="button" class="lm-nb mt-sb" id="lmn-{r.id}" data-mst={r.id}>{r.name}</button><span class="lm-nc">{plural(r.envs.length, 'target')}</span></h3>{#if g0.length}<span class="lm-gs">{#each g0 as g (g.type)}<GateBtn {g} {r} onopen={ongate} />{/each}</span>{/if}<EnvDots {r} toks={inN} />{#if inN.length}<div class="lm-tks">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}{#if park.length}<div class="lm-park" aria-label="At the gate into {r.name}">{#each park as t (t.id)}<TokChip {t} from onopen={ontok} />{/each}</div>{/if}{@const ok = X.passed?.[r.id] ?? 0}<p class="lm-nf">{#if ok}<span title="verified into {r.name} today"><span class="g g-ok" aria-hidden="true">✓</span>{ok} passed</span>{/if}{#if attn}<span><span class="g g-warn" aria-hidden="true">▲</span>{attn} need a look</span>{/if}</p>{/snippet}
{#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{#if first && idx.has(b)}{@const r = X.rungs[idx.get(b)!]}{@const wait = waitAt(a, b)}<div data-mseg={mseg} class="lm-port mt-mk l{k % 6}" data-edge="{a}>{b}" role="group" aria-label="{a} promotes to {r.name}" style={pos}>{#each edgeGates(a, b) as g (g.type)}<GateBtn {g} {r} from={a} hideLabel onopen={ongate} />{/each}{#if wait}<span class="mt-wait" title="{plural(wait, 'change')} waiting">⧗ {wait}</span>{/if}</div>{/if}{/snippet}
{#snippet card(f: NonNullable<MFocus>)}<LmCard {X} F={f} {ongate} {ontok} />{/snippet}

<MetroCore G={{ rungs: X.rungs, lads: X.ladders }} {F} mode="live" root="All environments" top={12} gapY={46} {estH} {markH}
  stationCls={(r) => ` lm-n${r.source === 'inferred' ? ' inf' : ''}`} stationAttrs={(r) => ({ 'data-env': r.id, role: 'group', 'aria-labelledby': `lmn-${r.id}` })}
  {station} {marker} {card} legendMeta={(l) => plural(X.toks.filter((t) => t.lad === l.id).length, 'change')}
  listMeta={(r) => `${plural(nodeT(r).length + parkT(r).length, 'change')} · ${plural(r.envs.length, 'target')}`} />
