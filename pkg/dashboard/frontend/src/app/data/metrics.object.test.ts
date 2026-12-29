// R6-06 (RC13): the class detector of per-object figures. For every metric an object kind shows, every object kind and
// every window, the figure the section's tile says (figureOf) is the total of the run records its drill opens (the run
// records page's own load, as the router calls it), the header above those records says the same count, a known zero
// reads 0 and an unread figure Unknown, a data store shows no gate or delivery figure, and promotions are named the
// deploy frequency. A new metric, kind or window is held to it as it lands.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const api = vi.hoisted(() => ({ statsRecords: vi.fn(), stats: vi.fn(), facts: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../lib/api.ts')>()), api }));

import { recordHref } from './ax/events.ts';
import { FIGS, figureOf, figuresOf, drillHref, chipsOf, figureShown, figureLabel, kindOf, DEPLOY_FREQUENCY, runOutcomeWord, runEnvWord, runGateWord, type Obj, type ObjKind } from './metrics.ts';
import { resetCore } from './core.ts';
import { pages } from '../views/ops/area.ts';
import type { Route } from '../router.ts';

const OBJS: Record<ObjKind, Obj> = {
  service: { service: 'payments-api' },
  env: { service: 'payments-api', env: 'prod' },
  group: { team: 'team:payments', services: ['payments-api', 'ledger'] },
  data: { service: 'payments-api', env: 'dev', kind: 'data' },
};
const WINDOWS = ['7', '30', '90', 'month'];
const runsPage = pages.find((p) => p.match({ path: '/metrics/runs', seg: ['metrics', 'runs'], query: new URLSearchParams() }))!;
const route = (href: string): Route => { const [path, qs = ''] = href.slice(1).split('?'); return { path, seg: path.split('/').filter(Boolean), query: new URLSearchParams(qs) }; };

describe('one figure per metric, object and window (R6-06, RC13)', () => {
  beforeEach(() => {
    resetCore();
    // (convergence round 4, item 16) no number is seeded: a read answers unknown-free zeros, so this file holds only that the
    // tile and its drill ASK the same metric, window, service and environment; that the server answers both alike over real
    // run records is pkg/dashboard TestMetricFactIsItsDrillsRecords
    api.statsRecords.mockReset().mockResolvedValue({ items: [], total: 0, provenance: 'verified' });
    api.facts.mockReset().mockImplementation(async (q: Record<string, unknown>) => ({ facts: String(q.keys).split(',').map((key) => ({ key, total: 0, known: true, rows: [], unit: '', scope: {}, asOf: '' })) }));
    api.stats.mockReset().mockResolvedValue({ totals: { environments: [{ environment: 'prod', leadTime: { p50Seconds: 7200 } }] }, leadTimeGroups: [{ key: 'chain-end', leadTime: { p50Seconds: 3600 } }] });
  });
  // a group's figure is the served metric over its team (the facts handler's own scope); its drill lists the records of
  // the services the group page read, so only a service, an environment and a data store hold tile == records header here
  it.each(WINDOWS.flatMap((w) => FIGS.group.map((m) => [m, w] as const)))('group %s over %s: the served metric over the team, never a records read', async (m, w) => {
    await figureOf(m, OBJS.group, w);
    expect(api.facts.mock.calls.at(-1)![0]).toMatchObject({ keys: `metric.${m}`, team: 'team:payments' });
    expect(api.statsRecords).not.toHaveBeenCalled();
  });
  for (const [kind, obj] of Object.entries(OBJS).filter(([k]) => k !== 'group') as [ObjKind, Obj][]) for (const w of WINDOWS) for (const m of FIGS[kind]) {
    it(`${kind} ${m} over ${w}: the tile and its drill ask one metric, window and object`, async () => {
      await figureOf(m, obj, w);
      const f = api.facts.mock.calls.at(-1)![0] as Record<string, unknown>;
      const href = drillHref(m, obj, w);
      location.hash = href;
      await runsPage.load!(route(href));
      const r = api.statsRecords.mock.calls.at(-1)![0] as Record<string, unknown>;
      expect(f.keys).toBe(`metric.${m}`);
      expect([r.metric, String(r.window).replace(/d$/, ''), r.service ?? '', r.environment ?? '']).toEqual([m, String(f.window).replace(/d$/, ''), f.service ?? '', f.env ?? '']);
    });
  }
  // R14-04 (RC13): a group named by its services and no team (an offering's consumers, a cluster's, a domain's) has no served
  // scope: its figure is its drill's own read, so for every metric and window the tile is the drill's total and asks the very
  // services, metric and window the drill asks; a read of no record is Unknown, never 0
  // a domain's and a cluster's figure is the served metric over that scope, and its drill asks the records of the same domain
  // or cluster (GET /api/stats/records domain, cluster): never the records of the page of services the page read (RC13)
  const SCOPED: Obj[] = [{ cluster: 'uid-eu-prod' }, { domain: 'money' }];
  for (const o of SCOPED) for (const w of WINDOWS) for (const m of FIGS.group) {
    it(`${o.cluster ? 'cluster' : 'domain'} ${m} over ${w}: the served metric over its scope, and the drill keeps that scope`, async () => {
      await figureOf(m, o, w);
      expect(api.facts.mock.calls.at(-1)![0]).toMatchObject({ keys: `metric.${m}`, ...(o.cluster ? { cluster: o.cluster } : { domain: o.domain }) });
      const href = drillHref(m, o, w);
      location.hash = href;
      await runsPage.load!(route(href));
      const drill = api.statsRecords.mock.calls.at(-1)![0] as Record<string, unknown>;
      expect([drill.metric, drill.domain ?? '', drill.cluster ?? '', drill.services]).toEqual([m, o.domain ?? '', o.cluster ?? '', undefined]);
    });
  }
  const BYSVC: Obj[] = [{ services: ['payments-api', 'ledger'] }];
  for (const o of BYSVC) for (const w of WINDOWS) for (const m of FIGS.group) {
    it(`offering ${m} over ${w}: the tile is its drill's total`, async () => {
      api.statsRecords.mockReset().mockResolvedValue({ items: [], total: 7, recordsRead: 40, provenance: 'unsigned' });
      expect(await figureOf(m, o, w)).toBe(7);
      const fig = api.statsRecords.mock.calls.at(-1)![0] as Record<string, unknown>;
      const href = drillHref(m, o, w);
      location.hash = href;
      await runsPage.load!(route(href));
      const drill = api.statsRecords.mock.calls.at(-1)![0] as Record<string, unknown>;
      expect([fig.metric, fig.window, fig.services]).toEqual([drill.metric, drill.window, drill.services]);
      expect(api.facts).not.toHaveBeenCalled();
      api.statsRecords.mockReset().mockResolvedValue({ items: [], total: 0, recordsRead: 0, provenance: 'unsigned' });
      expect(await figureOf(m, o, w), 'no record read: Unknown').toBeNull();
    });
  }
  it('the object kinds show only the figures that fit them: a data store its backups, no gate or delivery figure', () => {
    expect(kindOf(OBJS.data)).toBe('data');
    expect(FIGS.data).toEqual(['backups', 'changes']);
    expect(FIGS.group).not.toContain('leadTime');
    // R17-16 (RC52): a data box shown in one environment keeps it, in its tile, its drill and its chips (as its Audit section does)
    expect(drillHref('changes', OBJS.data)).toContain('env=dev');
    expect(drillHref('changes', { ...OBJS.data, env: '' })).not.toContain('env=');
  });
  it('a known zero reads 0, an unread figure Unknown, promotions the deploy frequency', async () => {
    api.facts.mockResolvedValueOnce({ facts: [{ key: 'metric.promotions', total: 0, known: true, rows: [], unit: 'promotion', scope: {}, asOf: '' }] });
    expect(figureShown('promotions', await figureOf('promotions', OBJS.service))).toBe('0');
    api.facts.mockRejectedValueOnce(new Error('down'));
    expect(figureShown('changes', await figureOf('changes', { service: 'other' }))).toBe('Unknown');
    expect(figureLabel('promotions', 3)).toContain(DEPLOY_FREQUENCY);
  });
  it('lead time reads the object over the whole fleet, never the Showing scope, from its drill\'s own read', async () => {
    location.hash = '#/services/payments-api?show=team-other';
    await figureOf('leadTime', OBJS.env);
    expect(api.facts.mock.calls.at(-1)![0]).toMatchObject({ keys: 'metric.leadTime', service: 'payments-api', env: 'prod' });
    expect(api.facts.mock.calls.every(([q]) => !('team' in q) && !('teams' in q))).toBe(true);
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
    const r = { id: '0c7dca91-7c97-382b-cb85-26cbcd240155', type: 'rollback', outcome: 'succeeded', service: 'payments-api', recordedAt: '2026-12-01T10:00:00Z', newRevision: '1.2.0' };
    expect(runOutcomeWord(r, 'changeFailures')).toMatch(/counts as a change failure/);
    expect(runGateWord(r)).not.toMatch(/no gate verdict/);
    // R14-12 (RC33): the one exact record link by its id, never a free-text search or a time window
    const q = new URLSearchParams(recordHref(r.id).split('?')[1]);
    // R18-10 (RC52): the record opens under the reader's Showing (no show=all)
    expect([...q]).toEqual([['focus', r.id]]);
  });
  it('a run row and its drawer name the environment the run counted in (R11-02)', () => {
    expect(runEnvWord({ kind: 'operation', type: 'promote', environment: 'production' })).toBe('production');
    expect(runEnvWord({ kind: 'operation', type: 'promote' })).toBe('not recorded');
    expect(runEnvWord({ kind: 'impact' })).toBe('none: a CI record (impact) runs before any environment');
  });
  it('the section and the records page read their figures from this module only', () => {
    // the Metrics page reads get-stats' delivery instead, counted by the server function the records read counts with
    for (const f of ['../kit/Metrics.svelte', '../views/ops/ViewRuns.svelte']) {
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
