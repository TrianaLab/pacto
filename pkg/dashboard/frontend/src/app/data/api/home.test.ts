import { PAL_ACTIONS, svcCommands } from '../../palette.ts';
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest';
import { api, type FeedAnswer } from '../../../lib/api.ts';
import { resetCore } from '../core.ts';
import { appHref as hrefOf } from '../../router.ts';
import { readTeams } from './fleet.ts';
import { scopeQuery, homeExtra, readBlocks, decisionAction, problemsOf, drillItems, installPalette, stageItems, advisoryItems, acceptPlan, acceptConfirm, teamRows, unownedOf, listPage, drillNeighborhood, drillEntAttention, itemPk, paletteItem } from './home.ts';
import { palette } from '../../ui.svelte.ts';
import { dimOf } from './findings.ts';
import { scope } from '../../kit/scope.ts';

const ev = (i: number): NonNullable<FeedAnswer['events']>[number] => ({ at: `2026-11-22T09:${String(59 - (i % 60)).padStart(2, '0')}:00Z`, type: 'publish', text: `svc-${i} 1.0.${i} published`, entity: { key: `service:svc-${i}`, kind: 'service', href: `/fleet/services/svc-${i}` } as never, source: 'snapshot' });
const page = (from: number, n: number, next?: string): FeedAnswer => ({ meta: { asOf: '2026-11-22T09:40:00Z', completeness: 'partial' } as never, window: '24h', since: '2026-11-21T09:40:00Z', complete: false, counts: { publish: 250 }, events: Array.from({ length: n }, (_, i) => ev(from + i)), total: 250, hidden: 2, nextCursor: next });

// The palette loads databox.ts lazily on its first search. Under load, a first import can take longer than the fake
// timers these tests advance, so load it once up front: the palette's import then resolves from the module cache.
beforeAll(() => import('./databox.ts'));

describe('home data: the scope', () => {
  beforeEach(() => { resetCore(); scope.mine = []; location.hash = '#/feed'; vi.restoreAllMocks(); });

  it('asks the server for the scope of the address', () => {
    expect(scopeQuery()).toEqual({});
    scope.mine = [{ label: 'payments', key: 'team:payments' }, { label: 'ana', key: 'dri:ana' }];
    location.hash = '#/feed';
    expect(scopeQuery()).toEqual({});
    // chosen teams go out as owner keys, a key of the reader's own kept as it is
    location.hash = '#/?show=ana,orders,inst:eu';
    expect(scopeQuery()).toEqual({ scope: 'teams', teams: 'dri:ana,team:orders' });
    // the "me" is the reader's first team, never the API's me (only what names the person)
    location.hash = '#/';
    expect(scopeQuery()).toEqual({ scope: 'teams', teams: 'team:payments' });
    // the map lens shares ?show=; expected is no team
    location.hash = '#/?show=expected';
    expect(scopeQuery()).toEqual({ scope: 'teams', teams: 'team:payments' });
  });

  it('maps the API hrefs onto the dashboard scheme and leaves an entity with no page without a link', () => {
    expect(hrefOf('/fleet/owners/team-a')).toBe('#/teams/team-a');
    expect(hrefOf('/fleet/revisions/x')).toBe('#/');
    expect(hrefOf('/fleet/externals/stripe')).toBe('#/externals/stripe');
    expect(hrefOf(undefined)).toBe('');
  });
});

describe('home data: sections', () => {
  beforeEach(() => { resetCore(); scope.mine = []; location.hash = '#/'; vi.restoreAllMocks(); });

  it('answers null for every section a host does not serve, never zero', async () => {
    for (const k of ['deliveryInflight', 'stats', 'fleetFeed', 'fleetEntities', 'fleetClusters', 'fleetOverview'] as const) vi.spyOn(api, k).mockRejectedValue(new Error('404'));
    expect(await homeExtra('2026-11-22T09:40:00Z')).toEqual({ inflight: null, externals: null, teams: [], clusters: null, done: null, installations: null, sec: null });
  });
  it('reads an as-of time that does not parse as now, never throwing', async () => {
    for (const k of ['deliveryInflight', 'stats', 'fleetFeed', 'fleetEntities', 'fleetClusters', 'fleetOverview'] as const) vi.spyOn(api, k).mockRejectedValue(new Error('404'));
    await expect(homeExtra('<img src=x>2026-11-22')).resolves.toMatchObject({ teams: [] });
  });

  it('asks again for what is in flight on every read, as it moves without a new snapshot', async () => {
    const inf = vi.spyOn(api, 'deliveryInflight').mockResolvedValue({ moving: 1 } as never);
    const feed = vi.spyOn(api, 'fleetFeed').mockResolvedValue({ events: [] } as never);
    for (const k of ['stats', 'fleetEntities', 'fleetClusters'] as const) vi.spyOn(api, k).mockRejectedValue(new Error('404'));
    await homeExtra('2026-11-22T09:40:00Z');
    await homeExtra('2026-11-22T09:40:00Z');
    expect(inf).toHaveBeenCalledTimes(2);
    // Home draws no feed any more (#600 M16 phase 6): the Audit log holds it
    expect(feed).not.toHaveBeenCalled();
  });

  it('reads for the full-screen map only what it draws: no feed or audit, and Home reads no stats total at all', async () => {
    const asked = (['stats', 'fleetFeed', 'audit'] as const).map((k) => vi.spyOn(api, k).mockResolvedValue({} as never));
    for (const k of ['deliveryInflight', 'fleetEntities', 'fleetClusters', 'fleetOverview'] as const) vi.spyOn(api, k).mockRejectedValue(new Error('404'));
    const ex = await homeExtra('2026-11-22T09:40:00Z', true);
    for (const s of asked) expect(s).not.toHaveBeenCalled();
    expect(ex).toMatchObject({ done: null, externals: null });
  });

  it('counts Build\'s offerings and golden paths from the server\'s totals, with no offering detail read', async () => {
    location.hash = '#/?show=all';
    const detail = vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('not asked'));
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (q) => {
      const r = q as { kinds?: string[]; declaration?: string; template?: string };
      if (r.template === 'only') return { entities: [{}], total: 200, inferredTemplates: { items: [], total: 7, completeness: 'complete' } } as never;
      // 150 inferred, 40 of them accepted: past one page of 100, the server's tally is the count
      if (r.kinds?.[0] === 'offering' && r.declaration === 'inferred') return { entities: [{ inferredOffering: {} }], total: 150, aggregate: { acceptedOfferings: 40 } } as never;
      if (r.kinds?.[0] === 'offering') return { entities: [{}], total: 300 } as never;
      return { entities: [], total: 0 } as never;
    });
    for (const k of ['deliveryInflight', 'stats', 'fleetFeed', 'fleetClusters', 'fleetOverview', 'fleetStatus', 'deliveryEnvironments'] as const) vi.spyOn(api, k).mockRejectedValue(new Error('404'));
    const blocks = await readBlocks();
    expect(detail).not.toHaveBeenCalled();
    expect(blocks?.filter((b) => b.t === 'Offerings' || b.t === 'Golden paths')).toEqual([{ t: 'Offerings', built: 300, found: 110 }, { t: 'Golden paths', built: 200, found: 7 }]);
  });

  it('labels a decision by its operation type, never by how a change ended', () => {
    expect(decisionAction('delivery.pacto.trianalab.io/promote'), 'plain words, never confirm placement (cold test 2, M14)').toBe('Promote');
    expect(decisionAction('delivery.pacto.trianalab.io/trust')).toBe('Approve');
    expect(decisionAction('delivery.pacto.trianalab.io/autonomy-ramp')).toBe('Approve');
  });


  it('keys one problem per service and dimension, worst first in the drill', () => {
    const it = (category: string, severity: string, code: string) => ({ fixKey: `checks:orders:${dimOf(category)}`, category, severity, code, summary: code, label: 'orders', reason: '', entity: { key: 'service:orders', kind: 'service', label: 'orders', href: '' } }) as never;
    const items = [it('non-compliant', 'error', 'A'), it('non-compliant', 'warning', 'B'), it('health', 'info', 'C')];
    expect(problemsOf(items).map((p) => [p.pk, p.sev])).toEqual([['checks:orders:runtime', 'err']]);
    // the item names its service's owner (whatever entity it anchors to), so Message owner opens that team, never the
    // services that declare no owner
    expect(problemsOf([{ ...(items[0] as object), owner: 'payments', entity: { key: 'target:orders/prod', kind: 'target', label: 'orders', href: '' } } as never])[0].v.team).toBe('payments');
    expect(drillItems('checks:orders:runtime', items)?.items).toHaveLength(2);
    expect(drillItems('held:orders', items)).toBeNull();
    expect(drillItems('gap:orders', items)).toMatchObject({ svc: 'orders', dim: 'knowledge', label: 'Contract complete', items: [] });
  });

  // a service page's Dependencies fit mark (entity.ts keys lifecycle under deps) opens the lifecycle finding too, and a
  // target's finding belongs to its parent service
  it('opens a status strip dimension on every finding it folds, a target finding under its service', () => {
    const lc = { fixKey: 'checks:billing:lifecycle', category: 'lifecycle', severity: 'error', code: 'SUCCESSOR_OUT_OF_RANGE', summary: 's', label: 'billing uses pg', reason: '', service: 'billing', entity: { key: 'billing', kind: 'service', label: 'billing', href: '' } } as never;
    const tg = { fixKey: 'checks:billing:evidence', category: 'stale', severity: 'warning', code: 'STALE_EVIDENCE', summary: 's', label: 't', reason: '', entity: { key: 'c/prod/Deployment/billing', kind: 'target', label: 'prod / billing', parentService: 'billing', href: '' } } as never;
    expect(drillItems('checks:billing:deps', [lc])?.items).toEqual([lc]);
    expect(drillItems('checks:billing:runtime', [tg])?.items).toEqual([tg]);
    expect(drillItems('checks:billing:lifecycle', [lc, tg])?.items).toEqual([lc]);
  });

  // an external system or a source is no service: its drill is keyed by kind and key and reads its findings that way
  it('keys a finding on an entity that is no service by its kind and key', async () => {
    const ext = { fixKey: 'ent:external:ext%2Fstripe%3Aapi', category: 'unowned', severity: 'info', code: 'UNOWNED_EXTERNAL', summary: 's', label: 'stripe: 2 services use it', reason: '', entity: { key: 'ext/stripe:api', kind: 'external', label: 'stripe', href: '' } } as never;
    const svc = { fixKey: 'checks:stripe:owner', category: 'unowned', severity: 'info', code: 'UNOWNED_SERVICE', summary: 's', label: 'stripe', reason: '', service: 'stripe', entity: { key: 'stripe', kind: 'service', label: 'stripe', href: '' } } as never;
    expect(itemPk(ext)).toBe('ent:external:ext%2Fstripe%3Aapi');
    expect(itemPk(svc)).toBe('checks:stripe:owner');
    expect(drillItems(itemPk(ext), [ext, svc])).toMatchObject({ svc: 'stripe', items: [ext], ent: { kind: 'external', key: 'ext/stripe:api' } });
    expect(drillItems('ent:external:', [ext])).toBeNull();
    const spy = vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [] } as never);
    await drillEntAttention('external', 'ext/stripe:api');
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ kind: 'external', key: 'ext/stripe:api' }));
  });

  it('opens the bare range alias on the first dependency outside its range, and reads its callers by service key', async () => {
    const range = { fixKey: 'range:billing', category: 'out-of-range', severity: 'warning', code: 'DEPENDENCY_RANGE_UNSATISFIED', summary: 's', label: 'billing depends on ledger', service: 'billing', reason: '', entity: { key: 'billing', kind: 'service', label: 'billing', href: '' } } as never;
    expect(drillItems('range', [range])).toMatchObject({ svc: 'billing', dim: 'deps', items: [range] });
    expect(drillItems('range', [])).toBeNull();
    const spy = vi.spyOn(api, 'fleetNeighborhood').mockResolvedValue({ edges: [] } as never);
    await drillNeighborhood('billing');
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ kind: 'service', key: 'billing' }));
  });
});

describe('home data: the palette index', () => {
  beforeEach(() => { vi.restoreAllMocks(); vi.useFakeTimers(); vi.spyOn(api, 'fleetClusters').mockResolvedValue(null as never); vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [] } as never); palette.items = [{ k: 'Action', t: 'Approve', h: 'approve' }]; });

  it('searches the server once the typing pauses and groups the hits by kind, keeping the actions', async () => {
    const spy = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders', owner: 'shop' }, { key: 'owner:shop', kind: 'owner', label: 'shop', href: '/fleet/owners/shop' }] } as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [{ service: 'orders', environment: 'production', namespace: 'shop', stage: 'orders', cluster: 'eu', version: '1.2.0' }, { service: 'billing', environment: 'production', namespace: 'shop', stage: 'billing' }] } as never);
    vi.spyOn(api, 'fleetOverview').mockRejectedValue(new Error('404'));
    vi.spyOn(api, 'facts').mockRejectedValue(new Error('404')); // the advisories, unread
    vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('404')); // orders' data stores, unread
    // the Stage's freeze is the server step's (stageStateOf): not frozen, so Freeze is offered
    vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [{ service: 'orders', environment: 'production', namespace: 'shop', stage: 'orders', cluster: 'eu', frozen: false, paused: false }] } as never);
    installPalette(200);
    palette.query('o'); palette.query('or'); palette.query('ord');
    await vi.advanceTimersByTimeAsync(250);
    expect(spy.mock.calls.filter((c) => c[0]?.text && !c[0]?.kinds?.every((k) => k === 'offering')), 'one search, once the typing pauses').toEqual([[expect.objectContaining({ text: 'ord' })]]);
    // the palette's commands stay, the hits follow them
    expect(palette.items.filter((x) => x.k !== 'Action' && x.k !== 'Term' && x.k !== 'Setting').map((x) => [x.k, x.t, x.h])).toEqual([['Service', 'orders', '#/services/orders'], ['Team', 'shop', '#/teams/shop'], ['Stage', 'Stage orders production', '#/stages/orders/production'], ['Advisory', 'Advisories', '#/?show=all&lens=security']]);
    // and each service the search names brings its commands (cold test 1, B4/B5)
    expect(palette.items.filter((x) => x.k === 'Action').map((x) => x.h)).toEqual([...PAL_ACTIONS.map((x) => x.h), ...svcCommands('orders', true, { stage: true, frozen: false, env: 'production' }).map((x) => x.h)]);
    vi.useRealTimers();
  });
  it('waits for its search before it says anything is missing, and says a failed search as such (cold test 5 M9)', async () => {
    let answer!: (v: unknown) => void;
    vi.spyOn(api, 'fleetEntities').mockReturnValueOnce(new Promise((r) => { answer = r; }) as never).mockRejectedValueOnce(new Error('503'));
    vi.spyOn(api, 'deliveryEnvironments').mockRejectedValue(new Error('404'));
    vi.spyOn(api, 'fleetOverview').mockRejectedValue(new Error('404'));
    vi.spyOn(api, 'facts').mockRejectedValue(new Error('404')); // the advisories, unread
    installPalette(200);
    palette.query('orders');
    expect(palette.pending, 'loading from the first keystroke').toBe(true);
    await vi.advanceTimersByTimeAsync(250);
    expect(palette.pending, 'still loading while the search has not answered').toBe(true);
    answer({ entities: [] });
    await vi.advanceTimersByTimeAsync(10);
    expect([palette.pending, palette.failed]).toEqual([false, false]);
    palette.query('billing');
    await vi.advanceTimersByTimeAsync(250);
    expect([palette.pending, palette.failed], 'a search that failed is said as failed').toEqual([false, true]);
    vi.useRealTimers();
  });
});

describe('home data: the palette on a removed service\'s old page (cold test 4, C14)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetCore(); vi.useFakeTimers(); vi.spyOn(api, 'fleetClusters').mockResolvedValue(null as never); vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [] } as never); palette.items = []; });
  afterEach(() => { vi.useRealTimers(); location.hash = ''; });
  it('brings the commands of the service whose page is open only while that service exists', async () => {
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (p: Record<string, unknown> = {}) => ({ entities: p.name === 'orders' ? [{ key: 'service:orders', kind: 'service', label: 'orders' }] : [] }) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('404'));
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [] } as never);
    vi.spyOn(api, 'fleetOverview').mockRejectedValue(new Error('404'));
    vi.spyOn(api, 'facts').mockRejectedValue(new Error('404')); // the advisories, unread
    const cmds = async (hash: string) => { location.hash = hash; installPalette(10); palette.query('database'); await vi.advanceTimersByTimeAsync(50); return palette.items.filter((x) => x.k === 'Action' && / (orders|gone-svc)$/.test(x.t)).map((x) => x.t); };
    expect(await cmds('#/services/orders')).toContain('Add a database to orders');
    expect(await cmds('#/services/gone-svc'), 'a removed service offers no Change, Deliver or Add a database').toEqual([]);
  });
});

describe('home data: the palette\'s backup commands (cold test 2, B4)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetCore(); vi.useFakeTimers(); vi.spyOn(api, 'fleetClusters').mockResolvedValue(null as never); vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [] } as never); palette.items = []; });
  // subscriptions keeps a backed-up postgresql database; edge-gateway stores nothing
  const fleet = () => {
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (p: Record<string, unknown> = {}) => ({ entities:
      p.family === 'backup' ? [{ key: 'offering:backup', kind: 'offering', label: 'backup' }]
      : p.name ? [{ key: `service:${p.name}`, kind: 'service', label: p.name }]
      : p.text === 'postgresql' ? [{ key: 'offering:postgresql', kind: 'offering', label: 'postgresql', family: 'relational' }]
      : p.text === 'edge-gateway' ? [{ key: 'service:edge-gateway', kind: 'service', label: 'edge-gateway' }] : [] }) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (kind: string, key: string) => (kind === 'offering' ? { entity: { kind }, offering: { consumers: { total: 1, items: [{ consumer: { label: 'subscriptions' } }] } } }
      : kind === 'service' ? { entity: { kind }, service: { currentRevision: { key: `rev:${key}` } } }
      : { entity: { kind }, revision: { configurations: { items: key.includes('subscriptions') ? [{ name: 'database', ref: 'oci://r/postgresql:17@sha256:a' }] : [] } } }) as never);
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ policy: { configuration: 'nightly' }, restore: ['snapshot', 'pointInTime'], runs: [] } as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [] } as never);
    vi.spyOn(api, 'fleetOverview').mockRejectedValue(new Error('404'));
    vi.spyOn(api, 'facts').mockRejectedValue(new Error('404')); // the advisories, unread
    // the offering's users are served (pkg/facts offering.consumers)
    vi.spyOn(api, 'facts').mockImplementation(async (q: { keys?: string }) => ({ facts: (q.keys ?? '').split(',').map((key) => ({ key, total: key === 'offering.consumers' ? 1 : 0, known: true, rows: key === 'offering.consumers' ? ['subscriptions'] : [], unit: 'service', scope: {}, asOf: '' })) }) as never);
  };
  const search = async (q: string) => { installPalette(10); palette.query(q); await vi.advanceTimersByTimeAsync(50); return palette.items.filter((x) => /Restore|Backups|Add a backup/.test(x.t)).map((x) => [x.t, x.h]); };
  afterEach(() => vi.useRealTimers());

  it('lists the backed-up databases for a restore that names no service, each opening its restore', async () => {
    fleet();
    expect(await search('restore')).toEqual([['Restore the postgresql database of subscriptions', '#/services/subscriptions/data/database?op=restore'], ['Backups of the postgresql database of subscriptions', '#/services/subscriptions/data/database']]);
  });
  it('still lists them when restore only happens to find one service by its words (the backup service, whose summary says restore)', async () => {
    fleet();
    const real = vi.mocked(api.fleetEntities).getMockImplementation()!;
    vi.mocked(api.fleetEntities).mockImplementation(async (p: Record<string, unknown> = {}) => (p.text === 'restore' ? { entities: [{ key: 'service:backup', kind: 'service', label: 'backup' }] } : real(p as never)) as never);
    expect((await search('restore')).map(([t]) => t)).toContain('Restore the postgresql database of subscriptions');
  });
  it('offers no restore for a service that stores nothing', async () => {
    fleet();
    expect(await search('edge-gateway')).toEqual([]);
  });
  // cold test 5 C1: "restore <service>" finds the service's restore path, or says why there is none and offers Add data
  it('finds the restore of the service a restore search names', async () => {
    fleet();
    const real = vi.mocked(api.fleetEntities).getMockImplementation()!;
    vi.mocked(api.fleetEntities).mockImplementation(async (p: Record<string, unknown> = {}) => (p.text === 'subscriptions' ? { entities: [{ key: 'service:subscriptions', kind: 'service', label: 'subscriptions' }] } : real(p as never)) as never);
    expect((await search('restore subscriptions')).map(([t]) => t)).toContain('Restore the postgresql database of subscriptions');
  });
  it('says a service with no database needs one before it can restore, and offers Add data', async () => {
    fleet();
    installPalette(10); palette.query('restore edge-gateway');
    expect(palette.pending, 'cold test 5 M9: searching, so the palette says so instead of No match').toBe(true);
    await vi.advanceTimersByTimeAsync(50);
    const r = palette.items.filter((x) => x.t.startsWith('Restore edge-gateway'));
    expect(r.map((x) => [x.t, x.h])).toEqual([['Restore edge-gateway: add data first', '#/services/edge-gateway?edit=1&find=database']]);
    expect(palette.items.some((x) => x.kw?.startsWith('search:') && /approve/i.test(x.t)), 'never an unrelated approve').toBe(false);
    expect(palette.pending, 'done searching').toBe(false);
  });
});

describe('home data: the palette\'s Stage entries (#600 M15h)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetCore(); });
  const env = (service: string, environment: string, more = {}) => ({ service, environment, namespace: 'ns', stage: service, ...more });
  it('names each Stage once by its service and environment and opens its page', async () => {
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [env('payments-service', 'prod', { version: '1.2.0', cluster: 'eu' }), env('payments-service', 'prod', { cluster: 'us' }), env('pay/ments', 'staging'), { environment: 'lab', namespace: 'ns' }] } as never);
    const all = await stageItems('stage');
    // its line says what a Stage is in words (cold test 2, M14)
    expect(all.map((x) => [x.k, x.t, x.s, x.h])).toEqual([['Stage', 'Stage payments-service prod', 'payments-service as it runs in prod: 1.2.0 on eu', '#/stages/payments-service/prod'], ['Stage', 'Stage pay/ments staging', 'pay/ments as it runs in staging', '#/stages/pay%2Fments/staging']]);
  });
  it('keeps the Stages whose words match every typed word, at most 20, and none when the read fails', async () => {
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: Array.from({ length: 30 }, (_, i) => env(`svc-${i}`, i % 2 ? 'prod' : 'staging')) } as never);
    expect((await stageItems('svc-1 prod')).map((x) => x.t)).toEqual(['Stage svc-1 prod', 'Stage svc-11 prod', 'Stage svc-13 prod', 'Stage svc-15 prod', 'Stage svc-17 prod', 'Stage svc-19 prod']);
    expect(await stageItems('st')).toHaveLength(20);
    resetCore();
    vi.spyOn(api, 'deliveryEnvironments').mockRejectedValue(new Error('down'));
    expect(await stageItems('stage')).toEqual([]);
  });
  it('asks for the services each typed word names, so a Stage past the first page is found', async () => {
    resetCore();
    const spy = vi.spyOn(api, 'deliveryEnvironments').mockImplementation(async (q) => ({ environments: q?.q === 'payments-service' ? [env('payments-service', 'prod')] : [] }) as never);
    expect((await stageItems('Stage payments-service prod')).map((x) => x.t)).toEqual(['Stage payments-service prod']);
    expect(spy.mock.calls.map(([q]) => q)).toEqual([{ q: 'payments-service' }, { q: 'prod' }]);
  });
});

describe('home data: the palette finds an advisory by id or package (#600 M15l)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetCore(); });
  // the palette reads every served security.advisories row (pkg/facts advisoryRows), never the overview's first 100
  const rows = [new URLSearchParams({ id: 'CVE-2026-48213', package: 'jsonkit', severity: 'critical', services: '2' }).toString(), new URLSearchParams({ id: 'GHSA-abcd-1234-wxyz', package: 'yamlite', severity: 'high', services: '1' }).toString()];
  it('matches the open advisories by id and by package, and opens the page of a typed id no row names', async () => {
    vi.spyOn(api, 'facts').mockResolvedValue({ facts: [{ key: 'security.advisories', total: 2, known: true, rows, unit: 'advisory', scope: {}, asOf: '' }] } as never);
    expect((await advisoryItems('cve')).map((x) => [x.k, x.t, x.s, x.h])).toEqual([['Advisory', 'CVE-2026-48213', 'jsonkit · critical', '#/vulnerabilities/CVE-2026-48213']]);
    expect((await advisoryItems('yamlite')).map((x) => x.t)).toEqual(['GHSA-abcd-1234-wxyz']);
    expect((await advisoryItems('cve-2099-00001')).map((x) => [x.t, x.h])).toEqual([['CVE-2099-00001', '#/vulnerabilities/CVE-2099-00001']]);
    expect((await advisoryItems('CVE-2026-48213')).map((x) => x.t)).toEqual(['CVE-2026-48213']);
  });
  it('still opens a typed id when the advisories cannot be read', async () => {
    vi.spyOn(api, 'facts').mockRejectedValue(new Error('down'));
    expect((await advisoryItems('ghsa-ABCD-1234-wxyz')).map((x) => x.t)).toEqual(['GHSA-abcd-1234-wxyz', 'Advisories']);
    // the advisories Pacto cannot read are said unknown in one row, never an empty list (RC60)
    expect((await advisoryItems('jsonkit')).map((x) => [x.t, x.state])).toEqual([['Advisories', 'unknown']]);
  });
});

describe('home data: Accept range', () => {
  beforeEach(() => vi.restoreAllMocks());

  it('plans with the server, then signs the reviewed plan by its intent digest', async () => {
    vi.spyOn(api, 'fleetAccept').mockResolvedValue({ command: 'pacto accept orders', plan: { intentDigest: 'sha256:abc', service: 'orders', version: '1.2.0', subject: 's', whoMayAccept: 'the owner', ranges: [{ field: 'dependencies[0].compatibility', value: '^1.0', proposed: '^2.0' }] } } as never);
    const ex = vi.spyOn(api, 'fleetAcceptExecute').mockResolvedValue({ record: 'rec-1', state: 'signed' } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: {} } as never); // the service's page answers
    // the confirm asks the one permission answer of the team that owns the service
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ owner: 'team:checkout' }] } as never);
    const p = await acceptPlan('accept:range:orders');
    expect(p).toMatchObject({ signed: true, owner: 'checkout', plan: ['dependencies[0].compatibility: ^1.0 → ^2.0'] });
    expect(await acceptConfirm('accept:range:orders')).toEqual({ receipt: expect.stringMatching(/^Signed as .+\. The Audit log keeps the record\.$/) });
    expect(ex.mock.calls[0][0]).toEqual({ serviceKey: 'service:orders', intentDigest: 'sha256:abc', mode: 'sign' });
  });

  it('shows a refusal in words with the command that does it instead, never its code', async () => {
    vi.spyOn(api, 'fleetAccept').mockResolvedValue({ refusal: { code: 'AcceptNothingProposed', message: 'Nothing to accept', cli: 'pacto accept orders', command: 'pacto accept orders', mcp: 'pacto_accept' } } as never);
    // refused: the dialog offers no Accept button (refused disables it) and says why and what does it instead
    vi.spyOn(api, 'fleetEntities').mockRejectedValue(new Error('down')); // no owner read: asked of nobody named, never guessed
    expect(await acceptPlan('accept:range:orders')).toMatchObject({ owner: '', refused: 'Nothing to accept. Change what the cause names, then try again.', plan: ['Nothing is accepted: Pacto could not plan it.'] });
    vi.spyOn(api, 'fleetAccept').mockRejectedValue({ status: 500, message: 'down' } as never);
    expect((await acceptPlan('accept:range:orders'))?.refused).toContain('Down.');
    await expect(acceptConfirm('accept:range:other')).rejects.toThrow('open Accept range again');
    expect(await acceptPlan('approve:x')).toBeNull();
  });
});

describe('home data: the teams list and the List fold', () => {
  beforeEach(() => { resetCore(); scope.mine = []; location.hash = '#/?group=team'; vi.restoreAllMocks(); });
  const g = (key: string, kind: string, services: number, errors = 0, warnings = 0, subs?: { key: string; services: number }[]) => ({ key, kind, services, attention: { errors, warnings, worst: [] }, subs }) as never;

  it('ranks teams by errors from the map tallies and counts the unowned services', () => {
    const map = { groups: [g('a', 'team', 3, 0, 1), g('b', 'team', 5, 2), g('(unowned)', 'unowned', 4)] } as never;
    expect(teamRows(map, (c) => c).map((r) => [r.k, r.err])).toEqual([['b', 2], ['a', 0]]);
    expect(unownedOf(map)).toBe(4);
  });

  it('says unknown, never zero, for teams nested in a domain the map tallies only as a whole', () => {
    const map = { nested: true, groups: [g('pay', 'domain', 9, 3, 0, [{ key: 'checkout', services: 9 }])] } as never;
    expect(teamRows(map, (c) => c)).toEqual([{ key: 'checkout', k: 'checkout', n: 9, err: null, warn: null, dom: 'pay', worst: '' }]);
  });

  it('reads one page of services for the fine search with the text and the offset', async () => {
    const spy = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ total: 120, entities: [{ key: 'service:pay', kind: 'service', label: 'pay', href: '/fleet/services/pay', status: 'NonCompliant', owner: 'payments' }] } as never);
    const r = await listPage('pa', 2);
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], text: 'pa', offset: 50, limit: 50 }));
    expect(r).toEqual({ total: 120, rows: [{ name: 'pay', href: '#/services/pay', status: 'err', inferred: false, team: 'payments', domain: '' }] });
  });

  it('narrows the fine search to your team as viewScope, never as the target scope', async () => {
    const spy = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ total: 0, entities: [] } as never);
    scope.mine = [{ label: 'payments', key: 'team:payments' }];
    location.hash = '#/';
    await listPage('', 1);
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ viewScope: 'teams', teams: 'team:payments' }));
    expect(spy.mock.calls[0][0]).not.toHaveProperty('scope');
    scope.mine = [];
  });
});

describe('home data: the teams the Showing filter offers', () => {
  beforeEach(() => { resetCore(); vi.restoreAllMocks(); });

  it('offers the teams that own a service now, once each, and leaves out an owner only an older revision names (home-22)', async () => {
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [
      { key: 'team:payments-team', kind: 'owner', label: 'payments-team', href: '/fleet/owners/payments-team', services: 2 },
      { key: 'team:team/payments', kind: 'owner', label: 'team/payments', href: '/fleet/owners/team%2Fpayments' },
      { key: 'dri:payments-team', kind: 'owner', label: 'payments-team', href: '/fleet/owners/dri:payments-team', services: 1 },
    ] } as never);
    expect(await readTeams()).toEqual(['payments-team']);
  });
});

// cold test 2, B3: a published service nothing runs yet is found by search, marked not delivered yet
describe('paletteItem', () => {
  it('marks a service with no target as not delivered yet', () => {
    // the state rides beside the kind as its own chip, so the right column stays the kind (flow audit M5), in the words
    // the service's page uses
    expect(paletteItem({ kind: 'service', key: 'payments-notifier', label: 'payments-notifier', owner: 'payments' } as never)).toMatchObject({ s: 'payments', state: 'no target reports where it runs yet' });
    expect(paletteItem({ kind: 'service', key: 'a', label: 'a', owner: 'payments', targets: 2 } as never).s).toBe('payments');
    expect(paletteItem({ kind: 'service', key: 'a', label: 'a', owner: 'payments', targets: 2 } as never).state).toBeUndefined();
  });
});

// R11-12 (RC15): a service in two production environments brings the operations of both Stages, never only the first
describe('paletteStages (R11-12)', () => {
  const m = [{ environment: 'dev' }, { environment: 'prod-eu' }, { environment: 'prod-us' }];
  const t = { dev: 'dev', 'prod-eu': 'prod', 'prod-us': 'prod' };
  it('every production Stage, up to three', async () => {
    const { paletteStages } = await import('./home.ts');
    expect(paletteStages(m, t, '').map((x) => x.environment)).toEqual(['prod-eu', 'prod-us']);
    expect(paletteStages(m, t, 'production').map((x) => x.environment)).toEqual(['prod-eu', 'prod-us']);
    expect(paletteStages(m, t, 'dev').map((x) => x.environment)).toEqual(['dev']);
    expect(paletteStages(m, t, 'staging')).toEqual([]);
    expect(paletteStages([{ environment: 'a' }, { environment: 'b' }], {}, '').map((x) => x.environment)).toEqual(['a', 'b']);
  });
});
