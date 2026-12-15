import { describe, it, expect } from 'vitest';
import { ApiError } from '../../lib/api.ts';
import { refusalOf, whyText } from './errors.ts';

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
});
