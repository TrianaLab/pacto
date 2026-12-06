<script module lang="ts">
  export type SkNode = { k: string; label: string; tone: string; glyph?: string };
  export type SkFlow = { from: string; to: string; n: number };
</script>

<script lang="ts">
  // The mockup's sankey(): bands from the change (left) to what it does (mids) to each verdict (rights), sized by
  // consumers. A verdict with no consumer keeps a 4 px node so it is still named.
  let { left, mids, rights, flows }: { left: { label: string }; mids: SkNode[]; rights: SkNode[]; flows: SkFlow[] } = $props();
  const W = 760, H = 300, nw = 12, gap = 14, xL = 190, xM = 420, xR = 640;
  const tone = (t: string) => ({ err: 'var(--c-err)', ok: 'var(--c-ok)', unknown: 'var(--c-neutral)', info: 'var(--c-info)', acc: 'var(--c-accent)' } as Record<string, string>)[t];
  // a label fits its column (left of its node) or ends in an ellipsis, its full text in the title
  const cut = (t: string, n: number) => ([...t].length > n ? [...t].slice(0, n - 1).join('') + '…' : t);
  type Box = { y: number; h: number; off: number; offIn: number };
  const g = $derived.by(() => {
    const midTot = Object.fromEntries(mids.map((m) => [m.k, flows.filter((f) => f.from === m.k).reduce((a, f) => a + f.n, 0) || 1]));
    const rTot = Object.fromEntries(rights.map((r) => [r.k, flows.filter((f) => f.to === r.k).reduce((a, f) => a + f.n, 0)]));
    const tot = Object.values(midTot).reduce((a, b) => a + b, 0); const sc = (H - gap * (Math.max(mids.length, rights.length) - 1)) / tot;
    const place = (arr: SkNode[], tots: Record<string, number>) => { let y = 0; const m: Record<string, Box> = {}; for (const a of arr) { const h = Math.max(4, tots[a.k] * sc); m[a.k] = { y, h, off: 0, offIn: 0 }; y += h + gap; } const shift = (H - (y - gap)) / 2; for (const k in m) m[k].y += shift; return m; };
    const M = place(mids, midTot), R = place(rights, rTot); const Lh = tot * sc, Ly = (H - Lh) / 2; let lOff = 0;
    const band = (x0: number, y0: number, x1: number, y1: number, h: number) => `M${x0},${y0} C${(x0 + x1) / 2},${y0} ${(x0 + x1) / 2},${y1} ${x1},${y1} L${x1},${y1 + h} C${(x0 + x1) / 2},${y1 + h} ${(x0 + x1) / 2},${y0 + h} ${x0},${y0 + h} Z`;
    const bands: { d: string; fill: string; title: string; flow?: string }[] = [];
    for (const m of mids) { const h = midTot[m.k] * sc; bands.push({ d: band(xL + nw, Ly + lOff, xM, M[m.k].y, h), fill: tone(m.tone), title: `${left.label} → ${m.label}` }); lOff += h; }
    for (const f of flows) { const a = M[f.from], b = R[f.to]; const h = f.n * sc; const r = rights.find((x) => x.k === f.to)!; bands.push({ d: band(xM + nw, a.y + a.off, xR, b.y + b.offIn, h), fill: tone(r.tone), title: `${mids.find((m) => m.k === f.from)!.label} → ${f.n} ${r.label}`, flow: f.to }); a.off += h; b.offIn += h; }
    return { M, R, Lh, Ly, rTot, bands };
  });
</script>

<svg class="svgfig sankey" viewBox="-10 -10 {W + 150} {H + 20}" role="img" aria-label="Flow from the change to its consumers by verdict">{#each g.bands as b, i (i)}<path d={b.d} fill={b.fill} fill-opacity=".28" data-flow={b.flow}><title>{b.title}</title></path>{/each}<rect x={xL} y={g.Ly} width={nw} height={g.Lh} fill="var(--c-accent)" rx="2"/><text x={xL - 8} y={g.Ly + g.Lh / 2 + 5} text-anchor="end" font-size="15" class="halo" style="fill:var(--c-text);font-weight:700;font-family:var(--font-display)">{cut(left.label, 22)}{#if [...left.label].length > 22}<title>{left.label}</title>{/if}</text>{#each mids as m (m.k)}<rect x={xM} y={g.M[m.k].y} width={nw} height={g.M[m.k].h} fill={tone(m.tone)} rx="2"/><text x={xM - 8} y={g.M[m.k].y + g.M[m.k].h / 2 + 5} text-anchor="end" font-size="13" class="halo" style="fill:var(--c-text)">{m.tone === 'err' ? '✕ ' : '+ '}{cut(m.label, 28)}{#if [...m.label].length > 28}<title>{m.label}</title>{/if}</text>{/each}{#each rights as r (r.k)}<rect x={xR} y={g.R[r.k].y} width={nw} height={Math.max(4, g.R[r.k].h)} fill={tone(r.tone)} rx="2"/><text x={xR + nw + 8} y={g.R[r.k].y + Math.max(4, g.R[r.k].h) / 2 + 5} font-size="14" style="fill:var(--c-text);font-weight:600">{r.glyph} {g.rTot[r.k]} {cut(r.label, 26)}{#if [...r.label].length > 26}<title>{r.label}</title>{/if}</text>{/each}</svg>
