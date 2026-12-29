// The one drill-down pattern (maintainer feedback 5): a figure, an event or a count opens what lies behind it filtered to
// the object, and the page it opens offers the way back, by its line or by Escape. A page's Metrics strip is one of its
// users: each figure the run records behind it, Unknown when unread, and no strip at all without run records.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { api } from '../../lib/api.ts';
import { forget } from '../data/core.ts';
import { frame } from '../data/frame.svelte.ts';
import { drill, backOf } from './drill.ts';
import DrillBack from './DrillBack.svelte';
import Metrics from './Metrics.svelte';
import Spark from './Spark.svelte';
// the facts client's settle (a read lands after the request's own turns of the event loop, never a counted microtask)
import { settle } from '../data/facts.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); forget(); location.hash = ''; frame.caps = null; });
const put = (C: never, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props: props as never })); flushSync(); return d; };

describe('drill', () => {
  it('carries the way back, and only an in-app address is ever one', () => {
    const h = drill('#/metrics/runs?metric=failed', { label: 'pay', href: '#/services/pay?tab=history' });
    const q = new URLSearchParams(h.split('?')[1]);
    expect([q.get('metric'), q.get('from'), q.get('fl')]).toEqual(['failed', '#/services/pay?tab=history', 'pay']);
    expect(backOf(q)).toEqual({ href: '#/services/pay?tab=history', label: 'pay' });
    for (const from of ['javascript:alert(1)', 'https://evil.example/#/', '#//evil.example']) expect(backOf(new URLSearchParams({ from, fl: 'x' })), from).toBeNull();
    expect(drill('#/audit', { label: 'pay', href: 'https://evil.example' }), 'no way back is better than a way elsewhere').toBe('#/audit');
  });

  it('says where the page came from and goes back on Escape, unless a dialog holds Escape', () => {
    location.hash = '#/metrics/runs';
    const d = put(DrillBack as never, { query: new URLSearchParams({ from: '#/services/pay', fl: 'pay' }) });
    expect(d.querySelector('[data-drill-back] a')!.getAttribute('href')).toBe('#/services/pay');
    expect(d.textContent).toContain('Back to pay');
    const dlg = document.createElement('div');
    dlg.setAttribute('role', 'dialog');
    document.body.append(dlg);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(location.hash, 'the dialog keeps its Escape').toBe('#/metrics/runs');
    dlg.remove();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(location.hash).toBe('#/services/pay');
  });

  it('draws nothing on a page nobody drilled into', () => {
    expect(put(DrillBack as never, { query: new URLSearchParams('metric=failed') }).querySelector('[data-drill-back]')).toBeNull();
  });
});

describe('kit Metrics', () => {
  it('links each metric of the object to its records in Metrics, its home', async () => {
    location.hash = '#/stages/pay/prod';
    // R7-03: lead time is the median of the promotions its drill lists, from the drill's own read
    // the figures are the served metric facts (pkg/facts metric.*), read for the Stage's service, environment and window
    const spy = vi.spyOn(api, 'facts').mockImplementation(async (q) => ({ facts: String(q.keys).split(',').map((key) => { const m = key.replace(/^metric\./, ''); if (m === 'changeFailures') return { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' }; return { key, total: m === 'held' ? 4 : m === 'promotions' ? 26 : 0, known: true, rows: [], unit: '', scope: {}, asOf: '', ...(m === 'leadTime' ? { value: 13320 / 3600 } : {}) }; }) }) as never);
    const d = put(Metrics as never, { service: 'pay', env: 'prod', label: 'pay in prod' });
    await settle();
    await settle();
    const figs = [...d.querySelectorAll('.met-strip a')];
    // round 3 W09: a Stage answers how often it deploys and how long a change takes, by the Metrics page's definitions
    // one figure, one place (2026-12-29): a page's metrics are links into Metrics, their home, with no number of their own
    expect(figs.map((a) => a.textContent)).toEqual(['promotions (deploy frequency)', 'typical lead time', 'waited on a person', 'change failures']);
    // one batched read of the facts client (fact.svelte.ts) for one scope, as every other figure reads
    expect(spy.mock.calls.map(([q]) => [q.keys, q.service, q.env, q.window])).toEqual([['metric.promotions,metric.leadTime,metric.held,metric.changeFailures', 'pay', 'prod', '90d']]);
    const q = new URLSearchParams(figs[2].getAttribute('href')!.split('?')[1]);
    expect(Object.fromEntries(q)).toEqual({ metric: 'held', window: '90', show: 'all', svc: 'pay', env: 'prod', from: '#/stages/pay/prod', fl: 'pay in prod' });
  });

  it('counts a group\'s figures as the served metric over its team, drills into its own services, and draws nothing for a group with none (flow audit C11)', async () => {
    location.hash = '#/teams/payments';
    const spy = vi.spyOn(api, 'facts').mockImplementation(async (q) => ({ facts: String(q.keys).split(',').map((key) => ({ key, total: 2, known: true, rows: [], unit: 'promotion', scope: {}, asOf: '' })) }) as never);
    const recs = vi.spyOn(api, 'statsRecords');
    const d = put(Metrics as never, { team: 'team:payments', services: ['orders', 'ledger'], label: 'payments' });
    await settle();
    await settle();
    expect(spy.mock.calls.length > 0 && spy.mock.calls.every(([q]) => q.team === 'team:payments' && !q.service)).toBe(true);
    expect(recs, 'never a second server path for the figure').not.toHaveBeenCalled();
    const q = new URLSearchParams(d.querySelector('.met-strip a')!.getAttribute('href')!.split('?')[1]);
    expect(q.get('svcs')).toBe('orders,ledger');
    expect(put(Metrics as never, { services: [], label: 'empty' }).querySelector('.met-mini')).toBeNull();
  });

  it('is not drawn without a run records repository', () => {
    frame.caps = { stats: false } as never;
    expect(put(Metrics as never, { service: 'pay', label: 'pay' }).querySelector('.met-mini')).toBeNull();
  });
});

describe('kit Spark', () => {
  it('keeps a bucket with no figure a gap in the line, and draws nothing from one point', () => {
    const d = put(Spark as never, { pts: [1, 2, null, 3, 4, null, 5] });
    expect(d.querySelectorAll('.spark-l').length, 'two stretches of known figures; the lone 5 has no shape').toBe(2);
    expect(d.querySelectorAll('.spark-a').length).toBe(2);
    expect(put(Spark as never, { pts: [null, 7] }).querySelector('svg')).toBeNull();
  });
});

// R4-18 (RC33): going back from a drilled page restores where the drill was followed, only for its own way back
import { rememberY, restoreY } from './drill.ts';
import { it as itY, expect as exY } from 'vitest';
itY('restoreY returns the remembered position only when moving to the drilled page\'s way back', () => {
  rememberY('#/stages/pay/prod', 1200);
  const drilled = `#/metrics/runs?${new URLSearchParams({ metric: 'promotions', from: '#/stages/pay/prod', fl: 'pay in prod' })}`;
  exY(restoreY(drilled, '#/stages/pay/prod')).toBe(1200);
  exY(restoreY(drilled, '#/')).toBeNull();
  exY(restoreY('#/metrics', '#/stages/pay/prod')).toBeNull();
});

// R12-28 (RC52): the browser's Back lands where the page was left, for every page, not only a drill's way back
import { visited } from './drill.ts';
itY('the browser Back restores the place of the page before', () => {
  visited('#/services/a');
  rememberY('#/services/a', 900);
  exY(restoreY('#/services/a', '#/audit')).toBeNull();
  exY(restoreY('#/audit', '#/services/a')).toBe(900);
});
