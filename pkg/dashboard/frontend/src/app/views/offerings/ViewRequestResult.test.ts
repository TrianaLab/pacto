import { describe, it, expect, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const boxes = vi.fn(), routes = vi.fn(async () => [] as unknown[]);
vi.mock('../../data/api/databox.ts', () => ({ boxesOf: (s: string) => boxes(s), routesOf: () => routes() }));
let svcEnvs = ['prod'];
vi.mock('../../data/api/offerings.ts', async (orig) => ({ ...(await orig<typeof import('../../data/api/offerings.ts')>()), familyOf: async (o: string) => (o === 'backup' ? 'backup' : 'relational') }));
vi.mock('../../data/api/entity.ts', () => ({ loadIso: async (s: string) => (s === 'edge-gateway' ? { team: 'platform', stages: ['prod'] } : { team: 'payments', stages: svcEnvs, version: '1.8.0', undelivered: '1.9.0' }) }));
const { default: ViewRequestResult } = await import('./ViewRequestResult.svelte');

const page = async (offering: string) => {
  const el = document.createElement('div'); document.body.append(el);
  const c = mount(ViewRequestResult, { target: el, props: { svc: 'payments-webhooks', offering, st: { uses: true, provisioning: [], owner: 'team platform' }, route: { path: '', seg: [], query: new URLSearchParams() } } });
  for (let i = 0; i < 5; i++) { await tick(); await new Promise((r) => setTimeout(r, 0)); }
  flushSync();
  const t = el.querySelector('[data-rq-route]')?.textContent ?? null; unmount(c); el.remove(); return t;
};

describe('the request page', () => {
  it('C8: a route shows its address, the gateway it goes through and whether that gateway\'s owner must accept it', async () => {
    boxes.mockResolvedValue([{ name: 'web', ref: 'r', offering: 'http-route', uses: [], gateway: 'edge-gateway', values: { host: 'webhooks.apps.example.io', path: '/hooks', gateway: 'edge-gateway' } }]);
    expect(await page('http-route')).toBe('web answers at https://webhooks.apps.example.io/hooks through edge-gateway. edge-gateway belongs to team platform, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team platform keeps the shared gateway running for every service that routes through it.');
  });
  it('a route whose environments each set a host says each one', async () => {
    svcEnvs = ['test', 'prod'];
    routes.mockResolvedValueOnce([{ gateway: 'edge-gateway', route: 'web', iface: 'api', host: 'webhooks.apps.example.io', byEnv: { test: 'webhooks.apps.example.io', prod: 'webhooks.prod.apps.example.io' } }]);
    boxes.mockResolvedValue([{ name: 'web', ref: 'r', offering: 'http-route', uses: [], gateway: 'edge-gateway', values: { host: 'webhooks.apps.example.io', path: '/', gateway: 'edge-gateway' } }]);
    try { expect(await page('http-route')).toMatch(/^web answers at https:\/\/webhooks\.apps\.example\.io\/ in test and https:\/\/webhooks\.prod\.apps\.example\.io\/ in prod through edge-gateway\./); } finally { svcEnvs = ['prod']; }
  });
  it('an offering with no address shows none', async () => {
    boxes.mockResolvedValue([{ name: 'db', ref: 'r', offering: 'postgresql', uses: [], gateway: '', values: { size: 'm' } }]);
    expect(await page('postgresql')).toBeNull();
  });
});

// r4 M8: Creating says what it waits for, a placeholder reads as words and the Revision row stays on a reload (no ?ref)
describe('a request that is creating', () => {
  it('names the version it waits for, keeps the Revision row without ?ref and sets no placeholder in code font', async () => {
    boxes.mockResolvedValue([]);
    const el = document.createElement('div'); document.body.append(el);
    const c = mount(ViewRequestResult, { target: el, props: { svc: 'payments-webhooks', offering: 'backup', st: { uses: true, provisioning: [], owner: 'team platform' }, route: { path: '', seg: [], query: new URLSearchParams() } } });
    for (let i = 0; i < 5; i++) { await tick(); await new Promise((r) => setTimeout(r, 0)); }
    flushSync();
    // cold test 12 C13: published and delivered nowhere yet, it waits at Approved, never at Creating
    expect(el.querySelector('.ph-verdict')?.textContent).toMatch(/payments-webhooks 1\.9\.0: .*approved into an environment and delivered/);
    expect(el.querySelector('[data-rq-at]')!.getAttribute('data-rq-at')).toBe('Approved');
    expect(el.querySelector('.rq-facts')?.textContent).toContain("version 1.9.0 of payments-webhooks' contract");
    expect(el.querySelector('[data-rq-name]')!.classList.contains('mono')).toBe(false);
    expect(el.querySelector('[data-rq-secret]'), 'a backup produces no connection Secret').toBeNull();
    unmount(c); el.remove();
  });
});
