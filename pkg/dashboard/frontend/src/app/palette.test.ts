import { describe, it, expect } from 'vitest';
import { paletteGroups, marks, PAL_ACTIONS } from './palette.ts';
import { paletteItem } from './data/api/home.ts';

const items = [
  { k: 'Service', t: 'payments-service', h: '#/services/payments-service', mine: true },
  { k: 'Service', t: 'billing', h: '#/services/billing' },
  { k: 'Owner', t: 'payments-team', h: '#/owners/payments-team' },
  { k: 'Action', t: 'Check impact', s: 'impact', h: '#/changes' },
];

describe('paletteGroups', () => {
  it('opens on recent, actions and my services', () => {
    const { groups } = paletteGroups('', items, ['#/services/billing'], () => []);
    expect(groups.map((g) => [g.g, g.list.map((r) => r.t)])).toEqual([['Recent', ['billing']], ['Actions', ['Check impact']], ['Services', ['payments-service']]]);
  });
  it('groups matches in the palette order and matches action keywords', () => {
    expect(paletteGroups('pay', items, [], () => []).groups.map((g) => g.g)).toEqual(['Services', 'Teams']);
    expect(paletteGroups('impact', items, [], () => []).groups[0].list[0].s).toBe('');
  });
  it('answers name@major from the versions callback', () => {
    const v = paletteGroups('billing@1', items, [], (n, m) => [{ k: 'Contract', t: `${n}@${m}.2.0`, h: 'x' }]);
    expect(v.groups[0].list.map((r) => r.t)).toEqual(['billing@1.2.0']);
  });
});

describe('catalog kinds (#600 M15l D15)', () => {
  it('finds golden paths, interfaces and adapters as themselves, each opening its page, and offers an import per kind', () => {
    const gp = paletteItem({ kind: 'service', key: 'service:http-service', label: 'http-service', template: true, href: '/fleet/services/http-service' } as never);
    const ifc = paletteItem({ kind: 'interface', key: 'postgresql', label: 'postgresql', href: '/fleet/interfaces/postgresql' } as never);
    const adp = paletteItem({ kind: 'adapter', key: 'acme/aws-rds', label: 'aws-rds', href: '/fleet/adapters/aws-rds' } as never);
    expect([gp, ifc, adp].map((x) => [x.k, x.h])).toEqual([['Golden path', '#/golden-paths/http-service'], ['Interface', '#/interfaces/postgresql'], ['Adapter', '#/adapters/aws-rds']]);
    expect(paletteGroups('p', [gp, ifc, adp], [], () => []).groups.map((g) => g.g)).toEqual(['Golden paths', 'Interfaces and adapters']);
    expect(PAL_ACTIONS.filter((a) => /^(Import|Install) /.test(a.t)).map((a) => a.h)).toEqual(['#/build/new?goal=interface&step=1', '#/build/new?goal=adapter&step=1', '#/sources?focus=src:crossplane&install=1', '#/build/new?goal=catalog&step=1']);
    expect(PAL_ACTIONS.find((a) => a.t === 'Request an offering for a service')?.h).toBe('#/offerings/-/create?step=0');
  });
});

describe('marks', () => {
  it('marks the first occurrence of each word', () =>
    expect(marks('payments-service', ['pay', 'serv'])).toEqual([{ t: 'pay', mark: true }, { t: 'ments-' }, { t: 'serv', mark: true }, { t: 'ice' }]));
});

// metrics-01: the palette runs commands, not only searches: an empty query lists actions and the command words answer
describe('palette commands', async () => {
  const { paletteGroups: pg, PAL_ACTIONS } = await import('./palette.ts');
  const first = (q: string) => pg(q, PAL_ACTIONS, [], () => []).groups.find((g) => g.g === 'Actions')?.list.map((r) => r.h) ?? [];
  it('lists actions on an empty query', () => expect(first('').length).toBe(6));
  it.each([['settings', '#/settings'], ['approve', '#/delivery'], ['theme', 'theme'], ['create', '#/build/new?step=1'], ['agents', 'ap:agents'], ['metrics', '#/metrics'], ['connect', '#/sources/connect?step=1'], ['add a cluster', '#/sources/add-cluster'], ['agent access', '#/build/new?goal=agent&step=1']])('answers %s', (q, h) => expect(first(q)).toContain(h));
});
