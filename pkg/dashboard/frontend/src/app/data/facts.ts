// The facts layer's selectors (unified audit round 5, lane sources). One exported selector per domain fact, each backed by
// the one store it is read from; views and components read a fact here (or in the data/ module named beside it) and
// never re-derive it (facts.arch.test.ts). The lanes that consume a fact import it from this file.
import { pendingOf, pendingAll, pendingSaid, type Pending } from './write.ts';
import { read as readDraft, type DraftRec } from './draftStore.ts';
export { complianceTally, tallySaid, type Tally } from './verdict.ts';

// ── pending operations (RC03, RC51) ── what waits on an object, from the one write path's registry (data/write.ts): a
// change sent and not read back yet, or one that waits for a person. Reactive in a view.
export const pendingOps = (key: string): Pending[] => pendingOf(key);
// pendingOfKind: every pending change to an object of kind that is not live yet (a publish that waits, or not visible yet),
// so a list of that kind shows it as pending with who accepts it, never as live and never as missing
export const pendingOfKind = (kind: string): Pending[] => pendingAll().filter((p) => p.kind === kind && p.state !== 'sending');
export { pendingSaid };

// ── draft against live (RC03, RC46) ── what a drawing, a list or Code shows for an object: the live revision, and apart
// from it the person's draft (the one draft store) and what waits to be accepted. live is false for an object that only
// exists as a pending change.
export type DraftVsLive = { pending: Pending[]; draft: DraftRec<unknown> | null; waits: string };
export function draftVsLive(kind: string, name: string, draftKind = kind): DraftVsLive {
  const pending = pendingOf(`${kind}:${name}`).filter((p) => p.state !== 'sending');
  const w = pending.find((p) => p.state === 'waits');
  return { pending, draft: readDraft(draftKind, name), waits: w ? pendingSaid(w) : pending[0] ? pendingSaid(pending[0]) : '' };
}
