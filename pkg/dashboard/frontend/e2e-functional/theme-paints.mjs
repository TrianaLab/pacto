// What a theme switch must repaint (maintainer 2026-12-20: the 2D maps kept the old theme until a reload), shared by the
// journey (journeys/theme.spec.ts) and the detector job (theme-repaint.mjs). src/lib/theme.ts is the rule under test.

// [route, the drawings on it, what they are]: the drawings of e2e/drawings.spec.ts plus the service builder's scene
export const ROUTES = [
  ['#/', '[data-tour="fleet-map"] canvas', 'the 2D fleet map on Home'],
  ['#/teams/payments', '[data-tour="fleet-map"] canvas', "the 2D fleet map on a team's page"],
  ['#/domains/payments', '.iso-stage svg, [data-tour="fleet-map"] canvas', "the drawing on a domain's page, its district ground and signposts"],
  ['#/services/payments-service', '.iso-stage svg.iso-svg, .svc-lad svg', "a service's isometric model, label plates and ladder"],
  ['#/offerings/postgresql', '.iso-stage svg.iso-svg', "an offering's isometric model"],
  ['#/delivery', '.lm-card svg', 'the Delivery ladders, their steps, gate barriers and Legend'],
  ['#/build/path', '.metro svg, svg.metro', 'the platform map on Path to production'],
  ['#/build/service/payments-webhooks?env=test', '.iso-stage svg', 'the service builder scene'],
  ['#/metrics', 'svg.lc, svg.fig', 'the Metrics charts'],
];

// paints({ sel, was }), run in the page: what the drawings under sel paint, against the --c-* token values that differ
// between the theme the page was in (was) and the other one. The canvas map is read by its pixels, an SVG drawing by
// the computed fill and stroke of its shapes, both reduced to sRGB through a canvas so a hex token, an rgb() and a
// color-mix() compare alike. oldHits > 0 is a stale colour; newHits > 0 is the new theme painted.
export function paints({ sel, was }) {
  const c1 = document.createElement('canvas'); c1.width = c1.height = 1;
  const x1 = c1.getContext('2d', { willReadFrequently: true });
  const rgb = (v) => { x1.clearRect(0, 0, 1, 1); x1.fillStyle = '#000'; x1.fillStyle = v; x1.fillRect(0, 0, 1, 1); const d = x1.getImageData(0, 0, 1, 1).data; return d[3] < 255 ? '' : `${d[0]},${d[1]},${d[2]}`; };
  // the --c-* tokens of a theme, resolved on a probe scoped to it
  const tokens = (t) => {
    const p = document.createElement('div'); p.dataset.theme = t; document.body.append(p);
    const cs = getComputedStyle(p), out = new Set();
    for (const s of document.styleSheets) { let rules; try { rules = s.cssRules; } catch { continue; } for (const r of rules) if (r instanceof CSSStyleRule) for (const k of r.style) if (k.startsWith('--c-')) { const v = rgb(cs.getPropertyValue(k).trim()); if (v) out.add(v); } }
    p.remove(); return out;
  };
  const A = tokens(was), B = tokens(was === 'light' ? 'dark' : 'light');
  const oldOnly = new Set([...A].filter((v) => !B.has(v))), newOnly = new Set([...B].filter((v) => !A.has(v)));
  const els = [...document.querySelectorAll(sel.split(', ').map((s) => `main .view.on ${s}`).join(', '))].filter((e) => e.getBoundingClientRect().width > 0);
  let oldHits = 0, newHits = 0; const colors = [];
  for (const e of els) {
    if (e instanceof HTMLCanvasElement) {
      const d = e.getContext('2d').getImageData(0, 0, e.width, e.height).data;
      let o = 0, n = 0;
      for (let i = 0; i < d.length; i += 4 * 3) { if (d[i + 3] < 255) continue; const v = `${d[i]},${d[i + 1]},${d[i + 2]}`; if (oldOnly.has(v)) o++; if (newOnly.has(v)) n++; }
      // antialiasing can blend a pixel onto an old token by chance: a stale canvas paints thousands
      oldHits += o > n / 50 ? o : 0; newHits += n;
      colors.push(`canvas:${o}/${n}`);
    } else {
      for (const s of e.querySelectorAll('rect, path, circle, ellipse, polygon, polyline, line, text')) {
        const cs = getComputedStyle(s);
        if (cs.display === 'none' || cs.visibility === 'hidden') continue;
        for (const p of [cs.fill, cs.stroke]) if (p && p !== 'none' && !p.startsWith('url(')) { const v = rgb(p); if (!v) continue; if (oldOnly.has(v)) oldHits++; if (newOnly.has(v)) newHits++; colors.push(v); }
      }
    }
  }
  return { n: els.length, oldHits, newHits, colors: [...new Set(colors)].sort() };
}
