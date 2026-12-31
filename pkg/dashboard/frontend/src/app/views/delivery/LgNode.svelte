<script lang="ts">
  // R12-29 (RC32): every environment fact here reads the page's one Showing state (the address's show=)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  // lgNode(): one environment of the layered graph. Each upstream step arrives as a port with its gates and
  // the changes moving along it or parked at it; inside, the targets as dots and the changes verifying there.
  import StepGates from './StepGates.svelte';
  import TokChip from './TokChip.svelte';
  import EnvDots from './EnvDots.svelte';
  import Gico from './Gico.svelte';
  import { mFHref, leadOf, type MapX } from './delivery.ts';
  import { stepGates, knownGates } from '../../data/delivery.ts';
  import { plural, q } from '../../kit/kit.ts';
  import type { Gate, Ladder, Rung, Tok } from '../../data/api/delivery.ts';
  type Props = { r: Rung; k: number; X: MapX; lad: Ladder | null; ladder: string; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void; onenv: (id: string, why: boolean) => void };
  // cur: the environment the page has open (focus=env:<id>): its name and its Why say so (aria-current), as a second
  // press opens nothing new
  let { r, k, X, lad, ladder, ongate, ontok, onenv }: Props = $props();
  const cur = $derived(q().get('focus') === 'env:' + r.id);
  const on = $derived(!lad || lad.path.includes(r.id));
  const inN = $derived(X.toks.filter((t) => t.k === k && t.at === 'n'));
  // the Stages to look at in this environment, served (pkg/facts environment.attention)
  const attn = $derived(fact('environment.attention', { object: r.name }));
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;
  const ports = $derived(r.ups.map((u) => {
    const onE = !lad || lad.path.some((x, i) => i && lad.path[i - 1] === u && x === r.id);
    const here = X.toks.filter((t) => t.k === k && t.at === 'c' && t.from === u);
    // (round 3, item 9) the step's gates are the served ladder.checks of the ladder that takes it (the one asked, else the
    // first that does)
    const on = lad && onE ? lad : X.ladders.find((l) => l.path.some((x, i) => i && l.path[i - 1] === u && x === r.id));
    return { u, onE, gates: on ? stepGates(on.name, u, r.id) : knownGates([]), mv: here.filter((t) => t.st === 'moving'), park: here.filter((t) => t.st !== 'moving') };
  }));
</script>

<section class="lm-n{r.source === 'inferred' ? ' inf' : ''}{on ? '' : ' dim'}" data-env={r.id} aria-labelledby="lmn-{r.id}">{#each ports as p (p.u)}<div class="lm-port{p.onE ? '' : ' dim'}" data-edge="{p.u}>{r.id}" role="group" aria-label="{nm(p.u)} promotes to {r.name}"><span class="lm-pf"><span class="lm-auto" aria-hidden="true"><Gico k="auto" /></span>from {nm(p.u)}</span><span class="lm-gs"><StepGates gs={p.gates} {r} from={p.u} onopen={ongate} /></span>{#if p.mv.length}<span class="lm-lane">{#each p.mv as t (t.id)}<TokChip {t} {ladder} onopen={ontok} />{/each}</span>{/if}{#if p.park.length}<div class="lm-park">{#each p.park as t (t.id)}<TokChip {t} {ladder} onopen={ontok} />{/each}</div>{/if}</div>{/each}<h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-{r.id}" data-envd={r.id} title={r.name} aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, false)}>{r.name}</button></h3><EnvDots {r} lead={leadOf(r, inN)} />{#if inN.length}<div class="lm-tks" role="group" aria-label="The changes in {r.name}">{#each inN as t (t.id)}<TokChip {t} {ladder} onopen={ontok} />{/each}</div>{/if}<p class="lm-nf"><span class="lm-nc" {...figAttrs('delivery.targets', r.id)}><FactFig f={fact('delivery.targets', { ...shownSc(), object: r.id })} /></span>{#if attn.state !== 'loading' && (attn.state !== 'known' || attn.total)}<a class="lm-attn" href={mFHref('env:' + r.id)} data-attn={r.id} title="Open the Stages to look at in {r.name}"><span class="g g-warn" aria-hidden="true">▲</span><FactFig f={attn} bare /> to look at</a>{/if}<button type="button" class="linkb" data-envd={r.id} data-why="1" aria-current={cur ? 'true' : undefined} onclick={() => onenv(r.id, true)}>Why {r.name}?</button></p></section>
