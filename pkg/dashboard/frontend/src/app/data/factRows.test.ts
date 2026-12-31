import { asRows } from './facts.testkit.ts';
import * as rowReaders from './factRows.ts';
import { describe, it, expect } from 'vitest';
import { stageOfRow, decisionOfRow, findingOfRow, gateOfRow, bundleOfRow, keyedRow, rowKeys, countedRow, checkedRow, callerOfRow, previewOfRow, reviewOfRow, fixOfRow, referrerOfRow, problemOfRow, kindKeyOfRow, svcKeyOfRow, mayOfRow, pathOfRow, messageOfRow, rowText } from './factRows.ts';

describe('fact rows', () => {
  it('reads each row kind the server writes', () => {
    expect(stageOfRow('payments-api prod (payments/payments-api-prod)')).toEqual({ svc: 'payments-api', env: 'prod' });
    expect(decisionOfRow('payments/promote-1 payments-api 1.2.0 prod')).toEqual({ key: 'payments/promote-1', ns: 'payments', name: 'promote-1', svc: 'payments-api', ver: '1.2.0', env: 'prod' });
    expect(decisionOfRow('promote-1 payments-api ? prod')).toEqual({ key: 'promote-1', ns: '', name: 'promote-1', svc: 'payments-api', ver: '', env: 'prod' });
    expect(findingOfRow('service:default/payments-api NON_COMPLIANT 3 checks fail')).toEqual({ kind: 'service', key: 'default/payments-api', name: 'payments-api', href: '#/services/payments-api', code: 'NON_COMPLIANT', why: '3 checks fail' });
    expect(findingOfRow('external:stripe UNOWNED')).toEqual({ kind: 'external', key: 'stripe', name: 'stripe', href: '#/externals/stripe', code: 'UNOWNED', why: '' });
    expect(findingOfRow('cluster:x')).toEqual({ kind: 'cluster', key: 'x', name: 'x', href: '#/clusters/x', code: '', why: '' });
    expect(findingOfRow('owner:team:pay UNOWNED none').href).toBe('#/teams/pay');
    expect(bundleOfRow('postgres via db')).toEqual({ offering: 'postgres', dep: 'db', claim: false });
    expect(keyedRow('network Network and edge')).toEqual({ key: 'network', rest: 'Network and edge' });
    expect(rowKeys({ state: 'known', key: 'a', unit: '', scope: {}, asOf: '', total: 2, rows: asRows('x 1', 'y'), more: false }, { state: 'known', key: 'b', unit: '', scope: {}, asOf: '', total: 1, rows: asRows('ns/z svc 1 prod'), more: false })).toEqual(new Set(['x', 'y', 'ns/z']));
    expect(rowKeys({ state: 'loading', key: 'a' })).toBeNull();
    expect(countedRow('Apache-2.0: 12')).toEqual({ id: 'Apache-2.0', n: 12 });
    expect(checkedRow('error SCHEMA_TYPE spec.x is not a string')).toEqual({ severity: 'error', code: 'SCHEMA_TYPE', message: 'spec.x is not a string' });
    expect(checkedRow('warning X')).toEqual({ severity: 'warning', code: 'X', message: '' });
    expect(callerOfRow('name=web&route=%2Fpay&recon=both&status=Compliant&domain=shop&compatibility=%5E1.0.0')).toEqual({ name: 'web', href: '#/services/web', how: 'route /pay', state: 'ok', recon: 'both', domain: 'shop', compatibility: '^1.0.0', inferred: false });
    expect(callerOfRow('name=web')).toEqual({ name: 'web', href: '#/services/web', how: '', state: 'unknown', inferred: false });
    expect(callerOfRow('name=audit&recon=observed&inferred=true').state).toBe('inferred');
    // an inferred workload's label names no service: its page is found by the key the row carries
    expect(callerOfRow('name=shop%2FDeployment%2Flegacy-billing&key=k8s%3Aprod%2Fshop%2FDeployment%2Flegacy-billing&inferred=true').href).toBe('#/services/k8s%3Aprod%2Fshop%2FDeployment%2Flegacy-billing');
    expect(keyedRow('x')).toEqual({ key: 'x', rest: '' });
    expect(bundleOfRow('postgres')).toEqual({ offering: 'postgres', dep: '', claim: true }); // a configured offering (fleet TemplateClaims): no dependency to remove
    expect(gateOfRow('type=soak&platform=true&state=holding&rule=soak+2h&stages=3&holds=1&group=after&block=b')).toEqual({ type: 'soak', state: 'holding', rule: 'soak 2h', stages: 3, holds: 1, platform: true, group: 'after', block: 'b' });
    expect(previewOfRow('preview:preview-ab12 true 900 payments prod')).toEqual({ name: 'preview-ab12', service: 'payments', from: 'prod', ready: true, ttlLeft: 900 });
    expect(previewOfRow('ladder:sha256:a')).toBeNull();
    expect(previewOfRow('preview:preview-ab12 false ? payments prod')?.ttlLeft, 'seconds left the row does not write are unknown, never 0').toBeUndefined();
    expect(reviewOfRow('ladder:sha256:a')).toEqual({ type: 'ladder', key: 'ladder:sha256:a' });
    expect(reviewOfRow('review:ci')).toEqual({ type: 'ci', key: 'review:ci' });
    // R11-01: the found-running row: the only service it names, or how many
    expect(reviewOfRow('review:found 1 k8s:c1%2Fshop%2FDeployment%2Fcart cart')).toEqual({ type: 'found', key: 'review:found', n: 1, svcKey: 'k8s:c1%2Fshop%2FDeployment%2Fcart', name: 'cart' });
    expect(reviewOfRow('review:found 3')).toEqual({ type: 'found', key: 'review:found', n: 3, svcKey: '', name: '' });
    expect(reviewOfRow('preview:p true 9 s e').type).toBe('preview');
    expect(reviewOfRow('d-1 offering postgres small')).toMatchObject({ type: 'draft', key: 'd-1', id: 'd-1', kind: 'offering', name: 'postgres small' });
    expect(fixOfRow('ent:service:pay%2Fapi')).toEqual({ key: 'ent:service:pay%2Fapi', svc: 'pay/api' });
    expect(fixOfRow('checks:payments:runtime')).toEqual({ key: 'checks:payments:runtime', svc: 'payments' });
    expect(referrerOfRow('signature sha256:ab')).toEqual({ kind: 'signature', digest: 'sha256:ab' });
    expect(problemOfRow('service:default/payments-api NON_COMPLIANT why').name).toBe('payments-api');
    expect(problemOfRow('default/payments-api').name).toBe('payments-api');
    expect(kindKeyOfRow('external:stripe')).toEqual({ key: 'external:stripe', name: 'stripe' });
    expect(svcKeyOfRow('default/payments-api')).toEqual({ key: 'default/payments-api', name: 'payments-api' });
    expect(mayOfRow('allowed=true&ask=change&who=team%3Apay&why=&na=')).toEqual({ allowed: true, ask: 'change', who: 'team:pay', why: '', na: '' });
    expect(pathOfRow('github.com/acme/pay api')).toBe('github.com/acme/pay%20api');
    expect(messageOfRow('disk full. ')).toBe('disk full');
    expect(rowText(asRows('a b')[0])).toBe('a b');
    expect(gateOfRow('type=person&platform=false&state=&rule=&stages=0&holds=0&group=services')).toEqual({ type: 'person', state: '', rule: '', stages: 0, holds: 0, platform: false, group: 'services' });
  });
});

// RC60 (lane factunion debt): every reader of this module, the ones added later included, is held to it: a number a reader
// returns is one the row writes. A row that leaves a count out (a gate row with no holds, a counted row with no count) or
// writes no number there reads as absent, unknown, never as 0.
describe('no row reader invents a number (RC60)', () => {
  const digitless = ['', 'x', 'a b c d', 'type=person&state=passed', 'stages=&holds=', 'stages=x&holds=y', 'licence: ', 'licence: many', 'svc|id', 'a via b', 'service:x CODE why'];
  const numbers = (v: unknown): number[] => (typeof v === 'number' ? [v] : v && typeof v === 'object' ? Object.values(v).flatMap(numbers) : []);
  it('reads no number from a row that writes none', () => {
    const readers = Object.entries(rowReaders).filter(([, f]) => typeof f === 'function' && f.length === 1) as [string, (r: string) => unknown][];
    expect(readers.length, 'every reader of data/factRows.ts').toBeGreaterThan(8);
    const got = readers.flatMap(([name, f]) => digitless.flatMap((r) => numbers(f(r)).map((n) => `${name}(${JSON.stringify(r)}) = ${n}`)));
    expect(got).toEqual([]);
  });
  it('reads the number a row writes', () => {
    expect(rowReaders.gateOfRow('type=person&stages=3&holds=0')).toMatchObject({ stages: 3, holds: 0 });
    expect(rowReaders.countedRow('MIT: 12')).toEqual({ id: 'MIT', n: 12 });
  });
});
