// R9-13 (RC25): every builder door round-trips. For each registered origin, a door opened on that origin's own page (with
// its tab, filter or search) returns to that exact page; the declare door keeps naming its workload after the builder
// consumed adopt and name (DOOR_ONCE), so the heading and trail never fall back to a generic line.
import { describe, it, expect, afterEach } from 'vitest';
import { BUILDER_ORIGINS, DOOR_ONCE, builderHref, builderOrigin, declareDoor, doorSaid, doorTitle, type BuilderOrigin } from './doors.ts';

const q = (h: string) => new URLSearchParams(h.split('?')[1] ?? '');
// what the builder's adopt door drops from the address once it seeds the declare flow (ServiceBuilder: adopt and name)
const consumed = (h: string) => { const u = q(h); for (const k of ['adopt', 'name']) { expect(DOOR_ONCE.has(k)).toBe(true); u.delete(k); } return u; };
afterEach(() => { location.hash = ''; });

describe('R9-13: every builder door round-trips (RC25)', () => {
  it.each(Object.keys(BUILDER_ORIGINS) as (keyof typeof BUILDER_ORIGINS)[])('a door opened on %s with a filter returns to that exact page', (o) => {
    const page = `${BUILDER_ORIGINS[o][1]}${BUILDER_ORIGINS[o][1].includes('?') ? '&' : '?'}q=post`;
    location.hash = page;
    const h = builderHref({ add: 'cache' }, o as BuilderOrigin);
    const u = q(h);
    expect(u.get('from')).toBe(o);
    expect(builderOrigin(u.get('from'), '', u.get('back') ?? '')).toEqual([BUILDER_ORIGINS[o][0], page]);
    // opened from another page, it returns to the origin's own address, never a foreign one
    location.hash = '#/settings?tab=people';
    const h2 = builderHref({ add: 'cache' }, o as BuilderOrigin);
    expect(builderOrigin(q(h2).get('from'), '', q(h2).get('back') ?? '')).toEqual(BUILDER_ORIGINS[o]);
  });
  // R16-11 (RC52): the builder's own next door (the picker's Enter on a service name) keeps the way back the door carried
  it.each(Object.keys(BUILDER_ORIGINS) as (keyof typeof BUILDER_ORIGINS)[])('a service picked in a door opened on %s still returns to that exact page', (o) => {
    const page = `${BUILDER_ORIGINS[o][1]}${BUILDER_ORIGINS[o][1].includes('?') ? '&' : '?'}q=post`;
    location.hash = page;
    location.hash = builderHref({ add: 'cache' }, o as BuilderOrigin);
    const u = q(builderHref({ svc: 'payments-worker', add: 'cache' }, o as BuilderOrigin));
    expect(builderOrigin(u.get('from'), '', u.get('back') ?? '')).toEqual([BUILDER_ORIGINS[o][0], page]);
  });
  it('a back that names another section or a script is never followed', () => {
    expect(builderOrigin('offerings', '', '#/settings')).toEqual(BUILDER_ORIGINS.offerings);
    expect(builderOrigin('offerings', '', 'javascript:alert(1)')).toEqual(BUILDER_ORIGINS.offerings);
  });
  // R16-11 (RC25): a door that started a new service names the trail only while that service is new; once it is published
  // the heading reads Editing <service> and the trail never keeps "Start from" or "Describe" under it
  it.each([['golden path', builderHref({ gp: 'http-service' }, 'offerings')], ['declare', declareDoor('shop/Deployment/legacy-billing', { name: 'legacy-billing' })]])('%s: the trail follows the heading once the service is published', (_k, h) => {
    const u = q(h);
    expect(doorSaid(u, 'payments-http-service-2', false, true), 'while the service is new').toBe(doorTitle(u, 'payments-http-service-2', true));
    expect(doorTitle(u, 'payments-http-service-2', false)).toBe('Editing payments-http-service-2');
    expect(doorSaid(u, 'payments-http-service-2', false, false)).toBe('Change payments-http-service-2');
  });
  it('the declare door names its workload before and after the builder consumes adopt and name', () => {
    const h = declareDoor('shop/Deployment/legacy-billing', { name: 'legacy-billing' });
    expect(doorTitle(q(h))).toBe('Describe legacy-billing in a contract');
    expect(doorTitle(consumed(h))).toBe('Describe legacy-billing in a contract');
  });
});

// R10-08 (RC25): a door's intent survives a reload. After the builder consumed every once-only intent (DOOR_ONCE) and
// wrote the new service it started (draft=<name>, never consumed), the reloaded address still names the door's title and
// the draft to reopen; an edit door reads Change or Propose a change from the one permission answer.
import { editDoor } from './acting.ts';
describe('R10-08: every door survives a reload, and the edit door follows the permission answer (RC25)', () => {
  const DOORS: [string, string][] = [
    ['declare', declareDoor('shop/Deployment/legacy-billing', { name: 'legacy-billing' })],
    ['golden path', builderHref({ gp: 'http-service' }, 'build')],
    ['add', builderHref({ add: 'redis' }, 'offerings')],
    ['find', builderHref({ find: 'cache' }, 'build')],
  ];
  it.each(DOORS)('%s: the reloaded address keeps its title and the draft it started', (_k, h) => {
    const u = q(h); const title = doorTitle(u);
    for (const k of ['adopt', 'name', 'gp', 'add']) u.delete(k);
    u.set('draft', 'payments-new-service');
    expect(DOOR_ONCE.has('draft'), 'the started draft is never consumed').toBe(false);
    expect(u.get('draft')).toBe('payments-new-service');
    if (_k === 'declare') expect(doorTitle(u)).toBe(title);
  });
  it('Change for a person who may publish, Propose a change for one whose change is a draft, none for view-only', () => {
    expect(editDoor('orders', { may: 'allowed', why: '', who: 'orders' })?.label).toBe('Change');
    expect(editDoor('orders', { may: 'refused', why: 'x', who: 'orders', ask: 'draft' })).toEqual({ label: 'Propose a change', href: '#/services/orders?edit=1' });
    expect(editDoor('orders', { may: 'refused', why: 'x', who: 'orders', ask: 'access-request' })).toBeNull();
    // RC85: a door never blinks out while the answer loads: it stays, busy
    expect(editDoor('orders', { may: 'loading', why: 'x', who: '' })).toEqual({ label: 'Change', href: '#/services/orders?edit=1', busy: true });
  });
});
