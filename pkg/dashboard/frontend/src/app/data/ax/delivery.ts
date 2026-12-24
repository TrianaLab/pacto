// Delivery Now's counts (round 9, M-A1, R8-01): every count heads the rows it is taken over, from one selector, so
// "Moving now" never says 7 over two rows. Moving now and Waiting split the map's changes by their own state: a held
// change is waiting (once per change), a running or moving one is on its way. The server's movingTotal counts every change
// that has not concluded (waiting ones too), so it never heads the Moving now rows; it only says how many the read left
// out when the server's list stopped at its cap.
import { plural } from '../../kit/kit.ts';
import type { DlvModel, Tok } from '../api/delivery.ts';

// MOVING_CAP: how many changes the server's moving list carries at most (delivery_reads.go)
export const MOVING_CAP = 200;
export type Counted<T> = { rows: T[]; total: number; unit: string; scope: string; more: number };

export function nowCounts(M: Pick<DlvModel, 'toks' | 'asked' | 'movingTotal'>) {
  // R11-03 (RC10): a freeze or a pause is the Stage's state (Tok.hold), never a candidate waiting: it stays out of the count
  const held = [...new Map(M.toks.filter((t) => t.st === 'held' && !t.hold).map((t) => [t.key, t])).values()];
  const moving = M.toks.filter((t) => t.st === 'running' || t.st === 'moving');
  // the changes the server counted but did not list (only once its list is cut): never added to the rows' own count
  const cut = M.movingTotal > MOVING_CAP ? Math.max(0, M.movingTotal - moving.length - held.length) : 0;
  return {
    waiting: { rows: held, asked: M.asked, total: held.length + M.asked.length, unit: 'change', scope: 'delivery', more: 0 },
    // the Stages a freeze or a pause holds: listed as Stages beside Waiting, never counted as changes
    holds: [...new Map(M.toks.filter((t) => !!t.hold).map((t) => [t.key, t])).values()],
    moving: { rows: moving, total: moving.length, unit: 'change', scope: 'delivery', more: cut } satisfies Counted<Tok>,
  };
}
// countSaid: a count heading its rows, with the rows the read left out said apart ("2, and 40 more Pacto did not list")
export const countSaid = (c: { total: number; more: number }) => (c.more ? `${c.total}, and ${c.more} more not listed` : `${c.total}`);

// laddersSaid: the ladders the map draws, of the ones the published platform map holds when a team scope narrows them
export function laddersSaid(shown: number, total: number | null, scoped: boolean) {
  const narrowed = total != null && scoped && shown < total;
  return { narrowed, said: narrowed ? `${shown} of ${total}, the ones your team follows` : plural(shown, 'ladder') };
}

// decidable: a change a person decides now (Approve or Reject): asked to hold for a person and not held by anything else
export const decidable = (n: { held?: boolean | null; acts: readonly (readonly [string, ...unknown[]])[] }) => !n.held && n.acts.some(([a]) => a.startsWith('hold:'));
// pactoStageSaid: one of Pacto's own Stages as its switch reads it: verified (ok) or not verified yet (unknown)
export { pactoStageSaid } from '../status.ts';
// traceTone: the published station's tone: unsigned versions warn, unknown ones are unknown, else ok
export const traceTone = (c: { unsigned: number; unknown: number }) => (c.unsigned ? 'warn' : c.unknown ? 'unknown' : 'ok');
