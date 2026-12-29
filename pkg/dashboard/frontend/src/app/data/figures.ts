// The figure registry (round 3 W12, W08, RC12): one selector per figure, with its scope and its order. Every
// header, footer, drawing, fold, badge, pager and live region that shows one of these figures reads it here and marks its
// element with figAttrs (data-fig, data-fig-scope), so the cross-route e2e detector (e2e-functional/r4-facts-figs.mjs)
// fails when the same figure in the same scope shows two values. A sum is computed from its parts' selectors, never on
// its own, and figures.test.ts asserts sum == parts for every registered sum, at demo size and at scale.
// scope: person (the reader's own work, whatever the page shows), view (what the page's scope, lens and filters keep),
// fleet (everything Pacto reads) or object (one entity: its key goes in the scope key).

// (round 10, S0) the figures are the count registry's facts (data/facts.registry.ts): one key, one scope, one read (the unit is the fact answer's)
import { REGISTRY as FIGURES, type FactKey, type FactDef, type FactScope } from './facts.registry.ts';
export { FIGURES };
export type FigScope = FactScope;
export type FigDef = FactDef;
export type FigId = FactKey;

// the attributes a figure's element carries: the detector compares data-fig values per data-fig-scope
export const figAttrs = (id: FigId, key = '') => ({ 'data-fig': id, 'data-fact': id, 'data-fig-scope': FIGURES[id].scope + (key ? `:${key}` : '') });


// coverageSaid (R4-09, RC60): observed coverage, the one rule for every place that says it. A source that did not answer
// may hold what Pacto cannot observe, so with any source silent the coverage is unknown, said with how many are silent,
// never a percent of the sources that answered (it read 100% beside 3 silent sources).
// (R9-12, RC60) read: how many services and links Pacto read for the match; 0 of 0 is never partial: an empty fleet has
// nothing to observe yet, said so, never "part of the fleet could not be read (0% of what was read)"
export function coverageSaid(coverage: number | null | undefined, partial: boolean, sources: { total: number; down: number } | null | undefined, read?: number): string {
  if (read === 0 && !sources?.down) return 'nothing to observe yet: Pacto reads no service here';
  // one figure, one place (2026-12-29): which sources did not answer, and how many, is Data sources' (its home)
  if (sources?.down) return 'observed coverage unknown: some data sources did not answer';
  if (coverage == null) return 'observed coverage unknown';
  return partial ? `observed coverage unknown: part of the fleet could not be read (${coverage}% of what was read)` : `${coverage}% observed coverage`;
}

// offeringFacts: the catalog's served figures (pkg/facts offerings.*: the declared offerings, those the reader may add and
// may not, what Pacto found running, and all of them: the sum of the three) over one interface category and family ('' every
// one); null while read
import { fact } from './fact.svelte.ts';
// offeringScope: the catalog figures' scope over Offerings' filters (pkg/facts offeringFilter): <category>|<family>, and
// |<origin> once the Source filter names one (starter, own)
export const offeringScope = (cat = '', fam = '', src = ''): { object?: string } => (cat || fam || src ? { object: src ? `${cat}|${fam}|${src}` : `${cat}|${fam}` } : {});
export function offeringFacts(cat = '', fam = '', src = '') {
  const o = offeringScope(cat, fam, src);
  return { declared: fact('offerings.declared', o), requestable: fact('offerings.requestable', o), unavailable: fact('offerings.unavailable', o), found: fact('offerings.found', o), all: fact('offerings.all', o) };
}
