// The counting primitives (R10 S0, RC12): data/ only (facts.arch.test.ts 'helper' fails a view calling them). A view reads a
// named selector built on them, so a figure and the rows it heads are one answer. Their own module, with no import, so the
// registry and the lane fact modules it spreads (shell/facts.ts) share one definition without a load cycle.
export type Rows<T> = readonly T[] | null | undefined;
export const countOf = <T>(rows: Rows<T>) => rows?.length ?? 0;
export const countWhere = <T>(rows: Rows<T>, p: (x: T) => unknown) => (rows ?? []).filter(p).length;
export const sumOf = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);
// sectionFigs: a contract's sections and the declared ones (a service page's and a contract page's completeness alike)
export const sectionFigs = (c: Rows<readonly [string, string]>) => ({ sections: countOf(c), declared: countWhere(c, ([, s]) => s === 'declared') });
// envFigs: a revision's environments by lifetime, and the expired ones (a service page's and a contract page's alike)
export const envFigs = (E: Rows<{ lifetime?: string; expired?: boolean }>) => ({ persistent: countWhere(E, (e) => e.lifetime === 'persistent'), temporary: countWhere(E, (e) => e.lifetime === 'temporary'), expired: countWhere(E, (e) => !!e.expired) });
// restOf: the rows a list shows past its first max ("4 more")
export const restOf = <T>(rows: Rows<T>, max: number): number => Math.max(0, countOf(rows) - max);
// toneSplit: services with an error and with a warning, and the first one at its worst (a domain's, a cluster's and an
// owner's pages read this one split)
export function toneSplit<T extends { name: string; state: string }>(services: readonly T[]) {
  const err = services.filter((s) => s.state === 'err'), warn = services.filter((s) => s.state === 'warn');
  return { err, warn, worst: (err[0] ?? warn[0])?.name };
}
// listOf: rows and their count as one {rows, total}; total: the server's own count when the rows are one page of more
export type RowsOf<T> = { rows: T[]; total: number };
export const listOf = <T>(r: readonly T[] | null | undefined, total?: number): RowsOf<T> => ({ rows: [...(r ?? [])], total: total ?? r?.length ?? 0 });
