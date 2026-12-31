<script lang="ts">
  // fig(): every page leads with a drawing. fig: the fact keys (space-separated) its drawing draws, at their home (Metrics'
  // charts): the divergence detector reads its numbers as those keys' figures there, and as numbers with no fact anywhere else.
  // A figure shows its question and at most one short line; a longer
  // answer and the reading key move behind one "Why?" disclosure. An answer given as a snippet says itself whether it is
  // long. A `why` line follows the answer inside the disclosure, after the
  // answer's paragraph.
  import type { Snippet } from 'svelte';
  // A figure drawn in isometric (#600 M15e) passes iso, or its focus() drawing offers one on a focused
  // entity page: the isometric stage then stands after the caption and the 2D body stays in the page, hidden.
  import { setContext } from 'svelte';
  import { joinParts } from '../../lib/format.ts';
  import { figShort } from './kit.ts';
  import IsoStage from '../iso/IsoStage.svelte';
  import Legend from './Legend.svelte';
  import type { Scene } from '../iso/geo.ts';
  export type FigIso = { label: string; build: (o: { far: boolean }) => Scene };
  type Props = { fig?: string; question: string | Snippet; answer?: string | Snippet; long?: boolean; children?: Snippet; aside?: Snippet; foot?: string | Snippet; cls?: string; key?: false | 'default'; why?: Snippet; iso?: FigIso | null };
  let { fig, question, answer, long, children, aside, foot, cls = '', key, why, iso = null }: Props = $props();
  let offered = $state<FigIso | null>(null);
  setContext('fig-iso', { offer: (x: FigIso) => { offered ??= x; } });
  const drawn = $derived(iso ?? offered);
  // an answer states the figure, never a bare "Yes." or "No." before it (W29 RC42): the question's own words carry it
  // R7-36: a bare "Yes." is no answer at all, and a separator left by an empty part ("consumers unknown · ") is cut
  const tidy = (s: string) => joinParts(s);
  const said = $derived(typeof answer === 'string' ? tidy(answer).replace(/^(?:Yes|No)[.,](?:\s+(?=\S)|\s*$)/, '') : answer);
  const isLong = $derived(!!said && (typeof said === 'string' ? !figShort(said) : !!long));
  // the reading key: the state marks, then the three line styles
  const FIG_KEY = [['g', 'err', '✕', 'a problem: something contradicts the contract'], ['g', 'warn', '▲', 'a warning'], ['g', 'unknown', '?', 'unknown: Pacto cannot see enough, never counted as fine'], ['g', 'ok', '✓', 'fine'], ['g', 'inferred', '◌', 'inferred: no contract yet'], ['ln', 'solid', '', 'declared and observed'], ['ln', 'dash', '', 'declared only or optional'], ['ln', 'dot', '', 'observed, not declared']] as const;
</script>

{#snippet text(s: string | Snippet)}{#if typeof s === 'string'}{tidy(s)}{:else}{@render s()}{/if}{/snippet}
<figure class="card fig2 {cls}" data-fig-home={fig || undefined}><figcaption><h2 class="fq">{@render text(question)}</h2>{#if said && !isLong}<span class="fa">{@render text(said)}</span>{/if}{#if isLong || key !== false || why}<details class="howto"><summary>How to read it</summary>{#if said && isLong}<p class="fa">{@render text(said)}</p>{/if}{#if why}{@render why()}{/if}{#if key !== false}<Legend cls="fig-key" aria="How to read the drawing" items={FIG_KEY} key={(x) => x[1]}>{#snippet sample(x)}{#if x[0] === 'g'}<span class="g g-{x[1]}">{x[2]}</span>{:else}<span class="ln {x[1]}" style="--bd:var(--c-edge)"></span>{/if}{/snippet}{#snippet label(x)}{x[3]}{/snippet}</Legend>{/if}</details>{/if}</figcaption>{#if drawn}<IsoStage cls="iso-fig" label={drawn.label} build={drawn.build} />{/if}<div class="fbody{aside ? ' has-aside' : ''}" hidden={!!drawn}><div class="fmain">{@render children?.()}</div>{#if aside}<aside class="faside">{@render aside()}</aside>{/if}</div>{#if foot}<p class="ffoot">{@render text(foot)}</p>{/if}</figure>
