// The figure registry (round 3 W12, W08, RC12): one selector per figure, with its unit, its scope and its order. Every
// header, footer, drawing, fold, badge, pager and live region that shows one of these figures reads it here and marks its
// element with figAttrs (data-fig, data-fig-scope), so the cross-route e2e detector (e2e-functional/r4-facts-figs.mjs)
// fails when the same figure in the same scope shows two values. A sum is computed from its parts' selectors, never on
// its own, and figures.test.ts asserts sum == parts for every registered sum, at demo size and at scale.
// scope: person (the reader's own work, whatever the page shows), view (what the page's scope, lens and filters keep),
// fleet (everything Pacto reads) or object (one entity: its key goes in the scope key).
import type { Attention } from './attention.svelte.ts';

export type FigScope = 'person' | 'view' | 'fleet' | 'object';
export type FigDef = { unit: string; many?: string; scope: FigScope; order: number; what: string; parts?: readonly FigId[] };

export const FIGURES = {
  // the reader's own to-dos: the Home badge, never the page's filters (W11 RC32)
  'todo.own': { unit: 'to-do', scope: 'person', order: 0, what: 'everything that waits for you', parts: ['todo.own.decide', 'todo.own.fix', 'todo.own.review'] },
  'todo.own.decide': { unit: 'decision', scope: 'person', order: 1, what: 'decisions that wait for you' },
  'todo.own.fix': { unit: 'problem', scope: 'person', order: 2, what: 'problems your teams fix' },
  'todo.own.review': { unit: 'review', scope: 'person', order: 3, what: 'drafts and sign-offs you review' },
  // the to-do list a page draws (Home's scope, an entity's slice): Decide first, Fix, Review, in urgency order
  'todo.view': { unit: 'to-do', scope: 'view', order: 0, what: 'the to-dos this page lists', parts: ['todo.decide', 'todo.fix', 'todo.review'] },
  'todo.decide': { unit: 'decision', scope: 'view', order: 1, what: 'decisions waiting for a person' },
  'todo.fix': { unit: 'problem', scope: 'view', order: 2, what: 'problems to fix' },
  'todo.review': { unit: 'review', scope: 'view', order: 3, what: 'drafts and sign-offs to review' },
  // the fleet map's services: what Home's figure and the fleet's group labels count
  'services': { unit: 'service', scope: 'view', order: 0, what: 'services and the outside systems they call', parts: ['services.declared', 'services.inferred', 'services.external'] },
  'services.declared': { unit: 'service', scope: 'view', order: 1, what: 'services with a contract' },
  'services.inferred': { unit: 'service', scope: 'view', order: 2, what: 'services Pacto found running with no contract' },
  'services.external': { unit: 'outside system', scope: 'view', order: 3, what: 'outside systems the services call' },
  // Home's other key figures, the same numbers its Metrics section shows
  match: { unit: 'percent', scope: 'view', order: 1, what: 'of what Pacto can observe matches its contract' },
  complete: { unit: 'percent', scope: 'view', order: 2, what: 'of judged services fully described' },
  // the offering catalog: what you can add plus what you cannot is every declared offering; what Pacto found apart
  'offerings.declared': { unit: 'offering', scope: 'person', order: 0, what: 'offerings the platform declares', parts: ['offerings.requestable', 'offerings.unavailable'] },
  'offerings.requestable': { unit: 'offering', scope: 'person', order: 1, what: 'offerings you can add to your services' },
  'offerings.unavailable': { unit: 'offering', scope: 'person', order: 2, what: 'declared offerings you cannot add' },
  'offerings.found': { unit: 'offering', scope: 'person', order: 3, what: 'offerings Pacto found running with no declaration' },
  // a team's services, on every page that names the team
  'team.services': { unit: 'service', scope: 'object', order: 0, what: 'services the team owns' },
  'clusters.fleet': { unit: 'cluster', scope: 'fleet', order: 0, what: 'clusters Pacto reads' },
  'sources.fleet': { unit: 'data source', scope: 'fleet', order: 0, what: 'data sources connected' },
} as const satisfies Record<string, { unit: string; scope: FigScope; order: number; what: string; parts?: readonly string[] }>;
export type FigId = keyof typeof FIGURES;

// the attributes a figure's element carries: the detector compares data-fig values per data-fig-scope
// the rows a folded list keeps under Show more: the list's total (the server's when it pages) less the rows shown
export const moreFig = (rows: readonly unknown[], shown: number, total?: number | null): number => Math.max(0, (total ?? rows.length) - shown);
export const figAttrs = (id: FigId, key = '') => ({ 'data-fig': id, 'data-fig-scope': FIGURES[id].scope + (key ? `:${key}` : '') });
export const figDef = (id: FigId): FigDef => FIGURES[id] as FigDef;

// a sum from its parts' values: the only way a registered sum is computed
export function sumOf(id: FigId, v: Partial<Record<FigId, number | null>>): number | null {
  const parts = figDef(id).parts;
  if (!parts) return v[id] ?? null;
  const xs = parts.map((p) => v[p]);
  return xs.some((x) => x == null) ? null : xs.reduce<number>((a, x) => a + (x as number), 0);
}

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
  v[k[3]] = sumOf(k[3], v);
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
  v['services'] = sumOf('services', v);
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

// the registered facts (factRegistry.ts): every figure is a count fact, shown wherever data-fig names it
import type { Fact } from './factRegistry.ts';
export const FACTS: readonly Fact[] = (Object.keys(FIGURES) as FigId[]).map((id) => ({ id: `count.${id}`, kind: 'count', selector: 'data/figures.ts#figDef', read: 'fleetStats', surfaces: [`data-fig=${id}`] }));
