/**
 * Architecture regression guard (Part 1.7): the dashboard must expose ONE user-facing
 * implementation per already-migrated concept. On a Fleet-capable host, legacy routes
 * canonicalize to the product IA (they never mount the old Services/Owners/Graph/entity
 * screens); a legacy name-bearing URL is migrated through the Product API rather than the
 * legacy detail view. On a non-Fleet host, the legacy UI is the only UI and stays. If a
 * future change re-mounts a superseded legacy view on a Fleet host, these fail.
 */
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount } from 'svelte';

const { capabilitiesFn, entitiesFn, overviewFn, neighborhoodFn, servicesFn } = vi.hoisted(() => ({
  capabilitiesFn: vi.fn(), entitiesFn: vi.fn(), overviewFn: vi.fn(), neighborhoodFn: vi.fn(), servicesFn: vi.fn(),
}));
const PSV = 'pacto.dev/fleet-product/v1';
const meta = { schemaVersion: PSV, snapshotId: 's', asOf: '', completeness: 'complete', sources: [], sourcesTruncated: false, limitations: { items: [], total: 0, count: 0, truncated: false }, limitationsTruncated: false };

vi.mock('./lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./lib/api.ts')>();
  return {
    ...actual,
    api: {
      capabilities: (...a: unknown[]) => capabilitiesFn(...a),
      services: (...a: unknown[]) => servicesFn(...a),
      sources: vi.fn().mockResolvedValue({ sources: [], discovering: false }),
      health: vi.fn().mockResolvedValue({ version: 'x' }),
      refresh: vi.fn().mockResolvedValue({}),
      fleetEntities: (...a: unknown[]) => entitiesFn(...a),
      fleetOverview: (...a: unknown[]) => overviewFn(...a),
      // The Overview's figures and map: never answered here.
      stats: () => new Promise(() => {}), fleetMap: () => new Promise(() => {}), fleetAttention: () => new Promise(() => {}), fleetFeed: () => new Promise(() => {}),
      fleetNeighborhood: (...a: unknown[]) => neighborhoodFn(...a),
    },
  };
});

// @ts-expect-error — Svelte component has no declaration file
import App from './App.svelte';

async function mountAt(hash: string) {
  location.hash = hash;
  const target = document.createElement('div');
  document.body.appendChild(target);
  const app = mount(App, { target });
  // Let capabilities resolve and the redirect effect settle.
  for (let i = 0; i < 12; i++) { await Promise.resolve(); }
  return { target, app };
}
const q = (t: HTMLElement, s: string) => t.querySelector(s);

describe('dual-UI guard — Fleet host canonicalizes legacy routes to the product IA', () => {
  beforeEach(() => {
    servicesFn.mockReset();
    servicesFn.mockResolvedValue([]);
    capabilitiesFn.mockResolvedValue({ fleet: true, impact: true, observed: false });
    entitiesFn.mockResolvedValue({ meta, total: 0, count: 0, entities: [] });
    overviewFn.mockResolvedValue({ meta, summary: {}, attention: { items: [], total: 0, count: 0, truncated: false }, recentEvidence: { items: [], total: 0, count: 0, truncated: false }, entryPoints: [] });
    neighborhoodFn.mockResolvedValue({ meta, perspective: 'service', requestedFocus: {}, focusService: {}, direction: 'both', depth: 1, effectiveDepth: 1, views: ['expected'], nodes: [], edges: [], unresolvedDependencies: { items: [], total: 0, count: 0, truncated: false }, limitations: { items: [], total: 0, count: 0, truncated: false }, truncated: false, maxNodes: 60, maxEdges: 120 });
  });
  afterEach(() => { location.hash = ''; });

  it('redirects the legacy Services list to the product Services list', async () => {
    const { target, app } = await mountAt('#/services');
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(q(target, '.app-loading')).toBeNull(); // committed to the product view, not stuck loading
    unmount(app); document.body.removeChild(target);
  });

  it('redirects the legacy standalone Graph to the Operational Graph', async () => {
    const { target, app } = await mountAt('#/graph');
    expect(location.hash).toBe('#/fleet/graph');
    unmount(app); document.body.removeChild(target);
  });

  it('redirects the legacy Owners list to Home grouped by team', async () => {
    const { target, app } = await mountAt('#/owners');
    expect(location.hash).toBe('#/fleet?groupBy=team');
    unmount(app); document.body.removeChild(target);
  });

  it('redirects the legacy root to the operational overview; an unknown hash says no page answers it', async () => {
    const { target, app } = await mountAt('#/');
    expect(location.hash).toBe('#/fleet');
    unmount(app); document.body.removeChild(target);
    // #600 P37-0: an address no page answers opens the not-found view, never Home in its place.
    const r = await mountAt('#/nonsense-old-bookmark');
    expect(location.hash).toBe('#/nonsense-old-bookmark');
    await vi.waitFor(() => expect(r.target.querySelector('[data-testid="not-found"]')).not.toBeNull(), { timeout: 30_000 });
    unmount(r.app); document.body.removeChild(r.target);
  });

  // /api/services resolves every service in the fleet and is the most expensive call this
  // server serves. A Fleet host never reads the result -- but the capability probe used to
  // run alongside the load rather than before it, so the first pass always read
  // `capabilities === null`, took the legacy branch and paid for an answer it threw away.
  it('never asks the legacy whole-fleet services plane, not even on the first pass', async () => {
    const { target, app } = await mountAt('#/');
    expect(capabilitiesFn).toHaveBeenCalled();
    expect(servicesFn).not.toHaveBeenCalled();
    unmount(app); document.body.removeChild(target);
  });

  it('migrates a legacy service-detail URL through the Product API, not the legacy detail view', async () => {
    // Two same-named services -> explicit disambiguation, not the legacy ServiceDetailView.
    entitiesFn.mockResolvedValue({ meta, total: 2, count: 2, entities: [
      { kind: 'service', key: 'a/pay', label: 'pay', href: '/fleet/services/a%2Fpay' },
      { kind: 'service', key: 'b/pay', label: 'pay', href: '/fleet/services/b%2Fpay' },
    ] });
    const { target, app } = await mountAt('#/services/pay');
    expect(q(target, '[data-testid="legacy-migration"]')).toBeTruthy();
    expect(location.hash).toBe('#/services/pay'); // no redirect; the user disambiguates
    unmount(app); document.body.removeChild(target);
  });
});

describe('dual-UI guard — non-Fleet host keeps the legacy UI as its only UI', () => {
  // The legacy screens load on first use. A cold run transforms each module
  // on its first import, which can outlast a test's timeout on a busy
  // machine, so load them once here, under a hook timeout that allows it.
  beforeAll(async () => {
    // @ts-expect-error — Svelte components have no declaration file
    const readiness = import('./views/ReadinessView.svelte');
    // @ts-expect-error — Svelte components have no declaration file
    const diff = import('./views/DiffView.svelte');
    // @ts-expect-error — Svelte components have no declaration file
    const list = import('./views/ServiceListView.svelte');
    await Promise.all([readiness, diff, list]);
  }, 120_000);

  beforeEach(() => {
    servicesFn.mockReset();
    servicesFn.mockResolvedValue([]);
    capabilitiesFn.mockResolvedValue({ fleet: false, impact: false, observed: false });
  });
  afterEach(() => { location.hash = ''; });

  it('renders the legacy Services list at the root and does not redirect', async () => {
    const { target, app } = await mountAt('#/');
    expect(location.hash).toBe('#/'); // no product IA to redirect to
    expect(q(target, '.app-loading')).toBeNull();
    await vi.waitFor(() => expect(target.querySelector('h1')?.textContent).toContain('Services'));
    unmount(app); document.body.removeChild(target);
  });

  // The product migration canonicalizes #/readiness and #/diff into the product IA on a
  // Fleet host. On the offline `pacto doc` export there IS no product IA, so the same
  // routes must still mount their legacy screens -- canonicalizing there would strand
  // the user on a route nothing serves.
  it.each([
    ['#/readiness', 'Service Readiness'],
    ['#/diff', 'Compare Versions'],
  ])('keeps %s on its legacy screen (there is no product route to send it to)', async (hash, heading) => {
    const { target, app } = await mountAt(hash);
    expect(location.hash).toBe(hash);
    // The legacy screens load on first use, and a cold transform is slow on a busy machine.
    await vi.waitFor(() => expect(target.querySelector('h1')?.textContent).toContain(heading), { timeout: 60_000 });
    unmount(app); document.body.removeChild(target);
  }, 90_000);
});
