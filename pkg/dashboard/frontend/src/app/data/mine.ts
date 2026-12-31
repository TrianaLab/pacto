// The versions this person published in this tab, as "svc@ver" (r4 C1): To decide lists their decisions first. Kept in
// sessionStorage, so a reload keeps them and another tab or person never sees them.
const KEY = 'pacto-mine';
// a published reference's service and version: ".../payments-webhooks:1.9.0@sha256:…"
const nv = (ref: string) => /([^/:@]+):([^/:@]+)(?:@|$)/.exec(ref.replace(/^oci:\/\//, ''));
export function mineSet(): Set<string> {
  try { return new Set(JSON.parse(sessionStorage.getItem(KEY) || '[]') as string[]); } catch { return new Set(); }
}
export function markMine(refs: string[]) {
  const s = mineSet();
  for (const r of refs) { const m = nv(r); if (m) s.add(`${m[1]}@${m[2]}`); }
  try { sessionStorage.setItem(KEY, JSON.stringify([...s].slice(-50))); } catch { /* storage off: the order is the usual one */ }
}
