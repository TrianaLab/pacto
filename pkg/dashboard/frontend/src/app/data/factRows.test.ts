import { describe, it, expect } from 'vitest';
import { stageOfRow, decisionOfRow, findingOfRow, gateOfRow, bundleOfRow, keyedRow, rowKeys, countedRow, checkedRow, callerOfRow } from './factRows.ts';

describe('fact rows', () => {
  it('reads each row kind the server writes', () => {
    expect(stageOfRow('payments-api prod (payments/payments-api-prod)')).toEqual({ svc: 'payments-api', env: 'prod' });
    expect(decisionOfRow('payments/promote-1 payments-api 1.2.0 prod')).toEqual({ ns: 'payments', name: 'promote-1', svc: 'payments-api', ver: '1.2.0', env: 'prod' });
    expect(decisionOfRow('promote-1 payments-api ? prod')).toEqual({ ns: '', name: 'promote-1', svc: 'payments-api', ver: '', env: 'prod' });
    expect(findingOfRow('service:default/payments-api NON_COMPLIANT 3 checks fail')).toEqual({ kind: 'service', key: 'default/payments-api', name: 'payments-api', href: '#/services/payments-api', code: 'NON_COMPLIANT', why: '3 checks fail' });
    expect(findingOfRow('external:stripe UNOWNED')).toEqual({ kind: 'external', key: 'stripe', name: 'stripe', href: '#/externals/stripe', code: 'UNOWNED', why: '' });
    expect(findingOfRow('cluster:x')).toEqual({ kind: 'cluster', key: 'x', name: 'x', href: '#/clusters/x', code: '', why: '' });
    expect(findingOfRow('owner:team:pay UNOWNED none').href).toBe('#/teams/pay');
    expect(bundleOfRow('postgres via db')).toEqual({ offering: 'postgres', dep: 'db' });
    expect(keyedRow('network Network and edge')).toEqual({ key: 'network', rest: 'Network and edge' });
    expect(rowKeys({ state: 'known', key: 'a', unit: '', scope: {}, asOf: '', total: 2, rows: ['x 1', 'y'], more: false }, { state: 'known', key: 'b', unit: '', scope: {}, asOf: '', total: 1, rows: ['ns/z svc 1 prod'], more: false })).toEqual(new Set(['x', 'y', 'ns/z']));
    expect(rowKeys({ state: 'loading', key: 'a' })).toBeNull();
    expect(countedRow('Apache-2.0: 12')).toEqual({ id: 'Apache-2.0', n: 12 });
    expect(checkedRow('error SCHEMA_TYPE spec.x is not a string')).toEqual({ severity: 'error', code: 'SCHEMA_TYPE', message: 'spec.x is not a string' });
    expect(checkedRow('warning X')).toEqual({ severity: 'warning', code: 'X', message: '' });
    expect(callerOfRow('name=web&route=%2Fpay&recon=both&status=Compliant&domain=shop&compatibility=%5E1.0.0')).toEqual({ name: 'web', how: 'route /pay', state: 'ok', recon: 'both', domain: 'shop', compatibility: '^1.0.0', inferred: false });
    expect(callerOfRow('name=web')).toEqual({ name: 'web', how: '', state: 'unknown', inferred: false });
    expect(callerOfRow('name=audit&recon=observed&inferred=true').state).toBe('inferred');
    expect(keyedRow('x')).toEqual({ key: 'x', rest: '' });
    expect(bundleOfRow('postgres')).toEqual({ offering: 'postgres', dep: 'postgres' });
    expect(gateOfRow('type=soak&platform=true&state=holding&rule=soak+2h&stages=3&holds=1&group=after&block=b')).toEqual({ type: 'soak', state: 'holding', rule: 'soak 2h', stages: 3, holds: 1, platform: true, group: 'after', block: 'b' });
    expect(gateOfRow('type=person&platform=false&state=&rule=&stages=0&holds=0&group=services')).toEqual({ type: 'person', state: '', rule: '', stages: 0, holds: 0, platform: false, group: 'services' });
  });
});
