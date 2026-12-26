// The facts layer's conventions (unified audit round 6, lane sources). Every data/ module that owns a domain fact exports
// a FACT descriptor (or FACTS, a list) next to its selector, and this registry discovers them by glob over data/**, so a
// lane adds data/<lane>/*.ts (data/shell/, data/builder/, data/flows/, data/ax/) without editing a shared list:
//   - one exported selector per fact, over ONE server read (data/core.ts cached, keyed per snapshot and memoized);
//   - aggregates (counts, tallies, per-environment status, gate lists) are computed server-side (pkg/dashboard) and paged
//     at the 10k-service scale: the selector returns {rows, total, unit, scope} and total is the server's figure;
//   - views read the selector; facts.arch.test.ts fails a view that re-derives a fact (raw, perm, count, derive, await).
// facts.registry.test.ts iterates facts() and holds every registered fact to the invariant of its kind, so a new fact
// cannot skip it. Only tests import this module (it loads every data/ module eagerly).
export type FactKind = 'count' | 'permission' | 'status' | 'pending' | 'read' | 'name' | 'gates';
export type Fact = {
  id: string;
  kind: FactKind;
  // the exported selector that answers it, as module#export
  selector: string;
  // the one server read it is computed from ('' for a fact computed from the person's session or the write registry)
  read: string;
  // the data attributes of the surfaces that show it (a heading, chip, badge, live region, dialog, Code)
  surfaces: string[];
};
type Mod = { FACT?: Fact; FACTS?: readonly Fact[] };
export function facts(): Fact[] {
  const mods = import.meta.glob(['./**/*.ts', '!./**/*.test.ts', '!./**/*.typetest.ts', '!./factRegistry.ts'] as never, { eager: true } as never) as Record<string, Mod>;
  // a module a test replaced (vi.mock) throws on an export it does not define: it registers nothing
  const of = (m: Mod, k: keyof Mod) => { try { return m[k]; } catch { return undefined; } };
  return Object.entries(mods).filter(([p]) => !p.endsWith('.test.ts')).flatMap(([, m]) => [...(of(m, 'FACT') ? [of(m, 'FACT') as Fact] : []), ...((of(m, 'FACTS') as readonly Fact[] | undefined) ?? [])]);
}
