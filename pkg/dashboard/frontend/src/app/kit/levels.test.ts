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
import ImplEdit from '../views/arrives/ImplEdit.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; location.hash = ''; });

// every address a Build page answers, with the level it shows (null: Build's home and its lists of every level)
const ADDRS: [string, string | null][] = [
  ['#/build', null], ['#/build/advanced', null], ['#/build/registry', null],
  ['#/build/service', 'service'], ['#/services/payments?edit=1', 'service'], ['#/build/path', 'platform'],
  // W5 P2 (#706 D13): every part of The platform is the platform plane
  ['#/build/path/sources', 'platform'], ['#/build/path/sources/connect?step=1', 'platform'], ['#/build/path/sources/mesh-a', 'platform'], ['#/build/path/clusters', 'platform'], ['#/build/path/clusters/add', 'platform'], ['#/build/path/agents', 'platform'], ['#/build/path/safety', 'platform'],
  ['#/build/catalog', null], ['#/build/catalog?import=producer', 'producer'],
  ['#/build/offer/postgresql', 'offering'], ['#/build/offer/postgresql?tab=built', 'offering'], ['#/build/offer/postgresql?tab=built&lv=3', 'interface'],
  ['#/build/offer/postgresql?tab=built&lv=4', 'adapter'], ['#/build/offer/postgresql?tab=built&lv=5', 'producer'],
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
it('gives each level below the offering a view of its own: the interface level is what teams fill, with Add a field', () => {
  for (const [lv, kind] of [[2, 'offering'], [3, 'interface'], [4, 'adapter'], [5, 'producer']] as const) {
    app = mount(ImplEdit, { target: document.body, props: { impl: impl as never, name: 'postgresql', lv } }); flushSync();
    expect(document.querySelector('[data-lv-view]')?.getAttribute('data-lv-view'), `level ${lv}`).toBe(kind);
    expect(!!document.querySelector('[data-iface-fields]'), `level ${lv}: Add a field only at the interface`).toBe(lv === 3);
    expect(!!document.querySelector('[data-impl-adapters]'), `level ${lv}: the adapters drawing is never the interface's view`).toBe(lv !== 3);
    unmount(app); app = undefined; document.body.innerHTML = '';
  }
  // every level of the record has its view: the service (the builder), the offering and the golden path (their pages)
  // and the interface, adapter and producer (ImplEdit's views of How it is built)
  const src = readFileSync(join(__dirname, '../views/arrives/ImplEdit.svelte'), 'utf8');
  for (const k of Object.keys(LEVEL_OF)) if (!['service', 'golden-path'].includes(k)) expect(src.includes(`'${k}'`) || src.includes(`"${k}"`), k).toBe(true);
});
