import { describe, it, expect, afterEach, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { resetCore } from '../../data/core.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';
import { mount, unmount, flushSync } from 'svelte';
import ViewMetrics from './ViewMetrics.svelte';
import { bucketLabels, ago, srcModel, kindWord, audObjHref, audRetireOf, audSupersededBy } from './ops.ts';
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
  it('maps the address filters onto the audit API', () => {
    const q = auditQuery(new URLSearchParams('reg=ghcr.io&act=promoted,approved&sig=dangling&range=1h&q=sha256:ab'), Date.parse('2026-11-30T10:00:00Z'));
    expect(q).toEqual({ registry: ['ghcr.io'], action: ['promoted', 'approved'], verdict: ['dangling'], since: '2026-11-30T09:00:00.000Z', match: 'sha256:ab' });
  });
  // unified audit round 2, V11 (RC33): a drill's object filter replaces the default scope, so Open in Audit log from an
  // object never lands on 0 events because "my team" hides them; a Showing the address picks still applies
  it('lifts the default scope for a drill into an object', async () => {
    const { scope } = await import('../../kit/scope.ts');
    const was = scope.mine; scope.mine = [{ label: 'payments', key: 'team:payments' }];
    try {
      location.hash = '#/audit?obj=postgresql';
      expect(auditQuery(new URLSearchParams('obj=postgresql')).scope).toBeUndefined();
      expect(auditQuery(new URLSearchParams('obj=postgresql')).object).toEqual(['postgresql']);
      location.hash = '#/audit';
      expect(auditQuery(new URLSearchParams('')).scope).toBe('teams');
    } finally { scope.mine = was; location.hash = ''; }
  });
  it('says how long ago', () => expect(ago('2026-11-30T09:00:00Z', Date.parse('2026-11-30T10:00:00Z'))).toBe('1 h ago'));
  it('names a data source event and links it to its source page', () => {
    expect(kindWord('application/vnd.pacto.source.v1+json')).toBe('data source');
    expect(kindWord('application/vnd.pacto.scan.v1+json')).toBe('scan');
    expect(kindWord('application/vnd.openvex+json')).toBe('VEX statement');
    expect(audObjHref({ kind: 'application/vnd.pacto.source.v1+json', object: 'k8s-production' } as never)).toBe('#/sources/k8s-production');
    // an entry is never removed (M13c2): the record it reports retires where it lives, evidence is superseded by a newer one
    expect(audRetireOf({ kind: 'application/vnd.pacto.bundle.v1+yaml', object: 'pay' } as never)).toEqual(['Retire or deprecate pay', '#/services/pay']);
    expect(audRetireOf({ kind: 'application/vnd.pacto.bundle.v1+yaml', object: 'pay', subject: 'sha256:a' } as never)).toBeNull();
    expect(audRetireOf({ kind: 'application/x-unheard', object: 'x' } as never)).toBeNull();
    const ev = (digest: string, time: string, kind = 'application/vnd.pacto.evidence.v1+json') => ({ digest, time, kind, subject: 'sha256:s' }) as never;
    expect((audSupersededBy(ev('sha256:1', '2026-12-01'), [ev('sha256:1', '2026-12-01'), ev('sha256:3', '2026-12-04'), ev('sha256:2', '2026-12-02'), ev('sha256:x', '2026-12-03', 'other')]) as unknown as { digest: string }).digest).toBe('sha256:2');
    expect(audSupersededBy(ev('sha256:3', '2026-12-04'), [ev('sha256:1', '2026-12-01')])).toBeUndefined();
    expect(audObjHref({ kind: 'application/vnd.pacto.settings.v1+yaml', object: 'pacto-settings', repository: 'pacto-settings' } as never)).toBe('#/settings');
    expect(audObjHref({ kind: 'application/vnd.dev.sigstore.bundle.v0.3+json', object: 'pacto-settings', repository: 'pacto-settings', digest: 'sha256:s', subject: 'sha256:d' } as never)).toBe('#/audit?view=chain&focus=sha256%3As&show=all');
  });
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

  it('reads Unknown, never 0, for a figure the answer leaves out', async () => {
    const stats = { asOf: '2026-11-30T10:00:00Z', buckets: [bucket(7, { clear: 2, blocked: 1, unverified: 0 }), bucket(7)], services: [], completeness: 'partial' };
    // the tiles are the served metric facts only (RC13): none answers, so every tile reads Unknown, never 0
    serveFacts({});
    app = mount(ViewMetrics, { target: document.body, props: { stats: stats as never, route: at('#/metrics') } });
    flushSync();
    await settle();
    const v = [...document.querySelectorAll('.kpi .v')].map((x) => x.textContent);
    // four key figures: time to prod, change failure rate, changes stopped, promotions
    expect(v).toEqual(['Unknown', 'Unknown', 'Unknown', 'Unknown']);
    // the bars are metric.clear, .unverified and .blocked over each bucket (RC13): unread, no bar is drawn from the stats
    // answer's buckets
    expect(document.querySelector('a[href^="#/metrics/runs"]')).toBeNull();
    // served, each bucket links each verdict it counts to its run records (here every bucket reads the same answer)
    unmount(app); app = undefined; document.body.innerHTML = '';
    const F = (total: number) => ({ total, known: true, rows: Array.from({ length: total }, (_, i) => `r${i}`), unit: 'change' });
    serveFacts({ 'metric.clear': F(2), 'metric.unverified': F(0), 'metric.blocked': F(1), 'metric.changes': F(3) });
    app = mount(ViewMetrics, { target: document.body, props: { stats: stats as never, route: at('#/metrics') } });
    flushSync();
    await settle();
    // R11-24 (RC40): the verdict legend says its sum in its unit, from the served metric.changes, and one marker per verdict
    const leg = document.querySelector('.legend2')!;
    expect(leg.querySelector('[data-legend-unit]')?.textContent).toBe('3 changes in all');
    expect(leg.querySelector('[data-legend-unit]')?.getAttribute('data-fact')).toBe('metric.changes');
    expect(leg.querySelector('.legend-l')?.textContent).not.toMatch(/[✓?✕]/);
    expect([...document.querySelectorAll('svg a[href^="#/metrics/runs"]')].map((a) => a.getAttribute('href'))).toEqual(['#/metrics/runs?window=90&week=0&verdict=clear', '#/metrics/runs?window=90&week=0&verdict=blocked', '#/metrics/runs?window=90&week=1&verdict=clear', '#/metrics/runs?window=90&week=1&verdict=blocked']);
  });

  it('lays every chart out in the grid with no More details fold, and answers the lead time from the tile\'s served fact (RC13)', async () => {
    const lt = (p50: number, p90: number) => ({ asOf: '2026-11-30T10:00:00Z', buckets: [bucket(7)], services: [], completeness: 'complete', delivery: { environments: ['prod'], promotions: 1, changeFailures: 0, leadTime: { p50Seconds: p50, p90Seconds: p90, joined: 1, unjoined: 0 } }, leadTimeGroups: [{ key: 'chain-end', leadTime: { p50Seconds: p50, p90Seconds: p90 }, buckets: [{ p50Seconds: p50 }] }] });
    const ans = () => [...document.querySelectorAll('figure')].find((f) => f.querySelector('.fq')?.textContent === 'How long does a change take to reach prod?')?.querySelector('.fa')?.textContent;
    // the answer reads metric.leadTime and metric.promotions, the tile's facts, never the stats answer's delivery figures
    serveFacts({ 'metric.leadTime': { total: 1, known: true, rows: ['r'], unit: 'promotion', value: 2 }, 'metric.promotions': { total: 1, known: true, rows: ['r'], unit: 'promotion' } });
    app = mount(ViewMetrics, { target: document.body, props: { stats: lt(3600, 7200) as never, route: at('#/metrics') } });
    flushSync();
    expect(document.querySelector('#m-more, details.fold')).toBeNull();
    expect(document.querySelectorAll('.mgrid figure').length).toBe(6);
    await settle();
    expect(ans()).toMatch(/^Typical 2 h, per week\.$/);
  });

  it('shows no cost figure on the Cost lens when no OpenCost source answers: unknown, never zero', () => {
    app = mount(ViewMetrics, { target: document.body, props: { stats: null, cost: { sources: [] } as never, route: at('#/metrics?lens=cost') } });
    flushSync();
    const t = document.querySelector('#app, body')!.textContent!;
    expect(document.querySelector('.empty b')?.textContent).toBe('No cost source');
    expect(t).not.toMatch(/[$€£]\s?\d|\d\s?(USD|EUR)|arrives with/);
    expect(document.querySelector('.kpis')).toBeNull();
  });

  // R5-13 (RC60): a cost read that failed says could not load with Try again, never "reads no OpenCost source"
  it('says a failed cost read failed, with Try again', () => {
    app = mount(ViewMetrics, { target: document.body, props: { stats: null, cost: null, route: at('#/metrics?lens=cost') } });
    flushSync();
    expect(document.querySelector('[data-cost-failed]')?.textContent).toMatch(/could not read the cost.*Try again/);
    expect(document.body.textContent).not.toMatch(/reads no OpenCost source/);
  });

  // metrics-09: the lens draws the sources' spend, one group per currency, never one sum across currencies
  it('draws the OpenCost spend one currency at a time and never adds two currencies', () => {
    const cost = { meta: { asOf: '2026-11-30T10:00:00Z' }, by: 'owner', window: '7d', total: 2, managed: 'unknown', completeness: 'complete',
      items: [{ key: 'team:payments', amounts: [{ currency: 'EUR', amount: 400 }, { currency: 'USD', amount: 30 }] }, { key: 'team:orders', amounts: [{ currency: 'EUR', amount: 100 }] }],
      idle: [{ currency: 'EUR', amount: 100 }], unattributed: [{ currency: 'EUR', amount: 0 }], allocated: [{ currency: 'EUR', amount: 500 }, { currency: 'USD', amount: 30 }],
      sources: [{ id: 'opencost:eu-prod', status: 'available', currencies: ['EUR'], window: '7d', asOf: '2026-11-30T10:00:00Z' }, { id: 'opencost:us-staging', status: 'available', currencies: ['USD'], window: '7d' }] };
    app = mount(ViewMetrics, { target: document.body, props: { stats: null, cost: cost as never, route: at('#/metrics?lens=cost') } });
    flushSync();
    expect([...document.querySelectorAll('.cost-v [data-cur]')].map((x) => x.getAttribute('data-cur'))).toEqual(['EUR', 'USD']);
    expect(document.querySelector('.cost-v [data-cur="EUR"]')?.textContent).toMatch(/EUR\s?500/);
    expect([...document.querySelectorAll('.cost-cur[data-cur="EUR"] .cost-bars .t1')].map((x) => x.textContent)).toEqual(['payments', 'orders']);
    // idle is a share of everything the EUR source read: 100 of 600
    expect(document.querySelectorAll('.kpi .v')[1].textContent).toBe('17% · 0%');
    // the window is the person's to pick, the same four as every Metrics tab (R9-02: the Cost tab dropped This month, which
    // reads the last 30 days and says so); Showing names the teams it reads
    expect(document.body.textContent).toMatch(/Showing:/);
    expect([...document.querySelectorAll('[aria-label=Window] a')].map((a) => a.textContent)).toEqual(['Last 7 days', 'Last 30 days', 'Last 90 days', 'This month']);
    expect(document.querySelector('.cost-cur .fa')?.textContent ?? document.body.textContent).toMatch(/last 7 days/);
  });

  // metrics-07, metrics-11, metrics-12, metrics-13
  it('draws completeness as the share fully described, so the percent agrees with its fraction, plots now when no bucket has coverage, and scales the lead time axis past its slowest dot', () => {
    const cov = { completeness: 'complete', services: 111, uncontracted: 0, snapshotAsOf: '2026-11-30T10:00:00Z', links: {}, match: { servicesMatched: 1, servicesExpectedOnly: 3, servicesObservedOnly: 0, servicesInsufficient: 0, dependenciesMatched: 0, dependenciesExpectedOnly: 0, dependenciesObservedOnly: 0, dependenciesInsufficient: 0 }, contracts: { judged: 111, fullyDescribed: 39, percentComplete: 75, services: 111, unknown: 0 } };
    const env = (environment: string, p50: number, p90: number) => ({ environment, leadTime: { p50Seconds: p50, p90Seconds: p90 } });
    const stats = { asOf: '2026-11-30T10:00:00Z', buckets: [bucket(1), bucket(1)], services: [], completeness: 'complete', coverageNow: cov, totals: { changes: 0, breakingCaught: { distinct: 0, runs: 0 }, consumersProtected: { count: 0, unknown: 0 }, gates: { clear: 0, blocked: 0, unverified: 0 }, environments: [env('prod', 13320, 13320)] } };
    app = mount(ViewMetrics, { target: document.body, props: { stats: stats as never, route: at('#/metrics?window=7') } });
    flushSync();
    // the coverage chart's answer says match and completeness now, completeness with its fraction
    expect([...document.querySelectorAll('figure')].find((f) => f.querySelector('.fq')?.textContent === 'Is the fleet getting easier to check?')?.querySelector('.fa, details .fa')?.textContent).toBe('Match 25% · completeness 35%, 39 of 111 fully described.');
    expect(document.querySelector('svg.lc')?.getAttribute('aria-label')).toBe('Match from 25% to 25%; Completeness from 35% to 35%');
    const dot = document.querySelector<HTMLElement>('.dl .dot2')!;
    expect(parseFloat(dot.style.left)).toBeLessThan(90);
    expect([...document.querySelectorAll('.dlt.axis b')].map((b) => b.textContent)).toEqual(['0', '2.5\u00a0h', '5\u00a0h']);
    // the Showing filter sits in the header row, as showMount places it
    expect(document.querySelector('.ph .show-f')).not.toBeNull();
    expect(document.querySelector('#show-row')).toBeNull();
  });
});

describe('Run records', async () => {
  const { default: ViewRuns } = await import('./ViewRuns.svelte');
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('copies the image a publish shipped, else the artifact a promote moved to', () => {
    const rec = (id: string, x: object) => ({ record: { id, kind: 'publish', service: 'web', version: '1.0.0', pactoVersion: '1', recordedAt: '2026-11-30T10:00:00Z', ...x } });
    const runs = { asOf: '2026-11-30T10:00:00Z', total: 3, items: [rec('a', { images: ['ghcr.io/acme/web@sha256:aa'] }), rec('b', { kind: 'operation', to: 'sha256:bb' }), rec('c', {})] };
    app = mount(ViewRuns, { target: document.body, props: { runs: runs as never, metric: 'leadTime', weekLabel: '', route: at('#/metrics/runs?metric=leadTime') } });
    flushSync();
    expect([...document.querySelectorAll('button.cpb')].map((b) => [b.getAttribute('aria-label'), b.previousElementSibling?.textContent])).toEqual([['Copy image: ghcr.io/acme/web@sha256:aa', 'image'], ['Copy artifact: sha256:bb', 'artifact']]);
  });
});

describe('Audit log', async () => {
  const { default: ViewAudit } = await import('./ViewAudit.svelte');
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  const ev = (o: Record<string, unknown>) => ({ time: '2026-11-29T16:00:00Z', registry: 'ghcr.io', repository: 'acme/a', kind: 'application/vnd.pacto.bundle.v1+tar', action: 'published', actor: 'ci', object: 'a', verdict: 'verified', digest: 'sha256:aa', tags: ['1.0.0'], ...o });
  const page = (events: unknown[]) => ({ events, total: events.length, hidden: 0, completeness: 'partial', buckets: [], facets: { registries: [], kinds: [], actions: [], actors: [], objects: [], verdicts: [] }, registries: [{ registry: 'ghcr.io', state: 'read', events: 1 }, { registry: 'harbor.example', state: 'unknown', events: 0 }] });

  it('says Unknown, not none, when every chosen registry is unreachable', () => {
    app = mount(ViewAudit, { target: document.body, props: { page: page([]) as never, wide: null, ev: null, route: at('#/audit?reg=harbor.example') } });
    flushSync();
    expect(document.querySelector('[data-aud-count]')?.textContent).toBe('How many events match is unknown.');
    expect(document.querySelector('.callout.warn')?.textContent).toContain('Missing here means unknown, not none.');
  });

  it('R10-09: one empty state, which reads the filters on, and never says to widen the range under Any time', () => {
    for (const [h, range] of [['#/audit?q=stripe', false], ['#/audit?q=argo&range=7d', true]] as const) {
      location.hash = h;
      app = mount(ViewAudit, { target: document.body, props: { page: page([]) as never, wide: null, ev: null, route: at(h) } });
      flushSync();
      const empties = document.querySelectorAll('.empty, [data-aud-empty]');
      expect(empties.length, `${h}: one empty state`).toBe(1);
      expect(document.body.textContent).not.toContain('widen the range');
      expect(document.querySelector('[data-aud-empty]')!.textContent).toContain(range ? 'Choose Any time' : 'at any time');
      expect(!!document.querySelector('[data-aud-anytime]')).toBe(range);
      unmount(app); app = undefined; document.body.innerHTML = '';
    }
  });

  it('names an action in the filter and its chips in the words the server served for it, never by its id (M15l, RC33)', () => {
    location.hash = '#/audit?act=vexAttached';
    const w = { ...page([ev({ action: 'vexAttached', kind: 'application/vnd.openvex+json' })]), facets: { registries: [], kinds: [], actions: [{ value: 'vexAttached', count: 1, words: 'VEX statement recorded' }], actors: [], objects: [], verdicts: [] } };
    app = mount(ViewAudit, { target: document.body, props: { page: w as never, wide: w as never, ev: null, route: at('#/audit?act=vexAttached') } });
    flushSync();
    const filt = document.querySelector('[data-lbx="af-act"]')!.textContent ?? '';
    expect(filt).toContain('VEX statement recorded');
    expect(filt).not.toContain('vexAttached');
    expect(document.querySelector('.lbx-chips')!.textContent).toContain('action: VEX statement recorded');
    location.hash = '';
  });

  it('draws a dangling referrer as a break in its chain, in words', () => {
    const w = page([ev({}), ev({ digest: 'sha256:bb', subject: 'sha256:gone', dangling: true, action: 'approved', kind: 'application/vnd.pacto.decision.v1+json' })]);
    app = mount(ViewAudit, { target: document.body, props: { page: w as never, wide: w as never, ev: null, route: at('#/audit?view=chain') } });
    flushSync();
    expect(document.querySelector('#ch-h')?.textContent).toBe('Artifact chain');
    expect(document.querySelector('.ch-dangling .ch-br')?.textContent).toContain('the subject is not in its repository');
  });

  it('never calls a referrer whose subject a filter hides Dangling: only the real-break check is (flow audit B13)', () => {
    const w = page([ev({}), ev({ digest: 'sha256:cc', subject: 'sha256:hidden', action: 'approved', kind: 'application/vnd.pacto.decision.v1+json' })]);
    app = mount(ViewAudit, { target: document.body, props: { page: w as never, wide: w as never, ev: null, route: at('#/audit?view=chain&env=prod') } });
    flushSync();
    expect(document.querySelector('.ch-dangling'), 'no dangling row').toBeNull();
    expect(document.body.textContent).not.toContain('Dangling');
    expect(document.querySelector('.ch-unseen .ch-cont')?.textContent).toBe('Subject not shown');
    expect(document.querySelector('.ch-unseen .ch-prob'), 'not counted as a problem').toBeNull();
  });
});

describe('Data sources model', () => {
  const src = (sources: unknown[], extra: Record<string, unknown> = {}) => ({ providers: { meta: { sources } }, sources: [], clusters: null, caps: null, ...extra }) as never;
  it('groups snapshot sources by kind, an unreachable one Unknown, never connected', () => {
    const K = srcModel(src([{ id: 'k8s-a', kind: 'kubernetes', status: 'available', lastSuccessfulSync: '2026-11-30T10:00:00Z' }, { id: 'edge', kind: 'observation', status: 'unavailable', error: { message: 'edge cluster unreachable' } }]));
    const k8s = K.find((k) => k.id === 'k8s')!;
    expect(k8s.I[1].miss).toBe('edge cluster unreachable');
    expect(k8s.I.map((x) => x.src)).toEqual(['k8s-a', 'edge']); // each opens its source page, where Edit and Disconnect are
  });
  it('leaves a kind no read answers empty, OpenCost a kind to connect like any other', () => {
    const K = srcModel(src([]));
    expect(K.find((k) => k.id === 'ci')!.I).toEqual([]);
    expect(K.find((k) => k.id === 'opencost')!.I).toEqual([]);
  });
  it('says what an engine covers by cluster, keeping how Pacto detected it as the detail (catalog-26)', () => {
    const caps = { installation: { provisioning: { engine: 'crossplane', source: 'detected crossplane row: crossplane-system crds=12', provenance: 'observed', asOf: '' } } };
    const K = srcModel(src([], { providers: { meta: { sources: [] }, providers: [{ name: 'Crossplane', cluster: 'production', status: 'available' }] }, caps }));
    const x = K.find((k) => k.id === 'crossplane')!.I[0];
    expect(x.scope).toEqual(['cluster production']);
    expect(x.why).toBe('detected crossplane row: crossplane-system crds=12');
    expect(x.src).toBeUndefined(); // a detected engine is no source of the snapshot: no source page to open
  });
});

describe('Source page', async () => {
  const { default: ViewSource } = await import('./ViewSource.svelte');
  const { sourceOf, srcField, srcLabel, SRC_DOC: DOC } = await import('./ops.ts');
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  const s = { id: 'mesh-a', kind: 'mesh', status: 'partial', revisionCount: 4, targetCount: 0, namespaces: ['a', 'b'], namespacesTotal: 5 };
  const src = { providers: { meta: { asOf: '2026-12-08T10:00:00Z', sources: [s], limitations: [{ code: 'MESH_COVERAGE_PARTIAL', source: 'mesh-a', message: 'no sidecars' }, { code: 'OTHER', source: 'k8s', message: 'x' }] }, providers: [{ id: 'istio', source: 'mesh-a', name: 'Istio', status: 'available', evidence: '', usedFor: [] }] }, sources: [], clusters: null, caps: null } as never;

  it('finds a source with its own limitations and detected systems only', () => {
    const S = sourceOf(src, 'mesh-a')!;
    expect(S.lims.map((l) => l.code)).toEqual(['MESH_COVERAGE_PARTIAL']);
    expect(S.rows.map((r) => r.name)).toEqual(['Istio']);
    expect(sourceOf(src, 'nope')).toBeNull();
  });
  it('asks what the source tells Pacto, says partial means unknown and counts hidden namespaces', async () => {
    // the namespaces it read are the served source.namespaces (RC12): counted and paged as one answer
    serveFacts({ 'source.namespaces': { total: 2, known: true, rows: ['a', 'b'], unit: 'namespace' } });
    app = mount(ViewSource, { target: document.body, props: { src, id: 'mesh-a', aud: null, route: at('#/sources/mesh-a') } });
    flushSync();
    await settle();
    expect(document.querySelector('.fq')?.textContent).toBe('What does mesh-a tell Pacto?');
    // the one page header (frontend-13): the source's as-of (the snapshot's) and its Code, as on every detail page
    expect(document.querySelector('.ph .asof .asoflbl')?.textContent).toMatch(/^as of /);
    expect(document.querySelector('.ph .ph-actions [data-code]')).not.toBeNull();
    expect(document.querySelector('.fa')?.textContent ?? document.querySelector('.howto .fa')?.textContent).toContain('a missing result from it means unknown');
    expect(document.querySelector('#src-ns .fold-b')?.textContent).toContain('More namespaces it read are outside your view');
    expect(document.querySelector('#src-ns summary')?.textContent).toContain('2 namespaces you may see');
    // an unreadable Audit log is unknown, never "no event"
    expect(document.querySelector('.aud-mini h2')?.textContent).toBe('Audit log about mesh-a');
    expect(document.querySelector('.aud-mini')?.textContent).toContain('events about mesh-a are unknown');
  });
  it('opens Edit on the Connect choices prefilled and named as the source, and Disconnect as its delete (M13c2)', async () => {
    const { sourceEditHref } = await import('./ops.ts');
    app = mount(ViewSource, { target: document.body, props: { src, id: 'mesh-a', aud: null, route: at('#/sources/mesh-a') } });
    flushSync();
    expect(document.querySelector('[data-srcedit]')?.getAttribute('href')).toBe('#/sources/connect?kind=k8s&step=2&name=mesh-a&edit=1');
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    expect(document.querySelector('[data-del="source:mesh-a"]')?.textContent).toBe('Disconnect');
    expect(sourceEditHref({ id: 'argo', kind: 'argocd', ref: 'https://argo.example', cluster: { name: 'hub' }, namespaces: ['ops'] })).toBe('#/sources/connect?kind=argocd&step=2&name=argo&edit=1&ep=https%3A%2F%2Fargo.example&scl=hub&sns=ops');
    expect(sourceEditHref({ id: 'x', kind: 'unheard-of' })).toBe('');
  });
  it('edits and disconnects a child installation by its source block name, its endpoint read from the block (#600 M15l P3)', async () => {
    const { sourceEditHref, sourceDel, sourceBlockName, sourceQueryOf } = await import('./ops.ts');
    expect(sourceBlockName('pacto-installation:labs', 'pacto-installation')).toBe('labs');
    expect(sourceBlockName('mesh-a', 'mesh')).toBe('mesh-a');
    expect(sourceEditHref({ id: 'pacto-installation:labs', kind: 'pacto-installation' })).toBe('#/sources/connect?kind=pacto&step=2&name=labs&edit=1');
    expect(sourceDel('pacto-installation:labs', 'pacto-installation').change).toEqual({ kind: 'source', name: 'labs', action: 'delete' });
    const q = new URLSearchParams('kind=pacto&step=2&name=labs&edit=1');
    expect(sourceQueryOf('pacto', { type: 'pacto-installation', url: 'https://labs.example', token: { secretKeyRef: { name: 'fed', key: 'token' } } }, q)).toEqual({ ep: 'https://labs.example', secret: 'fed/token' });
    expect(sourceQueryOf('cloud', { type: 'cloud-inventory', provider: 'aws', account: '1234' }, q)).toEqual({ ep: 'aws:1234' });
    expect(sourceQueryOf('pacto', { url: 'https://labs.example' }, new URLSearchParams('ep=https://typed.example'))).toEqual({});
    // a source with no pinned reference shows no endpoint, never its kind in its place
    expect(srcModel({ providers: { meta: { sources: [{ id: 'pacto-installation:labs', kind: 'pacto-installation', status: 'unavailable' }] } }, sources: [], clusters: null, caps: null } as never).find((k) => k.id === 'pacto')!.I[0].ep).toBe('');
  });
  // R15-forms: the source check judges every value; the form names each field by the label the check names it by and
  // shows each refusal at the field its path names
  it('shows the source check\'s refusal at the field its path names, under the schema\'s label', async () => {
    expect(srcField(DOC.argocd, 'values.url')).toBe('ep');
    expect(srcField(DOC.argocd, 'values.namespace')).toBe('scl');
    expect(srcField(DOC.argocd, 'values.token.secretKeyRef.key')).toBe('secret');
    expect(srcField(DOC.cloud, 'values.provider')).toBe('ep');
    expect(srcField(DOC.traces, 'values.datasource')).toBe('datasource');
    expect(srcField(DOC.oci, 'name')).toBe('name');
    expect(srcField(DOC.oci, 'values.token')).toBe('');
    // the label is the served schema title (GET /api/field-rules), the key until it lands
    const served = vi.spyOn(api, 'fieldRules').mockResolvedValue({ namePattern: '', nameMax: 0, reasonMax: 0, exceptionDays: 0, rules: [], sourceFields: { 'cloud-inventory': { account: { title: 'Cloud account' } } } });
    resetCore();
    expect(srcLabel('cloud-inventory', 'account')).toBe('account');
    await vi.waitFor(() => expect(srcLabel('cloud-inventory', 'account')).toBe('Cloud account'));
    expect(srcLabel('registry', 'ref')).toBe('ref');
    served.mockRestore(); resetCore();
  });
  it('builds the source document a Connect form describes, a token only from a Secret reference', async () => {
    const { sourceDoc, sourceName } = await import('./ops.ts');
    const q = (s: string) => new URLSearchParams(s);
    expect(sourceDoc('argocd', q('ep=https://argocd.example&scl=eu-prod&sns=billing'))).toEqual({ type: 'argocd', url: 'https://argocd.example', cluster: 'eu-prod', namespace: 'billing' });
    expect(sourceDoc('opencost', q('ep=https://opencost.example&clusters=eu-prod&currency=XTS'))).toEqual({ type: 'cost', url: 'https://opencost.example', clusters: ['eu-prod'], currency: 'XTS' });
    expect(sourceDoc('cloud', q('ep=aws:123456789012&regions=eu-west-1, us-east-1&auth=static&secret=c/t'))).toEqual({ type: 'cloud-inventory', provider: 'aws', account: '123456789012', regions: ['eu-west-1', 'us-east-1'], token: { secretKeyRef: { name: 'c', key: 't' } } });
    expect(sourceDoc('flux', q(''), 'hub')).toEqual({ type: 'flux', cluster: 'hub', namespace: '*' });
    expect(sourceDoc('k8s', q(''), 'eu-prod')).toEqual({ type: 'kubernetes', member: 'eu-prod' });
    expect(sourceDoc('oci', q('ep=oci://ghcr.io/acme'))).toEqual({ type: 'registry', ref: 'ghcr.io/acme' });
    expect(sourceDoc('backstage', q('ep=https://b.example&auth=static&secret=bs/token'))).toEqual({ type: 'backstage', url: 'https://b.example', token: { secretKeyRef: { name: 'bs', key: 'token' } } });
    expect(sourceDoc('backstage', q('ep=https://b.example&secret=bs/token'))).toEqual({ type: 'backstage', url: 'https://b.example' });
    // a token asked for and typed whole or not goes as typed: the source check refuses it at the Secret reference
    expect(sourceDoc('argocd', q('ep=https://a.example&auth=static&secret=nokey')).token).toEqual({ secretKeyRef: { name: 'nokey', key: '' } });
    expect(sourceDoc('argocd', q('ep=https://a.example&auth=static')).token).toEqual({ secretKeyRef: { name: '', key: '' } });
    expect(sourceDoc('pacto', q('ep=https://p.example')).token, 'a required token not typed is missing: the check says so').toBeUndefined();
    expect(sourceName('cloud', q(''))).toBe('cloud-inventory');
    expect(sourceName('argocd', q('ep=https://argocd.hub.acme.io'))).toBe('argocd');
    expect(sourceName('k8s', q(''), 'eu-prod')).toBe('k8s-eu-prod');
    expect(sourceName('k8s', q('name=mine'), 'eu-prod')).toBe('mine');
    // audit r2 V05: a second Argo CD is a new instance, never an edit of the first
    expect(sourceName('argocd', q(''), '', ['argocd'])).toBe('argocd-2');
    expect(sourceName('argocd', q(''), '', ['argocd', 'argocd-2'])).toBe('argocd-3');
    expect(sourceName('argocd', q('name=argocd'), '', ['argocd'])).toBe('argocd');
  });
});

describe('a child installation card', async () => {
  const { default: SrcHub } = await import('./SrcHub.svelte');
  const { default: FedSection } = await import('../home/FedSection.svelte');
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  const src = { providers: { meta: { asOf: '2026-12-08T10:00:00Z', sources: [{ id: 'pacto-installation:labs', kind: 'pacto-installation', status: 'unavailable', revisionCount: 0, targetCount: 0, error: { message: 'no answer' } }] }, providers: [] }, sources: [], clusters: null, caps: null } as never;
  it('fixes and disconnects the one card of a child installation by its source block, its endpoint never the kind (#600 M15l P3)', () => {
    app = mount(SrcHub, { target: document.body, props: { src, route: at('#/sources?focus=src:fed:labs') } });
    flushSync();
    const card = document.querySelector('.mt-card')!;
    expect(card.querySelector('[data-fededit]')!.getAttribute('href')).toBe('#/sources/connect?kind=pacto&step=2&name=labs&edit=1');
    expect(card.querySelector('[data-del="source:pacto-installation:labs"]')!.textContent).toBe('Disconnect');
    expect(card.textContent).not.toContain('endpoint');
  });
  it('links each child installation on Home to that card', () => {
    app = mount(FedSection, { target: document.body, props: { map: { groups: [], match: { percent: 90 } } as never, name: 'hub', group: 'domain', kids: [{ name: 'labs', ok: false, total: 0, asOf: '', doms: [] }] } });
    flushSync();
    expect(document.querySelector('[data-fedcard="labs"]')!.getAttribute('href')).toBe('#/sources?focus=src%3Afed%3Alabs');
  });
});

describe('ops paged list', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  it('follows the address: after Next, Previous is enabled and the range moves (a stale page kept page 1 buttons)', async () => {
    const { default: PagedList } = await import('../../kit/PagedList.svelte');
    const { createRawSnippet } = await import('svelte');
    const { nav } = await import('../../ui.svelte.ts');
    location.hash = '#/audit'; nav.hash = location.hash;
    const row = createRawSnippet((n: () => number) => ({ render: () => `<li>${n()}</li>` }));
    app = mount(PagedList, { target: document.body, props: { items: Array.from({ length: 120 }, (_, i) => i), row, key: 'ap', per: 50 } as never });
    flushSync();
    const prev = () => document.querySelector('[aria-label="Previous page"]') as HTMLButtonElement;
    expect(prev().disabled).toBe(true);
    location.hash = '#/audit?ap=2'; nav.hash = location.hash; flushSync();
    expect(prev().disabled).toBe(false);
    expect(document.querySelector('.pager span')?.textContent).toBe('51–100 of 120 items');
  });
});

describe('time to prod verdict (M16 phase 11)', async () => {
  const { trendOf } = await import('./ops.ts');
  it('compares the newer half of the weeks with a value against the older half, lower is faster', () => {
    expect(trendOf([null, 22, 6, 22, 3, 21, 21, 22, 6, null, 10, 3.7, 3.7]).word).toMatch(/^Faster, down \d+%$/);
    expect(trendOf([2, 2, 4, 4]).word).toBe('Slower, up 100%');
    expect(trendOf([3, 3.05]).word).toBe('About the same');
    expect(trendOf([null, 5, null]).tone).toBe('unknown');
  });
});

describe('Data sources gap sentence (M16 phase 11)', async () => {
  const { srcGap, srcDown } = await import('../../data/api/ops.ts');
  const k = (t: string, g: string, st: string[]) => ({ id: t, t, g, I: st.map((s, i) => ({ n: `${t.toLowerCase().replace(/ /g, "-")}:${i}`, ep: '', scope: [], st: s as never })) });
  it('names what you cannot see without the kinds nothing connects, and the sources that did not answer, in one sentence', () => {
    const K = [k('Flux', 'what a Stage applies', ['ok']), k('Cloud inventory', 'resources no contract declares', ['none']), k('CI publisher trust', 'the CI identity Pacto trusts', []), k('Pacto installation', 'child installations', ['ok', 'unknown'])];
    expect(srcDown(K)).toEqual(['1']);
    expect(srcGap(K)).toBe('Without Cloud inventory and CI publisher trust you cannot see resources no contract declares or the CI identity Pacto trusts; 1 did not answer, so what it reads is unknown.');
    expect(srcGap([k('Flux', 'x', ['ok'])])).toBe('Pacto reads every kind of source it knows.');
    // a kind never connected is a gap, never down: only an unreachable source puts the dot on Data sources
    expect(srcDown([k('Cloud inventory', 'x', ['none'])])).toEqual([]);
  });
  it('r4 M1: Home\'s tally says what the sources that did not answer leave out', async () => {
    const { srcTally } = await import('../../data/frame.svelte.ts');
    expect(srcTally({ total: 12, down: 3, affects: ['workloads, mesh edges and egress', 'cost per namespace, workload and label'] })).toBe('3 of 12 data sources did not answer, so Pacto may miss workloads, mesh edges and egress and cost per namespace, workload and label');
    expect(srcTally({ total: 12, down: 0 })).toBe('all 12 data sources answer');
    expect(srcTally({ total: 12, down: 3 })).toBe('3 of 12 data sources did not answer');
  });
});

// round 3 W09 (RC13): one set per figure. Promotions, the change failure rate and time to prod count the window's run
// records; no promotion reads No data for all of them, never 0 beside "2 of 115" or "No data" beside a chart
describe('W09 one set per delivery figure', () => {
  const T = (of: number, bad: number) => ({ environments: [{ environment: 'prod', leadTime: {}, failed: { count: bad, of }, rolledBack: { count: 0, of }, changeFailures: { count: bad, of } }] });
  // the server's answer (get-stats delivery): the view draws it, it computes nothing
  const dl = (of: number, bad: number) => ({ environments: ['prod'], promotions: of, changeFailures: bad, ...(of ? { ratePercent: Math.round((100 * bad) / of) } : {}), leadTime: { ...(of ? { p50Seconds: 13320 } : {}), joined: of, unjoined: 0 } });
  it('draws the tiles and the time-to-prod chart from that set, and drills into exactly it', async () => {
    let app2: ReturnType<typeof mount> | undefined;
    // the tiles are the served metrics of the window (RC13: pkg/facts metric.*, never /api/stats): 115 promotions, 2 failed,
    // a lead time of 3.7 hours over them
    const M = (total: number, unit: string, value?: number) => ({ total, known: true, rows: Array.from({ length: total }, (_, i) => `r${i}`), unit, ...(value != null ? { value } : {}) });
    serveFacts({ 'metric.promotions': M(115, 'promotion'), 'metric.changeFailures': M(2, 'failed change'), 'metric.leadTime': M(115, 'promotion', 3.7) });
    const st = (of: number, bad: number) => ({ asOf: '2026-11-30T10:00:00Z', buckets: [], services: [], completeness: 'complete', totals: { changes: 0, breakingCaught: { distinct: 0, runs: 0 }, consumersProtected: { count: 0, unknown: 0 }, gates: { clear: 0, blocked: 0, unverified: 0 }, environments: T(of, bad).environments }, delivery: dl(of, bad), leadTimeGroups: [{ key: 'chain-end', leadTime: { p50Seconds: 13320, p90Seconds: 13320 }, buckets: [{ p50Seconds: 13320 }] }] });
    app2 = mount(ViewMetrics, { target: document.body, props: { stats: st(115, 2) as never, route: at('#/metrics?window=month&svc=pay') } });
    flushSync();
    await settle();
    expect(document.querySelector('[data-promoted]')!.textContent).toBe('115');
    expect(document.querySelector('#m-cfr a')!.getAttribute('href')).toBe('#/metrics/runs?window=month&metric=changeFailures&group=chain-end&svc=pay');
    expect(document.querySelector('#m-prom a')!.getAttribute('href')).toBe('#/metrics/runs?window=month&metric=promotions&group=chain-end&svc=pay');
    unmount(app2); document.body.innerHTML = '';
    serveFacts({ 'metric.promotions': M(0, 'promotion'), 'metric.changeFailures': M(0, 'failed change'), 'metric.leadTime': M(0, 'promotion') });
    app2 = mount(ViewMetrics, { target: document.body, props: { stats: st(0, 0) as never, route: at('#/metrics?window=month') } });
    flushSync();
    await settle();
    expect(document.querySelector('#m-ttp .v')!.textContent).toBe('No data in this window');
    expect(document.querySelector('#m-cfr .v')!.textContent).toBe('No data in this window');
    expect(document.querySelector('svg#ttp, [data-lc="ttp"]'), 'no chart beside No data').toBeNull();
    unmount(app2);
  });
});

// round 3 W09 class detector: every surface that shows a delivery figure reads it from the run records by one metric
// name (the METRICS list the server enumerates); none counts promotions from the Audit log beside them
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { METRICS } from '../../data/api/ops.ts';
it('W09: the Metrics page, its drills and every Metrics strip name only known metrics and count no Audit log events', () => {
  const app = join(__dirname, '../..');
  const read = (f: string) => readFileSync(join(app, f), 'utf8');
  for (const f of ['views/ops/ViewMetrics.svelte', 'kit/Metrics.svelte']) {
    for (const m of read(f).matchAll(/metric: '(\w+)'|\['(\w+)', '[a-z ]+'\]/g)) { const k = m[1] ?? m[2]; if (/^[a-z]+[A-Z]?\w*$/.test(k) && !['window'].includes(k)) expect(METRICS, `${f} names ${k}`).toContain(k); }
  }
  expect(read('views/ops/area.ts'), 'Metrics never counts promotions from the Audit log').not.toMatch(/act: 'promoted'/);
});

// round 3 W10 (RC33): a chain filtered by action still draws each referrer's subject
import { withSubjects } from './area.ts';
import { api as api2 } from '../../../lib/api.ts';
it('W10: withSubjects reads the subjects an action-filtered chain refers to', async () => {
  const ref = { digest: 'sha256:r', subject: 'sha256:s', object: 'pay', time: '2026-11-01T00:00:00Z', kind: 'x', registry: 'r', repository: 'p', verdict: 'verified' };
  const sub = { digest: 'sha256:s', object: 'pay', time: '2026-10-31T00:00:00Z', kind: 'y', registry: 'r', repository: 'p', verdict: 'verified' };
  const spy = vi.spyOn(api2, 'audit').mockResolvedValue({ events: [sub, ref], total: 2 } as never);
  const w = await withSubjects({ events: [ref], total: 1 } as never);
  expect(spy).toHaveBeenCalledWith(expect.objectContaining({ object: ['pay'] }));
  expect((w.events ?? []).map((e) => e.digest)).toEqual(['sha256:r', 'sha256:s']);
});

// R11-10 (RC12): a cluster line on the Touched map names its unit: "N objects Pacto touches: m managed · o observed",
// every figure served (touched.byRelation by cluster), never a bare "1 managed · 1 observed" that reads like services
describe('the Touched map\'s cluster line', async () => {
  const { default: SrcHub } = await import('./SrcHub.svelte');
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
  it('says its sum in objects, then each relation', async () => {
    const F = (n: number) => ({ total: n, known: true, rows: Array.from({ length: n }, (_, i) => `r${i}`), unit: 'object' });
    serveFacts({ 'touched.byRelation': F(3), 'touched.byRelation|||||@u1': F(2), 'touched.byRelation|||||written@u1': F(1), 'touched.byRelation|||||observed@u1': F(1), 'touched.byRelation|||||@h,': F(0), 'touched.byRelation|||||written@h,': F(0), 'touched.byRelation|||||observed@h,': F(0) });
    const src = { providers: { meta: { asOf: '2026-12-08T10:00:00Z', sources: [] }, providers: [] }, sources: [], caps: null, clusters: { hub: { name: 'hub', uid: 'h' }, clusters: [{ uid: 'u1', name: 'eu', state: 'approved' }] } } as never;
    app = mount(SrcHub, { target: document.body, props: { src, route: at('#/sources?lens=touched') } });
    await settle();
    const line = (n: string) => document.querySelector(`[data-srcz="cl:${n}"] [data-cl-touched]`)?.textContent?.replace(/\s+/g, ' ').trim();
    expect(line('eu')).toBe('2 objects Pacto touches: 1 managed · 1 observed');
    expect(line('hub')).toBe('Pacto touches no object here');
  });
});
