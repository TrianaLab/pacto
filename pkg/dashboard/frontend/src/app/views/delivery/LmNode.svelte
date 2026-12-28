<script lang="ts">
  // R12-29 (RC32): every environment fact here reads the page's one Showing state (the address's show=)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  // lmNode(): one environment of an organization with no promotion order, its targets and changes (no order holds no
  // step, so no gate on one: a step's gates are drawn on a ladder's map, data/delivery.ts stepGates).
  import TokChip from './TokChip.svelte';
  import EnvDots from './EnvDots.svelte';
  import { mFHref, leadOf, type MapX } from './delivery.ts';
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
</script>

<section class="lm-n{r.source === 'inferred' ? ' inf' : ''}" data-env={r.id} aria-labelledby="lmn-{r.id}"><h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-{r.id}" data-envd={r.id} title={r.name} aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, false)}>{r.name}</button></h3><EnvDots {r} lead={leadOf(r, inN)} />{#if inN.length}<div class="lm-tks" role="group" aria-label="The changes in {r.name}">{#each inN as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{/if}<p class="lm-nf"><span class="lm-nc" {...figAttrs('delivery.targets', r.id)}><FactFig f={fact('delivery.targets', { ...shownSc(), object: r.id })} /></span>{#if attn.state !== 'loading' && (attn.state !== 'known' || attn.total)}<a class="lm-attn" href={mFHref('env:' + r.id)} data-attn={r.id} title="Open the Stages to look at in {r.name}"><span class="g g-warn" aria-hidden="true">▲</span><FactFig f={attn} bare /> to look at</a>{/if}<button type="button" class="linkb" data-envd={r.id} data-why="1" aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, true)}>Why {r.name}?</button></p></section>
