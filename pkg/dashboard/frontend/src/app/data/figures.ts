// The figure registry (round 3 W12, W08, RC12): one selector per figure, with its unit, its scope and its order. Every
// header, footer, drawing, fold, badge, pager and live region that shows one of these figures reads it here and marks its
// element with figAttrs (data-fig, data-fig-scope), so the cross-route e2e detector (e2e-functional/r4-facts-figs.mjs)
// fails when the same figure in the same scope shows two values. A sum is computed from its parts' selectors, never on
// its own, and figures.test.ts asserts sum == parts for every registered sum, at demo size and at scale.
// scope: person (the reader's own work, whatever the page shows), view (what the page's scope, lens and filters keep),
// fleet (everything Pacto reads) or object (one entity: its key goes in the scope key).
import type { Attention } from './attention.svelte.ts';
import type { Catalog } from './api/offerings.ts';

// (round 10, S0) the figures are the count registry's facts (data/facts.registry.ts): one key, one unit, one scope, one read
import { REGISTRY as FIGURES, figSum, type FactKey, type FactDef, type FactScope } from './facts.registry.ts';
export { FIGURES };
export type FigScope = FactScope;
export type FigDef = FactDef;
export type FigId = FactKey;

// the attributes a figure's element carries: the detector compares data-fig values per data-fig-scope
// the rows a folded list keeps under Show more: the list's total (the server's when it pages) less the rows shown
export const moreFig = (rows: readonly unknown[], shown: number, total?: number | null): number => Math.max(0, (total ?? rows.length) - shown);
export const figAttrs = (id: FigId, key = '') => ({ 'data-fig': id, 'data-fact': id, 'data-fig-scope': FIGURES[id].scope + (key ? `:${key}` : '') });
export const figDef = (id: FigId): FigDef => FIGURES[id] as FigDef;

// a sum from its parts' values: the only way a registered sum is computed
export { figSum as sumOf };

// the to-do selector (one for the badge, the rail, the footer sum and the pager): parts from the same items the list draws
// (a replaced decision drawn, never counted), the total from the parts. keep: an entity page's slice.
type TodoItem = Attention['items'][number];
export function todoFigs(M: Pick<Attention, 'decide' | 'fix' | 'review' | 'viewOnly'> & { known?: Attention['known'] } | null, own: boolean, keep: (x: TodoItem) => boolean = () => true): Partial<Record<FigId, number | null>> {
  const k = own ? (['todo.own.decide', 'todo.own.fix', 'todo.own.review', 'todo.own'] as const) : (['todo.decide', 'todo.fix', 'todo.review', 'todo.view'] as const);
  if (!M) return { [k[0]]: null, [k[1]]: null, [k[2]]: null, [k[3]]: null };
  // a view-only person acts on nothing: nothing counts for them (the badge reads 0); the page's Fix list is their owners',
  // counted as the heading counts it (R4-08: "Fix 46" over "Fix 0 for their owners")
  const fixN = M.known?.fix === false ? null : M.fix.filter(keep).length;
  const v: Partial<Record<FigId, number | null>> = M.viewOnly ? { [k[0]]: 0, [k[1]]: own ? 0 : fixN, [k[2]]: 0 } : {
    // R4-09 (RC60): a part whose read failed is unknown (null), so the sum is unknown too, never what answered
    [k[0]]: M.known?.decide === false ? null : M.decide.filter((x) => keep(x) && !x.newer).length, [k[1]]: fixN, [k[2]]: M.review.filter(keep).length,
  };
  v[k[3]] = figSum(k[3], v);
  return v;
}

// decideFig (R6-04, RC12): the Decide figure of a page that draws its own ordered Decide list, by the one count rule
// (counted: a replaced decision is drawn and never counted); unknown when a part of its read failed
export const decideFig = (items: readonly { newer?: unknown }[], missing?: readonly string[] | null): number | null => (missing?.length ? null : items.filter((x) => !x.newer).length);

// the offering selector: one read of the catalog gives every part, and the declared total is their sum
export function offeringFigs(c: { offerings: readonly { prov: string; requestable?: boolean }[]; offTotal: number; req?: { total: number } | null; inferredOff?: number }): Partial<Record<FigId, number>> {
  const declared = c.offerings.filter((o) => o.prov === 'declared');
  const all = Math.max(c.offTotal, declared.length);
  const req = c.req?.total ?? declared.filter((o) => o.requestable).length;
  const found = c.inferredOff ?? c.offerings.filter((o) => o.prov === 'inferred').length;
  return { 'offerings.requestable': req, 'offerings.unavailable': all - req, 'offerings.declared': all, 'offerings.found': found };
}

// the fleet map's service selector: parts from the server's totals, the figure their sum
export function serviceFigs(T: { services: number; inferred: number; externals?: number } | null | undefined): Partial<Record<FigId, number | null>> {
  if (!T) return { 'services': null };
  const v: Partial<Record<FigId, number | null>> = { 'services.declared': T.services - T.inferred, 'services.inferred': T.inferred, 'services.external': T.externals ?? 0 };
  v['services'] = figSum('services', v);
  return v;
}

// coverageSaid (R4-09, RC60): observed coverage, the one rule for every place that says it. A source that did not answer
// may hold what Pacto cannot observe, so with any source silent the coverage is unknown, said with how many are silent,
// never a percent of the sources that answered (it read 100% beside 3 silent sources).
// (R9-12, RC60) read: how many services and links Pacto read for the match; 0 of 0 is never partial: an empty fleet has
// nothing to observe yet, said so, never "part of the fleet could not be read (0% of what was read)"
export function coverageSaid(coverage: number | null | undefined, partial: boolean, sources: { total: number; down: number } | null | undefined, read?: number): string {
  if (read === 0 && !sources?.down) return 'nothing to observe yet: Pacto reads no service here';
  if (sources?.down) return `observed coverage unknown: ${sources.down} of ${sources.total} data ${sources.total === 1 ? 'source' : 'sources'} did not answer`;
  if (coverage == null) return 'observed coverage unknown';
  return partial ? `observed coverage unknown: part of the fleet could not be read (${coverage}% of what was read)` : `${coverage}% observed coverage`;
}

// serviceSeverity (R4-08, RC12): how many services have an error and how many a warning at worst, from the open findings
// the map draws each service's mark from (node severity), so a page's verdict and the map beside it count the same
// services ("2 services have an error" sat beside the map's ✕11). null while the findings are unread.
export function serviceSeverity(findings: readonly { severity?: string | null; service?: string | null; entity?: { parentService?: string | null; label?: string | null } | null; label?: string | null }[] | null | undefined, svcOf: (f: never) => string): { err: number; warn: number } | null {
  if (!findings) return null;
  const worst = new Map<string, number>();
  for (const f of findings) {
    const r = f.severity === 'error' ? 2 : f.severity === 'warning' ? 1 : 0, k = svcOf(f as never);
    if (r && k) worst.set(k, Math.max(worst.get(k) ?? 0, r));
  }
  const v = [...worst.values()];
  return { err: v.filter((x) => x === 2).length, warn: v.filter((x) => x === 1).length };
}

// the catalog's offering counts (offeringFigs) and the sentence they read as
export function offeringCounts(c: Pick<Catalog, 'offerings' | 'offTotal' | 'req'> & { inferredOff?: number }): { all: number; mine: number; found: number } {
  const v = offeringFigs(c);
  return { all: v['offerings.declared']!, mine: v['offerings.requestable']!, found: v['offerings.found']! };
}
// (here: the page draws the Not available to you fold; cold test 17 M9: Build > The catalog named a section it lacks, so
// elsewhere the sentence says where that section is)
export const offeringCountSaid = (n: { all: number; mine: number }, here = true) => !n.all ? 'The platform offers nothing to add to a service yet.' :
  `You can add ${n.mine === n.all ? (n.all === 1 ? 'the one offering' : `all ${n.all} offerings`) : `${n.mine} of the ${n.all} offerings`} the platform offers to your services${n.mine < n.all ? `; the rest are under Not available to you${here ? '' : ' on Offerings'}` : ''}.`;
