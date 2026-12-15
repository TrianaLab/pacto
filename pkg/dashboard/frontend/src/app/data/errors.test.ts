import { describe, it, expect } from 'vitest';
import { ApiError } from '../../lib/api.ts';
import { refusalOf, whyText } from './errors.ts';
import { codeWords } from './codeWords.ts';

describe('refusalOf and whyText (frontend-16)', () => {
  it('reads an API refusal by its code, else its status', () => {
    expect(refusalOf(new ApiError(422, 'not allowed', 'NotAllowed'))).toEqual({ code: 'NotAllowed', message: 'not allowed' });
    expect(refusalOf(new ApiError(500, 'boom'))).toEqual({ code: '500', message: 'boom' });
  });
  it('says a dashboard with no block routes has no registry, never a bare 404', () => {
    expect(refusalOf(new ApiError(404, 'not found')).code).toBe('NoRegistry');
    // a subject the kernel does not find answers 404 with its code: that refusal, never NoRegistry
    expect(refusalOf(new ApiError(404, 'no service payments-reconciler', 'NotFound')).code).toBe('NotFound');
  });
  it('reads a refusal object as it is, and anything else as Unknown', () => {
    expect(refusalOf({ code: 'PlanStale', message: 'replan' })).toEqual({ code: 'PlanStale', message: 'replan' });
    expect(refusalOf(new Error('network down'))).toEqual({ code: 'Unknown', message: 'network down' });
    expect(refusalOf(undefined)).toEqual({ code: 'Unknown', message: 'Pacto did not answer' });
    expect(refusalOf('x')).toEqual({ code: 'Unknown', message: 'x' });
  });
  it('whyText is the message alone, a 404 included', () => {
    expect(whyText(new ApiError(404, 'no such draft'))).toBe('no such draft');
    expect(whyText(new Error(''))).toBe('Pacto did not answer');
    expect(whyText(null)).toBe('Pacto did not answer');
  });
  // one plain sentence and one fix for a code a person reads (cold test 3, C9 and C8): never the code itself
  it('words a finding code as a sentence with one fix', () => {
    const w = codeWords('PROVISIONING_NONCONFORMANT', 'Workload does not read its connection Secret', 'pay')!;
    expect(w.say).toMatch(/no workload of pay reads its connection Secret/);
    expect(w.fix).toMatch(/^Deliver /);
    expect(w.to).toBe('#/services/pay?edit=1');
    expect(codeWords('PROVISIONING_NONCONFORMANT', 'Resource differs from its request', 'pay')!.say).toMatch(/differs from what pay asked for/);
    expect(codeWords('NO_SUCH_CODE', '', 'pay')).toBeNull();
  });
});
