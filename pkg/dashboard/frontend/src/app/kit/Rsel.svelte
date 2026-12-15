<script module lang="ts">
  // The handle that keeps focus across the re-render a keyboard commit causes.
  let RSEL_FOCUS: string | null = null;
</script>

<script lang="ts">
  // rselMount(): one range selector for every volume strip, a window with two grip handles, the outside
  // dimmed. Drag a handle to resize (snaps to buckets, shows the date while dragging), drag the window to pan,
  // double-click the strip resets. Keyboard: the handles are sliders; arrows move one bucket, Shift+arrows big buckets,
  // Home and End. Place it as the last child of the strip it selects on.
  import { onMount } from 'svelte';
  import { capture } from './kit.ts';
  type Props = {
    id: string; n: number; lo: number; hi: number; x0: (i: number) => number; x1: (i: number) => number; at: (f: number) => number;
    text: (i: number, side?: 'lo' | 'hi') => string; big: number; commit: (lo: number, hi: number) => void; reset: () => void;
  };
  let o: Props = $props();
  let lo = $state(0), hi = $state(0);
  $effect.pre(() => { lo = o.lo; hi = o.hi; });
  let R: HTMLDivElement;
  const H: Record<string, HTMLSpanElement> = {};
  let tt = $state<{ text: string; at: number } | null>(null);
  let drag: { kind: string; off: number; span: number; lo0: number; hi0: number } | null = null;
  let cls = $state('');
  const pct = (f: number) => `${(f * 100).toFixed(3)}%`;
  const a = $derived(o.x0(lo)), b = $derived(o.x1(hi));
  const tip = (side: string) => (tt = { text: side === 'win' ? `${o.text(lo, 'lo')} – ${o.text(hi, 'hi')}` : side === 'lo' ? o.text(lo, 'lo') : o.text(hi, 'hi'), at: side === 'win' ? (o.x0(lo) + o.x1(hi)) / 2 : side === 'lo' ? o.x0(lo) : o.x1(hi) });
  const frac = (e: PointerEvent) => { const r = R.getBoundingClientRect(); return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)); };
  const clampI = (i: number) => Math.max(0, Math.min(o.n - 1, i));
  function down(e: PointerEvent, kind: string) {
    e.preventDefault(); e.stopPropagation();
    drag = { kind, off: o.at(frac(e)) - lo, span: hi - lo, lo0: lo, hi0: hi };
    capture(R, e.pointerId); cls = `dragging ${kind === 'win' ? 'panning' : 'sizing'}`; tip(kind);
  }
  function move(e: PointerEvent) {
    if (!drag) return; const i = clampI(o.at(frac(e)));
    if (drag.kind === 'lo') lo = Math.min(i, hi); else if (drag.kind === 'hi') hi = Math.max(i, lo); else { lo = Math.max(0, Math.min(o.n - 1 - drag.span, i - drag.off)); hi = lo + drag.span; }
    tip(drag.kind);
  }
  function up() { if (!drag) return; const moved = lo !== drag.lo0 || hi !== drag.hi0; drag = null; cls = ''; tt = null; if (moved) o.commit(lo, hi); }
  function key(e: KeyboardEvent, side: 'lo' | 'hi') {
    const st = e.shiftKey ? o.big : 1; let v = side === 'lo' ? lo : hi;
    if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') v -= st; else if (e.key === 'ArrowRight' || e.key === 'ArrowUp') v += st; else if (e.key === 'Home') v = side === 'lo' ? 0 : lo; else if (e.key === 'End') v = side === 'hi' ? o.n - 1 : hi; else return;
    e.preventDefault(); v = clampI(v); if (side === 'lo') lo = Math.min(v, hi); else hi = Math.max(v, lo); RSEL_FOCUS = `${o.id}:${side}`; o.commit(lo, hi);
  }
  onMount(() => {
    const host = R.parentElement!; host.classList.add('rsel-host');
    const dbl = (e: MouseEvent) => { e.preventDefault(); o.reset(); };
    host.addEventListener('dblclick', dbl);
    if (RSEL_FOCUS === `${o.id}:lo` || RSEL_FOCUS === `${o.id}:hi`) { H[RSEL_FOCUS.split(':')[1]].focus({ preventScroll: true }); RSEL_FOCUS = null; }
    return () => host.removeEventListener('dblclick', dbl);
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="rsel {cls}" bind:this={R} onpointermove={move} onpointerup={up}><span class="rsel-dim l" style="inline-size: {pct(a)};"></span><span class="rsel-dim r" style="inset-inline-start: {pct(b)};"></span><!-- svelte-ignore a11y_no_static_element_interactions --><span class="rsel-win" title="Drag to move the range; double-click to reset" style="inset-inline-start: {pct(a)}; inline-size: max(6px, {pct(b - a)});" onpointerdown={(e) => down(e, 'win')}></span>{#each ['lo', 'hi'] as const as s (s)}<span class="rsel-h {s}" role="slider" tabindex="0" data-side={s} aria-label="{s === 'lo' ? 'Start' : 'End'} of the range" aria-valuemin="0" aria-valuemax={o.n - 1} style="inset-inline-start: {pct(s === 'lo' ? a : b)};" aria-valuenow={s === 'lo' ? lo : hi} aria-valuetext={o.text(s === 'lo' ? lo : hi, s)} bind:this={H[s]} onpointerdown={(e) => down(e, s)} onkeydown={(e) => key(e, s)}><i aria-hidden="true"></i></span>{/each}<span class="rsel-tt" hidden={!tt} style={tt ? `inset-inline-start: ${pct(tt.at)};` : undefined}>{tt?.text ?? ''}</span></div>
