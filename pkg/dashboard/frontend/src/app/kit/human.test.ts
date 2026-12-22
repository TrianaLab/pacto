import { describe, it, expect } from 'vitest';
import { human, humanText, identity, operationName, digest, nameClusters } from './human.ts';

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
  // a member cluster's record names it by its target-snapshot source: its name once a clusters read named it, never the uid
  it('reads a cluster source as the cluster, never its uid', () => {
    const src = 'targets-c2d8a6f0-5e1b-4a73-9c4d-8b2f6e0a1d95';
    expect(operationName(src)).toBe('a member cluster');
    nameClusters([{ uid: 'c2d8a6f0-5e1b-4a73-9c4d-8b2f6e0a1d95', name: 'us-west' }]);
    expect(operationName(src)).toBe('cluster us-west');
    // any other source the member reports through reads as that cluster's, never its uid
    expect(operationName('mesh-c2d8a6f0-5e1b-4a73-9c4d-8b2f6e0a1d95')).toBe('the mesh source of cluster us-west');
    expect(operationName('traces-00000000-5e1b-4a73-9c4d-8b2f6e0a1d95')).toBe('the traces source of a member cluster');
  });
  it('shortens a digest', () => expect(digest(`sha256:${'a'.repeat(64)}`)).toBe('sha256:aaaaaaaaaaaa…'));
});

describe('humanText (the cause renderer, U23)', () => {
  it('reads every code, identity and operation inside a sentence in words', () => {
    expect(humanText('INTERFACE_PROTOCOL_MISMATCH: api speaks grpc, observed by oidc:carol@x.io after payments-restart-50-restart'))
      .toBe('interface protocol mismatch: api speaks grpc, observed by carol@x.io after Restart of payments');
    expect(humanText('Readiness below 80')).toBe('Readiness below 80');
  });
});
