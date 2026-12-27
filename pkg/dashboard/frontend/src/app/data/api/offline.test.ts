import { describe, it, expect, afterEach } from 'vitest';
import { offlineService, offlineContract } from './offline.ts';
import { route } from '../../router.ts';

const d = {
  name: 'payments', version: '2.1.0', contractStatus: 'Compliant', source: 'local', owner: { team: 'billing' }, domain: 'payments',
  dependencies: [{ name: 'ledger', ref: 'oci://x/ledger', required: true, compatibility: '^1.0.0' }, { name: 'stripe', ref: '', required: false, external: true, compatibilityUnknown: true, compatibility: 'unknown' }],
  interfaces: [{ name: 'api', type: 'http', endpoints: [{ method: 'GET', path: '/a' }] }],
  validation: { valid: false, errors: [{ code: 'E1', path: 'service', message: 'bad' }], warnings: [{ code: 'W1', path: 'x', message: 'meh' }] },
  metadata: { tier: 'gold' },
} as never;

describe('the offline export', () => {
  afterEach(() => { delete (globalThis as { __PACTO_STATIC__?: unknown }).__PACTO_STATIC__; });

  it('draws a service page from the legacy details, partial and never positive where it cannot know', () => {
    const m = offlineService(d);
    expect(m).toMatchObject({ kind: 'service', name: 'payments', team: 'billing', state: 'ok', status: null, meta: { completeness: 'partial' }, hiddenConsumers: null, targets: [] });
    expect(m.deps.map((x) => [x.name, x.ext, x.compatibility, x.rangeStatus])).toEqual([['ledger', false, '^1.0.0', 'unknown'], ['stripe', true, '', 'unknown']]);
    expect(m.code.files).toHaveLength(1);
  });

  it('draws a contract page with its findings, interfaces and metadata', () => {
    const m = offlineContract(d);
    expect(m.findings.map((f) => [f.severity, f.code])).toEqual([['error', 'E1'], ['warning', 'W1']]);
    expect(m.ifaces[0]).toMatchObject({ name: 'api', ops: 1 });
    expect(m.metadata).toEqual([{ key: 'tier', value: 'gold' }]);
    expect(m.valid).toBe(false);
  });

  it('routes an export to its service and contract pages and every other address to its service', () => {
    (globalThis as { __PACTO_STATIC__?: unknown }).__PACTO_STATIC__ = { service: 'payments', routes: [] };
    expect(route('#/')).toEqual({ kind: 'redirect', to: '#/services/payments' });
    expect(route('#/delivery')).toEqual({ kind: 'redirect', to: '#/services/payments' });
    for (const h of ['#/services/payments', '#/services/payments/contract', '#/services/payments/v/2.1.0']) expect(route(h).kind).toBe('area');
  });
});
