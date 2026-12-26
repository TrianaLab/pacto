// Where an offering is available, as one Review sends it (unified audit round 7, lane builder; R7-09, RC46): a create flow
// or a builder that collects availability keeps it in its own draft (the one draft store) and plans it in the same Review
// and publish as the change it belongs to, as a change of the platform map (ladder/platform-map). It never waits in a
// second, separate platform map draft that needs its own publish.
import { edFrom, edGraph, edDiff, mapChanges, mapYaml, type EdDraft, type PlatformMap } from '../api/arrives.ts';
import type { BlockChangeBody } from '../../../lib/api.ts';

// availDraft: the published map with only these availability edits (by environment id) on it
export const availDraft = (map: NonNullable<PlatformMap>, avail: Record<string, string[]> | undefined): EdDraft => ({ ...edFrom(map), ...(avail && Object.keys(avail).length ? { avail } : {}) });
// availSaid: what the edits change, in the platform map's own words ([] when nothing)
export const availSaid = (map: PlatformMap, avail: Record<string, string[]> | undefined): string[] => (map ? edDiff(map, availDraft(map, avail)) : []);
// availChanges: the platform map change that carries them, [] when they change nothing; origin names the flow they come from
export function availChanges(map: PlatformMap, avail: Record<string, string[]> | undefined, origin = ''): BlockChangeBody[] {
  if (!map || !availSaid(map, avail).length) return [];
  const md = availDraft(map, avail), G = edGraph(map, md);
  return mapChanges(map, G, md, () => [], mapYaml(G, md), origin) as BlockChangeBody[];
}
