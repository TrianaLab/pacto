// R6-15 (RC21) property test: the drill reads every check each drifting target reports, so the drill over a service page
// and the drill over Home (one RenderDrill, one drillFindings) name the same checks, however many a target has.
import { describe, it, expect, vi } from 'vitest';
const { detail } = vi.hoisted(() => ({ detail: vi.fn() }));
vi.mock('../../../lib/api.ts', async (orig) => {
  const a = await orig<typeof import('../../../lib/api.ts')>();
  return { ...a, api: { ...a.api, fleetEntityDetail: (...x: unknown[]) => detail(...x) } };
});
import { drillFindings } from '../../data/shell/home.ts';

const drift = (key: string, env: string) => ({ fixKey: 'checks:orders:runtime', category: 'non-compliant', severity: 'error', service: 'orders', entity: { kind: 'target', key, environment: env } }) as never;
describe('the drill names every check a target reports (R6-15)', () => {
  it.each([1, 3, 7])('a target with %i failing checks lists %i', async (n) => {
    detail.mockImplementation(async (_k: string, key: string) => ({ target: { scope: 'prod', findings: { items: Array.from({ length: n }, (_, i) => ({ code: `CHECK_${i}`, severity: 'error', message: `check ${i} of ${key}` })) } } }));
    const got = await drillFindings([drift(`t-${n}/prod`, 'prod')]);
    expect(got.map((f) => f.code)).toEqual(Array.from({ length: n }, (_, i) => `CHECK_${i}`));
  });
  it('two targets add up, in order', async () => {
    detail.mockImplementation(async (_k: string, key: string) => ({ target: { findings: { items: key.startsWith('a') ? [{ code: 'A1' }, { code: 'A2' }] : [{ code: 'B1' }] } } }));
    const got = await drillFindings([drift('a/prod', 'prod'), drift('b/staging', 'staging')]);
    expect(got.map((f) => `${f.code}@${f.env}`)).toEqual(['A1@prod', 'A2@prod', 'B1@staging']);
  });
});
