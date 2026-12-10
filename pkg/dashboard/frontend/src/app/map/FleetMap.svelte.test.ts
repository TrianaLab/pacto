// The Home map's wheel (#600): every wheel event zooms by its whole step at once, so a burst of events compounds, and
// zooming never reloads the map. An animated move restarted by each event kept only a sliver of each step.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import FleetMap from './FleetMap.svelte';
import { FleetMapStore } from '../data/api/map.ts';
import { mapAnswer, nodesPage, recordingContext } from '../../lib/fleetMap/testkit';
import { reactiveProps } from '../../testkit.svelte.ts';
import { fitView, toScreen } from '../../lib/fleetMap/view';
import { focus, exitFocus } from './focus.svelte.ts';
import { loadIso } from '../data/api/entity.ts';

vi.mock('../data/api/entity.ts', async (orig) => ({ ...(await orig<typeof import('../data/api/entity.ts')>()), loadIso: vi.fn(async () => null) }));

let ctx = recordingContext();
let done = () => {};
beforeEach(() => {
  ctx = recordingContext();
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(() => ctx as never);
  vi.spyOn(HTMLCanvasElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 0, y: 0, left: 0, top: 0, right: 800, bottom: 500, width: 800, height: 500, toJSON: () => ({}) } as DOMRect);
  vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => setTimeout(() => cb(performance.now()), 0) as unknown as number);
  vi.stubGlobal('cancelAnimationFrame', (id: number) => clearTimeout(id));
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} });
  location.hash = '#/';
});
afterEach(() => { done(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

const tick = () => new Promise((r) => setTimeout(r, 0));
// the zoom the last frame drew: the first group's bubble is drawn at radius r * k (payments, r 40)
const k = () => (ctx.calls.filter((c) => c.name === 'arc').find((c) => (c.args[2] as number) > 1)?.args[2] as number) / 40;

describe('FleetMap wheel', () => {
  it('zooms by every event of a burst at once, without reloading the map', async () => {
    const map = vi.fn(async () => mapAnswer());
    const store = new FleetMapStore({ map, nodes: async (q) => nodesPage(q.group, [{}]) });
    const target = document.body.appendChild(document.createElement('div'));
    const c = mount(FleetMap, { target, props: { store, groupBy: 'domain', scope: {}, lens: 'both', problems: false, fs: false, items: [] } });
    done = () => { unmount(c); target.remove(); done = () => {}; };
    await vi.waitFor(() => expect(store.answer).not.toBeNull());
    await new Promise((r) => setTimeout(r, 400)); // the fit glides in over 240 ms
    for (let i = 0; i < 5; i++) await tick();
    flushSync();
    ctx.reset(); await tick(); // nothing moves: no frame
    const cv = target.querySelector('canvas#cv')!;
    cv.dispatchEvent(new WheelEvent('wheel', { deltaY: -50, clientX: 400, clientY: 250, cancelable: true }));
    await tick();
    const k0 = k();
    ctx.reset();
    for (let i = 0; i < 4; i++) cv.dispatchEvent(new WheelEvent('wheel', { deltaY: -50, clientX: 400, clientY: 250, cancelable: true }));
    await tick(); // one frame later the whole burst is in
    expect(k() / k0).toBeCloseTo(Math.exp(4 * 50 * 0.0018), 3);
    // a line delta (Firefox) reads as 16 px a line
    ctx.reset();
    cv.dispatchEvent(new WheelEvent('wheel', { deltaY: 3, deltaMode: 1, clientX: 400, clientY: 250, cancelable: true }));
    const k1 = k0 * Math.exp(4 * 50 * 0.0018);
    await tick();
    expect(k() / k1).toBeCloseTo(Math.exp(-3 * 16 * 0.0018), 3);
    expect(map).toHaveBeenCalledTimes(1);
  });
});

describe('FleetMap scope', () => {
  it('reloads the map for the scope the picker moves to (your team to Everything), and fits it', async () => {
    const map = vi.fn(async (q: { scope?: string }) => mapAnswer('snap-1', q.scope ? { groups: mapAnswer().groups!.slice(0, 1) } : {}));
    const store = new FleetMapStore({ map, nodes: async (q) => nodesPage(q.group, [{}]) });
    const props = reactiveProps({ store, groupBy: 'domain' as const, scope: { scope: 'teams', teams: 'team:payments' } as { scope?: 'teams'; teams?: string }, lens: 'both' as const, problems: false, fs: false, items: [] });
    const target = document.body.appendChild(document.createElement('div'));
    const c = mount(FleetMap, { target, props });
    done = () => { unmount(c); target.remove(); done = () => {}; };
    await vi.waitFor(() => expect(store.answer?.groups).toHaveLength(1));
    props.scope = {};
    flushSync();
    await vi.waitFor(() => expect(store.answer?.groups).toHaveLength(2));
    expect(map.mock.calls.map((q) => q[0].scope ?? 'fleet')).toEqual(['teams', 'fleet']);
    // the same scope again (a lens or group change rebuilds the object) reads nothing new
    props.scope = {};
    flushSync(); await tick();
    expect(map).toHaveBeenCalledTimes(2);
  });
});

// clickAt (#600): a click on a service opens it, Shift focuses it, a double click opens it, and on the Groups
// level (which draws no service) a click on a group zooms into it. The port used to select a hidden service at the Groups
// level and only ever open the side panel, so a click on the Home map's default view did nothing a reader could see.
describe('FleetMap click', () => {
  const VP = { w: 800, h: 500 };
  async function mountMap(over: Parameters<typeof mapAnswer>[1] = {}) {
    const answer = mapAnswer('snap-1', over);
    const store = new FleetMapStore({ map: async () => answer, nodes: async (q) => nodesPage(q.group, [{}]) });
    const target = document.body.appendChild(document.createElement('div'));
    const c = mount(FleetMap, { target, props: { store, groupBy: 'domain', scope: {}, lens: 'both', problems: false, fs: false, items: [] } });
    done = () => { exitFocus(); unmount(c); target.remove(); done = () => {}; };
    await vi.waitFor(() => expect(store.answer).not.toBeNull());
    await new Promise((r) => setTimeout(r, 400)); // the fit glides in over 240 ms
    for (let i = 0; i < 5; i++) await tick();
    flushSync();
    // where a world point is on screen in the fitted view
    const at = (x: number, y: number) => toScreen(fitView(answer.bounds!, VP), x, y);
    return { target, cv: target.querySelector('canvas#cv')!, at };
  }
  const click = (cv: Element, [x, y]: [number, number], init: MouseEventInit = {}) => {
    cv.dispatchEvent(new MouseEvent('pointerdown', { clientX: x, clientY: y, bubbles: true, ...init }));
    cv.dispatchEvent(new MouseEvent('pointerup', { clientX: x, clientY: y, bubbles: true, ...init }));
  };
  const current = (t: Element) => t.querySelector('#ladder [aria-current="step"]')?.textContent;

  it('opens the service under a click and keeps the panel closed', async () => {
    const { cv, target, at } = await mountMap();
    expect(current(target)).not.toBe('Groups');
    click(cv, at(0, 0)); // payments-0 sits on the payments group's centre
    expect(location.hash).toBe('#/services/payments-0');
    expect((target.querySelector('#panel') as HTMLElement).hidden).toBe(true);
  });

  it('opens the service under a double click', async () => {
    const { cv, at } = await mountMap();
    const [x, y] = at(0, 0);
    cv.dispatchEvent(new MouseEvent('dblclick', { clientX: x, clientY: y, bubbles: true }));
    expect(location.hash).toBe('#/services/payments-0');
  });

  it('focuses the service under a Shift click, and opens nothing when it has no contract to draw', async () => {
    const { cv, at } = await mountMap();
    click(cv, at(0, 0), { shiftKey: true });
    await vi.waitFor(() => expect(loadIso).toHaveBeenCalledWith('payments-0'));
    expect(location.hash).toBe('#/');
    expect(focus.S).toBeNull();
  });

  // one drawing of a focused service: the isometric neighbourhood its page draws, over the map's canvas, with the crumb
  // back to the whole fleet; the old 2D focus diagram is gone
  it('draws a focused service as the isometric neighbourhood, with Whole fleet › domain › service', async () => {
    const m = { name: 'payments-0', domain: 'payments', team: 'pay', state: 'ok', version: '1.0.0', consumers: [{ name: 'web', state: 'ok', domain: 'shop', compatibility: '^1.0.0', recon: 'both' }, { name: 'audit', state: 'ok', recon: 'observed' }], deps: [], claims: [], targets: [] };
    vi.mocked(loadIso).mockResolvedValueOnce(m as never);
    const { cv, target, at } = await mountMap();
    click(cv, at(0, 0), { shiftKey: true });
    await vi.waitFor(() => expect(target.querySelector('.graph > .iso-stage')).not.toBeNull());
    const st = target.querySelector('.graph > .iso-stage')!;
    expect(st.querySelector('.iso-crumb')?.textContent).toBe('Whole fleet › payments › payments-0');
    expect([...st.querySelectorAll('.iso-e .lb text')].map((t) => t.textContent)).toEqual(expect.arrayContaining(['accepts ^1.0.0', 'inferred']));
    (st.querySelector('[data-iso-up]') as HTMLElement).click();
    flushSync();
    expect(focus.S).toBeNull();
    expect(target.querySelector('.iso-stage')).toBeNull();
  });
  // #600 M15n2 leftover (c): leaving a focus opened by ?focus= clears it from the address
  it('leaving a focus clears ?focus= from the address', async () => {
    const m = { name: 'payments-0', domain: 'payments', team: 'pay', state: 'ok', version: '1.0.0', consumers: [], deps: [], claims: [], targets: [] };
    vi.mocked(loadIso).mockResolvedValueOnce(m as never);
    history.replaceState(null, '', '#/?focus=payments-0&scope=fleet');
    const { target } = await mountMap();
    await vi.waitFor(() => expect(target.querySelector('.graph > .iso-stage')).not.toBeNull());
    (target.querySelector('.graph > .iso-stage [data-iso-up]') as HTMLElement).click();
    flushSync();
    expect(location.hash).toBe('#/?scope=fleet');
    history.replaceState(null, '', '#/');
  });

  it('zooms into the group under a click on the Groups level, and opens nothing', async () => {
    // a wide fleet fits on the Groups level, where the services are not drawn
    const base = mapAnswer();
    const { cv, target, at } = await mountMap({ bounds: { minX: -40, minY: -40, maxX: 2000, maxY: 40 }, groups: [base.groups![0], { ...base.groups![1], x: 1970 }] });
    expect(current(target)).toBe('Groups');
    const [x, y] = at(0, 0);
    cv.dispatchEvent(new MouseEvent('pointermove', { clientX: x, clientY: y, bubbles: true }));
    flushSync();
    expect(target.querySelector('#tip')?.textContent).toContain('Click to zoom in');
    click(cv, [x, y]);
    expect(location.hash).toBe('#/');
    await new Promise((r) => setTimeout(r, 400));
    for (let i = 0; i < 3; i++) await tick();
    flushSync();
    expect(current(target)).not.toBe('Groups');
    expect(focus.S).toBeNull();
  });
});

// The breadcrumb (#600, D-46): Whole fleet is plain text only while the map shows the whole fleet. Zoomed in on
// the gap between groups (two clusters side by side put the fitted centre on nothing) it stays a button back to the fit.
describe('FleetMap breadcrumb', () => {
  it('offers Whole fleet once the view leaves the fit, even with no group under the centre', async () => {
    const base = mapAnswer();
    const answer = mapAnswer('snap-1', { bounds: { minX: -40, minY: -40, maxX: 2000, maxY: 40 }, groups: [base.groups![0], { ...base.groups![1], x: 1970 }] });
    const store = new FleetMapStore({ map: async () => answer, nodes: async (q) => nodesPage(q.group, [{}]) });
    const target = document.body.appendChild(document.createElement('div'));
    const c = mount(FleetMap, { target, props: { store, groupBy: 'cluster', scope: {}, lens: 'both', problems: false, fs: false, items: [] } });
    done = () => { unmount(c); target.remove(); done = () => {}; };
    const settle = async () => { await new Promise((r) => setTimeout(r, 400)); for (let i = 0; i < 5; i++) await tick(); flushSync(); };
    await vi.waitFor(() => expect(store.answer).not.toBeNull());
    await settle();
    const crumb = () => target.querySelector('#crumbs')!.firstElementChild!;
    expect(crumb().tagName).toBe('BDI');
    (target.querySelector('#zin') as HTMLButtonElement).click();
    await settle();
    expect(crumb().tagName).toBe('BUTTON');
    (crumb() as HTMLButtonElement).click();
    await settle();
    expect(crumb().tagName).toBe('BDI');
  });
});

// meHi (#600, D-46/D-49): the queue's highlighted item flies the map to its service at the Names zoom and
// the breadcrumb names it; a hover (the same pan) never moves the map; Whole fleet hands the highlight back.
describe('FleetMap highlighted item', () => {
  it('flies to the highlighted service once, names it and clears it from Whole fleet', async () => {
    // a wide fleet fits on the Groups level
    const base = mapAnswer();
    const answer = mapAnswer('snap-1', { bounds: { minX: -40, minY: -40, maxX: 2000, maxY: 40 }, groups: [base.groups![0], { ...base.groups![1], x: 1970 }] });
    const store = new FleetMapStore({ map: async () => answer, nodes: async (q) => nodesPage(q.group, [{}]) });
    const onclearhi = vi.fn();
    const props = reactiveProps({ store, groupBy: 'cluster' as const, scope: {}, lens: 'both' as const, problems: false, fs: false, items: [], hi: null as null | { name: string; label: string; pan: number }, onclearhi });
    const target = document.body.appendChild(document.createElement('div'));
    const c = mount(FleetMap, { target, props });
    done = () => { unmount(c); target.remove(); done = () => {}; };
    const settle = async () => { await new Promise((r) => setTimeout(r, 400)); for (let i = 0; i < 5; i++) await tick(); flushSync(); };
    await vi.waitFor(() => expect(store.answer).not.toBeNull());
    await settle();
    const step = () => target.querySelector('#ladder [aria-current="step"]')?.textContent;
    expect(step()).toBe('Groups');
    props.hi = { name: 'payments-0', label: 'Not compliant', pan: 1 };
    flushSync(); await settle();
    expect(target.querySelector('#crumbs')!.textContent).toBe('Whole fleet›Not compliant: payments-0');
    expect(step()).toBe('Names');
    (target.querySelector('#zfit') as HTMLButtonElement).click();
    await settle();
    expect(step()).toBe('Groups');
    props.hi = { name: 'payments-0', label: 'Not compliant', pan: 1 }; // a hover keeps the pan: the map stays
    flushSync(); await settle();
    expect(step()).toBe('Groups');
    (target.querySelector('#crumbs button') as HTMLButtonElement).click();
    expect(onclearhi).toHaveBeenCalledOnce();
  });
});
