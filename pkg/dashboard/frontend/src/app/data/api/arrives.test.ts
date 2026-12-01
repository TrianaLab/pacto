import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const api = vi.hoisted(() => ({
  deliveryEnvironments: vi.fn(),
  fleetEntities: vi.fn(),
  audit: vi.fn(),
  fleetOverview: vi.fn(),
  fleetProviders: vi.fn(),
  capabilities: vi.fn(),
  blockPlan: vi.fn(),
  blockPublish: vi.fn(),
}));
vi.mock('../../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../../lib/api.ts')>()), api }));

import { load, factsOf, ARRIVES, stepOf, goalOf, mapOf, mapYaml, type PlatformMap } from './arrives.ts';
import { ApiError } from '../../../lib/api.ts';
import { resetCore } from '../core.ts';
import Page from '../../views/arrives/Page.svelte';
import { route as resolve, type Route } from '../../router.ts';

const at = (hash: string) => { const r = resolve(hash); if (r.kind !== 'area') throw new Error(hash + ' is not ported'); return r.route as Route; };
const meta = { asOf: '2026-11-30T10:00:00Z', completeness: 'complete' };
const ENV = {
  environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [],
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'approval', rule: '1 approval', state: 'pass', stages: 1 }] }] }],
};

describe('the arrives-with routes (M10)', () => {
  beforeEach(() => { resetCore(); for (const f of Object.values(api)) f.mockReset(); document.body.innerHTML = ''; });

  it('names every arrival in product words and never by an issue number alone', () => {
    for (const a of Object.values(ARRIVES)) {
      expect(a.text).toMatch(/ arrives? with the [a-z]/);
      expect(a.text).not.toMatch(/#?\d{3}|S\d+/);
      expect(a.story).toMatch(/^\d{3}-S\d+$/);
    }
  });

  it('reads the platform map from the ladders of the environments read and the catalog', async () => {
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [{ label: 'postgres', key: 'offering:postgres' }], count: 1, total: 1, meta });
    const p = await load(at('#/build'));
    const m = p.map as NonNullable<PlatformMap>;
    expect(m.rungs.map((r) => r.id)).toEqual(['dev', 'prod']);
    expect(m.ladders[0]).toMatchObject({ id: 'web', path: ['dev', 'prod'] });
    expect(m.gates).toEqual([{ type: 'approval', label: expect.any(String), steps: 1 }]);
    expect((p.cat as { offerings: { n: string }[] }).offerings.map((o) => o.n)).toContain('postgres');
    expect(mapYaml(m)).toContain('path: [dev, prod]');
    expect(mapYaml(m)).toContain('"dev -> prod": [approval]');
  });

  it('leaves a read that fails unknown instead of failing the page', async () => {
    api.deliveryEnvironments.mockRejectedValue(new Error('403'));
    api.fleetEntities.mockRejectedValue(new Error('down'));
    expect(await load(at('#/build'))).toEqual({ map: null, cat: null });
  });

  it('plans the map through POST /api/block/plan and shows the refusal the kernel answers', async () => {
    api.blockPlan.mockRejectedValue(Object.assign(new ApiError(422, 'ladder blocks arrive with the declarative platform update', 'KindNotPlanned')));
    const m = mapOf({ ...ENV, ...meta } as never);
    const app = mount(Page, { target: document.body, props: { route: at('#/build?cv=impact'), map: m, cat: null } });
    await vi.waitFor(() => expect(document.body.textContent).toContain('KindNotPlanned'));
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder', name: 'platform-map' }));
    expect(document.body.querySelector('.cv-life [aria-disabled="true"]')?.textContent).toBe('Publish');
    unmount(app);
  });

  it('publishes a clean plan by its intent digest', async () => {
    api.blockPlan.mockResolvedValue({ kind: 'ladder', name: 'platform-map', declarations: 'kind: Ladder', intentDigest: 'sha256:abc', refusals: [] });
    api.blockPublish.mockResolvedValue({ ref: 'oci://reg/platform/map:0.1.0', draft: false });
    const app = mount(Page, { target: document.body, props: { route: at('#/build?cv=impact'), map: mapOf({ ...ENV, ...meta } as never), cat: null } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-cvpublish]')).toBeTruthy());
    (document.body.querySelector('[data-cvpublish]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(document.body.textContent).toContain('Published oci://reg/platform/map:0.1.0'));
    expect(api.blockPublish).toHaveBeenCalledWith(expect.objectContaining({ intentDigest: 'sha256:abc', kind: 'ladder' }));
    unmount(app);
  });

  it('opens the inspector on a palette tile', () => {
    const app = mount(Page, { target: document.body, props: { route: at('#/build'), map: mapOf({ ...ENV, ...meta } as never), cat: null } });
    flushSync();
    expect(document.body.querySelector('#cvs-h')?.textContent).toBe('Map summary');
    (document.body.querySelector('[data-gtile="approval"]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('#cvs-h')?.textContent).toContain('approval');
    expect(document.body.querySelector('#cvb')?.classList.contains('open')).toBe(true);
    unmount(app);
  });

  it('reads the registries, the installation and what Pacto found; vulnerabilities and repositories read nothing', async () => {
    api.audit.mockResolvedValue({ registries: [{ registry: 'ghcr.io/o', state: 'unknown', events: 0 }], facets: { kinds: [{ value: 'contract', count: 3 }] }, total: 3, hidden: 1, ...meta });
    expect((await load(at('#/build/registry'))).registry).toMatchObject({ total: 3, hidden: 1, kinds: [{ value: 'contract', count: 3 }] });
    api.fleetOverview.mockResolvedValue({ summary: { services: 9, inferredServices: 4, goldenPaths: 2 }, meta });
    api.fleetProviders.mockRejectedValue(new Error('down'));
    expect((await load(at('#/welcome'))).found).toEqual({ services: 9, inferred: 4, goldenPaths: 2, providers: [], ...meta });
    expect(await load(at('#/vulnerabilities/CVE-1'))).toEqual({});
    expect(await load(at('#/repositories/github.com/o/r'))).toEqual({});
  });

  it('says unknown for an installation fact the host has not read, never a default', () => {
    const f = (x: object) => ({ provenance: 'host', source: 'chart', completeness: 'unknown', asOf: null, ...x });
    const facts = factsOf({ profile: f({ value: null }), registry: f({ value: 'ghcr.io/o' }), delivery: f({ enabled: null, appliers: [] }), provisioning: f({ engine: 'unknown' }), mcp: f({ served: true }), clusters: f({}) } as never);
    expect(facts.map((x) => [x.label, x.value])).toEqual([['profile', 'unknown'], ['registry', 'ghcr.io/o'], ['delivery', 'unknown'], ['provisioning', 'unknown'], ['MCP endpoint', 'served']]);
  });

  it('keeps the create step between 1 and 4 and knows the goals', () => {
    expect(stepOf(new URLSearchParams('step=9'))).toBe(4);
    expect(stepOf(new URLSearchParams('step=x'))).toBe(1);
    expect(goalOf(new URLSearchParams('goal=offer'))?.[1]).toBe('Offer something to teams');
    expect(goalOf(new URLSearchParams('goal=nope'))).toBeUndefined();
  });

  it('draws each route with the arrives-with block naming its story, and API strings as text', () => {
    const draw = (hash: string, data: object = {}) => { const app = mount(Page, { target: document.body, props: { route: at(hash), ...data } }); flushSync(); const h = document.body.innerHTML; unmount(app); document.body.innerHTML = ''; return h; };
    expect(draw('#/settings')).toContain('data-arrives="511-S9"');
    expect(draw('#/vulnerabilities/CVE-1')).toContain('data-arrives="515-S15"');
    expect(draw('#/repositories/github.com/o/r')).toContain('data-arrives="508-S9"');
    expect(draw('#/build/new?goal=gate&step=2')).toContain('data-arrives="510-S10"');
    const h = draw('#/build?list=1', { map: mapOf({ ...ENV, ladders: [{ ...ENV.ladders[0], name: '<img src=x>' }], ...meta } as never), cat: null });
    expect(h).toContain('&lt;img src=x&gt;');
    expect(h).not.toContain('<img src=x>');
    expect(h).toContain('Pacto could not read the catalog: its offerings are unknown, not none.');
  });
});
