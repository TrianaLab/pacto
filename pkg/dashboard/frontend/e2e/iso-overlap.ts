import type { Page } from '@playwright/test';
import { inkOf, silhouette, SHAPE } from '../src/app/iso/geo';

// The isometric overlap check (#600 M15e): every visible label of an
// isometric stage (node plates, conduit labels, engraved platform names and the HTML controls laid over the stage) is a
// convex quad in screen pixels. It fails when two quads intersect, including conduit labels where several conduits run
// together, or when a label is clipped by its stage or by the drawing area. It also checks that a label's text stays on
// its plate, pill or flag and clear of its state badge, and that no platform is an empty slab: each carries a name or a model.
// The cardinality checks (#600 M15n2): no conduit label or platform name is shortened (an ellipsis or ".."), no text at all
// ends in "..", the drawing's box is no more than 4:1 and its platforms and models ink at least 15% of it (never a thin
// line), and nothing in the stage sends the reader to a table. The bounds and the sampler are geo.ts SHAPE and inkOf.
// the smallest label height a drawing opens with, in CSS pixels
export const MIN_PX = 7;
export async function overlapCheck(page: Page, { tolerance = 0.5, minPx = MIN_PX } = {}): Promise<{ count: number; problems: string[] }> {
  const r = await page.evaluate(([tol, minPx]: [number, number]) => {
    const sat = (A, B) => { for (const Q of [A, B]) for (let i = 0; i < 4; i++) { const [x1, y1] = Q[i], [x2, y2] = Q[(i + 1) % 4]; const nx = y2 - y1, ny = x1 - x2; let a0 = Infinity, a1 = -Infinity, b0 = Infinity, b1 = -Infinity; for (const [x, y] of A) { const p = x * nx + y * ny; a0 = Math.min(a0, p); a1 = Math.max(a1, p); } for (const [x, y] of B) { const p = x * nx + y * ny; b0 = Math.min(b0, p); b1 = Math.max(b1, p); } const n = Math.hypot(nx, ny) || 1; if (a1 - b0 <= tol * n || b1 - a0 <= tol * n) return false; } return true; };
    const quadSvg = (el) => { const b = el.getBBox(); const m = el.getScreenCTM(); const pt = (x, y) => [m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f]; return [pt(b.x, b.y), pt(b.x + b.width, b.y), pt(b.x + b.width, b.y + b.height), pt(b.x, b.y + b.height)]; };
    const quadHtml = (el) => { const r = el.getBoundingClientRect(); return [[r.left, r.top], [r.right, r.top], [r.right, r.bottom], [r.left, r.bottom]]; };
    const inside = (q, r) => q.every(([x, y]) => x >= r.left - tol && x <= r.right + tol && y >= r.top - tol && y <= r.bottom + tol);
    // checkVisibility() reports display:none SVG groups as visible in Chromium, so walk the computed style instead
    const vis = (el) => { for (let x = el; x && x.nodeType === 1; x = x.parentElement) { const cs = getComputedStyle(x); if (cs.display === 'none' || cs.visibility === 'hidden' || +cs.opacity === 0) return false; } return true; };
    const problems = []; let count = 0; const shapes: { id: string; polys: number[][][]; grounds: number[][] }[] = [];
    for (const stage of document.querySelectorAll('.iso-stage')) {
      if (!vis(stage) || !stage.getBoundingClientRect().width) continue; const svg = stage.querySelector('svg.iso-svg'); if (!svg) continue;
      const sr = stage.getBoundingClientRect(), dr = svg.getBoundingClientRect(); const L = [];
      const name = (el) => (el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
      svg.querySelectorAll('.pl > rect:first-child, .lb > rect, .iso-sign rect:not(.chip, .tap)').forEach((el) => { const host = el.closest('.pl, .lb, .iso-sign') || el; if (!vis(el)) return; L.push({ q: quadSvg(el), what: (host.classList.contains('pl') ? 'plate ' : host.classList.contains('lb') ? 'conduit label ' : 'signpost ') + name(host), clip: true }); });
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
      // a platform is named by its signpost (feedback 9), which says its name first
      const signs = [...svg.querySelectorAll('.iso-sign text:not(.chip)')].map((t) => (t.textContent || '').trim()).filter(Boolean);
      svg.querySelectorAll('.iso-p').forEach((g) => { const ti = g.querySelector('title')?.textContent || ''; if (signs.some((n) => ti.startsWith(n))) return;
        /* one object per entity: a cluster's district on a later step is that cluster, named once on its first (data-entity) */ const ent = g.getAttribute('data-entity') || ''; if (ent && signs.some((n) => ent.endsWith(':' + n))) return; const top = g.querySelector('polygon[class^="qt"]'); if (!top) return; const m = top.getScreenCTM(); const P = [...top.points].map((p) => [m.a * p.x + m.c * p.y + m.e, m.b * p.x + m.d * p.y + m.f]);
        if (!grounds.some((q) => inPoly(P, q))) problems.push(`${id}: a platform with no model and no label (${(g.querySelector('title')?.textContent || 'untitled').slice(0, 40)})`); });
      // shortened text: a conduit label or platform name never, any label never with ".."
      svg.querySelectorAll('.lb text, .iso-sign text:not(.chip), .pl > text').forEach((t) => { if (!vis(t)) return; const s = (t.textContent || '').trim(); const what = t.closest('.iso-sign') ? 'signpost' : t.closest('.lb') ? 'conduit label' : 'plate';
        if (/\.\.$/.test(s) || (what !== 'plate' && /…$/.test(s))) problems.push(`${id}: ${what} ${s} is shortened`); });
      // overflow goes to the drawing's side panel, never a table
      const words = [stage.querySelector('.iso-note')?.textContent || '', ...[...stage.querySelectorAll('[aria-label], text')].map((e) => e.getAttribute('aria-label') || e.textContent || '')];
      for (const w of words) if (/\btable\b/i.test(w)) problems.push(`${id}: sends the reader to a table (${w.trim().slice(0, 60)})`);
      // the drawing's shape, in its own units: its platform tops and model ground points, sampled in Node by geo.ts inkOf
      const polys = [...svg.querySelectorAll('.iso-p polygon[class^="qt"]')].map((g) => [...(g as SVGPolygonElement).points].map((p) => [p.x, p.y]));
      const feet = [...svg.querySelectorAll('.iso-n > use')].map((u) => { const m = /translate\(([-\d.]+),([-\d.]+)\)(?: scale\(([\d.]+)\))?/.exec(u.getAttribute('transform') || ''); return m ? [+m[1], +m[2], +(m[3] || 1)] : null; }).filter(Boolean) as number[][];
      shapes.push({ id, polys, grounds: feet });
      // R8-28 (RC39): a label is read at the framing the drawing opens in: no visible label text is drawn under MIN_PX tall
      // (a temporary environment zoomed out to 5 px labels)
      svg.querySelectorAll('.pl > text, .lb text, .iso-sign text:not(.chip)').forEach((t) => { if (!vis(t) || !(t.textContent || '').trim()) return; const h = t.getBoundingClientRect().height; if (h > 0 && h < minPx) problems.push(`${id}: label ${(t.textContent || '').trim().slice(0, 30)} is ${h.toFixed(1)} px tall, under ${minPx} px`); });
      for (let i = 0; i < L.length; i++) for (let j = i + 1; j < L.length; j++) if (!(L[i].clip === false && L[j].clip === false) && sat(L[i].q, L[j].q)) problems.push(`${id}: ${L[i].what} overlaps ${L[j].what}`);
    }
    return { count, problems, shapes };
  }, [tolerance, minPx] as [number, number]);
  const { count, problems, shapes } = r;
  for (const sh of shapes) {
    const { aspect, ink } = inkOf(sh.polys, sh.grounds.map(([x, y, k]) => silhouette(x, y, k)));
    if (aspect > SHAPE.aspect) problems.push(`${sh.id}: the drawing is ${aspect.toFixed(1)}:1, wider than ${SHAPE.aspect}:1`);
    if (ink < SHAPE.ink) problems.push(`${sh.id}: the drawing inks ${(ink * 100).toFixed(0)}% of its box, under ${SHAPE.ink * 100}%: a thin line`);
  }
  return { count, problems };
}
