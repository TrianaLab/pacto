// A new service drawn in the builder, not published yet, is never read as the published service of its name (own-work
// journey): a golden path's draft carries its template service's name until renamed, and read as that service it took the
// template's base, callers and team and reset the name being typed. Any start whose name a declared service holds is the
// same case, so the scratch start's default name is held by one here. Every read of the published contract (the model,
// its declared environments, its published data blocks) goes through pubScope, so none reads the service detail.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { route, type Route } from '../../router.ts';
import ServiceBuilder from './ServiceBuilder.svelte';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); localStorage.clear(); sessionStorage.clear(); location.hash = ''; });
const settle = async () => { for (let i = 0; i < 12; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };

describe('a new service is never the published service of its name', () => {
  it('a scratch start named like a declared service never reads that service', async () => {
    for (const k of Object.keys(api) as (keyof typeof api)[]) if (typeof api[k] === 'function') (vi.spyOn(api, k as never) as unknown as { mockRejectedValue: (e: Error) => void }).mockRejectedValue(new Error('not read here'));
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [], environmentTiers: {} } as never);
    vi.spyOn(api, 'blockList').mockImplementation((async (q: { kind?: string }) => ({ blocks: q.kind === 'ladder' ? [{ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'test' }] } }] : [] })) as never);
    vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
    // the fleet holds a declared service of every name asked for
    vi.spyOn(api, 'fleetEntities').mockImplementation((async (q: { name?: string }) => ({ entities: q.name ? [{ key: `service:${q.name}`, kind: 'service', label: q.name, declaration: 'declared' }] : [] })) as never);
    const detail = vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('not read here'));
    const at = '#/build/service?env=test';
    location.hash = at;
    const host = document.body.appendChild(document.createElement('div'));
    apps.push(mount(ServiceBuilder, { target: host, props: { route: route(at) as unknown as Route } }));
    await settle();
    document.querySelector<HTMLButtonElement>('[data-cb-start="scratch"]')!.click();
    await settle(); await checksIdle(); await settle();
    const name = document.querySelector<HTMLInputElement>('[name="svc.name"]')?.value ?? '';
    expect(name, 'the scratch start drew a new service').not.toBe('');
    const read = detail.mock.calls.filter(([kind, key]) => kind === 'service' && key === `service:${name}`);
    expect(read, `the new service ${name} was read as the published one`).toEqual([]);
  });
});

describe('a new service removed from the builder', () => {
  // cold test 3 lane J (service-builder.spec "a new service deleted from the builder"): its Remove leaves the builder at
  // Which service? and says the service is gone, in the words a service deleted elsewhere leaves (goneSaid)
  it('says it was deleted and offers the next step', async () => {
    for (const k of Object.keys(api) as (keyof typeof api)[]) if (typeof api[k] === 'function') (vi.spyOn(api, k as never) as unknown as { mockRejectedValue: (e: Error) => void }).mockRejectedValue(new Error('not read here'));
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [], environmentTiers: {} } as never);
    vi.spyOn(api, 'blockList').mockImplementation((async (q: { kind?: string }) => ({ blocks: q.kind === 'ladder' ? [{ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'test' }] } }] : [] })) as never);
    vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
    const at = '#/build/service?env=test';
    location.hash = at;
    const host = document.body.appendChild(document.createElement('div'));
    apps.push(mount(ServiceBuilder, { target: host, props: { route: route(at) as unknown as Route } }));
    await settle();
    document.querySelector<HTMLButtonElement>('[data-cb-start="scratch"]')!.click();
    await settle(); await checksIdle(); await settle();
    const name = document.querySelector<HTMLInputElement>('[name="svc.name"]')?.value ?? '';
    expect(name, 'the scratch start drew a new service').not.toBe('');
    document.querySelector<HTMLButtonElement>('[data-cb-remove]')!.click();
    await settle(); await settle();
    expect(document.querySelector('[data-cb-msg]')?.textContent).toContain(`${name} was deleted.`);
    expect(document.querySelector('[data-cb-start="scratch"]'), 'the next step: start one').not.toBeNull();
  });
});
