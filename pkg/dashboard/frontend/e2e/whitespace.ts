import type { Page } from '@playwright/test';
import { familyOf } from '../src/app/data/api/findings';
import type { ProductAttentionList } from '../src/lib/api';

// The whitespace check (#600 M15o): a drawing that is mostly empty space reads as broken. For every fitted focus
// drawing (svg.fsvg[data-fit], every drill drawing) and every open drill it fails when
//   - the ink (the union of the drawing's shapes and text) covers less than MIN_INK of the drawing's area, or leaves
//     more than MAX_SIDE of its width or height empty on one side;
//   - the drill panel leaves more than MAX_SIDE of its body empty below its content (the panel is sized to its content);
//   - a drill that names findings opens with no explanation expanded (.dcause with its cause and next step on screen).
export const MIN_INK = 0.3;
export const MAX_SIDE = 0.35;

export async function whitespaceCheck(page: Page, { minInk = MIN_INK, maxSide = MAX_SIDE } = {}): Promise<string[]> {
  return page.evaluate(([minI, maxS]) => {
    const out: string[] = [];
    const vis = (el: Element) => { for (let x: Element | null = el; x; x = x.parentElement) { const cs = getComputedStyle(x); if (cs.display === 'none' || cs.visibility === 'hidden' || +cs.opacity === 0) return false; } return true; };
    const union = (els: Element[]) => {
      let l = Infinity, t = Infinity, r = -Infinity, b = -Infinity;
      for (const e of els) { const q = e.getBoundingClientRect(); if (!q.width && !q.height) continue; l = Math.min(l, q.left); t = Math.min(t, q.top); r = Math.max(r, q.right); b = Math.max(b, q.bottom); }
      return r > l ? { l, t, r, b } : null;
    };
    const pct = (n: number) => `${Math.round(n * 100)}%`;
    for (const svg of document.querySelectorAll<SVGSVGElement>('svg.fsvg[data-fit], .drill svg.fsvg')) {
      if (!vis(svg)) continue;
      const box = svg.getBoundingClientRect(); if (!box.width || !box.height) continue;
      const ink = union([...svg.querySelectorAll('rect, text, path, circle')].filter((e) => !e.closest('defs, marker') && vis(e)));
      const name = svg.closest('[aria-label]')?.getAttribute('aria-label') ?? 'drawing';
      if (!ink) { out.push(`${name}: the drawing has no ink`); continue; }
      const share = ((Math.min(ink.r, box.right) - Math.max(ink.l, box.left)) * (Math.min(ink.b, box.bottom) - Math.max(ink.t, box.top))) / (box.width * box.height);
      if (share < minI) out.push(`${name}: its content covers ${pct(share)} of the drawing, under ${pct(minI)}`);
      const sides: [string, number][] = [['left', (ink.l - box.left) / box.width], ['right', (box.right - ink.r) / box.width], ['top', (ink.t - box.top) / box.height], ['bottom', (box.bottom - ink.b) / box.height]];
      for (const [s, g] of sides) if (g > maxS) out.push(`${name}: ${pct(g)} of the drawing is empty on the ${s}, over ${pct(maxS)}`);
    }
    const drill = document.querySelector<HTMLElement>('.drill');
    if (drill && vis(drill)) {
      const body = drill.querySelector<HTMLElement>('.drill-body'), stage = drill.querySelector<HTMLElement>('.dstage');
      if (body && stage && body.scrollHeight <= body.clientHeight + 1) {
        const b = body.getBoundingClientRect(), c = union([...stage.children]);
        if (c && (b.bottom - c.b) / b.height > maxS) out.push(`drill: ${pct((b.bottom - c.b) / b.height)} of the panel is empty below its content`);
      }
      // a drill that names findings answers on open: its cause and next step are on screen without a click
      const counts = /\b[1-9]\d* (?:findings?|conformance checks?) fails?\b/.test(drill.querySelector('.lede')?.textContent ?? '');
      if (counts) {
        const on = (sel: string) => { const e = drill.querySelector(sel); if (!e || !vis(e)) return false; const r = e.getBoundingClientRect(); return r.height > 0 && r.top >= 0 && r.bottom <= innerHeight; };
        if (!on('.dcause .dc-why')) out.push('drill: opens with no cause on screen');
        if (!on('.dcause .dc-next')) out.push('drill: opens with no next step on screen');
      }
    }
    return out;
  }, [minInk, maxSide] as const);
}

// One finding of each family the fleet holds (the finding catalog, data/api/findings.ts), to open its drill.
type Item = NonNullable<ProductAttentionList['items']>[number];
type Win = Window & { __pactoServe: (m: string, p: string) => Promise<{ body: string }> };

export async function oneOfEachFamily(page: Page): Promise<Item[]> {
  const items = await page.evaluate(async () => JSON.parse((await (window as unknown as Win).__pactoServe('GET', '/api/fleet/attention?limit=500')).body).items as Item[]);
  const seen = new Map<string, Item>();
  // worst first (an info finding only where a family has nothing worse), one per family for services and one per family
  // and kind for an entity that is no service (an external system, a source: its drill is keyed by kind and key)
  const RANK: Record<string, number> = { error: 0, warning: 1, info: 2 };
  for (const it of items.slice().sort((a, b) => RANK[a.severity] - RANK[b.severity])) {
    const k = it.service ? familyOf(it.category) : `${familyOf(it.category)}:${it.entity?.kind}`;
    if (!seen.has(k)) seen.set(k, it);
  }
  return [...seen.values()];
}
