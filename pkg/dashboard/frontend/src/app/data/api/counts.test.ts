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
    expect(domainName('')).toBe('no domain group');
    expect(domainName(undefined)).toBe('no domain group');
    expect(domainName('payments')).toBe('payments');
  });
});

// cold test 5 C6: a gateway's callers counted the same on its page and in its drawing
describe('callersOf', () => {
  it('counts the services that declare it and those that route through it, each once', async () => {
    const { callersOf } = await import('./entity.ts');
    const m = { consumers: [{ name: 'a' }], routedBy: [{ service: 'a', route: 'r1' }, { service: 'b', route: 'r2' }, { service: 'b', route: 'r3' }] };
    expect(callersOf(m as never).map((c) => c.name)).toEqual(['a', 'b']);
  });
});

// cold test 5 C6: the confirm step never says no consumer while a service calls it
describe('consumerWords', () => {
  it('names the callers, says none only when the fleet sees none, and unknown when it could not read', async () => {
    const { consumerWords } = await import('./delivery.ts');
    // the figure is the served service.callers' (its said words), never a count of the names
    expect(consumerWords(false, { names: ['payments-router'], said: '1 caller' })).toEqual({ fact: 'payments-router', impact: 'Called by 1 caller: payments-router.' });
    expect(consumerWords(false, { names: ['payments-router'], said: '' }).impact, 'names the decision lists, no figure').toBe('Called by payments-router.');
    expect(consumerWords(false, { names: [], said: '' }).fact).toBe('no service calls it');
    expect(consumerWords(false, null).fact).toMatch(/^unknown/);
    expect(consumerWords(true, { names: ['x'], said: '' }).fact).toBe('none change: this raises autonomy only');
  });
});

// cold test 5 C6: a service's own read names only the ladders it follows, so its rows follow the platform's order
describe('isoDlv with the platform order', () => {
  it('puts environments off the service\'s ladder where the platform puts them, never last', async () => {
    const { isoDlv, envOrderOf } = await import('./delivery.ts');
    const own = { ladders: [{ id: 'main', name: 'main', stations: ['test', 'prod'] }], environments: ['dev', 'prod', 'staging', 'test'].map((e) => ({ service: 'gw', environment: e, namespace: e, stage: 'gw' })) };
    const all = { ladders: [{ stations: ['test', 'prod'] }, { stations: ['dev', 'staging', 'production'] }], environments: [] };
    const d = isoDlv(own as never, 'gw', [], envOrderOf(all as never));
    const L = ladderRows({ name: 'gw', targets: [], dlv: d } as never);
    expect(L!.rows.map((r) => r.env)).toEqual(['dev', 'test', 'staging', 'prod']);
  });
});

// r5 leftover (lane F phase 2): the map's waiting token says who calls the service through the same consumerWords
describe('withAsk consumers', () => {
  it('says no service calls it, never "none named by the decision", and unknown without the decision', async () => {
    const { withAsk } = await import('./delivery.ts');
    const tok = { st: 'waiting', key: 'prod/pay', lad: 'main', from: '', pi: 1, pv: [] };
    const row = (h: unknown) => withAsk([tok] as never, h ? [h] as never : [], [])[0].pv[0];
    // none named: the fleet's callers answer, as on the decision and its confirm step (consumersOf, cold test 11 C6)
    expect(row({ namespace: 'prod', name: 'pay', service: 'pay-none', consumers: [] })).toEqual(['Consumers', 'Pacto is reading who calls it']);
    expect(row({ namespace: 'prod', name: 'pay', consumers: ['a', 'b'] })).toEqual(['Consumers', 'a, b']);
    expect(row(null)[1]).toMatch(/^unknown/);
  });
});
