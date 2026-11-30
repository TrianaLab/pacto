import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const plan = vi.fn();
const accept = vi.fn();
vi.mock('../../../lib/api.ts', () => ({ api: { fleetCreateService: (b: unknown) => plan(b), fleetCreateServiceAccept: (b: unknown) => accept(b) } }));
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
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; plan.mockReset(); accept.mockReset(); });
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
});
