/**
 * The fleet's two figures (509-S12): the declared <-> observed match and contract
 * completeness, as the Overview and Metrics say them, and their weekly trend from the
 * coverage records of /api/stats. Pure and small, so the Overview's first load carries
 * only what its Contract completeness section needs. Unknown is never a number.
 */
import type { ProductStats } from './api.ts';

type Bucket = NonNullable<ProductStats['buckets']>[number];

type CoverageRecord = NonNullable<Bucket['coverage']>;
/** A match tally's four states, for services or for dependencies. */
export interface MatchCounts { matched: number; expectedOnly: number; observedOnly: number; insufficient: number }
/** The match figure: fleet.MatchTally's shape, from the overview or from a coverage record. */
export interface MatchFigure { services: MatchCounts; dependencies: MatchCounts; percent?: number; coverage?: number; resources?: { discovered: number; throughOfferings: number; percent?: number } }

/** matchOfCoverage reads a coverage record's eight match counters as the tally the server
 *  sends: matched over what Pacto can observe and the observable share of all, both rounded
 *  down like the server, both absent over nothing (never 100%). null when the record has none. */
export function matchOfCoverage(c: CoverageRecord['match'] | null | undefined): MatchFigure | null {
  if (!c) return null;
  const services = { matched: c.servicesMatched, expectedOnly: c.servicesExpectedOnly, observedOnly: c.servicesObservedOnly, insufficient: c.servicesInsufficient };
  const dependencies = { matched: c.dependenciesMatched, expectedOnly: c.dependenciesExpectedOnly, observedOnly: c.dependenciesObservedOnly, insufficient: c.dependenciesInsufficient };
  const matched = services.matched + dependencies.matched;
  const observable = matched + services.expectedOnly + dependencies.expectedOnly + services.observedOnly + dependencies.observedOnly;
  const all = observable + services.insufficient + dependencies.insufficient;
  return {
    services, dependencies,
    ...(observable ? { percent: Math.floor((matched * 100) / observable) } : {}),
    ...(all ? { coverage: Math.floor((observable * 100) / all) } : {}),
  };
}

