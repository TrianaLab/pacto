import { describe, it, expect } from 'vitest';
import { navGroups, legacyNav, navCurrent, navCount, railCount, sourceHealth, metricsNavItem } from './nav';
import { buildCommands } from './commands';


describe('navCurrent: the item a page belongs to agrees with ROUTE_REGISTRY', () => {
  it.each([
    ['fleet-overview', 'overview', 'page'], ['fleet-services', 'overview', 'true'], ['fleet-owners', 'overview', 'true'],
    ['fleet-domains', 'overview', 'true'], ['fleet', 'overview', 'true'], ['changes', 'overview', 'true'], ['fleet-externals', 'overview', 'true'],
    ['build', 'build', 'page'], ['fleet-offerings', 'offerings', 'page'], ['fleet-golden-paths', 'offerings', 'true'],
    ['delivery-inbox', 'delivery', 'page'], ['delivery-history', 'delivery', 'true'], ['delivery-stage', 'delivery', 'true'],
    ['metrics', 'metrics', 'page'], ['metrics-runs', 'metrics', 'true'], ['fleet-sources', 'sources', 'page'], ['fleet-cluster', 'sources', 'true'],
  ])('%s lights %s as %s', (view, key, current) => {
    const lit = navGroups({ fleet: true, delivery: true }).flatMap((g) => g.items).filter((i) => navCurrent(i, view, ''));
    expect(lit.map((i) => [i.key, navCurrent(i, view, '')])).toEqual([[key, current]]);
  });

  it('lights nothing on the glossary', () => {
    expect(navGroups({ fleet: true, delivery: true }).flatMap((g) => g.items).filter((i) => navCurrent(i, 'glossary', ''))).toEqual([]);
  });

  // Every entity page shares one view id, so the kind decides; the item is marked
  // "true", never "page": the entity page is beneath it, not it.
  it.each([
    ['service', 'overview'], ['revision', 'overview'], ['target', 'overview'], ['owner', 'overview'],
    ['domain', 'overview'], ['external', 'overview'], ['offering', 'offerings'], ['golden-path', 'offerings'], ['source', 'sources'],
  ])('a %s entity page sits under %s', (kind, key) => {
    const lit = navGroups({ fleet: true }).flatMap((g) => g.items).filter((i) => navCurrent(i, 'fleet-entity', kind));
    expect(lit.map((i) => [i.key, navCurrent(i, 'fleet-entity', kind)])).toEqual([[key, 'true']]);
  });

  it('lights the legacy item of a legacy view', () => {
    expect(legacyNav().filter((i) => navCurrent(i, 'owner-detail', '')).map((i) => i.label)).toEqual(['Owners']);
  });
});

describe('navGroups', () => {
  const keys = (caps: unknown) => navGroups(caps).flatMap((g) => g.items).map((i) => i.key);

  // Amendments 2026-11-25l and m: Home, Build, Offerings, Delivery, Metrics, then Data
  // sources and Settings pinned at the bottom, with no section labels.
  it('lists the mockup order with Data sources and Settings at the bottom and no labels', () => {
    const groups = navGroups({ fleet: true, delivery: true, settings: true });
    expect(groups.map((g) => g.items.map((i) => i.label))).toEqual([['Home', 'Build', 'Offerings', 'Delivery', 'Metrics'], ['Data sources', 'Settings']]);
    expect(groups.map((g) => [g.label, !!g.bottom])).toEqual([['', false], ['', true]]);
  });

  it('has no Needs attention item: the list sits beside the map on Home, which carries its count', () => {
    const items = navGroups({ fleet: true, delivery: true }).flatMap((g) => g.items);
    expect(items.some((i) => i.key === 'attention' || i.views.includes('fleet-attention'))).toBe(false);
    expect(navGroups({ fleet: true })[0].items[0]).toMatchObject({ key: 'overview', label: 'Home', href: '#/fleet' });
  });

  it('adds Delivery and Settings only once the host confirms them', () => {
    expect(keys(null)).toEqual(['overview', 'build', 'offerings', 'metrics', 'sources']);
    expect(keys({ fleet: true, delivery: false })).not.toContain('delivery');
    expect(keys({ fleet: true, delivery: true })).toContain('delivery');
    expect(keys({ fleet: true })).not.toContain('settings');
    expect(keys({ fleet: true, settings: true })).toContain('settings');
  });

  it('takes Metrics from one item', () => {
    expect(navGroups(null)[0].items.find((i) => i.key === 'metrics')).toEqual(metricsNavItem());
    expect(metricsNavItem()).toMatchObject({ label: 'Metrics', href: '#/metrics', views: ['metrics', 'metrics-runs'], glyph: 'metrics' });
  });

  // The palette lists the sidebar's destinations first, in the same order.
  it('agrees with the palette order', () => {
    for (const delivery of [false, true]) {
      const side = navGroups({ fleet: true, delivery }).flatMap((g) => g.items).filter((i) => i.key !== 'delivery').map((i) => i.href);
      const views = buildCommands('', [], true, delivery).find((g) => g.label === 'Views')!.items.map((v) => v.href).filter((h) => !h!.startsWith('#/delivery'));
      expect(views.slice(0, side.length)).toEqual(side);
    }
  });
});

describe('counts and health', () => {
  it('compacts a count over 999 for the 232px row, and caps the rail badge at 99+', () => {
    expect(navCount(999)).toBe('999');
    expect(navCount(1234)).toBe('1.2K');
    expect(navCount(15_000)).toBe('15K');
    expect(railCount(99)).toBe('99');
    expect(railCount(100)).toBe('99+');
  });

  it('is a disc when every source reports, a ring otherwise, and unknown with no sources', () => {
    expect(sourceHealth(null)).toBeNull();
    expect(sourceHealth({ total: 0 })).toBeNull();
    expect(sourceHealth({ total: 4, available: 4 })).toEqual({ total: 4, reporting: 4, stale: 0, incomplete: 0, partial: false });
    expect(sourceHealth({ total: 4, available: 3, unavailable: 1 })).toEqual({ total: 4, reporting: 3, stale: 0, incomplete: 0, partial: true });
    expect(sourceHealth({ total: 4, available: 3, stale: 1 })?.partial).toBe(true);
    expect(sourceHealth({ total: 4, available: 3, partial: 1 })?.partial).toBe(true);
  });

  it('an unavailable advisory detection source leaves the health dot ok', () => {
    // The dot reads the server's counts, and the server keeps an advisory source that
    // is not available out of every tally (pkg/fleet sourceCounts): three sources, the
    // fourth an unreadable cluster detection, count as three.
    expect(sourceHealth({ total: 3, available: 3 })?.partial).toBe(false);
  });
});
