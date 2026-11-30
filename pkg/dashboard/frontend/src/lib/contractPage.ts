/**
 * The contract page (#600 P18): what its figure and folds draw, as pure functions so
 * the page and its tests read one answer. Every word comes from a contract field or an
 * API attribute: an interface's schema type, visibility, port and operations; a
 * dependency's range, its status, the version the provider runs and whether it is
 * required. A state the server leaves out is unknown, never ok.
 */
import { countOf } from './format.ts';
import { contractUrl } from './router.ts';
import { dependencyNode, type Edge, type FocusNode, type FocusSide } from './serviceCore.ts';
import { clientPage, type PageWire } from './paging.ts';

export interface Operation { name: string; method: string; path: string; summary?: string; mutating: boolean; interface?: string }
interface Preview<T> { total?: number; count?: number; truncated?: boolean; items?: T[] | null }
export interface Lifecycle { deprecated?: string; sunset?: string; successor?: string }
export interface Interface {
  name: string; type?: string; visibility?: string; port?: number; compatibilityEpoch?: number;
  operationsKnown?: boolean; operations?: Preview<Operation>; lifecycle?: Lifecycle | null;
}
export interface Unresolved { ref: string; requestedRef?: string; external?: boolean; version?: string; reason?: string }

/** pastSunset says the interface's sunset date has passed by asOf. */
export function pastSunset(l: Lifecycle | null | undefined, asOf: string): boolean {
  return !!l?.sunset && !!asOf && l.sunset.slice(0, 10) < asOf.slice(0, 10);
}

/** interfaceWords is one interface as the figure says it: schema type, operations, epoch. */
export function interfaceWords(i: Interface): string {
  const ops = i.operationsKnown ? countOf(i.operations?.total ?? 0, 'operation') : 'operations unknown';
  return [i.type, ops, i.compatibilityEpoch ? `epoch ${i.compatibilityEpoch}` : ''].filter(Boolean).join(' · ');
}

/** offersSide is the figure's left side: each interface with its schema type, visibility and port. */
export function offersSide(key: string, ifaces: Preview<Interface> | undefined, asOf: string): FocusSide {
  const nodes: FocusNode[] = (ifaces?.items ?? []).map((i) => ({
    label: i.name,
    sub: interfaceWords(i),
    tone: pastSunset(i.lifecycle, asOf) ? 'err' : i.lifecycle?.deprecated ? 'warn' : i.operationsKnown ? 'ok' : 'unknown',
    href: contractUrl(key, { iface: i.name, section: 'interfaces' }),
    edge: { label: [i.visibility, i.port ? `:${i.port}` : ''].filter(Boolean).join(' '), style: 'obs', tone: 'neutral' },
  }));
  return { title: 'Offers', nodes, total: ifaces?.total ?? nodes.length };
}

const RANK: Record<string, number> = { err: 0, warn: 1, unknown: 2 };

/**
 * needsSide is the figure's right side: each dependency with the range it accepts, the
 * version its provider runs and "optional" in words; unresolved and external ones
 * after them; what permissions hide is counted in the summary, never named. A
 * provider node opens its dependency panel on this page.
 */
export function needsSide(key: string, deps: Preview<Edge> | undefined, unresolved: Preview<Unresolved> | undefined): FocusSide {
  const edges = (deps?.items ?? []).filter((e) => e.to?.key);
  const nodes: FocusNode[] = edges.map((e) => ({ ...dependencyNode(e, key), href: contractUrl(key, { dep: e.to.key }) }));
  nodes.sort((a, b) => (RANK[a.tone ?? ''] ?? 3) - (RANK[b.tone ?? ''] ?? 3));
  for (const u of unresolved?.items ?? []) {
    nodes.push(u.external
      ? { label: u.ref, sub: ['external system', u.version].filter(Boolean).join(' · '), tone: 'neutral', edge: { style: 'proj', tone: 'neutral' } }
      : { label: u.ref, sub: 'unresolved', tone: 'err', edge: { style: 'broken', tone: 'err' } });
  }
  return { title: 'Needs', nodes, total: (deps?.total ?? edges.length) + (unresolved?.total ?? 0) };
}

/** contractSummary answers the figure's question in words. */
export function contractSummary(ifaces: Preview<Interface> | undefined, needs: FocusSide, optional: number, hidden: number): string {
  const items = ifaces?.items ?? [];
  const types = [...new Set(items.map((i) => i.type).filter(Boolean))];
  const ops = items.reduce((n, i) => n + (i.operationsKnown ? i.operations?.total ?? 0 : 0), 0);
  const offers = `${countOf(ifaces?.total ?? items.length, 'interface')}${types.length ? ` (${types.join(', ')})` : ''} with ${countOf(ops, 'operation')}`;
  const tail = [optional ? `${optional} optional` : '', hidden ? `${countOf(hidden, 'dependency', 'dependencies')} hidden by your permissions` : ''].filter(Boolean);
  return `${offers}; ${countOf(needs.total ?? needs.nodes.length, 'dependency', 'dependencies')}${tail.length ? `, ${tail.join(', ')}` : ''}.`;
}

/** optionalCount is how many of the revision's dependency claims are optional. */
export function optionalCount(deps: Preview<Edge> | undefined, key: string): number {
  return (deps?.items ?? []).filter((e) => (e.declaredClaims?.items ?? []).some((c) => (!c.sourceRevision || c.sourceRevision === key) && c.required === false)).length;
}

export const OPS_PER_PAGE = 50;

export interface OpsView {
  methods: { value: string; label: string; count: number }[];
  groups: { method: string; items: Operation[] }[];
  page: PageWire;
  shown: number;
}

/**
 * operationsView is one page of an interface's operations: filtered by method (or
 * "mutating"), paged at fifty and grouped by method on the page. The method choices
 * count over every operation the preview holds.
 */
export function operationsView(ops: Operation[], method: string, offset: number): OpsView {
  const by = new Map<string, number>();
  for (const o of ops) by.set(o.method.toUpperCase(), (by.get(o.method.toUpperCase()) ?? 0) + 1);
  const mutating = ops.filter((o) => o.mutating).length;
  const methods = [
    { value: '', label: 'All', count: ops.length },
    ...[...by].sort(([a], [b]) => a.localeCompare(b)).map(([m, n]) => ({ value: m, label: m, count: n })),
    ...(mutating ? [{ value: 'mutating', label: 'Mutating', count: mutating }] : []),
  ];
  const kept = ops.filter((o) => !method || (method === 'mutating' ? o.mutating : o.method.toUpperCase() === method));
  const { items, page } = clientPage(kept, offset, OPS_PER_PAGE);
  const groups: OpsView['groups'] = [];
  for (const o of items) {
    const m = o.method.toUpperCase();
    const g = groups.find((x) => x.method === m) ?? groups[groups.push({ method: m, items: [] }) - 1];
    g.items.push(o);
  }
  return { methods, groups, page, shown: items.length };
}

export interface Requirement { interface: string; [guarantee: string]: unknown }
export interface Mismatch { interface: string; guarantee: string; required: string; offered?: string }
interface Claim {
  sourceRevision?: string; required?: boolean; compatibility?: string; rangeStatus?: string; rangeReason?: string;
  requestedRef?: string; lockedVersion?: string; lockedDigest?: string;
  requires?: Requirement[] | null; unmet?: Mismatch[] | null; guaranteeStatus?: string; guaranteeReason?: string;
}
export interface PanelEdge extends Edge {
  declaredClaims?: { items?: Claim[] | null } | null;
  deprecatedInterfaces?: { interface: string; deprecated: string; sunset?: string; successor?: string }[] | null;
}
export type RowState = 'ok' | 'err' | 'unknown' | '';
export interface PanelRow { label: string; value: string; state: RowState; mono?: boolean }

const GUARANTEES = ['profile', 'delivery', 'ordering', 'dedupeWindow', 'retention', 'idempotent', 'timeout'];
const RANGE_STATE: Record<string, RowState> = { satisfied: 'ok', unsatisfied: 'err' };
const RANGE_WORD: Record<string, string> = { satisfied: 'in range', unsatisfied: 'outside the range' };
const RANGE_REASON: Record<string, string> = { INFERRED_PROVIDER: 'the provider is an inferred contract' };

/** claimOf is this revision's claim on the edge, else the first. */
function claimOf(e: PanelEdge, key: string): Claim | undefined {
  const cs = e.declaredClaims?.items ?? [];
  return cs.find((c) => c.sourceRevision === key) ?? cs[0];
}

/**
 * dependencyPanelRows is the dependency panel (audit G7): the range and its status
 * with the reason, required or optional, the ref and the locked version and digest;
 * then each behavioural requirement against the provider's guarantees, one row per
 * guarantee with ✓ or ✕ (unknown when the check could not run); then the provider
 * interfaces it calls that are deprecated.
 */
export function dependencyPanelRows(e: PanelEdge, key: string): { facts: PanelRow[]; requirements: PanelRow[]; deprecated: PanelRow[] } {
  const c = claimOf(e, key);
  const declared = c?.compatibility && c.compatibility !== 'unknown';
  const rangeWord = declared ? RANGE_WORD[c!.rangeStatus ?? ''] ?? 'range unknown' : 'range not declared';
  const reason = RANGE_REASON[c?.rangeReason ?? ''];
  const facts: PanelRow[] = [
    { label: 'Range', value: [declared ? `accepts ${c!.compatibility}` : '', e.to.version ? `runs ${e.to.version}` : '', rangeWord, reason].filter(Boolean).join(' · '), state: declared ? RANGE_STATE[c!.rangeStatus ?? ''] ?? 'unknown' : 'unknown' },
    { label: 'Required', value: c?.required === false ? 'optional' : 'required', state: '' },
  ];
  if (c?.requestedRef) facts.push({ label: 'Ref', value: c.requestedRef, state: '', mono: true });
  if (c?.lockedVersion || c?.lockedDigest) facts.push({ label: 'Locked', value: [c.lockedVersion, c.lockedDigest].filter(Boolean).join(' '), state: '', mono: true });
  const unknown = c?.guaranteeStatus === 'unknown';
  const requirements: PanelRow[] = [];
  for (const r of c?.requires ?? []) {
    for (const g of GUARANTEES) {
      if (r[g] === undefined || r[g] === null || r[g] === '') continue;
      const miss = (c?.unmet ?? []).find((m) => m.interface === r.interface && m.guarantee === g);
      requirements.push({
        label: `${r.interface} · ${g}`,
        value: miss ? `requires ${String(r[g])}, provider offers ${miss.offered || 'nothing'}` : unknown ? `requires ${String(r[g])}, not verified` : `requires ${String(r[g])}, provider meets it`,
        state: miss ? 'err' : unknown ? 'unknown' : 'ok',
      });
    }
  }
  // A refused interface the requirement list does not name (the provider declares no such interface).
  for (const m of c?.unmet ?? []) {
    if (!requirements.some((r) => r.label === `${m.interface} · ${m.guarantee}`)) requirements.push({ label: `${m.interface} · ${m.guarantee}`, value: `requires ${m.required}, provider offers ${m.offered || 'nothing'}`, state: 'err' });
  }
  const deprecated: PanelRow[] = (e.deprecatedInterfaces ?? []).map((d) => ({
    label: d.interface,
    value: [`deprecated ${d.deprecated}`, d.sunset ? `sunset ${d.sunset}` : '', d.successor ? `successor ${d.successor}` : ''].filter(Boolean).join(' · '),
    state: '',
  }));
  return { facts, requirements, deprecated };
}

/**
 * The operations an impact diff removes, as "METHOD /path" and, for a path removed
 * whole, "/path" (pkg/diff's OpenAPI changes). isRemoved asks it about one operation.
 */
export function removedOperations(changes: { path: string; type: string; oldValue?: unknown }[]): Set<string> {
  return new Set(changes.filter((c) => c.type === 'removed' && /openapi\.paths\[/.test(c.path) && typeof c.oldValue === 'string').map((c) => c.oldValue as string));
}
export const isRemoved = (removed: Set<string>, method: string, path: string): boolean => removed.has(`${method.toUpperCase()} ${path}`) || removed.has(path);
