<script module lang="ts">
  export type SkNode = { k: string; label: string; tone: string; glyph?: string };
  export type SkFlow = { from: string; to: string; n: number };
  type Box = { y: number; h: number; off: number; offIn: number };
  export const SK = { W: 760, nw: 12, gap: 14, xL: 190, xM: 420, xR: 640, minH: 300, row: 18 };
  // sankeyLayout is the figure's geometry (pure): each node's box, the bands between them and the height the figure
  // needs. A column of many nodes grows the figure, each node at least SK.row tall with SK.gap between, so no two nodes
  // and no two labels overlap and no band has a negative height, however many verdicts there are.
  export function sankeyLayout(mids: SkNode[], rights: SkNode[], flows: SkFlow[]) {
    const { nw, gap, xL, xM, xR } = SK;
    const midTot = Object.fromEntries(mids.map((m) => [m.k, flows.filter((f) => f.from === m.k).reduce((a, f) => a + f.n, 0) || 1]));
    const rTot = Object.fromEntries(rights.map((r) => [r.k, flows.filter((f) => f.to === r.k).reduce((a, f) => a + f.n, 0)]));
    const tot = Object.values(midTot).reduce((a, b) => a + b, 0) || 1;
    const n = Math.max(mids.length, rights.length, 1);
    // the mockup's scale when its column fits the figure; past that (many verdicts) the figure grows, the nodes that keep
    // the minimum height take their room first and the rest share what is left by consumers
    // (a node kept at the minimum height may push its column past the figure by those few pixels, as in the mockup)
    const fits = (sc: number) => sc > 0 && [mids.map((m) => midTot[m.k]), rights.map((r) => rTot[r.k])].every((c) => c.reduce((a, t) => a + Math.max(4, t * sc), 0) + gap * (c.length - 1) <= SK.minH + 4 * c.length);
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
  // The mockup's sankey(): bands from the change (left) to what it does (mids) to each verdict (rights), sized by
  // consumers. A verdict with no consumer keeps a 4 px node so it is still named.
  let { left, mids, rights, flows }: { left: { label: string }; mids: SkNode[]; rights: SkNode[]; flows: SkFlow[] } = $props();
  const { W, nw, xL, xM, xR } = SK;
  const tone = (t: string) => ({ err: 'var(--c-err)', ok: 'var(--c-ok)', unknown: 'var(--c-neutral)', info: 'var(--c-info)', acc: 'var(--c-accent)' } as Record<string, string>)[t];
  // a label fits its column (left of its node) or ends in an ellipsis, its full text in the title
  const cut = (t: string, n: number) => ([...t].length > n ? [...t].slice(0, n - 1).join('') + '…' : t);
  const g = $derived.by(() => {
    const L = sankeyLayout(mids, rights, flows);
    const label = (k: string, all: SkNode[]) => all.find((x) => x.k === k)!.label;
    const bands = L.bands.map((b) => ({ d: b.d, fill: tone(b.tone), title: b.to ? `${label(b.from, mids)} → ${b.n} ${label(b.to, rights)}` : `${left.label} → ${label(b.from, mids)}`, flow: b.to }));
    return { ...L, bands };
  });
</script>

<svg class="svgfig sankey" viewBox="-10 -10 {W + 150} {g.H + 20}" role="img" aria-label="Flow from the change to its consumers by verdict">{#each g.bands as b, i (i)}<path d={b.d} fill={b.fill} fill-opacity=".28" data-flow={b.flow}><title>{b.title}</title></path>{/each}<rect x={xL} y={g.Ly} width={nw} height={g.Lh} fill="var(--c-accent)" rx="2"/><text x={xL - 8} y={g.Ly + g.Lh / 2 + 5} text-anchor="end" font-size="15" class="halo" style="fill:var(--c-text);font-weight:700;font-family:var(--font-display)">{cut(left.label, 22)}{#if [...left.label].length > 22}<title>{left.label}</title>{/if}</text>{#each mids as m (m.k)}<rect x={xM} y={g.M[m.k].y} width={nw} height={g.M[m.k].h} fill={tone(m.tone)} rx="2"/><text x={xM - 8} y={g.M[m.k].y + g.M[m.k].h / 2 + 5} text-anchor="end" font-size="13" class="halo" style="fill:var(--c-text)">{m.tone === 'err' ? '✕ ' : '+ '}{cut(m.label, 28)}{#if [...m.label].length > 28}<title>{m.label}</title>{/if}</text>{/each}{#each rights as r (r.k)}<rect x={xR} y={g.R[r.k].y} width={nw} height={Math.max(4, g.R[r.k].h)} fill={tone(r.tone)} rx="2"/><text x={xR + nw + 8} y={g.R[r.k].y + Math.max(4, g.R[r.k].h) / 2 + 5} font-size="14" style="fill:var(--c-text);font-weight:600">{r.glyph} {g.rTot[r.k]} {cut(r.label, 26)}{#if [...r.label].length > 26}<title>{r.label}</title>{/if}</text>{/each}</svg>
