// The Data sources and Clusters figures (unified audit round 9, R8-01 RC12, lane sources). One selector per figure, each
// returning the rows it heads with their count, unit and scope ({rows, total, unit, scope}), so the Sources tab, Home's
// tally, the sidebar's dot, a kind's card, the Clusters tab, its heading and the found-cluster banner never count two
// ways: a data source is one instance Pacto reads (connected, partial or silent), never a kind, and a cluster is the hub
// or a member (joined or pending approval) or one Pacto found and nobody joined yet. A silent source is always named.
import { clusterRows, type ClusterRow } from './api/sources.ts';
import { srcModel, type SrcData, type SrcInst, type SrcKind } from './api/ops.ts';
import type { Figure } from './facts.ts';
import { api, type BlockList } from '../../lib/api.ts';
import { cached } from './core.ts';
import { plural } from '../kit/kit.ts';


// sourceFigs: every source instance Pacto reads, how many answer and the names of the ones that did not. affects: what
// the silent ones read (each kind's words), so Home says what may be missing.
export type SourceFigs = Figure<SrcInst & { kind: string }> & { connected: number; down: string[]; affects: string[] };
const READ: readonly SrcInst['st'][] = ['ok', 'partial', 'unknown'];
export function sourceFigs(K: readonly SrcKind[]): SourceFigs {
  const rows = K.flatMap((k) => k.I.filter((x) => READ.includes(x.st)).map((x) => ({ ...x, kind: k.id })));
  const silent = rows.filter((x) => x.st === 'unknown');
  return {
    rows, total: rows.length, unit: 'data source', scope: 'fleet',
    connected: rows.length - silent.length,
    down: silent.map((x) => x.n.replace(/^[a-z-]+:/, '')),
    affects: [...new Set(K.filter((k) => k.I.some((x) => x.st === 'unknown')).map((k) => k.g))],
  };
}
export const sourceFigsOf = (d: SrcData) => sourceFigs(srcModel(d));
// the sentence Home and the Data sources page say the tally in; the silent sources are named, never only counted
export function sourcesSaid(f: Pick<SourceFigs, 'total' | 'down' | 'affects'>): string {
  const n = (k: number) => `${k} data ${k === 1 ? 'source' : 'sources'}`;
  if (!f.down.length) return f.total ? `all ${n(f.total)} answer` : 'no data source connected';
  const miss = f.affects.length ? `, so Pacto may miss ${f.affects.length > 1 ? `${f.affects.slice(0, -1).join('; ')} and ${f.affects.at(-1)}` : f.affects[0]}` : '';
  return `${f.down.length} of ${n(f.total)} did not answer (${f.down.join(', ')})${miss}`;
}

// clusterFigs: every cluster once (the hub, each member, each found one), with how many joined, wait for approval or
// were only found. The Clusters tab's chip, its heading, its list, the Kubernetes card and the found banner read it.
// members: the clusters that called home (joined or pending), the hub apart
export type ClusterFigs = Figure<ClusterRow> & { joined: number; pending: number; found: number; members: number };
export function clusterFigs(CL: Parameters<typeof clusterRows>[0], pageOf: (name: string) => string): ClusterFigs | null {
  const rows = clusterRows(CL, pageOf);
  if (!rows) return null;
  const pending = rows.filter((r) => r.pending).length, found = rows.filter((r) => r.kind === 'found').length;
  return { rows, total: rows.length, unit: 'cluster', scope: 'fleet', joined: rows.length - pending - found, pending, found, members: rows.filter((r) => r.kind === 'member').length };
}
// clusterSearch: the rows a Clusters search keeps, with their count (a long list pages, and a search narrows it)
export function clusterSearch(f: ClusterFigs | null, q: string): Figure<ClusterRow> | null {
  if (!f) return null;
  const t = q.trim().toLowerCase();
  const rows = t ? f.rows.filter((r) => `${r.name} ${r.source}`.toLowerCase().includes(t)) : f.rows;
  return { rows, total: rows.length, unit: 'cluster', scope: 'view' };
}
export function clustersSaid(f: ClusterFigs | null): string {
  if (!f) return 'unknown';
  const parts = [`${f.joined} joined`, f.pending ? `${f.pending} pending approval` : '', f.found ? `${f.found} found and not joined yet` : ''].filter(Boolean);
  return `${f.total} ${f.total === 1 ? 'cluster' : 'clusters'}${f.pending || f.found ? `: ${parts.join(', ')}` : ''}`;
}
// the Kubernetes card counts clusters, never the sources that read them (15 readers over 4 clusters read "15")
// k8sCard: the Kubernetes node of the Sources page. R9-01 (RC12): it counts the clusters the Clusters tab counts (fact
// clusters.fleet: every cluster once, found ones too), with the found ones named as a part, never a second total (the tab
// read 6 beside a card's 4)
export function k8sCard(f: ClusterFigs | null): { title: string; total: number; word: string; tone: 'ok' | 'warn' | 'unknown' } | null {
  if (!f) return null;
  return { title: `Kubernetes ${f.total === 1 ? 'cluster' : 'clusters'} · ${f.total}`, total: f.total, word: [`${f.joined} joined`, f.pending ? `${f.pending} pending approval` : '', f.found ? `${f.found} found, not connected` : ''].filter(Boolean).join(' · '), tone: f.pending ? 'warn' : f.joined ? 'ok' : 'unknown' };
}

// clusterServices: a cluster's services with an error and with a warning, and the first one at its worst
export function clusterServices(services: readonly { name: string; state: string }[]): { err: number; warn: number; worst?: string } {
  const err = services.filter((s) => s.state === 'err'), warn = services.filter((s) => s.state === 'warn');
  return { err: err.length, warn: warn.length, worst: (err[0] ?? warn[0])?.name };
}
// a source's status as answering or not (a source page's pill and its Retry)
export const sourceAnswers = (s?: { status?: string } | null) => s?.status === 'available';
// what a source feeds, as a tone: some revisions read, or none (unknown, never a problem)
export const feedsTone = (n?: number | null) => (n ? 'ok' : 'unknown');
// a member that waits for a person to approve it
export const memberPending = (c?: { state?: string } | null) => c?.state === 'pending';
// the joined clusters a producer may act on: the hub and each approved member, once
export function joinedClusterNames(l: { hub?: { name?: string }; clusters?: { name?: string; uid: string; state?: string }[] | null } | null | undefined): string[] | null {
  if (!l) return null;
  return [...new Set([l.hub?.name, ...(l.clusters ?? []).filter((c) => c.state === 'approved').map((c) => c.name || c.uid)].filter((x): x is string => !!x))];
}
// the members a producer is missing on
export const missingOn = (d: { clusters?: { member: string; state: string }[] | null } | null | undefined) => (d?.clusters ?? []).filter((c) => c.state === 'missing').map((c) => c.member);
// a producer's state on one member is missing
export const isMissing = (c: { state: string }) => c.state === 'missing';

// the registered facts: count.sources.fleet and count.clusters.fleet (data/figures.ts FIGURES) are these selectors' figures

// touchedFigs (R11-01, R11-10): the one read of what Pacto touches (GET /api/block/list?touched=true, one page, cached per
// snapshot), tallied per relation and per cluster once. The Touched tab's chip, the Sources map's per-cluster line and the
// Touched lens read it, so the tab never asks twice and never counts apart. An object whose cluster the inventory could
// not read lives on the hub (key ''); a cluster no object names holds none only when the page was read whole (whole),
// otherwise its count is unknown. A count is of OBJECTS Pacto touches (never the services that run on a cluster).
export type Touched = { m: number; o: number };
export type TouchedFigs = { objects: BlockList['objects']; all: Touched; by: Record<string, Touched>; whole: boolean; partial: string; total: number; unit: 'object' };
export function touchedFigs(p: BlockList): TouchedFigs {
  const by: Record<string, Touched> = {}, all = { m: 0, o: 0 };
  for (const x of p.objects ?? []) { const k = (x as { cluster?: string }).cluster || ''; const t = (by[k] ||= { m: 0, o: 0 }); if (x.relation === 'observed') { t.o++; all.o++; } else { t.m++; all.m++; } }
  return { objects: p.objects ?? [], all, by, whole: !p.partial && !p.nextCursor, partial: p.partial ?? '', total: all.m + all.o, unit: 'object' };
}
export const readTouched = (): Promise<TouchedFigs> => cached('touched:list', () => api.blockList({ touched: true })).then(touchedFigs);
// a cluster's share (the hub takes the objects with no cluster), or null when the page was not read whole and it names none
export function touchedOn(t: TouchedFigs | null, uid: string, hub = false): Touched | null {
  if (!t) return null;
  const a = t.by[uid], b = hub ? t.by[''] : undefined;
  return a || b ? { m: (a?.m ?? 0) + (b?.m ?? 0), o: (a?.o ?? 0) + (b?.o ?? 0) } : t.whole ? { m: 0, o: 0 } : null;
}
// the per-cluster line, with its unit: objects Pacto touches there
export const touchedSaid = (t: Touched): string => (t.m + t.o ? `${plural(t.m + t.o, 'object')} Pacto touches: ${t.m} managed · ${t.o} observed` : 'Pacto touches no object here');
