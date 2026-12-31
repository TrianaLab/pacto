// R7-07 (RC50), the property: for every decision a person records, the recorded outcome names who decided and, for a
// reject, the reason they typed; a reject is never said as nobody answering, and no wording doubles the verb
import { describe, it, expect } from 'vitest';
import { recordedOutcome, reasonSaid } from './outcome.ts';

describe('recordedOutcome', () => {
  it.each(['reject', 'approve', 'accept-unknown'])('%s names who decided and carries the reason', (decision) => {
    const r = recordedOutcome([{ by: 'alice@example.com', decision, note: 'needs the new schema first', accessAt: '2026-12-23T10:00:00Z' }])!;
    expect(r.decision).toBe(decision);
    expect(r.text).toMatch(/alice/);
    expect(r.text).toContain('Reason: needs the new schema first');
    expect(r.text).not.toMatch(/(Rejected|Approved)\W+\1/);
    expect(r.text).not.toMatch(/nobody|cannot tell/i);
  });
  it('a reject wins over an earlier approve, and an empty reason says so', () => {
    const r = recordedOutcome([{ by: 'bob', decision: 'approve' }, { by: 'alice', decision: 'reject', note: '' }])!;
    expect(r.decision).toBe('reject');
    expect(r.text).toContain('No reason given');
  });
  it('nobody decided: null', () => { expect(recordedOutcome([])).toBeNull(); expect(recordedOutcome(null)).toBeNull(); });
  it('reasonSaid', () => { expect(reasonSaid(' x ')).toBe('Reason: x'); expect(reasonSaid('')).toBe('No reason given'); });
});

import { opPhaseSaid, followOp } from './outcome.ts';
import { api } from '../../../lib/api.ts';
import { vi } from 'vitest';
// R11-26 (RC50): an operation's toast says the phase its record holds, and a running one follows the record
describe('opPhaseSaid and followOp (R11-26)', () => {
  it('says each phase in the server\'s words: Concluded is done, never running', () => {
    expect(opPhaseSaid({ phase: 'Concluded', outcome: 'Succeeded' })).toBe('is done');
    expect(opPhaseSaid({ phase: 'Concluded', outcome: 'Failed' })).toMatch(/^failed/);
    expect(opPhaseSaid({ phase: 'Running' })).toBe('is running');
    expect(opPhaseSaid({ phase: 'Verifying' })).toBe('is running');
    expect(opPhaseSaid({ phase: 'Held' })).toMatch(/waits/);
    expect(opPhaseSaid({ phase: 'Pending' })).toBe('is requested');
    expect(opPhaseSaid(undefined)).toBe('is requested');
  });
  it('follows a running operation until its record leaves running, then says it once', async () => {
    const phases = ['Running', 'Verifying', 'Concluded'];
    const read = vi.spyOn(api, 'deliveryOperation').mockImplementation(async () => ({ operation: { status: { phase: phases.shift() ?? 'Concluded', outcome: 'Succeeded' } } }) as never);
    const said: string[] = [];
    await followOp('payments', 'op-1', (s) => said.push(opPhaseSaid(s)), 0);
    expect(said).toEqual(['is done']);
    expect(read).toHaveBeenCalledTimes(3);
    read.mockRestore();
  });
});
