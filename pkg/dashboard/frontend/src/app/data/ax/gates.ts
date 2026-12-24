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

