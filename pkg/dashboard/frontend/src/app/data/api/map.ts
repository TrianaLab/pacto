// The fleet map's data (#600, phase M4): a plain-TypeScript port of the former Svelte map store, the runes removed so
// the ported canvas map reads it outside a component. The server's whole-fleet answer (groups, ribbons, tallies and the
// layout: bounds and group positions) draws the Groups level alone; from the Services level on, the node pages of the
// groups in view are read four groups at a time and kept in an LRU of 64 keyed by snapshot, scope, grouping,
// environment and group. A page read from another snapshot than the answer's is dropped and the answer read again.
// Every arrival calls onChange, which the map uses to redraw.
import { api, type FleetMapAnswer, type FleetMapNodesPage } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import type { MapEdge, MapNode } from '../../../lib/fleetMap/lens.ts';

/** Groups fetched at once. */
export const MAX_PARALLEL = 4;
/** Group pages kept. */
export const LRU_SIZE = 64;
/** Nodes asked for a request (the server's default page). */
export const PAGE_LIMIT = 1000;

export type GroupBy = 'domain' | 'team' | 'environment';
/** The address's Group by (?group=domain|team|env); an old link's cluster grouping reads as environment, where clusters nest. */
export const groupOf = (p: URLSearchParams): 'domain' | 'team' | 'env' => { const g = p.get('group'); return g === 'team' ? 'team' : g === 'env' || g === 'cluster' ? 'env' : 'domain'; };
export const groupByOf = (p: URLSearchParams): GroupBy => { const g = groupOf(p); return g === 'env' ? 'environment' : g; };

/** The team a map is read for: the page's Showing filter (scope.svelte.ts showingQuery). */
export interface MapScope { scope?: 'me' | 'teams' | 'fleet'; teams?: string }

export interface Fetchers {
  map: (q: { groupBy?: string } & MapScope) => Promise<FleetMapAnswer>;
  nodes: (q: { groupBy?: string; group: string; environment?: string; offset?: number; limit?: number } & MapScope) => Promise<FleetMapNodesPage>;
}

/** Every node of one group read so far, in sunflower order, and the edges between them. */
export interface GroupPage {
  group: string;
  nodes: MapNode[];
  edges: MapEdge[];
  total: number;
  /** Every page of the group is in. */
  complete: boolean;
}

const defaultFetchers: Fetchers = { map: (q) => api.fleetMap(q), nodes: (q) => api.fleetMapNodes(q) };

export class FleetMapStore {
  answer: FleetMapAnswer | null = null;
  error: string | null = null;
  loading = false;
  /** Bumped whenever a group page arrives, so a reader can redraw. */
  revision = 0;
  /** Called whenever the revision moves. */
  onChange: () => void = () => {};
  /** The environment-grouped answer, read once per snapshot for the environment picker. */
  environments: FleetMapAnswer | null = null;
  groupBy: GroupBy = 'domain';
  environment = '';
  scope: MapScope = {};

  private pages = new Map<string, GroupPage>();
  private queue: string[] = [];
  private inflight = new Set<string>();
  private failed = new Set<string>();
  private loadSeq = 0;

  /** head: read only the first page of each group, of that many nodes (0 reads every page). */
  constructor(private fetchers: Fetchers = defaultFetchers, private head = 0) {}

  get snapshotId(): string { return this.answer?.meta?.snapshotId ?? ''; }

  /** The environment node pages are read in: none in the environment grouping, where each target already sits in its own. */
  private get pageEnvironment(): string { return this.groupBy === 'environment' ? '' : this.environment; }

  private get scopeKey(): string { return `${this.scope.scope ?? ''}:${this.scope.teams ?? ''}`; }

  private key(group: string): string { return `${this.snapshotId}|${this.scopeKey}|${this.groupBy}|${this.pageEnvironment}|${group}`; }

  /**
   * load reads the whole-fleet answer; a new snapshot or grouping drops every
   * cached page. The answer does not depend on the environment, so a new
   * environment alone reads no answer: its node pages have their own keys.
   */
  async load(groupBy: GroupBy = this.groupBy, environment = this.environment, scope: MapScope = this.scope): Promise<void> {
    const sameScope = (scope.scope ?? '') === (this.scope.scope ?? '') && (scope.teams ?? '') === (this.scope.teams ?? '');
    if (this.answer && groupBy === this.groupBy && sameScope && environment !== this.environment) {
      this.environment = environment;
      this.bump();
      return;
    }
    const seq = ++this.loadSeq;
    this.loading = true;
    try {
      const t0 = performance.now();
      const a = await this.fetchers.map({ groupBy, ...scope });
      // The read and its parse, for the scale spec (stress.spec.ts reads the measures).
      performance.measure?.('fleetmap:fetch', { start: t0 });
      if (seq !== this.loadSeq) return;
      if (a?.meta?.snapshotId !== this.snapshotId || groupBy !== this.groupBy || !sameScope) this.clear();
      this.groupBy = groupBy;
      this.scope = scope;
      this.environment = environment;
      this.answer = a;
      this.error = null;
      this.onChange();
    } catch (e) {
      if (seq === this.loadSeq) this.error = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === this.loadSeq) this.loading = false;
    }
  }

  private envSeq = 0;
  /**
   * loadEnvironments reads the environments for the picker: the answer itself
   * when it is grouped by environment, otherwise that grouping read once per
   * snapshot. A failure leaves the picker with All environments only.
   */
  async loadEnvironments(): Promise<void> {
    if (this.groupBy === 'environment') { this.environments = this.answer; return; }
    if (this.envSeq || this.environments?.meta?.snapshotId === this.snapshotId) return;
    const seq = ++this.envSeq;
    try {
      const a = await this.fetchers.map({ groupBy: 'environment', ...this.scope });
      if (seq === this.envSeq) this.environments = a;
    } catch {
      // ponytail: no retry; the next snapshot asks again.
    } finally {
      if (seq === this.envSeq) this.envSeq = 0;
    }
  }

  private bump(): void {
    this.revision++;
    this.onChange();
  }

  private clear(): void {
    this.pages.clear();
    this.queue = [];
    this.failed.clear();
  }

  /** page is the group's nodes read so far, or undefined; reading it marks it recently used. */
  page(group: string): GroupPage | undefined {
    const k = this.key(group);
    const p = this.pages.get(k);
    if (p) { this.pages.delete(k); this.pages.set(k, p); }
    return p;
  }

  /**
   * request asks for the node pages of the groups in view. At the Groups level
   * it asks for nothing. Groups no longer in view leave the queue; a fetch
   * already running finishes.
   */
  request(lvl: number, groups: readonly string[]): void {
    if (lvl < 1 || !this.answer) return;
    this.queue = groups.filter((g) => {
      const k = this.key(g);
      if (this.pages.has(k)) { this.page(g); return false; }
      return !this.inflight.has(k) && !this.failed.has(k);
    });
    this.pump();
  }

  private pump(): void {
    while (this.inflight.size < MAX_PARALLEL && this.queue.length) {
      const group = this.queue.shift()!;
      const k = this.key(group);
      this.inflight.add(k);
      void this.fetchGroup(group, k).finally(() => { this.inflight.delete(k); this.pump(); });
    }
  }

  private async fetchGroup(group: string, k: string): Promise<void> {
    const page: GroupPage = { group, nodes: [], edges: [], total: 0, complete: false };
    const limit = this.head || PAGE_LIMIT;
    const q = { groupBy: this.groupBy, group, environment: this.pageEnvironment || undefined, limit, ...this.scope };
    try {
      for (let offset = 0; ; offset += limit) {
        const r = await this.fetchers.nodes({ ...q, offset });
        if (k !== this.key(group)) return; // the snapshot, grouping or environment moved on
        if (r.meta?.snapshotId && r.meta.snapshotId !== this.snapshotId) {
          // The server holds a newer snapshot: its coordinates and positions
          // belong to another layout. Drop the page and read the answer again.
          this.pages.delete(k);
          void this.load(this.groupBy, this.environment);
          return;
        }
        page.nodes.push(...(r.nodes ?? []));
        page.edges.push(...(r.edges ?? []));
        page.total = r.total;
        // A group page shows as soon as its first part is in.
        this.store(k, page);
        if (this.head || !r.truncated || !r.nodes?.length) break;
      }
      page.complete = true;
      this.bump();
    } catch {
      // A partial page is dropped, never kept as if it were the whole group.
      if (this.pages.get(k) === page) this.pages.delete(k);
      if (k === this.key(group)) this.failed.add(k);
    }
  }

  private store(k: string, page: GroupPage): void {
    this.pages.delete(k);
    this.pages.set(k, page);
    while (this.pages.size > LRU_SIZE) this.pages.delete(this.pages.keys().next().value!);
    this.bump();
  }
}

/** Nodes the fleet view reads of a group: it draws the worst of them and counts the rest. */
export const HEAD = 120;
// the one fleet store every fleet view reads (Home, full screen, a service page): its answer cached per snapshot, its
// group pages kept across pages
const mapKey = (q: { groupBy?: string; scope?: string; teams?: string }) => `map:${q.groupBy ?? 'domain'}:${q.scope ?? ''}:${q.teams ?? ''}`;
export const fleetMapRead = (q: { groupBy?: string } & MapScope) => cached(mapKey(q), () => api.fleetMap(q));
export const fleetStore = new FleetMapStore({ map: fleetMapRead, nodes: (q) => api.fleetMapNodes(q) }, HEAD);
