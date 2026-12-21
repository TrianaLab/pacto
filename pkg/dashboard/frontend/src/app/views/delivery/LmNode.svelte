<script lang="ts">
  // lmNode(): one environment of an organization with no promotion order, its gates, targets and changes.
  import GateBtn from './GateBtn.svelte';
  import TokChip from './TokChip.svelte';
  import EnvDots from './EnvDots.svelte';
  import { gatesOf, type MapX } from './delivery.ts';
  import { plural, q } from '../../kit/kit.ts';
  import type { Gate, Rung, Tok } from '../../data/api/delivery.ts';
  type Props = { r: Rung; k: number; X: MapX; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void; onenv: (id: string, why: boolean) => void };
  // cur: the environment the page has open (focus=env:<id>): its name and its Why say so (aria-current), as a second
  // press opens nothing new
  let { r, k, X, ongate, ontok, onenv }: Props = $props();
  const cur = $derived(q().get('focus') === 'env:' + r.id);
  const inN = $derived(X.toks.filter((t) => t.k === k && t.at === 'n'));
  const attn = $derived((r.envs || []).filter((e) => e.st === 'held' || e.st === 'unknown').length);
  const gates = $derived(gatesOf(X, r));
</script>

<section class="lm-n{r.source === 'inferred' ? ' inf' : ''}" data-env={r.id} aria-labelledby="lmn-{r.id}"><h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-{r.id}" data-envd={r.id} title={r.name} aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, false)}>{r.name}</button><span class="lm-nc">{plural(r.envs.length, 'target')}</span></h3>{#if gates.length}<span class="lm-gs">{#each gates as g (g.type)}<GateBtn {g} {r} onopen={ongate} />{/each}</span>{/if}<EnvDots {r} toks={inN} />{#if inN.length}<div class="lm-tks">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}<p class="lm-nf">{#if attn}<span><span class="g g-warn" aria-hidden="true">▲</span>{attn} off</span>{/if}<button type="button" class="linkb" data-envd={r.id} data-why="1" aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, true)}>Why {r.name}?</button></p></section>
