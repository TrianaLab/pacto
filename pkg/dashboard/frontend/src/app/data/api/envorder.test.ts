import { describe, it, expect } from 'vitest';
import { envOrder, byEnvOrder } from './delivery.ts';
import { ladderRows } from '../../iso/scenes.ts';
import { domainName } from '../../kit/kit.ts';

// cold test 5 C6: one environment order everywhere, from the platform's ladders, never from names
describe('envOrder', () => {
  const two = [{ path: ['test', 'prod'] }, { path: ['dev', 'staging', 'production'] }];
  it('lines parallel ladders up from first to last step, a longer ladder first at the same place', () => {
    expect(envOrder(two)).toEqual(['dev', 'test', 'staging', 'production', 'prod']);
  });
  it('keeps one ladder in its order and puts an environment no ladder passes through last', () => {
    expect(envOrder([{ path: ['b', 'a', 'c'] }], ['z', 'a'])).toEqual(['b', 'a', 'c', 'z']);
  });
  it('sorts any list by it, an unknown name last in the order given', () => {
    expect(byEnvOrder(['prod', 'x', 'test', 'dev'], envOrder(two))).toEqual(['dev', 'test', 'prod', 'x']);
  });
  it('drives the rows of Where it runs, whatever order the Stages were read in', () => {
    const rows = ['test', 'prod', 'dev', 'staging'].map((env) => ({ env, cluster: 'c', held: false, unknown: false, ver: '1.0.0' }));
    const L = ladderRows({ name: 's', targets: [], dlv: { ladder: { id: 'main', name: 'main', path: ['test', 'prod'], gates: {} }, order: envOrder(two), rows, from: 'stages', why: '' } } as never);
    expect(L!.rows.map((r) => r.env)).toEqual(['dev', 'test', 'staging', 'prod']);
  });
});

describe('domainName', () => {
  it('names a missing domain in one wording', () => {
    expect(domainName('')).toBe('no domain');
    expect(domainName(undefined)).toBe('no domain');
    expect(domainName('payments')).toBe('payments');
  });
});
