/**
 * A6 integration: the primary search affordance opens the global fleet EntitySearch
 * on fleet-capable hosts and the command palette otherwise; Cmd/Ctrl-K always opens
 * the command palette; and a non-fleet host never opens a dead fleet search. `api` is
 * mocked (spreading the real module so its typed error classes remain) and the route
 * is the fleet overview so only lightweight children mount.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount } from 'svelte';

const { caps } = vi.hoisted(() => ({ caps: { value: { fleet: true, impact: true } as { fleet: boolean; impact: boolean } } }));
vi.mock('./lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./lib/api.ts')>();
  const overview = {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', sources: [], completeness: 'complete' },
    summary: { services: 1, servicesNeedingAttention: 0, exactTargetLinks: 1 },
    attention: { total: 0, count: 0, truncated: false, items: [] },
    recentEvidence: { total: 0, count: 0, truncated: false, items: [] },
    entryPoints: [],
  };
  return {
    ...actual,
    api: {
      sources: async () => ({ sources: [] }),
      health: async () => ({ version: 'x' }),
      capabilities: async () => caps.value,
      services: async () => [],
      refresh: async () => ({}),
      fleetOverview: async () => overview,
      // The Overview's figures and map: never answered here.
      stats: () => new Promise(() => {}), fleetMap: () => new Promise(() => {}), fleetAttention: () => new Promise(() => {}),
      fleetEntities: async () => ({ meta: { schemaVersion: 'pacto.dev/fleet-product/v1' }, total: 0, count: 0, entities: [] }),
    },
  };
});

// @ts-expect-error — Svelte component has no declaration file
import App from './App.svelte';

function mountApp() {
  location.hash = '#/fleet';
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(App, { target });
  return { target, component };
}

/** The chrome renders once the session is read. */
const ready = (t: HTMLElement) => vi.waitFor(() => expect(t.querySelector('[data-testid="navbar-search"]')).not.toBeNull());

const esOpen = (t: HTMLElement) => !!t.querySelector('.es-panel');
const cpOpen = (t: HTMLElement) => !!t.querySelector('.cp-panel');
const cmdK = () => window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', metaKey: true, bubbles: true }));
const slash = () => window.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }));

const helpOpen = (t: HTMLElement) => !!(t.querySelector('[data-testid="keyboard-help"]') as HTMLDialogElement | null)?.open;
const press = (key: string, el: EventTarget = window) => el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
const tick = () => new Promise((r) => setTimeout(r, 0));

describe('App — search, palette and keys (A4)', () => {
  beforeEach(() => { caps.value = { fleet: true, impact: true }; location.hash = ''; });
  afterEach(() => { location.hash = ''; });

  it('the visible Search box, "/" and Cmd/Ctrl-K open the palette; its first row opens the entity search', async () => {
    const { target, component } = mountApp();
    await ready(target);

    (target.querySelector('[data-testid="navbar-search"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(cpOpen(target)).toBe(true));
    expect(esOpen(target)).toBe(false);
    press('Enter', target.querySelector('.cp-panel input')!);
    await vi.waitFor(() => expect(esOpen(target)).toBe(true));
    press('Escape', target.querySelector('.es-panel input')!);
    await vi.waitFor(() => expect(esOpen(target)).toBe(false));

    slash();
    await vi.waitFor(() => expect(cpOpen(target)).toBe(true));
    press('Escape', target.querySelector('.cp-panel input')!);
    await vi.waitFor(() => expect(cpOpen(target)).toBe(false));

    cmdK();
    await vi.waitFor(() => expect(cpOpen(target)).toBe(true));
    unmount(component); document.body.removeChild(target);
  });

  it('non-fleet host: the visible Search and "/" open the command palette, never a dead fleet search', async () => {
    caps.value = { fleet: false, impact: false };
    const { target, component } = mountApp();
    await ready(target);
    (target.querySelector('[data-testid="navbar-search"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(cpOpen(target)).toBe(true));
    expect(esOpen(target)).toBe(false);
    press('Escape', target.querySelector('.cp-panel input')!);
    await vi.waitFor(() => expect(cpOpen(target)).toBe(false));
    slash();
    await vi.waitFor(() => expect(cpOpen(target)).toBe(true));
    expect(esOpen(target)).toBe(false);
    unmount(component); document.body.removeChild(target);
  });

  it('does not open the command palette on Cmd/Ctrl-K while the Search overlay is open', async () => {
    const { target, component } = mountApp();
    await ready(target);
    slash();
    await vi.waitFor(() => expect(cpOpen(target)).toBe(true));
    press('Enter', target.querySelector('.cp-panel input')!);
    await vi.waitFor(() => expect(esOpen(target)).toBe(true));
    cmdK(); // must NOT stack the palette over the open search
    await tick();
    expect(cpOpen(target)).toBe(false);
    expect(esOpen(target)).toBe(true);
    unmount(component); document.body.removeChild(target);
  });

  it('does not hijack "/" or "?" typed inside a SELECT (native type-ahead)', async () => {
    const { target, component } = mountApp();
    await ready(target);
    const sel = document.createElement('select');
    document.body.appendChild(sel);
    press('/', sel);
    press('?', sel);
    await tick();
    expect(cpOpen(target)).toBe(false);
    expect(helpOpen(target)).toBe(false);
    document.body.removeChild(sel);
    unmount(component); document.body.removeChild(target);
  });

  it('"?" opens the keyboard shortcuts; "g" then "o" goes Home showing everything, "g" then "m" Home by role', async () => {
    const { target, component } = mountApp();
    await ready(target);
    press('?');
    await vi.waitFor(() => expect(helpOpen(target)).toBe(true));
    (target.querySelector('[data-testid="keyboard-help"] button') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(helpOpen(target)).toBe(false));
    location.hash = '#/metrics';
    press('g'); press('o');
    expect(location.hash).toBe('#/fleet?showing=all');
    location.hash = '#/metrics';
    press('g'); press('m');
    expect(location.hash).toBe('#/fleet');
    unmount(component); document.body.removeChild(target);
  });
});
