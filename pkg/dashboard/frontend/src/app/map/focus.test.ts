import { describe, it, expect, vi, beforeEach } from 'vitest';
import { focus, focusService, exitFocus, setFocus } from './focus.svelte.ts';
import { FleetMapStore } from '../data/api/map.ts';
import { loadFocus } from '../data/api/entity.ts';

vi.mock('../data/api/entity.ts', () => ({ loadFocus: vi.fn() }));
const load = vi.mocked(loadFocus);
const model = { name: 'pay', callers: { key: 'service.callers', object: 'pay' }, callerDress: {}, deps: [] } as never;

// The focus reads the same service model the service page's isometric neighbourhood draws (one drawing, one read).
describe('focus mode state', () => {
  beforeEach(() => { load.mockReset(); exitFocus(); focus.store = new FleetMapStore({ map: async () => ({}) as never, nodes: async () => ({}) as never }); });

  it('reads the service model, keeps the item and leaves on exit', async () => {
    load.mockResolvedValue(model);
    expect(await focusService('service:pay', { item: { code: 'x' } as never })).toBe(true);
    expect(load).toHaveBeenCalledWith('pay');
    expect(focus.S).toBe(model);
    expect(focus.item).toEqual({ code: 'x' });
    exitFocus();
    expect([focus.S, focus.item]).toEqual([null, null]);
  });

  it('answers false and keeps the whole fleet when the read fails, so the caller opens the page', async () => {
    load.mockRejectedValueOnce(new Error('no'));
    expect(await focusService('pay')).toBe(false);
    load.mockResolvedValueOnce(null);
    expect(await focusService('shop/Deployment')).toBe(false);
    expect(focus.S).toBeNull();
  });

  it('answers false with no map mounted, and draws only the newest of two focuses', async () => {
    focus.store = null;
    expect(await focusService('pay')).toBe(false);
    expect(load).not.toHaveBeenCalled();
    focus.store = new FleetMapStore({ map: async () => ({}) as never, nodes: async () => ({}) as never });
    let first!: (v: never) => void;
    load.mockImplementationOnce(() => new Promise((r) => (first = r))).mockResolvedValueOnce({ name: 'b' } as never);
    const a = focusService('a'); await focusService('b'); first({ name: 'a' } as never); await a;
    expect((focus.S as { name: string } | null)?.name).toBe('b');
  });
});

describe('setFocus', () => {
  it('puts an already read model in focus and drops a pending read', async () => {
    focus.store = new FleetMapStore({ map: async () => ({}) as never, nodes: async () => ({}) as never });
    let first!: (v: never) => void;
    load.mockImplementationOnce(() => new Promise((r) => (first = r)));
    const a = focusService('a');
    setFocus({ name: 'page' } as never);
    first({ name: 'a' } as never); await a;
    expect((focus.S as { name: string } | null)?.name).toBe('page');
  });
});
