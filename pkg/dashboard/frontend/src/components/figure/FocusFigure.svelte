<script>
  // FocusFigure (#600 Decision 17): one entity in its context, the renderer every detail
  // page and every drill level shares. What points at the subject sits left, what it
  // points at sits right, at most six a side plus "N more in the table view" (Miller).
  // Marks are the shared Node and Glyph; every word is HTML (C1), every label keeps its
  // full text in its title, and the wires are the shared Wire, redrawn on resize. A
  // problem glyph is its own target, at least 24 by 24, whose accessible name starts
  // with the glyph it shows ("✕ billing-gateway range ^1.8 excludes 2.7.16: explain
  // cause"). The question heads it; the figcaption answers in words (summary) and holds
  // the key (HowToRead), so the figure is complete without the drawing. Below 560px the
  // sides stack above and below the subject and the wires give way to the order.
  import { onMount, onDestroy, tick } from 'svelte';
  import { plainIds } from '../../lib/format.ts';
  import { widthClass } from '../../lib/figure.ts';
  import { wirePaths } from '../../lib/figureLayout.ts';
  import { formatCount } from '../../lib/format.ts';
  import Node from './Node.svelte';
  import Glyph from './Glyph.svelte';
  import Wire from './Wire.svelte';
  import HowToRead from '../HowToRead.svelte';
  import ProblemGlyph from '../ProblemGlyph.svelte';
  import { STATE_GLYPH as GLYPH } from '../../lib/status.ts';

  /** @typedef {'ok' | 'warn' | 'err' | 'unknown' | 'neutral' | 'accent'} Tone */
  /** @typedef {{ label: string, sub?: string, tone?: Tone, href?: string, ent?: string, edge?: { label?: string, style?: import('../../lib/figure.ts').WireStyle, tone?: Tone }, problem?: { reason: string, href: string } }} FocusNode */
  /** @typedef {{ title: string, nodes: FocusNode[], total?: number, moreHref?: string, moreWords?: string }} FocusSide */
  /** @type {{ id: string, question: string, summary: string, key: import('svelte').ComponentProps<typeof HowToRead>['items'], center: { label: string, sub?: string, tone?: Tone, kind?: keyof typeof import('../../lib/figure.ts').KIND_GLYPH, ent?: string }, left?: FocusSide | null, right?: FocusSide | null, moreHref?: string, testid?: string }} */
  let { id, question, summary, key, center, left = null, right = null, moreHref = '', testid = undefined } = $props();

  const CAP = 6;
  const NODE_GLYPH = { ok: 'ok', warn: 'warn', err: 'err', unknown: 'unknown' };
  const figTone = (/** @type {Tone | undefined} */ t) => (t === 'unknown' || !t ? 'neutral' : t);

  /** @param {FocusSide | null} s */
  const side = (s) => {
    const nodes = s?.nodes ?? [];
    const shown = nodes.slice(0, CAP);
    return { title: s?.title ?? '', shown, more: Math.max(0, (s?.total ?? nodes.length) - shown.length), total: s?.total ?? nodes.length,
      moreHref: s?.moreHref ?? moreHref, moreWords: s?.moreWords ?? 'more in the table view' };
  };
  const L = $derived(side(left));
  const R = $derived(side(right));
  const wires = $derived([
    ...L.shown.map((n, i) => ({ id: `l${i}`, from: `${id}-l${i}`, to: `${id}-c`, fs: 'r', ts: 'l', style: n.edge?.style ?? 'obs', tone: figTone(n.edge?.tone), head: true, when: ['wide', 'mid'] })),
    ...R.shown.map((n, i) => ({ id: `r${i}`, from: `${id}-c`, to: `${id}-r${i}`, fs: 'r', ts: 'l', style: n.edge?.style ?? 'obs', tone: figTone(n.edge?.tone), head: true, when: ['wide', 'mid'] })),
  ]);

  /** @type {HTMLElement} */ let stage;
  let paths = $state(/** @type {import('../../lib/figureLayout.ts').DrawnWire[]} */ ([]));
  /** @type {ResizeObserver | undefined} */ let ro;
  async function layout() {
    await tick();
    if (stage?.isConnected) paths = wirePaths(stage, /** @type {any} */ (wires), widthClass(stage.clientWidth));
  }
  $effect(() => { void wires; layout(); });
  onMount(() => {
    if (typeof ResizeObserver !== 'undefined') { ro = new ResizeObserver(() => layout()); ro.observe(stage); }
  });
  onDestroy(() => ro?.disconnect());
</script>

{#snippet node(/** @type {FocusNode} */ n, /** @type {string} */ a)}
  <div class="ff-n" data-a={a} data-ent={n.ent || undefined}>
    <Node tone={figTone(n.tone)} hatch={n.tone === 'unknown'} glyph={n.tone ? NODE_GLYPH[n.tone] ?? '' : ''} />
    <span class="ff-words">
      {#if n.href}<a class="ff-l" href={n.href} title={n.label}><bdi>{plainIds(n.label)}</bdi></a>{:else}<span class="ff-l" title={n.label}><bdi>{plainIds(n.label)}</bdi></span>{/if}
      {#if n.sub}<span class="ff-s t-meta" title={n.sub}>{plainIds(n.sub)}</span>{/if}
      {#if n.edge?.label}<span class="ff-s t-meta" title={n.edge.label}>{plainIds(n.edge.label)}</span>{/if}
    </span>
    {#if n.problem && n.tone && n.tone in GLYPH}<ProblemGlyph state={n.tone} subject={n.label} reason={n.problem.reason} href={n.problem.href} />{/if}
  </div>
{/snippet}

{#snippet column(/** @type {ReturnType<typeof side>} */ s, /** @type {string} */ p)}
  <div class="ff-side ff-side-{p}">
    {#if s.title}<p class="ff-title t-label">{s.title} <span class="t-meta" data-nofilter>{s.more ? `${formatCount(s.shown.length)} of ${formatCount(s.total)} shown` : formatCount(s.total)}</span></p>{/if}
    <ul class="ff-list">
      {#each s.shown as n, i (i)}<li>{@render node(n, `${id}-${p}${i}`)}</li>{/each}
      {#if s.more}
        <li class="ff-more t-meta">{#if s.moreHref}<a href={s.moreHref}>{formatCount(s.more)} {s.moreWords}</a>{:else}<span data-nofilter>{formatCount(s.more)} {s.moreWords}</span>{/if}</li>
      {/if}
    </ul>
  </div>
{/snippet}

<figure class="fig ff" id="fig-{id}" data-fig data-live data-testid={testid} aria-labelledby="fig-{id}-q">
  <div class="fig-head"><h2 class="fig-q" id="fig-{id}-q">{question}</h2></div>
  <div class="fig-stage ff-stage" bind:this={stage}>
    <svg class="fig-wires" aria-hidden="true" focusable="false"><g>{#each paths as p (p.id)}<Wire w={p} />{/each}</g></svg>
    {#if L.shown.length || L.title}{@render column(L, 'l')}{/if}
    <div class="ff-c" data-a="{id}-c" data-ent={center.ent || undefined}>
      {#if center.kind}<Glyph kind={center.kind} size="md" />{/if}
      <span class="ff-words">
        <span class="ff-cl" title={center.label}>{#if center.tone && center.tone in GLYPH}<span class="t-{center.tone}" aria-hidden="true">{GLYPH[/** @type {keyof GLYPH} */ (center.tone)]} </span>{/if}<bdi>{center.label}</bdi></span>
        {#if center.sub}<span class="ff-s t-meta" title={center.sub}>{center.sub}</span>{/if}
      </span>
    </div>
    {#if R.shown.length || R.title}{@render column(R, 'r')}{/if}
  </div>
  <figcaption>
    <p class="ff-sum">{summary}</p>
    <HowToRead items={key} />
  </figcaption>
</figure>

<style>
  .ff-stage { display: grid; grid-template-columns: minmax(0, 1fr) minmax(10rem, 0.9fr) minmax(0, 1fr); grid-template-areas: 'l c r'; gap: var(--sp-4) clamp(2rem, 8cqi, 6rem); align-items: center; }
  .ff-side-l { grid-area: l; }
  .ff-side-r { grid-area: r; }
  .ff-c { grid-area: c; }
  .ff-side { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .ff-title { margin: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-2); align-items: baseline; }
  .ff-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .ff-n, .ff-c { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; padding: var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); }
  .ff-c { padding: var(--sp-3); border: 2px solid var(--c-accent); background: var(--c-surface-raised); }
  .ff-words { display: flex; flex-direction: column; min-width: 0; flex: 1 1 auto; }
  .ff-n .ff-l, .ff-cl, .ff-s { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ff-n .ff-l { font-weight: 600; }
  .ff-cl > span { color: var(--tone, var(--c-text-3)); }
  .ff-cl { font-weight: 700; }
  /* The ellipsis sits on the name itself, so its box ends where the words are cut. */
  .ff-l bdi { display: block; min-inline-size: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ff-cl bdi { display: inline-block; max-inline-size: calc(100% - 1.5em); vertical-align: bottom; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ff-more { padding-inline-start: var(--sp-2); }
  .ff-sum { margin: 0 0 var(--sp-2); }
  @container fig (max-width: 559.98px) {
    .ff-stage { grid-template-columns: minmax(0, 1fr); grid-template-areas: 'l' 'c' 'r'; }
  }
</style>
