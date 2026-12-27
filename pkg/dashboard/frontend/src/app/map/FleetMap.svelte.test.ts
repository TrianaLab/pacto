// The fleet view (#600 M15t): Home draws the whole fleet as the 2D map with the controls and the problems beside it;
// the isometric 3D view is the detail level of one service. A click on a service, a problem, ?focus= or the service page
// opens that service's 3D neighbourhood, and leaving it brings the 2D map back. No whole fleet is drawn in 3D.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import FleetMap from './FleetMap.svelte';
import { FleetMapStore } from '../data/api/map.ts';
import { mapAnswer, nodesPage, recordingContext } from '../../lib/fleetMap/testkit';
import { reactiveProps } from '../../testkit.svelte.ts';
import { fitView, toScreen } from '../../lib/fleetMap/view';
import { focus, exitFocus, setFocus } from './focus.svelte.ts';
import { loadFocus } from '../data/api/entity.ts';
import { measure } from '../kit/focus.ts';
import { api } from '../../lib/api.ts';
import { serveFacts } from '../data/facts.testkit.ts';
import { resetCore } from '../data/core.ts';
import { att } from '../data/attention.svelte.ts';

measure.width = (t: string) => t.length * 6.5; // jsdom draws no text

vi.mock('../data/api/entity.ts', async (orig) => ({ ...(await orig<typeof import('../data/api/entity.ts')>()), loadFocus: vi.fn(async () => null) }));
vi.mock('../data/api/home.ts', async (orig) => ({ ...(await orig<typeof import('../data/api/home.ts')>()), readAttention: vi.fn(async () => ({ items: [] })), reposOf: vi.fn(async () => ({ rows: [], total: 0 })), listPage: vi.fn(async () => ({ rows: [], total: 0 })), firstDeclared: vi.fn(async () => '') }));

let ctx = recordingContext();
let done = () => {};
beforeEach(() => {
  ctx = recordingContext();
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(() => ctx as never);
  vi.spyOn(HTMLCanvasElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 0, y: 0, left: 0, top: 0, right: 800, bottom: 500, width: 800, height: 500, toJSON: () => ({}) } as DOMRect);
  vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => setTimeout(() => cb(performance.now()), 0) as unknown as number);
  vi.stubGlobal('cancelAnimationFrame', (id: number) => clearTimeout(id));
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} });
  history.replaceState(null, '', '#/');
  exitFocus();
  vi.mocked(loadFocus).mockReset();
  // the queue beside the map draws the attention model, read from the same attention list the map is given
  resetCore(); att.input = null; att.acted = [];
  vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [item('payments-0'), item('cart', 'warning')] } as never);
  // the served To do the queue lists (RC02): both problems are the reader's to fix
  serveFacts({ 'todo.fix': { total: 2, known: true, rows: ['range:payments-0', 'range:cart'], unit: 'problem' }, 'todo.decide': { total: 0, known: true, rows: [], unit: 'decision' }, 'todo.review': { total: 0, known: true, rows: [], unit: 'review' } });
});
afterEach(() => { done(); exitFocus(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

const tick = () => new Promise((r) => setTimeout(r, 0));
const VP = { w: 800, h: 500 };
const item = (svc: string, sev = 'error') => ({ fixKey: `range:${svc}`, code: 'X', category: 'out-of-range', severity: sev, service: svc, summary: 'its range excludes the provider', entity: { key: `service:${svc}`, label: svc } });
// the service model as loadFocus answers it: its callers are the served service.callers (serveFacts), never a list it carries
const model = (name: string) => ({ name, key: name, domain: 'payments', team: 'pay', state: 'ok', version: '1.0.0', callers: { key: 'service.callers', object: name }, deps: [], claims: [], targets: [], problems: [] });
async function mountView(props: Record<string, unknown> = {}, over: Parameters<typeof mapAnswer>[1] = {}) {
  const answer = mapAnswer('snap-1', over);
  const map = vi.fn(async (q: { scope?: string }) => (q.scope ? mapAnswer('snap-1', { groups: answer.groups!.slice(0, 1) }) : answer));
  const nodes = vi.fn(async (q: { group: string }) => nodesPage(q.group, [{}]));
  const store = new FleetMapStore({ map, nodes });
  const p = reactiveProps({ store, items: [item('payments-0'), item('cart', 'warning')] as never[], decisions: [], scope: {}, ...props } as Record<string, unknown>);
  const target = document.body.appendChild(document.createElement('div'));
  const c = mount(FleetMap, { target, props: p as never });
  done = () => { unmount(c); target.remove(); done = () => {}; };
  await vi.waitFor(() => expect(store.answer).not.toBeNull());
  await new Promise((r) => setTimeout(r, 400)); // the fit glides in over 240 ms
  for (let i = 0; i < 5; i++) await tick();
  flushSync();
  const at = (x: number, y: number) => toScreen(fitView(answer.bounds!, VP), x, y);
  return { target, store, map, p, at, cv: target.querySelector('canvas#cv') };
}
const click = (cv: Element, [x, y]: [number, number]) => {
  cv.dispatchEvent(new MouseEvent('pointerdown', { clientX: x, clientY: y, bubbles: true }));
  cv.dispatchEvent(new MouseEvent('pointerup', { clientX: x, clientY: y, bubbles: true }));
};
const names = (t: Element, sel: string) => [...t.querySelectorAll(sel)].map((e) => e.textContent?.trim());
// the zoom the last frame drew: the first group's bubble is drawn at radius r * k (payments, r 40)
const k = () => (ctx.calls.filter((c) => c.name === 'arc').find((c) => (c.args[2] as number) > 1)?.args[2] as number) / 40;

describe('the fleet view', () => {
  it('draws the whole fleet as the 2D map, never in 3D', async () => {
    const { target, cv } = await mountView();
    expect(cv).not.toBeNull();
    expect(ctx.calls.some((c) => c.name === 'arc')).toBe(true);
    expect(target.querySelector('.iso-stage')).toBeNull();
    expect(target.querySelector('#ladder')).not.toBeNull();
  });

  it('offers Group by Domain, Team and Environment, never Cluster, and writes the address', async () => {
    const { target } = await mountView();
    expect(names(target, '#seg-group button')).toEqual(['Domain', 'Team', 'Environment']);
    (target.querySelector('#seg-group [data-v="env"]') as HTMLElement).click();
    expect(location.hash).toContain('group=env');
  });

  // the shared drawing controls (#600 M16 phase 5): a legend drawn in the map's own dashes and a Table view over both renderers
  it('offers a legend in the map\'s own line styles and a Table view that takes the drawing\'s place', async () => {
    const { EDGE_DASH } = await import('../../lib/fleetMap/render');
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [], total: 0, count: 0, limit: 50, offset: 0, truncated: false } as never);
    const { target } = await mountView();
    const leg = target.querySelector('#map-leg')!;
    expect(leg.hasAttribute('open')).toBe(false);
    expect(leg.querySelector('[data-leg="expectedOnly"] line')!.getAttribute('stroke-dasharray')).toBe(EDGE_DASH.expectedOnly.join(' '));
    expect(leg.querySelector('[data-leg="matched"] line')!.hasAttribute('stroke-dasharray')).toBe(false);
    (target.querySelector('#table-view') as HTMLElement).click();
    expect(location.hash).toContain('table=1');
    flushSync();
    await vi.waitFor(() => expect(target.querySelector('.fleet-table')).not.toBeNull());
    expect((target.querySelector('.graph') as HTMLElement).hidden).toBe(true);
    expect(target.querySelector('#table-view')!.getAttribute('aria-pressed')).toBe('true');
  });

  it('opens the 3D neighbourhood of the service under a click, with Whole fleet › domain › service', async () => {
    vi.mocked(loadFocus).mockResolvedValue(model('payments-0') as never);
    const { target, cv, at } = await mountView();
    click(cv!, at(0, 0)); // payments-0 sits on the payments group's centre
    await vi.waitFor(() => expect(target.querySelector('.graph > .iso-stage')).not.toBeNull());
    expect(vi.mocked(loadFocus)).toHaveBeenCalledWith('payments-0');
    expect(target.querySelector('.iso-crumb')?.textContent).toBe('Whole fleet › payments › payments-0');
    // one Full screen button: the 2D map's controls step aside
    expect(target.querySelectorAll('#map-fs')).toHaveLength(1);
    expect(target.querySelector('#ladder')).toBeNull();
  });

  it('opens the page of a service Pacto cannot focus', async () => {
    const { cv, at } = await mountView();
    click(cv!, at(0, 0));
    await vi.waitFor(() => expect(location.hash).toBe('#/services/payments-0'));
  });

  it('lists the problems of the whole fleet; a selected node filters the list to it and offers its page', async () => {
    const { target } = await mountView();
    await vi.waitFor(() => expect(names(target, '#me-queue .mq-t b')).toEqual(expect.arrayContaining(['payments-0', 'cart'])));
    setFocus(model('payments-0') as never);
    flushSync();
    await vi.waitFor(() => expect(names(target, '#me-queue .mq-t b')).toEqual(['payments-0']));
    expect(target.querySelector('#mapwrap')?.getAttribute('data-focus')).toBe('payments-0');
    expect(target.querySelector('.graph > .iso-stage')).not.toBeNull();
    const pick = target.querySelector('[data-mq-pick]')!;
    // R12: the picked node's count and Home's total are the served todo.* (pkg/facts), still being read here (…, never unknown
    // while on its way): never a client count
    expect(pick.textContent).toContain('payments-0 · … of the …');
    expect(pick.querySelector('a[data-open]')?.textContent).toBe('Open payments-0');
    expect(pick.querySelector('a[data-open]')?.getAttribute('href')).toBe('#/services/payments-0');
    (pick.querySelector('[data-back]') as HTMLElement).click();
    flushSync();
    expect(focus.S).toBeNull();
    expect(target.querySelector('[data-mq-pick]')).toBeNull();
  });

  it('moving through the list lights a service and never swaps the drawing', async () => {
    const { target } = await mountView();
    await vi.waitFor(() => expect(target.querySelector('#me-queue .mq-i[data-mq="1"] a')).not.toBeNull());
    (target.querySelector('#me-queue .mq-i[data-mq="1"] a') as HTMLElement).dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await tick();
    expect(focus.S).toBeNull();
    expect(vi.mocked(loadFocus)).not.toHaveBeenCalled();
  });

  it('leaving a focus clears ?focus= and brings the 2D map back', async () => {
    vi.mocked(loadFocus).mockResolvedValue(model('ledger') as never);
    history.replaceState(null, '', '#/?focus=ledger&scope=fleet');
    const { target } = await mountView();
    await vi.waitFor(() => expect(target.querySelector('.iso-crumb')).not.toBeNull());
    (target.querySelector('[data-iso-up]') as HTMLElement).click();
    flushSync();
    expect(focus.S).toBeNull();
    expect(location.hash).toBe('#/?scope=fleet');
    expect(target.querySelector('.iso-stage')).toBeNull();
    expect(target.querySelector('#ladder')).not.toBeNull();
  });

  it('on a service page draws only that service in 3D, its way up leads Home', async () => {
    const { target } = await mountView({ svc: model('ledger') });
    await vi.waitFor(() => expect(target.querySelector('.graph > .iso-stage')).not.toBeNull());
    expect(target.querySelector('canvas')).toBeNull();
    expect(target.querySelector('.iso-crumb')?.textContent).toBe('Home › payments › ledger');
    (target.querySelector('[data-iso-up]') as HTMLElement).click();
    expect(location.hash).toBe('#/');
  });

  it('zooms by every event of a wheel burst at once, without reloading the map', async () => {
    const { cv, map } = await mountView();
    ctx.reset(); await tick();
    // cold test 8 B1: before the person is in the map, the wheel is the page's
    const pass = new WheelEvent('wheel', { deltaY: -50, clientX: 400, clientY: 250, cancelable: true }); cv!.dispatchEvent(pass); await tick();
    expect(pass.defaultPrevented, 'the wheel scrolls the page').toBe(false);
    (cv as HTMLElement).focus();
    cv!.dispatchEvent(new WheelEvent('wheel', { deltaY: -50, clientX: 400, clientY: 250, cancelable: true }));
    await tick();
    const k0 = k();
    ctx.reset();
    for (let i = 0; i < 4; i++) cv!.dispatchEvent(new WheelEvent('wheel', { deltaY: -50, clientX: 400, clientY: 250, cancelable: true }));
    await tick();
    expect(k() / k0).toBeCloseTo(Math.exp(4 * 50 * 0.0018), 3);
    expect(map).toHaveBeenCalledTimes(1);
  });

  it('reloads for the scope the picker moves to, and reads nothing new for the same scope', async () => {
    const { p, map } = await mountView({ scope: { scope: 'teams', teams: 'team:payments' } });
    (p as { scope: object }).scope = {};
    flushSync();
    await vi.waitFor(() => expect(map).toHaveBeenCalledTimes(2));
    (p as { scope: object }).scope = {};
    flushSync(); await tick();
    expect(map.mock.calls.map((q) => (q as unknown as [{ scope?: string }])[0].scope ?? 'fleet')).toEqual(['teams', 'fleet']);
  });
});
