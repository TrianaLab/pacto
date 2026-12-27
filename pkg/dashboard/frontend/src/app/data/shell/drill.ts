// The one finding set a drill explains (R10-05, RC21, lane shell). Every door (a Home map mark, a Home Problems row, a
// service's status strip, an entity page's Why?, the palette) opens ?drill=<key>, and the drill explains the subject's OWN
// findings, read once per subject in every environment (drillAttention / drillEntAttention): the page that opened it never
// feeds its own list in, so Home (which holds the fleet's scoped list) and a service page can no longer explain one finding
// with two cause lists, two counts or two environments. The page's list only resolves the bare range alias (?drill=range),
// which names no subject to read.
import { parseDrill } from '../api/findings.ts';
import { rankOf } from '../states.ts';
import type { ProductAttentionList } from '../../../lib/api.ts';
import { drillItems, type DrillMatch } from '../api/home.ts';

type AttItem = NonNullable<ProductAttentionList['items']>[number];
// worst first, so the cause the drill opens on is the one that matters most
// (pkg/facts States severity.rank, RC06)
export const worstFirst = <T extends { severity?: string }>(a: readonly T[]): T[] => a.slice().sort((x, y) => rankOf('severity.rank', x.severity) - rankOf('severity.rank', y.severity));

// subjectOf: what a drill key reads its findings for ('' for the bare range alias, which names none)
export function subjectOf(key: string): { ent: string; svc: string } {
  const d = parseDrill(key);
  return { ent: d.ent ? key : '', svc: d.ent ? '' : d.svc };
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
