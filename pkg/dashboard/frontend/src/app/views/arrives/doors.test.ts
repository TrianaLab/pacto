// Build has three doors into one builder (maintainer, 2026-12-17). The goal-divergence detector: every create goal starts
// at one place behind one door, and every Build word (the create goals, the Create menu, the palette and the old
// addresses) lands there, so no goal is reached two ways.
import { serveFacts, settle } from '../../data/facts.testkit.ts';
import { it, expect, afterEach, describe } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { BUILD_DOORS, BUILD_GOALS, BUILD_LEVELS } from '../../kit/vocab.ts';
import { DOOR_TITLE } from '../../kit/doors.ts';
import { CF_GOALS, CF_FLOWS, cfGoalHref } from '../../data/api/arrives.ts';
import { PAL_ACTIONS } from '../../palette.ts';
import { route } from '../../router.ts';
import ViewBuild from './ViewBuild.svelte';
import CreateMenu from './CreateMenu.svelte';
import BuildCatalog from './BuildCatalog.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

// the addresses behind each door: a goal's start must sit behind the door it names
const BEHIND: Record<string, RegExp> = {
  service: /^#\/build\/service(\?|$)/,
  platform: /^#\/(build\/path|build\/new\?goal=agent)(\?|&|\/|$)/,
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
  const starts = new Set([...BUILD_DOORS.map((d) => d.h), ...Object.values(BUILD_GOALS).map((g) => g[1]), /* the sidebar's New service door, no origin (R6-24) */ builderHref(), '#/build', '#/build/advanced', '#/build/registry?share=1']);
  const build = PAL_ACTIONS.filter((a) => a.h.startsWith('#/build'));
  expect(build.length).toBeGreaterThan(10);
  // a goal start searched for a kind (?find=cache, D1) is the same start
  // a part of The platform (#/build/path/<part>, W5 P2) is the platform door's own page
  for (const a of build) expect(starts.has(a.h.replace(/\?find=[\w-]+$/, '')) || a.h.startsWith('#/build/path/'), `${a.t} → ${a.h}`).toBe(true);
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

it('draws the three doors on Build, the levels once under How Build is organised, no count, and no second Create menu', async () => {
  location.hash = '#/build';
  const r = route('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  serveFacts({ 'offerings.declared': { total: 3, known: true, rows: [], unit: 'offering' }, 'offerings.found': { total: 0, known: true, rows: [], unit: 'offering' } });
  app = mount(ViewBuild, { target: document.body, props: { route: r.route, map: { doc: { x: 1 }, rungs: [{}], ladders: [] } as never, cat: { offerings: [], offTotal: 3, gpTotal: 2 } as never } });
  flushSync(); await tick();
  await settle();
  const doors = [...document.querySelectorAll<HTMLAnchorElement>('[data-bk-door]')];
  expect(doors.map((d) => [d.dataset.bkDoor, d.getAttribute('href'), d.querySelector('b')?.textContent])).toEqual([
    // the service door's address is the one BUILD_DOORS names (R6-24: from=build once lane shell's vocab hunk lands)
    ['service', BUILD_DOORS[0].h, DOOR_TITLE.service], ['platform', '#/build/path', DOOR_TITLE.platform], ['catalog', '#/build/catalog', DOOR_TITLE.catalog]]);
  // text diet (2026-12-29, supersedes cold test 13 C22 on the doors): every level's one line is listed once, under How
  // Build is organised, from the shared glossary; a door repeats none
  expect([...document.querySelectorAll('[data-bk-lvs] li')].map((x) => x.textContent)).toEqual(BUILD_LEVELS.map(([n, ch]) => `The ${n}: ${ch}`));
  expect(document.querySelector('[data-bk-lv]')).toBeNull();
  expect([...document.querySelectorAll('.bk-job > .more')].map((x) => x.textContent).join(' ')).not.toMatch(/down to producer|Levels 2 to 5/);
  expect(document.querySelectorAll('[data-bk-count]')).toHaveLength(0); // one figure, one place: the catalog counts them
  expect(document.querySelector('[data-createm]')).toBeNull();
});

it('opens a Create menu of the three doors, and nothing that leaves Build (flow audit C2)', async () => {
  app = mount(CreateMenu, { target: document.body });
  flushSync();
  (document.querySelector('[data-createm]') as HTMLButtonElement).click();
  flushSync(); await tick();
  expect([...document.querySelectorAll('[role=menuitem]')].map((x) => x.getAttribute('href'))).toEqual([BUILD_DOORS[0].h, '#/build/path', '#/build/catalog']);
  // V30: no door's line ends on a bare colon: one that says "Go as deep as you need:" names the levels it opens
  for (const x of document.querySelectorAll('[role=menuitem] .more')) expect(x.textContent?.trim(), x.textContent ?? '').not.toMatch(/:$/);
  expect(document.querySelector('[data-create-door="catalog"]')?.textContent).toContain(BUILD_LEVELS.slice(1).map(([n]) => n).join(', '));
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

// RC25 (audit r3 W33, B1): every builder door is built by the one registry (kit/doors.ts builderHref). The class detector:
// a builder address written by hand anywhere in the dashboard's source (every lane's), outside the registry, fails here,
// so a new door cannot skip the intent and origin.
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { builderHref, builderOrigin, builderNavPath, BUILDER_ORIGINS } from '../../kit/doors.ts';
const SRC = join(__dirname, '../../..');
const srcFiles = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? (e.name === 'generated' ? [] : srcFiles(join(d, e.name))) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(d, e.name)] : []));
// a builder address: the new-service builder's path, or a service's Edit (?edit=1 / { edit: '1' } next to a service address)
const BUILDER_LIT = /['"`]#\/build\/service|#\/services\/[^'"`]*[?&]edit=1|services\/[^)]*\{ ?edit: '1'|\{ edit: '1'(?![^}]*step)/;

it('builds every builder address through builderHref, in every source file', () => {
  const bad: string[] = [];
  for (const f of srcFiles(SRC)) {
    const rel = relative(SRC, f).split('\\').join('/');
    if (rel === 'app/kit/doors.ts') continue;
    readFileSync(f, 'utf8').split('\n').forEach((l, i) => {
      // the old addresses' redirect table names a path, never a door ([/^\/build\/service\/…/, '/services/$1?edit=1'])
      if (/^\s*\[\/\^/.test(l) || /^\s*\/\//.test(l)) return;
      if (BUILDER_LIT.test(l)) bad.push(`${rel}:${i + 1}: ${l.trim().slice(0, 120)}`);
    });
  }
  expect(bad).toEqual([]);
});

// every registered door opens the builder on its intent, keeps it in the address and names the origin it returns to
const DOORS: [string, Parameters<typeof builderHref>[0], Parameters<typeof builderHref>[1], string][] = [
  ['New service (sidebar)', {}, undefined, 'Build'],
  ['Add a database (Build)', { find: 'database' }, undefined, 'Build'],
  ['Request on Offerings', { add: 'postgresql' }, 'offerings', 'Offerings'],
  ['Start from a golden path', { gp: 'http-service' }, 'offerings', 'Offerings'],
  ['Describe it in a contract', { adopt: 'billing/Deployment/legacy-billing', name: 'legacy-billing', declare: '1' }, 'service:legacy-billing', 'legacy-billing'],
  ['Change a service', { svc: 'payments' }, undefined, 'payments'],
  ['Try a change first', { svc: 'payments', try: '1' }, undefined, 'payments'],
  ['Plan the upgrade', { svc: 'payments', upgrade: 'openssl@3.0.14', cve: 'CVE-1' }, 'vulnerabilities', 'payments'],
  ['Add a backup', { svc: 'payments', env: 'prod', focus: 'db', field: 'backupBucket' }, undefined, 'payments'],
];
it.each(DOORS)('opens the builder on its intent and returns to its origin: %s', (_, intent, origin, back) => {
  const h = builderHref(intent, origin);
  const r = route(h);
  expect(r.kind, h).toBe('area');
  const q = new URLSearchParams(h.split('?')[1] ?? '');
  const { svc, ...rest } = intent ?? {};
  for (const [k, v] of Object.entries(rest)) expect(q.get(k), `${h} keeps ${k}`).toBe(v);
  if (svc) { expect(h.startsWith(`#/services/${svc}?edit=1`)).toBe(true); expect(builderOrigin(q.get('from'), svc)[0]).toBe(back); }
  else { expect(h.startsWith('#/build/service')).toBe(true); expect(builderOrigin(q.get('from'))[0]).toBe(back); }
});
it('marks the origin\'s section in the sidebar, New service only for its own door', () => {
  expect(builderNavPath(builderHref())).toBe('');
  expect(builderNavPath(builderHref({ gp: 'x' }, 'offerings'))).toBe('/offerings');
  expect(builderNavPath(builderHref({ adopt: 'x', declare: '1' }, 'service:x'))).toBe('/services/x');
  for (const k of Object.keys(BUILDER_ORIGINS)) expect(builderOrigin(k)[1]).toBe(BUILDER_ORIGINS[k as keyof typeof BUILDER_ORIGINS][1]);
});
// W17: the old Declare this service address keeps the declare intent and its origin
it('keeps ?declare=1 as the declare intent (W17)', () => {
  const r = route('#/services/legacy-billing?declare=1');
  expect(r.kind).toBe('redirect');
  const to = (r as { to: string }).to, q = new URLSearchParams(to.split('?')[1]);
  expect([q.get('adopt'), q.get('declare'), q.get('from')]).toEqual(['legacy-billing', '1', 'service:legacy-billing']);
});

// R4-29/R4-34 (RC25): every builder door keeps the section it was opened from marked in the sidebar, as its trail names it
import { builderHref as _bh, builderNavPath as _bnp, builderOrigin as _bo, BUILDER_ORIGINS as _BO, type BuilderOrigin as _O } from '../../kit/doors.ts';
import { navKey as _nk } from '../../ui.svelte.ts';
import { cfHref as _cf } from '../../data/api/arrives.ts';
describe('every door marks its origin (R4-29, RC25)', () => {
  it.each(Object.keys(_BO))('a door from %s marks that section and names it in the trail', (o) => {
    const h = _bh({ add: 'cache' }, o as _O);
    const sec = _nk(_BO[o as keyof typeof _BO][1].slice(1).split('?')[0]);
    // R6-24: Build is written like every origin, so a door on Build marks Build; only the sidebar's New service (no origin) marks New service
    expect(_bnp(h) ? _nk(_bnp(h)) : 'new-service').toBe(sec);
    expect(_bo(new URLSearchParams(h.split('?')[1]).get('from'))[1]).toBe(_BO[o as keyof typeof _BO][1]);
  });
  it('the agent access wizard opened from Build › The platform › Agent access marks Build (W5 P2, D13)', () => {
    expect(_nk(_bnp(_cf('agent', 1, { mode: 'read', back: '#/build/path/agents' })))).toBe('build');
    expect(_nk(_bnp(_cf('offer', 1)))).toBe('build');
  });
});

// R4-30 (RC09): every declare door opens the one declare flow, seeded from the found workload it names
import { adoptHref as _adopt } from '../../router.ts';
import { readFileSync as _rf } from 'node:fs';
import { join as _j } from 'node:path';
describe('one declare flow (R4-30, RC09)', () => {
  it('the declare door names the workload and the declare intent; Build\'s workload start picks from the found ones through it', () => {
    const q = new URLSearchParams(_adopt('invoices').split('?')[1]);
    expect([q.get('adopt'), q.get('declare')]).toEqual(['invoices', '1']);
    const sb = _rf(_j(__dirname, 'ServiceBuilder.svelte'), 'utf8');
    expect(sb).toMatch(/data-cb-found[\s\S]*adoptHref\(w/);
  });
});

// R5-27 (RC25): the builder's trail, sidebar and level come from the door's intent and origin alone (kit/doors.ts): every
// registered door says what it does, adding to an existing service never reads "Start a new service", and an edit keeps
// the origin it was opened from
import { doorSaid as _ds, NEW_SERVICE_DOOR as _nsw, doorTitle as _dt } from '../../kit/doors.ts';
import { levelOfRoute as _lor } from '../../kit/BuildLevel.svelte';
describe('every builder door carries its intent and origin (R5-27, RC25)', () => {
  const said = (intent: Parameters<typeof builderHref>[0], origin?: Parameters<typeof builderHref>[1], scope = '') => {
    const h = builderHref(intent, origin), q = new URLSearchParams(h.split('?')[1] ?? '');
    return _ds(q, scope || intent?.svc || '', !!intent?.svc);
  };
  it.each(DOORS)('names its intent in the trail: %s', (_, intent, origin) => {
    const s = said(intent, origin), { svc, ...rest } = intent ?? {};
    if (Object.values(rest).some(Boolean) && !(rest.env && Object.keys(rest).length === 1)) expect(s, 'an intent never reads as the plain door').not.toMatch(/^(A service|New service|Edit|Start a new service)$/);
    if (svc) expect(s).not.toContain(svc); // the trail names the service once, before it
  });
  it('says each intent in its own words, the service once one is picked', () => {
    expect(said({ add: 'cache' }, 'offerings')).toBe('Add cache to a service');
    expect(said({ add: 'cache' }, 'offerings', 'payments')).toBe('Add cache to payments');
    expect(said({ svc: 'payments', add: 'cache' }, 'offerings')).toBe('Add cache');
    expect(said({ gp: 'http-service' }, 'offerings')).toBe('Start from http-service');
    expect(said({}, 'offerings')).toBe(_nsw);
    expect(said({})).toBe(_nsw);
    expect(said({ svc: 'payments' })).toBe('Edit');
  });
  // R6-24 (RC25): the heading, the trail and the sidebar all follow the door: no door's heading reads "Build a service"
  it.each(DOORS)('titles the builder from the door alone: %s', (_, intent, origin) => {
    const h = builderHref(intent, origin), q = new URLSearchParams(h.split('?')[1] ?? ''), { svc } = intent ?? {};
    const t = _dt(q, svc ?? '');
    expect(t).not.toBe('Build a service');
    if (svc) expect(t).toBe(`Editing ${svc}`); else expect(t).toBe(_ds(q));
  });
  it('a new service started here reads New service <name>, never Change <name>; the sidebar door alone marks New service', () => {
    expect(_ds(new URLSearchParams(), 'payments-http-service', false, true)).toBe('New service payments-http-service');
    expect(_dt(new URLSearchParams(), 'payments-http-service', true)).toBe('New service payments-http-service');
    expect(_dt(new URLSearchParams('add=cache&from=offerings'))).toBe('Add cache to a service');
    expect(_bnp(builderHref())).toBe('');
    expect(_nk(_bnp(builderHref({}, 'build')))).toBe('build');
  });
  it('an edit opened from a section keeps that section marked and named, never Services or New service', () => {
    const h = builderHref({ svc: 'payments', add: 'cache' }, 'offerings');
    expect(new URLSearchParams(h.split('?')[1]).get('from')).toBe('offerings');
    expect(_nk(_bnp(h))).toBe('offerings');
    expect(_nk(_bnp(builderHref({ svc: 'payments' })))).toBe(_nk('/services/payments'));
    expect(builderHref({ svc: 'x', adopt: 'x', declare: '1' }, 'service:x')).not.toContain('from=');
  });
  it('My requests is at no level: its trail never says "the offering"', () => {
    expect(_lor('#/offerings/requests')).toBeUndefined();
    expect(_lor('#/offerings/postgresql')).toBe('offering');
  });
  it('the gate door opens the path on a new gate, focused', () => {
    expect(BUILD_GOALS.gate[1]).toBe('#/build/path?focus=new:gate');
  });
});

// R5-29 (RC09): every declare door is the one declareDoor: the router's adoptHref, a found service's page link and the
// Declare control of a service; ?declare=1 naming no workload opens the flow's workload start, and a workload no deployment
// places opens on the environment whose Stages run in its cluster
import { declareDoor as _dd } from '../../kit/doors.ts';
import { placedIn as _pi } from './canvas.ts';
import { declareHref as _deh } from '../../data/api/entity.ts';
describe('one declare door (R5-29, RC09)', () => {
  it('the router, the found service page and kit/Declare all open declareDoor', () => {
    expect(_adopt('invoices')).toBe(_dd('invoices'));
    expect(_deh({ name: 'legacy-billing', key: 'k8s:c1/shop/Deployment/legacy-billing' })).toBe(_dd('shop/Deployment/legacy-billing', { name: 'legacy-billing' }));
    const decl = _rf(_j(__dirname, '../../kit/Declare.svelte'), 'utf8');
    expect(decl).toMatch(/kind === 'service' && !fromDraft && !supersedes\) \{ location\.hash = declareDoor\(name\)/);
    const sb = _rf(_j(__dirname, 'ServiceBuilder.svelte'), 'utf8');
    expect(sb, '?declare=1 alone opens the workload start').toMatch(/qp\.get\('declare'\) !== '1'[\s\S]{0,400}newStart\('workload'\)/);
    expect(_ds(new URLSearchParams('declare=1'))).toBe('Describe a running workload in a contract');
  });
  it('places a found workload in the environment whose Stages run in its cluster', () => {
    const rungs = [{ name: 'test', places: ['c-test/shop'] }, { name: 'production', places: ['c1/shop'] }];
    expect(_pi(['c1'], rungs)).toEqual(['production']);
    expect(_pi([], rungs)).toEqual([]);
  });
});

// R7-18 (RC25): every builder door passes its intent and origin in the address, and the builder keeps every intent it does
// not consume, so a reload keeps the door's title and trail. A drop of an intent DOOR_ONCE does not name fails, and every
// intent that stays reads the same title before and after a reload (the address with DOOR_ONCE's keys taken out).
import { readFileSync as rf } from 'node:fs';
import { join as jn } from 'node:path';
import { DOOR_ONCE, DOOR_UNTIL_DONE, doorSaid, doorTitle, builderHref as bh, type BuilderOrigin } from '../../kit/doors.ts';
describe('R7-18: a builder door survives a reload (RC25)', () => {
  const sb = rf(jn(__dirname, 'ServiceBuilder.svelte'), 'utf8');
  it('the builder drops only the intents DOOR_ONCE names', () => {
    const dropped = [...new Set([...sb.matchAll(/\bdrop\('([a-z]+)'\)/g)].map((m) => m[1]))];
    expect(dropped.length).toBeGreaterThan(0);
    expect(dropped.filter((k) => !DOOR_ONCE.has(k) && !DOOR_UNTIL_DONE.has(k)), 'an intent consumed that a reload then forgets').toEqual([]);
  });
  // R8-21 (RC25): what the builder renders reads the address as it is after a drop, so a trail never keeps a purpose that
  // is gone: every drop and put also edits the address the builder renders from (addrEdit), and an intent kept until done
  // is dropped where it is done
  it('every drop or put of the address edits what the builder renders, and Add a database ends once a block is placed', () => {
    for (const f of ['drop', 'put']) expect(sb.match(new RegExp(String.raw`const ${f} = \([^)]*\) => \{[^\n]*addrEdit = `)), f).not.toBeNull();
    expect(sb).toMatch(/const qp = \$derived\(addrEdit /);
    for (const k of DOOR_UNTIL_DONE) expect(sb, k).toMatch(new RegExp(String.raw`drop\('${k}'\)`));
    expect(doorSaid(new URLSearchParams('edit=1'), 'orders', true), 'the trail once find is dropped').toBe('Edit');
  });
  const KEPT: [string, string][] = [['try', '1'], ['find', 'database'], ['focus', 'orders-db'], ['upgrade', 'jsonkit@1.2.0']];
  it.each(KEPT)('%s: the title and the trail read the same after a reload, and the origin stays', (k, v) => {
    for (const from of ['build', 'service:orders', 'offerings'] as BuilderOrigin[]) {
      const h = bh({ svc: 'orders', [k]: v }, from);
      const q = new URLSearchParams(h.split('?')[1]);
      const reloaded = new URLSearchParams([...q].filter(([x]) => !DOOR_ONCE.has(x)));
      expect(doorSaid(reloaded, 'orders', true), h).toBe(doorSaid(q, 'orders', true));
      expect(doorTitle(reloaded, 'orders', true), h).toBe(doorTitle(q, 'orders', true));
      expect(builderOrigin(reloaded.get('from'), from.startsWith('service:') ? 'orders' : '')[0], h).toBe(builderOrigin(q.get('from'), from.startsWith('service:') ? 'orders' : '')[0]);
    }
  });
  // R8-21 (RC25): the picker the New service door opens starts a new service first; a field that changes an existing one
  // comes after it, under its own heading, so the title "New service" never heads a field that changes another service
  it('the New service picker starts a new service before it offers to change one', () => {
    const pick = sb.slice(sb.indexOf('data-cb-pickh'), sb.indexOf('{#snippet starts()}'));
    expect(pick).toMatch(/startFirst \? 'Start a new service'/);
    expect(pick.indexOf('{#if startFirst}{@render starts()}'), 'the starts come first').toBeLessThan(pick.indexOf('data-cb-pick '));
  });
  it('Try a change and Change open different doors', () => {
    expect(bh({ svc: 'orders', try: '1' })).not.toBe(bh({ svc: 'orders' }));
    expect(doorSaid(new URLSearchParams('edit=1&try=1'), 'orders', true)).toBe('Try a change');
  });
  it('no Build door card offers what is not built at its level (Let an agent act lives in Settings)', () => {
    const vb = rf(jn(__dirname, 'ViewBuild.svelte'), 'utf8');
    expect(vb).not.toMatch(/'Let an agent act'/);
  });
});
