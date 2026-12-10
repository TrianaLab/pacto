import { describe, it, expect } from 'vitest';
import { paletteGroups, marks } from './palette.ts';

const items = [
  { k: 'Service', t: 'payments-service', h: '#/services/payments-service', mine: true },
  { k: 'Service', t: 'billing', h: '#/services/billing' },
  { k: 'Owner', t: 'payments-team', h: '#/owners/payments-team' },
  { k: 'Action', t: 'Check a change', s: 'impact', h: '#/changes' },
];

describe('paletteGroups', () => {
  it('opens on recent, actions and my services', () => {
    const { groups } = paletteGroups('', items, ['#/services/billing'], () => []);
    expect(groups.map((g) => [g.g, g.list.map((r) => r.t)])).toEqual([['Recent', ['billing']], ['Actions', ['Check a change']], ['Services', ['payments-service']]]);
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
