<script module lang="ts">
  export type SkNode = { k: string; label: string; tone: string; glyph?: string };
  export type SkFlow = { from: string; to: string; n: number };
  type Box = { y: number; h: number; off: number; offIn: number };
  // sankeyLines: label t on lines of at most n characters, at most max of them (the last ends in an ellipsis when cut)
  export function sankeyLines(t: string, n: number, max = 1): string[] {
    const parts = t.match(/[^\s\-/.[]+[\s\-/.[]*|[\s\-/.[]+/g) ?? [t];
    const out: string[] = [];
    let cur = '';
    for (const p of parts) { if (cur && [...(cur + p).trimEnd()].length > n) { out.push(cur.trimEnd()); cur = ''; } cur += p; }
    if (cur) out.push(cur.trimEnd());
    const lines = out.flatMap((l) => ([...l].length > n ? [...l].join('').match(new RegExp(`.{1,${n}}`, 'gu')) ?? [l] : [l]));
    if (lines.length <= max) return lines;
    const keep = lines.slice(0, max);
    keep[max - 1] = [...keep[max - 1]].slice(0, n - 1).join('') + '…';
    return keep;
  }
  export const SK = { W: 760, nw: 12, gap: 14, xL: 190, xM: 420, xR: 640, minH: 300, row: 18 };
  // sankeyLayout is the figure's geometry (pure): each node's box, the bands between them and the height the figure
  // needs. A column of many nodes grows the figure, each node at least SK.row tall with SK.gap between, so no two nodes
  // and no two labels overlap and no band has a negative height, however many verdicts there are.
  export function sankeyLayout(mids: SkNode[], rights: SkNode[], flows: SkFlow[]) {
    const { nw, gap, xL, xM, xR } = SK;
    // a node's height is its bands' widths end to end (layout only: no figure is drawn from these sums)
    const sum = (xs: number[]) => { let t = 0; for (const x of xs) t += x; return t; };
    const midTot = Object.fromEntries(mids.map((m) => [m.k, sum(flows.filter((f) => f.from === m.k).map((f) => f.n)) || 1]));
    const rTot = Object.fromEntries(rights.map((r) => [r.k, sum(flows.filter((f) => f.to === r.k).map((f) => f.n))]));
    const tot = sum(Object.values(midTot)) || 1;
    const n = Math.max(mids.length, rights.length, 1);
    // the scale when its column fits the figure; past that (many verdicts) the figure grows, the nodes that keep
    // the minimum height take their room first and the rest share what is left by consumers
    // (a node kept at the minimum height may push its column past the figure by those few pixels)
    const fits = (sc: number) => sc > 0 && [mids.map((m) => midTot[m.k]), rights.map((r) => rTot[r.k])].every((c) => sum(c.map((t) => Math.max(4, t * sc))) + gap * (c.length - 1) <= SK.minH + 4 * c.length);
    const sc0 = (SK.minH - gap * (n - 1)) / tot;
    const H = fits(sc0) ? SK.minH : n * (SK.row + gap) + SK.minH / 2;
    const sc = fits(sc0) ? sc0 : (H - gap * (n - 1) - SK.row * n) / tot;
    const step = (h: number) => (fits(sc0) ? h : Math.max(h, SK.row));
    const place = (arr: SkNode[], tots: Record<string, number>) => { let y = 0; const m: Record<string, Box> = {}; for (const a of arr) { const h = Math.max(4, tots[a.k] * sc); m[a.k] = { y, h, off: 0, offIn: 0 }; y += step(h) + gap; } const shift = (H - (y - gap)) / 2; for (const k in m) m[k].y += shift; return m; };
    const M = place(mids, midTot), R = place(rights, rTot); const Lh = tot * sc, Ly = (H - Lh) / 2; let lOff = 0;
    const band = (x0: number, y0: number, x1: number, y1: number, h: number) => `M${x0},${y0} C${(x0 + x1) / 2},${y0} ${(x0 + x1) / 2},${y1} ${x1},${y1} L${x1},${y1 + h} C${(x0 + x1) / 2},${y1 + h} ${(x0 + x1) / 2},${y0 + h} ${x0},${y0 + h} Z`;
    const bands: { d: string; tone: string; from: string; to?: string; n?: number }[] = [];
    for (const m of mids) { const h = midTot[m.k] * sc; bands.push({ d: band(xL + nw, Ly + lOff, xM, M[m.k].y, h), tone: m.tone, from: m.k }); lOff += h; }
    for (const f of flows) { const a = M[f.from], b = R[f.to]; const h = f.n * sc; const r = rights.find((x) => x.k === f.to)!; bands.push({ d: band(xM + nw, a.y + a.off, xR, b.y + b.offIn, h), tone: r.tone, from: f.from, to: f.to, n: f.n }); a.off += h; b.offIn += h; }
    return { H, M, R, Lh, Ly, rTot, bands };
  }
</script>

<script lang="ts">
  import { toneColor } from '../../data/states.ts';
  // sankey(): bands from the change (left) to what it does (mids) to each verdict (rights), sized by
  // consumers. A verdict with no consumer keeps a 4 px node so it is still named.
  // counts: each verdict names its consumers' count, where the page is that count's home (a service's Changes); elsewhere
  // (an external system's Changes) the bands still size by it and the labels say no number (one figure, one place)
  let { left, mids, rights, flows, counts = true }: { left: { label: string }; mids: SkNode[]; rights: SkNode[]; flows: SkFlow[]; counts?: boolean } = $props();
  const { W, nw, xL, xM, xR } = SK;
  // a flow's colour is the server's palette for its tone (pkg/facts States tone.palette, RC06)
  const tone = (t: string) => toneColor(t);
  // audit r3 W37 (RC39): a label fits its column on up to `max` lines broken after a space, dash, slash, dot or bracket, a
  // version never split; only past those lines does it end in an ellipsis, its full text in the title
  const cut = (t: string, n: number, max = 1) => sankeyLines(t, n, max);
  const g = $derived.by(() => {
    const L = sankeyLayout(mids, rights, flows);
    const label = (k: string, all: SkNode[]) => all.find((x) => x.k === k)!.label;
    const bands = L.bands.map((b) => ({ d: b.d, fill: tone(b.tone), title: b.to ? `${label(b.from, mids)} → ${b.n} ${label(b.to, rights)}` : `${left.label} → ${label(b.from, mids)}`, flow: b.to }));
    return { ...L, bands };
  });
</script>

<!-- R14-33: a space between wrapped lines, so the label reads (and is announced) as words, never "/statusendpoint" -->
{#snippet lines(ls: string[], x: number)}{#each ls as l, i (i)}{#if i}{' '}{/if}<tspan {x} dy={i ? '1.15em' : `${-(ls.length - 1) * 0.575}em`}>{l}</tspan>{/each}{/snippet}
<svg class="svgfig sankey" viewBox="-10 -10 {W + 150} {g.H + 20}" role="img" aria-label="Flow from the change to its consumers by verdict">{#each g.bands as b, i (i)}<path d={b.d} fill={b.fill} fill-opacity=".28" data-flow={b.flow}><title>{b.title}</title></path>{/each}<rect x={xL} y={g.Ly} width={nw} height={g.Lh} fill="var(--c-accent)" rx="2"/><text x={xL - 8} y={g.Ly + g.Lh / 2 + 5} text-anchor="end" font-size="15" data-display class="halo" style="fill:var(--c-text);font-weight:700;font-family:var(--font-display)">{@render lines(cut(left.label, 20, 3), xL - 8)}{#if cut(left.label, 20, 3).join('') !== left.label.replace(/\s+/g, '')}<title>{left.label}</title>{/if}</text>{#each mids as m (m.k)}<rect x={xM} y={g.M[m.k].y} width={nw} height={g.M[m.k].h} fill={tone(m.tone)} rx="2"/><text x={xM - 8} y={g.M[m.k].y + g.M[m.k].h / 2 + 5} text-anchor="end" font-size="13" class="halo" style="fill:var(--c-text)">{@render lines(cut(`${m.tone === 'err' ? '✕ ' : '+ '}${m.label}`, 28, 2), xM - 8)}{#if [...m.label].length > 26}<title>{m.label}</title>{/if}</text>{/each}{#each rights as r (r.k)}<rect x={xR} y={g.R[r.k].y} width={nw} height={Math.max(4, g.R[r.k].h)} fill={tone(r.tone)} rx="2"/><text x={xR + nw + 8} y={g.R[r.k].y + Math.max(4, g.R[r.k].h) / 2 + 5} font-size="14" style="fill:var(--c-text);font-weight:600">{@render lines(cut(`${r.glyph ?? ''}${counts ? ` ${g.rTot[r.k]}` : ''} ${r.label}`, 22, 2), xR + nw + 8)}{#if [...r.label].length > 18}<title>{r.label}</title>{/if}</text>{/each}</svg>
