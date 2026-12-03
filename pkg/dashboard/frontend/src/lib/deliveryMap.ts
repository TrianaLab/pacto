/**
 * Delivery's live metro map (#600 P29, amendments 26h, 2026-11-25d): the environments the
 * delivery reads name become stations, the installation ladder (or, without one, every
 * chain of upstream links) becomes the lines, and the held changes waiting to enter an
 * environment become a marker on the segment into it. Only what the reads serve: the
 * per-segment gate rules and the moving changes have no read yet, so the map draws none.
 */
import type { DeliveryEnvironments, DeliveryInbox } from './api.ts';
import { metroPaths, type MarkerAsk, type MetroLine, type MetroStation } from './metro.ts';

type Count = NonNullable<NonNullable<DeliveryEnvironments['counts']>['byEnvironment']>[number];
type Rung = NonNullable<NonNullable<DeliveryInbox['ladder']>['declared']>[number];

export interface DeliveryStation extends MetroStation {
  name: string;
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
  stations: DeliveryStation[];
  lines: MetroLine[];
  markers: (MarkerAsk & { env: string; n: number })[];
}

/** direct keeps the upstream environments no other upstream of the same station already feeds. */
function direct(ups: string[], all: Map<string, string[]>): string[] {
  return ups.filter((u) => !ups.some((v) => v !== u && (all.get(v) ?? []).includes(u)));
}

/** ladderPath orders the declared and confirmed rungs by their upstream links, from the one nothing feeds. */
function ladderPath(rungs: Rung[]): string[] {
  const names = new Set(rungs.map((r) => r.name));
  const path: string[] = [];
  let cur = rungs.find((r) => !r.upstream || !names.has(r.upstream));
  while (cur && !path.includes(cur.name)) {
    path.push(cur.name);
    cur = rungs.find((r) => r.upstream === cur!.name);
  }
  return path;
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

  const path = ladderPath(rungs);
  const lines: MetroLine[] = path.length > 1
    ? [{ id: 'ladder', name: 'Installation ladder', path }, ...proposal.filter((r) => r.upstream).map((r) => ({ id: `proposed:${r.name}`, name: `${r.name} (proposed)`, path: [r.upstream!, r.name], inferred: true }))]
    : metroPaths(stations).map((p, i) => ({ id: `path:${i}`, name: `${p[0]} to ${p.at(-1)}`, path: p }));

  const markers = stations.filter((s) => s.held > 0).flatMap((s) => {
    const l = lines.find((x) => x.path.indexOf(s.id) > 0);
    if (!l) return [];
    const from = l.path[l.path.indexOf(s.id) - 1];
    return [{ id: `wait:${s.id}`, line: l.id, from, to: s.id, env: s.id, n: s.held }];
  });
  return { stations, lines, markers };
}
