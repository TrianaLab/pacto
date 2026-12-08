// Home's area chunk (#600, phase M4): #/ and the full-screen map #/graph, one page drawn in the overview section. The
// map answer for the address's grouping and scope, and the attention list the rail and the tiles read, load before the
// page renders; the node pages of the groups in view load as the map pans and zooms.
import { page, type Route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import { cached } from '../../data/core.ts';
import { FleetMapStore, type GroupBy } from '../../data/api/map.ts';
import { scopeQuery, homeExtra, installAccept } from '../../data/api/home.ts';
import { live } from '../../../lib/live.svelte.ts';
import ViewHome from './ViewHome.svelte';

// one map store for the page's life: its LRU of group pages outlives a change of query
const mapKey = (q: { groupBy?: string; scope?: string; teams?: string }) => `map:${q.groupBy ?? 'domain'}:${q.scope ?? ''}:${q.teams ?? ''}`;
const store = new FleetMapStore({ map: (q) => cached(mapKey(q), () => api.fleetMap(q)), nodes: (q) => api.fleetMapNodes(q), focus: (q) => api.fleetMapFocus(q) });

// Accept range on Home's problems plans and signs through the server
installAccept();

async function load(r: Route) {
  const g = r.query.get('group');
  const groupBy: GroupBy = g === 'team' || g === 'cluster' ? g : g === 'env' ? 'environment' : 'domain';
  const sq = scopeQuery();
  // the full-screen map (#/graph) draws no fold and no rail: it asks the attention tally alone (one item) and no externals
  const full = r.seg[0] === 'graph';
  const [map, attention, extra] = await Promise.all([
    cached(mapKey({ groupBy, ...sq }), () => api.fleetMap({ groupBy, ...sq })),
    // ponytail: the rail reads the first 500 items; the severities and categories are the server's whole tally
    cached(`attention:${sq.scope ?? ''}:${sq.teams ?? ''}:${full}`, () => api.fleetAttention({ ...sq, limit: full ? 1 : 500 })),
    homeExtra(live.asOf, full),
  ]);
  return { store, map, attention, extra };
}

export const pages = [page({ match: () => true, load, view: ViewHome })];
