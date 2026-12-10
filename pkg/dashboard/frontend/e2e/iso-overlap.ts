import type { Page } from '@playwright/test';

// The isometric overlap check (#600 M15e): every visible label of an
// isometric stage (node plates, conduit labels, engraved platform names and the HTML controls laid over the stage) is a
// convex quad in screen pixels. It fails when two quads intersect, including conduit labels where several conduits run
// together, or when a label is clipped by its stage or by the drawing area. It also checks that a label's text stays on
// its plate, pill or flag and clear of its state badge, and that no platform is an empty slab: each carries a name or a model.
// The cardinality checks (#600 M15n2): no conduit label or platform name is shortened (an ellipsis or ".."), no text at all
// ends in "..", the drawing's box is no more than 4:1 and its platforms and models ink at least 15% of it (never a thin
// line), and nothing in the stage sends the reader to a table. The bounds are geo.ts SHAPE.
export async function overlapCheck(page: Page, { tolerance = 0.5 } = {}): Promise<{ count: number; problems: string[] }> {
  return page.evaluate((tol: number) => {
    const sat = (A, B) => { for (const Q of [A, B]) for (let i = 0; i < 4; i++) { const [x1, y1] = Q[i], [x2, y2] = Q[(i + 1) % 4]; const nx = y2 - y1, ny = x1 - x2; let a0 = Infinity, a1 = -Infinity, b0 = Infinity, b1 = -Infinity; for (const [x, y] of A) { const p = x * nx + y * ny; a0 = Math.min(a0, p); a1 = Math.max(a1, p); } for (const [x, y] of B) { const p = x * nx + y * ny; b0 = Math.min(b0, p); b1 = Math.max(b1, p); } const n = Math.hypot(nx, ny) || 1; if (a1 - b0 <= tol * n || b1 - a0 <= tol * n) return false; } return true; };
    const quadSvg = (el) => { const b = el.getBBox(); const m = el.getScreenCTM(); const pt = (x, y) => [m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f]; return [pt(b.x, b.y), pt(b.x + b.width, b.y), pt(b.x + b.width, b.y + b.height), pt(b.x, b.y + b.height)]; };
    const quadHtml = (el) => { const r = el.getBoundingClientRect(); return [[r.left, r.top], [r.right, r.top], [r.right, r.bottom], [r.left, r.bottom]]; };
    const inside = (q, r) => q.every(([x, y]) => x >= r.left - tol && x <= r.right + tol && y >= r.top - tol && y <= r.bottom + tol);
    // checkVisibility() reports display:none SVG groups as visible in Chromium, so walk the computed style instead
    const vis = (el) => { for (let x = el; x && x.nodeType === 1; x = x.parentElement) { const cs = getComputedStyle(x); if (cs.display === 'none' || cs.visibility === 'hidden' || +cs.opacity === 0) return false; } return true; };
    const problems = []; let count = 0;
    for (const stage of document.querySelectorAll('.iso-stage')) {
      if (!vis(stage) || !stage.getBoundingClientRect().width) continue; const svg = stage.querySelector('svg.iso-svg'); if (!svg) continue;
      const sr = stage.getBoundingClientRect(), dr = svg.getBoundingClientRect(); const L = [];
      const name = (el) => (el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
      svg.querySelectorAll('.pl > rect:first-child, .lb > rect, text.eng').forEach((el) => { const host = el.closest('.pl, .lb') || el; if (!vis(el)) return; L.push({ q: quadSvg(el), what: (host.classList.contains('pl') ? 'plate ' : host.classList.contains('lb') ? 'conduit label ' : 'platform name ') + name(host), clip: true }); });
      stage.querySelectorAll(':scope > .iso-ui > *, :scope > .iso-note, :scope > .zoom').forEach((el) => { if (vis(el) && el.getBoundingClientRect().width) L.push({ q: quadHtml(el), what: 'control ' + name(el), clip: false }); });
      count += L.length; const id = stage.getAttribute('aria-label') || 'stage';
      for (const l of L) if (l.clip && !(inside(l.q, sr) && inside(l.q, dr))) problems.push(`${id}: ${l.what} is clipped`);
      // a label's own text stays on its plate, pill or flag and clear of its state badge (the copy checks the boxes only)
      const box = (q) => { const xs = q.map((p) => p[0]), ys = q.map((p) => p[1]); return { left: Math.min(...xs), right: Math.max(...xs), top: Math.min(...ys), bottom: Math.max(...ys) }; };
      svg.querySelectorAll('.pl, .lb').forEach((g) => { const r = g.querySelector(':scope > rect'); if (!r || !vis(g)) return; const host = g.closest('.pl, .lb'); const what = (host.classList.contains('lb') ? 'conduit label ' : 'plate ') + name(host); const rb = box(quadSvg(r)); const badges = [...g.querySelectorAll(':scope > .bdg circle')].map(quadSvg);
        g.querySelectorAll(':scope > text').forEach((t) => { const q = quadSvg(t); if (!inside(q, rb)) problems.push(`${id}: ${what}: its text runs past its box`); for (const b of badges) if (sat(q, b)) problems.push(`${id}: ${what}: its text runs under its state badge`); }); });
      // no empty slab (#600 M15n): every platform carries a name or has a model standing on its top face
      const grounds = [...svg.querySelectorAll('.iso-n > use')].map((u) => { const m = u.getScreenCTM(); return [m.e, m.f]; });
      const inPoly = (P, [x, y]) => { let c = false; for (let i = 0, j = P.length - 1; i < P.length; j = i++) { const [xi, yi] = P[i], [xj, yj] = P[j]; if ((yi > y) !== (yj > y) && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) c = !c; } return c; };
      svg.querySelectorAll('.iso-p').forEach((g) => { if (g.querySelector('text')) return; const top = g.querySelector('polygon[class^="qt"]'); if (!top) return; const m = top.getScreenCTM(); const P = [...top.points].map((p) => [m.a * p.x + m.c * p.y + m.e, m.b * p.x + m.d * p.y + m.f]);
        if (!grounds.some((q) => inPoly(P, q))) problems.push(`${id}: a platform with no model and no label (${(g.querySelector('title')?.textContent || 'untitled').slice(0, 40)})`); });
      // shortened text: a conduit label or platform name never, any label never with ".."
      svg.querySelectorAll('.lb text, text.eng, .pl > text').forEach((t) => { if (!vis(t)) return; const s = (t.textContent || '').trim(); const what = t.classList.contains('eng') ? 'platform name' : t.closest('.lb') ? 'conduit label' : 'plate';
        if (/\.\.$/.test(s) || (what !== 'plate' && /…$/.test(s))) problems.push(`${id}: ${what} ${s} is shortened`); });
      // overflow goes to the drawing's side panel, never a table
      const words = [stage.querySelector('.iso-note')?.textContent || '', ...[...stage.querySelectorAll('[aria-label], text')].map((e) => e.getAttribute('aria-label') || e.textContent || '')];
      for (const w of words) if (/\btable\b/i.test(w)) problems.push(`${id}: sends the reader to a table (${w.trim().slice(0, 60)})`);
      // the drawing's shape, in its own units: the box of its platform tops and model silhouettes, and the share they ink
      const U = 30, polys = [...svg.querySelectorAll('.iso-p polygon[class^="qt"]')].map((g) => [...(g as SVGPolygonElement).points].map((p) => [p.x, p.y]));
      const rects = [...svg.querySelectorAll('.iso-n > use')].map((u) => { const m = /translate\(([-\d.]+),([-\d.]+)\)(?: scale\(([\d.]+)\))?/.exec(u.getAttribute('transform') || ''); if (!m) return null; const k = +(m[3] || 1); return [+m[1] - 0.56 * U * k, +m[2] - 1.15 * U * k, +m[1] + 0.56 * U * k, +m[2] + 0.35 * U * k]; }).filter(Boolean) as number[][];
      let a = Infinity, b = Infinity, c = -Infinity, d = -Infinity;
      for (const P of polys) for (const [x, y] of P) { a = Math.min(a, x); b = Math.min(b, y); c = Math.max(c, x); d = Math.max(d, y); }
      for (const [x0, y0, x1, y1] of rects) { a = Math.min(a, x0); b = Math.min(b, y0); c = Math.max(c, x1); d = Math.max(d, y1); }
      if (c > a && d > b) { const N = 48; let hit = 0;
        for (let i = 0; i < N; i++) for (let j = 0; j < N; j++) { const x = a + ((i + 0.5) * (c - a)) / N, y = b + ((j + 0.5) * (d - b)) / N; if (rects.some(([x0, y0, x1, y1]) => x >= x0 && x <= x1 && y >= y0 && y <= y1) || polys.some((P) => inPoly(P, [x, y]))) hit++; }
        const aspect = Math.max((c - a) / (d - b), (d - b) / (c - a)), ink = hit / (N * N);
        if (aspect > 4) problems.push(`${id}: the drawing is ${aspect.toFixed(1)}:1, wider than 4:1`);
        if (ink < 0.15) problems.push(`${id}: the drawing inks ${(ink * 100).toFixed(0)}% of its box, under 15%: a thin line`); }
      for (let i = 0; i < L.length; i++) for (let j = i + 1; j < L.length; j++) if (!(L[i].clip === false && L[j].clip === false) && sat(L[i].q, L[j].q)) problems.push(`${id}: ${L[i].what} overlaps ${L[j].what}`);
    }
    return { count, problems };
  }, tolerance);
}
