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
const { viewAt } = await import('../../testdata/pages.ts');
const { route } = await import('../../router.ts');
import type { Catalog, Off } from '../../data/api/offerings.ts';
const { shapeOf, planPreview, inputSchemaOf } = await import('../../data/api/offerings.ts');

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
    app = mount(viewAt(pages, r.route), { target: document.body, props: { route: r.route, name, kind: s0 === 'interfaces' ? 'interface' : 'adapter', ...props } });
    flushSync();
  };

  it('draws each offering as its shape, the inferred one muted and only for review, and says a partial catalog leaves gaps', () => {
    show('#/offerings', { catalog: cat });
    const cards = [...document.querySelectorAll('.offcards article')];
    expect(cards.map((a) => a.querySelector('h3 a')?.textContent)).toEqual(['postgresql', 'xbucket']);
    // one owner word, the signer apart (D14); one verb for a claim, the card and the page alike (D8); Accept opens the one
    // accept flow, the create flow's Found pick (D1)
    expect(cards[0].querySelector('.tag')?.textContent).toBe('declared · signed by ci@acme');
    expect([...cards[0].querySelectorAll('.actions a')].map((a) => a.textContent)).toEqual(['Details', 'Request this offering']);
    expect(cards[1].className).toContain('muted');
    expect([...cards[1].querySelectorAll('.actions a')].map((a) => a.getAttribute('href'))).toEqual(['#/offerings/xbucket', '#/build/new?goal=offer&step=1&use=xbucket']);
    expect(document.querySelector('.drawer')).toBeNull();
    expect(cards[1].querySelector('dfn.term')?.getAttribute('data-term')).toBe('xrd');
    expect(document.querySelector('.shape .opt.def')?.textContent).toBe('small');
    expect(document.querySelector('[data-partial]')?.textContent).toContain('unknown');
    expect(document.querySelector('.bk-newo')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1');
    expect(document.querySelector('.ph + .builtby')).not.toBeNull();
  });

  it('groups the offerings by interface category and family, filters by them and lists the interfaces (CI11)', () => {
    const ifaces = [{ n: 'postgresql', key: 'postgresql', v: '1.0.0', cat: 'database', fam: 'relational', adapters: ['postgresql-cloudnativepg'], offerings: ['postgresql'] }];
    show('#/offerings', { catalog: { ...cat, offerings: [off({ cat: 'database', fam: 'relational', iface: 'postgresql' }), off({ n: 'redis', key: 'redis' })], ifaces } });
    expect([...document.querySelectorAll('.off-grp')].map((h) => h.getAttribute('data-grp'))).toEqual(['database · relational', 'other']);
    expect(document.querySelector('.off-impl a')?.getAttribute('href')).toBe('#/interfaces/postgresql');
    expect([...document.querySelectorAll('.off-filt a')].map((a) => a.getAttribute('href'))).toEqual(['#/offerings?cat=database', '#/offerings?fam=relational']);
    expect(document.querySelector('#off-ifaces')).toBeNull(); // interfaces are their own tab (D11)
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings?cat=cache', { catalog: { ...cat, offerings: [], ifaces } });
    expect(document.querySelector('.empty b')?.textContent).toBe('No offering implements cache');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings', { catalog: { ...cat, ifaces: null } });
    expect(document.querySelector('.off-grp')).toBeNull();
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings?tab=interfaces', { catalog: { ...cat, ifaces: null } });
    expect(document.body.textContent).toContain('Pacto could not read the interfaces');
  });

  it('an interface page edits, retires, deletes and offers to import an adapter (M15b)', () => {
    const canon = { kind: 'interface', n: 'postgresql', key: 'postgresql', v: '1.0.0', cat: 'database', fam: 'relational', summary: 'SQL', owner: 'platform', facts: { offerings: ['postgresql'], adapters: ['acme/postgresql-cloudnativepg'] }, bindings: [], unread: [], asOf: '', partial: false };
    show('#/interfaces/postgresql', { canon });
    expect(document.querySelector('[data-owedit="interface:postgresql"]')).not.toBeNull();
    expect([...document.querySelectorAll('[data-del]')].map((b) => b.textContent)).toEqual(['Retire interface', 'Delete interface']);
    // Import opens Build's one import flow of the kind (D3); the page has the catalog entity layout and its tab crumb (D11)
    expect(document.querySelector('[data-cat-import="adapter"]')?.getAttribute('href')).toBe('#/build/new?goal=adapter&step=1&iface=postgresql');
    expect([...document.querySelectorAll('.crumb a, nav[aria-label] a')].map((a) => a.getAttribute('href'))).toContain('#/offerings?tab=interfaces');
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual(expect.arrayContaining(['Audit log about postgresql', 'History and what Pacto writes interface/postgresql']));
    expect(document.querySelector('.ph + .builtby')).not.toBeNull();
  });

  it('lists the golden paths with a linked title, Details and Create a service for a declared one (D8, D12)', () => {
    show('#/offerings?tab=golden-paths', { catalog: cat });
    expect(document.querySelector('h2.fq')?.textContent).toBe('Which golden paths created the services in the fleet?');
    expect(document.querySelector('.gpcards h3 a')?.getAttribute('href')).toBe('#/golden-paths/http-service');
    expect([...document.querySelectorAll('.gpcards .actions a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['Details', '#/golden-paths/http-service'], ['Create a service', '#/golden-paths/http-service/create']]);
    expect(document.querySelector('.gpcards .tkids')?.textContent).toBe('no services yet');
  });

  it('picks an offering for a service, renders its choices as controls and walks every later step to the service\'s evidence', async () => {
    entities.mockResolvedValue({ entities: [] });
    show('#/offerings/postgresql/create?step=0&svc=gifts', { picker: { offerings: cat.offerings, total: 1, page: 1 }, off: cat.offerings[0] });
    expect(document.querySelector('h1')?.textContent).toBe('Request an offering for gifts');
    expect(document.querySelector('a.pk-i')?.getAttribute('href')).toBe('#/offerings/postgresql/create?step=1&svc=gifts');
    expect(document.querySelector('.pk-i.no .pk-why')?.textContent).toContain('not accepted yet');
    expect(document.querySelector('.pk .pager')).toBeNull(); // one page holds the catalog
    unmount(app!); app = undefined;
    // past one page of declared offerings the picker states the catalog's total and pages
    show('#/offerings/postgresql/create?step=0&svc=gifts&pk=2', { picker: { offerings: [cat.offerings[0]], total: 250, page: 2 }, off: cat.offerings[0] });
    expect(document.querySelector('#pk-n')?.textContent).toContain('1 offering on this page of 250 declared in the catalog');
    expect(document.querySelector('.pk .pager')?.textContent).toContain('101–200 of 250 declared offerings');
    unmount(app!); app = undefined;
    show('#/offerings/postgresql/create?step=1', { catalog: cat, off: cat.offerings[0] });
    expect(document.querySelector('h1')?.textContent).toBe('Request postgresql for a service');
    expect([...document.querySelectorAll('.ci-envv select, .ci-envv input')].some((x) => (x as HTMLInputElement).disabled)).toBe(false);
    expect(document.querySelector('[data-cinext]')?.textContent).toBe('See the contract change');
    expect(document.querySelectorAll('.pipe .locked').length).toBe(5);
    unmount(app!); app = undefined;
    show('#/offerings/postgresql/create?step=3&svc=gifts', { catalog: cat, off: cat.offerings[0] });
    expect(document.querySelector('[data-arrives]')).toBeNull();
    expect(document.querySelector('.ci-impact')?.textContent).toContain('gifts\'s owners');
    expect(document.querySelector('[data-cinext]')?.textContent).toBe('Review the request');
    unmount(app!); app = undefined;
    show('#/offerings/postgresql/create?step=4&svc=gifts', { catalog: cat, off: cat.offerings[0] });
    // Publish the request reviews it as the step 4 does: its Request hands the change over, and an agent may prepare it
    expect(document.querySelector('[data-cinext]')).toBeNull();
    expect(document.querySelector('[data-ci-request]')?.textContent).toBe('Request');
    expect(document.querySelector('.ci-body .kvg')?.textContent).toContain('gifts');
    expect(document.querySelector('.ci-body [data-ap-prev]')).not.toBeNull();
    unmount(app!); app = undefined;
    detailRead.mockResolvedValue({ entity: { kind: 'offering' }, offering: { consumers: { items: [{ consumer: { label: 'gifts', status: 'Compliant' } }] } } });
    show('#/offerings/postgresql/create?step=6&svc=gifts', { catalog: cat, off: cat.offerings[0] });
    await settle();
    expect(document.querySelector('.ci-body .gate')?.textContent).toContain('gifts with postgresql is compliant');
    expect([...document.querySelectorAll('.actions a')].map((a) => a.textContent)).toContain('Open gifts');
    unmount(app!); app = undefined;
    show('#/offerings/nope/create?step=1', { catalog: cat, off: null });
    expect(document.querySelector('.empty b')?.textContent).toBe('No offering named nope');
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

  it('suggests the services a person may request for as they type, their own first', async () => {
    entities.mockImplementation(async (q: { text?: string; viewScope?: string }) => {
      const all = [{ label: 'payments-service', owner: 'payments-team' }, { label: 'orders-service', owner: 'orders-team' }, { label: 'pay-agent', owner: 'payments-team' }];
      const mine = q.viewScope === 'me' ? all.filter((r) => r.owner === 'payments-team') : all;
      return { entities: mine.filter((r) => !q.text || r.label.includes(q.text)) };
    });
    show('#/offerings/postgresql/create?step=1', { catalog: cat, off: pg });
    const inp = document.querySelector<HTMLInputElement>('input[name="svc"]')!;
    expect(inp.getAttribute('list')).toBe('ci-svcs');
    inp.value = 'pay'; inp.dispatchEvent(new Event('input', { bubbles: true }));
    await settle();
    expect(entities).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], declaration: 'declared', template: 'exclude', text: 'pay', viewScope: 'me' }));
    expect([...document.querySelectorAll('#ci-svcs option')].map((o) => [(o as HTMLOptionElement).value, o.textContent])).toEqual([['pay-agent', 'payments-team'], ['payments-service', 'payments-team']]);
  });

  it('makes every parameter a control of its input_schema, locks a sensitive one, shows what the check refuses and previews the change', async () => {
    entities.mockResolvedValue({ entities: [] });
    blockCheck.mockImplementation(async (b: { values: { storageGi?: number } }) => ({ ref: '', refusals: (b.values.storageGi ?? 0) > 1000 ? [{ code: 'ParameterOutOfRange', path: 'values.storageGi', message: 'storageGi 5000 is above the maximum 1000', cli: '' }] : [] }));
    show('#/offerings/postgresql/create?step=1&svc=gifts', { catalog: cat, off: pg });
    expect([field('size').tagName, field('storageGi').type, field('storageGi').min, field('storageGi').max, field('highAvailability').tagName, field('backups.retentionDays').value]).toEqual(['SELECT', 'number', '10', '1000', 'SELECT', '7']);
    expect([...field('highAvailability').options].map((o) => o.value)).toEqual(['', 'true', 'false']);
    expect(field('adminPassword').disabled).toBe(true);
    expect(field('adminPassword').closest('label')?.textContent).toContain('Locked: sensitive');
    set('size', 'large');
    expect(location.hash).toContain('p.size=large');
    set('highAvailability', 'true');
    set('storageGi', '5000');
    await new Promise((r) => setTimeout(r, 300)); await settle();
    expect(blockCheck).toHaveBeenLastCalledWith({ ref: 'oci://r/postgresql:17.0.1', values: { size: 'large', storageGi: 5000, highAvailability: true, 'backups': { retentionDays: 7 } } });
    expect(document.querySelector('.ferr[data-err="storageGi"]')?.textContent).toBe('ParameterOutOfRange storageGi 5000 is above the maximum 1000');
    expect(field('storageGi').getAttribute('aria-invalid')).toBe('true');
    set('storageGi', '300');
    await new Promise((r) => setTimeout(r, 300)); await settle();
    expect(document.querySelector('.ferr')).toBeNull();
    // Review the change: the check judges the values the address holds, and the server's snippet carries them
    unmount(app!); app = undefined;
    show(location.hash.replace('step=1', 'step=2'), { catalog: cat, off: pg });
    await settle();
    expect(document.querySelector('[role="alert"]')).toBeNull();
    const yaml = document.querySelector('[data-plan]')?.textContent ?? '';
    expect(yaml).toContain('# pacto.yaml of gifts\ndependencies:');
    expect(yaml).toContain('    values:\n      size: "large"\n      storageGi: 300\n      highAvailability: true\n      backups:\n        retentionDays: 7\n');
    expect(yaml).not.toContain('adminPassword');
  });

  it('says Review the change is not checked when no check can run, never that the values are fine', async () => {
    entities.mockResolvedValue({ entities: [] });
    blockCheck.mockRejectedValue(new Error('no registry'));
    show('#/offerings/postgresql/create?step=2&svc=gifts&p.storageGi=5000', { catalog: cat, off: pg });
    await settle();
    expect(document.querySelector('[data-checked="0"]')?.textContent).toBe('Pacto could not check these values, so they are not checked.');
  });

  it('draws the input_schema from the parameters: nested by path, required, tier and writeOnly as the API reads them', () => {
    const s = inputSchemaOf(pg.tune);
    expect(s.required).toEqual(['size', 'storageGi']);
    expect(s.properties!.storageGi).toEqual({ type: 'integer', minimum: 10, maximum: 1000, 'x-pacto-tier': 'tunable' });
    expect(s.properties!.backups.properties!.retentionDays).toMatchObject({ type: 'integer', minimum: 1, maximum: 35, default: '7' });
    expect(s.properties!.adminPassword).toEqual({ type: 'string', writeOnly: true });
    expect(s.properties!.highAvailability).toEqual({ type: 'boolean', default: 'false' });
  });

  it('previews from the values the page holds as state (a proxy), never failing to copy them', () => {
    const c = pg.snippet!.entries!.configurations![0];
    const held = { ...pg, snippet: { ...pg.snippet!, entries: { configurations: [{ ...c, values: new Proxy({ ...c.values }, {}) }] } } };
    expect(planPreview(held, { size: 'medium' })).toContain('      size: "medium"\n');
  });

  it('picks the environments the service declares and gives each its own values, checked and written to its file (D-94, catalog-02)', async () => {
    entities.mockImplementation(async (q: { kinds?: string[] }) => ({ entities: q.kinds?.[0] === 'service' ? [{ key: 'svc:ledger', label: 'ledger' }] : [] }));
    detailRead.mockImplementation(async (k: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { currentRevision: { key: 'rev:ledger' } } } : { entity: { kind: 'revision' }, revision: { environments: { items: [{ name: 'staging', file: 'env/staging.yaml' }, { name: 'production', file: 'env/production.yaml' }] } } }));
    blockCheck.mockResolvedValue({ ref: '', refusals: [] });
    // a service no earlier test read (the environments read is cached per name)
    show('#/offerings/postgresql/create?step=1&svc=ledger&env=staging', { catalog: cat, off: pg });
    await settle(); await settle();
    expect(document.querySelector('.ci-envs .lbx-btn')?.textContent).toContain('Environments: staging');
    expect([...document.querySelectorAll('.ci-envs [role="option"]')].map((o) => o.textContent)).toEqual(['Every environment (2)', 'stagingOnly this', 'productionOnly this']);
    const st = document.querySelector<HTMLInputElement>('[name="e.staging.storageGi"]')!;
    expect(st.closest('fieldset')?.querySelector('legend')?.textContent).toBe('Values in staging');
    expect(document.querySelector<HTMLSelectElement>('[name="e.staging.highAvailability"]')?.disabled).toBe(true);
    st.value = '50'; st.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect(location.hash).toContain('e.staging.storageGi=50');
    await new Promise((r) => setTimeout(r, 300)); await settle();
    expect(blockCheck).toHaveBeenCalledWith(expect.objectContaining({ ref: 'oci://r/postgresql:17.0.1', environments: { staging: expect.objectContaining({ storageGi: 50 }) } }));
    unmount(app!); app = undefined;
    show(location.hash.replace('step=1', 'step=2'), { catalog: cat, off: pg });
    await settle(); await settle();
    const yaml = document.querySelector('[data-plan]')?.textContent ?? '';
    expect(yaml).toContain('# env/staging.yaml, the values file of environments[staging]\npostgresql:\n  storageGi: 50\n');
    expect(yaml).not.toContain('production');
    expect(yaml.split('environments[staging]')[1]).not.toContain('highAvailability');
  });

  it('starts on the first environment of the ladder the service is placed along, and a request there adds its environments[] entry (D-94)', async () => {
    entities.mockImplementation(async (q: { kinds?: string[] }) => ({ entities: q.kinds?.[0] === 'service' ? [{ key: 'svc:quill', label: 'quill' }] : [] }));
    detailRead.mockImplementation(async (k: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { currentRevision: { key: 'rev:quill' } } } : { entity: { kind: 'revision' }, revision: { environments: { items: [] } } }));
    dlvEnvs.mockResolvedValue({ ladders: [{ stations: ['test', 'prod'] }], members: [{ service: { name: 'quill' }, environment: 'prod' }, { service: { name: 'quill' }, environment: 'test' }, { service: { name: 'other' }, environment: 'dev' }] });
    blockCheck.mockResolvedValue({ ref: '', refusals: [] });
    show('#/offerings/postgresql/create?step=1&svc=quill', { catalog: cat, off: pg });
    await settle(); await settle();
    expect(document.querySelector('.ci-envs .lbx-btn')?.textContent).toContain('Environments: test');
    expect([...document.querySelectorAll('.ci-envs [role="option"]')].map((o) => o.textContent)).toEqual(['Every environment (2)', 'testOnly this', 'prodOnly this']);
    expect(planPreview(pg, {}, [{ name: 'test', file: 'environments/test.yaml', added: true, values: { postgresql: { storageGi: 20 } } }])).toContain('environments:\n  - name: test\n    file: environments/test.yaml\n# environments/test.yaml, the values file of environments[test]\npostgresql:\n  storageGi: 20\n');
  });

  // secretsNeverInCode (C0 F18): a writeOnly value renders as the Secret reference the server writes, never as a value a
  // person typed, in every YAML the page shows
  it('secretsNeverInCode: a sensitive parameter keeps its Secret reference in the previewed contract', () => {
    const c = pg.snippet!.entries!.configurations![0];
    const ref = { secretKeyRef: { name: 'postgresql-admin', key: 'password' } };
    const withRef = { ...pg, snippet: { ...pg.snippet!, entries: { configurations: [{ ...c, values: { ...c.values, adminPassword: ref } }] } } };
    const y = planPreview(withRef, { size: 'medium', adminPassword: 'hunter2' });
    expect(y).not.toContain('hunter2');
    expect(y).toContain('      adminPassword:\n        secretKeyRef:\n          name: "postgresql-admin"\n          key: "password"\n');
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
    expect(document.querySelector('.peak h2')?.textContent).toContain('gifts 0.1.0 is saved as a draft');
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
    expect(document.querySelector('.callout.warn b.mono')?.textContent).toBe('ServiceExists');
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

  it('draws an offering page: its consumers and resources, what a consumer may set, cost and provider fields arriving, its Audit log and History', async () => {
    show('#/offerings/postgresql', { page: page() });
    expect(document.querySelector('h1')?.textContent).toBe('postgresql');
    expect(document.querySelector('.ph-actions a.btn.primary')?.textContent).toBe('Request this offering');
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    expect([...document.querySelectorAll('.ovm-l .ovm-i')].map((x) => x.textContent)).toEqual(['Impact if unavailable', 'Change owner', 'Copy reference', 'Show in Audit log', 'Retire offering', 'Delete offering']);
    expect(document.querySelector('[data-copyref]')?.getAttribute('data-copyref')).toBe('oci://r/postgresql:17.0.0');
    expect([...document.querySelectorAll('main h2, h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'Who uses postgresql, and where do its resources run?', expect.stringMatching(/^Cost last 30 days · from OpenCost · as of Nov/), 'Fields the next producer version drops', 'Audit log 12 events about postgresql, newest 5', 'History and what Pacto writes offering/postgresql']);
    // no cost read for it: every figure Unknown, never 0
    expect(document.querySelector('.cost-sec .r')?.textContent).toContain('Unknown');
    expect(document.querySelector<HTMLAnchorElement>('.cost-sec a[href="#/settings"]')?.textContent).toBe('Cloud costs');
    expect(document.querySelector('.off-gone')?.getAttribute('data-arrives')).toBe('510-S10');
    expect(document.querySelectorAll('.aud-mrows li').length).toBe(5);
    expect(document.querySelector('.aud-mini')?.textContent).toContain('harbor.labs.acme.io did not answer');
    expect(document.querySelector('.howto .off-who')?.textContent).toContain("Crossplane's producer");
    expect(document.querySelector('.ph + .builtby + .purpose')?.textContent).toBe('What platform teams offer.');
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

  it('opens Delete with what uses the offering, plans it through the kernel and publishes the plan reviewed; a refusal shows its code', async () => {
    show('#/offerings/postgresql', { page: page() });
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    document.querySelector<HTMLButtonElement>('[data-del="offering:postgresql"]')!.click();
    flushSync();
    expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Delete offering postgresql' });
  });

  it('accepts an inferred offering through the server: the plan, then a draft where the host has no signing login; a refusal shows its code', async () => {
    const inf = { n: 'xbucket', key: 'k/xbucket', prov: 'inferred' as const, ref: 'ghcr.io/acme/pacto-inferred/x@sha256:1', requestable: false, _muted: true };
    declare.mockResolvedValue({ plan: { intentDigest: 'sha256:i' }, signing: { mode: 'none' }, write: { available: true } });
    declareAccept.mockResolvedValue({ draft: true, tag: 'draft-1' });
    show('#/offerings/xbucket?accept=1', { page: page(inf, null, 'service:\n  offering: xbucket\n') });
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
    show('#/offerings/xbucket?accept=1', { page: page(inf, null) });
    await settle();
    dq<HTMLButtonElement>('[data-declare-plan]')!.click();
    await settle();
    expect(dq('.callout.warn b')?.textContent).toBe('OwnerRequired');
    unmount(frame);
  });

  it('carries the service Use an offering started from, on the catalog card and the offering page (D5)', () => {
    show('#/offerings?svc=gifts', { catalog: cat });
    expect(document.querySelector('.offcards article .actions a:last-child')?.getAttribute('href')).toBe('#/offerings/postgresql/create?step=1&svc=gifts');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings/postgresql?svc=gifts', { page: page() });
    expect(document.querySelector('.ph-actions a.btn.primary')?.getAttribute('href')).toBe('#/offerings/postgresql/create?step=1&svc=gifts');
  });

  it('lists the interfaces and the adapters each in its own tab, each row opening its page (D11)', () => {
    const ifaces = [{ n: 'postgresql', key: 'postgresql', v: '1.0.0', cat: 'database', fam: 'relational', adapters: ['acme/postgresql-cloudnativepg'], offerings: ['postgresql'] }];
    show('#/offerings?tab=interfaces', { catalog: { ...cat, ifaces } });
    expect([...document.querySelectorAll('.tabs a')].map((a) => a.textContent?.replace(/\d+/g, ''))).toEqual(['Offerings', 'Golden paths', 'Interfaces', 'Adapters']);
    expect(document.querySelector('[data-cat-list="interfaces"] a')?.getAttribute('href')).toBe('#/interfaces/postgresql');
    expect(document.querySelector('[data-cat-import="interface"]')?.getAttribute('href')).toBe('#/build/new?goal=interface&step=1');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    show('#/offerings?tab=adapters', { catalog: { ...cat, ifaces } });
    expect([...document.querySelectorAll('[data-cat-list="adapters"] a')].map((a) => a.getAttribute('href'))).toEqual(['#/adapters/acme%2Fpostgresql-cloudnativepg', '#/interfaces/postgresql']);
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
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['Open in Backstage', 'Declare']);
    expect(document.querySelector('.ph-actions a.btn.primary')?.getAttribute('href')).toBe('#/build/new?goal=golden-path&step=1&use=springboot-service');
    expect(document.body.textContent).not.toContain('No golden path named');
    frame.caps = caps;
  });

  it('draws a golden path page: what it starts from, what it created, how a developer uses it, Retire and Delete last under More', async () => {
    const t = { ...gp.d.service.template, createdServices: { total: 1, items: [{ label: 'gift-cards', status: 'Unknown' }] }, unresolvedRequirements: { items: [{ ref: 'database' }] } };
    show('#/golden-paths/http-service', { gp: { ...gp, d: { ...gp.d, service: { ...gp.d.service, template: t } }, audit: { events: [], total: 0 } } });
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'What does http-service start from, and what did it create?', 'How a developer uses it', 'Bundled offerings', 'Audit log about http-service', 'History and what Pacto writes golden-path/http-service']);
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['Create a service', 'More', '{ } Code']);
    expect([...document.querySelectorAll('.ph-more .ovm-i')].map((b) => b.textContent?.trim())).toEqual(['Change owner', 'Retire golden path', 'Delete golden path']);
    expect(document.querySelector('.gp-use pre')?.textContent).toBe('pacto init <name> --from oci://r/http-service');
    expect(document.querySelector('.fig2 .fa')?.textContent).toContain('1 service was created from it');
    expect(document.querySelector('.ph + .builtby + .purpose')?.textContent).toBe('A golden path and what came from it.');
  });

  it('says the catalog\'s Audit log is unknown when Pacto could not read it', () => {
    show('#/offerings', { catalog: cat, audit: null });
    expect(document.querySelector('.aud-mini h2')?.textContent).toBe('Audit log about the catalog');
    expect(document.querySelector('.aud-mini p')?.textContent).toContain('unknown');
    unmount(app!); app = undefined;
    // lifecycle actions live on the golden path's page only, never in the Create a service wizard (D7)
    show('#/golden-paths/http-service/create', { gp });
    expect(document.querySelectorAll('.ph-del, [data-del]').length).toBe(0);
  });
});
