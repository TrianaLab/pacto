import { describe, it, expect } from 'vitest';
import { focus, focusService, exitFocus } from './focus.svelte.ts';
import { FleetMapStore } from '../data/api/map.ts';

const node = (key: string, name: string) => ({ key, name, href: '', x: 0, y: 0 }) as never;
const answer = { focus: node('service:pay', 'pay'), group: 'payments', hops: 1, meta: { asOf: 'now' }, edges: [], columns: [{ hop: -1, total: 12, nodes: [node('service:web', 'web')] }] } as never;

describe('focus mode state', () => {
  it('lays out the answer, keeps the item and leaves on exit', async () => {
    focus.store = new FleetMapStore({ map: async () => ({}) as never, nodes: async () => ({}) as never, focus: async () => answer });
    expect(await focusService('pay', { item: { code: 'x' } as never })).toBe(true);
    expect(focus.L?.callers).toBe(12);
    expect(focus.item).toEqual({ code: 'x' });
    exitFocus(false);
    expect([focus.L, focus.item, focus.restore]).toEqual([null, null, false]);
  });

  it('answers false and keeps the map when the read fails, so the caller opens the page instead', async () => {
    focus.store = new FleetMapStore({ map: async () => ({}) as never, nodes: async () => ({}) as never, focus: async () => { throw new Error('no'); } });
    expect(await focusService('pay')).toBe(false);
    expect(focus.L).toBeNull();
  });
});
