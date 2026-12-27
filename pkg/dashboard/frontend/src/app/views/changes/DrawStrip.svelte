<script lang="ts">
  // drawStrip(): a contract's whole history as one strip. fleet-history's bins are the bars, the first
  // revision of each major a line, every breaking (✕) and held (▲) revision a mark, unknown ones (?) at most once per
  // 12 px, and a pin per environment for the revision its targets run. The range selector brushes a span of bins.
  import Rsel from '../../kit/Rsel.svelte';
  import { withQ, pathOf } from '../../kit/kit.ts';
  import type { HistoryWindow } from '../../../lib/api.ts';
  import { toneOf, toneColor, glyphOf } from '../../data/states.ts';
  // a revision's mark is its class's tone (pkg/facts States revision.class): a problem or a warning is marked
  const markTone = (c?: string) => toneOf('revision.class', c);
  const marked = (c?: string) => ['err', 'warn'].includes(markTone(c));

  let { name, full, a, b }: { name: string; full: HistoryWindow; a: number; b: number } = $props();
  let cw = $state(0);
  const Hh = 114;
  const W = $derived(Math.max(200, cw));
  const bins = $derived(full.bins ?? []);
  const t0 = $derived(bins[0] ? Date.parse(bins[0].start) : 0), t1 = $derived(bins.at(-1) ? Date.parse(bins.at(-1)!.end) : 0);
  const x = (t: number) => 6 + ((t - t0) / (t1 - t0 || 1)) * (W - 12);
  const xs = (at?: string) => (at ? x(Date.parse(at)) : null);
  const day = (iso?: string) => (iso || '').slice(0, 10);
  const mx = $derived(Math.max(1, ...bins.map((c) => c.revisions)));
  // a major's line starts under its revision's ✕ or ▲, so the mark never sits on the line
  const brkKeys = $derived(new Set((full.marks ?? []).filter((m) => marked(m.class)).map((m) => m.key)));
  const shown = $derived.by(() => {
    let lastQ = -99;
    return (full.marks ?? []).filter((m) => { const X = xs(m.at); if (X == null) return false; if (m.class === 'unknown' || m.class === 'potential') { if (X - lastQ < 12) return false; lastQ = X; } return true; });
  });
  // Two pins: the upper label (row 94) never sits on the lower pin's line, which runs down to row 98, so the pin whose
  // label would cross the other's line takes the lower row, a line's height (16 px) below, so the two labels never touch. ponytail: label width estimated at 7.5 px a character.
  const pins = $derived.by(() => {
    const ps = (full.running ?? []).filter((r) => r.at).slice(0, 2).map((r) => { const X = xs(r.at)!; return { X, row: 94, end: X > W - 160, label: r.environment ? `${r.environment} ${r.version || r.key}` : `running ${r.version || r.key}` }; });
    const crosses = (up: (typeof ps)[number], line: number) => { const w = up.label.length * 7.5; const [lo, hi] = up.end ? [up.X - 6 - w, up.X - 6] : [up.X + 6, up.X + 6 + w]; return line >= lo && line <= hi; };
    if (ps.length === 2) (crosses(ps[0], ps[1].X) && !crosses(ps[1], ps[0].X) ? ps[0] : ps[1]).row = 110;
    return ps;
  });
  const label = $derived(`History of ${name}: ${full.revisions} revisions from ${day(bins[0]?.start)} to ${day(bins.at(-1)?.end)}; window ${day(bins[a]?.start)} to ${day(bins[b]?.end)}. Drag the handles or the window to choose versions; double-click resets.`);
  const idxAt = (fr: number) => { const tt = t0 + ((fr * W - 6) / (W - 12)) * (t1 - t0); const k = bins.findIndex((h) => Date.parse(h.end) >= tt); return k < 0 ? bins.length - 1 : k; };
</script>

<div class="hstrip" data-hstrip="s{name}" bind:clientWidth={cw}>{#if bins.length}<svg class="hsvg" width={W} height={Hh} viewBox="0 0 {W} {Hh}" role="img" aria-label={label}>{#each bins as c, i (i)}{#if c.revisions}{@const hh = 4 + (c.revisions / mx) * 30}<rect x={6 + (i * (W - 12)) / bins.length} y={66 - hh} width={Math.max(2, (W - 12) / bins.length - 2)} height={hh} rx="1.5" fill="var(--c-text-3)" opacity=".55"/>{/if}{/each}{#each full.ticks ?? [] as h (h.key)}{@const X = xs(h.at)}{#if X != null}<line x1={X} x2={X} y1={brkKeys.has(h.key) ? 36 : 14} y2="70" stroke="var(--c-text-2)" stroke-width="1.5"/><text x={X + 3} y="12" font-size="11" style="fill:var(--c-text-2)">v{(h.version || '').split('.')[0]}</text>{/if}{/each}{#each shown as m (m.key)}{@const X = xs(m.at)!}{#if marked(m.class)}<text x={X} y="30" text-anchor="middle" font-size="12" style="fill:{toneColor(markTone(m.class))};font-weight:700">{glyphOf(markTone(m.class))}<title>{m.version} {m.class}{m.reason ? ': ' + m.reason : ''}</title></text>{:else}<text x={X} y="44" text-anchor="middle" font-size="11" style="fill:var(--c-neutral);font-weight:700">?<title>{m.version}: unknown</title></text>{/if}{/each}{#each pins as p (p.row)}<path d="M{p.X},72 l-5,8 h10 z" fill="var(--c-accent)"/><line x1={p.X} x2={p.X} y1="72" y2={p.row - 10} stroke="var(--c-accent)" stroke-dasharray="2 2"/><text x={p.end ? p.X - 6 : p.X + 6} y={p.row} text-anchor={p.end ? 'end' : 'start'} font-size="12" style="fill:var(--c-text);font-weight:600">{p.label}</text>{/each}</svg><Rsel id="hist" n={bins.length} lo={a} hi={b} x0={(i) => x(Date.parse(bins[i].start)) / W} x1={(i) => x(Date.parse(bins[i].end)) / W} at={idxAt} big={10} text={(i, side) => day(side === 'hi' ? bins[i].end : bins[i].start)} commit={(lo, hi) => (location.hash = withQ(pathOf(), { hw: `${lo}-${hi}`, hc: '', j: '' }))} reset={() => (location.hash = withQ(pathOf(), { hw: '', hc: '', j: '' }))} />{/if}</div>
