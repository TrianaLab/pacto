// The figure registry (round 3 W12, W08, RC12): one selector per figure, with its unit, its scope and its order. Every
// header, footer, drawing, fold, badge, pager and live region that shows one of these figures reads it here and marks its
// element with figAttrs (data-fig, data-fig-scope), so the cross-route e2e detector (e2e-functional/r4-facts-figs.mjs)
// fails when the same figure in the same scope shows two values. A sum is computed from its parts' selectors, never on
// its own, and figures.test.ts asserts sum == parts for every registered sum, at demo size and at scale.
// scope: person (the reader's own work, whatever the page shows), view (what the page's scope, lens and filters keep),
// fleet (everything Pacto reads) or object (one entity: its key goes in the scope key).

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

// offeringFacts: the catalog's served figures (pkg/facts offerings.*: the declared offerings, those the reader may add and
// may not, what Pacto found running) over one interface category and family ('' every one); null while read
import { fact } from './fact.svelte.ts';
export function offeringFacts(cat = '', fam = '') {
  const o = cat || fam ? { object: `${cat}|${fam}` } : {};
  return { declared: fact('offerings.declared', o, 0), requestable: fact('offerings.requestable', o, 0), unavailable: fact('offerings.unavailable', o, 0), found: fact('offerings.found', o, 0) };
}
// offeringsInSaid: the count sentence of a catalog filter, in words over the served figures
export function offeringsInSaid(all: number, mine: number, label: string): string {
  const which = mine === all ? (all === 1 ? 'the one offering' : `all ${all} offerings`) : `${mine} of the ${all} offerings`;
  return !all ? `The platform offers nothing in ${label} yet.` : `In ${label}, you can add ${which} the platform offers${mine < all ? '; the rest are under Not available to you' : ''}.`;
}
// (here: the page draws the Not available to you fold; cold test 17 M9: Build > The catalog named a section it lacks, so
// elsewhere the sentence says where that section is)
export const offeringCountSaid = (n: { all: number; mine: number }, here = true) => !n.all ? 'The platform offers nothing to add to a service yet.' :
  `You can add ${n.mine === n.all ? (n.all === 1 ? 'the one offering' : `all ${n.all} offerings`) : `${n.mine} of the ${n.all} offerings`} the platform offers to your services${n.mine < n.all ? `; the rest are under Not available to you${here ? '' : ' on Offerings'}` : ''}.`;
