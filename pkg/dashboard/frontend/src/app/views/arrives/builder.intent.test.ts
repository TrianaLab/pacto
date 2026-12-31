// R18-10 (RC52): a door's intent survives every branch of the builder's picker. Request on an offering opens
// #/build/service?add=<offering>, whose title promises "Add <offering> to …"; starting a new service from scratch (or from a
// golden path) instead of picking one that runs dropped the add, so Review said "Ready to publish" a service without it.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { route, type Route } from '../../router.ts';
vi.mock('../../data/builder/reads.ts', async (orig) => ({ ...(await orig<object>()), catalogWithFacts: async () => ({ offerings: [{ n: 'cache', key: 'offering:cache', v: '1.0.0', prov: 'declared', pub: 'platform', src: '', xrd: false, requestable: true, tune: [] }], offTotal: 1, inferredOff: 0, golden: [], gpTotal: 0, ifaces: [] }) }));
import ServiceBuilder from './ServiceBuilder.svelte';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); localStorage.clear(); sessionStorage.clear(); location.hash = ''; });
const settle = async () => { for (let i = 0; i < 12; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };

describe('the add intent reaches a new service (R18-10)', () => {
  it('Request cache, then start a new service from scratch: the draft holds cache', async () => {
    for (const k of Object.keys(api) as (keyof typeof api)[]) if (typeof api[k] === 'function') (vi.spyOn(api, k as never) as unknown as { mockRejectedValue: (e: Error) => void }).mockRejectedValue(new Error('not read here'));
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [], environmentTiers: {} } as never);
    vi.spyOn(api, 'blockList').mockImplementation((async (q: { kind?: string }) => ({ blocks: q.kind === 'ladder' ? [{ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'test' }] } }] : [] })) as never);
    vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
    const at = '#/build/service?add=cache&from=offerings';
    location.hash = at;
    const host = document.body.appendChild(document.createElement('div'));
    apps.push(mount(ServiceBuilder, { target: host, props: { route: route(at) as unknown as Route } }));
    await settle();
    document.querySelector<HTMLButtonElement>('[data-cb-start="scratch"]')!.click();
    await settle(); await checksIdle(); await settle();
    const said = document.querySelector('[data-cb-msg]')?.textContent ?? '';
    const drawn = [...document.querySelectorAll('[data-cb-node], [data-node], .cb-change, [data-cb-change]')].map((e) => e.textContent).join(' | ');
    expect(`${said} ${drawn}`, 'the add intent was dropped').toMatch(/cache/);
  });
});

// path graph (run 52754829273): Move to… on a block that can stand on no other surface said so through say(), into a status
// line the gone temporary environment's notice had replaced, so the press did nothing visible. The line stands whatever
// notice stands above it
describe('the status line is drawn beside a refusal of the temporary environment', () => {
  it('a builder opened on a temporary environment Pacto cannot read still draws the line say() writes to', async () => {
    for (const k of Object.keys(api) as (keyof typeof api)[]) if (typeof api[k] === 'function') (vi.spyOn(api, k as never) as unknown as { mockRejectedValue: (e: Error) => void }).mockRejectedValue(new Error('not read here'));
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [], environmentTiers: {} } as never);
    vi.spyOn(api, 'blockList').mockImplementation((async (q: { kind?: string }) => ({ blocks: q.kind === 'ladder' ? [{ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'test' }] } }] : [] })) as never);
    vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
    const at = '#/build/service?add=cache&from=offerings&preview=preview-gone';
    location.hash = at;
    const host = document.body.appendChild(document.createElement('div'));
    apps.push(mount(ServiceBuilder, { target: host, props: { route: route(at) as unknown as Route } }));
    await settle();
    document.querySelector<HTMLButtonElement>('[data-cb-start="scratch"]')?.click();
    await settle();
    expect(document.querySelector('[data-cb-pverr]'), 'the temporary environment is refused').not.toBeNull();
    expect(document.querySelector('[data-cb-msg]'), 'the status line stands beside it').not.toBeNull();
  });
});
