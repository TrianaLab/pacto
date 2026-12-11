// The one fleet view (#600 M15n3): the whole fleet and a focused service are one isometric stage with the same
// controls, the problems beside it hold what it draws, a problem or a model focuses it and leaving the focus clears
// ?focus=. No canvas map is left.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import FleetMap from './FleetMap.svelte';
import { FleetMapStore } from '../data/api/map.ts';
import { mapAnswer, nodesPage } from '../../lib/fleetMap/testkit';
import { reactiveProps } from '../../testkit.svelte.ts';
import { focus, exitFocus, setFocus } from './focus.svelte.ts';
import { loadFocus } from '../data/api/entity.ts';
import { measure } from '../kit/focus.ts';

measure.width = (t: string) => t.length * 6.5; // jsdom draws no text

vi.mock('../data/api/entity.ts', async (orig) => ({ ...(await orig<typeof import('../data/api/entity.ts')>()), loadFocus: vi.fn(async () => null) }));
vi.mock('../data/api/home.ts', async (orig) => ({ ...(await orig<typeof import('../data/api/home.ts')>()), readAttention: vi.fn(async () => ({ items: [] })), readDecisions: vi.fn(async () => []), reposOf: vi.fn(async () => ({ rows: [], total: 0 })), listPage: vi.fn(async () => ({ rows: [], total: 0 })), firstDeclared: vi.fn(async () => '') }));

let done = () => {};
beforeEach(() => { history.replaceState(null, '', '#/'); exitFocus(); vi.mocked(loadFocus).mockReset(); });
afterEach(() => { done(); exitFocus(); });

const item = (svc: string, sev = 'error') => ({ code: 'X', category: 'out-of-range', severity: sev, service: svc, summary: 'its range excludes the provider', entity: { key: `service:${svc}`, label: svc } });
const model = (name: string, callers: string[] = []) => ({ name, key: name, domain: 'payments', team: 'pay', state: 'ok', version: '1.0.0', consumers: callers.map((c) => ({ name: c, state: 'ok', domain: 'shop', recon: 'both' })), deps: [], claims: [], targets: [], problems: [] });
async function mountView(props: Record<string, unknown> = {}) {
  const map = vi.fn(async () => mapAnswer());
  const nodes = vi.fn(async (q: { group: string; limit?: number }) => nodesPage(q.group, q.group === 'payments' ? [{ name: 'pay-api', severity: 'error' }, { name: 'ledger' }] : [{ name: 'cart' }]));
  const store = new FleetMapStore({ map, nodes }, 120);
  const p = reactiveProps({ store, items: [item('pay-api'), item('cart', 'warning')] as never[], decisions: [], scope: {}, ...props } as Record<string, unknown>);
  const target = document.body.appendChild(document.createElement('div'));
  const c = mount(FleetMap, { target, props: p as never });
  done = () => { unmount(c); target.remove(); done = () => {}; };
  await vi.waitFor(() => expect(target.querySelector('.fleet-view .iso-stage')).not.toBeNull());
  return { target, store, map, nodes, p };
}
const names = (t: Element, sel: string) => [...t.querySelectorAll(sel)].map((e) => e.textContent?.trim());

describe('the fleet view', () => {
  it('draws the whole fleet as one platform per group, the services of each read once, and no canvas', async () => {
    const { target, nodes } = await mountView();
    const models = () => [...target.querySelectorAll('.iso-n[aria-label]')].map((e) => e.getAttribute('aria-label')!.split(',')[0].split(' ').pop());
    await vi.waitFor(() => expect(models()).toEqual(expect.arrayContaining(['pay-api', 'ledger', 'cart'])));
    expect(target.querySelector('canvas')).toBeNull();
    expect(names(target, 'text.eng').join(' ')).toMatch(/PAYMENTS|Payments/i);
    expect(nodes.mock.calls.map((c) => [c[0].group, c[0].limit])).toEqual(expect.arrayContaining([['payments', 120], ['checkout', 120]]));
  });

  it('offers Group by Domain, Team and Environment, never Cluster, and writes the address', async () => {
    const { target } = await mountView();
    expect(names(target, '#seg-group button')).toEqual(['Domain', 'Team', 'Environment']);
    (target.querySelector('#seg-group [data-v="env"]') as HTMLElement).click();
    expect(location.hash).toContain('group=env');
  });

  it('lists the problems of the whole fleet, and of the focused service and its neighbours only', async () => {
    const { target } = await mountView();
    await vi.waitFor(() => expect(names(target, '#me-queue .mq-t b')).toEqual(expect.arrayContaining(['pay-api', 'cart'])));
    setFocus(model('ledger', ['pay-api']) as never);
    flushSync();
    await vi.waitFor(() => expect(names(target, '#me-queue .mq-t b')).toEqual(['pay-api']));
    expect(target.querySelector('#mapwrap')?.getAttribute('data-focus')).toBe('ledger');
  });

  it('selecting a problem focuses the drawing on its service', async () => {
    vi.mocked(loadFocus).mockResolvedValue(model('cart') as never);
    const { target } = await mountView();
    await vi.waitFor(() => expect(target.querySelector('#me-queue .mq-i[data-mq="1"] a')).not.toBeNull());
    (target.querySelector('#me-queue .mq-i[data-mq="1"] .mq-cmd') as HTMLElement).dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await vi.waitFor(() => expect(focus.S?.name).toBe('cart'));
    expect(vi.mocked(loadFocus)).toHaveBeenCalledWith('cart');
  });

  it('selecting a model focuses the drawing on it, with Whole fleet › domain › service', async () => {
    vi.mocked(loadFocus).mockResolvedValue(model('ledger') as never);
    const { target } = await mountView();
    await vi.waitFor(() => expect(target.querySelector('.iso-n[aria-label*="ledger"]')).not.toBeNull());
    (target.querySelector('.iso-n[aria-label*="ledger"]') as HTMLElement).dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await vi.waitFor(() => expect(target.querySelector('.iso-crumb')?.textContent).toBe('Whole fleet › payments › ledger'));
  });

  it('leaving a focus clears ?focus= from the address', async () => {
    vi.mocked(loadFocus).mockResolvedValue(model('ledger') as never);
    history.replaceState(null, '', '#/?focus=ledger&scope=fleet');
    const { target } = await mountView();
    await vi.waitFor(() => expect(target.querySelector('.iso-crumb')).not.toBeNull());
    (target.querySelector('[data-iso-up]') as HTMLElement).click();
    flushSync();
    expect(focus.S).toBeNull();
    expect(location.hash).toBe('#/?scope=fleet');
  });

  it('reloads for the scope the picker moves to, and reads nothing new for the same scope', async () => {
    const { p, map } = await mountView({ scope: { scope: 'teams', teams: 'team:payments' } });
    (p as { scope: object }).scope = {};
    flushSync();
    await vi.waitFor(() => expect(map).toHaveBeenCalledTimes(2));
    (p as { scope: object }).scope = {};
    flushSync(); await new Promise((r) => setTimeout(r, 0));
    expect(map.mock.calls.map((q) => (q as unknown as [{ scope?: string }])[0].scope ?? 'fleet')).toEqual(['teams', 'fleet']);
  });
});
