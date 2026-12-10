// Home's area chunk (#600, phase M4): #/ and the full-screen map #/graph, one page drawn in the overview section. The
// map answer for the address's grouping and scope, and the attention list the rail and the tiles read, load before the
// page renders; the node pages of the groups in view load as the map pans and zooms.
import { page, type Route } from '../../router.ts';
import { fleetStore as store, fleetMapRead, groupByOf } from '../../data/api/map.ts';
import { scopeQuery, homeExtra, installAccept, readAttention } from '../../data/api/home.ts';
import { live } from '../../../lib/live.svelte.ts';
import ViewHome from './ViewHome.svelte';

// Accept range on Home's problems plans and signs through the server
installAccept();

async function load(r: Route) {
  const groupBy = groupByOf(r.query);
  const sq = scopeQuery();
  // the full-screen map (#/graph) draws no fold: it reads no externals; the problems beside the drawing read on every route
  const full = r.seg[0] === 'graph';
  const [map, attention, extra] = await Promise.all([
    fleetMapRead({ groupBy, ...sq }),
    readAttention(),
    homeExtra(live.asOf, full),
  ]);
  return { store, map, attention, extra };
}

export const pages = [page({ match: () => true, load, view: ViewHome })];
