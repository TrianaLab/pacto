<script lang="ts">
  // The mockup's lgMap() and lgDraw(): the environments as a layered flow graph, one column per depth in promotion order,
  // shared environments drawn once; the arrows between them are drawn after layout, from each upstream to its port.
  import LgNode from './LgNode.svelte';
  import { lgCols, type MapX } from './delivery.ts';
  import type { Gate, Ladder, Rung, Tok } from '../../data/api/delivery.ts';
  type Props = { X: MapX; lad: Ladder | null; ladder: string; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void; onenv: (id: string, why: boolean) => void };
  let { X, lad, ladder, ongate, ontok, onenv }: Props = $props();
  const cols = $derived(lgCols(X.rungs));
  let wrap: HTMLDivElement;
  let size = $state({ w: 0, h: 0 });
  let edges = $state<{ d: string; edge: string; dim: boolean }[]>([]);

  function lgDraw() {
    if (!wrap) return;
    const R = wrap.getBoundingClientRect();
    const vert = getComputedStyle(wrap.querySelector('.lg-flow')!).flexDirection === 'column';
    lineUp(vert);
    const out: typeof edges = [];
    for (const port of wrap.querySelectorAll<HTMLElement>('.lm-port[data-edge]')) {
      const [u] = port.dataset.edge!.split('>');
      const n = wrap.querySelector(`[data-env="${CSS.escape(u)}"]`); if (!n) continue;
      const a = n.getBoundingClientRect(), b = port.getBoundingClientRect();
      let d: string;
      if (!vert) { const x1 = a.right - R.left, y1 = a.top - R.top + 20, x2 = b.left - R.left - 2, y2 = b.top - R.top + 14, dx = Math.max(24, (x2 - x1) / 2); d = `M${x1},${y1} C${x1 + dx},${y1} ${x2 - dx},${y2} ${x2},${y2}`; }
      else { const x1 = a.left - R.left + 22, y1 = a.bottom - R.top, x2 = b.left - R.left + 22, y2 = b.top - R.top - 2, dy = Math.max(16, (y2 - y1) / 2); d = `M${x1},${y1} C${x1},${y1 + dy} ${x2},${y2 - dy} ${x2},${y2}`; }
      out.push({ d, edge: port.dataset.edge!, dim: port.classList.contains('dim') });
    }
    size = { w: Math.floor(R.width), h: Math.floor(R.height) };
    edges = out;
  }
  // stacked, a column's environments wrap into rows: side-by-side environments line their names up under ports of
  // different heights (each name drops by what its row's tallest ports take more than its own)
  function lineUp(vert: boolean) {
    for (const col of wrap.querySelectorAll('.lg-col')) {
      const hs = [...col.querySelectorAll<HTMLElement>(':scope > .lm-n > .lm-nh')];
      for (const h of hs) h.style.marginTop = '';
      if (!vert) continue;
      const rows = new Map<number, HTMLElement[]>(); // by the card's top: the cards of one wrapped row
      for (const h of hs) { const k = Math.round(h.parentElement!.offsetTop); rows.set(k, [...(rows.get(k) ?? []), h]); }
      for (const row of rows.values()) { const top = Math.max(...row.map((h) => h.offsetTop)); for (const h of row) if (h.offsetTop < top) h.style.marginTop = `${top - h.offsetTop}px`; }
    }
  }
  // redraw after every layout change: a new answer, a filter, a resize
  $effect(() => { void X; void lad; requestAnimationFrame(lgDraw); });
  $effect(() => { let t = 0; const on = () => { clearTimeout(t); t = window.setTimeout(lgDraw, 80); }; addEventListener('resize', on); return () => { clearTimeout(t); removeEventListener('resize', on); }; });
</script>

<div class="lg-wrap" bind:this={wrap}><div class="lg-flow" data-n={cols.length}>{#each cols as c, ci (ci)}<div class="lg-col">{#each c as i (X.rungs[i].id)}<LgNode r={X.rungs[i]} k={i} {X} {lad} {ladder} {ongate} {ontok} {onenv} />{/each}</div>{/each}</div><svg class="lg-svg" aria-hidden="true" focusable="false" width={size.w} height={size.h} viewBox="0 0 {size.w} {size.h}"><defs><marker id="lg-ah" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="currentColor"/></marker></defs>{#each edges as e (e.edge)}<path d={e.d} class="lg-e{e.dim ? ' dim' : ''}" data-edge={e.edge} marker-end="url(#lg-ah)"/>{/each}</svg></div>
