// The platform map's one planned change (R10-06 RC64, R10-07 RC46): the draft's changes not asked yet, as the bytes the
// write sends would change the published document (docChanges over mapDoc, the patch by id), plus what it writes outside
// the document (edExtras). The unsaved bar, Review and publish's count and sentences, the ask and Code all read it, so a
// bar never says 13 over a drawer of 4: the count is the objects it changes (changeCount over of), the fields a sub-figure.
import { mapDoc, edGraph, edExtras, edAskedDraft, edPending, slugName, type EdDraft, type PlatformMap } from '../api/arrives.ts';
import { docChanges, writtenMap } from '../flows/mapPatch.ts';
import { changeCount } from '../changeFlow.ts';
import * as drafts from '../draftStore.ts';

export type MapItem = { text: string; of: string };
type Plan = { c: { kind: string; name?: string; values?: unknown } };
// coded: the Code view holds the person's own text, so what the plan sends (its parsed text) is the change
export function mapItems(map: NonNullable<PlatformMap>, d: EdDraft, plans: readonly Plan[] = [], coded = false): MapItem[] {
  // R11-06 (RC46): a draft exists only once something was entered: with none in the one draft store there is nothing to
  // say, whatever the editor's model of the published map would write
  if (!coded && !drafts.read('platform-map', 'platform')) return [];
  if (coded) { const w = writtenMap(plans, map.doc); return w.length ? w : [{ text: 'Publish the platform map as typed in Code', of: 'code' }]; }
  // a platform map never published has no document to diff: each edit is said once, by the editor's own words
  if (!map.doc) return edPending(map, d).map((text, i) => ({ text, of: `edit:${i}` }));
  try {
    const a = edAskedDraft();
    const from = a ? mapDoc(edGraph(map, a), a) : map.doc;
    const had = new Set(a ? edExtras(map, a).map((x) => x.text) : []);
    return [...docChanges(from, mapDoc(edGraph(map, d), d)), ...edExtras(map, d).filter((x) => !had.has(x.text))];
  } catch { return edPending(map, d).map((text, i) => ({ text, of: `edit:${i}` })); } // a map read in part: the editor's words

}
// the environments and placements a deleted environment releases, keyed to the same objects docChanges names
export const goneOf = (env: string) => `environment:${slugName(env)}`;
// mapCount: the one figure: objects changed, and the field changes under them
export const mapCount = (items: readonly { of?: string }[]) => ({ objects: changeCount(items), fields: items.length });
