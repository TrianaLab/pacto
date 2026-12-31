// R4-17 (RC52): an open value the address names that answers nothing (a digest, a run id, a compare, a Settings tab) is said
// by the page's own parse (Page.refuse or Page.missing), never silently ignored
import { describe, it, expect } from 'vitest';
import type { Route, Page } from './router.ts';
import { pages as ops } from './views/ops/area.ts';
import { pages as entity } from './views/entity/entity.ts';
import { pages as arrives } from './views/arrives/index.ts';

const at = (h: string): Route => { const [p, q = ''] = h.slice(1).split('?'); return { path: p, seg: p.split('/').filter(Boolean), query: new URLSearchParams(q) }; };
const pg = (ps: Page[], r: Route) => ps.find((x) => x.match(r))!;

describe('an open value that names nothing is said (R4-17)', () => {
  it('an Audit log digest, a run id and a compare', () => {
    const a = at('#/audit?focus=sha256:deadbeef');
    expect(pg(ops, a).refuse!({ ev: null }, a).map(([k]) => k)).toEqual(['focus']);
    expect(pg(ops, a).refuse!({ ev: {} }, a)).toEqual([]);
    const r = at('#/metrics/runs?run=nope');
    expect(pg(ops, r).refuse!({ runs: { items: [{ record: { id: 'r1' } }] } }, r).map(([k]) => k)).toEqual(['run']);
    expect(pg(ops, at('#/metrics/runs?run=r1')).refuse!({ runs: { items: [{ record: { id: 'r1' } }] } }, at('#/metrics/runs?run=r1'))).toEqual([]);
    const c = at('#/services/a/contract?compare=garbage');
    expect(pg(entity, c).refuse!({}, c).map(([k]) => k)).toEqual(['compare']);
    expect(pg(entity, at('#/services/a/contract?compare=1.0.0..2.0.0')).refuse!({}, at('#/services/a/contract?compare=1.0.0..2.0.0'))).toEqual([]);
  });
  it('a Settings tab Settings has not is the one NotFound', () => {
    const s = at('#/settings/bogus');
    expect(pg(arrives, s).missing!({}, s)?.name).toBe('bogus');
    expect(pg(arrives, at('#/settings/registry')).missing!({}, at('#/settings/registry'))).toBeNull();
  });
});
