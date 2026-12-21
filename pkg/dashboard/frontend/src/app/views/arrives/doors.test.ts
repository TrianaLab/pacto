// Build has three doors into one builder (maintainer, 2026-12-17). The goal-divergence detector: every create goal starts
// at one place behind one door, and every Build word (the create goals, the Create menu, the palette and the old
// addresses) lands there, so no goal is reached two ways.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { BUILD_DOORS, BUILD_GOALS, BUILD_LEVELS } from '../../kit/vocab.ts';
import { CF_GOALS, CF_FLOWS, cfGoalHref } from '../../data/api/arrives.ts';
import { PAL_ACTIONS } from '../../palette.ts';
import { route } from '../../router.ts';
import ViewBuild from './ViewBuild.svelte';
import CreateMenu from './CreateMenu.svelte';
import BuildCatalog from './BuildCatalog.svelte';
import BuildLevel from '../../kit/BuildLevel.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

// the addresses behind each door: a goal's start must sit behind the door it names
const BEHIND: Record<string, RegExp> = {
  service: /^#\/build\/service(\?|$)/,
  platform: /^#\/(build\/path|sources\/connect|sources\/add-cluster|build\/new\?goal=agent)(\?|&|$)/,
  catalog: /^#\/build\/(catalog|new\?goal=(offer|golden-path))(\?|&|$)/,
};

it('starts every create goal at one place behind one door', () => {
  expect(BUILD_DOORS.map((d) => d.id)).toEqual(['service', 'platform', 'catalog']);
  for (const [g] of CF_GOALS) {
    const [door, href] = BUILD_GOALS[g] ?? [];
    expect(door, g).toBeDefined();
    expect(href, g).toMatch(BEHIND[door!]);
    expect(cfGoalHref(g), g).toBe(href);
    // the old create address of a goal lands on the same start (the four-step flows are their own address)
    const r = route('#/build/new?goal=' + g);
    if (!CF_FLOWS.includes(g)) expect(r, g).toEqual({ kind: 'redirect', to: href });
  }
  expect(Object.keys(BUILD_GOALS).sort()).toEqual(CF_GOALS.map((g) => g[0]).sort());
});

it('lands every Build word of the palette on a door or a goal start, never a second way', () => {
  // sharing the catalog is no create goal: it has its own path, the registry page's Share (flow audit B12)
  const starts = new Set([...BUILD_DOORS.map((d) => d.h), ...Object.values(BUILD_GOALS).map((g) => g[1]), '#/build', '#/build/advanced', '#/build/registry?share=1']);
  const build = PAL_ACTIONS.filter((a) => a.h.startsWith('#/build'));
  expect(build.length).toBeGreaterThan(10);
  for (const a of build) expect(starts.has(a.h), `${a.t} → ${a.h}`).toBe(true);
  // the palette keeps the old words: each goal's label or its kind still finds an entry
  for (const w of ['offer', 'golden path', 'environment', 'ladder', 'gate', 'agent', 'data source', 'cluster', 'interface', 'adapter', 'producer', 'catalog', 'combine', 'bundle'])
    expect(PAL_ACTIONS.some((a) => `${a.t} ${a.s ?? ''}`.toLowerCase().includes(w)), w).toBe(true);
});

// cold test B3: combining blocks is found from Build, the catalog door and the palette, all on one flow
it('lands every way to combine blocks on Offer to teams at From blocks you combined', async () => {
  const H = '#/build/new?goal=offer&step=1&tab=combined';
  expect(BUILD_GOALS.combine).toEqual(['catalog', H]);
  const { paletteGroups } = await import('../../palette.ts');
  // each word finds it; the ones that name nothing else lead with it (group also finds Home grouped by team)
  for (const q of ['combine', 'group', 'bundle', 'stack']) expect(paletteGroups(q, PAL_ACTIONS, [], () => []).groups[0]?.list.map((x) => x.h), q).toContain(H);
  for (const q of ['combine', 'bundle', 'stack']) expect(paletteGroups(q, PAL_ACTIONS, [], () => []).groups[0]?.list[0]?.h, q).toBe(H);
  location.hash = '#/build';
  const r = route('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  app = mount(ViewBuild, { target: document.body, props: { route: r.route, cat: { offerings: [], offTotal: 0, gpTotal: 0 } as never } });
  flushSync(); await tick();
  const q = [...document.querySelectorAll<HTMLAnchorElement>('[data-bk-qs="catalog"] a')].find((a) => a.textContent === 'Combine blocks into one offering');
  expect(q?.getAttribute('href')).toBe(H);
  expect(q?.parentElement?.querySelector('[data-bk-qs-ex]')?.textContent).toBe('a monitoring stack: database, bucket, routes and login in one');
  expect(document.body.textContent).not.toMatch(/\b(composite|part|slot)s?\b/i);
  unmount(app); document.body.innerHTML = '';
  // the catalog door names it under its purpose, beside Offer to teams and Save as a golden path
  const c = route('#/build/catalog');
  if (c.kind !== 'area') throw new Error('no area');
  app = mount(BuildCatalog, { target: document.body, props: { route: c.route, cat: { offerings: [], golden: [], offTotal: 0, gpTotal: 0 } as never } });
  flushSync(); await tick();
  expect([...document.querySelectorAll('.btn')].map((x) => x.textContent)).toEqual(expect.arrayContaining(['Offer to teams', 'Save as a golden path']));
  expect(document.querySelector('[data-bk-combine]')?.textContent).toBe('Combine blocks into one offering');
  expect(document.querySelector('[data-bk-combine]')?.getAttribute('href')).toBe(H);
  expect(document.querySelector('[data-bk-combine-says]')?.textContent).toBe('Combine blocks into one offering, for example a monitoring stack: database, bucket, routes and login in one.');
});

it('lands the old Build pages on the catalog door with their state kept', () => {
  expect(route('#/build/offer?import=interface')).toEqual({ kind: 'redirect', to: '#/build/catalog?import=interface' });
  expect(route('#/build/golden-paths?x=1')).toEqual({ kind: 'redirect', to: '#/build/catalog?open=golden&x=1' });
  // one offering's and one golden path's Build pages stay where they are: the catalog's level 2
  expect(route('#/build/offer/postgresql')).toMatchObject({ kind: 'area' });
  expect(route('#/build/golden-paths/http-service')).toMatchObject({ kind: 'area' });
});

it('draws the three doors on Build, each with its level and count, and no second Create menu', async () => {
  location.hash = '#/build';
  const r = route('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  app = mount(ViewBuild, { target: document.body, props: { route: r.route, map: { doc: { x: 1 }, rungs: [{}], ladders: [] } as never, cat: { offerings: [], offTotal: 3, gpTotal: 2 } as never } });
  flushSync(); await tick();
  const doors = [...document.querySelectorAll<HTMLAnchorElement>('[data-bk-door]')];
  expect(doors.map((d) => [d.dataset.bkDoor, d.getAttribute('href'), d.querySelector('b')?.textContent])).toEqual([
    ['service', '#/build/service', 'A service'], ['platform', '#/build/path', 'The platform'], ['catalog', '#/build/catalog', 'The catalog']]);
  // cold test 13 C22: each door names every level it opens with that level's one line, from the shared glossary
  expect(document.querySelector('[data-bk-lv="service"]')?.textContent).toBe(`Level 1, service: ${BUILD_LEVELS[0][1]}`);
  expect([...document.querySelectorAll('[data-bk-lv="catalog"] li')].map((x) => x.textContent)).toEqual(BUILD_LEVELS.slice(1).map(([n, ch], i) => `Level ${i + 2}, ${n}: ${ch}`));
  expect(document.querySelector('[data-bk-lv="platform"]')).toBeNull();
  expect([...document.querySelectorAll('.bk-job > .more')].map((x) => x.textContent).join(' ')).not.toMatch(/down to producer|Levels 2 to 5/);
  expect(document.querySelector('[data-bk-count="catalog"]')?.textContent).toBe('3 offerings declared · 2 golden paths');
  expect(document.querySelector('[data-createm]')).toBeNull();
});

it('opens a Create menu of the three doors, and nothing that leaves Build (flow audit C2)', async () => {
  app = mount(CreateMenu, { target: document.body });
  flushSync();
  (document.querySelector('[data-createm]') as HTMLButtonElement).click();
  flushSync(); await tick();
  expect([...document.querySelectorAll('[role=menuitem]')].map((x) => x.getAttribute('href'))).toEqual(['#/build/service', '#/build/path', '#/build/catalog']);
});

it('names a level and the one below it, the deepest and the platform plane', () => {
  app = mount(BuildLevel, { target: document.body, props: { n: 2 } });
  flushSync();
  // cold test 11 C15: a short label; what the level is sits behind What is a level?
  expect(document.querySelector('[data-bk-level] b')?.textContent).toBe('Level 2: offering');
  expect(document.querySelector('[data-bk-level] summary')?.textContent).toBe('What is a level?');
  expect(document.querySelector('[data-bk-lvwhy]')?.textContent).toBe(`Building is choosing how deep to go, in 5 levels. Level 2, the offering: ${BUILD_LEVELS[1][1]}. One level down, the interface: ${BUILD_LEVELS[2][1]}.`);
  unmount(app);
  app = mount(BuildLevel, { target: document.body, props: { n: 5 } });
  flushSync();
  expect(document.querySelector('[data-bk-level]')?.textContent).toContain('The deepest level.');
  unmount(app);
  app = mount(BuildLevel, { target: document.body, props: { n: 'platform' } });
  flushSync();
  expect(document.querySelector('[data-bk-level] b')?.textContent).toBe('The platform');
  expect(document.querySelector('[data-bk-lvwhy]')?.textContent).toBe('The platform is where and under which rules every level runs, apart from the 5 levels.');
});

// the palette keys its rows by address: a door that is also a goal's start is one entry, so no group lists an address twice
it('lists no Build address twice in one palette group, whatever is typed', async () => {
  const { paletteGroups } = await import('../../palette.ts');
  for (const q of ['', 'b', 'build', 'service', 'platform', 'catalog', 'gate', 'payments']) {
    for (const g of paletteGroups(q, PAL_ACTIONS, [], () => []).groups) {
      const hs = g.list.map((r) => r.h);
      expect(new Set(hs).size, `${q || '(empty)'} · ${g.g}`).toBe(hs.length);
    }
  }
});
