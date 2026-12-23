// drill() (maintainer feedback 5, 2026-12-16): the one drill-down pattern. The essentials stay on the page; a figure
// opens its chart or list filtered to the object, an event its Audit log record, a count the list behind it. Every such
// link carries where it came from (from: the address, fl: its name), so the page it opens offers the way back
// (DrillBack.svelte: one line above the page, Escape or the browser's back). Only an in-app address is ever a way back.
// Every drill link carries the scope too (kit/scope.ts scoped), so the list it opens is the one the count was read from.
import { scoped } from './scope.ts';
export type From = { label: string; href?: string };

export function drill(to: string, from: From): string {
  const href = scoped(to);
  const back = from.href ?? location.hash;
  if (!back.startsWith('#/') || !from.label) return href;
  const [base, qs = ''] = href.split('?');
  const p = new URLSearchParams(qs);
  p.set('from', back);
  p.set('fl', from.label);
  return `${base}?${p}`;
}

// backOf: the way back the address carries, or null; a value that is not an in-app address is ignored, so a crafted
// link can never turn the back line into a link elsewhere
export function backOf(q: URLSearchParams): { href: string; label: string } | null {
  const href = q.get('from') ?? '', label = q.get('fl') ?? '';
  return href.startsWith('#/') && !href.startsWith('#//') && label ? { href, label } : null;
}

// The targets of the three drills, so no page builds its own: a figure opens its run records (Metrics) filtered to the
// object, an event opens its Audit log record. A count opens the list it counts, which only its page knows: pass that
// list's address to kit/Num.
export type FigFilter = { svc?: string; env?: string; window?: string };
export const figHref = (metric: string, f: FigFilter = {}) => `#/metrics/runs?${new URLSearchParams({ metric, window: f.window ?? '90', ...(f.svc ? { svc: f.svc } : {}), ...(f.env ? { env: f.env } : {}) })}`;
export const eventHref = (digest: string) => `#/audit?${new URLSearchParams({ focus: digest })}`;

// R4-18 (RC33): the way back returns to where the person was. A drill link remembers the page's scroll position when it is
// followed; going back from the page it opened (its Back line, Escape or the browser's back) lands there once the page
// has drawn tall enough, never at the top. A frame per try, for at most two seconds (memory: a restore needs a frame).
const DRILL_Y = 'pacto-drill-y';
const ys = (): Record<string, number> => { try { return JSON.parse(sessionStorage.getItem(DRILL_Y) || '{}'); } catch { return {}; } };
export function rememberY(hash: string, y: number) { try { sessionStorage.setItem(DRILL_Y, JSON.stringify({ ...ys(), [hash]: y })); } catch { /* storage off: back lands at the top */ } }
// restoreY: the position to restore when moving from prev to next: next is prev's way back and next was left at a position
export function restoreY(prev: string, next: string): number | null {
  const i = prev.indexOf('?'), back = i < 0 ? null : backOf(new URLSearchParams(prev.slice(i + 1)));
  return back && back.href === next ? ys()[next] ?? null : null;
}
if (typeof window !== 'undefined' && !(window as { __pactoDrillY?: boolean }).__pactoDrillY) {
  (window as { __pactoDrillY?: boolean }).__pactoDrillY = true;
  let prev = location.hash;
  document.addEventListener('click', (e) => { const a = (e.target as Element | null)?.closest?.('a[href*="fl="]'); if (a) rememberY(location.hash, scrollY); }, true);
  addEventListener('hashchange', () => {
    const y = restoreY(prev, location.hash); prev = location.hash;
    if (y == null) return;
    const until = Date.now() + 2000;
    const go = () => { if (document.documentElement.scrollHeight >= y + innerHeight || Date.now() > until) scrollTo(0, y); else requestAnimationFrame(go); };
    requestAnimationFrame(() => requestAnimationFrame(go));
  });
}
