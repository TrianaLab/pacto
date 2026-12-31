// RC26 (audit r3 W22, B4): one level record. Every Build address and every page of a level names its level from the one
// route map (BuildLevel levelOfRoute), the trail of every page reads it (Crumb), and each level, the interface included,
// has a view of its own. The class detector: a Build page the map does not know, a level a page does not name, or a level
// whose view is another level's fails here.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { levelOfRoute, LEVEL_OF } from './BuildLevel.svelte';
import Crumb from './Crumb.svelte';
import { route } from '../router.ts';
import { nav } from '../ui.svelte.ts';
import { pages as buildPages } from '../views/arrives/index.ts';
import { CF_GOALS } from '../data/api/arrives.ts';
import LevelInterface from '../views/arrives/LevelInterface.svelte';
import LevelAdapter from '../views/arrives/LevelAdapter.svelte';
import LevelProducer from '../views/arrives/LevelProducer.svelte';
import { api } from '../../lib/api.ts';
import { vi } from 'vitest';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; location.hash = ''; });

// every address a Build page answers, with the level it shows (null: Build's home and its lists of every level)
const ADDRS: [string, string | null][] = [
  ['#/build', null], ['#/build/advanced', null], ['#/build/registry', null],
  ['#/build/service', 'service'], ['#/services/payments?edit=1', 'service'], ['#/build/path', 'platform'],
  ['#/build/catalog', null], ['#/build/catalog?import=producer', 'producer'],
  ['#/build/offer/postgresql', 'offering'], ['#/build/offer/postgresql?tab=built', 'offering'], ['#/build/offer/postgresql/interface', 'interface'],
  ['#/build/offer/postgresql/adapter', 'adapter'], ['#/build/offer/postgresql/adapter/cloudnativepg', 'adapter'], ['#/build/offer/postgresql/producer', 'producer'],
  ['#/build/golden-paths/http-service', 'golden-path'], ['#/build/new?goal=golden-path&step=1', 'golden-path'], ['#/build/new?goal=offer&step=1', 'offering'],
  ['#/offerings/postgresql', 'offering'], ['#/golden-paths/http-service', 'golden-path'], ['#/interfaces/postgresql', 'interface'], ['#/adapters/cloudnativepg', 'adapter'],
  ['#/settings', null], ['#/vulnerabilities', null], ['#/repositories', null],
];

it('names the level of every Build address from the one route map', () => {
  for (const [h, want] of ADDRS) expect(levelOfRoute(h) ?? null, h).toBe(want);
  // every create goal that starts at /build/new names its level, never another goal's
  for (const [g] of CF_GOALS) if (route(`#/build/new?goal=${g}&step=1`).kind === 'area') expect(levelOfRoute(`#/build/new?goal=${g}&step=1`), g).not.toBeUndefined();
});

it('knows every page the Build area answers: no Build page without a level', () => {
  // the area's pages outside Build (Settings, Vulnerabilities, Repositories) sit at no level
  for (const p of buildPages) {
    if (!p.match({ path: '/build', seg: ['build', ...'xyz'.split('')], query: new URLSearchParams() }) && ['settings', 'vulnerabilities', 'repositories'].some((t) => p.match({ path: '/' + t, seg: [t], query: new URLSearchParams() }))) continue;
    const hit = ADDRS.map(([h]) => h).find((h) => { const r = route(h); return r.kind === 'area' && p.match(r.route); });
    expect(hit, `a Build page no address of the level map reaches: ${p.view.name}`).toBeDefined();
  }
});

it('draws the level on the trail from the route map, whatever the page passes (a golden path is never "the offering")', async () => {
  nav.hash = location.hash = '#/build/new?goal=golden-path&step=1';
  app = mount(Crumb, { target: document.body, props: { parts: [['Build', '#/build'], ['New golden path']], level: 2 } }); flushSync(); await tick();
  expect(document.querySelector('[data-bk-level]')?.textContent).toBe('Here: the golden path');
  unmount(app); app = undefined;
  nav.hash = location.hash = '#/offerings/postgresql';
  app = mount(Crumb, { target: document.body, props: { parts: [['Offerings', '#/offerings'], ['postgresql']] } }); flushSync(); await tick();
  expect(document.querySelector('[data-bk-level]')?.textContent, 'the consumer side names its level too').toBe('Here: the offering');
});

const impl = { interface: { ref: 'oci://r/postgresql:1.0.0', name: 'postgresql', read: true, version: '1.0.0' }, adapters: [{ adapter: 'cloudnativepg', at: 'adapter', ref: 'oci://r/cnpg@sha256:a', conformance: { state: 'conformant' } }], resources: { total: 0, items: [] }, portability: { portable: 0, nonPortable: 0, items: [] } };
const page = { o: { n: 'postgresql', key: 'off:postgresql', v: '1.0.0', prov: 'declared', pub: '', src: '', xrd: false, fixed: [], tune: [], life: 'active', consumers: 0, hidden: 0, requestable: true }, d: { entity: { implementation: impl }, offering: null }, engines: null, audit: null };

it('the old one-page levels (?tab=built&lv=) and a binding it opened land on each level\'s own screen', () => {
  for (const [from, to] of [['#/build/offer/pg?tab=built&lv=3', '#/build/offer/pg/interface'], ['#/build/offer/pg?tab=built&lv=4&back=x', '#/build/offer/pg/adapter?back=x'], ['#/build/offer/pg?tab=built&lv=9', '#/build/offer/pg/producer'], ['#/build/offer/pg?bind=prod', '#/build/offer/pg/adapter?bind=prod'], ['#/offerings/pg?bind=prod', '#/build/offer/pg/adapter?bind=prod'], ['#/build/offer/pg?tab=built&lv=2', '#/build/offer/pg?tab=built']] as const) {
    const r = route(from); expect(r.kind === 'redirect' ? r.to : r.kind, from).toBe(to);
  }
});

it('each level below the offering is its own screen: one [data-level] root, its own object and title, the interface drawn once', async () => {
  vi.spyOn(api, 'blockGet').mockResolvedValue({ inputSchema: { type: 'object', properties: { storageGi: { type: 'integer', default: 10, maximum: 500 } } } } as never);
  for (const [lv, View, path, kind] of [[3, LevelInterface, '/build/offer/postgresql/interface', 'interface'], [4, LevelAdapter, '/build/offer/postgresql/adapter/cloudnativepg', 'adapter'], [5, LevelProducer, '/build/offer/postgresql/producer', 'producer']] as const) {
    nav.hash = location.hash = '#' + path;
    app = mount(View as never, { target: document.body, props: { page, name: 'postgresql', route: { path, seg: path.split('/').filter(Boolean), query: new URLSearchParams() } } }); flushSync(); await tick(); await tick();
    const roots = document.querySelectorAll('[data-level]');
    expect(roots.length, `level ${lv}: one level root`).toBe(1);
    expect(roots[0].getAttribute('data-level')).toBe(String(lv));
    expect(document.querySelector('[data-bk-level]')?.textContent, `level ${lv}: its badge`).toBe(`Here: the ${LEVEL_OF[kind][1]}`);
    expect(!!document.querySelector('[data-iface-fields]'), `level ${lv}: Add a field only at the interface`).toBe(lv === 3);
    expect(!!document.querySelector('[data-impl-adapters]'), `level ${lv}: the adapters only at the adapter`).toBe(lv === 4);
    expect(!!document.querySelector('[data-lv-part="5"]'), `level ${lv}: the accounts only at the producer and scope`).toBe(lv === 5);
    if (lv === 3) expect(document.querySelector('[data-lvi-field="storageGi"]')?.textContent, 'each field with its default').toContain('default 10');
    if (lv === 4) expect(document.querySelectorAll('[data-impl-adapters] .flow').length && document.querySelector('[data-impl-adapters]')!.textContent!.includes('what teams ask for'), 'the interface is never drawn once per adapter row').toBeFalsy();
    unmount(app); app = undefined; document.body.innerHTML = '';
  }
  vi.restoreAllMocks();
});

it('no Build page draws a level\'s editor below its own level: the offering page holds no adapter, interface or accounts editor', () => {
  const src = readFileSync(join(__dirname, '../views/arrives/BuildOfferPage.svelte'), 'utf8') + readFileSync(join(__dirname, '../views/offerings/ViewOffering.svelte'), 'utf8');
  expect(src).not.toMatch(/<ImplEdit|<IfaceFields|[?&]lv=/);
  // each level kind of the record has its screen
  for (const k of ['interface', 'adapter', 'producer']) expect(readFileSync(join(__dirname, `../views/arrives/Level${k[0].toUpperCase()}${k.slice(1)}.svelte`), 'utf8')).toContain('<LevelScreen');
});
