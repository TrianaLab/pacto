import { describe, it, expect } from 'vitest';
import { entityCommands, versionQuery, buildCommands, flattenCommands } from './commands';
import { metricsNavItem } from './nav';

const services = [
  { name: 'payments-api', version: '1.2.0', owner: { team: 'team/payments' } },
  { name: 'checkout', version: '0.9.0', owner: { team: 'team/checkout' } },
];

describe('buildCommands', () => {
  it('offers Settings, which has no sidebar item, only where the host serves the block routes', () => {
    const labels = (blocks: boolean) => flattenCommands(buildCommands('settings', services, true, false, {}, blocks)).map((c) => c.label);
    expect(labels(true)).toContain('Settings');
    expect(labels(false)).not.toContain('Settings');
  });
  it('empty query shows Views and Actions only', () => {
    const groups = buildCommands('', services);
    const labels = groups.map((g) => g.label);
    expect(labels).toEqual(['Views', 'Actions']);
    expect(groups[0].items.map((i) => i.label)).toContain('Graph');
  });

  it('filters services by name', () => {
    const groups = buildCommands('payments', services);
    const svc = groups.find((g) => g.label === 'Services');
    expect(svc?.items.map((i) => i.label)).toEqual(['payments-api']);
    expect(svc?.items[0].href).toBe('#/services/payments-api');
  });

  it('matches owners and dedupes them', () => {
    const groups = buildCommands('checkout', services);
    const owners = groups.find((g) => g.label === 'Owners');
    expect(owners?.items.map((i) => i.label)).toEqual(['team/checkout']);
  });

  it('filters views and actions by label', () => {
    const groups = buildCommands('theme', services);
    expect(groups.map((g) => g.label)).toEqual(['Actions']);
    expect(groups[0].items[0].action).toBe('theme');
  });

  it('flattenCommands preserves group order', () => {
    const flat = flattenCommands(buildCommands('', services));
    expect(flat[0].label).toBe('Services'); // first View is "Services" (href #/)
    expect(flat[flat.length - 1].action).toBe('help');
  });
});

describe('buildCommands — capability-aware views (Part 1: one destination per concept)', () => {
  it('offers the PRODUCT destinations on a Fleet host and no legacy routes', () => {
    const groups = buildCommands('', [], true);
    const hrefs = (groups.find((g) => g.label === 'Views')?.items || []).map((v) => v.href);
    expect(hrefs).toContain('#/fleet');
    expect(hrefs).toContain('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(hrefs).toContain('#/fleet/graph');
    expect(hrefs).toContain('#/fleet?groupBy=team');
    // Never the legacy roots on a Fleet host (no second door to a superseded UI).
    expect(hrefs).not.toContain('#/');
    expect(hrefs).not.toContain('#/graph');
    expect(hrefs).not.toContain('#/owners');
  });

  it('lists each Fleet destination once, and still finds it by the words a user types', () => {
    const views = buildCommands('', [], true).find((g) => g.label === 'Views')?.items || [];
    const hrefs = views.map((v) => v.href);
    expect(new Set(hrefs).size).toBe(hrefs.length); // no two rows opening the same screen
    // "compare" is the action, not a second destination -- it still finds the workspace.
    const found = buildCommands('compare', [], true).find((g) => g.label === 'Start')?.items || [];
    expect(found.map((v) => v.label)).toEqual(['Check a change']);
  });

  it('starts the three things a person comes to do: check a change, use an offering, create a building block', () => {
    const start = buildCommands('', [], true).find((g) => g.label === 'Start')?.items || [];
    expect(start.map((c) => c.label)).toEqual(['Check a change', 'Use an offering', 'Create a building block']);
    expect(start.every((c) => !!c.href)).toBe(true);
    expect(buildCommands('', [], false).find((g) => g.label === 'Start')).toBeUndefined();
  });

  it('runs the mockup actions on a Fleet host only: Home scopes, the change feed and Agents on this page', () => {
    const acts = (fleet: boolean) => (buildCommands('', [], fleet).find((g) => g.label === 'Actions')?.items || []).map((c) => c.label);
    expect(acts(true).slice(0, 4)).toEqual(['Show my teams on Home', 'Show everything on Home', 'Go to the change feed', 'Agents: what an agent can do here, and connect one']);
    expect(acts(false)).not.toContain('Go to the change feed');
    expect(buildCommands('mcp', [], true).find((g) => g.label === 'Actions')?.items.map((c) => c.action)).toEqual(['agents']);
  });

  it('lists yours first, then recents, then what the search found, before the views', () => {
    const e = (label: string) => ({ kind: 'entity' as const, label, href: `#/fleet/services/${label}` });
    const groups = buildCommands('pay', [], true, false, { mine: [e('payments-api')], recents: [e('payments-ui'), e('ledger')], found: [e('payouts')] });
    expect(groups.map((g) => g.label)).toEqual(['Search', 'Yours', 'Recent', 'Found']);
    // A recent row is filtered by what is typed, like any other row.
    expect(groups[2].items.map((c) => c.label)).toEqual(['payments-ui']);
  });

  it('reads a contract-version search as a name and a version prefix', () => {
    expect(versionQuery('payments-api@3')).toEqual({ text: 'payments-api', version: '3' });
    expect(versionQuery(' payments-api@1.3.9 ')).toEqual({ text: 'payments-api', version: '1.3.9' });
    expect(versionQuery('payments')).toEqual({ text: 'payments', version: '' });
  });

  it('turns entities into rows, keeps only the matching versions and offers to claim an external system', () => {
    const href = (r: { kind: string; key: string }) => `#/fleet/${r.kind}s/${r.key}`;
    const refs = [
      { kind: 'revision', key: 'r1', label: 'payments-api', version: '3.1.0' },
      { kind: 'revision', key: 'r2', label: 'payments-api', version: '2.9.0' },
      { kind: 'service', key: 'payments-api', label: 'payments-api' },
    ];
    expect(entityCommands(refs, href, '3').map((c) => c.label)).toEqual(['payments-api 3.1.0']);
    const ext = entityCommands([{ kind: 'external', key: 'stripe', label: 'stripe' }], href);
    expect(ext.map((c) => [c.label, c.href])).toEqual([['stripe', '#/fleet/externals/stripe'], ['Claim stripe', '#/fleet/externals/stripe?declare=1']]);
    expect(entityCommands(Array.from({ length: 20 }, (_, i) => ({ kind: 'service', key: `s${i}` })), href)).toHaveLength(3);
    const mixed = ['service', 'owner', 'domain', 'offering', 'revision'].flatMap((kind) => Array.from({ length: 5 }, (_, i) => ({ kind, key: `${kind}${i}` })));
    expect(entityCommands(mixed, href)).toHaveLength(12);
  });

  /**
   * Readiness is not in the primary nav, so the palette is one of the few doors to it.
   * It opens the contract revision inventory -- the whole assessed population. It used
   * to open the Needs-attention readiness category, a triage cut that structurally
   * cannot contain a passing revision: typing "readiness" showed only the failures and
   * called them readiness.
   */
  // External systems have no sidebar item (Services hosts them), so the palette is a door.
  it('finds the external systems by the words a user types', () => {
    for (const q of ['external', 'vendor', 'third party']) {
      const views = buildCommands(q, [], true).find((g) => g.label === 'Views')?.items || [];
      expect(views.map((v) => [v.label, v.href])).toEqual([['External systems', '#/fleet?showing=all&fold=externals']]);
    }
  });

  it('opens Needs attention on Home, beside the map', () => {
    const views = buildCommands('attention', [], true).find((g) => g.label === 'Views')?.items || [];
    expect(views.map((v) => [v.label, v.href])).toEqual([['Needs attention', '#/fleet/attention']]);
  });

  it('sends Readiness to the whole revision population, not to the failure backlog', () => {
    const views = buildCommands('readiness', [], true).find((g) => g.label === 'Views')?.items || [];
    expect(views.map((v) => [v.label, v.href])).toEqual([['Readiness', '#/fleet/revisions']]);
  });

  it('offers the LEGACY destinations on a non-Fleet host (its only UI)', () => {
    const hrefs = (buildCommands('', [], false).find((g) => g.label === 'Views')?.items || []).map((v) => v.href);
    expect(hrefs).toContain('#/');
    expect(hrefs).toContain('#/graph');
    expect(hrefs).toContain('#/owners');
    expect(hrefs).not.toContain('#/fleet');
  });

  it('does not surface legacy service/owner search results on a Fleet host', () => {
    const groups = buildCommands('payments', services, true);
    // The visible EntitySearch handles product entity discovery on a Fleet host, so the
    // palette must not link to legacy service/owner detail routes.
    const svcGroup = groups.find((g) => g.label === 'Services' && g.items.some((i) => i.kind === 'service'));
    const ownerGroup = groups.find((g) => g.label === 'Owners');
    expect(svcGroup).toBeUndefined();
    expect(ownerGroup).toBeUndefined();
  });

  it('still surfaces legacy service search on a non-Fleet host', () => {
    const groups = buildCommands('payments', services, false);
    expect(groups.find((g) => g.label === 'Services' && g.items.some((i) => i.kind === 'service'))).toBeTruthy();
  });

  it('on a Fleet host typed text is always one Enter from the entity search', () => {
    const groups = buildCommands('orders', services, true);
    const search = groups.find((g) => g.label === 'Search')?.items[0];
    expect(search).toMatchObject({ kind: 'action', action: 'search', query: 'orders', label: 'Search entities for "orders"' });
    // With nothing typed the first row opens the entity search, so "/" then Enter finds an entity.
    expect(buildCommands('', services, true)[0]).toEqual({ label: 'Search', items: [{ kind: 'action', action: 'search', query: '', label: 'Search services, revisions and targets' }] });
  });

  it('offers the keyboard shortcuts, the glossary and the building blocks', () => {
    const first = (q: string) => flattenCommands(buildCommands(q, services, true)).filter((c) => c.kind !== 'action' || c.action !== 'search')[0];
    expect(first('keyboard')).toMatchObject({ action: 'help' });
    expect(first('glossary')).toMatchObject({ href: '#/glossary' });
    expect(first('building block')).toMatchObject({ href: '#/build' });
  });

  it('offers the delivery views where delivery is served', () => {
    const labels = (q: string, delivery: boolean) => buildCommands(q, services, true, delivery).flatMap((g) => g.items.map((i) => i.label));
    expect(labels('delivery', true)).toEqual(expect.arrayContaining(['Delivery inbox', 'Delivery history']));
    expect(labels('delivery', false)).not.toContain('Delivery inbox');
  });

  it('takes Metrics from the nav item, after the last delivery view and before Data sources', () => {
    const item = metricsNavItem();
    for (const delivery of [false, true]) {
      const views = buildCommands('', services, true, delivery).find((g) => g.label === 'Views')!.items;
      const i = views.findIndex((v) => v.label === item.label);
      expect(views[i]).toMatchObject({ label: item.label, href: item.href });
      expect(views[i - 1].label).toBe(delivery ? 'Delivery published' : 'Offerings');
      expect(views[i + 1].label).toBe('Data sources');
    }
    for (const q of ['stats', 'lead time', 'trends']) {
      expect(buildCommands(q, services, true).find((g) => g.label === 'Views')!.items.map((v) => v.label)).toContain('Metrics');
    }
    expect(buildCommands('metrics', services, false).find((g) => g.label === 'Views')).toBeUndefined();
  });
});
