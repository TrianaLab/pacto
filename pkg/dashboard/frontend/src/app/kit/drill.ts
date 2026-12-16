// drill() (maintainer feedback 5, 2026-12-16): the one drill-down pattern. The essentials stay on the page; a figure
// opens its chart or list filtered to the object, an event its Audit log record, a count the list behind it. Every such
// link carries where it came from (from: the address, fl: its name), so the page it opens offers the way back
// (DrillBack.svelte: one line above the page, Escape or the browser's back). Only an in-app address is ever a way back.
export type From = { label: string; href?: string };

export function drill(href: string, from: From): string {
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
