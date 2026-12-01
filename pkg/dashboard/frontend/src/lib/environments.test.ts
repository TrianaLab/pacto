import { describe, it, expect } from 'vitest';
import { statusParts, attention, expiryLine, requestedBy, targetState, targetTip, providerConfigName } from './environments.ts';

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const env = (over: Record<string, unknown> = {}): any => ({ name: 'pr-1', running: 0, declarations: [], ...over });
const decl = (over: Record<string, unknown> = {}) => ({ source: 'contract', provenance: 'declared', lifetime: 'temporary', publisher: 'a@x', service: {}, revision: {}, ...over });

describe('environments', () => {
  it('reads an unknown phase, join and readiness as unknown, hatched', () => {
    const parts = statusParts(env({ declarations: [decl()], provisioning: { phase: 'Unknown', verified: false, provenance: 'observed' }, join: 'unknown', ready: 'unknown' }));
    expect(parts.map((p) => [p.key, p.word, p.hatch])).toEqual([['declared', 'by 1 service', false], ['provisioned', 'unknown', true], ['joined', 'unknown', true], ['ready', 'unknown', true]]);
  });
  it('says an unsigned phase is unsigned and a waiting join is waiting', () => {
    const parts = statusParts(env({ provisioning: { phase: 'Provisioning', verified: false, provenance: 'observed' }, join: 'waiting', ready: 'not-ready' }));
    expect(parts.map((p) => p.word)).toEqual(['only observed', 'provisioning (unsigned)', 'waiting to join', 'not ready']);
  });
  it('lists what needs a person, worst first', () => {
    const rows = attention(env({ ready: 'not-ready', readyReason: 'Failed', join: 'waiting', declarations: [decl({ expired: true })],
      targets: { completeness: 'partial', items: [{ name: 'prod-eu', state: 'unavailable', code: 'ProviderConfigMissing', reason: 'missing', parameter: 'target', providerConfig: 'a/b/prod-eu' }, { name: 'x', state: 'unknown', reason: 'not read', parameter: 'target', providerConfig: 'a/b/x' }] } }));
    expect(rows.map((r) => r.key)).toEqual(['ready', 'join', 'target-prod-eu', 'target-x', 'expired']);
    expect(rows[2].text).toBe('Target prod-eu unavailable: ProviderConfigMissing, missing');
  });
  it('says when the environment ends', () => {
    expect(expiryLine(env({ declarations: [decl({ expires: '2026-12-02T10:00:00Z' }), decl({ expires: '2026-12-03T10:00:00Z' })] }))).toBe('Expires 2026-12-03 10:00 UTC, then retired.');
    expect(expiryLine(env({ declarations: [decl({ expires: '2026-12-02T10:00:00Z', expired: true })] }))).toContain('Expired');
    expect(expiryLine(env({ declarations: [decl({ lifetime: 'persistent' })] }))).toBe('');
  });
  it('names the declarer and how many more', () => {
    expect(requestedBy(env({ declarations: [decl(), decl({ publisher: 'b@x' })] }))).toBe('a@x and 1 more');
    expect(requestedBy(env())).toBe('');
  });
  it('words targets, risk as a risk', () => {
    expect(targetState('risk').word).toBe('risk: static keys');
    expect(targetState('nonsense').word).toBe('unknown');
    expect(targetTip({ name: 'p', state: 'unavailable', parameter: 'target', providerConfig: 'a/b/p', reason: 'missing', code: 'ProviderConfigMissing', next: 'create it' }))
      .toBe('ProviderConfig a/b/p. missing. Code ProviderConfigMissing. Next: create it.');
    expect(providerConfigName('aws.upbound.io/v1beta1/ProviderConfig/prod-eu')).toBe('prod-eu');
  });
});
