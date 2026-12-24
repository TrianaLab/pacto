<script lang="ts">
  // lineChart(): percent (or hour) series on one axis with a crosshair and a tip per bucket. A bucket the server has
  // no figure for is a gap in the line, never a 0.
  // end (R10-02, RC13): the series' figure over the whole window, the tile's own value; given, the end label says it, so the
  // label beside the line and the tile above it never read two numbers (3.4 h on the tile, 3.7 h at the line's end)
  type Series = { name: string; col: string; dash?: boolean; pts: (number | null)[]; end?: number | null };
  let { series, labels, id = 'lc', yfmt = (v: number) => v + '%' }: { series: Series[]; labels: string[]; id?: string; yfmt?: (v: number) => string } = $props();
  // the chart draws at its cell's width, so its text stays 11px whatever the screen (never scaled up or down)
  let cw = $state(640);
  const W = $derived(Math.max(320, Math.round(cw))), H = 220, L = 40, B = 26;
  // the right margin holds each series' end label ("<name> <last value>", 12px), so it never runs past the chart into the
  // next figure (label-occlusion, #/metrics at 1280 and 1440); when the names would take over half the width, the label
  // keeps the value alone and the figure's question or legend names the line
  // ponytail: 7px a character over-reads a 12px sans; measure the text if a wide-glyph name ever overflows
  const endVal = (s: Series) => { if (s.end != null) return yfmt(s.end); const k = lastOf(s); return k < 0 ? '' : yfmt(s.pts[k] as number); };
  const room = (f: (s: Series) => string) => 16 + 7 * Math.max(0, ...series.map((s) => f(s).length));
  const named = $derived(room((s) => `${s.name} ${endVal(s)}`) <= W / 2);
  const endText = (s: Series) => (named ? `${s.name} ${endVal(s)}` : endVal(s));
  const R = $derived(Math.max(120, room(endText)));
  const all = $derived(series.flatMap((s) => s.pts.filter((p): p is number => p != null)));
  // a percent series tops out at 100; any other (hours) takes its ceiling from the data, its gridlines a round step apart
  const pct = $derived(yfmt(1).endsWith('%'));
  const step = $derived(pct ? 10 : Math.max(10, Math.ceil((Math.max(...all, 0) - Math.min(...all, 0)) / 60) * 10));
  const lo = $derived(Math.max(0, Math.floor((Math.min(...all) - 5) / step) * step));
  const hi = $derived(pct ? Math.min(100, Math.ceil((Math.max(...all) + 3) / 10) * 10) : Math.ceil((Math.max(...all) + step / 3) / step) * step);
  const x = (i: number) => L + (i * (W - L - R)) / Math.max(1, labels.length - 1);
  // an axis label every few buckets, at least 64px apart and never crowding the last one, so a narrow chart never overlaps them
  const every = $derived(Math.max(3, Math.ceil(64 / Math.max(1, (W - L - R) / Math.max(1, labels.length - 1)))));
  const tickAt = (i: number) => { const n = labels.length - 1; return i === n || (i % every === 0 && x(n) - x(i) >= 64); };
  const y = (v: number) => H - B - ((v - lo) / Math.max(1, hi - lo)) * (H - B - 10);
  const ticks = $derived(Array.from({ length: Math.floor((hi - lo) / step) + 1 }, (_, k) => lo + k * step));
  const lastOf = (s: Series) => { for (let i = s.pts.length - 1; i >= 0; i--) if (s.pts[i] != null) return i; return -1; };
  const first = (s: Series) => s.pts.find((p) => p != null);
  // the area under a solid series (direction A): a quiet 12% fill from its first known bucket to its last, so the
  // shape reads at a glance; a dashed series (a second measure on the same axis) keeps its line alone
  const firstAt = (s: Series) => s.pts.findIndex((p) => p != null);
  const line = (s: Series) => s.pts.map((p, i) => (p == null ? '' : `${x(i)},${y(p)}`)).filter(Boolean).join(' ');
  const label = $derived(series.filter((se) => lastOf(se) >= 0).map((se) => `${se.name} from ${yfmt(first(se) as number)} to ${yfmt(se.pts[lastOf(se)] as number)}`).join('; '));
  let xi = $state(-1);
  let tip = $state<{ x: number; y: number } | null>(null);
  let el: SVGSVGElement;
  function move(e: MouseEvent) {
    const r = el.getBoundingClientRect();
    const px = ((e.clientX - r.left) / r.width) * W;
    xi = Math.max(0, Math.min(labels.length - 1, Math.round(((px - L) / (W - L - R)) * (labels.length - 1))));
    tip = { x: e.clientX + 14, y: e.clientY + 14 };
  }
  const val = (p: number | null) => (p == null ? 'Unknown' : yfmt(p));
</script>

<div class="lc-w" bind:clientWidth={cw}><svg bind:this={el} class="svgfig lc" {id} viewBox="0 0 {W} {H}" width={W} height={H} role="img" aria-label={label}>{#each ticks as t (t)}<line x1={L} x2={W - R} y1={y(t)} y2={y(t)} stroke="var(--c-border)" /><text x={L - 6} y={y(t) + 4} text-anchor="end" font-size="11">{yfmt(t)}</text>{/each}{#each labels as l, i (i)}{#if tickAt(i)}<text x={x(i)} y={H - 6} text-anchor="middle" font-size="11">{l}</text>{/if}{/each}{#each series as se (se.name)}{@const k = lastOf(se)}{#if k >= 0}{#if !se.dash && firstAt(se) < k}<polygon class="lc-a" fill={se.col} points="{x(firstAt(se))},{H - B} {line(se)} {x(k)},{H - B}" />{/if}<polyline fill="none" stroke={se.col} stroke-width="1.4" vector-effect="non-scaling-stroke" stroke-dasharray={se.dash ? '6 4' : undefined} stroke-linejoin="round" points={line(se)} /><circle cx={x(k)} cy={y(se.pts[k]!)} r="4" fill={se.col} stroke="var(--c-surface)" stroke-width="2" /><text x={x(k) + 10} y={y(se.pts[k]!) + 4} font-size="12" style="fill:var(--c-text)">{endText(se)}</text>{/if}{/each}<line class="xh" x1={xi < 0 ? 0 : x(xi)} x2={xi < 0 ? 0 : x(xi)} y1="10" y2={H - B} stroke="var(--c-text-3)" stroke-dasharray="3 3" visibility={tip ? 'visible' : 'hidden'} /><!-- svelte-ignore a11y_no_static_element_interactions --><rect x={L} y="0" width={W - L - R} height={H - B} fill="transparent" class="hit" onmousemove={move} onmouseleave={() => (tip = null)} /></svg></div>
{#if tip && xi >= 0}<div id="chart-tip" style="left:{tip.x}px;top:{tip.y}px"><b>{labels[xi]}</b>{#each series as se, k (se.name)}{#if k}<br />{/if}{se.name}: {val(se.pts[xi])}{/each}</div>{/if}
