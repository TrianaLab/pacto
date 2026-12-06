/**
 * Delivery's environments in promotion order (#600 P29, amendments 26h, 2026-11-25d): the
 * environments the delivery reads name become stations, ordered by the longest chain of
 * upstream links into each, with their counts and the held changes waiting to enter them.
 * The map with ladders and gates on their lines is the port's (src/app/views/delivery,
 * MetroCore and mtPlace, #600 M13b1): this page draws the stations as a list, so no second
 * gate layout exists.
 */
import type { DeliveryEnvironments, DeliveryInbox } from './api.ts';

type Count = NonNullable<NonNullable<DeliveryEnvironments['counts']>['byEnvironment']>[number];
type Rung = NonNullable<NonNullable<DeliveryInbox['ladder']>['declared']>[number];

export interface DeliveryStation {
  id: string;
  name: string;
  /** The stations that promote into this one. */
  ups: string[];
  /** Proposed by Pacto (an inferred ladder rung nobody confirmed). */
  inferred: boolean;
  /** Where the environment comes from, in words: the ladder rung's source. */
  source: string;
  count: Count | null;
  held: number;
  frozen: number;
  errored: number;
}

export interface DeliveryMap {
  /** In promotion order: by the longest chain of stations promoting into each, then as the reads name them. */
  stations: DeliveryStation[];
}

/** levels is each station's step: the longest chain of stations promoting into it. A cycle stops counting. */
function levels(stations: DeliveryStation[]): Map<string, number> {
  const by = new Map(stations.map((s) => [s.id, s]));
  const level = new Map<string, number>();
  const visit = (id: string, seen: Set<string>): number => {
    const known = level.get(id);
    if (known !== undefined) return known;
    if (seen.has(id)) return 0;
    seen.add(id);
    const ups = (by.get(id)?.ups ?? []).filter((u) => by.has(u));
    const v = ups.length ? 1 + Math.max(...ups.map((u) => visit(u, seen))) : 0;
    level.set(id, v);
    return v;
  };
  for (const s of stations) visit(s.id, new Set());
  return level;
}

/** direct keeps the upstream environments no other upstream of the same station already feeds. */
function direct(ups: string[], all: Map<string, string[]>): string[] {
  return ups.filter((u) => !ups.some((v) => v !== u && (all.get(v) ?? []).includes(u)));
}

export function deliveryMap(env: DeliveryEnvironments | null, inbox: DeliveryInbox | null): DeliveryMap {
  const ladder = inbox?.ladder;
  const rungs = [...(ladder?.declared ?? []), ...(ladder?.confirmed ?? [])];
  const proposal = ladder?.proposal ?? [];
  const counts = env?.counts?.byEnvironment ?? [];
  const waits = inbox?.byEnvironment ?? [];
  const ups = new Map<string, string[]>();
  const add = (name: string, more: (string | undefined | null)[]) => {
    if (!name) return;
    const have = ups.get(name) ?? [];
    ups.set(name, [...new Set([...have, ...more.filter((u): u is string => !!u && u !== name)])]);
  };
  for (const r of [...rungs, ...proposal]) add(r.name, [r.upstream]);
  for (const c of counts) add(c.environment, c.upstream ?? []);
  for (const w of waits) add(w.environment, w.upstream ?? []);
  for (const list of [...ups.values()]) for (const u of list) if (!ups.has(u)) ups.set(u, []);

  const inferred = new Set(proposal.map((r) => r.name));
  const rungOf = new Map([...rungs, ...proposal].map((r) => [r.name, r]));
  const stations: DeliveryStation[] = [...ups.keys()].map((name) => {
    const w = waits.find((x) => x.environment === name);
    const r = rungOf.get(name);
    return {
      id: name, name, ups: direct(ups.get(name) ?? [], ups), inferred: inferred.has(name),
      source: !r ? '' : `${inferred.has(name) ? 'proposed from' : ladder?.confirmed?.includes(r) ? 'confirmed by a person,' : 'declared,'} ${r.source}`,
      count: counts.find((c) => c.environment === name) ?? null,
      held: w?.held ?? 0, frozen: w?.frozen ?? 0, errored: w?.errored ?? 0,
    };
  });

  const lv = levels(stations);
  // sort is stable: one step keeps the order the reads name its stations in
  return { stations: stations.sort((a, b) => (lv.get(a.id) ?? 0) - (lv.get(b.id) ?? 0)) };
}
