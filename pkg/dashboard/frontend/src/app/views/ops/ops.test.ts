import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ViewMetrics from './ViewMetrics.svelte';
import { bucketLabels, ago } from './ops.ts';
import { auditQuery, windowOf } from '../../data/api/ops.ts';
import { route } from '../../router.ts';
import type { Route } from '../../router.ts';

const at = (h: string) => { location.hash = h; return (route(h) as { route: Route }).route; };
const bucket = (days: number, gates?: { clear: number; blocked: number; unverified: number }) => ({ since: '2026-11-01T00:00:00Z', until: '2026-11-08T00:00:00Z', days, ...(gates ? { metrics: { changes: 1, breakingCaught: { distinct: 0, runs: 0 }, consumersProtected: { count: 0, unknown: 0 }, gates } } : {}) });

describe('ops helpers', () => {
  it('labels buckets by week when any spans a week, else by day', () => {
    expect(bucketLabels([bucket(6), bucket(7), bucket(7)] as never)).toEqual(['2w ago', '1w ago', 'This week']);
    expect(bucketLabels([bucket(1), bucket(1)] as never)).toEqual(['1d ago', 'Today']);
  });
  it('reads the window, defaulting to 90 days', () => {
    expect(windowOf('7')).toBe('7d');
    expect(windowOf('x')).toBe('90d');
  });
  it('maps the mockup filters onto the audit API', () => {
    const q = auditQuery(new URLSearchParams('reg=ghcr.io&act=promoted,approved&sig=dangling&range=1h&q=sha256:ab'), Date.parse('2026-11-30T10:00:00Z'));
    expect(q).toEqual({ registry: ['ghcr.io'], action: ['promoted', 'approved'], verdict: ['dangling'], since: '2026-11-30T09:00:00.000Z', match: 'sha256:ab' });
  });
  it('says how long ago', () => expect(ago('2026-11-30T09:00:00Z', Date.parse('2026-11-30T10:00:00Z'))).toBe('1h ago'));
});

describe('Metrics', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('says Metrics are unknown when the host reads no run records, with no figure', () => {
    app = mount(ViewMetrics, { target: document.body, props: { stats: null, route: at('#/metrics') } });
    flushSync();
    expect(document.querySelector('.empty b')?.textContent).toBe('Metrics are unknown');
    expect(document.querySelector('.kpis')).toBeNull();
  });

  it('reads Unknown, never 0, for a figure the answer leaves out', () => {
    const stats = { asOf: '2026-11-30T10:00:00Z', buckets: [bucket(7, { clear: 2, blocked: 1, unverified: 0 }), bucket(7)], services: [], completeness: 'partial' };
    app = mount(ViewMetrics, { target: document.body, props: { stats: stats as never, route: at('#/metrics') } });
    flushSync();
    const v = [...document.querySelectorAll('.kpi .v')].map((x) => x.textContent);
    expect(v).toEqual(['Unknown', 'Unknown', 'Unknown', 'Unknown', 'Unknown']);
    // the bucket without records draws no bar; the one with records links each verdict to its run records
    expect([...document.querySelectorAll('a[href^="#/metrics/runs"]')].map((a) => a.getAttribute('href'))).toEqual(['#/metrics/runs?window=90&week=0&verdict=clear', '#/metrics/runs?window=90&week=0&verdict=blocked']);
  });

  it('shows no cost figure on the Cost lens: absent, never zero', () => {
    app = mount(ViewMetrics, { target: document.body, props: { stats: null, route: at('#/metrics?lens=cost') } });
    flushSync();
    const t = document.querySelector('#app, body')!.textContent!;
    expect(document.querySelector('[data-arrives="515-S14"] b')?.textContent).toBe('Cost arrives with OpenCost');
    expect(t).not.toMatch(/[$€£]\s?\d|\d\s?(USD|EUR)/);
    expect(document.querySelector('.kpis')).toBeNull();
  });
});
