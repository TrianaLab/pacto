<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  // lmNode(): one environment of an organization with no promotion order, its gates, targets and changes.
  import StepGates from './StepGates.svelte';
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
  // the Stages to look at in this environment, served (pkg/facts environment.attention)
  const attn = $derived(fact('environment.attention', { object: r.name }));
  const gates = $derived(gatesOf(X, r));
</script>

<section class="lm-n{r.source === 'inferred' ? ' inf' : ''}" data-env={r.id} aria-labelledby="lmn-{r.id}"><h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-{r.id}" data-envd={r.id} title={r.name} aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, false)}>{r.name}</button><span class="lm-nc" {...figAttrs('delivery.targets', r.id)}><FactFig f={fact('delivery.targets', { object: r.id })} /></span></h3>{#if gates.length}<span class="lm-gs"><StepGates gs={gates} {r} onopen={ongate} /></span>{/if}<EnvDots {r} toks={inN} />{#if inN.length}<div class="lm-tks">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}<p class="lm-nf">{#if attn?.total}<span><span class="g g-warn" aria-hidden="true">▲</span><FactFig f={attn} bare /> off</span>{/if}<button type="button" class="linkb" data-envd={r.id} data-why="1" aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, true)}>Why {r.name}?</button></p></section>
