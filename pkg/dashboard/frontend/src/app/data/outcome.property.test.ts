// R7-08 (RC03), the success-after-write property: for every registered write operation (data/write.ts WRITE) a proposal,
// a draft or an unconfirmed write never says done or Published on any surface that reads the outcome (said() for toasts
// and done states, flowOutcome/outcomeSaid for live regions and result headings), and only a visible write with nothing
// waiting says its done sentence. A new operation in the registry is covered here without a line of its own.
import { describe, it, expect } from 'vitest';
import { WRITE, said, NOT_CONFIRMED, type Outcome, type Pending } from './write.ts';
import { flowOutcome, outcomeSaid } from './blockFlow.svelte.ts';

const DONE = 'Published: it is done.';
const pending = (op: string, state: Pending['state'], who: string): Pending => ({ id: op, op, kind: 'service', name: 'pay', keys: ['service:pay'], at: 0, state, who });
const out = (op: string, visible: boolean, p: Pending | null): Outcome<unknown> => ({ result: {}, obj: { kind: 'service', name: 'pay', keys: ['service:pay'] }, visible, pending: p });

describe('a write says done only once it reads back and nothing waits (RC03)', () => {
  const ops = Object.keys(WRITE);
  it('the registry is not empty', () => expect(ops.length).toBeGreaterThan(5));
  it.each(ops)('%s: a change that waits for a team never says done, read back or not', (op) => {
    for (const visible of [true, false]) {
      const s = said(out(op, visible, pending(op, 'waits', 'team payments')), DONE);
      expect(s).not.toContain('Published');
      expect(s).toContain('waits for team payments');
    }
  });
  it.each(ops)('%s: a write that does not read back says not confirmed', (op) => {
    expect(said(out(op, false, null), DONE)).toBe(NOT_CONFIRMED);
    expect(said(out(op, false, pending(op, 'not visible yet', '')), DONE)).toBe(NOT_CONFIRMED);
  });
  it.each(ops)('%s: a visible write with nothing waiting says its done sentence', (op) => {
    expect(said(out(op, true, null), DONE)).toBe(DONE);
  });
  it('the live region and the result heading say Published only for a served, unproposed, undrafted publish', () => {
    const cases: [{ draft?: boolean }[], string, string[]][] = [];
    for (const draft of [false, true]) for (const team of ['', 'platform']) for (const unc of [[], ['x@sha256:1']]) cases.push([[{ draft }], team, unc]);
    for (const [pub, team, unc] of cases) {
      const o = flowOutcome(pub, team, unc), w = outcomeSaid(o, team);
      const isPub = !pub[0].draft && !team && !unc.length;
      expect(o === 'published', JSON.stringify([pub, team, unc])).toBe(isPub);
      expect(w === 'Published', w).toBe(isPub);
      if (team) expect(w).toContain(`waits for team ${team}`);
    }
    expect(flowOutcome([], '', []), 'nothing sent yet').toBe('');
  });
});
