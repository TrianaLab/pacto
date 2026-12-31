// survivor 5: callers Pacto cannot tell (or still reads) are said as such, never "No other service is affected"; and the
// one impact verdict (impactOf) that the delete dialog's list and Review and publish's What changes both read
import { it, expect, vi } from 'vitest';

const callers = vi.hoisted(() => ({ f: null as unknown }));
vi.mock('../facts.registry.ts', () => ({ fact: () => callers.f }));
import { impactOf, impactSaid, PLANNING } from './words.ts';
import { ApiError } from '../errors.ts';

const o = { name: 'stripe', holds: '', grade: '' };
const known = (names: string[]) => ({ state: 'known', rows: names.map((n) => `name=${n}`), total: names.length });

it('impactSaid words unknown and read callers, and none only when the callers are known to be none', () => {
  callers.f = { state: 'unknown' };
  expect(impactSaid(impactOf(null, 'service', 'stripe'), o)).toBe('Pacto cannot tell what uses stripe, so it cannot say whether another service is affected.');
  callers.f = { state: 'loading' };
  expect(impactSaid(impactOf(null, 'service', 'stripe'), o)).toBe('Pacto is reading which services call stripe…');
  expect(impactSaid(impactOf(null, 'offering', 'stripe'), o)).toBe('No other service is affected.');
  expect(impactSaid(PLANNING, o)).toBe('Pacto is planning it…');
});

it('a refused removal that lists nothing it is used by is unknown, never "No other service is affected"', () => {
  const inUse = new ApiError(409, 'OfferingInUse: who requests it could not be read');
  const refused = { busy: false, plans: [{ plan: null, error: inUse }], errs: [{ code: 'OfferingInUse' }] };
  expect(impactOf(refused, 'offering', 'pg')).toMatchObject({ is: 'unknown' });
  expect(impactSaid(impactOf(refused, 'offering', 'pg'), { ...o, name: 'pg' })).not.toMatch(/No other service/);
  // a plan that failed outright, and one still planned
  expect(impactOf({ busy: false, plans: [{ plan: null, error: new Error('down') }], errs: [{ code: 'Unavailable' }] }, 'gate', 'g').is).toBe('unknown');
  expect(impactOf({ busy: true, plans: [], errs: [] }, 'gate', 'g').is).toBe('planning');
  // a change that creates its object reaches nobody even when its plan failed (fact-divergence rule 3: a source being
  // connected said "Pacto cannot tell what uses argocd-2")
  expect(impactOf({ busy: false, plans: [{ c: { action: 'create' }, plan: null, error: new Error('down') }], errs: [{ code: 'Unavailable' }] }, 'source', 'argocd-2').is).toBe('none');
  expect(impactOf({ busy: false, plans: [{ c: { action: 'create' } }, { c: { action: 'edit' }, plan: null, error: new Error('down') }], errs: [{ code: 'Unavailable' }] }, 'source', 's').is).toBe('unknown');
  // the list it is used by makes it known, and a plan that answered with no reach is no other service
  expect(impactOf(refused, 'offering', 'pg', ['orders'])).toEqual({ is: 'named', reached: [], callers: [], uses: ['orders'], listed: ['orders'] });
  expect(impactOf({ busy: false, plans: [{ plan: { impact: [] } }], errs: [] }, 'offering', 'pg')).toEqual({ is: 'none', reached: [], callers: [], uses: [], listed: [] });
  expect(impactOf({ busy: false, plans: [{ plan: { impact: [{ service: 'pay', why: 'it requests pg.' }] } }], errs: [] }, 'offering', 'pg')).toMatchObject({ is: 'named', reached: ['pay (it requests pg)'], listed: ['pay (it requests pg)'] });
  callers.f = known(['pay']);
  expect(impactSaid(impactOf(null, 'service', 'stripe'), o)).toBe('pay calls stripe; it needs no change.');
});
