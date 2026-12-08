/**
 * Pure state + presentation helpers for the search-first Operational Graph.
 *
 * The graph is search-first: with no focus it shows a discovery state, never a
 * whole-fleet hairball; with a focus it consumes the PRODUCT neighborhood API (never
 * the FleetSnapshot) for a bounded local neighborhood. This module owns the shareable
 * graph state (URL <-> query input) and the backend-authoritative difference/relation
 * vocabularies the UI renders verbatim (never infer a difference from
 * booleans, never color-only).
 */

export function differenceLabel(d: string | undefined): string {
  switch (d) {
    case 'matched': return 'Matched';
    case 'expected-not-observed': return 'Expected, not observed';
    case 'observed-not-expected': return 'Observed, not expected';
    case 'insufficient': return 'Insufficient evidence';
    case 'inferred': return 'Inferred from configuration';
    // An unrecognised wire value prints as itself, never as an empty pill: the
    // badge draws its border regardless, so '' renders a blank box.
    default: return d || 'Unknown';
  }
}

