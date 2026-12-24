// R6-06 (RC13): the class detector of per-object figures. For every metric an object kind shows, every object kind and
// every window, the figure the section's tile says (figureOf) is the total of the run records its drill opens (the run
// records page's own load, as the router calls it), the header above those records says the same count, a known zero
// reads 0 and an unread figure Unknown, a data store shows no gate or delivery figure, and promotions are named the
// deploy frequency. A new metric, kind or window is held to it as it lands.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const api = vi.hoisted(() => ({ statsRecords: vi.fn(), stats: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../lib/api.ts')>()), api }));

import { FIGS, figureOf, figuresOf, drillHref, recordsHeader, chipsOf, figureShown, figureLabel, kindOf, DEPLOY_FREQUENCY, runOutcomeWord, runAuditHref, runGateWord, type Obj, type ObjKind } from './metrics.ts';
import { resetCore } from './core.ts';
import { pages } from '../views/ops/area.ts';
import type { Route } from '../router.ts';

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
    api.statsRecords.mockReset().mockImplementation(async (q: Record<string, unknown>) => ({ items: [], total: totalOf(q), provenance: 'verified', ...(q.metric === 'leadTime' ? { leadTime: { p50Seconds: 360 * totalOf(q), joined: 40 + totalOf(q) } } : {}) }));
    api.stats.mockReset().mockResolvedValue({ totals: { environments: [{ environment: 'prod', leadTime: { p50Seconds: 7200 } }] }, leadTimeGroups: [{ key: 'chain-end', leadTime: { p50Seconds: 3600 } }] });
  });
  for (const [kind, obj] of Object.entries(OBJS) as [ObjKind, Obj][]) for (const w of WINDOWS) for (const m of FIGS[kind]) {
    it(`${kind} ${m} over ${w}: tile == drill figure == records header`, async () => {
      const n = await figureOf(m, obj, w);
      const href = drillHref(m, obj, w);
      location.hash = href;
      const pr = (await runsPage.load!(route(href))) as { runs: { total: number; leadTime?: { p50Seconds?: number; joined?: number } } | null };
      const head = recordsHeader(m, pr.runs!.total, chipsOf(obj, w), pr.runs!.leadTime);
      if (m === 'leadTime') {
        // R7-03: a duration's header says the figure of its rows over the promotions, never the record count as the figure
        expect(pr.runs?.leadTime?.p50Seconds).toBe(n);
        expect(head).toContain(figureShown(m, n));
        expect(head).toContain(`over ${pr.runs!.leadTime!.joined} promotions`);
        expect(head.startsWith(`${pr.runs!.total} `)).toBe(false);
      } else {
        expect(pr.runs?.total).toBe(n);
        expect(head).toContain(`${n} `);
      }
    });
  }
  it('the object kinds show only the figures that fit them: a data store its backups, no gate or delivery figure', () => {
    expect(kindOf(OBJS.data)).toBe('data');
    expect(FIGS.data).toEqual(['backups', 'changes']);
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
  it('lead time reads the object over the whole fleet, never the Showing scope, from its drill\'s own read', async () => {
    location.hash = '#/services/payments-api?show=team-other';
    expect(await figureOf('leadTime', OBJS.env)).toBe(360 * totalOf({ window: '90d', metric: 'leadTime', service: 'payments-api', environment: 'prod' }));
    expect(api.statsRecords.mock.calls.every(([q]) => !('scope' in q) && !('teams' in q))).toBe(true);
    expect(api.stats).not.toHaveBeenCalled();
  });
  it('the section draws every figure with its window and object chips', async () => {
    const fs = await figuresOf(OBJS.env, '30');
    expect(fs.map((f) => f.metric)).toEqual(FIGS.env);
    expect(chipsOf(OBJS.env, '30')).toEqual(['last 30 days', 'payments-api', 'prod']);
  });
  it('a promote row reads its recorded gates (an approval passed says so), never "a promote is not gated" (R7-03)', () => {
    expect(runGateWord({ type: 'promote', gates: [{ gate: 'approval', result: 'Pass' }, { gate: 'pacto.impact', result: 'Pass' }, { gate: 'soak', result: 'Unknown' }] })).toBe('approval, impact passed · soak unknown');
    expect(runGateWord({ type: 'promote' })).toBe('no gate result recorded');
    expect(runGateWord({ type: 'rollback' })).toMatch(/rollback is not gated/);
  });
  it('a run row says why a rollback counts as a failure, that it runs no gate, and opens its Audit record', () => {
    const r = { type: 'rollback', outcome: 'succeeded', service: 'payments-api', recordedAt: '2026-12-01T10:00:00Z', newRevision: '1.2.0' };
    expect(runOutcomeWord(r, 'changeFailures')).toMatch(/counts as a change failure/);
    expect(runGateWord(r)).not.toMatch(/no gate verdict/);
    expect(runAuditHref(r)).toMatch(/^#\/audit\?obj=payments-api/);
  });
  it('the section and the records page read their figures from this module only', () => {
    for (const f of ['../kit/Metrics.svelte', '../views/ops/ViewRuns.svelte', '../views/ops/ViewMetrics.svelte']) {
      const s = readFileSync(join(__dirname, f), 'utf8');
      expect(s, f).toMatch(/data\/metrics\.ts'/);
      expect(s, f).not.toMatch(/data\/ax\/metrics/);
      expect(s, f).not.toMatch(/readObjFigure|readObjLeadTime|statsRecords/);
    }
  });
});

// R11-02 (RC13): a data box's figures read its own box's backups, and its drill and chips name the box
describe('a data box counts its own backups', () => {
  it('sends the box with the read, the drill and the chips', () => {
    const o = { service: 'orders', kind: 'data' as const, box: 'reports' };
    expect(drillHref('backups', o)).toContain('box=reports');
    expect(chipsOf(o, '90')).toEqual(['last 90 days', 'orders', 'data box reports']);
    expect(chipsOf({ service: 'orders' }, '30')).toEqual(['last 30 days', 'orders', 'every environment']);
  });
});

// R11-02 (RC13): a team's Metrics section and the Metrics page Showing that team send the very same delivery reads
// (group=chain-end, the server's one environment set and denominator), so their figures are one answer; the Go side
// (examples/demo TestMetricsSurfacesReadOneSelector) runs those reads on the demo and scale fleets and holds them equal.
describe('the strip and the Metrics page read one delivery selector (R11-02)', () => {
  beforeEach(() => { resetCore(); api.statsRecords.mockReset().mockResolvedValue({ items: [], total: 0 }); });
  it('the same queries, with the chain end group, for every delivery metric', async () => {
    const { deliveryOf, DELIVERY } = await import('./metrics.ts');
    const svcs = ['payments-api', 'ledger'];
    await figuresOf({ services: svcs });
    const strip = api.statsRecords.mock.calls.map(([q]) => q).filter((q) => DELIVERY.includes(q.metric));
    resetCore(); api.statsRecords.mockClear();
    await deliveryOf({ services: svcs });
    const page = api.statsRecords.mock.calls.map(([q]) => q);
    for (const q of strip) expect(page).toContainEqual(q);
    expect(strip.every((q) => q.group === 'chain-end')).toBe(true);
    expect(drillHref('promotions', { services: svcs })).toContain('group=chain-end');
    expect(drillHref('changes', { services: svcs })).not.toContain('group=');
    expect(drillHref('promotions', { service: 'payments-api', env: 'prod' })).not.toContain('group=');
  });
});
