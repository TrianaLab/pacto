<script lang="ts">
  // The mockup's fig(): every page leads with a drawing. A figure shows its question and at most one short line; a longer
  // answer and the reading key move behind one "Why?" disclosure. An answer given as a snippet says itself whether it is
  // long (the mockup counts its words). A `why` line follows the answer inside the disclosure, where the mockup's
  // wrappers insert one after the answer's paragraph.
  import type { Snippet } from 'svelte';
  // A figure the 3D mockup copy draws in isometric (#600 M15e) passes iso, or its focus() drawing offers one on a focused
  // entity page: the isometric stage then stands after the caption and the 2D body stays in the page, hidden.
  import { setContext } from 'svelte';
  import { figShort } from './kit.ts';
  import IsoStage from '../iso/IsoStage.svelte';
  import type { Scene } from '../iso/geo.ts';
  export type FigIso = { label: string; build: () => Scene };
  type Props = { question: string | Snippet; answer?: string | Snippet; long?: boolean; children: Snippet; aside?: Snippet; foot?: string | Snippet; cls?: string; key?: false | 'default'; why?: Snippet; iso?: FigIso | null; tour?: string };
  let { question, answer, long, children, aside, foot, cls = '', key, why, iso = null, tour }: Props = $props();
  let offered = $state<FigIso | null>(null);
  setContext('fig-iso', { offer: (x: FigIso) => { offered ??= x; } });
  const drawn = $derived(iso ?? offered);
  const isLong = $derived(!!answer && (typeof answer === 'string' ? !figShort(answer) : !!long));
</script>

{#snippet text(s: string | Snippet)}{#if typeof s === 'string'}{s}{:else}{@render s()}{/if}{/snippet}
<figure class="card fig2 {cls}" data-tour={tour}><figcaption><h2 class="fq">{@render text(question)}</h2>{#if answer && !isLong}<span class="fa">{@render text(answer)}</span>{/if}{#if isLong || key !== false || why}<details class="howto"><summary>Why?</summary>{#if answer && isLong}<p class="fa">{@render text(answer)}</p>{/if}{#if why}{@render why()}{/if}{#if key !== false}<ul><li><span class="g g-err">✕</span> a problem: something contradicts the contract</li><li><span class="g g-warn">▲</span> a warning</li><li><span class="g g-unknown">?</span> unknown: Pacto cannot see enough, never counted as fine</li><li><span class="g g-ok">✓</span> fine</li><li><span class="g g-inferred">◌</span> inferred: no contract yet</li><li><span class="ln solid" style="--bd:var(--c-edge)"></span> declared and observed · <span class="ln dash" style="--bd:var(--c-edge)"></span> declared only or optional · <span class="ln dot" style="--bd:var(--c-edge)"></span> observed, not declared</li></ul>{/if}</details>{/if}</figcaption>{#if drawn}<IsoStage cls="iso-fig" label={drawn.label} build={drawn.build} />{/if}<div class="fbody{aside ? ' has-aside' : ''}" hidden={!!drawn}><div class="fmain">{@render children()}</div>{#if aside}<aside class="faside">{@render aside()}</aside>{/if}</div>{#if foot}<p class="ffoot">{@render text(foot)}</p>{/if}</figure>
