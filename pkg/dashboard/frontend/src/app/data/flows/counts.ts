// The flows' counts (unified audit round 6, R6-04, RC12): a count a flow page says is computed once here, over the scope
// the page shows, so a sentence never counts the whole catalog beside a filtered grid ("You can add 1 of the 25" under a
// category that holds 3).
import { offeringCounts, offeringCountSaid, type Catalog, type Off } from '../api/offerings.ts';

// offeringCountsIn: what the person can add and the declared total, over the offerings a filter keeps (no filter: the
// catalog's own figures, which count past the page read here); the sentence names the filter it counts in
export function offeringCountsIn(catalog: Catalog, can: readonly Off[], cannot: readonly Off[], keep: ((o: Off) => boolean) | null, label = ''): { all: number; mine: number; said: string } {
  if (!keep) { const f = offeringCounts(catalog); return { all: f.all, mine: f.mine, said: offeringCountSaid(f) }; }
  const mine = can.filter(keep).length, all = mine + cannot.filter((o) => keep(o) && o.prov === 'declared').length;
  // R8-36: one offering reads "the one offering", never "you can add it offering"
  const which = mine === all ? (all === 1 ? 'the one offering' : `all ${all} offerings`) : `${mine} of the ${all} offerings`;
  const said = !all ? `The platform offers nothing in ${label} yet.` : `In ${label}, you can add ${which} the platform offers${mine < all ? '; the rest are under Not available to you' : ''}.`;
  return { all, mine, said };
}

// listOf (R7, RC12): rows and their count as one {rows, total}, so a heading counts exactly the rows it heads; total: the
// server's own count when the rows are one page of more
export type Rows<T> = { rows: T[]; total: number };
export const listOf = <T>(r: readonly T[] | null | undefined, total?: number): Rows<T> => ({ rows: [...(r ?? [])], total: total ?? r?.length ?? 0 });
// pageHoldsAll: the catalog read lists every declared offering the platform counts (no page past this one)
export const pageHoldsAll = (cat: Pick<Catalog, 'offTotal' | 'offerings'>) => cat.offTotal <= cat.offerings.filter((o) => o.prov === 'declared').length;

// the offerings a person can request (one page of them, the server's total) and the declared and found ones they cannot,
// counted past the page (the registry's figures) unless a filter narrows what is counted
export function requestable(catalog: Catalog, O: readonly Off[]): { offerings: Off[]; total: number } {
  const isReq = (o: Off) => o.prov === 'declared' && !!o.requestable;
  return catalog.req ?? { offerings: O.filter(isReq), total: O.filter(isReq).length };
}
export function cannotCounts(catalog: Catalog, cannot: readonly Off[], filtered: boolean): { declared: number; found: number; total: number } {
  const f = offeringCounts(catalog), whole = !!catalog.req && !filtered;
  const decl = cannot.filter((o) => o.prov === 'declared').length, found = cannot.length - decl;
  const declared = whole ? Math.max(decl, f.all - f.mine) : decl, fnd = whole ? Math.max(found, f.found) : found;
  return { declared, found: fnd, total: declared + fnd };
}
// Settings: the fields its schema holds past the named groups, how many settings a search matches, and the pending
// changes one group holds
export const restCount = (rest: readonly { fields: readonly unknown[] }[]) => rest.reduce((n, g) => n + g.fields.length, 0);
export function settingMatches<I, F>(shown: readonly I[], rest: readonly { fields: readonly F[] }[], hit: (i: I) => boolean, item: (f: F) => I, find: string): number {
  return shown.filter(hit).length + (find.trim() ? rest.reduce((n, g) => n + g.fields.map(item).filter(hit).length, 0) : 0);
}
export const pendingIn = (pending: readonly (readonly [string, ...unknown[]])[], keys: readonly { key: string }[]) => pending.filter(([k]) => keys.some((it) => it.key === k)).length;
// checksSaid: a wizard's Checks line, counted from the one list of checks and the ones that wait (R9 M-F1): 'N of M pass;
// K checks wait for your choices', or what is left to fix
export const fixSaid = (errs: readonly unknown[]) => `${listOf(errs).total === 1 ? '1 thing' : `${listOf(errs).total} things`} to fix`;
export function checksSaid(checks: readonly unknown[], waiting: number): string {
  const all = listOf(checks).total;
  return `${all - waiting} of ${all} pass${waiting ? `; ${waiting === 1 ? '1 check waits' : `${waiting} checks wait`} for your choices` : ''}`;
}
// pendingIn2: how many changes wait across two lists of them, counted once (the Offerings page's waiting line)
export const pendingIn2 = (a: readonly unknown[], b: readonly unknown[]) => listOf(a).total + listOf(b).total;
