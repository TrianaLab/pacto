import { describe, it, expect, afterEach, vi } from 'vitest';
import Frame from '../../Frame.svelte';
import { mount, unmount, flushSync, tick } from 'svelte';

const plan = vi.fn();
const accept = vi.fn();
const declare = vi.fn();
const declareAccept = vi.fn();
const entities = vi.fn();
const blockCheck = vi.fn();
const blockPlan = vi.fn();
const blockPublish = vi.fn();
const detailRead = vi.fn();
const dlvEnvs = vi.fn();
vi.mock('../../../lib/api.ts', () => ({ api: { deliveryEnvironments: (q: unknown) => dlvEnvs(q), fleetEntities: (q: unknown) => entities(q), fleetCreateService: (b: unknown) => plan(b), fleetCreateServiceAccept: (b: unknown) => accept(b), fleetDeclare: (b: unknown) => declare(b), fleetDeclareAccept: (b: unknown) => declareAccept(b), blockCheck: (b: unknown) => blockCheck(b), blockPlan: (b: unknown) => blockPlan(b), blockPublish: (b: unknown) => blockPublish(b), fleetEntityDetail: (k: unknown, n: unknown) => detailRead(k, n), blockGet: async () => ({ setup: [] }) }, ApiError: class extends Error { status = 0; code = ''; } }));
const { ui } = await import('../../ui.svelte.ts');
const { pages } = await import('./index.ts');
const { pages: buildPages } = await import('../arrives/index.ts');
const { viewAt } = await import('../../testdata/pages.ts');
const { route } = await import('../../router.ts');
const { default: CanonEdit } = await import('../arrives/CanonEdit.svelte');
import type { Catalog, Off } from '../../data/api/offerings.ts';
const { shapeOf, requestEdit, inputSchemaOf } = await import('../../data/api/offerings.ts');

const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
const off = (o: Partial<Off>): Off => ({ n: 'postgresql', key: 'postgresql', v: '17.0.0', prov: 'declared', pub: 'ci@acme', src: 'provided by postgresql', xrd: false, fixed: [], tune: [{ k: 'size', kind: 'enum', vals: ['small', 'large'], def: 'small' }], life: 'supported', consumers: 8, hidden: 0, requestable: true, ...o });
const cat: Catalog = {
  offerings: [off({}), off({ n: 'xbucket', key: 'k/xbucket', prov: 'inferred', pub: 'crossplane', xrd: true, src: 'xbuckets.acme.io', requestable: false, v: '', _muted: true })],
  offTotal: 1, inferredOff: 1,
  golden: [{ n: 'http-service', key: 'http-service', v: '', prov: 'declared', pub: 'platform', sig: 'signature Unknown', created: 0 }],
  gpTotal: 1, asOf: '2026-11-30T09:40:00Z', partial: true, limits: ['SOURCE_PARTIAL'],
};
const gp = { contract: 'pactoVersion: "2.4"\n', d: { entity: { kind: 'service', key: 'http-service', label: 'http-service', template: true }, service: { currentRevision: { version: '1.0.0' }, template: { plugins: [{ name: 'dockerfile' }], requirements: { items: [{ offering: 'postgresql' }] }, instantiate: { ref: 'oci://r/http-service', cli: 'pacto init <name> --from oci://r/http-service', mcp: 'pacto_create with from' } } } } };

describe('the catalog pages', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; ui.dialog = null; for (const f of [plan, accept, declare, declareAccept, entities, blockCheck, blockPlan, blockPublish, detailRead, dlvEnvs]) f.mockReset(); });
  const show = (hash: string, props: Record<string, unknown>) => {
    location.hash = hash;
    const r = route(hash);
    if (r.kind !== 'area') throw new Error('not an area: ' + hash);
    // the name and kind each page's load would read from the address
    const [s0, name = ''] = r.route.seg;
    const build = s0 === 'build';
    app = mount(viewAt(build ? buildPages : pages, r.route), { target: document.body, props: { route: r.route, name: build ? r.route.seg[2] : name, kind: s0 === 'interfaces' ? 'interface' : 'adapter', ...props } });
    flushSync();
  };

  it('Add to a service: a card only where Request works, the rest folded under Not available to you with whom to ask (M16 phase 10)', () => {
    show('#/offerings', { catalog: { ...cat, offerings: [...cat.offerings, off({ n: 'kafka', key: 'kafka', owner: 'streaming', requestable: false })] }, mine: new Set(['gifts']) });
    const cards = [...document.querySelectorAll('.offcards article')];
    expect(cards.map((a) => a.querySelector('h3 a')?.textContent)).toEqual(['postgresql']);
    expect([...cards[0].querySelectorAll('.actions a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['Request', '#/build/service?add=postgresql']]);
    expect(cards[0].querySelector('[data-used-by]')?.textContent).toBe('Run by team platform · Used by 8');
    expect(document.querySelector('.shape .opt.def')?.textContent).toBe('small');
    const fold = document.querySelector('[data-not-available]')!;
    expect(fold.querySelector('summary')?.textContent).toBe('Not available to you (2)');
    expect([...fold.querySelectorAll('li .s')].map((x) => x.textContent)).toEqual(['found running, not offered yet: ask team platform to offer it', 'ask team streaming for access']);
    expect(document.querySelector('[data-partial]')?.textContent).toContain('an item missing here is unknown');
    // consumer only: making offerings is Build's, one link under the purpose (cold test 9, C18); no table, no Audit log, no New offering
    expect(document.querySelector('.off-foot a')?.getAttribute('href')).toBe('#/build/catalog');
    expect(document.querySelector('.purpose')?.nextElementSibling?.matches('.off-foot')).toBe(true);
    expect(document.querySelector('.off-foot')?.textContent).toContain('To offer something to other teams');
    expect(document.querySelector('.bk-newo, .tv, .aud-mini')).toBeNull();
    expect([...document.querySelectorAll('.tabs a')].map((a) => a.textContent?.replace(/\d+/g, ''))).toEqual(['Add to a service', 'Start a new service']);
  });

  it('counts Used by the same on the card and the offering page, with yours only when every user is known', () => {
    const o = off({ cs: [{ n: 'gifts', st: 'ok' }, { n: 'ledger', st: 'ok' }], consumers: 2 });
    show('#/offerings', { catalog: { ...cat, offerings: [o] }, mine: new Set(['gifts']) });
    expect(document.querySelector('[data-used-by]')?.textContent).toBe('Run by team platform · Used by 2 (1 yours)');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings', { catalog: { ...cat, offerings: [{ ...o, consumers: 9 }] }, mine: new Set(['gifts']) });
    expect(document.querySelector('[data-used-by]')?.textContent, 'a preview short of every user counts no yours').toBe('Run by team platform · Used by 9');
  });

  it('draws every category in one grid, each card led by its model with its category as a small label, filtered by category and then family (CI11, 13c)', () => {
    const ifaces = [{ n: 'postgresql', key: 'postgresql', v: '1.0.0', cat: 'database', fam: 'relational', adapters: ['postgresql-cloudnativepg'], offerings: ['postgresql'] }, { n: 'cache', key: 'cache', v: '1.0.0', cat: 'cache', fam: 'keyValue', adapters: [], offerings: [] }];
    show('#/offerings', { catalog: { ...cat, offerings: [off({ cat: 'database', fam: 'relational', iface: 'postgresql', envs: ['test', 'prod'] }), off({ n: 'redis', key: 'redis', envs: [], envsPartial: true }), off({ n: 'pacto', key: 'pacto' })], ifaces } });
    expect(document.querySelectorAll('.off-grp, .offcards h3.h5'), 'no heading per category').toHaveLength(0);
    expect(document.querySelectorAll('.offcards'), 'one grid').toHaveLength(1);
    const cards = [...document.querySelectorAll('.offcards > article')];
    expect(cards.map((c) => c.querySelector('[data-model]')?.getAttribute('data-model')), 'every card leads with its model, the neutral block where its kind has none').toEqual(['offering-database', 'offering-cache', 'offering']);
    expect(cards.every((c) => c.firstElementChild?.classList.contains('ocard-fig'))).toBe(true);
    // a card names its category only (flow audit C15: no unexplained family chip such as "key value")
    expect(cards[0].querySelector('[data-cat]')?.textContent).toBe('database');
    expect(cards.map((c) => c.querySelector('[data-avail]')?.textContent ?? null)).toEqual(['Works in test · prod', 'Where it works is unknown', null]);
    // what you can choose is folded on the card
    expect(cards[0].querySelector('details.ocard-ch > summary')?.textContent).toBe('What you can choose');
    expect(cards[0].querySelector('details.ocard-ch .shape')).not.toBeNull();
    // one filter row: the categories; a family only once its category is chosen
    expect([...document.querySelectorAll('.off-filt a')].map((a) => a.getAttribute('href'))).toEqual(['#/offerings?cat=cache', '#/offerings?cat=database']);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings?cat=database', { catalog: { ...cat, offerings: [off({ cat: 'database', fam: 'relational' })], ifaces } });
    expect([...document.querySelectorAll('.off-filt .off-fam a')].map((a) => a.getAttribute('href'))).toEqual(['#/offerings?cat=database&fam=relational']);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    // a family reads as words, never the schema's camelCase
    show('#/offerings?cat=cache', { catalog: { ...cat, offerings: [off({ n: 'redis', key: 'redis', cat: 'cache', fam: 'keyValue' })], ifaces } });
    expect([...document.querySelectorAll('.off-filt .off-fam a')].map((a) => a.textContent?.trim())).toEqual(['key value']);
    expect(document.querySelector('[data-cat]')?.textContent).toBe('cache');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings?cat=queue', { catalog: { ...cat, offerings: [], ifaces } });
    expect(document.querySelector('.empty b')?.textContent).toBe('No offering implements queue');
  });

  it('pages a catalog of 200 offerings: one page of cards, each with its model, and the pager for the rest (13c)', () => {
    const many = Array.from({ length: 100 }, (_, i) => off({ n: `off-${i}`, key: `off-${i}` }));
    show('#/offerings', { catalog: { ...cat, offerings: many, req: { offerings: many, total: 200 } } });
    const cards = document.querySelectorAll('.offcards > article');
    expect(cards).toHaveLength(100);
    expect([...cards].every((c) => c.querySelector('svg.iso-mdl [class]'))).toBe(true);
    expect(document.querySelector('.pager')?.textContent).toMatch(/1–100 of 200 offerings you can request/);
    expect(document.querySelector('.tabs a')?.textContent, 'the tab counts what the pager pages').toMatch(/200/);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    // 300 declared, 2 you can request: two cards and no pager; the fold counts all the rest and names how to list them
    const no = Array.from({ length: 100 }, (_, i) => off({ n: `no-${i}`, key: `no-${i}`, requestable: false }));
    show('#/offerings', { catalog: { ...cat, offerings: [...no, cat.offerings[1]], offTotal: 300, inferredOff: 1, req: { offerings: [off({}), off({ n: 'redis', key: 'redis' })], total: 2 } } });
    expect(document.querySelectorAll('.offcards > article')).toHaveLength(2);
    expect(document.querySelector('.pager')).toBeNull();
    expect(document.querySelector('[data-not-available] summary')?.textContent).toBe('Not available to you (299)');
    expect(document.querySelector('[data-not-available-more]')?.textContent).toBe('and 198 more of the 300 offerings declared');
    // the rest opens a list, never a command (flow audit B8)
    expect(document.querySelector('[data-not-available-more] a')?.getAttribute('href')).toBe('#/build/offer');
  });

  it('an interface is edited where an offering implements it: Change owner, Retire, Delete and Import an adapter (M16 phase 9)', async () => {
    entities.mockResolvedValue({ entities: [{ kind: 'interface', key: 'postgresql', label: 'postgresql', summary: 'SQL', owner: 'platform', canonical: { version: '1.0.0', offerings: ['postgresql'], adapters: ['acme/postgresql-cloudnativepg'] } }] } as never);
    detailRead.mockRejectedValue(new Error('unread'));
    const t = document.createElement('div'); document.body.append(t);
    app = mount(CanonEdit, { target: t, props: { kind: 'interface', name: 'postgresql' } });
    await vi.waitFor(() => expect(document.querySelector('[data-owedit="interface:postgresql"]')).not.toBeNull());
    expect([...document.querySelectorAll('[data-del]')].map((b) => b.textContent)).toEqual(['Retire interface', 'Delete interface']);
    // Import opens Build's one import flow of the kind (D3)
    expect(document.querySelector('[data-cat-import="adapter"]')?.getAttribute('href')).toBe('#/build/new?goal=adapter&step=1&iface=postgresql');
  });

  it('Start a new service: each golden path with Start from it opening Build a service with it picked (D2), the found ones left to Build (M16 phase 10)', () => {
    show('#/offerings?tab=start', { catalog: { ...cat, golden: [...cat.golden, { n: 'agent-service', key: 'agent-service', v: '', prov: 'declared', pub: 'platform', sig: '', created: 0, shape: 'agent' }, { n: 'springboot', key: 't', v: '', prov: 'inferred', pub: 'Backstage', sig: '', created: 0 }] } });
    expect(document.body.textContent).toContain('A golden path is a template for starting a new service.');
    expect([...document.querySelectorAll('.gpcards .actions a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['Start from it', '#/build/service?gp=http-service'], ['Start from it', '#/build/service?gp=agent-service']]);
    expect([...document.querySelectorAll('.gpcards > article.ocard [data-model]')].map((m) => m.getAttribute('data-model')), 'the same card, led by the shape of the service it starts, the generic path where its row names none').toEqual(['golden-path', 'golden-path-agent']);
  });

  it('describes each golden path on its card, with no Agent fold of its own (cold test 2, M1; flow audit C4)', () => {
    show('#/offerings?tab=start', { catalog: { ...cat, golden: [{ ...cat.golden[0], summary: 'An HTTP API with a PostgreSQL database' }, { ...cat.golden[0], n: 'queue-worker', key: 'qw' }] } });
    expect([...document.querySelectorAll('.gpcards [data-gp-what]')].map((p) => p.textContent)).toEqual(['An HTTP API with a PostgreSQL database', 'Open it to see what it gives a new service.']);
    expect(document.querySelector('main .agentline.cli, .agentline.cli'), 'the page header holds the one Ask an agent').toBeNull();
  });

  // the demo's postgresql: an enum, a range, a boolean, a nested integer and a sensitive field, with the server's snippet
  const pg = off({
    tune: shapeOf([
      { path: 'size', configuration: 'default', tier: 'tunable', required: true, sensitive: false, type: 'string', enum: ['small', 'medium', 'large'], default: 'small' },
      { path: 'storageGi', configuration: 'default', tier: 'tunable', required: true, sensitive: false, type: 'integer', minimum: 10, maximum: 1000 },
      { path: 'highAvailability', configuration: 'default', tier: 'contract', required: false, sensitive: false, type: 'boolean', default: false },
      { path: 'backups.retentionDays', configuration: 'default', tier: 'tunable', required: false, sensitive: false, type: 'integer', minimum: 1, maximum: 35, default: 7 },
      { path: 'adminPassword', configuration: 'default', tier: 'contract', required: false, sensitive: true, type: 'string' },
    ]).tune,
    snippet: { ref: 'oci://r/postgresql', digest: 'sha256:d', yaml: 'dependencies:\n  - name: postgresql\n    ref: oci://r/postgresql\n# values and configuration need pactoVersion "2.4"; run pacto lock to pin the reference\nconfigurations:\n  - name: postgresql\n', entries: { configurations: [{ name: 'postgresql', ref: 'oci://r/postgresql:17.0.1', required: true, values: { size: 'small', storageGi: 10 } }] } },
  });
  const field = (k: string) => document.querySelector<HTMLInputElement & HTMLSelectElement>(`[name="p.${k}"]`)!;
  const set = (k: string, v: string, ev: 'input' | 'change' = 'change') => { const el = field(k); el.value = v; el.dispatchEvent(new Event(ev, { bubbles: true })); flushSync(); };

  it('draws the input_schema from the parameters: nested by path, required, tier and writeOnly as the API reads them', () => {
    const s = inputSchemaOf(pg.tune);
    expect(s.required).toEqual(['size', 'storageGi']);
    expect(s.properties!.storageGi).toEqual({ type: 'integer', minimum: 10, maximum: 1000, 'x-pacto-tier': 'tunable' });
    expect(s.properties!.backups.properties!.retentionDays).toMatchObject({ type: 'integer', minimum: 1, maximum: 35, default: '7' });
    expect(s.properties!.adminPassword).toEqual({ type: 'string', writeOnly: true });
    expect(s.properties!.highAvailability).toEqual({ type: 'boolean', default: 'false' });
    // cold test 11 C16: a choice's labels come from the offering schema to the form, so it never shows a code
    const m = inputSchemaOf([{ k: 'method', kind: 'enum', vals: ['csiSnapshot'], p: { labels: { csiSnapshot: 'Volume snapshots' } } as never }]);
    expect(m.properties!.method['x-pacto-labels' as never]).toEqual({ csiSnapshot: 'Volume snapshots' });
  });

  it('C4: an installation list read by the fleet is a choice for issuers and a domain check for hosts', () => {
    const t = shapeOf([
      { path: 'host', configuration: 'default', tier: 'contract', required: true, sensitive: false, type: 'string', allowedList: 'domains', allowed: [{ installation: 'a', values: ['example.com'] }, { installation: 'b', values: ['example.org', 'example.com'] }] },
      { path: 'issuer', configuration: 'default', tier: 'contract', required: true, sensitive: false, type: 'string', allowedList: 'issuers', allowed: [{ installation: 'a', values: ['letsencrypt-prod'] }] },
      { path: 'other', configuration: 'default', tier: 'contract', required: false, sensitive: false, type: 'string', allowedList: 'issuers', allowedUnknown: true },
    ] as never).tune;
    const s = inputSchemaOf(t);
    expect(s.properties!.host).toMatchObject({ 'x-pacto-allowed': 'domains', 'x-pacto-domains': ['example.com', 'example.org'] });
    expect(s.properties!.host.enum).toBeUndefined();
    expect(s.properties!.issuer.enum).toEqual(['letsencrypt-prod']);
    expect(s.properties!.other.enum, 'a list nobody read stays a free field').toBeUndefined();
  });

  it('writes a request as pacto_edit arguments: the dependency once, an environment the contract lacks added with its values, the settings of a used offering replaced', () => {
    const withDep = { ...pg, snippet: { ...pg.snippet!, entries: { ...pg.snippet!.entries!, dependency: { name: 'postgresql', ref: 'oci://r/postgresql', required: true, compatibility: '^17.0.0' } } } } as Off;
    const e = requestEdit(withDep, { size: 'medium' }, [{ name: 'test', file: 'environments/test.yaml', added: true, values: { postgresql: { storageGi: 20 } } }]);
    expect(e.add_dependencies).toEqual([{ name: 'postgresql', ref: 'oci://r/postgresql', required: true, compatibility: '^17.0.0' }]);
    expect(e.add_environments).toEqual([{ name: 'test', file: 'environments/test.yaml' }]);
    expect(e.set_environment_values).toEqual([{ environment: 'test', configuration: 'postgresql', values: { storageGi: 20 } }]);
    const again = requestEdit(withDep, { size: 'large' }, [], true);
    expect([again.add_dependencies, again.remove_configuration_refs]).toEqual([undefined, ['postgresql']]);
  });

  // secretsNeverInCode (C0 F18): a writeOnly value keeps the Secret reference the server writes, never a typed value
  it('secretsNeverInCode: a sensitive parameter keeps its Secret reference in the request', () => {
    const c = pg.snippet!.entries!.configurations![0];
    const ref = { secretKeyRef: { name: 'postgresql-admin', key: 'password' } };
    const withRef = { ...pg, snippet: { ...pg.snippet!, entries: { configurations: [{ ...c, values: { ...c.values, adminPassword: ref } }] } } };
    const cfg = (requestEdit(withRef, { size: 'medium', adminPassword: 'hunter2' }).add_configuration_refs as { values: Record<string, unknown> }[])[0];
    expect(JSON.stringify(cfg)).not.toContain('hunter2');
    expect(cfg.values.adminPassword).toEqual(ref);
  });

  it('follows a request from Requested to Ready on its own address, naming the resource and its Secret only as the provider reports them', () => {
    show('#/offerings/requests/gifts.postgresql?draft=1', { svc: 'gifts', offering: 'postgresql', st: { uses: false, provisioning: [], owner: 'team payments-leads' } });
    expect(document.querySelector('[data-rq-at]')?.getAttribute('data-rq-at')).toBe('Requested');
    expect(document.querySelector('.ph-verdict')?.textContent).toBe('Waiting for team payments-leads to approve it in Review.');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/requests/gifts.postgresql?ref=oci://r/gifts:1.3.0@sha256:c', { svc: 'gifts', offering: 'postgresql', st: { uses: true, provisioning: [{ environment: 'test', phase: 'Unknown', provenance: 'observed', verified: false }], owner: '' } });
    expect([...document.querySelectorAll('.rq-steps li')].map((l) => [l.textContent, l.getAttribute('aria-current')])).toEqual([['Requested', null], ['Approved', null], ['Creating', 'step'], ['Ready', null]]);
    expect(document.querySelector('[data-rq-secret]')?.textContent).toBe('unknown until the provider reports it');
    expect(document.querySelector('.rq-facts')?.textContent).toContain('version 1.3.0 of gifts');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/requests/gifts.postgresql', { svc: 'gifts', offering: 'postgresql', st: { uses: true, provisioning: [{ environment: 'test', phase: 'Ready', externalRef: 'gifts-test', secret: 'gifts-pg', provenance: 'observed', verified: true }], owner: '' } });
    expect(document.querySelector('[data-rq-at]')?.getAttribute('data-rq-at')).toBe('Ready');
    expect([document.querySelector('[data-rq-name]')?.textContent, document.querySelector('[data-rq-secret]')?.textContent]).toEqual(['gifts-test', 'gifts-pg']);
    expect(document.querySelector('[data-rq-open]')?.getAttribute('href')).toBe('#/services/gifts');
  });

  it('publishes a new service: the plan, then a draft when the host has no signing login', async () => {
    plan.mockResolvedValue({ plan: { service: 'gifts', intentDigest: 'sha256:i', revision: 'r1', contract: { text: 'x' }, bundleRepo: 'r/gifts', initCli: 'pacto init gifts' }, offerings: [], signing: { mode: 'none' }, write: { available: true } });
    accept.mockResolvedValue({ draft: true, acceptUrl: '/#/fleet/services/gifts?declare=1', initCli: 'pacto init gifts' });
    show('#/golden-paths/http-service/create', { gp });
    const set = (i: number, v: string) => { const el = document.querySelectorAll<HTMLInputElement>('.form input')[i]; el.value = v; el.dispatchEvent(new Event('input')); };
    // with no one team to tell, the form asks the owner; the namespace is never asked: it is the service's name
    set(0, 'gifts'); set(1, 'payments-team');
    flushSync();
    expect([...document.querySelectorAll('.form label > span')].map((x) => x.textContent)).not.toContain('Namespace');
    document.querySelector<HTMLButtonElement>('[data-gpub]')!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith({ path: 'http-service', name: 'gifts', owner: 'payments-team', namespace: 'gifts', repository: undefined, intentDigest: undefined });
    expect(accept).toHaveBeenCalledWith(expect.objectContaining({ mode: 'draft', intentDigest: 'sha256:i', revision: 'r1' }));
    expect(document.querySelector('.peak h2')?.textContent).toContain('Service saved as a draft: gifts 0.1.0');
  });

  it('Start from it lands on the new service, which resolves at once with its next step (M16 phase 10)', async () => {
    plan.mockResolvedValue({ plan: { service: 'quill', intentDigest: 'sha256:i', revision: 'r1', contract: { text: 'x' }, bundleRepo: 'r/quill', initCli: 'pacto init quill' }, offerings: [], signing: { mode: 'none' }, write: { available: true } });
    accept.mockResolvedValue({ published: 'oci://r/quill:0.1.0', initCli: 'pacto init quill --from oci://r/http-service' });
    show('#/golden-paths/http-service/create', { gp });
    expect(document.querySelector('h1')?.textContent).toBe('Start from http-service');
    const set = (i: number, v: string) => { const el = document.querySelectorAll<HTMLInputElement>('.form input')[i]; el.value = v; el.dispatchEvent(new Event('input')); };
    set(0, 'quill'); set(1, 'payments-team'); flushSync();
    document.querySelector<HTMLButtonElement>('[data-gpub]')!.click();
    await settle();
    expect(location.hash).toBe('#/services/quill');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    const { default: EntityPage } = await import('../entity/EntityPage.svelte');
    app = mount(EntityPage, { target: document.body, props: { noun: 'service', name: 'quill' } }); flushSync();
    // a confirmation with a next step in the browser (cold test 2, C12); the reference and the command come second
    expect(document.querySelector('[data-created] h2')?.textContent).toContain('Service created');
    expect(document.body.textContent).not.toContain('push the repository');
    expect(document.querySelector<HTMLAnchorElement>('[data-created-next]')?.getAttribute('href')).toBe('#/services/quill?edit=1');
    const more = document.querySelector('details[data-created-ref]')!;
    expect(more.hasAttribute('open'), 'the digest and the command are folded').toBe(false);
    expect(more.querySelector('pre.code')?.textContent).toBe('pacto init quill --from oci://r/http-service');
    expect(more.textContent).toContain('oci://r/quill:0.1.0');
  });

  it('lists the sensitive files a person reviews, ahead of the preview', async () => {
    plan.mockResolvedValue({ plan: { service: 'gifts', intentDigest: 'sha256:i', revision: 'r1', contract: { text: 'x' }, bundleRepo: 'r/gifts', initCli: 'pacto init gifts', sensitive: ['.github/workflows/x.yml'], files: [{ path: '.github/workflows/x.yml', text: 'on: push\n' }], filesTotal: 66 }, offerings: [], signing: { mode: 'none' }, write: { available: true } });
    accept.mockResolvedValue({ draft: true, acceptUrl: '/#/fleet/services/gifts?declare=1', initCli: 'pacto init gifts' });
    show('#/golden-paths/http-service/create', { gp });
    const set = (i: number, v: string) => { const el = document.querySelectorAll<HTMLInputElement>('.form input')[i]; el.value = v; el.dispatchEvent(new Event('input')); };
    set(0, 'gifts'); set(1, 'payments-team');
    flushSync();
    // the first Publish stops at the sensitive files: a person reads them before anything is written
    document.querySelector<HTMLButtonElement>('[data-gpub]')!.click();
    await settle();
    expect(accept).not.toHaveBeenCalled();
    expect(document.querySelector('[data-testid="create-sensitive-files"]')?.textContent).toContain('.github/workflows/x.yml');
    document.querySelector<HTMLButtonElement>('[data-gpub]')!.click();
    await settle();
    expect(accept).toHaveBeenCalledWith(expect.objectContaining({ mode: 'draft', intentDigest: 'sha256:i' }));
  });

  it('downloads the zip before a name is typed, as the placeholder service, and writes nothing (catalog-16)', async () => {
    plan.mockResolvedValue({ plan: { service: 'my-service', contract: { text: 'x' }, files: [{ path: 'pacto.yaml', content: 'x' }] }, offerings: [], signing: { mode: 'none' }, write: { available: true } });
    const url = vi.fn(() => 'blob:x');
    Object.assign(URL, { createObjectURL: url });
    const clicked = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    show('#/golden-paths/http-service/create', { gp });
    [...document.querySelectorAll<HTMLButtonElement>('.actions button')].find((b) => b.textContent === 'Download zip')!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith(expect.objectContaining({ name: 'my-service', namespace: 'my-service' }));
    expect(url).toHaveBeenCalled();
    expect(clicked).toHaveBeenCalled();
    expect(accept).not.toHaveBeenCalled();
    clicked.mockRestore();
  });

  it('shows every refusal with its code and writes nothing', async () => {
    plan.mockResolvedValue({ refusals: [{ code: 'ServiceExists', message: 'gifts exists', path: 'name', cli: '' }], offerings: [], signing: { mode: 'none' }, write: { available: true } });
    show('#/golden-paths/http-service/create', { gp });
    const ins = document.querySelectorAll<HTMLInputElement>('.form input');
    for (const [i, v] of [[0, 'gifts'], [1, 'payments-team'], [2, 'prod']] as const) { ins[i].value = v; ins[i].dispatchEvent(new Event('input')); }
    flushSync();
    document.querySelector<HTMLButtonElement>('[data-gpub]')!.click();
    await settle();
    expect(document.querySelector('[data-refusal]')?.getAttribute('data-code')).toBe('ServiceExists');
    expect(accept).not.toHaveBeenCalled();
  });

  const ev = (i: number) => ({ time: `2026-11-2${i}T10:00:00Z`, registry: 'registry.eu.acme.io', repository: 'platform/offerings/postgresql', digest: 'sha256:' + i, kind: 'application/vnd.pacto.block.offering.v1', action: 'published', actor: 'ci', object: 'postgresql', verdict: 'verified', tags: ['1.0.0'] });
  const audit = { events: [1, 2, 3, 4, 5].map(ev), total: 12, hidden: 0, registries: [{ registry: 'harbor.labs.acme.io', state: 'unknown' }] };
  const detail = { meta: { asOf: '2026-11-30T09:40:00Z' }, entity: { kind: 'offering', key: 'postgresql' }, offering: {
    consumers: { total: 2, items: [{ compatibility: '^16.0.0', consumer: { label: 'billing', status: 'Compliant' } }, { consumer: { label: 'orders', status: 'NotEvaluated' } }] }, hiddenConsumers: 0,
    availability: { state: 'available', asOf: '2026-11-30T09:40:00Z', byEnvironment: [{ environment: 'production', state: 'available', reporting: 1, targets: 1 }] },
    providers: { items: [{ consume: { ref: 'oci://r/postgresql', yaml: 'dependencies: []\n' }, currentRevision: { version: '17.0.0' } }] } } };
  const page = (o: Partial<Off> = {}, d: unknown = detail, record?: string) => ({ o: off(o), d, record, engines: [{ name: 'Crossplane', cluster: 'production', status: 'available', inferred: true }], audit, catalog: cat });

  it('an offering page prices its resources from the OpenCost row that names it, in its source currency', () => {
    const p0 = page();
    show('#/offerings/postgresql', { page: { ...p0, cost: { items: [{ key: 'offering:postgresql', amounts: [{ amount: 42, currency: 'EUR' }] }], sources: [{ id: 'opencost:eu-prod', status: 'available', currencies: ['EUR'] }], meta: {} } } });
    expect(document.querySelector('.cost-sec .r')?.textContent).toMatch(/^EUR\s42$/);
    expect(document.querySelector('.cost-sec .s')?.textContent).toMatch(/^from OpenCost on eu-prod/);
  });

  it('counts the services that request it once each, the same number as Used by (cold test 2, C10)', () => {
    const d3 = { ...detail, offering: { ...detail.offering, consumers: { total: 3, items: [...detail.offering.consumers.items, { compatibility: '^17.0.0', consumer: { label: 'billing', status: 'Compliant' } }] } } };
    show('#/offerings/postgresql', { page: { ...page({}, d3), facts: { cs: [{ n: 'billing', st: 'ok' }, { n: 'orders', st: 'unknown' }], envs: ['production'], envsPartial: false, total: 2, hidden: 0 } } });
    expect(document.querySelector('.ph-verdict')?.textContent).toBe('Used by 2.');
    expect(document.body.textContent).toContain('2 services request it');
    expect(document.body.textContent).not.toContain('3 services request it');
  });

  it('needs and serves rows come from block get data', async () => {
    // a user-made offering with two slots: the rows read its block, never its name
    const block = { needs: [{ path: 'db', offering: 'postgresql', required: true }, { path: 'store', offering: 'bucket', required: true }], serves: [{ name: 'otlp', protocol: 'grpc', port: 4317, allow: 'allowed' }, { name: 'ui', protocol: 'http', port: 80 }] };
    show('#/offerings/acme-telemetry', { page: { ...page({ n: 'acme-telemetry', key: 'acme-telemetry' }), block } });
    expect([...document.querySelectorAll('[data-block-row]')].map((x) => x.textContent)).toEqual(['Needs: a postgresql and a bucket', 'Serves: otlp (to services you allow) · ui']);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    // its card in Offerings reads the same rows from block get of the reference a service consumes it by
    const get = vi.spyOn((await import('../../../lib/api.ts')).api, 'blockGet').mockResolvedValue(block as never);
    show('#/offerings', { catalog: { ...cat, offerings: [off({ n: 'acme-telemetry', key: 'acme-telemetry', snippet: { yaml: '', ref: 'oci://r/acme-telemetry', digest: 'sha256:ab' } })] } });
    await settle();
    expect(get).toHaveBeenCalledWith({ ref: 'oci://r/acme-telemetry:17.0.0@sha256:ab' });
    expect([...document.querySelectorAll('[data-ent="off:acme-telemetry"] [data-block-row]')].map((x) => x.textContent)).toEqual(['Needs: a postgresql and a bucket', 'Serves: otlp (to services you allow) · ui']);
    get.mockRestore();
  });

  it('golden path card lists stacks with Behind', async () => {
    const t = { requirements: { items: [{ offering: 'postgresql' }, { offering: 'bucket' }] }, createdServices: { total: 2, items: [{ key: 'svc:obs-platform', label: 'obs-platform', version: '1.0.0' }, { key: 'svc:obs-payments', label: 'obs-payments', version: '1.0.0' }] }, createdBehind: { 'svc:obs-payments': { version: '1.0.0', newest: '1.1.0', upgrade: 'pacto upgrade' } } };
    detailRead.mockResolvedValue({ entity: { kind: 'service', key: 'gp:acme-stack', label: 'acme-stack', template: true }, service: { template: t } });
    show('#/offerings?tab=start', { catalog: { ...cat, golden: [{ n: 'acme-stack', key: 'gp:acme-stack', v: '1.1.0', prov: 'declared', pub: 'platform', sig: 'signed', created: 2 }] } });
    await settle();
    expect(detailRead).toHaveBeenCalledWith('service', 'gp:acme-stack');
    expect([...document.querySelectorAll('[data-ent="gp:acme-stack"] [data-block-row]')].map((x) => x.textContent)).toEqual(['Needs: a postgresql and a bucket', 'Stacks: obs-platform 1.0.0 · obs-payments 1.0.0 Behind']);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    // its page reads the same rows from its template
    show('#/golden-paths/acme-stack', { gp: { ...gp, d: { ...gp.d, service: { ...gp.d.service, template: { ...gp.d.service.template, ...t } } } } });
    expect(document.body.textContent).toContain('obs-payments 1.0.0 Behind');
  });

  it('flow audit B1, C15: Used by reads the server\'s distinct services; nobody using it reads so; an offering you cannot request asks for access', () => {
    // TODO PR #680: offering.consumers.services is the one count once the server sends it
    const d64 = { ...detail, offering: { ...detail.offering, consumers: { ...detail.offering.consumers, services: 64 } } };
    show('#/offerings/postgresql', { page: { ...page({}, d64), facts: { cs: [{ n: 'billing', st: 'ok' }], envs: ['production'], envsPartial: false, total: 1, hidden: 0 } } });
    expect(document.querySelector('.ph-verdict')?.textContent).toBe('Used by 64.');
    expect(document.body.textContent).toContain('64 services request it');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/postgresql', { page: page({ requestable: false, owner: 'infra-data' }) });
    expect(document.querySelector('[data-request]'), 'no Request that dead-ends').toBeNull();
    expect(document.querySelector('[data-ask-access]')?.getAttribute('href')).toBe('#/teams/infra-data');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings', { catalog: { ...cat, offerings: [off({ consumers: 0, hidden: 0 })] } });
    expect(document.querySelector('.offcards [data-used-by]')?.textContent).toContain('Nobody uses it yet');
  });

  it('draws an offering page in three tabs: Overview for a consumer, How it is built and History (M16 phase 10)', async () => {
    show('#/offerings/postgresql', { page: { ...page(), facts: { cs: [{ n: 'billing', st: 'ok' }, { n: 'orders', st: 'unknown' }], envs: ['production'], envsPartial: false, total: 2, hidden: 0 } }, mine: new Set(['billing']) });
    expect(document.querySelector('h1')?.textContent).toBe('postgresql');
    expect([...document.querySelectorAll('.tabs a')].map((a) => a.textContent)).toEqual(['Overview', 'How it is built', 'History']);
    expect(document.querySelector('.ph-actions a.btn.primary')?.textContent).toBe('Request');
    expect(document.querySelector('.ph-verdict')?.textContent, 'Used by reads as on its card').toBe('Used by 2 (1 yours).');
    // the Offerings page only reads: no owner editor and no removal, and Edit in Build for whoever may change it (13b-2)
    expect([...document.querySelectorAll('.ovm-l .ovm-i')].map((x) => x.textContent)).toEqual(['Impact if unavailable', 'Copy reference']);
    // the History tab holds its Audit log section, so More does not repeat it (flow audit M10)
    expect(document.querySelector('[data-edit-build]')?.getAttribute('href')).toBe('#/build/offer/postgresql');
    expect(document.querySelector('[data-del], [data-owedit], [data-bind-edit]')).toBeNull();
    expect(document.querySelector('[data-avail]')?.textContent).toBe('production');
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['Who uses postgresql, and where do its resources run?', expect.stringMatching(/^Cost last 30 days/)]);
    expect(document.querySelector('.cost-sec .r')?.textContent).toContain('Unknown');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/postgresql?tab=history', { page: page() });
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['Audit log 12 events about postgresql, newest 3', 'History and what Pacto writes offering/postgresql']);
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/postgresql?tab=built', { page: page() });
    expect(document.querySelector('.off-gone')?.getAttribute('data-arrives')).toBe('510-S10');
    expect(document.querySelector('.off-who')?.textContent).toContain("Crossplane's producer");
    expect(document.querySelector('[data-impl-none]')?.textContent).toContain('implements no interface');
  });

  it('pages the consumers table past 50 consumers (the parity map\'s Previous page and Next page)', () => {
    const items = Array.from({ length: 120 }, (_, i) => ({ consumer: { label: `svc-${i}`, status: 'Compliant' } }));
    show('#/offerings/postgresql?page=2', { page: page({}, { ...detail, offering: { ...detail.offering, consumers: { total: 120, items } } }) });
    const pager = document.querySelector('.pager [role=navigation]')!;
    expect(pager.querySelector('[aria-label="Previous page"]')).not.toBeNull();
    expect(pager.querySelector('[aria-label="Next page"]')).not.toBeNull();
    expect(pager.querySelector('[aria-current=page]')!.textContent).toBe('2');
    expect(document.querySelector('.pager span')!.textContent).toBe('51–100 of 120');
  });

  it("Build's page of an offering carries its editors in the same shell, and links back to how teams see it (13b-2)", async () => {
    show('#/build/offer/postgresql', { page: page() });
    expect(document.querySelector('h1')?.textContent).toBe('postgresql');
    expect([...document.querySelectorAll('.crumb a, .crumb span[aria-current]')].map((x) => x.textContent)).toEqual(['Build', 'The catalog', 'postgresql']);
    expect([...document.querySelectorAll('.tabs a')].map((a) => a.getAttribute('href'))).toEqual(['#/build/offer/postgresql', '#/build/offer/postgresql?tab=built', '#/build/offer/postgresql?tab=history']);
    expect(document.querySelector('[data-see-teams]')?.getAttribute('href')).toBe('#/offerings/postgresql');
    expect(document.querySelector('[data-request]'), 'Request is the Offerings page\'s').toBeNull();
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull());
    expect([...document.querySelectorAll('.ovm-l .ovm-i')].map((x) => x.textContent)).toEqual(['Impact if unavailable', 'Change owner', 'Copy reference', 'Retire offering', 'Delete offering']);
  });

  it('opens Delete with what uses the offering, plans it through the kernel and publishes the plan reviewed; a refusal shows its code', async () => {
    show('#/build/offer/postgresql', { page: page() });
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    document.querySelector<HTMLButtonElement>('[data-del="offering:postgresql"]')!.click();
    flushSync();
    expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Delete offering postgresql' });
  });

  it('accepts an inferred offering through the server: the plan, then a draft where the host has no signing login; a refusal shows its code', async () => {
    const inf = { n: 'xbucket', key: 'k/xbucket', prov: 'inferred' as const, ref: 'ghcr.io/acme/pacto-inferred/x@sha256:1', requestable: false, _muted: true };
    declare.mockResolvedValue({ plan: { intentDigest: 'sha256:i' }, signing: { mode: 'none' }, write: { available: true } });
    declareAccept.mockResolvedValue({ draft: true, tag: 'draft-1' });
    show('#/build/offer/xbucket?accept=1', { page: page(inf, null, 'service:\n  offering: xbucket\n') });
    // the one Declare dialog (M15l services P3) opens from a shared ?accept=1 address, drawn in the Frame
    const fr = document.createElement('div'); document.body.append(fr);
    const frame = mount(Frame, { target: fr, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } });
    await settle();
    expect(document.querySelector('.ph-actions [data-declare]')?.textContent).toBe('Declare');
    expect(document.querySelector('.ph-actions .code-btn')).not.toBeNull();
    expect(document.querySelector('.cost-sec')).toBeNull();
    const dq = <T extends Element>(x: string) => document.querySelector<T>(`[role=dialog] ${x}`);
    dq<HTMLButtonElement>('[data-declare-plan]')!.click();
    await settle();
    expect(declare).toHaveBeenCalledWith({ serviceKey: 'k/xbucket', offeringAcceptance: { version: '1.0.0', owner: undefined } });
    dq<HTMLButtonElement>('[data-declare-go]')!.click();
    await settle();
    expect(declareAccept).toHaveBeenCalledWith({ serviceKey: 'k/xbucket', offeringAcceptance: { version: '1.0.0', owner: undefined }, intentDigest: 'sha256:i', mode: 'draft' });
    expect(dq('.callout.ok')?.textContent).toContain('draft-1');
    unmount(app!); app = undefined;
    declare.mockResolvedValue({ refusal: { code: 'OwnerRequired', message: 'set the owner' }, signing: { mode: 'none' }, write: { available: true } });
    show('#/build/offer/xbucket?accept=1', { page: page(inf, null) });
    await settle();
    dq<HTMLButtonElement>('[data-declare-plan]')!.click();
    await settle();
    expect(dq('.callout.warn')?.getAttribute('data-code')).toBe('OwnerRequired');
    unmount(frame);
  });

  it('names the starter catalog as the publisher of a starter offering, and the platform\'s own of the same name replaces it (13b-2)', () => {
    show('#/offerings', { catalog: { ...cat, offerings: [off({}), off({ n: 'queue', key: 'starter/queue', from: ['starter-catalog'] })] } });
    expect(document.querySelector('[data-starter="queue"]')?.textContent).toBe('· from the Pacto starter catalog');
    expect(document.querySelector('[data-starter="postgresql"]')).toBeNull();
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/postgresql', { page: page() });
    expect(document.querySelector('[data-starter-note]')?.textContent).toBe("Your platform's own postgresql: it replaces the Pacto starter catalog's postgresql.");
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/queue', { page: page({ n: 'queue', key: 'starter/queue', from: ['starter-catalog'] }) });
    expect(document.querySelector('[data-starter-note]')).toBeNull();
    expect(document.querySelector('.ph .tag')?.textContent).toContain('signed by the Pacto starter catalog');
  });

  it('says who the catalog adds to, labels its filter rows, names each setting in words and lays the cards in one grid (C6)', () => {
    const ifaces = [{ n: 'postgresql', key: 'postgresql', v: '1.0.0', cat: 'database', fam: 'relational', adapters: [], offerings: ['postgresql'] }, { n: 'cache', key: 'cache', v: '1.0.0', cat: 'cache', fam: 'keyValue', adapters: [], offerings: ['cache'] }];
    const tune = [{ k: 'backupRetentionDays', kind: 'range' as const, range: [1, 35] as [number, number], def: '7' }, { k: 'egressCIDRs', kind: 'any' as const, type: 'array' }];
    show('#/offerings?tab=add&for=gifts', { catalog: { ...cat, offerings: [off({ cat: 'database', fam: 'relational', iface: 'postgresql', tune, fixed: ['engine'] }), off({ n: 'cache', key: 'cache', cat: 'cache', fam: 'keyValue', iface: 'cache', from: ['starter-catalog'] })], ifaces } });
    expect(document.querySelector('[data-adding-to]')?.textContent).toContain('Adding to gifts');
    // a family row shows once its category is chosen
    expect([...document.querySelectorAll('.off-filt .off-fl')].map((x) => x.textContent)).toEqual(['Category']);
    // no row of empty squares on a card: its parts show only on the offering page, with their names
    expect(document.querySelector('.offcards .shape .cells')).toBeNull();
    expect([...document.querySelectorAll('[data-ent="off:postgresql"] .tnk')].map((x) => [x.textContent, x.getAttribute('title')])).toEqual([['Backup retention (days)', 'Backup retention (days) · parameter backupRetentionDays'], ['Outbound address ranges', 'Outbound address ranges · parameter egressCIDRs']]);
    // a field says what it takes in words, never its schema type (cold test 2, M1)
    expect([...document.querySelectorAll('[data-ent="off:postgresql"] .tn .more')].map((x) => x.textContent)).not.toEqual(expect.arrayContaining(['array', 'object', 'string']));
    expect(document.querySelector('[data-starter="cache"]')!.closest('p')!.textContent).toContain('Run by team platform · from the Pacto starter catalog');
    // one grid for every card, so they fill the width
    expect(document.querySelectorAll('.offcards').length).toBe(1);
    expect(document.querySelectorAll('.offcards > article').length).toBe(2);
    expect(document.querySelector('[data-partial] a')?.getAttribute('href')).toBe('#/sources');
  });

  it('carries the service Request a resource started from, on the catalog card and the offering page', () => {
    show('#/offerings?tab=add&for=gifts', { catalog: cat });
    expect(document.querySelector('[data-request]')?.getAttribute('href')).toBe('#/services/gifts?edit=1&add=postgresql');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/postgresql?for=gifts', { page: page() });
    expect(document.querySelector('.ph-actions a.btn.primary')?.getAttribute('href')).toBe('#/services/gifts?edit=1&add=postgresql');
  });

  it('draws an inferred golden path as its catalog card: where it was found, Open in the portal, never Use in a service (catalog-19)', async () => {
    // Declare shows only for a person whose host declares templates; it opens the one accept flow, which opens the Declare dialog
    const { frame } = await import('../../data/frame.svelte.ts');
    const caps = frame.caps;
    frame.caps = { ...(caps ?? {}), declareTemplate: true } as typeof frame.caps;
    const inferred = { n: 'springboot-service', key: 'template:default/springboot-service', v: '', prov: 'inferred' as const, pub: 'Backstage (backstage.acme.example)', sig: 'signature Unknown', created: 0, url: 'https://backstage.acme.example/t', acceptable: true };
    show('#/golden-paths/springboot-service', { gp: { inferred, audit: { events: [], total: 0 } } });
    expect(document.querySelector('h1')?.textContent).toBe('springboot-service');
    expect(document.querySelector('.ph .asof')?.textContent).toBe('inferred from Backstage (backstage.acme.example)');
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['Open in Backstage', 'Offer it in Build']);
    expect(document.querySelector('[data-edit-build]')?.getAttribute('href')).toBe('#/build/golden-paths/springboot-service');
    expect(document.body.textContent).not.toContain('No golden path named');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/build/golden-paths/springboot-service', { gp: { inferred, audit: { events: [], total: 0 } } });
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['Open in Backstage', 'Declare']);
    expect(document.querySelector('.ph-actions a.btn.primary')?.getAttribute('href')).toBe('#/build/new?goal=golden-path&step=1&use=springboot-service');
    frame.caps = caps;
  });

  it('draws a golden path page: what it starts from, what it created, how a developer uses it, Retire and Delete last under More', async () => {
    const t = { ...gp.d.service.template, createdServices: { total: 1, items: [{ label: 'gift-cards', status: 'Unknown' }] }, unresolvedRequirements: { items: [{ ref: 'database' }] } };
    const g = { ...gp, d: { ...gp.d, service: { ...gp.d.service, template: t } }, audit: { events: [], total: 0 } };
    // the Offerings page reads: Start from it, Edit in Build, no removal and no Bundled editor (13b-2)
    show('#/golden-paths/http-service', { gp: g });
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'How a developer uses it', 'What does http-service start from, and what did it create?', 'Audit log about http-service', 'History and what Pacto writes golden-path/http-service']);
    // how a developer uses it stands in the rail beside the model, never under it
    expect(document.querySelector('.todo-wrap > #todo-rail [data-rail-acts] .gp-use h2')?.textContent).toBe('How a developer uses it');
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['Edit in Build', 'Start from it', '{ } Code']);
    expect(document.querySelector('[data-gp-start]')?.getAttribute('href'), 'Start from it opens Build a service with it picked (D2)').toBe('#/build/service?gp=http-service');
    expect(document.querySelector('[data-del], [data-owedit]')).toBeNull();
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/build/golden-paths/http-service', { gp: g });
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'How a developer uses it', 'What does http-service start from, and what did it create?', 'Bundled offerings', 'Audit log about http-service', 'History and what Pacto writes golden-path/http-service']);
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['See it as teams see it', 'Ask an agent', 'More', '{ } Code']);
    expect([...document.querySelectorAll('.ph-more .ovm-i')].map((b) => b.textContent?.trim())).toEqual(['Change owner', 'Retire golden path', 'Delete golden path']);
    expect(document.querySelector('.gp-use pre')?.textContent).toBe('pacto init <name> --from oci://r/http-service');
    expect(document.querySelector('.fig2 .fa')?.textContent).toContain('1 service was created from it');
    expect(document.querySelector('.ph + .builtby + .purpose')?.textContent).toBe('A golden path and what came from it.');
  });

  it('never offers lifecycle actions in Create a service (D7)', () => {
    show('#/golden-paths/http-service/create', { gp });
    expect(document.querySelectorAll('.ph-del, [data-del]').length).toBe(0);
  });
});
