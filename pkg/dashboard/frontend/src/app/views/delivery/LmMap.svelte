<script lang="ts">
  // lmMap() with a ladder order: the metro map in live mode. A station holds its targets as dots, the changes
  // verifying there and the changes parked at the gate into it. Each ladder's marker on a step sits on its own line and holds
  // that ladder's gates there (more than MT_GFIT fold into one "N gates" chip) and how many of its changes wait; a step shared
  // by several ladders also carries one step chip that mtPlace shows instead when their markers do not fit. Zoomed, the card
  // shows the environment or the ladder.
  import MetroCore from './MetroCore.svelte';
  import LmCard from './LmCard.svelte';
  import GateBtn from './GateBtn.svelte';
  import TokChip from './TokChip.svelte';
  import EnvDots from './EnvDots.svelte';
  import type { Snippet } from 'svelte';
  import { edgeGate, gatesOf, MT_GFIT, type MapX, type MFocus } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { checkCount, type CheckCount } from '../../data/verdict.ts';
  import type { Gate, Ladder, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, F, ongate, ontok }: { X: MapX; F: MFocus; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const idx = $derived(new Map(X.rungs.map((r, i) => [r.id, i])));
  const nodeT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'n');
  const parkT = (r: Rung) => X.toks.filter((t) => t.k === idx.get(r.id) && t.at === 'c');
  // the ladders that take the step a → b, its gates on one ladder, and the changes of that ladder waiting there (a change of
  // a ladder that does not take this step counts on the first one that does)
  const ownOf = (a: string, b: string) => X.ladders.filter((x) => x.path.some((y, i) => i && x.path[i - 1] === a && y === b));
  const gatesAt = (l: Ladder, a: string, b: string) => { const r = X.rungs[idx.get(b)!]; return r ? edgeGate(X, r, a, l) : []; };
  const waitAt = (l: Ladder, a: string, b: string) => { const own = ownOf(a, b); return X.toks.filter((t) => t.k === idx.get(b) && t.at === 'c' && t.from === a && (t.lad === l.id || (l.id === own[0]?.id && !own.some((o) => o.id === t.lad)))).length; };
  const midOf = (own: Ladder[]) => own[Math.floor((own.length - 1) / 2)];
  const estH = (r: Rung) => { const g = new Map<string, number>(); r.envs.forEach((e) => g.set(e.group, (g.get(e.group) || 0) + 1)); const rows = [...g.values()].sort((x, y) => y - x).slice(0, 4).reduce((n, c) => n + Math.ceil(c / 10), 0); return 80 + rows * 20 + (nodeT(r).length + parkT(r).length) * 50 + (gatesOf(X, r).length && !r.ups.length ? 34 : 0); };
</script>

{#snippet station(r: Rung)}{@const inN = nodeT(r)}{@const park = parkT(r)}{@const attn = r.envs.filter((e) => e.st === 'held' || e.st === 'unknown').length}{@const g0 = r.ups.length ? [] : gatesOf(X, r)}<h3 class="lm-nh"><button type="button" class="lm-nb mt-sb" id="lmn-{r.id}" data-mst={r.id} title={r.name}>{r.name}</button><span class="lm-nc">{plural(r.envs.length, 'target')}</span></h3>{#if g0.length}<span class="lm-gs">{#each g0 as g (g.type)}<GateBtn {g} {r} onopen={ongate} />{/each}</span>{/if}<EnvDots {r} toks={inN} />{#if inN.length}<div class="lm-tks">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}{#if park.length}<div class="lm-park" aria-label="At the gate into {r.name}">{#each park as t (t.id)}<TokChip {t} from onopen={ontok} />{/each}</div>{/if}{@const ok = X.passed?.[r.id] ?? 0}<p class="lm-nf">{#if ok}<span title="verified into {r.name} today"><span class="g g-ok" aria-hidden="true">✓</span>{ok} passed</span>{/if}{#if attn}<span><span class="g g-warn" aria-hidden="true">▲</span>{attn} {attn === 1 ? 'needs' : 'need'} a look</span>{/if}</p>{/snippet}
{#snippet wt(w: number)}{#if w}<span class="mt-wait" title="{plural(w, 'change')} waiting">⧗ {w}</span>{/if}{/snippet}
{#snippet fold(cc: CheckCount, r: Rung, body: Snippet, label = cc.text, w = 0)}<details class="mt-gfold"><summary data-checks={cc.text}>{label}<span class="visually-hidden">: {cc.said} into {r.name}{w ? `, ${plural(w, 'change')} waiting` : ''}</span></summary><div class="mt-gl">{@render body()}</div></details>{/snippet}
{#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{#if idx.has(b)}{@const r = X.rungs[idx.get(b)!]}{@const own = ownOf(a, b)}{@const gs = gatesAt(l, a, b)}{@const wait = waitAt(l, a, b)}
  {#snippet list()}{#each gs as g (g.type)}<GateBtn {g} {r} from={a} onopen={ongate} />{/each}{/snippet}
  {#snippet steplist()}{#each own as x (x.id)}<p class="mt-gll"><b>{x.name}</b>{#each gatesAt(x, a, b) as g (g.type)}<GateBtn {g} {r} from={a} onopen={ongate} />{/each}{@render wt(waitAt(x, a, b))}</p>{/each}{/snippet}
  {#if gs.length || wait}<div data-mseg={mseg} class="lm-port mt-mk l{k % 6}" data-edge="{a}>{b}" role="group" aria-label="{l.name}: {a} promotes to {r.name}" style={pos}>{#if gs.length > MT_GFIT}{@render fold(checkCount(gs), r, list)}{:else}{#each gs as g (g.type)}<GateBtn {g} {r} from={a} hideLabel onopen={ongate} />{/each}{/if}{@render wt(wait)}</div>{/if}
  <!-- the step chip, one per step: its gates' count in one small chip. hidden stays a static attribute, so only mtPlace shows it -->
  {#if first}{@const cc = checkCount(own.flatMap((x) => gatesAt(x, a, b)))}{@const tg = own.reduce((n, x) => n + gatesAt(x, a, b).length, 0)}{@const tw = own.reduce((n, x) => n + waitAt(x, a, b), 0)}{#if tg || tw}<div hidden data-sfold="{a}>{b}" data-mseg="{midOf(own).id}|{a}>{b}" class="lm-port mt-mk mt-sfold" data-edge="{a}>{b}" role="group" aria-label="{plural(own.length, 'ladder')}: {a} promotes to {r.name}" style={pos}>{@render fold(cc, r, steplist, tg ? cc.text : `⧗ ${tw}`, tw)}</div>{/if}{/if}
{/if}{/snippet}
{#snippet card(f: NonNullable<MFocus>)}<LmCard {X} F={f} {ongate} {ontok} />{/snippet}

<MetroCore G={{ rungs: X.rungs, lads: X.ladders }} {F} mode="live" root="All environments" top={12} gapY={46} {estH}
  stationCls={(r) => ` lm-n${r.source === 'inferred' ? ' inf' : ''}`} stationAttrs={(r) => ({ 'data-env': r.id, role: 'group', 'aria-labelledby': `lmn-${r.id}` })}
  {station} {marker} {card} legendMeta={(l) => plural(X.toks.filter((t) => t.lad === l.id).length, 'change')}
  listMeta={(r) => `${plural(nodeT(r).length + parkT(r).length, 'change')} · ${plural(r.envs.length, 'target')}`} />
