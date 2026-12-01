import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const plan = vi.fn();
const accept = vi.fn();
const declare = vi.fn();
const declareAccept = vi.fn();
vi.mock('../../../lib/api.ts', () => ({ api: { fleetCreateService: (b: unknown) => plan(b), fleetCreateServiceAccept: (b: unknown) => accept(b), fleetDeclare: (b: unknown) => declare(b), fleetDeclareAccept: (b: unknown) => declareAccept(b) } }));
const { ui } = await import('../../ui.svelte.ts');
const { default: Area } = await import('./Area.svelte');
const { route } = await import('../../router.ts');
import type { Catalog, Off } from '../../data/api/offerings.ts';

const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };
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
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; ui.dialog = null; for (const f of [plan, accept, declare, declareAccept]) f.mockReset(); });
  const show = (hash: string, props: Record<string, unknown>) => {
    location.hash = hash;
    const r = route(hash);
    if (r.kind !== 'area') throw new Error('not an area: ' + hash);
    app = mount(Area, { target: document.body, props: { route: r.route, ...props } });
    flushSync();
  };

  it('draws each offering as its shape, the inferred one muted and only for review, and says a partial catalog leaves gaps', () => {
    show('#/offerings', { catalog: cat });
    const cards = [...document.querySelectorAll('.offcards article')];
    expect(cards.map((a) => a.querySelector('h3 a')?.textContent)).toEqual(['postgresql', 'xbucket']);
    expect(cards[0].querySelector('.tag')?.textContent).toBe('declared, publisher ci@acme');
    expect([...cards[0].querySelectorAll('.actions a')].map((a) => a.textContent)).toEqual(['Details', 'Request (preview)']);
    expect(cards[1].className).toContain('muted');
    expect([...cards[1].querySelectorAll('.actions a')].map((a) => a.getAttribute('href'))).toEqual(['#/offerings/xbucket', '#/offerings/xbucket?accept=1']);
    expect(cards[1].querySelector('dfn.term')?.getAttribute('data-term')).toBe('xrd');
    expect(document.querySelector('.shape .opt.def')?.textContent).toBe('small');
    expect(document.querySelector('[data-partial]')?.textContent).toContain('unknown');
    expect(document.querySelector('.bk-newo')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1');
    expect(document.querySelector('.ph + .builtby')).not.toBeNull();
  });

  it('lists the golden paths with Create service for a declared one', () => {
    show('#/offerings?tab=golden-paths', { catalog: cat });
    expect(document.querySelector('h2.fq')?.textContent).toBe('Which golden paths created the services in the fleet?');
    expect(document.querySelector('.gpcards .actions a')?.getAttribute('href')).toBe('#/golden-paths/http-service/create');
    expect(document.querySelector('.gpcards .tkids')?.textContent).toBe('no services yet');
  });

  it('picks an offering for a service, renders its choices read-only and says the change arrives with the platform builder', () => {
    show('#/offerings/postgresql/create?step=0&svc=gifts', { catalog: cat, off: cat.offerings[0] });
    expect(document.querySelector('h1')?.textContent).toBe('Use an offering in gifts');
    expect(document.querySelector('a.pk-i')?.getAttribute('href')).toBe('#/offerings/postgresql/create?step=1&svc=gifts');
    expect(document.querySelector('.pk-i.no .pk-why')?.textContent).toContain('not accepted yet');
    unmount(app!); app = undefined;
    show('#/offerings/postgresql/create?step=1', { catalog: cat, off: cat.offerings[0] });
    expect(document.querySelector('h1')?.textContent).toBe('Use postgresql in a service');
    expect([...document.querySelectorAll('.ci-envv select, .ci-envv input')].every((x) => (x as HTMLInputElement).disabled)).toBe(true);
    expect(document.querySelector('[data-cinext]')?.textContent).toBe('See the contract change');
    expect(document.querySelectorAll('.pipe .locked').length).toBe(5);
    unmount(app!); app = undefined;
    show('#/offerings/postgresql/create?step=2', { catalog: cat, off: cat.offerings[0] });
    expect(document.querySelector('[data-arrives]')?.textContent).toContain("arrives with the platform builder's plan");
    unmount(app!); app = undefined;
    show('#/offerings/nope/create?step=1', { catalog: cat, off: null });
    expect(document.querySelector('.empty b')?.textContent).toBe('No offering named nope');
  });

  it('publishes a new service: the plan, then a draft when the host has no signing login', async () => {
    plan.mockResolvedValue({ plan: { service: 'gifts', intentDigest: 'sha256:i', revision: 'r1', contract: { text: 'x' }, bundleRepo: 'r/gifts', initCli: 'pacto init gifts' }, offerings: [], signing: { mode: 'none' }, write: { available: true } });
    accept.mockResolvedValue({ draft: true, acceptUrl: '/#/fleet/services/gifts?declare=1', initCli: 'pacto init gifts' });
    show('#/golden-paths/http-service/create', { gp });
    const set = (i: number, v: string) => { const el = document.querySelectorAll<HTMLInputElement>('.form input')[i]; el.value = v; el.dispatchEvent(new Event('input')); };
    set(0, 'gifts'); set(1, 'payments-team'); set(2, 'prod');
    flushSync();
    document.querySelector<HTMLButtonElement>('[data-gpub]')!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith({ path: 'http-service', name: 'gifts', owner: 'payments-team', namespace: 'prod', repository: undefined, intentDigest: undefined });
    expect(accept).toHaveBeenCalledWith(expect.objectContaining({ mode: 'draft', intentDigest: 'sha256:i', revision: 'r1' }));
    expect(document.querySelector('.peak h2')?.textContent).toContain('gifts 0.1.0 is saved as a draft');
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

  it('draws an offering page: its consumers and resources, what a consumer may set, cost and provider fields arriving, its Audit log and History', () => {
    show('#/offerings/postgresql', { page: page() });
    expect(document.querySelector('h1')?.textContent).toBe('postgresql');
    expect(document.querySelector('.ph-actions a.btn.primary')?.textContent).toBe('Use in a service');
    expect([...document.querySelectorAll('.ovm-l .ovm-i')].map((x) => x.textContent)).toEqual(['Copy reference', 'Show in Audit log', 'Retire offering', 'Delete offering']);
    expect(document.querySelector('[data-copyref]')?.getAttribute('data-copyref')).toBe('oci://r/postgresql:17.0.0');
    expect([...document.querySelectorAll('main h2, h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'Who uses postgresql, and where do its resources run?', expect.stringMatching(/^Cost last 30 days · from OpenCost · as of Nov/), 'Fields the next provider version drops', 'Audit log 12 events about postgresql, newest 5', 'History and what Pacto writes offering/postgresql']);
    expect(document.querySelector('.cost-sec')?.getAttribute('data-arrives')).toBe('515-S14');
    expect(document.querySelector('.cost-sec .r')?.textContent).toContain('Unknown');
    expect(document.querySelector('.off-gone')?.getAttribute('data-arrives')).toBe('510-S10');
    expect(document.querySelectorAll('.aud-mrows li').length).toBe(5);
    expect(document.querySelector('.aud-mini')?.textContent).toContain('harbor.labs.acme.io did not answer');
    expect(document.querySelector('.howto .off-who')?.textContent).toContain("Crossplane's provider");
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

  it('opens Delete with what uses the offering and hands over the command: deleting from the page arrives with the platform builder', () => {
    show('#/offerings/postgresql', { page: page() });
    document.querySelector<HTMLButtonElement>('[data-del="offering:postgresql"]')!.click();
    flushSync();
    expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Delete offering postgresql' });
  });

  it('accepts an inferred offering through the server: the plan, then a draft where the host has no signing login; a refusal shows its code', async () => {
    const inf = { n: 'xbucket', key: 'k/xbucket', prov: 'inferred' as const, ref: 'ghcr.io/acme/pacto-inferred/x@sha256:1', requestable: false, _muted: true };
    declare.mockResolvedValue({ plan: { intentDigest: 'sha256:i' }, signing: { mode: 'none' }, write: { available: true } });
    declareAccept.mockResolvedValue({ draft: true, tag: 'draft-1' });
    show('#/offerings/xbucket?accept=1', { page: page(inf, null, 'service:\n  offering: xbucket\n') });
    expect(document.querySelector('.ph-actions a.btn.primary')?.textContent).toBe('Review and accept');
    expect(document.querySelector('.ph-actions .code-btn')).not.toBeNull();
    expect(document.querySelector('.cost-sec')).toBeNull();
    expect([...document.querySelectorAll('.drawer .actions .btn')].map((b) => b.textContent)).toEqual(['Accept and sign', 'Cancel']);
    document.querySelector<HTMLButtonElement>('.drawer .btn.primary')!.click();
    await settle();
    expect(declare).toHaveBeenCalledWith({ serviceKey: 'k/xbucket', offeringAcceptance: { version: '1.0.0', owner: undefined } });
    expect(declareAccept).toHaveBeenCalledWith({ serviceKey: 'k/xbucket', offeringAcceptance: { version: '1.0.0', owner: undefined }, intentDigest: 'sha256:i', mode: 'draft' });
    expect(document.querySelector('.drawer .callout.ok')?.textContent).toContain('draft-1');
    unmount(app!); app = undefined;
    declare.mockResolvedValue({ refusal: { code: 'OwnerRequired', message: 'set the owner' }, signing: { mode: 'none' }, write: { available: true } });
    show('#/offerings/xbucket?accept=1', { page: page(inf, null) });
    document.querySelector<HTMLButtonElement>('.drawer .btn.primary')!.click();
    await settle();
    expect(document.querySelector('.drawer .callout.warn b')?.textContent).toBe('OwnerRequired');
  });

  it('draws a golden path page: what it starts from, what it created, how a developer uses it, Retire and Delete beside its actions', () => {
    const t = { ...gp.d.service.template, createdServices: { total: 1, items: [{ label: 'gift-cards', status: 'Unknown' }] }, unresolvedRequirements: { items: [{ ref: 'database' }] } };
    show('#/golden-paths/http-service', { gp: { ...gp, d: { ...gp.d, service: { ...gp.d.service, template: t } }, audit: { events: [], total: 0 } } });
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'What does http-service start from, and what did it create?', 'How a developer uses it', 'Audit log about http-service', 'History and what Pacto writes golden-path/http-service']);
    expect([...document.querySelectorAll('.ph-actions .btn')].map((b) => b.textContent?.trim())).toEqual(['Use in a service', 'Retire golden path', 'Delete golden path', '{ } Code']);
    expect(document.querySelector('.gp-use pre')?.textContent).toBe('pacto init <name> --from oci://r/http-service');
    expect(document.querySelector('.fig2 .fa')?.textContent).toContain('1 service was created from it');
    expect(document.querySelector('.ph + .builtby + .purpose')?.textContent).toBe('A golden path and what came from it.');
  });

  it('says the catalog\'s Audit log is unknown when Pacto could not read it', () => {
    show('#/offerings', { catalog: cat, audit: null });
    expect(document.querySelector('#audm-h')?.textContent).toBe('Audit log about the catalog');
    expect(document.querySelector('.aud-mini p')?.textContent).toContain('unknown');
    unmount(app!); app = undefined;
    show('#/golden-paths/http-service/create', { gp });
    expect([...document.querySelectorAll('.ph-del')].map((b) => b.textContent)).toEqual(['Retire golden path', 'Delete golden path']);
  });
});
