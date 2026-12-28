// R10-05 (RC21): one drill per finding set from every door. For every finding category and severity, in every environment,
// at demo size and at the 10k-service scale, the drill opened from Home (which holds the fleet's scoped attention list)
// and from the subject's own page (which holds none) explains the same findings in the same order, with the same count
// (drillFig), because the drill reads the subject's own finding set and never the opening page's list.
import { describe, it, expect } from 'vitest';
import { drillSet, subjectOf } from './drill.ts';
import { drillRows } from '../facts.registry.ts';
import { CATEGORIES } from '../api/findings.ts';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const CATS = CATEGORIES, SEVS = ['error', 'warning', 'info'], ENVS = ['dev', 'test', 'prod'];
const item = (svc: string, i: number) => ({ service: svc, label: svc, category: CATS[i % CATS.length], severity: SEVS[i % SEVS.length], code: `CODE_${i % 7}`, summary: `finding ${i % 11}`, entity: { kind: 'target', key: `${svc}/${ENVS[i % 3]}`, environment: ENVS[i % 3] } });
const fleetOf = (n: number) => Array.from({ length: n }, (_, i) => item(`svc-${i % Math.max(1, Math.floor(n / 4))}`, i));

describe('a drill explains one finding set from every door (R10-05)', () => {
  for (const [size, n] of [['demo', 31], ['scale', 10_000]] as const) {
    const fleet = fleetOf(n) as never[];
    const subjects = [...new Set((fleet as { service: string }[]).map((x) => x.service))].slice(0, 8);
    it.each(subjects.flatMap((s) => ['', ...new Set(CATS.map((c) => c))].slice(0, 6).map((d) => [s, d] as const)))(`${size}: %s %s, Home door = entity door`, (svc, dim) => {
      const key = `checks:${svc}${dim ? ':' + dim : ''}`;
      // the subject's own read: every environment of its findings, a different order than the page's
      const own = (fleet as { service: string }[]).filter((x) => x.service === svc).reverse() as never[];
      // Home's page list is scoped (a team, a lens): a slice that may miss the subject's test findings
      const home = drillSet(key, own, fleet.slice(0, Math.floor(n / 2)));
      const entity = drillSet(key, own);
      expect(home).toEqual(entity);
      expect(drillRows(home?.items ?? [], [], false)).toEqual(drillRows(entity?.items ?? [], [], false));
      // while the subject reads, neither door shows another list
      expect(drillSet(key, undefined, fleet)?.items).toEqual([]);
    });
  }
  it('only the bare range alias, which names no subject, reads the page list', () => {
    expect(subjectOf('range')).toEqual({ ent: '', svc: '' });
    expect(subjectOf('ent:external:stripe')).toEqual({ ent: 'ent:external:stripe', svc: '' });
    const page = [{ fixKey: 'range:a', service: 'a', category: 'out-of-range', severity: 'error' }] as never[];
    expect(drillSet('range', undefined, page)?.svc).toBe('a');
  });
  it('the drill component reads the one set (no page-list fallback of its own)', () => {
    const src = readFileSync(join(__dirname, '../../views/home/RenderDrill.svelte'), 'utf8');
    expect(src).toMatch(/drillSet\(key, own, fleet\)/);
    expect(src).not.toMatch(/drillItems\(/);
    expect(src, 'the Home list never stands in for the subject read').not.toMatch(/own\?\.length \? own : \(fleet/);
  });
});
