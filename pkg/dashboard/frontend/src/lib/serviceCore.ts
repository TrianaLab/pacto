/**
 * The service page core (#600 P16): what its first screen draws, as pure functions so
 * the page and its tests read one answer. The neighbourhood figure reads the service
 * detail's edges (their declared claims carry the accepted range, its status and
 * whether the dependency is required); "Where it runs" aggregates the service's
 * targets by environment and cluster, worst first. A state the server leaves out is
 * unknown, never ok.
 */
import { statusTone, statusLabel, countOf } from './format.ts';
import { hashForHref, fleetEntityListUrl } from './router.ts';
import type { WireStyle } from './figure.ts';

type Tone = 'ok' | 'warn' | 'err' | 'unknown' | 'neutral' | 'accent';
export interface Ref { kind?: string; key: string; label?: string; href?: string; status?: string; environment?: string; version?: string }
interface Preview<T = Ref> { total?: number; count?: number; truncated?: boolean; items?: T[] | null }
interface Claim { compatibility?: string; rangeStatus?: string; required?: boolean; sourceRevision?: string }
export interface Edge {
  from: Ref; to: Ref; relation?: string; expected?: boolean; observed?: boolean; inferred?: boolean;
  difference?: string; declaredClaims?: { items?: Claim[] | null } | null;
}
export interface FocusNode { label: string; sub?: string; tone?: Tone; href?: string; edge?: { label?: string; style?: WireStyle; tone?: Tone } }
export interface FocusSide { title: string; nodes: FocusNode[]; total?: number }
export interface ServiceLike {
  relationships?: Preview<Edge>; dependencies?: Preview; dependents?: Preview; calls?: Preview; callsObserved?: boolean;
  unresolvedDependencies?: Preview<{ ref: string; requestedRef?: string; external?: boolean }>;
  hiddenDependencies?: number; hiddenDependents?: number; currentRevision?: Ref | null;
}

const href = (r: Ref) => (r.href ? hashForHref(r.href) : '');
const name = (r: Ref) => r.label || r.key;

/** The claim of the current revision when one names it, else the first. */
function claimOf(e: Edge, current: string): Claim | undefined {
  const cs = e.declaredClaims?.items ?? [];
  return cs.find((c) => c.sourceRevision && c.sourceRevision === current) ?? cs[0];
}

const RANGE_TONE: Record<string, Tone> = { satisfied: 'ok', unsatisfied: 'err' };

/** How a dependency's line is drawn: declared and seen solid, declared only dashed, seen only dotted. */
function edgeStyle(e: Edge, c: Claim | undefined): WireStyle {
  if (c?.required === false) return 'proj';
  if (e.difference === 'observed-not-expected' || (!e.expected && e.observed)) return 'stale';
  if (e.difference === 'expected-not-observed') return 'proj';
  return 'obs';
}

/** dependencyNode: one dependency with its range, the version it resolved and "optional" in words. */
export function dependencyNode(e: Edge, current: string): FocusNode {
  const c = claimOf(e, current);
  const words = [
    // compatibility: unknown is a range pacto init only proposed: never a range it accepts.
    c?.compatibility && c.compatibility !== 'unknown' ? `accepts ${c.compatibility}` : e.expected ? 'range not declared' : 'observed, not declared',
    e.to.version ? `runs ${e.to.version}` : '',
    c?.required === false ? 'optional' : '',
  ].filter(Boolean);
  const tone: Tone = !e.expected ? 'neutral' : RANGE_TONE[c?.rangeStatus ?? ''] ?? 'unknown';
  return { label: name(e.to), sub: words.join(' · '), tone, href: href(e.to), edge: { style: edgeStyle(e, c), tone: tone === 'err' ? 'err' : 'neutral' } };
}

/**
 * neighbourSides lays out the figure: callers on the left, dependencies on the right.
 * Edges come first (they carry ranges); a dependency or dependent the edge preview
 * missed is still drawn; observed calls no contract declares are muted and dotted; the
 * unresolved dependencies are one group; what permissions hide is counted, never named.
 */
export function neighbourSides(s: ServiceLike, self: string): { left: FocusSide; right: FocusSide } {
  const edges = (s.relationships?.items ?? []).filter((e) => e.from?.key && e.to?.key && (e.relation ?? 'dependency') === 'dependency');
  const current = s.currentRevision?.key ?? '';
  const right: FocusNode[] = edges.filter((e) => e.from.key === self && e.to.key !== self).map((e) => dependencyNode(e, current));
  const seenR = new Set(edges.filter((e) => e.from.key === self).map((e) => e.to.key));
  for (const d of s.dependencies?.items ?? []) if (!seenR.has(d.key)) { seenR.add(d.key); right.push({ label: name(d), sub: 'declared', tone: 'unknown', href: href(d), edge: { style: 'obs', tone: 'neutral' } }); }
  for (const c of s.calls?.items ?? []) if (!seenR.has(c.key)) { seenR.add(c.key); right.push({ label: name(c), sub: 'observed, not declared', tone: 'neutral', href: href(c), edge: { style: 'stale', tone: 'neutral' } }); }
  // Problems first: the six a side the figure shows are the ones worth a look.
  const RANK: Record<string, number> = { err: 0, warn: 1, unknown: 2 };
  right.sort((a, b) => (RANK[a.tone ?? ''] ?? 3) - (RANK[b.tone ?? ''] ?? 3));
  const unresolved = s.unresolvedDependencies?.items ?? [];
  if (unresolved.length) {
    const total = s.unresolvedDependencies?.total ?? unresolved.length;
    right.push({ label: `${countOf(total, 'dependency', 'dependencies')} unresolved or external`, sub: unresolved.slice(0, 3).map((u) => u.requestedRef || u.ref).join(', '), tone: 'warn', edge: { style: 'broken', tone: 'neutral' } });
  }
  if (s.hiddenDependencies) right.push({ label: `${countOf(s.hiddenDependencies, 'service')} hidden by your permissions`, tone: 'unknown' });

  const left: FocusNode[] = edges.filter((e) => e.to.key === self && e.from.key !== self)
    .map((e) => ({ label: name(e.from), sub: e.expected ? 'declares it' : 'calls it, not declared', tone: statePartTone(e.from.status), href: href(e.from), edge: { style: e.expected ? 'obs' : 'stale', tone: 'neutral' } }));
  const seenL = new Set(edges.filter((e) => e.to.key === self).map((e) => e.from.key));
  for (const d of s.dependents?.items ?? []) if (!seenL.has(d.key)) { seenL.add(d.key); left.push({ label: name(d), sub: 'declares it', tone: statePartTone(d.status), href: href(d), edge: { style: 'obs', tone: 'neutral' } }); }
  if (s.hiddenDependents) left.push({ label: `${countOf(s.hiddenDependents, 'service')} hidden by your permissions`, tone: 'unknown' });

  const depTotal = Math.max(right.length, (s.dependencies?.total ?? 0) + (s.unresolvedDependencies?.total ?? 0));
  const callerTotal = Math.max(left.length, (s.dependents?.total ?? 0) + (s.hiddenDependents ? 1 : 0));
  return { left: { title: 'Depends on it', nodes: left, total: callerTotal }, right: { title: 'It depends on', nodes: right, total: depTotal } };
}

/** A server compliance status as a part tone: ok, warn, err or unknown, never ok by default. */
export function statePartTone(status: string | undefined): Tone {
  const t = statusTone(status);
  return t === 'ok' || t === 'warn' || t === 'err' ? t : 'unknown';
}

/** neighbourSummary answers the figure's question in words. */
export function neighbourSummary(sides: { left: FocusSide; right: FocusSide }, outOfRange: number): string {
  const callers = sides.left.total ?? sides.left.nodes.length;
  const deps = sides.right.total ?? sides.right.nodes.length;
  const head = `${countOf(callers, 'service')} ${callers === 1 ? 'depends' : 'depend'} on it and it depends on ${countOf(deps, 'dependency', 'dependencies')}.`;
  return outOfRange ? `${head} ${countOf(outOfRange, 'dependency', 'dependencies')} outside the accepted range.` : `${head} No version outside an accepted range is known.`;
}

/** clusterOf names a target's cluster from its display label ("<cluster> / <namespace> / <name>"), or ''. */
export function clusterOf(t: Ref): string {
  const parts = (t.label ?? '').split(' / ');
  return parts.length === 3 ? parts[0] : '';
}

export interface RunRow { environment: string; cluster: string; count: number; tone: Tone; worst: string; href: string }
export interface Tally { label: string; count: number; tone: Tone; href: string }
export interface WhereRuns { rows: RunRow[]; more: number; byState: Tally[]; byCluster: Tally[]; shown: number; total: number; truncated: boolean; allHref: string }

const TONE_RANK: Record<Tone, number> = { err: 0, warn: 1, unknown: 2, neutral: 3, accent: 3, ok: 4 };
export const ROW_CAP = 12;

/**
 * whereRuns aggregates the service's targets (the detail's bounded preview) by
 * environment and cluster, worst first, the first ROW_CAP rows and the rest counted
 * for the paged target list; and tallies them by state and by cluster.
 */
export function whereRuns(service: string, preview: Preview | undefined): WhereRuns {
  const items = preview?.items ?? [];
  const groups = new Map<string, RunRow>();
  const states = new Map<string, Tally>();
  const clusters = new Map<string, Tally>();
  for (const t of items) {
    const env = t.environment ?? '';
    const cl = clusterOf(t);
    const tone = statePartTone(t.status);
    const k = `${env}\u0000${cl}`;
    const g = groups.get(k) ?? { environment: env, cluster: cl, count: 0, tone: 'ok' as Tone, worst: '', href: fleetEntityListUrl('target', { service, environment: env || undefined, cluster: cl || undefined }) };
    g.count++;
    if (!g.worst || TONE_RANK[tone] < TONE_RANK[g.tone]) { g.tone = tone; g.worst = statusLabel(t.status); }
    groups.set(k, g);
    const sl = statusLabel(t.status);
    const st = states.get(sl) ?? { label: sl, count: 0, tone, href: fleetEntityListUrl('target', { service, status: t.status || undefined }) };
    st.count++; states.set(sl, st);
    const cn = cl || 'Cluster not named';
    const c = clusters.get(cn) ?? { label: cn, count: 0, tone, href: fleetEntityListUrl('target', { service, cluster: cl || undefined }) };
    c.count++; if (TONE_RANK[tone] < TONE_RANK[c.tone]) c.tone = tone; clusters.set(cn, c);
  }
  const byWorst = <T extends { tone: Tone; count: number }>(a: T, b: T) => TONE_RANK[a.tone] - TONE_RANK[b.tone] || b.count - a.count;
  const rows = [...groups.values()].sort((a, b) => byWorst(a, b) || a.environment.localeCompare(b.environment) || a.cluster.localeCompare(b.cluster));
  return {
    rows: rows.slice(0, ROW_CAP), more: Math.max(0, rows.length - ROW_CAP),
    byState: [...states.values()].sort(byWorst), byCluster: [...clusters.values()].sort(byWorst),
    shown: items.length, total: preview?.total ?? items.length, truncated: !!preview?.truncated,
    allHref: fleetEntityListUrl('target', { service }),
  };
}

/** runRowWords is "Stage staging on cluster production"-style wording for one aggregate row. */
export function runRowWords(r: RunRow): string {
  const env = r.environment ? `Environment ${r.environment}` : 'No environment label';
  return `${env} on ${r.cluster ? `cluster ${r.cluster}` : 'a cluster with no name'}: ${countOf(r.count, 'target')}`;
}

/** ownerContact turns the declared owner contacts into one link: the first a person can
 *  follow (mailto or https) wins, else the first one as plain text. */
export function ownerContact(items: { type?: string; value?: string; purpose?: string }[] | null | undefined): { href: string; label: string; value: string } | null {
  const links = (items ?? []).filter((x) => x.value).map((c) => {
    const v = c.value as string;
    if (c.type === 'email' || /^[^\s@]+@[^\s@]+$/.test(v)) return { href: `mailto:${v}`, label: 'Message owner', value: v };
    if (/^https:\/\//.test(v)) return { href: v, label: 'Message owner', value: v };
    return { href: '', label: 'Owner contact', value: v };
  });
  return links.find((l) => l.href) ?? links[0] ?? null;
}

/** df is the data-field value of an element that renders several field-homes ids of one payload. */
export function df(payload: string, ...paths: string[]): string {
  return paths.map((p) => `${payload}:${p}`).join(' ');
}

/** previewFields is df for the four attributes of a bounded preview. */
export function previewFields(payload: string, name: string): string {
  return df(payload, `${name}.count`, `${name}.items`, `${name}.total`, `${name}.truncated`);
}

