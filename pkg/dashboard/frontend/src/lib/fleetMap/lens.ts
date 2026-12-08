/**
 * What each lens shows (mockup, computeVisibility). The lens only decides
 * visibility: it never moves a node, so switching it keeps the reader's place.
 * Both shows everything; Expected shows what contracts declare (inferred
 * services hidden); Observed shows what Pacto can see (a service it cannot
 * observe is a grey ghost, a declared one Pacto sees not running is hidden).
 */
import type { FleetMapAnswer, FleetMapNodesPage } from '../api';

export type Lens = 'both' | 'expected' | 'observed';

export type MapGroup = NonNullable<FleetMapAnswer['groups']>[number];
export type MapRibbon = NonNullable<FleetMapAnswer['ribbons']>[number];
export type MapNode = NonNullable<FleetMapNodesPage['nodes']>[number];
export type MapEdge = NonNullable<FleetMapNodesPage['edges']>[number];

/** Visibility of a node: 0 hidden, 1 shown, 2 ghost (drawn as grey context). */
export type Visibility = 0 | 1 | 2;

export function nodeVisibility(n: MapNode, lens: Lens): Visibility {
  if (lens === 'expected') return n.inferred ? 0 : 1;
  if (lens === 'observed' && !n.external) {
    if (n.match === 'insufficient') return 2;
    if (n.match === 'expected-only') return 0;
  }
  return 1;
}

/**
 * edgeVisible says whether the lens shows a dependency whose ends it shows:
 * Expected keeps what contracts declare, Observed what Pacto sees.
 */
export function edgeVisible(e: MapEdge, lens: Lens): boolean {
  // The match state is what the ribbons count: a runtime-inferred call has no
  // difference but is observed-only.
  if (lens === 'expected') return !e.inferred && e.difference !== 'observed-not-expected' && e.match !== 'observed-only';
  if (lens === 'observed') return e.difference === 'matched' || e.difference === 'observed-not-expected' || e.match === 'observed-only';
  return true;
}

/** ribbonCount is how many of a ribbon's dependencies the lens shows. */
export function ribbonCount(r: MapRibbon, lens: Lens): number {
  const m = r.matched ?? 0;
  if (lens === 'expected') return m + (r.expectedOnly ?? 0) + (r.insufficient ?? 0);
  if (lens === 'observed') return m + (r.observedOnly ?? 0);
  return r.total;
}

/** groupCount is how many of a group's nodes the lens shows (ghosts count: they are drawn). */
export function groupCount(g: MapGroup, lens: Lens): number {
  // The external group holds no service: it opens to its external systems, every lens draws them.
  if (g.kind === 'external') return g.externals ?? 0;
  if (lens === 'expected') return g.services - g.inferred;
  // An environment's nodes are targets, never expected-only: its expected-only
  // tally counts services that declare it and run elsewhere, which are not drawn.
  if (lens === 'observed' && g.kind !== 'environment' && g.kind !== 'previews') return Math.max(0, g.services - (g.match.services.expectedOnly ?? 0));
  return g.services;
}

const SPECIAL = new Set(['external', 'unowned', 'none', 'unknown', 'other']);
/** A special group (externals, no owner, no domain, unknown, folded) sits at the rim and draws no match ring. */
export const isSpecial = (g: MapGroup): boolean => SPECIAL.has(g.kind);

