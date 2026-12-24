// What holds a step, in words, apart from the server's step evaluation (RC10: the gates into a Stage, their results, its
// hold and whether Approve is offered are the server's, GET /api/delivery/steps; data/api/steps.ts reads them).
// heldBy: what one gate type holds now over every step it guards (the services it keeps waiting, as each ladder's held
// counts say), 'unknown' when one of its verdicts there is unknown. The gate dialog, the drawing's gate label and the
// Delivery strip read this one count (R8-03, RC10).
type LadderGates = { gates: Record<string, readonly { type: string; state?: string }[]>; held?: Record<string, number> | null };
export function heldBy(ladders: readonly LadderGates[], type: string): number | 'unknown' {
  let n = 0;
  for (const l of ladders) for (const [sg, gs] of Object.entries(l.gates)) {
    const x = gs.find((y) => y.type === type);
    if (!x) continue;
    if (x.state === 'unknown') return 'unknown';
    if (x.state === 'holding') n += l.held?.[sg] ?? 0;
  }
  return n;
}

// What holds one environment row of a service (R9-03, RC10): a freeze, a failed change or a change waiting for a person's
// decision, three states that never read as one another. A frozen row reads frozen, never "a change waits for a person to
// decide": nothing waits for a decision there, and the To do lists none. rowHoldSaid is the one phrase every surface (the
// service's ladder, the isometric Stage label) says it in: '' when nothing holds the row.
export type RowHold = { hold?: 'frozen' | 'failed' | 'decision' | ''; holdWhy?: string; wait?: string; held?: boolean; unknown?: boolean };
export function rowHoldSaid(r: RowHold, waits = ''): string {
  if (r.hold === 'frozen') return `${r.holdWhy ? r.holdWhy.replace(/^frozen/i, 'Frozen') : 'Frozen'}; nothing promotes here until a person unfreezes it`;
  if (r.hold === 'failed') return 'its last change failed; nothing promotes here until it is fixed or rolled back';
  if (r.hold === 'decision' || (r.held && !r.hold)) return `${r.wait ? `${r.wait} waits` : waits ? `${waits} waits` : 'a change waits'} for a person to decide`;
  return r.unknown ? 'whether a change waits is unknown' : '';
}
