import { describe, it, expect } from 'vitest';
import { fixLineOf, lineText } from './fix.ts';

const succ = { fixKey: 'checks:billing-cycles:lifecycle', severity: 'error', category: 'lifecycle', code: 'SUCCESSOR_OUT_OF_RANGE', service: 'billing-cycles', label: 'billing-cycles uses postgresql', summary: '', accepts: '^16.0.0', successor: '17.0.0', fixRange: '^16.0.0 || ^17.0.0', provider: { kind: 'service', key: 'postgresql', label: 'postgresql' } } as never;

describe('fixLineOf', () => {
  it('names the one contract line a range finding changes and writes the range the server serves (R15-fields)', () => {
    expect(fixLineOf(succ)).toEqual({ svc: 'billing-cycles', dep: 'postgresql', path: 'dependencies.postgresql.compatibility', from: '^16.0.0', to: '^16.0.0 || ^17.0.0' });
    expect(lineText(fixLineOf(succ)!)).toBe('dependencies:\n  - name: postgresql\n    compatibility: ^16.0.0');
  });
  it('has no line without a served range, and none for any other finding', () => {
    const oor = { ...(succ as object), code: 'OUT_OF_RANGE', category: 'out-of-range', successor: undefined, providerVersions: ['2.1.0'], accepts: '', fixRange: '^2.0.0' } as never;
    expect(fixLineOf(oor)?.to).toBe('^2.0.0');
    expect(fixLineOf({ ...(oor as object), fixRange: undefined } as never), 'the client builds no range of its own').toBeNull();
    expect(fixLineOf({ fixKey: 'checks:chargebacks-service:readiness', severity: 'warning', category: 'readiness', code: 'READINESS_BELOW_MINIMUM', service: 'chargebacks-service', summary: '' } as never)).toBeNull();
  });
});

// R17-09 (RC21): a readiness check's next step lands on that claim of the contract, focused, never on the editor opened on
// the service with nothing of the check in view
import { nextStepOf as nextOfReadiness } from './fix.ts';
it('a readiness check lands on its claim on the contract page', () => {
  const n = nextOfReadiness({ category: 'readiness', check: 'runbook', service: 'chargebacks-service', label: 'chargebacks-service 1.3.0', code: 'READINESS_BELOW_MINIMUM', nextAction: { verb: 'edit-contract' } } as never);
  expect(n.href).toBe('#/services/chargebacks-service/contract?focus=runbook');
  expect(n.label).toBe('Add evidence for the runbook check in the contract of chargebacks-service, then run pacto ci');
});
