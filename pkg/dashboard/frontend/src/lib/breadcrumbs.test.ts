import { describe, it, expect } from 'vitest';
import { graphBreadcrumbs, fleetEntityBreadcrumbs } from './breadcrumbs';

describe('graphBreadcrumbs', () => {
  it('is just Graph with no group or focus', () => {
    expect(graphBreadcrumbs({ group: '', focus: '' })).toEqual([{ label: 'Graph' }]);
  });

  it('links Graph then the focused node', () => {
    expect(graphBreadcrumbs({ group: '', focus: 'payments' })).toEqual([
      { label: 'Graph', href: '#/graph' },
      { label: 'payments' },
    ]);
  });

  it('shows the By owner crumb when grouped without focus', () => {
    expect(graphBreadcrumbs({ group: 'owner', focus: '' })).toEqual([
      { label: 'Graph', href: '#/graph' },
      { label: 'By owner' },
    ]);
  });
});

describe('fleetEntityBreadcrumbs (H) — entity-relationship trails from canonical refs', () => {
  // Every product trail is rooted at Overview, the same word the primary nav uses for
  // that destination. "Fleet" is an internal package name, not a place a user goes.
  it('service: Overview > Services > payments', () => {
    const t = fleetEntityBreadcrumbs({ entity: { kind: 'service', key: 'domain-a/payments', label: 'payments' } });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Services', 'payments']);
    expect(t[0].href).toBe('#/fleet');
    expect(t[1].href).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
  });

  it('golden path: Overview > Golden paths > http-service', () => {
    const t = fleetEntityBreadcrumbs({ entity: { kind: 'service', key: 'ghcr.io/acme/http-service', label: 'http-service', template: true, businessDomain: 'platform' } });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Golden paths', 'http-service']);
    expect(t[1].href).toBe('#/fleet/golden-paths');
  });

  it('revision: uses the parent service REF (never the display string) and a Revision leaf', () => {
    const t = fleetEntityBreadcrumbs({
      entity: { kind: 'revision', key: 'domain-a/payments@2.1.0', label: 'payments 2.1.0' },
      revision: { version: '2.1.0', service: { kind: 'service', key: 'domain-a/payments', label: 'payments', href: '/fleet/services/domain-a%2Fpayments' } },
    });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Services', 'payments', 'Revision 2.1.0']);
    // the parent-service crumb links to its canonical href from the ref, not an inferred path
    expect(t[2].href).toBe('#/fleet/services/domain-a%2Fpayments');
  });

  // The target leaf is the target's own label. It is NOT prefixed "Deployment": Pacto
  // observes where a revision runs and never deploys, and the crumb already sits under
  // the service it belongs to.
  it('target: Overview > Services > {service} > {target}', () => {
    const t = fleetEntityBreadcrumbs({
      entity: { kind: 'target', key: 'prod/k8s/payments', label: 'prod/payments' },
      target: { service: { kind: 'service', key: 'domain-a/payments', label: 'payments', href: '/fleet/services/domain-a%2Fpayments' } },
    });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Services', 'payments', 'prod/payments']);
  });

  it('owner: Overview > Teams > platform-team, Teams being Home grouped by team', () => {
    const t = fleetEntityBreadcrumbs({ entity: { kind: 'owner', key: 'platform-team', label: 'platform-team' } });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Teams', 'platform-team']);
    expect(t[1].href).toBe('#/fleet?groupBy=team');
  });

  it('external: Overview > External systems > Stripe (a fold of Home)', () => {
    const t = fleetEntityBreadcrumbs({ entity: { kind: 'external', key: 'stripe', label: 'Stripe' } });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'External systems', 'Stripe']);
    expect(t[1].href).toBe('#/fleet?showing=all&fold=externals');
  });

  it('environment: Overview > Environments > pr-482 (the Delivery Environments view lists it)', () => {
    const t = fleetEntityBreadcrumbs({ entity: { kind: 'environment', key: 'pr-482', label: 'pr-482' } });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Environments', 'pr-482']);
    expect(t[1].href).toBe('#/delivery/environments');
  });

  it('source: Overview > Data sources > kubernetes', () => {
    const t = fleetEntityBreadcrumbs({ entity: { kind: 'source', key: 'kubernetes', label: 'kubernetes' } });
    expect(t.map((c) => c.label)).toEqual(['Overview', 'Data sources', 'kubernetes']);
    expect(t[1].href).toBe('#/fleet/sources');
  });

  it('falls back to just Overview with no entity', () => {
    expect(fleetEntityBreadcrumbs(null).map((c) => c.label)).toEqual(['Overview']);
  });
});
