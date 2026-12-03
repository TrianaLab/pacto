// DrillOverlay (#600 D4): focus on the level's question, Escape steps back, the
// breadcrumb names the path and plus and minus zoom from the keyboard.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import DrillOverlay from './DrillOverlay.svelte';
import type { DrillInput } from '../../lib/drill';

const input: DrillInput = {
  item: {
    entity: { kind: 'service', key: 'gw', label: 'gw', businessDomain: 'billing' }, service: 'gw', label: 'gw depends on pub',
    severity: 'warning', code: 'RANGE', category: 'out-of-range', summary: 'Out of range', reason: 'gw accepts pub ^1.8, and pub runs 2.7.16',
    nextStep: 'Ship a version of pub inside the range',
  },
  service: { entity: { kind: 'service', key: 'gw', label: 'gw', businessDomain: 'billing' }, ownership: { ref: { kind: 'owner', key: 'team:billing', label: 'billing', href: '/fleet/owners/team%3Abilling' } }, dependents: { total: 1, items: [{ kind: 'service', key: 'shop', label: 'shop' }] } },
  partial: false,
};

let app: ReturnType<typeof mount> | null = null;
const go = async (hash: string) => {
  history.replaceState(null, '', hash);
  window.dispatchEvent(new Event('hashchange'));
  flushSync();
  for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); }
  flushSync();
};
afterEach(async () => { if (app) unmount(app); app = null; document.body.innerHTML = ''; await go('#/'); });
const open = async (dp = '') => {
  await go(`#/fleet?drill=RANGE~service~gw~gw${dp ? `&dp=${dp}` : ''}`);
  app = mount(DrillOverlay, { target: document.body, props: { load: async () => input } });
  await go(location.hash);
  return document.querySelector('[data-testid="drill"]') as HTMLDialogElement;
};
const crumbs = () => [...document.querySelectorAll('.dcrumb a, .dcrumb [aria-current]')].map((e) => e.textContent);

describe('DrillOverlay', () => {
  it('opens at the service with its breadcrumb, the headline and the level question focused', async () => {
    const d = await open();
    expect(d.hasAttribute('open')).toBe(true);
    expect(crumbs()).toEqual(['Fleet', 'billing domain', 'gw']);
    expect(d.querySelector('[aria-current]')!.textContent).toBe('gw');
    expect(d.querySelector('.dq')!.textContent).toBe('gw depends on pub: gw accepts pub ^1.8, and pub runs 2.7.16');
    expect(document.activeElement?.textContent).toBe('What is around gw?');
  });

  it('zooms in with plus, out with minus and steps back on Escape', async () => {
    const d = await open();
    d.dispatchEvent(new KeyboardEvent('keydown', { key: '+', bubbles: true }));
    await go(location.hash);
    expect(new URLSearchParams(location.hash.split('?')[1]).get('dp')).toBe('fleet,domain,service,dependency');
    expect(crumbs().at(-1)).toBe('dependency pub');
    d.dispatchEvent(new KeyboardEvent('keydown', { key: '-', bubbles: true }));
    await go(location.hash);
    expect(crumbs().at(-1)).toBe('gw');
    d.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    await go(location.hash);
    expect(crumbs().at(-1)).toBe('billing domain');
  });

  it('closes when Escape steps back past the fleet', async () => {
    const d = await open('fleet');
    d.dispatchEvent(new Event('cancel', { cancelable: true }));
    await go(location.hash);
    expect(location.hash).toBe('#/fleet');
    expect(d.hasAttribute('open')).toBe(false);
  });

  it('goes out to the impact and offers the fix and the owner to contact', async () => {
    const d = await open();
    const out = d.querySelector('[data-testid="drill-impact"]') as HTMLAnchorElement;
    await go(out.getAttribute('href')!);
    expect(crumbs().at(-1)).toBe('impact');
    expect(d.querySelector('[data-testid="drill-level"]')!.textContent).toContain('shop');
    const fix = d.querySelector('[data-testid="drill-action"]')!;
    expect(fix.textContent).toContain('Ship a version of pub inside the range');
    expect(fix.querySelector('a[href="#/fleet/owners/team%3Abilling"]')!.textContent).toBe('billing');
  });

  it('says so when the problem is gone', async () => {
    await go('#/fleet?drill=X~service~gw~gw');
    app = mount(DrillOverlay, { target: document.body, props: { load: async () => { throw new Error('Pacto no longer reports this problem'); } } });
    await go(location.hash);
    expect(document.querySelector('[role="alert"]')!.textContent).toContain('no longer reports');
  });
});
