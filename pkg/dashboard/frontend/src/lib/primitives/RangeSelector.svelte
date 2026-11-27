<script lang="ts">
  // The time selection over a volume strip (#600 P22b, amendment 26i addendum): two
  // visible handles, the strip dimmed outside the window, the window itself draggable,
  // date labels while a handle moves or has focus, every position snapped to a bucket
  // edge, double-click resets. The handles are keyboard sliders (arrows one bucket,
  // Page keys a tenth, Home and End). onchange gets the bucket edges, or null for the
  // whole strip, which a TimeRange writes to the URL as a custom range.
  import type { Snippet } from 'svelte';
  import { formatDateTime } from '../dateFormat.ts';

  interface Props {
    /** Bucket edges in ms, oldest first: n buckets have n + 1 edges. */
    edges: number[];
    from?: number;
    to?: number;
    onchange?: (range: { from: number; to: number } | null) => void;
    label?: string;
    children?: Snippet;
  }
  let { edges, from = undefined, to = undefined, onchange, label = 'Time window', children }: Props = $props();

  const n = $derived(Math.max(edges.length - 1, 0));
  const nearest = (t: number) => edges.reduce((best, e, i) => (Math.abs(e - t) < Math.abs(edges[best] - t) ? i : best), 0);
  type Drag = { kind: 'a' | 'b' | 'win'; a: number; b: number; i0: number; a0: number; b0: number };
  let drag = $state<Drag | null>(null);
  let focused = $state<'a' | 'b' | null>(null);
  let root: HTMLElement | undefined = $state();
  const a = $derived(drag ? drag.a : from === undefined ? 0 : nearest(from));
  const b = $derived(drag ? drag.b : to === undefined ? n : Math.max(nearest(to), a + 1));
  const pct = (i: number) => (n ? (i / n) * 100 : 0);
  const when = (i: number) => formatDateTime(new Date(edges[i]).toISOString());

  // ponytail: left-to-right only; a right-to-left strip would mirror idxAt.
  function idxAt(x: number): number {
    const r = root!.getBoundingClientRect();
    return Math.min(n, Math.max(0, Math.round(((x - r.left) / (r.width || 1)) * n)));
  }
  function commit(na: number, nb: number) {
    onchange?.(na === 0 && nb === n ? null : { from: edges[na], to: edges[nb] });
  }
  function start(kind: Drag['kind'], e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
    drag = { kind, a, b, i0: idxAt(e.clientX), a0: a, b0: b };
  }
  function move(e: PointerEvent) {
    if (!drag) return;
    const i = idxAt(e.clientX);
    if (drag.kind === 'a') drag.a = Math.min(i, drag.b - 1);
    else if (drag.kind === 'b') drag.b = Math.max(i, drag.a + 1);
    else {
      const d = Math.min(Math.max(i - drag.i0, -drag.a0), n - drag.b0);
      drag.a = drag.a0 + d;
      drag.b = drag.b0 + d;
    }
  }
  function end() {
    if (!drag) return;
    const { a: na, b: nb, a0, b0 } = drag;
    drag = null;
    if (na !== a0 || nb !== b0) commit(na, nb);
  }
  function key(side: 'a' | 'b', e: KeyboardEvent) {
    const page = Math.max(1, Math.round(n / 10));
    const cur = side === 'a' ? a : b;
    const to: Record<string, number> = {
      ArrowLeft: cur - 1, ArrowDown: cur - 1, ArrowRight: cur + 1, ArrowUp: cur + 1,
      PageDown: cur - page, PageUp: cur + page, Home: side === 'a' ? 0 : a + 1, End: side === 'a' ? b - 1 : n,
    };
    if (!(e.key in to)) return;
    e.preventDefault();
    const v = side === 'a' ? Math.min(Math.max(to[e.key], 0), b - 1) : Math.max(Math.min(to[e.key], n), a + 1);
    if (v !== cur) commit(side === 'a' ? v : a, side === 'b' ? v : b);
  }
</script>

<div class="rs" bind:this={root} data-range-selector ondblclick={() => onchange?.(null)} role="group" aria-label={label}>
  {@render children?.()}
  {#if n > 0}
    <div class="rs-dim" style:inset-inline-start="0" style:inline-size={`${pct(a)}%`}></div>
    <div class="rs-dim" style:inset-inline-start={`${pct(b)}%`} style:inset-inline-end="0"></div>
    <div class="rs-win" class:rs-dragging={drag?.kind === 'win'} style:inset-inline-start={`${pct(a)}%`} style:inline-size={`${pct(b) - pct(a)}%`}
      onpointerdown={(e) => start('win', e)} onpointermove={move} onpointerup={end} onpointercancel={end} aria-hidden="true"></div>
    {#each [['a', a, 'start'], ['b', b, 'end']] as const as [side, i, word] (side)}
      <div class="rs-handle" role="slider" tabindex="0" aria-label={`${label} ${word}`} aria-orientation="horizontal"
        aria-valuemin={side === 'a' ? 0 : a + 1} aria-valuemax={side === 'a' ? b - 1 : n} aria-valuenow={i} aria-valuetext={when(i)}
        data-handle={side} style:inset-inline-start={`${pct(i)}%`}
        onpointerdown={(e) => start(side, e)} onpointermove={move} onpointerup={end} onpointercancel={end}
        onkeydown={(e) => key(side, e)} onfocus={() => (focused = side)} onblur={() => (focused = null)}>
        {#if drag || focused === side}<span class="rs-label">{when(i)}</span>{/if}
      </div>
    {/each}
  {/if}
</div>

<style>
  .rs { position: relative; touch-action: none; user-select: none; }
  .rs-dim { position: absolute; inset-block: 0; background: var(--c-bg); opacity: 0.6; pointer-events: none; }
  .rs-win { position: absolute; inset-block: 0; border-block: 1px solid var(--c-accent-border); cursor: grab; }
  .rs-win.rs-dragging { cursor: grabbing; }
  .rs-handle {
    position: absolute; inset-block: 0; inline-size: 1.5rem; translate: -50% 0;
    display: flex; justify-content: center; cursor: ew-resize;
  }
  .rs-handle::before { content: ''; inline-size: 4px; block-size: 100%; border-radius: var(--radius-pill); background: var(--c-accent); }
  .rs-handle:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; border-radius: var(--radius-xs); }
  .rs-label {
    position: absolute; inset-block-end: calc(100% + var(--sp-1)); inset-inline-start: 50%; translate: -50% 0;
    padding: var(--sp-1) var(--sp-2); border-radius: var(--radius-xs); white-space: nowrap;
    background: var(--c-surface-raised); color: var(--c-text); font-size: var(--text-xs); box-shadow: var(--shadow-md);
  }
</style>
