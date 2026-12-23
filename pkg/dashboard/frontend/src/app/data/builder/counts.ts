// The builder's figures (unified audit round 7, lane builder; R7-02, RC12): every number the builder, the canvas and the
// Build pages show travels with the rows it counts, its unit and its scope ({rows, total, unit, scope}), computed here
// once, so a heading, a bar, a leave guard and a review that show the same set say the same figure. A count of the fleet
// is the server's (total when the read stopped before the end), never a count of entity rows.
import type { ServiceNames } from '../api/entity.ts';
import type { PlatformMap } from '../api/arrives.ts';
import type { Catalog } from '../api/offerings.ts';
import type { Fact } from '../factRegistry.ts';

export type Counted<T> = { rows: readonly T[]; total: number; unit: string; scope: string };
// counted: a list with its figure. total: the server's figure when the rows are one page of it.
export function counted<T>(rows: readonly T[] | null | undefined, unit: string, scope = '', total?: number): Counted<T> {
  const r = rows ?? [];
  return { rows: r, total: Math.max(total ?? 0, r.length), unit, scope };
}
// fleetServices: the services the fleet holds, each name once (R7-02: Build and the builder said 157 and 160 because one
// counted names and the other entity rows). The server's total only when the read stopped before the end.
export const fleetServices = (sn: ServiceNames | null): Counted<string> | null => (sn ? counted(sn.names, 'service', 'fleet', sn.more ? sn.total : 0) : null);
// matching: the rows a filter keeps out of all, so a "3 of 11,061" figure follows the filter (R7-02)
export const matching = <T>(all: Counted<T>, keep: (x: T) => boolean): Counted<T> => counted(all.rows.filter(keep), all.unit, all.scope);
// mapFigures: the platform map's environments, ladders and the gates its blocks declare
export function mapFigures(m: PlatformMap) {
  if (!m) return null;
  const gates = m.ladders.flatMap((l) => Object.values(l.gates).flat().filter((g) => g.block));
  return { envs: counted(m.rungs, 'environment', 'platform map'), ladders: counted(m.ladders, 'ladder', 'platform map'), gates: counted(gates, 'gate', 'platform map') };
}
// notOffered: the offerings Pacto found running that nobody offers yet (Build's catalog door)
export const notOffered = (cat: Catalog | null) => (cat ? counted(cat.offerings.filter((o) => o.prov === 'inferred'), 'offering', 'found running') : null);

export const FACT: Fact = { id: 'builder-figures', kind: 'count', selector: 'data/builder/counts.ts#counted', read: 'fleetEntities', surfaces: ['data-bk-count'] };
// varFigures: the environment variables a connection gives the app, split into what Pacto delivers and what the person adds
// for its certificate, one figure for the sentence and the two lists drawn under it (cold test 15 C4)
export const varFigures = (gets: readonly unknown[], added: readonly unknown[]) => ({ total: gets.length + added.length, delivered: gets.length, added: added.length });
// servicesOn: the services the ladders a change touches hold, the one figure "It applies to N services" says (R6-12)
export const servicesOn = (ladders: readonly { services?: number }[]) => ladders.reduce((n, l) => n + (l.services || 0), 0);
