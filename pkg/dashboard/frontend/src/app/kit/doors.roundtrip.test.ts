// R9-13 (RC25): every builder door round-trips. For each registered origin, a door opened on that origin's own page (with
// its tab, filter or search) returns to that exact page; the declare door keeps naming its workload after the builder
// consumed adopt and name (DOOR_ONCE), so the heading and trail never fall back to a generic line.
import { describe, it, expect, afterEach } from 'vitest';
import { BUILDER_ORIGINS, DOOR_ONCE, builderHref, builderOrigin, declareDoor, doorTitle, type BuilderOrigin } from './doors.ts';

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
  it('a back that names another section or a script is never followed', () => {
    expect(builderOrigin('offerings', '', '#/settings')).toEqual(BUILDER_ORIGINS.offerings);
    expect(builderOrigin('offerings', '', 'javascript:alert(1)')).toEqual(BUILDER_ORIGINS.offerings);
  });
  it('the declare door names its workload before and after the builder consumes adopt and name', () => {
    const h = declareDoor('shop/Deployment/legacy-billing', { name: 'legacy-billing' });
    expect(doorTitle(q(h))).toBe('Describe legacy-billing in a contract');
    expect(doorTitle(consumed(h))).toBe('Describe legacy-billing in a contract');
  });
});
