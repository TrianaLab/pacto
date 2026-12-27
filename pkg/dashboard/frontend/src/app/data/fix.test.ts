import { describe, it, expect } from 'vitest';
import { fixLineOf, lineText } from './fix.ts';

const succ = { fixKey: 'checks:billing-cycles:lifecycle', severity: 'error', category: 'lifecycle', code: 'SUCCESSOR_OUT_OF_RANGE', service: 'billing-cycles', label: 'billing-cycles uses postgresql', summary: '', accepts: '^16.0.0', successor: '17.0.0', provider: { kind: 'service', key: 'postgresql', label: 'postgresql' } } as never;

describe('fixLineOf', () => {
  it('names the one contract line a range finding changes and the range that takes the successor', () => {
    expect(fixLineOf(succ)).toEqual({ svc: 'billing-cycles', dep: 'postgresql', path: 'dependencies.postgresql.compatibility', from: '^16.0.0', to: '^16.0.0 || ^17.0.0' });
    expect(lineText(fixLineOf(succ)!)).toBe('dependencies:\n  - name: postgresql\n    compatibility: ^16.0.0');
  });
  it('widens an out-of-range dependency to the version that runs, and has no line for any other finding', () => {
    const oor = { ...(succ as object), code: 'OUT_OF_RANGE', category: 'out-of-range', successor: undefined, providerVersions: ['2.1.0'], accepts: '' } as never;
    expect(fixLineOf(oor)?.to).toBe('^2.0.0');
    expect(fixLineOf({ fixKey: 'checks:chargebacks-service:readiness', severity: 'warning', category: 'readiness', code: 'READINESS_BELOW_MINIMUM', service: 'chargebacks-service', summary: '' } as never)).toBeNull();
  });
});
