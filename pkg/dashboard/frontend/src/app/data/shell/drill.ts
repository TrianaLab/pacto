// The one finding set a drill explains (R10-05, RC21, lane shell). Every door (a Home map mark, a Home Problems row, a
// service's status strip, an entity page's Why?, the palette) opens ?drill=<key>, and the drill explains the subject's OWN
// findings, read once per subject in every environment (drillAttention / drillEntAttention): the page that opened it never
// feeds its own list in, so Home (which holds the fleet's scoped list) and a service page can no longer explain one finding
// with two cause lists, two counts or two environments. The page's list only resolves the bare range alias (?drill=range),
// which names no subject to read.
import type { ProductAttentionList } from '../../../lib/api.ts';
import { drillItems, type DrillMatch } from '../api/home.ts';

type AttItem = NonNullable<ProductAttentionList['items']>[number];
// worst first, so the cause the drill opens on is the one that matters most
const RANK: Record<string, number> = { error: 0, warning: 1, info: 2 };
export const worstFirst = <T extends { severity?: string }>(a: readonly T[]): T[] => a.slice().sort((x, y) => (RANK[x.severity ?? ''] ?? 3) - (RANK[y.severity ?? ''] ?? 3));

// subjectOf: what a drill key reads its findings for ('' for the bare range alias, which names none)
export function subjectOf(key: string): { ent: string; svc: string } {
  const ent = key.startsWith('ent:') ? key : '';
  return { ent, svc: ent ? '' : key.split(':')[1] || '' };
}
// drillSet: the drill's finding set, from the subject's own read (own: undefined while it reads, null when it failed);
// page: the opening page's list, read only for a key that names no subject
export function drillSet(key: string, own: readonly AttItem[] | null | undefined, page?: readonly AttItem[]): DrillMatch | null {
  if (!key) return null;
  const s = subjectOf(key);
  const items = s.ent || s.svc ? [...(own ?? [])] : [...(page ?? [])];
  const m = drillItems(key, items);
  return m ? { ...m, items: worstFirst(m.items) } : null;
}

// observedCallers (R11-05, RC21): who calls an external system as Pacto reads it, declared and observed alike (the entity's
// consumers, the set its finding sentence names): the neighbourhood carries declared edges only, so "Affects" read from it
// alone said "no caller Pacto sees" under a sentence naming two callers
import { api } from '../../../lib/api.ts';
import { cached } from '../core.ts';
export const observedCallers = (key: string): Promise<string[]> =>
  cached(`drill:ext-callers:${key}`, () => api.fleetEntityDetail('external', key)).then((d) => ((d as { external?: { external?: { consumers?: string[] | null } } }).external?.external?.consumers ?? []));
// affects: the callers a cause names, the union of the declared edges and the observed consumers, each once, in order
export const affects = (declared: readonly { label: string }[], observed: readonly string[]): { label: string }[] => {
  const seen = new Set<string>(); const out: { label: string }[] = [];
  for (const l of [...declared.map((d) => d.label), ...observed]) if (l && !seen.has(l)) { seen.add(l); out.push({ label: l }); }
  return out;
};
