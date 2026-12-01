import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const api = vi.hoisted(() => ({
  deliveryEnvironments: vi.fn(),
  fleetEntities: vi.fn(),
  audit: vi.fn(),
  fleetOverview: vi.fn(),
  fleetProviders: vi.fn(),
  capabilities: vi.fn(),
}));
vi.mock('../../../lib/api.ts', () => ({ api }));

import { load, factsOf, ARRIVES, stepOf, goalOf } from './arrives.ts';
import { resetCore } from '../core.ts';
import Page from '../../views/arrives/Page.svelte';
import { route as resolve, type Route } from '../../router.ts';

const at = (hash: string) => { const r = resolve(hash); if (r.kind !== 'area') throw new Error(hash + ' is not ported'); return r.route as Route; };
const meta = { asOf: '2026-11-30T10:00:00Z', completeness: 'complete' };

describe('the arrives-with routes (M10)', () => {
  beforeEach(() => { resetCore(); for (const f of Object.values(api)) f.mockReset(); document.body.innerHTML = ''; });

  it('names every arrival in product words and never by an issue number alone', () => {
    for (const a of Object.values(ARRIVES)) {
      expect(a.text).toMatch(/ arrives? with the [a-z]/);
      expect(a.text).not.toMatch(/#?\d{3}|S\d+/);
      expect(a.story).toMatch(/^\d{3}-S\d+$/);
    }
  });

  it('reads the platform map from the environments and the offerings', async () => {
    api.deliveryEnvironments.mockResolvedValue({ environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [{ label: 'postgres', key: 'offering:postgres' }], count: 1, meta });
    const p = await load(at('#/build'));
    expect(p.envs).toEqual({ names: ['dev', 'prod'], tiers: { prod: 'prod' }, ...meta });
    expect(p.offerings).toEqual({ items: [{ name: 'postgres', href: '#/offerings/offering%3Apostgres' }], count: 1, ...meta });
  });

  it('leaves a read that fails unknown instead of failing the page', async () => {
    api.deliveryEnvironments.mockRejectedValue(new Error('403'));
    api.fleetEntities.mockRejectedValue(new Error('down'));
    expect(await load(at('#/build'))).toEqual({ envs: null, offerings: null });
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
    const h = draw('#/build', { envs: { names: ['<img src=x>'], tiers: {}, ...meta }, offerings: null });
    expect(h).toContain('&lt;img src=x&gt;');
    expect(h).not.toContain('<img src=x>');
    expect(h).toContain('Pacto could not read the offerings: unknown, not none.');
  });
});
