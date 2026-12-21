import { describe, it, expect } from 'vitest';
import { human, identity, operationName, digest } from './human.ts';

// U24 (RC22): one humanizer for codes, enums, keys, ids and identities
describe('human', () => {
  it.each([
    ['INTERFACE_PROTOCOL_MISMATCH', 'Interface protocol mismatch'], ['READINESS_BELOW_MINIMUM', 'Readiness below minimum'],
    ['ReadinessBelowMinimum', 'Readiness below minimum'], ['notAffected', 'not affected'], ['spec.gates.vulnerabilities', 'gates vulnerabilities'],
    ['oidc:alice@example.com', 'alice@example.com'], ['agent:refunds-agent', 'refunds-agent (agent)'], ['system:serviceaccount:agents:pay-agent', 'pay-agent (agent)'],
    ['payments-restart-50-restart', 'Restart of payments'], ['payments-freeze-42-freeze', 'Freeze of payments'],
    ['payments-service', 'payments-service'], ['Already words.', 'Already words.'], ['GitHub', 'GitHub'],
  ])('%s reads %s', (raw, want) => expect(human(raw)).toBe(want));
  it('keeps both sides of on behalf of', () => expect(identity('agent:refunds-agent on behalf of oidc:alice@example.com')).toBe('refunds-agent (agent) on behalf of alice@example.com'));
  it('leaves a name that is no operation', () => expect(operationName('orders-service')).toBe('orders-service'));
  it('shortens a digest', () => expect(digest(`sha256:${'a'.repeat(64)}`)).toBe('sha256:aaaaaaaaaaaa…'));
});
