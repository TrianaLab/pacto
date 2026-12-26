// R12-05 (RC06): one status per request. The request stepper reads the served claim phase (pkg/facts service.claims),
// the status the Data box says, so a claim its provider has only requested reads "Claimed, not created" on both, never
// "3. Creating" beside "Claimed, not created"; for every served phase the stepper's step follows it.
import { describe, it, expect } from 'vitest';
import { requestAt } from './offerings.ts';
import { requestWord } from '../flows/request.ts';

const st = (claim: string, provisioning: { phase: string; environment: string }[] = []) => ({ uses: true, provisioning, owner: 'team platform', claim }) as never;

describe('the request stepper reads the served claim phase (R12-05)', () => {
  it('a requested claim waits at Approved, in the Data box\'s word', () => {
    expect(requestAt(false, true, st('requested'))).toBe(1);
    expect(requestWord(1, st('requested')).word).toBe('Claimed, not created, step 2 of 4');
  });
  it('only provisioning creates it, and Ready reads Ready', () => {
    expect(requestAt(false, true, st('provisioning', [{ phase: 'Provisioning', environment: 'prod' }]))).toBe(2);
    expect(requestAt(false, true, st('ready', [{ phase: 'Ready', environment: 'prod' }]))).toBe(3);
  });
});
