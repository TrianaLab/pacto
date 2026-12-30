// Home on the server's answers (#600, phase M4): the tiles, the answer sentence and the rail read the fleet map and the
// attention list; a figure the server cannot answer says unknown, never zero or all clear.
import { servedAll } from '../../../test-served.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ViewHome from './ViewHome.svelte';
import { mapAnswer } from '../../../lib/fleetMap/testkit.ts';
import type { FleetMapAnswer, ProductAttentionList } from '../../../lib/api.ts';
import { route } from '../../router.ts';
import { scope } from '../../kit/scope.ts';
import type { HomeExtra } from '../../data/api/home.ts';
import { att, decisionsOf, readInput } from '../../data/attention.svelte.ts';
import { TAGLINE } from '../../kit/kit.ts';
import POSITIONING from '../../../lib/generated/positioning.json' with { type: 'json' };
import { dimOf } from '../../data/api/findings.ts';
import { api } from '../../../lib/api.ts';
import { resetCore } from '../../data/core.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';

// the queue beside the map draws the attention model; here the store holds what the test's answers say, and nothing
// reads it again behind the test's back
vi.mock('../../data/attention.svelte.ts', async (orig) => ({ ...(await orig<typeof import('../../data/attention.svelte.ts')>()), refreshAttention: vi.fn(async () => {}) }));
// the decisions the attention model's Decide part is seeded with, beside Home's own extra reads
type Extra = HomeExtra & { inflight?: { decisions: { name: string; title: string; service: string; mayDecide: boolean }[] } | null };
const seed = (a: ProductAttentionList, x: Extra) => {
  att.acted = [];
  att.input = servedAll({ agent: false, label: 'the payments team', findings: a.items ?? [], waits: [], drafts: [], ciGap: null,
    decisions: decisionsOf(x.inflight ? { decisions: x.inflight.decisions.map((d) => ({ namespace: 'pacto-delivery', name: d.name, service: d.service, stage: 'production', type: 'delivery.pacto.trianalab.io/promote', mayDecide: d.mayDecide, question: 'staging verified' })) as never } : null, null),
    known: { decide: !!x.inflight, fix: true } });
};

const none: Extra = { inflight: null, externals: null, teams: [] };
const full: Extra = {
  inflight: { decisions: [{ name: 'payments-promote-2', title: 'Promote payments 2.0.0 to production', service: 'payments', mayDecide: true }] },
  externals: { rows: [{ key: 'external:stripe', label: 'stripe', href: '#/externals/stripe', consumers: 4, owner: '', unclaimed: true }] },
  teams: ['payments'],
};

const meta = (completeness: string) => ({ schemaVersion: 'v1', snapshotId: 's1', asOf: '2026-11-22T09:40:00Z', completeness }) as never;
const attention = (over: Partial<ProductAttentionList> = {}): ProductAttentionList => ({ meta: meta('complete'), items: [], count: 0, total: 0, limit: 500, offset: 0, truncated: false, categories: [], severities: { errors: 0, warnings: 0, infos: 0, unknown: 0 }, ...over }) as ProductAttentionList;
// the fleet view reads the shared fleet store: here one on the test's answer
vi.mock('../../data/api/map.ts', async (orig) => { const m = await orig<typeof import('../../data/api/map.ts')>(); const { mapAnswer: a } = await import('../../../lib/fleetMap/testkit.ts'); return { ...m, fleetStore: new m.FleetMapStore({ map: async () => a(), nodes: async () => ({ nodes: [], edges: [], total: 0 }) as never }) }; });

describe('Home', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  const show = (map: FleetMapAnswer, att: ProductAttentionList, hash = '#/', extra = none) => {
    location.hash = hash;
    seed(att, extra);
    const r = route(hash);
    app = mount(ViewHome, { target: document.body, props: { map, attention: att, extra, route: (r as Extract<typeof r, { kind: 'area' }>).route } });
    flushSync();
  };
  // R10-05 (RC21): a drill explains its subject's own finding set (data/shell/drill.ts), read per subject in every
  // environment, never the page's list: the subject read answers the same items here, and the drill waits for it
  const showDrill = async (map: FleetMapAnswer, att0: ProductAttentionList, hash: string, extra = none) => {
    resetCore();
    vi.spyOn(api, 'fleetAttention').mockResolvedValue(att0 as never);
    vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('no detail') as never);
    show(map, att0, hash, extra);
    await vi.waitFor(() => { if (!document.querySelector('.drill .dcause')) throw new Error('the drill still reads'); });
    flushSync();
  };

  // one figure, one place (2026-12-29): the header links to Data sources, the home of how many did not answer, with no number
  it('says data sources did not answer in the watch strip, linked to Data sources with no number (cold test 3, M21)', async () => {
    const { frame } = await import('../../data/frame.svelte.ts');
    frame.sources = { current: 10, total: 12, down: 2 };
    try {
      serveFacts({ 'sources.down': { total: 2, known: true, rows: ['a', 'b'], unit: 'data source' } });
      show(mapAnswer('s1', {} as never), attention());
      await settle();
      const a = document.querySelector<HTMLAnchorElement>('[data-src-tally]')!;
      expect(a.textContent).toBe('Some data sources did not answer');
      expect(a.getAttribute('href')).toBe('#/sources');
    } finally { frame.sources = null; }
  });

  it('opens on the promise every entry point leads with, and the full-screen map leaves it out', () => {
    expect(TAGLINE).toBe(POSITIONING.tagline);
    show(mapAnswer('s1', {} as never), attention());
    // R5-39: Learn more ends the purpose line
    expect(document.querySelector('.purpose')?.firstChild?.textContent).toBe(TAGLINE);
    // the two doors every entry point offers (product review #706, section 2), linked to the published docs
    const doors = [...document.querySelectorAll<HTMLAnchorElement>('.purpose a[data-door]')];
    expect(doors.map((a) => [a.textContent, a.getAttribute('href')])).toEqual(POSITIONING.doors.map((d) => [d.label, d.url]));
    expect(document.querySelector('.purpose .learn')).not.toBeNull();
    unmount(app!);
    show(mapAnswer('s1', {} as never), attention(), '#/?full=1');
    expect(document.querySelector('.purpose')).toBeNull();
  });

  it('keeps the full-screen map to the map alone: no watch strip and no first-run state', async () => {
    serveFacts({ 'sources.down': { total: 2, known: true, rows: ['a', 'b'], unit: 'data source' }, 'services.declared': { total: 0, known: true, rows: [], unit: 'service' } });
    show(mapAnswer('s1', {} as never), attention(), '#/?full=1');
    await settle();
    expect(document.querySelector('[data-home-block="watch"], [data-home-block="first-run"]')).toBeNull();
  });

  it('r4 M1: paints before the lead, folds and closing line read, then fills them in', async () => {
    let done!: (x: HomeExtra) => void;
    const later = new Promise<HomeExtra>((r) => (done = r));
    location.hash = '#/'; seed(attention(), none);
    // the closing line is the served metric.breaking over the last day (RC13), read like every figure
    serveFacts({ 'metric.breaking': { total: 2, known: true, rows: ['a', 'b'], unit: 'breaking change' } });
    const r = route('#/');
    app = mount(ViewHome, { target: document.body, props: { map: mapAnswer('s1', {} as never), attention: attention(), extra: later, route: (r as Extract<typeof r, { kind: 'area' }>).route } });
    flushSync();
    expect(document.querySelector('h1')?.textContent).toBe('Home');
    expect(document.querySelector('#home-stopped')?.textContent, 'the closing line waits for its read').not.toMatch(/breaking/);
    done(full); await later; await settle();
    expect(document.querySelector('#home-stopped')?.textContent).toMatch(/stopped breaking changes before prod/); // its count is Metrics' (one figure, one place)
  });
  it('fills the tiles, the answer and the rail from the server', async () => {
    const svc = (total: number) => ({ total, known: true, rows: [], unit: 'service' });
    // services is the declared and inferred services in scope (RC12), the outside systems their own figure
    serveFacts({ services: svc(12), 'services.declared': svc(10), 'services.inferred': svc(2), 'services.external': svc(3), 'services.error': svc(1), 'services.warning': svc(2), 'sources.down': { total: 0, known: true, rows: [], unit: 'data source' }, match: { total: 0, known: true, rows: [], unit: 'percent', value: 87 }, complete: { total: 0, known: true, rows: [], unit: 'percent', value: 40 } });
    const items = [{ fixKey: 'checks:orders:runtime', severity: 'error', category: 'non-compliant', summary: 'runtime check fails', entity: { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' } }] as never;
    show(mapAnswer('s1', { match: { percent: 87, coverage: 60, completeness: 'complete', services: { matched: 8, expectedOnly: 1, observedOnly: 0, insufficient: 1 } } as never, totals: { services: 12, inferred: 2, externals: 3, groups: 2, folded: 0, ribbons: 0, targets: 0 }, knowledge: { contractCompleteness: { judged: 10, fullyDescribed: 4, unknown: 0, mostMissing: [{ section: 'configuration', count: 3 }, { section: 'readiness', count: 2 }] } } as never }), attention({ items, severities: { errors: 1, warnings: 2, infos: 0, unknown: 0 }, categories: [{ category: 'non-compliant', count: 3 }] }));
    await settle();
    // fleet size, match and completeness are Metrics' (one figure, one place): Home links there with no number, and the way back is Home
    expect(document.querySelectorAll('#tiles > .kf-r')).toHaveLength(0);
    const svcs = new URLSearchParams(document.querySelector('#tiles [data-kf-metrics] a')!.getAttribute('href')!.split('?')[1]);
    expect([svcs.get('from'), svcs.get('fl')]).toEqual(['#/', 'Home']);
    expect(document.querySelector('#tiles [data-kf-metrics]')?.textContent).not.toMatch(/\d/);
    expect(document.querySelector('#tiles .tile, #att-row'), 'no Problems figure: the to do list and the answer already count them').toBeNull();
    // the team's watch strip draws Home's own figures as FactFigs (one figure, one place)
    expect([...document.querySelectorAll('[data-home-block="watch"] [data-watch]')].map((x) => x.textContent?.trim())).toEqual(['1 service with an error', '2 services with a warning']);
    // the problems beside the drawing
    expect(document.querySelector('#me-queue .mq-t b')?.textContent).toBe('orders');
  });

  // one figure, one place: Home is the open findings' home, and every lens dresses its rail and folds from the first page of
  // the attention read, so every lens states the served total of what that page is the first part of (stress home-security)
  it('states the open findings the attention read pages on every lens and every Showing', async () => {
    for (const hash of ['#/', '#/?group=team', '#/?show=all', '#/?show=all&lens=security', '#/?show=all&lens=problems', '#/?show=all&lens=unowned', '#/?show=all&lens=inferred']) {
      serveFacts({ 'findings.open': { total: 1481, known: true, rows: [], unit: 'finding' } });
      show(mapAnswer(), attention({ total: 1481, truncated: true }), hash, { ...full, sec: { total: 0, critical: 0, services: 0, unknown: 0 } as never });
      await settle();
      expect(document.querySelector('[data-kf-findings] [data-fact="findings.open"]')?.textContent, hash).toBe('1,481 findings');
      unmount(app!); app = undefined; document.body.innerHTML = '';
    }
  });

  it('says unknown when nothing is observable and never all clear on a partial view', async () => {
    const pct = { total: 0, known: false, rows: [], unit: 'percent' };
    serveFacts({ match: pct, complete: pct });
    show(mapAnswer('s1', { match: undefined }), attention({ meta: meta('partial') }));
    await settle();
    expect(document.querySelector('[data-home-block="watch"]')?.textContent).not.toMatch(/All clear/);
    expect(document.querySelector('[data-watch="services.error"]')?.textContent).toMatch(/unknown/);
  });

  it('draws the full-screen map on #/?full=1 with its title and exit button', async () => {
    show(mapAnswer(), attention(), '#/?full=1');
    expect(document.querySelector('#title')?.textContent).toBe('Fleet map');
    await vi.waitFor(() => expect(document.querySelector('#map-fs')?.textContent).toBe('← Exit full screen'));
    expect(document.body.classList.contains('fs')).toBe(true);
  });

  it('leads with the headline, the to do list and the key figures above the drawing, and closes on one line', async () => {
    // the headline is the served todo.view of the scope (pkg/facts: Decide + Fix + Review), as GET /api/facts answers it
    // the External systems fold lists a page of the served services.external rows, dressed by the externals read
    serveFacts({ 'metric.breaking': { total: 2, known: true, rows: ['a', 'b'], unit: 'breaking change' }, 'todo.view': { total: 1, known: true, rows: ['pacto-delivery/payments-promote-2'], unit: 'to-do' }, 'services.external': { total: 1, known: true, rows: ['external:stripe'], unit: 'outside system' } });
    show(mapAnswer(), attention(), '#/', full);
    const h2 = () => [...document.querySelectorAll('main h2, h2')].map((h) => h.textContent);
    // #706 4.1: Home is the promise, the map, To decide and one next action; no platform blocks strip or pillars
    await vi.waitFor(() => expect(h2()[0]).toEqual('To do'));
    // one total on the page: the headline; no Now strip, no second count, no stats strip
    await settle();
    expect(document.querySelector('#home-lead')?.textContent).toBe('1 thing to do for the payments team.');
    for (const gone of ['#home-now', '#me-bar', '.meline', '#summary', '.wins']) expect(document.querySelector(gone), gone).toBeNull();
    expect(document.querySelector('#me-queue a[href="#/delivery/decisions/pacto-delivery/payments-promote-2"]'), 'the address names the namespace too (cold test 4 C2)').not.toBeNull();
    // the rail links to the decision page, where Approve is (flow audit C2, D7)
    expect(document.querySelector('#me-queue .mq-acts [data-mq-review]')?.getAttribute('href')).toBe('#/delivery/decisions/pacto-delivery/payments-promote-2');
    expect(document.querySelector('.home-grid > #mapwrap > .fv-rail > #tiles + #me-queue'), 'the key figures top the to do rail (feedback 6)').not.toBeNull();
    expect(document.querySelector('#mapwrap > .fv-rail + .fv-main .graph'), 'the drawing beside the rail').not.toBeNull();
    expect(document.querySelector('#ov-ext .cdot.unc bdi')?.textContent).toBe('stripe');
    expect(document.querySelector('#home-stopped')?.textContent).toBe('Last 24 h: Pacto stopped breaking changes before prod. Open Delivery');
  });

  it('draws the controls over the drawing, never above the to do list (home-11)', () => {
    show(mapAnswer(), attention(), '#/?show=payments', full);
    expect(document.querySelector('#mapwrap > .fv-rail > #me-queue')).not.toBeNull();
    expect(document.querySelector('#mapwrap .fv-main > .bar #seg-group')).not.toBeNull();
    expect(document.querySelector('#mapwrap ~ .bar, .page > .bar')).toBeNull();
  });

  it('keeps the team scope when the map lens moves to Expected (home-07)', () => {
    show(mapAnswer(), attention(), '#/?show=payments', full);
    (document.querySelector('#seg-lens [data-v="expected"]') as HTMLButtonElement).click();
    expect(location.hash).toMatch(/show=payments/);
    expect(location.hash).toMatch(/layer=expected/);
  });

  it('says unknown when delivery, the feed and the run records do not answer', async () => {
    serveFacts({});
    show(mapAnswer(), attention(), '#/', none);
    await settle();
    expect(document.querySelector('#me-queue')?.textContent).toMatch(/the decisions are unknown/);
    expect(document.querySelector('#home-stopped')?.textContent).toMatch(/what it stopped before prod is unknown/);
  });

  it('counts the repositories that publish contracts and lists each with its CI and last plan, or says unknown (Data sources > Repositories)', async () => {
    const { api } = await import('../../../lib/api.ts');
    const { vi } = await import('vitest');
    const { resetCore } = await import('../../data/core.ts');
    const SrcRepos = (await import('../ops/SrcRepos.svelte')).default;
    resetCore();
    // the adoption gap is the served todo.repositories, never the list's own count
    serveFacts({ 'todo.repositories': { total: 1, known: true, rows: ['github.com/o/b'], unit: 'repository' } });
    const tally = { attested: 1, inferred: 1, byCaller: { old: 1, workflow: 0, none: 1, unknown: 0 }, byPlan: { blocked: 1, clear: 0, none: 1, unknown: 0, unverified: 0 } };
    const row = (label: string, caller: string, state: string) => ({ kind: 'repository', key: label, label, href: '', repositoryFacts: { caller, plan: { state }, servicesTotal: 2, owners: ['team:payments'], services: [], provenance: 'attested', callerReason: '' } });
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ total: 2, entities: [row('github.com/o/a', 'old', 'blocked'), row('github.com/o/b', 'none', 'none')], aggregate: { repositories: tally }, meta: meta('complete') } as never);
    let r = mount(SrcRepos, { target: document.body, props: { hash: '#/sources/repositories' } });
    await settle();
    const f = document.querySelector('#src-repos')!;
    expect(f.textContent).toMatch(/2 repositories: 0 run Pacto in CI from their own workflow, 1 use the retired pacto-actions, no CI run for 1 repository with a pacto.yaml/);
    expect([...f.querySelectorAll('.plist a')].map((a) => a.getAttribute('href'))).toEqual(['#/repositories/github.com/o/a', '#/repositories/github.com/o/b']);
    expect(f.querySelector('.plist li:nth-child(2)')?.textContent).toMatch(/No CI run.*2 services · payments/);
    unmount(r); document.body.innerHTML = ''; resetCore();
    vi.spyOn(api, 'fleetEntities').mockRejectedValue(new Error('down'));
    r = mount(SrcRepos, { target: document.body, props: { hash: '#/sources/repositories' } });
    await new Promise((ok) => setTimeout(ok, 0)); flushSync();
    expect(document.querySelector('#src-repos')?.textContent).toMatch(/Pacto could not read the repositories/);
    unmount(r); document.body.innerHTML = '';
    vi.restoreAllMocks();
  });

  it('ranks the groups under the map by attention', () => {
    show(mapAnswer(), attention(), '#/', full);
    expect(document.querySelector('#ml-h')?.textContent).toMatch(/^Domains by attention/);
  });

  it('opens the drill on ?drill= with the finding as its cause', async () => {
    const items = [{ fixKey: 'checks:orders:runtime', severity: 'error', category: 'non-compliant', code: 'PORT_NOT_DECLARED', summary: 'runtime check fails', reason: 'port 8080 is not declared', entity: { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' } }] as never;
    await showDrill(mapAnswer(), attention({ items }), '#/?drill=checks%3Aorders%3Aruntime&dp=fleet%2Csvc%2Cfinding', full);
    expect(document.querySelector('.drill .dq')?.textContent).toBe('Why does orders have an error on Runtime conforms?');
    expect(document.querySelector('.drill .dcause .dc-why')?.textContent).toBe('Port 8080 is not declared.');
    expect(document.querySelector('.drill .dcause .dc-code')?.textContent).toBe('Port not declared'); // R5-22: the code reads in words; the raw form is behind Code
  });

  // #600 M15o: the drill answers on open. The service level opens the worst finding's cause in words beside the drawing,
  // with its next step and command, its fix and Agent prompt; the code is secondary; the drill is a panel, full screen on request
  it('opens on the worst finding with its cause, next step and actions expanded, no click needed', async () => {
    const ent = { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' };
    const items = [
      { fixKey: 'checks:orders:lifecycle', severity: 'warning', category: 'lifecycle', code: 'DEPENDENCY_SERVICE_DEPRECATED', label: 'orders uses pg', summary: 'Uses a deprecated provider', reason: 'pg@16.1.0 is deprecated since 2026-11-01', service: 'orders', entity: ent },
      { fixKey: 'checks:orders:lifecycle', severity: 'error', category: 'lifecycle', code: 'SUCCESSOR_OUT_OF_RANGE', label: 'orders uses postgresql', summary: "Its range excludes the provider's successor", reason: 'orders accepts postgresql ^16.0.0, which excludes its successor 17.0.0', nextStep: "Widen the range in the contract of orders to accept 17.0.0", nextAction: { verb: 'edit-contract', cli: 'pacto ci' }, service: 'orders', entity: ent, provider: { key: 'service:postgresql', kind: 'service', label: 'postgresql', href: '' }, successor: '17.0.0', accepts: '^16.0.0', fixRange: '^16.0.0 || ^17.0.0' },
    ] as never;
    await showDrill(mapAnswer(), attention({ items }), '#/?drill=checks%3Aorders%3Alifecycle', full);
    const c = document.querySelector('.drill .dcause')!;
    expect(c.querySelector('.dc-why')?.textContent).toBe('orders accepts postgresql ^16.0.0, which excludes its successor 17.0.0.');
    expect(c.querySelector('.dc-next')?.textContent).toBe("Next step: Widen the range in the contract of orders to accept 17.0.0 (Ask an agent carries the command).");
    // Fix opens the change on the exact contract line; the owner the drawer names is the service's
    expect(c.querySelector('.dc-acts [data-fix]')?.textContent, 'cold test 17 C3: it says what it fixes').toBe('Fix the range of postgresql');
    expect(c.querySelector('.dc-keeps')?.textContent).toBe('Not keeping a release waiting');
    expect(c.querySelector('.dc-acts .apb')).not.toBeNull();
    // the failing nodes name the cause in words; the code is their second line
    const labels = [...document.querySelectorAll('.drill .focusd .fn-l')].map((t) => t.textContent?.replace(/\s+/g, ' '));
    expect(labels).toContain("Its range excludes the provider's successor");
    expect(labels).not.toContain('SUCCESSOR_OUT_OF_RANGE');
    expect(document.querySelector('.drill')?.classList.contains('full')).toBe(false);
    (document.querySelector('.drill [aria-pressed]') as HTMLButtonElement).click(); flushSync();
    expect(document.querySelector('.drill')?.classList.contains('full')).toBe(true);
  });

  // B1: the dashboard never offers a Fix it cannot carry out. A finding with no contract line Pacto changes from here (an
  // unresolved dependency) has no Fix; the Agent prompt stays
  it('offers no Fix for a finding the dashboard cannot change, only the Agent prompt', async () => {
    const { itemPk } = await import('../../data/api/home.ts');
    const ent = { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' };
    const it = { fixKey: 'checks:orders:deps', severity: 'error', category: 'unresolved', code: 'UNRESOLVED_DEPENDENCY', label: 'orders uses ledger', summary: 'declared dependency is unresolved', reason: 'the declared dependency ledger is not resolved in the fleet', nextStep: 'Publish ledger, or fix the reference in the contract of orders', service: 'orders', entity: ent };
    await showDrill(mapAnswer(), attention({ items: [it] as never }), `#/?drill=${encodeURIComponent(itemPk(it as never))}`, full);
    const c = document.querySelector('.drill .dcause')!;
    expect(c.querySelector('.dc-acts [data-fix]')).toBeNull();
    expect(c.querySelector('.dc-acts .apb')).not.toBeNull();
  });

  it('opens the finding the Why? names (?dk=), not the worst one (cold test minor 2)', async () => {
    const { findingKey } = await import('../../data/api/findings.ts');
    const ent = { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' };
    const items = [
      { fixKey: 'range:orders', severity: 'error', category: 'out-of-range', code: 'DEPENDENCY_RANGE_UNSATISFIED', label: 'orders uses worker', summary: 'Dependency version is outside the accepted range', reason: 'orders accepts worker ^2.0.0', provider: { label: 'worker' }, service: 'orders', entity: ent },
      { fixKey: 'range:orders', severity: 'warning', category: 'out-of-range', code: 'UNRESOLVED_DEPENDENCY', label: 'orders uses certificate', summary: 'Declared dependency is unresolved', reason: 'the declared dependency certificate is not resolved', provider: { label: 'certificate' }, service: 'orders', entity: ent },
    ] as never;
    await showDrill(mapAnswer(), attention({ items }), `#/?drill=checks%3Aorders%3Adeps&dk=${encodeURIComponent(findingKey((items as unknown[])[1] as never))}`, full);
    expect(document.querySelector('.drill .dcause .dc-why')?.textContent).toBe('The declared dependency certificate is not resolved.');
  });

  // every finding family the server sends opens explained: built from the category list of the API
  it('opens every finding family of the catalog with its cause and next step expanded', async () => {
    const { default: spec } = await import('../../../lib/generated/openapi.json');
    const { itemPk } = await import('../../data/api/home.ts');
    const { CATEGORIES } = await import('./cause.ts');
    const cats = (spec as { components: { schemas: { ProductAttentionItem: { properties: { category: { enum: string[] } } } } } }).components.schemas.ProductAttentionItem.properties.category.enum;
    expect(cats.filter((c) => !CATEGORIES.includes(c))).toEqual([]);
    for (const category of cats) {
      const it = { fixKey: category === 'out-of-range' ? 'range:svc-a' : `checks:svc-a:${dimOf(category)}`, severity: 'error', category, code: 'CODE_' + category, label: 'svc-a uses p', summary: `summary of ${category}`, reason: `the reason of ${category}`, nextStep: `do ${category}`, service: 'svc-a', entity: { key: 'service:svc-a', kind: 'service', label: 'svc-a', href: '' } };
      await showDrill(mapAnswer(), attention({ items: [it] as never }), `#/?drill=${encodeURIComponent(itemPk(it as never))}`, full);
      const c = document.querySelector('.drill .dcause');
      expect(c?.querySelector('.dc-why')?.textContent, category).toBe(`The reason of ${category}.`);
      // R5-15: a target's drift names no step of its own: it opens its conformance checks, each with its own fix
      expect(c?.querySelector('.dc-next')?.textContent, category).toMatch(category === 'non-compliant' ? /^Next step: Open the conformance checks that fail on svc-a/ : new RegExp(`^Next step: do ${category}`));
      unmount(app!); app = undefined; document.body.innerHTML = '';
    }
  });

  it('says it cannot read a drill key it does not know', () => {
    show(mapAnswer(), attention(), '#/?drill=nonsense', full);
    expect(document.querySelector('.drill .dq')?.textContent).toBe('Pacto cannot read this drill');
  });

  it('makes the page behind an open drill inert and frees it when the drill closes', async () => {
    const { ui } = await import('../../ui.svelte.ts');
    show(mapAnswer(), attention(), '#/?drill=nonsense', full);
    expect(ui.drill).toBe(true);
    expect(document.querySelector('#drill-root')?.parentElement).toBe(document.body);
    unmount(app!); app = undefined;
    expect(ui.drill).toBe(false);
  });

  it('suggests two teams that share a label without a duplicate-key error, and says when nothing matches', async () => {
    const { api } = await import('../../../lib/api.ts');
    const { vi } = await import('vitest');
    const spy = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ total: 2, entities: [{ key: 'owner:team:partner', kind: 'owner', label: 'partner', href: '' }, { key: 'owner:partner', kind: 'owner', label: 'partner', href: '' }] } as never);
    show(mapAnswer(), attention(), '#/', full);
    const q = document.querySelector('#q') as HTMLInputElement;
    q.value = 'pa'; q.dispatchEvent(new Event('input', { bubbles: true }));
    await new Promise((r) => setTimeout(r, 250)); flushSync();
    expect(document.querySelectorAll('#q-list [role=option]').length).toBe(2);
    spy.mockResolvedValue({ total: 0, entities: [] } as never);
    q.value = 'zzzq'; q.dispatchEvent(new Event('input', { bubbles: true }));
    await new Promise((r) => setTimeout(r, 250)); flushSync();
    expect(document.querySelector('[data-nomatch]')?.textContent).toMatch(/^No service, team or domain on the map matches/);
    vi.restoreAllMocks();
  });

  it('the security lens lists the services that carry an open advisory, the unowned lens the services with no owner', async () => {
    // the fold lists a page of the lens's served population: security.carriers, findings.unowned (kit/FactList)
    serveFacts({ 'security.carriers': { total: 1, known: true, rows: ['orders'], unit: 'service' }, 'findings.unowned': { total: 1, known: true, rows: ['service:ledger UNOWNED no owner'], unit: 'finding' } });
    const items = [{ fixKey: 'checks:orders:runtime', severity: 'error', category: 'non-compliant', summary: 'fails 2 checks', service: 'orders', entity: { key: 'service:orders', kind: 'service', label: 'orders', href: '', owner: 'team:shop' } }, { fixKey: 'checks:ledger:health', severity: 'warning', category: 'health', summary: 'is unhealthy', service: 'ledger', entity: { key: 'service:ledger', kind: 'service', label: 'ledger', href: '' } }] as never;
    const sec = { advisories: [], total: 1, critical: 0, services: 2, unknown: 0, carriers: ['orders'], exceptions: [] };
    const rows = () => [...document.querySelectorAll('#ov-needs li.prob-row .pt a')].map((a) => a.textContent);
    show(mapAnswer(), attention({ items }), '#/?show=all&lens=security', { ...full, sec });
    await settle();
    expect(rows()).toEqual(['orders']);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show(mapAnswer(), attention({ items }), '#/?show=all&lens=unowned', { ...full, sec });
    await settle();
    expect(rows()).toEqual(['ledger']);
  });
  it('offers Accept range only where the server proposes ranges to accept', async () => {
    serveFacts({ 'services.problem': { total: 2, known: true, rows: ['orders', 'hooks'], unit: 'service' } });
    const it0 = (service: string, verb: string) => ({ fixKey: `range:${service}`, severity: 'warning', category: 'out-of-range', summary: 'calls ledger outside its range', service, nextAction: { verb, cli: 'pacto ci' }, entity: { key: `service:${service}`, kind: 'service', label: service, href: '', owner: 'team:shop' } });
    show(mapAnswer(), attention({ items: [it0('orders', 'accept'), it0('hooks', 'edit-contract')] as never }), '#/?show=all', full);
    await settle();
    expect([...document.querySelectorAll('#ov-needs [data-act]')].map((b) => b.getAttribute('data-act'))).toEqual(['accept:range:orders']);
  });
  it('suggests services, teams and domains from the server as you type in Find', async () => {
    const { api } = await import('../../../lib/api.ts');
    const { vi } = await import('vitest');
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ total: 2, entities: [{ key: 'domain:commerce', kind: 'domain', label: 'commerce', href: '', services: 4 }, { key: 'service:orders', kind: 'service', label: 'orders', href: '', domain: 'commerce' }] } as never);
    show(mapAnswer(), attention(), '#/', full);
    const q = document.querySelector('#q') as HTMLInputElement;
    q.value = 'comm'; q.dispatchEvent(new Event('input', { bubbles: true }));
    await new Promise((r) => setTimeout(r, 250)); flushSync();
    expect([...document.querySelectorAll('#q-list [role=option] .nm')].map((x) => x.textContent)).toEqual(['commerce', 'orders']);
    q.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    expect(location.hash).toBe('#/?group=domain&domain=commerce');
    vi.restoreAllMocks();
  });
  it('Both stays pressed under ?show=all, whose click keeps the scope (R7-01)', () => {
    const items = [{ fixKey: 'range:orders', severity: 'warning', category: 'out-of-range', summary: 'calls ledger outside its range', service: 'orders', entity: { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' } }] as never;
    show(mapAnswer(), attention({ items }), '#/?show=all&lens=security', full);
    // the security lens lists only the services whose running revision carries an open advisory: none read is none
    expect(document.querySelectorAll('#ov-needs li.prob-row').length).toBe(0);
    const both = document.querySelector('#seg-lens [data-v="both"]') as HTMLButtonElement;
    // R7-01 (RC32): the Show row draws what contracts declare and what runs; the scope is no part of it, so Both stays
    // pressed under ?show=all and a click keeps the scope
    expect(both.getAttribute('aria-pressed')).toBe('true');
    both.click();
    expect(location.hash).toBe('#/?show=all&lens=security');
    expect([...document.querySelectorAll('#modebar a')].map((a) => a.textContent)).toContain('Leave the Security lens');
  });

  it('lists the repositories with a contract but no CI run under Review in the queue', async () => {
    const { api } = await import('../../../lib/api.ts');
    const { resetCore } = await import('../../data/core.ts');
    resetCore(); scope.mine = [{ label: 'payments', key: 'team:payments' }];
    try {
      const ents = vi.spyOn(api, 'fleetEntities');
      // R11 item 18: the gap is the served todo.repositories for the team, never a raw noCi entity read; the served Review
      // (todo.review) lists it as its review:ci row, as pkg/facts todoReview does
      const facts = vi.spyOn(api, 'facts').mockImplementation(async (q: { keys?: string }) => ({ facts: (q.keys ?? '').split(',').map((key) => ({ key, total: key === 'todo.repositories' || key === 'todo.review' ? 1 : 0, known: true, rows: key === 'todo.repositories' ? ['github.com/o/b'] : key === 'todo.review' ? ['review:ci'] : [], unit: 'repository', scope: {}, asOf: '' })) }) as never);
      const i = await readInput({ scope: 'teams', teams: 'team:payments' }, 'the payments team');
      expect(facts).toHaveBeenCalledWith(expect.objectContaining({ keys: expect.stringContaining('todo.repositories'), team: 'team:payments' }));
      expect(ents).not.toHaveBeenCalledWith(expect.objectContaining({ noCi: true }));
      show(mapAnswer(), attention(), '#/', full);
      att.input = i; flushSync();
      const r = document.querySelector('#me-queue #mq-review')?.closest('section');
      expect(r?.querySelector('.mq-t')?.textContent).toBe('Add the CI step to 1 repository with a contract');
      expect(r?.querySelector('a.mq-main')?.getAttribute('href'), 'R8-09: the one repository it names').toBe('#/repositories/github.com/o/b');
    } finally { scope.mine = []; resetCore(); vi.restoreAllMocks(); }
  });

  it('reads one service\'s findings for its own page and never the scope\'s CI gap (flow audit C6)', async () => {
    const { api } = await import('../../../lib/api.ts');
    const { resetCore } = await import('../../data/core.ts');
    resetCore();
    try {
      const facts = vi.spyOn(api, 'facts');
      const att = vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [], total: 0 } as never);
      const i = await readInput({ scope: 'teams', teams: 'team:payments' }, 'the payments team', 'service:payments-service');
      expect(att).toHaveBeenCalledWith({ service: 'service:payments-service', limit: 500 });
      expect(facts).not.toHaveBeenCalledWith(expect.objectContaining({ keys: expect.stringContaining('todo.repositories') }));
      expect(i.ciGap).toBeNull();
    } finally { resetCore(); vi.restoreAllMocks(); }
  });

  it('folds what the signed-in person did today under the queue', () => {
    scope.mine = [{ label: 'payments', key: 'team:payments' }];
    try {
      show(mapAnswer(), attention(), '#/', { ...full, done: [{ t: 'requested payments', at: '2026-11-22T08:10:00Z' }] });
      expect(document.querySelector('#me-queue .mq-done > summary')?.textContent).toBe('Done today');
    } finally { scope.mine = []; }
  });

  // D12 (#706 4.1): the persona sets the default scope and the watched facts, never the layout: Home draws the same blocks
  // for any reader's teams, with or without ?show= (a property over generated team sets)
  it('draws the same blocks for every persona and scope', async () => {
    const blocks = () => [...document.querySelectorAll('[data-home-block]')].map((x) => x.getAttribute('data-home-block'));
    const svc = (total: number) => ({ total, known: true, rows: [], unit: 'service' });
    const POOL = ['platform', 'payments', 'orders', 'a'.repeat(200)];
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
    vi.spyOn(api, 'door').mockResolvedValue([] as never);
    // each fleet state (past its first run, empty, small) draws one block list, the same for every persona and scope
    const want: Record<number, string[]> = { 40: ['watch', 'map'], 0: ['watch', 'first-run', 'map'], 2: ['watch', 'first-run', 'map'] };
    for (const declared of [40, 0, 2]) {
      let seen: string | null = null;
      for (let i = 0; i < 24; i++) {
        const teams = POOL.filter((_, j) => (i >> j) & 1);
        for (const hash of ['#/', '#/?show=all', '#/?show=orders']) {
          serveFacts({ 'services.declared': svc(declared) });
          scope.mine = teams.map((t) => ({ label: t, key: t }));
          show(mapAnswer(), attention(), hash, full);
          await settle();
          const b = JSON.stringify(blocks());
          expect(b, `${declared} declared, ${teams.join(',')} ${hash}`).toBe(seen ?? b);
          seen = b;
          unmount(app!); app = undefined; document.body.innerHTML = '';
        }
      }
      expect(JSON.parse(seen!), `${declared} declared`).toEqual(want[declared]);
    }
    scope.mine = [];
    vi.restoreAllMocks();
  });

  it('watches the platform facts for a member of team platform, as links to their homes with no number', async () => {
    serveFacts({ 'sources.down': { total: 0, known: true, rows: [], unit: 'data source' }, 'drafts.review': { total: 3, known: true, rows: ['a', 'b', 'c'], unit: 'draft' }, 'offerings.notAvailable': { total: 0, known: true, rows: [], unit: 'offering' }, 'services.declared': { total: 40, known: true, rows: [], unit: 'service' } });
    scope.mine = [{ label: 'platform', key: 'team:platform' }];
    try {
      show(mapAnswer(), attention(), '#/', full);
      await settle();
      const w = [...document.querySelectorAll<HTMLAnchorElement>('[data-home-block="watch"] a')].map((a) => [a.textContent, a.getAttribute('href')]);
      expect(w).toEqual([['Drafts to review', '#/build']]);
      expect(document.querySelector('[data-home-block="watch"]')?.textContent).not.toMatch(/\d/);
    } finally { scope.mine = []; }
  });

  // spec 5.2: an empty or small fleet draws the first-run state: the registry's steps and the three starting points, each with
  // its estimate and its one command, under the spending budget; its first step is the one primary while nothing waits
  it('draws the first-run steps and the starting points for an empty fleet, with one primary next action', async () => {
    resetCore();
    serveFacts({ 'services.declared': { total: 0, known: true, rows: [], unit: 'service' } });
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'settings', name: 'pacto', values: { budget: { monthly: 20 } } }] } as never);
    const est = (monthly: number, unknown?: string[]) => ({ currency: 'USD', monthly, ...(unknown ? { unknown } : {}) });
    vi.spyOn(api, 'door').mockResolvedValue([
      { where: 'laptop', budget: 20, currency: 'USD', doors: [{ start: 'laptop', estimate: est(0), primary: 'pacto init my-service --from http-postgres --owner my-team' }] },
      { where: 'free-cloud', budget: 20, currency: 'USD', doors: [{ start: 'free-cloud', target: 'oracle', estimate: est(0), primary: 'pacto bootstrap oracle --plan plan.json' }] },
      { where: 'credits', budget: 20, currency: 'USD', doors: [{ start: 'credits', estimate: est(0, ['the managed cluster']), primary: 'pacto export helm -o pacto-installation' }] },
    ] as never);
    show(mapAnswer(), attention(), '#/', none);
    await settle(); await settle();
    const fr = document.querySelector('[data-home-block="first-run"]')!;
    expect(fr.querySelector('[data-fr-step="Set a spending budget"] [data-fr-budget]')).not.toBeNull();
    expect([...fr.querySelectorAll('[data-fr-step]')].map((x) => x.getAttribute('data-fr-step'))).toEqual(['Create a service', 'Add Pacto to CI', 'Invite a teammate', 'Set a spending budget']);
    expect([...fr.querySelectorAll('[data-fr-door]')].map((x) => x.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'Laptop pacto init my-service --from http-postgres --owner my-team 0 USD/month', 'Free cloud pacto bootstrap oracle --plan plan.json 0 USD/month', 'Credits pacto export helm -o pacto-installation cost unknown']);
    expect(fr.querySelector('[data-fr-budget]')?.textContent).toBe('20 USD/month');
    expect(document.querySelectorAll('#v-overview .btn.primary, body > .page .btn.primary, [data-home-block] .btn.primary').length, 'one primary next action').toBe(1);
    expect(fr.querySelector('.btn.primary')?.getAttribute('href')).toBe('#/build/service');
    vi.restoreAllMocks();
  });

  // rule 5: past its first run, a fleet with nothing to decide, fix or review still has one next action, the registry's
  // home: next step; the first-run state's steps are links then, never a second primary
  it('offers the one next step when nothing waits past the first run', async () => {
    resetCore();
    serveFacts({ 'services.declared': { total: 40, known: true, rows: [], unit: 'service' } });
    show(mapAnswer(), attention(), '#/', none);
    await settle(); await settle();
    const n = document.querySelector<HTMLAnchorElement>('[data-home-next] a.btn.primary');
    expect(n?.getAttribute('href')).toBe('#/changes');
    expect(n?.textContent).toBe('See which services a change breaks');
    expect(document.querySelectorAll('.page .btn.primary').length, 'one primary next action').toBe(1);
    expect(document.querySelector('[data-home-block="first-run"]')).toBeNull();
  });

  it('names the starting points by the glossary labels', async () => {
    const { startLabel } = await import('../../data/shell/home.ts');
    expect(['laptop', 'free-cloud', 'credits', 'moon'].map(startLabel)).toEqual(['Laptop', 'Free cloud', 'Credits', 'moon']);
  });

  it('reads the starting points as unknown when the door read fails, never as none', async () => {
    resetCore();
    serveFacts({ 'services.declared': { total: 1, known: true, rows: [], unit: 'service' } });
    vi.spyOn(api, 'blockList').mockRejectedValue(new Error('500'));
    vi.spyOn(api, 'door').mockRejectedValue(new Error('404'));
    show(mapAnswer(), attention(), '#/', none);
    await settle(); await settle();
    expect(document.querySelector('[data-fr-doors-unknown]')).not.toBeNull();
    expect(document.querySelector('[data-fr-budget]')?.textContent, 'a failed settings read is unknown, never not set').toBe('unknown');
    vi.restoreAllMocks();
  });
});
