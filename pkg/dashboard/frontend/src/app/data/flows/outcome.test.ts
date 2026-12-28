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
