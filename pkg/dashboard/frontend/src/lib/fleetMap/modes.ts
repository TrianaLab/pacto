/**
 * The fleet map's emphasis modes. A mode never hides
 * or moves anything: what it does not emphasise stays as grey context.
 *
 * Only problems emphasises services with an error or a warning and the
 * dependencies that carry a problem. Gaps emphasises each chosen kind of
 * difference between what contracts declare and what Pacto observes. Missing
 * emphasises services whose contract leaves out a section (or a chosen one),
 * so the complete ones are dimmed.
 */
import { formatCount } from '../format';
import type { MapEdge, MapGroup, MapNode, MapRibbon } from './lens';

export type GapKind = 'expected-only' | 'observed-only' | 'insufficient';
export const GAP_KINDS: readonly GapKind[] = ['expected-only', 'observed-only', 'insufficient'];

export type Mode =
  | { kind: 'problems' }
  | { kind: 'gaps'; gaps: ReadonlySet<GapKind> }
  | { kind: 'missing'; section: string }
  // the blast emphasis: a highlighted item's service and its direct neighbours (node keys); the rest is context
  | { kind: 'blast'; nodes: ReadonlySet<string> }
  // the Security lens (unified audit round 1, U37): carriers are the services whose running revision carries an open
  // advisory, as the overview reads them, drawn red with the rest as grey context; null when no vulnerability evidence
  // was read, so every service is Unknown (hatched), never clean. An external system is not judged
  | { kind: 'security'; carriers: ReadonlySet<string> | null }
  | null;

/** An edge's difference as the gap kind it is. */
const EDGE_GAP: Record<string, GapKind> = { 'expected-not-observed': 'expected-only', 'observed-not-expected': 'observed-only', insufficient: 'insufficient' };
/** A gap kind as its ribbon and tally field. */
const FIELD: Record<GapKind, 'expectedOnly' | 'observedOnly' | 'insufficient'> = { 'expected-only': 'expectedOnly', 'observed-only': 'observedOnly', insufficient: 'insufficient' };

/** toggleGap switches one gap kind; the last one stays, so the mode always shows something. */
export function toggleGap(gaps: ReadonlySet<GapKind>, k: GapKind): Set<GapKind> {
  const out = new Set(gaps);
  if (out.has(k) && out.size > 1) out.delete(k);
  else out.add(k);
  return out;
}

const isProblem = (sev: string | undefined) => sev === 'error' || sev === 'warning';

/** nodeEmphasis says whether the mode emphasises a service (true with no mode). */
export function nodeEmphasis(n: MapNode, m: Mode): boolean {
  if (!m) return true;
  if (m.kind === 'problems') return isProblem(n.severity);
  if (m.kind === 'gaps') return !!n.match && m.gaps.has(n.match as GapKind);
  // R17-21: a service with a problem keeps its mark in every mode: the blast of a highlighted item (lit on arrival) never
  // leaves the failing services as grey dots under the group's ✕ ▲
  if (m.kind === 'blast') return m.nodes.has(n.key) || isProblem(n.severity);
  if (m.kind === 'security') return !n.external && (!m.carriers || m.carriers.has(n.name));
  // An unjudged service (no completeness) is not complete, nor known to miss anything.
  const missing = n.missing ?? [];
  return m.section === 'any' ? missing.length > 0 : missing.includes(m.section);
}

/** edgeEmphasis says whether the mode emphasises a dependency (true with no mode). */
export function edgeEmphasis(e: MapEdge, m: Mode): boolean {
  if (!m) return true;
  if (m.kind === 'problems') return !!e.problem;
  if (m.kind === 'gaps') return m.gaps.has((e.match as GapKind | undefined) ?? EDGE_GAP[e.difference ?? '']);
  return m.kind === 'blast'; // an edge to a dimmed end is context anyway; Security emphasises services only
}

/** gapCount is how many services and dependencies of a match tally are of the given gap kinds. */
export const gapCount = (t: MapGroup['match'], gaps: Iterable<GapKind>): number =>
  [...gaps].reduce((a, k) => a + (t.services[FIELD[k]] ?? 0) + (t.dependencies[FIELD[k]] ?? 0), 0);

/** groupEmphasis says whether a group holds anything the mode emphasises. */
export function groupEmphasis(g: MapGroup, m: Mode): boolean {
  if (!m) return true;
  if (m.kind === 'problems') return g.attention.errors + g.attention.warnings > 0;
  if (m.kind === 'gaps') return gapCount(g.match, m.gaps) > 0;
  if (m.kind === 'blast' || m.kind === 'security') return true;
  // Like a service: only a group with a service that misses the section is
  // emphasised, never one whose services are unjudged.
  const missing = g.missing ?? [];
  return m.section === 'any' ? missing.length > 0 : missing.some((c) => c.section === m.section && c.count > 0);
}

/** groupModeLine is the line a group bubble shows under its name in a mode, or null. Text diet (2026-12-29): a state in
 *  words, never a count (a group's figures are its page's: one figure, one place). */
export function groupModeLine(g: MapGroup, m: Mode): string | null {
  if (!m || m.kind === 'blast') return null;
  if (m.kind === 'security') return m.carriers ? 'open it: carriers draw red' : 'vulnerabilities unknown';
  if (m.kind === 'problems') return g.attention.errors + g.attention.warnings > 0 ? 'has problems' : 'no problems'; // a service whose worst finding is an error or a warning (services.problem over the group)
  // the served tallies are per gap kind; the line names that the group holds one, never a client sum of them
  if (m.kind === 'gaps') return gapCount(g.match, m.gaps) > 0 ? 'holds gaps' : 'no gaps';
  return g.percentComplete == null ? 'not judged' : g.percentComplete >= 100 ? 'fully described' : 'parts missing';
}

/** ribbonEmphasis is how many of a ribbon's dependencies the mode emphasises. */
export function ribbonEmphasis(r: MapRibbon, m: Mode): number {
  if (!m || m.kind === 'blast') return r.total;
  if (m.kind === 'problems') return r.problems ?? 0;
  if (m.kind === 'gaps') return [...m.gaps].reduce((a, k) => a + (r[FIELD[k]] ?? 0), 0);
  return 0;
}
