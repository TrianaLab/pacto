// Sidebar Build opens the Build hub, before and after the first publish of the platform map (cold test 3, C13).
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewBuild from './ViewBuild.svelte';
import { route as parse, type Route } from '../../router.ts';
import { BUILD_GOALS } from '../../kit/vocab.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('stays on the hub once the platform map is published', async () => {
  location.hash = '#/build';
  const r = parse('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  const map = { doc: { x: 1 }, rungs: [], ladders: [] };
  app = mount(ViewBuild, { target: document.body, props: { route: r.route as Route, map: map as never } });
  flushSync(); await tick(); await new Promise((f) => setTimeout(f, 0));
  expect(location.hash).toBe('#/build');
  expect(document.querySelector('h1')?.textContent).toBe('Build');
});

// cold test 5 C6: Build a service counts services, each once, never the environments
it('draws no count on a door: each is counted on the page it opens', async () => {
  const { api } = await import('../../../lib/api.ts');
  const { vi } = await import('vitest');
  // the platform map's environments and ladders: the served facts (pkg/facts over the published platform map)
  const { serveFacts } = await import('../../data/facts.testkit.ts');
  serveFacts({ 'services.declared': { total: 2, known: true, rows: ['a', 'b'], unit: 'service' }, 'platform.environments': { total: 2, known: true, rows: ['test', 'prod'], unit: 'environment' }, ladders: { total: 1, known: true, rows: ['main'], unit: 'ladder' }, 'platform.gates': { total: 0, known: true, rows: [], unit: 'gate' } });
  const spy = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'a' }, { label: 'b' }, { label: 'a' }], total: 3 } as never);
  location.hash = '#/build';
  const r = parse('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  app = mount(ViewBuild, { target: document.body, props: { route: r.route as Route, map: { doc: { x: 1 }, rungs: [{}, {}], ladders: [{ path: [], gates: {} }] } as never } });
  flushSync(); await tick(); await new Promise((f) => setTimeout(f, 0)); flushSync();
  for (let i = 0; i < 4; i++) { await tick(); await new Promise((f) => setTimeout(f, 0)); flushSync(); }
  // one figure, one place (2026-12-29): a door names what it opens; the services, environments, ladders and gates are
  // counted on the pages it opens, never on the door
  expect(document.querySelectorAll('[data-bk-count]')).toHaveLength(0);
  spy.mockRestore();
});

// a fleet larger than one read states the total the read answers, so no count stops at the page size
it('draws no service count on the service door, whatever the fleet\'s size', async () => {
  const { api } = await import('../../../lib/api.ts');
  const { vi } = await import('vitest');
  const spy = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'a' }, { label: 'b' }], total: 11061 } as never);
  // the fleet's services are the served services.declared (pkg/facts), every one, never the read's page
  const { serveFacts } = await import('../../data/facts.testkit.ts');
  serveFacts({ 'services.declared': { total: 11061, known: true, rows: ['a', 'b'], unit: 'service' } });
  location.hash = '#/build';
  const r = parse('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  app = mount(ViewBuild, { target: document.body, props: { route: r.route as Route, map: { doc: { x: 1 }, rungs: [], ladders: [] } as never } });
  for (let i = 0; i < 4; i++) { await tick(); await new Promise((f) => setTimeout(f, 0)); flushSync(); }
  expect(document.querySelector('[data-bk-count="service"]')).toBeNull(); // one figure, one place: counted on the page it opens
  spy.mockRestore();
});

// cold test 11 C15: each door's card reads as something to click, ending on an Open button inside its link
it('ends each door card on an Open button inside its link', async () => {
  location.hash = '#/build';
  const r = parse('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  app = mount(ViewBuild, { target: document.body, props: { route: r.route as Route, map: { doc: { x: 1 }, rungs: [], ladders: [] } as never } });
  flushSync();
  const doors = [...document.querySelectorAll('[data-bk-door]')];
  expect(doors.length).toBeGreaterThan(0);
  expect(doors.every((d) => d.querySelector('.btn[data-bk-go]')?.textContent === 'Open')).toBe(true);
});

it('cold test 14 M16 and M14: says what a level is before any card names one, and each Open is read by assistive technology', async () => {
  location.hash = '#/build';
  const r = parse('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  app = mount(ViewBuild, { target: document.body, props: { route: r.route as Route, map: { doc: { x: 1 }, rungs: [], ladders: [] } as never } });
  flushSync();
  const intro = document.querySelector('[data-bk-levels-intro]')!;
  expect(intro.textContent).toContain('Building is choosing how deep to go. You start at a service');
  expect(intro.textContent).not.toMatch(/Level \d/);
  // #706 4.1: no New service button in the header; the A service door opens the builder, the levels behind How Build is organised
  expect(document.querySelector('[data-bk-new]')).toBeNull();
  expect(document.querySelector('[data-bk-door="service"]')?.getAttribute('href')).toBe(BUILD_GOALS.service[1]);
  expect(intro.closest('details[data-bk-howorg]')?.querySelector('summary')?.textContent).toBe('How Build is organised');
  // text diet (2026-12-29): the levels are listed once, under How Build is organised, never repeated on the doors
  expect(intro.compareDocumentPosition(document.querySelector('[data-bk-lvs]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(document.querySelector('[data-bk-lv]')).toBeNull();
  expect([...document.querySelectorAll('[data-bk-go]')].every((b) => !b.closest('[aria-hidden="true"]'))).toBe(true);
  expect(document.querySelector('[data-bk-door="platform"]')?.textContent).toContain('Where services run and under which rules.');
  // cold test 15 M5: the intro says what the deepest level changes, in words, and never says door or ladders
  expect(intro.textContent).toContain('down to what creates the resources and where it may act.');
  expect(document.querySelector('.purpose')?.textContent).not.toMatch(/door/);
  expect(document.querySelector('[data-bk-door="platform"] > .more')?.textContent).not.toContain('ladders');
});
