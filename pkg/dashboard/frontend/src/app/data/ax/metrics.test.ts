// R6-06 (RC13): the class detector of per-object figures. For every metric an object kind shows, every object kind and
// every window, the figure the section's tile says (figureOf) is the total of the run records its drill opens (the run
// records page's own load, as the router calls it), the header above those records says the same count, a known zero
// reads 0 and an unread figure Unknown, a data store shows no gate or delivery figure, and promotions are named the
// deploy frequency. A new metric, kind or window is held to it as it lands.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const api = vi.hoisted(() => ({ statsRecords: vi.fn(), stats: vi.fn() }));
vi.mock('../../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../../lib/api.ts')>()), api }));

import { FIGS, figureOf, figuresOf, drillHref, recordsHeader, chipsOf, figureShown, figureLabel, kindOf, DEPLOY_FREQUENCY, runOutcomeWord, runAuditHref, runGateWord, type Obj, type ObjKind } from './metrics.ts';
import { resetCore } from '../core.ts';
import { pages } from '../../views/ops/area.ts';
import type { Route } from '../../router.ts';

// a deterministic total per filter set, so two reads agree only when they send the same filters
const totalOf = (q: Record<string, unknown>) => { const k = JSON.stringify([q.window, q.metric, q.service ?? '', q.services ?? '', q.environment ?? '']); let h = 0; for (const c of k) h = (h * 31 + c.charCodeAt(0)) % 97; return h; };
const OBJS: Record<ObjKind, Obj> = {
  service: { service: 'payments-api' },
  env: { service: 'payments-api', env: 'prod' },
  group: { services: ['payments-api', 'ledger'] },
  data: { service: 'payments-api', env: 'dev', kind: 'data' },
};
const WINDOWS = ['7', '30', '90', 'month'];
const runsPage = pages.find((p) => p.match({ path: '/metrics/runs', seg: ['metrics', 'runs'], query: new URLSearchParams() }))!;
const route = (href: string): Route => { const [path, qs = ''] = href.slice(1).split('?'); return { path, seg: path.split('/').filter(Boolean), query: new URLSearchParams(qs) }; };

describe('one figure per metric, object and window (R6-06, RC13)', () => {
  beforeEach(() => {
    resetCore();
    api.statsRecords.mockReset().mockImplementation(async (q: Record<string, unknown>) => ({ items: [], total: totalOf(q), provenance: 'verified' }));
    api.stats.mockReset().mockResolvedValue({ totals: { environments: [{ environment: 'prod', leadTime: { p50Seconds: 7200 } }] }, leadTimeGroups: [{ key: 'chain-end', leadTime: { p50Seconds: 3600 } }] });
  });
  for (const [kind, obj] of Object.entries(OBJS) as [ObjKind, Obj][]) for (const w of WINDOWS) for (const m of FIGS[kind]) {
    if (m === 'leadTime') continue; // a duration, not a count of records
    it(`${kind} ${m} over ${w}: tile == drill total == records header`, async () => {
      const n = await figureOf(m, obj, w);
      const href = drillHref(m, obj, w);
      location.hash = href;
      const pr = (await runsPage.load!(route(href))) as { runs: { total: number } | null };
      expect(pr.runs?.total).toBe(n);
      expect(recordsHeader(m, pr.runs!.total, chipsOf(obj, w))).toContain(`${n} `);
    });
  }
  it('the object kinds show only the figures that fit them: a data store no gate or delivery figure', () => {
    expect(kindOf(OBJS.data)).toBe('data');
    expect(FIGS.data).toEqual(['changes']);
    expect(FIGS.group).not.toContain('leadTime');
    expect(drillHref('changes', OBJS.data)).not.toContain('env=');
  });
  it('a known zero reads 0, an unread figure Unknown, promotions the deploy frequency', async () => {
    api.statsRecords.mockResolvedValueOnce({ items: [], total: 0 });
    expect(figureShown('promotions', await figureOf('promotions', OBJS.service))).toBe('0');
    api.statsRecords.mockRejectedValueOnce(new Error('down'));
    expect(figureShown('changes', await figureOf('changes', { service: 'other' }))).toBe('Unknown');
    expect(figureLabel('promotions', 3)).toContain(DEPLOY_FREQUENCY);
  });
  it('lead time reads the object over the whole fleet, never the Showing scope', async () => {
    location.hash = '#/services/payments-api?show=team-other';
    expect(await figureOf('leadTime', OBJS.env)).toBe(7200);
    expect(api.stats.mock.calls.every(([q]) => !('scope' in q) && !('teams' in q))).toBe(true);
  });
  it('the section draws every figure with its window and object chips', async () => {
    const fs = await figuresOf(OBJS.env, '30');
    expect(fs.map((f) => f.metric)).toEqual(FIGS.env);
    expect(chipsOf(OBJS.env, '30')).toEqual(['last 30 days', 'payments-api', 'prod']);
  });
  it('a run row says why a rollback counts as a failure, that it runs no gate, and opens its Audit record', () => {
    const r = { type: 'rollback', outcome: 'succeeded', service: 'payments-api', recordedAt: '2026-12-01T10:00:00Z', newRevision: '1.2.0' };
    expect(runOutcomeWord(r, 'changeFailures')).toMatch(/counts as a change failure/);
    expect(runGateWord(r)).not.toMatch(/no gate verdict/);
    expect(runAuditHref(r)).toMatch(/^#\/audit\?obj=payments-api/);
  });
  it('the section and the records page read their figures from this module only', () => {
    for (const f of ['../../kit/Metrics.svelte', '../../views/ops/ViewRuns.svelte']) {
      const s = readFileSync(join(__dirname, f), 'utf8');
      expect(s, f).toMatch(/data\/ax\/metrics\.ts/);
      expect(s, f).not.toMatch(/readObjFigure|readObjLeadTime|statsRecords/);
    }
  });
});
