// The platform map's one planned change (R10-06 RC64, R10-07 RC46): the draft's changes not asked yet, as the bytes the
// write sends would change the published document (docChanges over mapDoc, the patch by id), plus what it writes outside
// the document (edExtras). The unsaved bar, Review and publish's count and sentences, the ask and Code all read it, so a
// bar never says 13 over a drawer of 4: the count is the objects it changes (draftStore.ts draftChanges over of), the fields a sub-figure.
import { createSubscriber } from 'svelte/reactivity';
import { mapDoc, edGraph, edExtras, edAskedDraft, edPending, edFrom, edCode, slugName, type EdDraft, type PlatformMap } from '../api/arrives.ts';
import { docChanges, writtenMap } from '../flows/mapPatch.ts';
import { availDraft } from './avail.ts';
import { plural } from '../../kit/kit.ts';
import { watch as watchDrafts, draftChanges } from '../draftStore.ts';

export type MapItem = { text: string; of: string };
type Plan = { c: { kind: string; name?: string; values?: unknown } };
// coded: the Code view holds the person's own text, so what the plan sends (its parsed text) is the change
// asked (R16-07, RC46): the state an ask already holds of THIS draft, the baseline its unsent edits are counted from; null
// for a draft that is not the stored platform map draft (a builder's or a create flow's own availability edits), which is
// counted from the published map alone, never from another draft's ask (a sent map came back as its own inverse)
function mapItems(map: NonNullable<PlatformMap>, d: EdDraft, asked: EdDraft | null, plans: readonly Plan[] = [], coded = false): MapItem[] {
  if (coded) { const w = writtenMap(plans, map.doc); return w.length ? w : [{ text: 'Publish the platform map as typed in Code', of: 'code' }]; }
  // a platform map never published has no document to diff: each edit is said once, by the editor's own words
  if (!map.doc) return edPending(map, d, asked).map((text, i) => ({ text, of: `edit:${i}` }));
  try {
    // round 11 CI (path graph): the baseline is the map as the editor projects it unedited (or as last asked), never the
    // raw published document: the drawn map also holds what no document declares yet (a proposed ladder, a Stage's own
    // environment), so against the raw document an untouched map read as unsaved changes Discard could never clear
    const a = asked ?? edFrom(map);
    const from = mapDoc(edGraph(map, a), a);
    const had = new Set(edExtras(map, a).map((x) => x.text));
    return [...docChanges(from, mapDoc(edGraph(map, d), d)), ...edExtras(map, d).filter((x) => !had.has(x.text))];
  } catch { return edPending(map, d, asked).map((text, i) => ({ text, of: `edit:${i}` })); } // a map read in part: the editor's words

}
// the environments and placements a deleted environment releases, keyed to the same objects docChanges names
export const goneOf = (env: string) => `environment:${slugName(env)}`;
// the plan Review and publish last made of the typed Code (its parsed text is the change while Code holds the draft):
// one per page, so the bar, the gate panel and the availability chips count what Review lists
let planned: readonly Plan[] = [];
const bells = new Set<() => void>();
const sub = createSubscriber((u) => { bells.add(u); return () => bells.delete(u); });
// the one draft store: a typed Code text saved or cleared in any surface is read again everywhere
const subDrafts = createSubscriber((u) => watchDrafts(u));
export const setMapPlans = (p: readonly Plan[]) => { if (p === planned) return; planned = p; for (const b of bells) b(); };
// goneEnvs: each environment the draft deletes, the Stages into it it retires and the placements Pacto wrote for it
export const goneEnvs = (map: NonNullable<PlatformMap>, d: EdDraft) => map.rungs.filter((r) => !d.envs.some((e) => e.id === r.id)).map((r) => ({ r,
  // a gate whose Stages the server did not count leaves the number unknown, never 0 (RC60)
  stages: ((xs) => (xs.some((x) => x == null) ? undefined : Math.max(0, ...(xs as number[]))))(map.ladders.flatMap((l) => l.path.flatMap((x, i) => (i && x === r.id ? (l.gates[`${l.path[i - 1]}>${x}`] ?? []).map((g) => g.stages) : [])))),
  places: [...new Set([slugName(r.name), ...r.envs.map((t) => slugName(`${r.name}-${t.name}`))])] }));
// mapPlan (RC46, R11-07): THE planned change of the platform map, every surface's one list: the document's changes (or the
// typed Code's, as last planned), each retired environment's Stages and offering, and each placement it releases. The
// unsaved bar, Review and publish's drawer and Send, the gate panel, the availability chips and the builder read it, with
// the same inputs (the one draft, the one Code text, the one plan), so no surface counts another set. offs only words a
// retired environment's released offering; it never changes what is counted.
// d is the stored platform map draft (edLoad): its ask is the baseline and its typed Code text the change.
export function mapPlan(map: NonNullable<PlatformMap>, d: EdDraft, offs: Record<string, string> | null = null): MapItem[] {
  sub(); subDrafts();
  return planOver(map, d, edAskedDraft(), edCode() != null ? planned : null, offs);
}
// availPlan (R16-07, RC46): a host's own availability edits (a service builder's canvas, a create flow), planned over the
// published map alone: the stored platform map draft's ask and Code text belong to that draft and are never this one's
export const availPlan = (map: NonNullable<PlatformMap>, avail: Record<string, string[]> | undefined): MapItem[] => planOver(map, availDraft(map, avail), null, null, null);
function planOver(map: NonNullable<PlatformMap>, d: EdDraft, asked: EdDraft | null, coded: readonly Plan[] | null, offs: Record<string, string> | null): MapItem[] {
  const gone = goneEnvs(map, d);
  return [...mapItems(map, d, asked, coded ?? [], coded != null),
    ...gone.map((x) => ({ text: `${x.stages ? `Retires ${plural(x.stages, 'Stage')} into ${x.r.name}` : `Retires the Stages into ${x.r.name}, if any`}${offs?.[x.r.name] ? `, releasing the environment offering ${offs[x.r.name]}` : ''}`, of: goneOf(x.r.name) })),
    ...gone.flatMap((x) => x.places).map((p) => ({ text: `Remove placement ${p} once the map publishes`, of: `placement:${p}` }))];
}
// mapReach (R11-07, RC50): whom a draft's change reaches, as the served facts it names: a ladder whose path changed (or a
// new one) reaches every service on it (pkg/facts ladders.followers over paths); a step whose gates changed (or whose gate's
// policy the draft edits) reaches the services with a Stage in the environment it moves into (services.staged over each
// of steps, the figure the gate's own panel says), never the whole ladder's.
export function mapReach(map: NonNullable<PlatformMap>, G: NonNullable<PlatformMap>, d: EdDraft): { paths: string[]; steps: string[] } {
  const polTypes = new Set(Object.keys(d.pol ?? {}).map((b) => (map.blocks as Record<string, string> | undefined)?.[b] ?? b));
  const was = (id: string) => map.ladders.find((x) => x.id === id);
  const moved = G.ladders.filter((l) => { const o = was(l.id); return !o || JSON.stringify(o.path) !== JSON.stringify(l.path); });
  const steps = G.ladders.filter((l) => !moved.includes(l)).flatMap((l) => Object.entries(l.gates)
    .filter(([st, gs]) => JSON.stringify(was(l.id)?.gates[st] ?? []) !== JSON.stringify(gs) || gs.some((g) => !!d.pol?.[g.block ?? ''] || polTypes.has(g.type)))
    .map(([st]) => st.split('>')[1]));
  return { paths: moved.map((l) => l.name), steps: [...new Set(steps)] };
}
// mapCount: the one figure: objects changed, and the field changes under them
export const mapCount = (items: readonly { of?: string }[]) => ({ objects: draftChanges(items), fields: items.length });
