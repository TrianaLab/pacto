import { describe, it, expect, beforeEach, vi } from 'vitest';

const entities = vi.fn();
const detail = vi.fn();
const audit = vi.fn();
const providers = vi.fn();
const doc = vi.fn();
// the offering facts the server answers (pkg/facts offering.*), by key and object
let served: Record<string, { total: number; rows?: string[]; known?: boolean }> = {};
const facts = async (q: { keys?: string; object?: string }) => ({ facts: (q.keys ?? '').split(',').map((key) => { const f = served[`${key}|${q.object ?? ''}`] ?? served[key]; return { key, total: f?.total ?? 0, known: f ? f.known ?? true : false, rows: f?.rows ?? [], unit: '', scope: {}, asOf: '' }; }) });
vi.mock('../../../lib/api.ts', () => ({ api: { fleetEntities: (p: unknown) => entities(p), fleetEntityDetail: (k: string, key: string) => detail(k, key), audit: (q: unknown) => audit(q), fleetProviders: () => providers(), fleetRevisionDocument: (k: string, path: string) => doc(k, path), fleetCost: () => Promise.resolve({ by: 'offering', window: '30d', items: [], sources: [], meta: {} }), facts: (q: never) => facts(q) } }));
const { shapeOf, sigWord, offOf, teamOf, catalog, offeringPage, auditOf, withEntries, factsOf, withFacts, catalogWithFacts, requestablePage, worksIn, worksInText, familyOf } = await import('./offerings.ts');
const { resetCore, forget } = await import('../core.ts');

const meta = (completeness = 'complete') => ({ asOf: '2026-11-30T09:40:00Z', completeness, limitations: [] });
const list = (rows: unknown[], extra: Record<string, unknown> = {}) => ({ meta: meta(), entities: rows, total: rows.length, truncated: false, ...extra });
const pg = { kind: 'offering', key: 'postgresql', label: 'postgresql', owner: 'two owners', consumers: 8, hiddenConsumers: 2, lifecycle: 'deprecated' };
const param = (p: Record<string, unknown>) => ({ configuration: 'c', required: true, sensitive: false, tier: 'contract', ...p });
const provider = { service: { label: 'postgresql' }, version: '17.0.0', publisher: 'ci@acme', digest: 'sha256:ab', snippet: { yaml: 'configurations: []\n', ref: 'oci://r/postgresql' }, parameters: [param({ path: 'size', type: 'string', enum: ['small', 'large'], default: 'small' })] };

describe('an ownership conflict', () => {
  it('keeps the fleet label out of the owner and names each team that claims the offering', () => {
    const o = offOf({ kind: 'offering', key: 'postgresql', label: 'postgresql', owner: '2 owners claim it', ownerClaims: ['data', 'platform'] } as never);
    expect([o.owner, o.owners, o.pub]).toEqual([undefined, ['data', 'platform'], '']);
    expect(teamOf(o)).toBe('teams data and platform');
    expect(teamOf(offOf({ kind: 'offering', key: 'cache', label: 'cache', owner: 'data' } as never))).toBe('team data');
  });
});

describe('the catalog read', () => {
  beforeEach(() => { resetCore(); served = {}; for (const f of [entities, detail, audit, providers, doc]) f.mockReset(); });

  it('turns closed parameters into what a consumer may set, never into fixed parts', () => {
    const ps = [
      param({ path: 'size', type: 'string', enum: ['small', 'large'], default: 'small' }),
      param({ path: 'ha', type: 'boolean', tier: 'tunable' }),
      param({ path: 'storageGi', type: 'integer', minimum: 10, maximum: 1000 }),
      param({ path: 'note', type: 'string' }),
    ];
    const sh = shapeOf(ps as never);
    // each parameter keeps its schema field: the request form checks values against it
    expect(sh.tune.map((t) => t.p)).toEqual(ps);
    expect({ ...sh, tune: sh.tune.map(({ p: _p, ...t }) => t) }).toEqual({ fixed: [], tune: [
      { k: 'size', kind: 'enum', vals: ['small', 'large'], def: 'small' },
      { k: 'ha', kind: 'enum', vals: ['true', 'false'], def: undefined },
      { k: 'storageGi', kind: 'range', range: [10, 1000], def: undefined },
      { k: 'note', kind: 'any', type: 'string', def: undefined },
    ] });
  });

  it('takes the request form\'s consume entries from the offering detail, since a list row carries yaml only', async () => {
    const entries = { configurations: [{ name: 'postgresql', ref: 'oci://r/postgresql:17.0.1', required: true }] };
    detail.mockResolvedValue({ entity: { kind: 'offering' }, offering: { providers: { items: [{ consume: { ref: 'oci://other', entries: {} } }, { consume: { ref: 'oci://r/postgresql', entries } }] } } });
    const o = { key: 'postgresql', snippet: { yaml: 'y', ref: 'oci://r/postgresql', digest: 'd' } } as never;
    expect((await withEntries(o))?.snippet?.entries).toEqual(entries);
    expect(detail).toHaveBeenCalledWith('offering', 'postgresql');
    // a failed read keeps the offering as it was
    detail.mockRejectedValue(new Error('x'));
    expect(await withEntries(o)).toBe(o);
  });

  it('says signed only for a verified signature', () => {
    expect([sigWord('verified'), sigWord('unsigned'), sigWord('not-checked'), sigWord()]).toEqual(['signature verified', 'unsigned', 'signature not checked', 'unknown: Pacto could not check the signature']);
  });

  it('merges declared, consumable and inferred offerings and the golden paths, keeping provenance apart', async () => {
    entities.mockImplementation(async (p: Record<string, unknown>) => {
      if (p.template) return list([{ kind: 'service', key: 'http-service', label: 'http-service', owner: 'platform', created: 1, signature: 'not-checked' }], {
        inferredTemplates: { completeness: 'complete', total: 1, items: [{ name: 'springboot', entity: 'template:default/springboot', from: 'Backstage (b.example)', url: 'https://b.example/t', acceptable: true, provenance: 'inferred', source: 'bs' }] },
      });
      if (p.consumable) return list([{ ...pg, consumable: { providers: [provider], providersTotal: 1, providersTruncated: false } }]);
      if (p.declaration) return list([
        { kind: 'service', key: 'k/xbucket', label: 'xbucket', inferredOffering: { offering: 'xbucket', producer: 'crossplane', from: 'CompositeResourceDefinition xbuckets.acme.io', classes: ['small'] } },
        { kind: 'service', key: 'k/objectstore', label: 'objectstore', inferredOffering: { offering: 'objectstore', producer: 'crossplane', acceptedAs: { key: 'objectstore' } } },
      ]);
      return list([pg, { kind: 'offering', key: 'redis', label: 'redis', owner: 'infra' }]);
    });
    const use = (label: string, status: string) => ({ consumer: { key: label, label, status } });
    detail.mockImplementation(async (_k: string, key: string) => (key === 'postgresql' ? { entity: { kind: 'offering' }, offering: { consumers: { items: [use('a', 'Compliant'), use('a', 'Compliant'), use('b', 'NonCompliant')] }, availability: { byEnvironment: [{ environment: 'staging', state: 'available' }, { environment: 'production', state: 'degraded' }, { environment: 'dev', state: 'unknown' }, { environment: '', state: 'available' }] } } } : Promise.reject(new Error('404'))));
    // its users and where it runs are served (pkg/facts offering.consumers, .runsIn, .uncertain)
    served = { 'offering.consumers|postgresql': { total: 2 }, 'offering.runsIn|postgresql': { total: 2, rows: ['staging', 'production'] }, 'offering.uncertain|postgresql': { total: 2 } };
    const c = await catalog();
    // the catalog reads no detail: a page asks for the facts of the cards it draws
    expect(detail).not.toHaveBeenCalled();
    const f = await factsOf(['postgresql', 'redis']);
    await factsOf(['postgresql']);
    expect(detail).toHaveBeenCalledTimes(2); // each offering's detail once per snapshot
    const [pgF, redis] = [withFacts(c.offerings[0], f.get('postgresql')), withFacts(c.offerings[1], f.get('redis'))];
    // where each is available: environments whose state is available or degraded; an unread detail stays unknown
    expect(pgF.envs).toEqual(['staging', 'production']);
    expect(pgF.envsPartial).toBe(true); // dev is unknown, and so is the unlabelled environment
    expect(redis.envs).toBeUndefined();
    expect(c.offerings.map((o) => [o.n, o.prov, o.requestable, o.pub])).toEqual([['postgresql', 'declared', true, 'ci@acme'], ['redis', 'declared', false, 'infra'], ['xbucket', 'inferred', false, 'crossplane']]);
    expect(c.offerings[0]).toMatchObject({ v: '17.0.0', src: 'provided by postgresql', consumers: 8, hidden: 2, life: 'deprecated', snippet: { yaml: 'configurations: []\n', ref: 'oci://r/postgresql', digest: 'sha256:ab' } });
    expect(c.offerings[2]).toMatchObject({ xrd: true, src: 'xbuckets.acme.io', _muted: true, tune: [{ k: 'class', kind: 'enum', vals: ['small'] }] });
    expect(c.inferredOff).toBe(1); // the accepted one is listed once, as declared
    expect(c.golden.map((g) => [g.n, g.prov])).toEqual([['http-service', 'declared'], ['springboot', 'inferred']]);
    expect(c.partial).toBe(false);
  });

  it('Used by is the served count (offering.consumers), every consumer once over every page, never the page\'s fold', async () => {
    const use = (label: string) => ({ consumer: { key: label, label, status: 'Compliant' } });
    detail.mockImplementation(async () => ({ entity: { kind: 'offering' }, offering: { consumers: { total: 40, items: [use('a'), use('b')] }, availability: { byEnvironment: [] } } }));
    served = { 'offering.consumers|pg-paged': { total: 40 } };
    expect((await factsOf(['pg-paged'])).get('pg-paged')?.total).toBe(40);
  });

  it('says where an offering works in one wording, its bindings first and then where it was seen available', () => {
    const row = (adapters: { environment?: string; conformance?: { state: string } }[]) => offOf({ kind: 'offering', key: 'cache', label: 'cache', implementation: { interface: { name: 'cache' }, adapters } } as never);
    // round 3 W06: an adapter whose conformance Pacto cannot read is said as unknown, never as proven
    expect(worksInText(row([{}, { environment: 'prod' }])), 'a default adapter serves every environment').toBe('Works in every environment, its conformance unknown');
    const ok = { conformance: { state: 'conformant' } };
    expect(worksInText(row([{ ...ok }, { environment: 'prod', ...ok }]))).toBe('Works in every environment');
    expect(worksInText(row([{ environment: 'test', ...ok }, { environment: 'prod', ...ok }, { environment: 'prod', ...ok }]))).toBe('Works in test · prod');
    // observed and conformant are two facts: a failed test where resources run says both (postgresql in test)
    expect(worksIn({ envs: ['test'], bound: { every: true, envs: ['test'], failing: ['test'], unknown: [''] } })).toBe('every environment except test (resources still run there), where its adapter failed its conformance test; elsewhere its conformance is unknown');
    // each environment once, however many adapters report it
    expect(worksIn({ envs: ['test'], bound: { every: true, envs: ['test'], failing: ['test', 'test', 'prod'] } })).toBe('every environment except test (resources still run there) · prod, where its adapter failed its conformance test');
    expect(worksIn({ envs: ['prod'], envsPartial: true })).toBe('prod; elsewhere unknown');
    expect(worksIn({ envs: [], envsPartial: false })).toBe('no environment yet');
    // U06: a binding that failed its conformance test is no environment it works in
    expect(worksIn({ bound: { every: true, envs: ['test'], failing: ['test'] } }), 'where resources run is unread: said unknown, never none').toBe('every environment except test (whether resources still run there is unknown), where its adapter failed its conformance test');
    expect(worksIn({ bound: { every: true, envs: [], failing: [''] } })).toMatch(/^no environment proven/);
    expect(worksIn({ bound: { every: false, envs: ['test', 'prod'], failing: ['test'] } })).toBe('prod; test failed its conformance test, and whether resources still run there is unknown');
    expect(worksIn({ envs: [], bound: { every: false, envs: ['test', 'prod'], failing: ['test'] } })).toBe('prod; test failed its conformance test');
    expect(worksInText({}), 'nothing read is unknown, never none').toBe('Where it works is unknown');
    expect(worksInText({ envs: [], envsPartial: true }), 'read and empty is what Pacto sees, never unknown').toBe('Pacto sees it working in no environment yet');
  });

  it('pages only the offerings you can request, every consumable row read once, so the count and the pager agree', async () => {
    const row = (k: string, category = 'database') => ({ kind: 'offering', key: k, label: k, owner: 'infra', category, consumable: { providers: [provider], providersTotal: 1, providersTruncated: false } });
    entities.mockImplementation(async (p: Record<string, unknown>) => {
      if (!p.consumable) return list([]);
      return p.offset ? list([row('o500', 'cache')], { total: 501 }) : list(Array.from({ length: 500 }, (_, i) => row(`o${i}`)), { total: 501 });
    });
    const one = await requestablePage(1);
    expect([one.offerings.length, one.offerings.every((o) => o.requestable)]).toEqual([100, true]);
    expect((await requestablePage(6)).offerings.map((o) => o.n)).toEqual(['o500']);
    expect(await requestablePage(1, 'cache')).toMatchObject({ offerings: [{ n: 'o500' }] });
    expect(entities.mock.calls.filter(([p]) => (p as { consumable?: boolean }).consumable)).toEqual([[expect.objectContaining({ limit: 500 })], [expect.objectContaining({ limit: 500, offset: 500 })]]);
  });

  // the catalog's rows are looked up, never listed (the cards and folds page the served facts): they are read whole, so no
  // offering past a first page is missed and no read is a page whose total a label would owe (stress offerings at x1000)
  it('reads the declared catalog whole, in the server\'s largest pages', async () => {
    const row = (k: string) => ({ kind: 'offering', key: k, label: k, owner: 'infra' });
    entities.mockImplementation(async (p: Record<string, unknown>) => {
      if (p.template || p.declaration || p.consumable) return list([]);
      return p.offset ? list([row('o500')], { total: 501 }) : list(Array.from({ length: 500 }, (_, i) => row(`o${i}`)), { total: 501 });
    });
    const c = await catalog();
    expect([c.offerings.length, c.offTotal, c.partial]).toEqual([501, 501, false]);
    expect(entities.mock.calls.filter(([p]) => !(p as Record<string, unknown>).template && !(p as Record<string, unknown>).declaration && !(p as Record<string, unknown>).consumable)).toEqual([[expect.objectContaining({ limit: 500 })], [expect.objectContaining({ limit: 500, offset: 500 })]]);
  });

  it('reads every offering\'s facts only when the catalog\'s one page holds them all', async () => {
    const use = { consumer: { key: 'a', label: 'a', status: 'Compliant' } };
    detail.mockResolvedValue({ entity: { kind: 'offering' }, offering: { consumers: { items: [use] }, availability: { byEnvironment: [{ environment: 'prod', state: 'available' }] } } });
    served = { 'offering.consumers': { total: 1 }, 'offering.runsIn': { total: 1, rows: ['prod'] } };
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template || p.declaration || p.consumable ? list([]) : list([pg])));
    expect((await catalogWithFacts()).offerings[0]).toMatchObject({ envs: ['prod'] });
    resetCore(); detail.mockClear();
    // past one page: no detail read, so a page reads only the facts of the cards it draws
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template || p.declaration || p.consumable ? list([]) : list([pg], { total: 311 })));
    expect((await catalogWithFacts()).offerings[0].envs).toBeUndefined();
    expect(detail).not.toHaveBeenCalled();
  });

  it('merges a partial refresh into the catalog it knew, so golden paths never vanish after a publish (cold test 1 B9)', async () => {
    const gp = (key: string) => ({ kind: 'service', key, label: key, owner: 'platform', created: 1 });
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template ? list([gp('http-service'), gp('queue-worker')]) : p.declaration || p.consumable ? list([]) : list([pg])));
    expect((await catalog()).golden.map((g) => g.n)).toEqual(['http-service', 'queue-worker']);
    // the refresh right after a publish: a partial answer that names no golden path, then one that fails outright
    forget();
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template ? { ...list([]), meta: meta('partial') } : p.declaration || p.consumable ? list([]) : list([pg])));
    let c = await catalog();
    expect([c.partial, c.golden.map((g) => g.n), c.gpTotal]).toEqual([true, ['http-service', 'queue-worker'], 2]);
    forget();
    entities.mockImplementation(async (p: Record<string, unknown>) => { if (p.template) throw new Error('engine busy'); return p.declaration || p.consumable ? list([]) : list([pg]); });
    c = await catalog();
    expect([c.partial, c.golden.map((g) => g.n), c.offerings.map((o) => o.n)]).toEqual([true, ['http-service', 'queue-worker'], ['postgresql']]);
    // an answer that lists some replaces them, partial or not: a golden path a person removed leaves
    forget();
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template ? { ...list([gp('queue-worker')]), meta: meta('partial') } : p.declaration || p.consumable ? list([]) : list([pg])));
    expect((await catalog()).golden.map((g) => g.n)).toEqual(['queue-worker']);
    forget();
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template ? list([gp('http-service')]) : p.declaration || p.consumable ? list([]) : list([pg])));
    expect((await catalog()).golden.map((g) => g.n)).toEqual(['http-service']);
  });

  it('marks the catalog partial when a list is partial or a read fails: a missing item is then unknown', async () => {
    entities.mockImplementation(async (p: Record<string, unknown>) => {
      if (p.consumable) throw new Error('forbidden');
      return { ...list([]), meta: meta(p.template ? 'partial' : 'complete') };
    });
    expect((await catalog()).partial).toBe(true);
  });

  it('reads an offering page: its declared detail, the engine that provisions it and its own Audit log', async () => {
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.template || p.declaration || p.consumable ? list([]) : list([pg])));
    detail.mockResolvedValue({ entity: { kind: 'offering', key: 'postgresql' }, offering: { consumers: { items: [], total: 0 } } });
    audit.mockResolvedValue({ events: [], total: 0 });
    providers.mockResolvedValue({ providers: [{ name: 'Crossplane', cluster: 'production', status: 'available', provenance: 'inferred', usedFor: ['provisioning engine; profile platform offers it'] }, { name: 'Flux', status: 'available', usedFor: ['service-grouping'] }] });
    const pgPage = await offeringPage('postgresql');
    expect(detail).toHaveBeenCalledWith('offering', 'postgresql');
    expect(audit).toHaveBeenCalledWith({ object: ['postgresql'], limit: 50 });
    expect(pgPage?.engines).toEqual([{ name: 'Crossplane' }]);
    expect(await offeringPage('nope')).toBeNull();
  });

  it('says the Audit log is unknown when Pacto could not read it, never empty', async () => {
    audit.mockRejectedValue(new Error('down'));
    expect(await auditOf(['postgresql'])).toBeNull();
    expect(await auditOf([])).toBeNull();
  });

  it('shows an inferred offering the record Pacto read it from, as the server serves it', async () => {
    entities.mockImplementation(async (p: Record<string, unknown>) => (p.declaration ? list([{ kind: 'service', key: 'k/xbucket', label: 'xbucket', inferredOffering: { offering: 'xbucket', producer: 'crossplane', from: 'CompositeResourceDefinition xbuckets.acme.io' } }]) : list([])));
    detail.mockResolvedValue({ entity: { kind: 'service', key: 'k/xbucket' }, service: { currentRevision: { key: 'k/xbucket@sha256:1' } } });
    doc.mockResolvedValue({ document: { content: 'service:\n  offering: xbucket\n' } });
    audit.mockResolvedValue({ events: [], total: 0 });
    providers.mockResolvedValue({ providers: [] });
    const x = await offeringPage('xbucket');
    expect(detail).toHaveBeenCalledWith('service', 'k/xbucket');
    expect(doc).toHaveBeenCalledWith('k/xbucket@sha256:1', 'pacto.yaml');
    expect(x).toMatchObject({ d: null, record: 'service:\n  offering: xbucket\n', o: { prov: 'inferred' } });
  });
});


describe('familyOf', () => {
  beforeEach(() => { resetCore(); entities.mockReset(); });
  it('reads the family of the offering that name names, by that name, and "" when none is read', async () => {
    entities.mockResolvedValueOnce({ entities: [{ label: 'postgresql-ha', family: 'relational' }, { label: 'postgresql', family: 'relational' }], total: 2 });
    expect(await familyOf('postgresql')).toBe('relational');
    expect(entities).toHaveBeenCalledWith({ kinds: ['offering'], text: 'postgresql', limit: 50 });
    entities.mockRejectedValueOnce(new Error('down'));
    expect(await familyOf('cache')).toBe('');
    // cold test 13 B6: the service page's selector asks strictly, so a failed read is never "not data"
    entities.mockRejectedValueOnce(new Error('down'));
    await expect(familyOf('bucket', true)).rejects.toThrow('down');
  });
});

// cold test 12 C13: a request's steps follow delivery, and its facts are the ones its kind produces
describe('the request steps', () => {
  it('reads the server\'s claim phase first: a requested claim waits at Approved on every read of this page (rule 7 oneword)', async () => {
    const { requestAt, REQUEST_STATES } = await import('./offerings.ts');
    for (const draft of [false, true]) for (const published of [false, true]) for (const undelivered of [false, true]) for (const uses of [false, true])
      expect(REQUEST_STATES[requestAt(draft, published, { uses, claim: 'requested', provisioning: [], owner: '' } as never, undelivered)], `draft ${draft}, published ${published}, uses ${uses}`).toBe('Approved');
  });
  it('waits at Approved while the published version runs nowhere, and creates only once delivered', async () => {
    const { requestAt, REQUEST_STATES } = await import('./offerings.ts');
    const st = { uses: true, provisioning: [], owner: '' };
    expect(REQUEST_STATES[requestAt(false, true, st, true)]).toBe('Approved');
    expect(REQUEST_STATES[requestAt(false, true, st, false)]).toBe('Creating');
    expect(REQUEST_STATES[requestAt(false, true, { ...st, provisioning: [{ phase: 'Provisioning' }] } as never, true)]).toBe('Creating');
    // a Ready resource of an earlier version never makes an undelivered version's request Ready (unified audit round 1, U06)
    expect(REQUEST_STATES[requestAt(false, true, { ...st, provisioning: [{ phase: 'Ready' }] } as never, true)]).toBe('Creating');
    expect(REQUEST_STATES[requestAt(false, true, { ...st, provisioning: [{ phase: 'Ready' }] } as never, false)]).toBe('Ready');
    expect(REQUEST_STATES[requestAt(true, false, { ...st, uses: false }, true)]).toBe('Requested');
  });
  it('lists no connection Secret for a kind that produces none', async () => {
    const { producesSecret } = await import('./offerings.ts');
    expect([producesSecret('backup'), producesSecret('route'), producesSecret('relational')]).toEqual([false, false, true]);
  });
});

describe('a use or need field in a form', () => {
  it('is a served slot: the name a use\'s service must serve, the offering a need names, never a schema keyword', async () => {
    const { slotsOf } = await import('./offerings.ts');
    const p = (x: object) => ({ configuration: 'provisioning', path: 'x', tier: 'contract', ...x }) as never;
    expect(slotsOf([{ k: 'backend', kind: 'any', p: p({ service: 'otlp' }) }, { k: 'bucket', kind: 'any', p: p({ dependency: 'bucket' }) }, { k: 'plain', kind: 'any' }]))
      .toEqual([{ path: 'backend', kind: 'use', serves: 'otlp' }, { path: 'bucket', kind: 'need', offering: 'bucket' }]);
  });
});

// unified audit round 1, U06 (RC06): a request reads Ready only for a delivered version, for every provisioning shape
import { requestAt as ra } from './offerings.ts';
import { describe as d6, it as i6, expect as e6 } from 'vitest';
d6('a request for an undelivered version', () => {
  for (const phases of [['Ready'], ['Ready', 'Pending'], [], ['Failed']]) {
    i6(`with resources ${phases.join(',') || 'none'}`, () => {
      const st = { uses: true, provisioning: phases.map((phase) => ({ phase, environment: 'test' })), owner: 'team platform' } as never;
      e6(ra(false, true, st, true)).not.toBe(3);
      e6(ra(false, true, st, false)).toBe(phases.includes('Ready') ? 3 : 2);
    });
  }
});

// W19 (RC49): "your services" is the reader's own team on every surface: My requests and an offering's "yours" read the team
// Home's badge counts (kit/scope.ts ownTeam), never only the services that name the person, which left My requests empty
import { scope as scopeState } from '../../kit/scopeState.svelte.ts';
import { ownTeam } from '../../kit/scope.ts';
describe('myServices reads the reader\'s own team', () => {
  beforeEach(() => { resetCore(); entities.mockReset(); });
  it('asks the team ownTeam names, and the person only with no team', async () => {
    const { myServices } = await import('./offerings.ts');
    entities.mockResolvedValue(list([{ kind: 'service', key: 'service:pay', label: 'pay' }]));
    scopeState.mine = [{ label: 'payments', key: 'team:payments' }];
    expect([...(await myServices())!]).toEqual(['pay']);
    expect(entities).toHaveBeenLastCalledWith(expect.objectContaining({ viewScope: 'teams', teams: ownTeam() }));
    expect(ownTeam()).toBe('team:payments');
    scopeState.mine = [];
    await myServices();
    expect(entities).toHaveBeenLastCalledWith(expect.objectContaining({ viewScope: 'me' }));
  });
});

// R4-05 (RC06): where an offering runs is served (pkg/facts offering.runsIn, .uncertain, .unplaced: TestPageFigures)

// R5-13 (RC60): a request's status read that failed throws (the page says could not load, Try again); only an answer that
// names no such offering is not found
describe('a request status read', () => {
  beforeEach(() => { resetCore(); for (const f of [entities, detail, audit, providers, doc]) f.mockReset(); });
  it('fails as a failure, never as not found', async () => {
    const { requestStatus } = await import('./offerings.ts');
    entities.mockRejectedValue(new Error('down'));
    await expect(requestStatus('cache', 'orders')).rejects.toThrow('down');
    resetCore();
    entities.mockResolvedValue(list([]));
    expect(await requestStatus('cache', 'orders')).toBeNull();
  });
  // rule 7 at scale 1000: the offering's consumer preview is bounded, so a service past its first page read as not using it
  it("reads the service's own uses, never the offering's bounded consumer preview", async () => {
    const { requestStatus } = await import('./offerings.ts');
    entities.mockImplementation((q: { kinds: string[] }) => Promise.resolve(list(q.kinds[0] === 'service' ? [{ kind: 'service', key: 'service:orders', label: 'orders' }] : [{ kind: 'offering', key: 'offering:cache', label: 'cache' }])));
    const prov = [{ environment: 'prod', phase: 'Requested' }];
    detail.mockImplementation((k: string) => Promise.resolve(k === 'service'
      ? { entity: { kind: 'service', key: 'service:orders', label: 'orders' }, service: { consumedOfferings: { items: [{ offering: 'cache', consumer: { label: 'orders' }, provisioning: prov }, { offering: 'queue', consumer: { label: 'orders' } }] } } }
      : { entity: { kind: 'offering', key: 'offering:cache', label: 'cache' }, offering: { consumers: { items: [], truncated: true } } }));
    const st = await requestStatus('cache', 'orders');
    expect(st?.uses).toBe(true);
    expect(st?.provisioning).toEqual(prov);
  });
});

// R11-04 (RC06): Works in names each environment once, in the platform map's name
import { knowPlatform } from '../envName.svelte.ts';
describe('Works in (R11-04)', () => {
  it('never repeats an environment, and names it as the platform map does', () => {
    knowPlatform(['test', 'staging', 'production']);
    try {
      expect(worksIn({ envs: ['prod', 'production', 'stage'], envsPartial: false })).toBe('production · staging');
      expect(worksIn({ envs: [], bound: { every: false, envs: ['production', 'prod'], failing: [], unknown: [] }, envsPartial: false })).toBe('production');
    } finally { knowPlatform([]); }
  });
});
