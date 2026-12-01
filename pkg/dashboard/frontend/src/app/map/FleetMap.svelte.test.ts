// The Home map's wheel (#600): every wheel event zooms by its whole step at once, so a burst of events compounds, and
// zooming never reloads the map. An animated move restarted by each event kept only a sliver of each step.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import FleetMap from './FleetMap.svelte';
import { FleetMapStore } from '../data/api/map.ts';
import { mapAnswer, nodesPage, recordingContext } from '../../lib/fleetMap/testkit';
import { reactiveProps } from '../../testkit.svelte.ts';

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
