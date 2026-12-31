// Home's area chunk (#600, phase M4): #/ and its full-screen map (?full=1), one page drawn in the overview section. The
// map answer for the address's grouping and scope, and the attention list the rail and the tiles read, load before the
// page renders; the node pages of the groups in view load as the map pans and zooms.
import { page, type Route } from '../../router.ts';
import { fleetStore as store, fleetMapRead, groupByOf } from '../../data/shell/home.ts';
import { scopeQuery, homeExtra, readAttention, attentionTally } from '../../data/shell/home.ts';
import { live } from '../../../lib/live.svelte.ts';
import { settle } from '../../data/core.ts';
import type { ProductAttentionList } from '../../../lib/api.ts';
import ViewHome from './ViewHome.svelte';

async function load(r: Route) {
  const groupBy = groupByOf(r.query);
  const sq = scopeQuery();
  // the full-screen map (?full=1) draws no fold: it reads no externals; the problems beside the drawing read on every route
  const full = r.query.get('full') === '1';
  // the lead, folds and closing line read after the page paints (r4 M1): Home never waits on them
  const extra = homeExtra(live.asOf, full);
  // R18-11 (RC60): a failed attention read is that part's failure (missing, kit/Missing with Try again), never the whole
  // Home: the list reads as cut short (truncated, completeness unknown), so no service is said to have no problem
  const missing: string[] = [];
  const [map, att] = await Promise.all([
    fleetMapRead({ groupBy, ...sq }),
    // the full-screen view reads the attention tally alone before it draws (one item); the list beside the drawing reads its
    // own page after the drawing is up, so the first paint never waits on every item of a large fleet
    settle('the problems beside the map', full ? attentionTally() : readAttention(), missing),
  ]);
  const attention = att ?? unread;
  return { store, map, attention, extra, missing };
}

const unread = { meta: { completeness: 'unknown' }, items: [], count: 0, total: 0, limit: 0, offset: 0, truncated: true, categories: [], severities: { errors: 0, warnings: 0, infos: 0, unknown: 0 } } as unknown as ProductAttentionList;

export const pages = [page({ match: () => true, load, view: ViewHome })];
