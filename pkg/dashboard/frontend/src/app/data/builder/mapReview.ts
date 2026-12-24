// The platform map's one planned change (R10-06 RC64, R10-07 RC46): the draft's changes not asked yet, as the bytes the
// write sends would change the published document (docChanges over mapDoc, the patch by id), plus what it writes outside
// the document (edExtras). The unsaved bar, Review and publish's count and sentences, the ask and Code all read it, so a
// bar never says 13 over a drawer of 4: the count is the objects it changes (changeCount over of), the fields a sub-figure.
import { mapDoc, edGraph, edExtras, edAskedDraft, edPending, edFrom, slugName, type EdDraft, type PlatformMap } from '../api/arrives.ts';
import { docChanges, writtenMap } from '../flows/mapPatch.ts';
import { changeCount } from '../changeFlow.ts';

export type MapItem = { text: string; of: string };
type Plan = { c: { kind: string; name?: string; values?: unknown } };
// coded: the Code view holds the person's own text, so what the plan sends (its parsed text) is the change
export function mapItems(map: NonNullable<PlatformMap>, d: EdDraft, plans: readonly Plan[] = [], coded = false): MapItem[] {
  if (coded) { const w = writtenMap(plans, map.doc); return w.length ? w : [{ text: 'Publish the platform map as typed in Code', of: 'code' }]; }
  // a platform map never published has no document to diff: each edit is said once, by the editor's own words
  if (!map.doc) return edPending(map, d).map((text, i) => ({ text, of: `edit:${i}` }));
  try {
    // round 11 CI (path graph): the baseline is the map as the editor projects it unedited (or as last asked), never the
    // raw published document: the drawn map also holds what no document declares yet (a proposed ladder, a Stage's own
    // environment), so against the raw document an untouched map read as unsaved changes Discard could never clear
    const a = edAskedDraft() ?? edFrom(map);
    const from = mapDoc(edGraph(map, a), a);
    const had = new Set(edExtras(map, a).map((x) => x.text));
    return [...docChanges(from, mapDoc(edGraph(map, d), d)), ...edExtras(map, d).filter((x) => !had.has(x.text))];
  } catch { return edPending(map, d).map((text, i) => ({ text, of: `edit:${i}` })); } // a map read in part: the editor's words

}
// the environments and placements a deleted environment releases, keyed to the same objects docChanges names
export const goneOf = (env: string) => `environment:${slugName(env)}`;
// mapCount: the one figure: objects changed, and the field changes under them
export const mapCount = (items: readonly { of?: string }[]) => ({ objects: changeCount(items), fields: items.length });
