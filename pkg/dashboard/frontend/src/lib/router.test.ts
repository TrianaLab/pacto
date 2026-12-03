import { describe, it, expect, beforeEach } from 'vitest';
import {
  parseHash, navigate, serviceUrl, serviceVersionUrl, diffUrl, compareDiffUrl, ownersUrl, ownerUrl,
  readinessUrl, fleetUrl,
  hashForHref, fleetOverviewUrl, fleetServicesUrl, fleetTeamsUrl, fleetSourcesUrl,
  fleetEntityUrl, fleetGraphFocusUrl, fleetAttentionUrl, fleetChangesUrl,
  legacyRedirectTarget, replaceHash, fleetEntityListUrl, fleetGoldenPathsUrl, goldenPathDeclareUrl, fleetOfferingsUrl, fleetExternalsUrl, serviceChangesUrl, serviceDeclareUrl,
  deliveryHistoryUrl, metricsUrl, settingsUrl,
  fleetFeedUrl, glossaryUrl, buildUrl, metricsRunsUrl, fleetPersonUrl, fleetClusterUrl, deliveryStageUrl, repositoryUrl,
  interimTarget,
} from './router.ts';

describe('parseHash', () => {
  it('returns list view for empty hash', () => {
    expect(parseHash('')).toEqual({ view: 'list', params: {} });
  });

  it('returns list view for #/', () => {
    expect(parseHash('#/')).toEqual({ view: 'list', params: {} });
  });

  it('returns list view for #', () => {
    expect(parseHash('#')).toEqual({ view: 'list', params: {} });
  });

  it('parses service detail route', () => {
    expect(parseHash('#/services/my-service')).toEqual({
      view: 'detail',
      params: { name: 'my-service' },
    });
  });

  it('decodes encoded service names', () => {
    expect(parseHash('#/services/my%20service')).toEqual({
      view: 'detail',
      params: { name: 'my service' },
    });
  });

  it('handles service names with slashes', () => {
    expect(parseHash('#/services/org/repo')).toEqual({
      view: 'detail',
      params: { name: 'org/repo' },
    });
  });

  it('parses versioned detail route', () => {
    expect(parseHash('#/services/my-svc/versions/1.2.0')).toEqual({
      view: 'detail',
      params: { name: 'my-svc', version: '1.2.0' },
    });
  });

  it('decodes encoded version detail parts', () => {
    expect(parseHash('#/services/my%20svc/versions/1.0.0%2Bb')).toEqual({
      view: 'detail',
      params: { name: 'my svc', version: '1.0.0+b' },
    });
  });

  it('still parses plain detail route without version', () => {
    expect(parseHash('#/services/my-svc')).toEqual({
      view: 'detail',
      params: { name: 'my-svc' },
    });
  });

  it('parses graph route', () => {
    expect(parseHash('#/graph')).toEqual({ view: 'graph', params: {} });
  });

  it('parses readiness route', () => {
    expect(parseHash('#/readiness')).toEqual({ view: 'readiness', params: {} });
  });

  it('parses the fleet overview landing route', () => {
    expect(parseHash('#/fleet')).toEqual({ view: 'fleet-overview', params: {} });
  });

  it('parses the operational graph route (migrated to /fleet/graph)', () => {
    expect(parseHash('#/fleet/graph')).toEqual({ view: 'fleet', params: {} });
  });

  // #/impact was the standalone impact screen. It is now one half of the Change
  // analysis workspace, so the old spelling still PARSES (bookmarks keep working) and
  // resolves to the same view the canonical URL does.
  it('parses the legacy impact route as change analysis', () => {
    expect(parseHash('#/impact')).toEqual({ view: 'changes', params: {} });
    expect(parseHash('#/fleet/changes')).toEqual({ view: 'changes', params: {} });
  });

  it('parses legacy diff route without query params', () => {
    expect(parseHash('#/services/my-svc/diff')).toEqual({
      view: 'diff',
      params: { name: 'my-svc', fromName: 'my-svc', toName: 'my-svc' },
    });
  });

  it('parses legacy diff route with from and to params', () => {
    const result = parseHash('#/services/my-svc/diff?from=1.0.0&to=2.0.0');
    expect(result.view).toBe('diff');
    expect(result.params.name).toBe('my-svc');
    expect(result.params.fromName).toBe('my-svc');
    expect(result.params.toName).toBe('my-svc');
    expect(result.params.fromVer).toBe('1.0.0');
    expect(result.params.toVer).toBe('2.0.0');
    // Legacy compat
    expect(result.params.from).toBe('1.0.0');
    expect(result.params.to).toBe('2.0.0');
  });

  it('parses legacy diff route with only from param', () => {
    const result = parseHash('#/services/my-svc/diff?from=1.0.0');
    expect(result.view).toBe('diff');
    expect(result.params.fromVer).toBe('1.0.0');
    expect(result.params.toVer).toBeUndefined();
  });

  it('parses standalone diff route', () => {
    const result = parseHash('#/diff?from_name=svc-a&from_ver=1.0.0&to_name=svc-b&to_ver=2.0.0');
    expect(result.view).toBe('diff');
    expect(result.params.fromName).toBe('svc-a');
    expect(result.params.fromVer).toBe('1.0.0');
    expect(result.params.toName).toBe('svc-b');
    expect(result.params.toVer).toBe('2.0.0');
  });

  it('parses standalone diff route without params', () => {
    expect(parseHash('#/diff')).toEqual({ view: 'diff', params: {} });
  });

  // #600 P37-0: an address no page answers says so, never Home in its place.
  it('returns the not-found view for unknown routes and keeps #/services on the list', () => {
    expect(parseHash('#/unknown')).toEqual({ view: 'not-found', params: { path: 'unknown' } });
    expect(parseHash('#/vulnerabilities/CVE-1?x=1')).toEqual({ view: 'not-found', params: { path: 'vulnerabilities/CVE-1' } });
    expect(parseHash('#/services')).toEqual({ view: 'list', params: {} });
    expect(parseHash('#/settings')).toEqual({ view: 'settings', params: {} });
  });

  it('handles null/undefined hash', () => {
    expect(parseHash(null)).toEqual({ view: 'list', params: {} });
    expect(parseHash(undefined)).toEqual({ view: 'list', params: {} });
  });
});

describe('serviceUrl', () => {
  it('builds service URL', () => {
    expect(serviceUrl('my-service')).toBe('#/services/my-service');
  });

  it('encodes special characters', () => {
    expect(serviceUrl('my service')).toBe('#/services/my%20service');
  });
});

describe('serviceVersionUrl', () => {
  it('builds versioned detail URL', () => {
    expect(serviceVersionUrl('my-svc', '1.2.0')).toBe('#/services/my-svc/versions/1.2.0');
  });

  it('encodes special characters', () => {
    expect(serviceVersionUrl('my svc', '1.0.0+b')).toBe('#/services/my%20svc/versions/1.0.0%2Bb');
  });
});

describe('diffUrl', () => {
  it('builds diff URL without versions', () => {
    expect(diffUrl('my-svc')).toBe('#/services/my-svc/diff');
  });

  it('builds diff URL with from and to', () => {
    expect(diffUrl('my-svc', '1.0.0', '2.0.0')).toBe(
      '#/services/my-svc/diff?from=1.0.0&to=2.0.0'
    );
  });

  it('builds diff URL with only from', () => {
    expect(diffUrl('my-svc', '1.0.0')).toBe('#/services/my-svc/diff?from=1.0.0');
  });
});

describe('compareDiffUrl', () => {
  it('builds standalone diff URL', () => {
    const url = compareDiffUrl({ fromName: 'a', fromVer: '1.0', toName: 'b', toVer: '2.0' });
    expect(url).toBe('#/diff?from_name=a&from_ver=1.0&to_name=b&to_ver=2.0');
  });

  it('builds diff URL with partial params', () => {
    const url = compareDiffUrl({ fromName: 'a' });
    expect(url).toBe('#/diff?from_name=a');
  });

  it('builds diff URL with no params', () => {
    expect(compareDiffUrl()).toBe('#/diff');
  });
});

describe('parseHash — owner routes', () => {
  it('parses owners list route', () => {
    expect(parseHash('#/owners')).toEqual({ view: 'owners', params: {} });
  });

  it('parses owner detail route', () => {
    expect(parseHash('#/owners/team-a')).toEqual({
      view: 'owner-detail',
      params: { owner: 'team-a' },
    });
  });

  it('decodes encoded owner names', () => {
    expect(parseHash('#/owners/team%2Fpayments')).toEqual({
      view: 'owner-detail',
      params: { owner: 'team/payments' },
    });
  });
});

describe('parseHash — query strings on non-diff routes', () => {
  // Regression: clicking a status badge on owner-detail appends a filter query
  // (#/owners/:id?contractStatus=Compliant). The query must be stripped from the
  // route id so the owner resolves cleanly; filters are read separately from the hash.
  it('strips the query string from an owner detail id', () => {
    expect(parseHash('#/owners/platform-foundations?contractStatus=Compliant')).toEqual({
      view: 'owner-detail',
      params: { owner: 'platform-foundations' },
    });
  });

  it('strips the query string from a service detail name', () => {
    expect(parseHash('#/services/my-svc?readinessStatus=ready')).toEqual({
      view: 'detail',
      params: { name: 'my-svc' },
    });
  });

  it('strips the query string from a versioned detail route', () => {
    expect(parseHash('#/services/my-svc/versions/1.2.0?source=oci')).toEqual({
      view: 'detail',
      params: { name: 'my-svc', version: '1.2.0' },
    });
  });

  it('strips the query string from the owners list route', () => {
    expect(parseHash('#/owners?category=security')).toEqual({ view: 'owners', params: {} });
  });

  it('strips the query string from the graph route', () => {
    expect(parseHash('#/graph?owner=team-a')).toEqual({ view: 'graph', params: {} });
  });

  it('strips the query string from the readiness route', () => {
    expect(parseHash('#/readiness?contractStatus=Warning')).toEqual({ view: 'readiness', params: {} });
  });

  it('parses search-first graph state (perspective, views, direction, depth, selection) from the query', () => {
    expect(parseHash('#/fleet/graph?perspective=target&views=observed&direction=dependencies&depth=2&sel=domain-a%2Fpayments')).toEqual({
      view: 'fleet',
      params: { perspective: 'target', views: 'observed', direction: 'dependencies', depth: '2', sel: 'domain-a/payments' },
    });
  });

  it('drops the inert graph filters no view or backend consumes', () => {
    // domain/scope/owner/status/source/freshness were placebo URL state; they are not
    // parsed into the graph route model any more.
    expect(parseHash('#/fleet/graph?perspective=service&domain=domain-a&scope=prod&owner=core&status=NonCompliant&source=k8s&freshness=stale')).toEqual({
      view: 'fleet',
      params: { perspective: 'service' },
    });
  });

  it('parses change-analysis deep-link params (old, new, observed) from the query', () => {
    expect(parseHash('#/impact?old=oci://x/a@sha256:1&new=oci://x/a@sha256:2&observed=1')).toEqual({
      view: 'changes',
      params: { old: 'oci://x/a@sha256:1', new: 'oci://x/a@sha256:2', observed: '1' },
    });
    expect(parseHash('#/fleet/changes/domain-a%2Fpayments?old=a&new=b&observed=1')).toEqual({
      view: 'changes',
      params: { old: 'a', new: 'b', observed: '1', svc: 'domain-a/payments' },
    });
  });

  it('strips the query string from an encoded owner id', () => {
    expect(parseHash('#/owners/team%2Fpayments?source=k8s')).toEqual({
      view: 'owner-detail',
      params: { owner: 'team/payments' },
    });
  });
});

describe('ownersUrl', () => {
  it('returns owners URL', () => {
    expect(ownersUrl()).toBe('#/owners');
  });
});

describe('readinessUrl', () => {
  it('returns readiness URL', () => {
    expect(readinessUrl()).toBe('#/readiness');
  });
});

describe('fleetUrl', () => {
  it('returns the operational graph nav URL at /fleet/graph (no inert state)', () => {
    expect(fleetUrl()).toBe('#/fleet/graph');
  });
});

describe('parseHash — fleet product IA', () => {
  it('parses the unified entity-detail routes (plural segment -> singular kind)', () => {
    expect(parseHash('#/fleet/services/payments')).toEqual({ view: 'fleet-entity', params: { kind: 'service', key: 'payments' } });
    expect(parseHash('#/fleet/revisions/svc@a')).toEqual({ view: 'fleet-entity', params: { kind: 'revision', key: 'svc@a' } });
    expect(parseHash('#/fleet/targets/prod/k8s/app')).toEqual({ view: 'fleet-entity', params: { kind: 'target', key: 'prod/k8s/app' } });
    expect(parseHash('#/fleet/owners/team-a')).toEqual({ view: 'fleet-entity', params: { kind: 'owner', key: 'team-a' } });
    expect(parseHash('#/fleet/sources/k8s')).toEqual({ view: 'fleet-entity', params: { kind: 'source', key: 'k8s' } });
  });

  it('restores the As of time of a delivery history', () => {
    const at = '2026-11-10T14:02:00Z';
    expect(deliveryHistoryUrl({ at })).toBe('#/delivery/history?at=2026-11-10T14%3A02%3A00Z');
    expect(parseHash(deliveryHistoryUrl({ at })).params).toEqual({ at });
    expect(parseHash(deliveryHistoryUrl({ namespace: 'prod', stage: 'pay', at: '2h' })).params).toEqual({ namespace: 'prod', stage: 'pay', at: '2h' });
  });

  it('reads correlationID on a fleet entity route', () => {
    expect(parseHash('#/fleet/targets/x?correlationID=CHG-1')).toEqual({ view: 'fleet-entity', params: { kind: 'target', key: 'x', correlationID: 'CHG-1' } });
    expect(parseHash('#/fleet/changes/svc?correlationID=CHG-1').params.correlationID).toBe('CHG-1');
    expect(fleetChangesUrl('svc', { new: 'b', correlationID: 'CHG-1' })).toBe('#/fleet/changes/svc?new=b&correlationID=CHG-1');
  });

  it('keeps the proposal a comparison reads against', () => {
    const url = fleetChangesUrl('svc', { old: 'a', proposal: 'oci://r/svc@sha256:1' });
    expect(url).toBe('#/fleet/changes/svc?old=a&proposal=oci%3A%2F%2Fr%2Fsvc%40sha256%3A1');
    expect(parseHash(url).params.proposal).toBe('oci://r/svc@sha256:1');
  });

  it('round-trips slash- and percent-bearing canonical keys through escape/decode', () => {
    for (const key of ['domain-a/payments', 'prod/k8s/app', 'oci://ghcr.io/acme/pay@sha256:ab', 'weird%2Fkey', 'a b/c%d']) {
      const url = fleetEntityUrl('service', key);
      expect(url.includes(' ')).toBe(false); // fully escaped, safe in a hash
      expect(parseHash(url)).toEqual({ view: 'fleet-entity', params: { kind: 'service', key } });
    }
  });

  // Needs attention left the navigation: its link opens the Overview with the list
  // beside the map open and filtered, so every existing deep link still lands.
  it('parses an attention link to the Overview with the rail open and its filters kept', () => {
    expect(parseHash('#/fleet/attention')).toEqual({ view: 'fleet-overview', params: { rail: 'open' } });
    expect(parseHash('#/fleet/attention?category=health&businessDomain=payments')).toEqual({
      view: 'fleet-overview', params: { category: 'health', businessDomain: 'payments', rail: 'open' },
    });
    expect(parseHash('#/fleet/attention?owner=team-a&severity=error&staleOnly=1&offset=50')).toEqual({
      view: 'fleet-overview', params: { owner: 'team-a', severity: 'error', staleOnly: '1', rail: 'open' },
    });
  });

  it('keeps the fleet map state of the Overview and the Operational graph in the query', () => {
    expect(parseHash('#/fleet?groupBy=team&lens=observed&only=problems&focus=a%2Fb&hops=2&rail=closed&bogus=1')).toEqual({
      view: 'fleet-overview', params: { groupBy: 'team', lens: 'observed', only: 'problems', focus: 'a/b', hops: '2', rail: 'closed' },
    });
    // Home keeps its More details fold open in the query; the full-screen map has none.
    expect(parseHash('#/fleet?more=1').params).toEqual({ more: '1' });
    expect(parseHash('#/fleet/graph?more=1').params).toEqual({});
    expect(parseHash('#/fleet/graph?groupBy=environment&env=prod&gaps=expected-only')).toEqual({
      view: 'fleet', params: { groupBy: 'environment', env: 'prod', gaps: 'expected-only' },
    });
  });

  it('lands every fleetAttentionUrl caller on the Overview', () => {
    for (const url of [fleetAttentionUrl(), fleetAttentionUrl({ category: 'stale', offset: 50 }), fleetAttentionUrl({ ownerKey: 'team:a', service: 'd/s' })]) {
      const r = parseHash(url);
      expect(r.view).toBe('fleet-overview');
      expect(r.params.rail).toBe('open');
    }
  });

  it('parses the bare /fleet/services list route (A3 canonical services href)', () => {
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services')).toEqual({ view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services' } });
  });

  it('parses the /fleet/services filters and offset from the query (A3/C)', () => {
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a&status=NonCompliant&domain=payments&soffset=100')).toEqual({
      view: 'fleet-overview',
      params: { groupBy: 'domain', showing: 'all', fold: 'services', owner: 'team-a', status: 'NonCompliant', domain: 'payments', soffset: '100' },
    });
  });

  it('drops the inert scope/source params the Services list does not implement (F1)', () => {
    // scope is a target-only Entities filter and source was never wired into the
    // Services list, so neither round-trips into the route state.
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services&scope=prod&source=k8s&owner=team-a')).toEqual({
      view: 'fleet-overview',
      params: { groupBy: 'domain', showing: 'all', fold: 'services', owner: 'team-a', source: 'k8s' },
    });
    // fleetServicesUrl accepts only the implemented filters.
    expect(fleetServicesUrl({ owner: 'team-a', offset: 25 })).toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a&soffset=25');
    // A phase only narrows the consumers of an offering.
    expect(fleetServicesUrl({ consumes: 'pg', phase: 'failed' })).toBe('#/fleet?groupBy=domain&showing=all&fold=services&consumes=pg&phase=failed');
    expect(fleetServicesUrl({ phase: 'failed' })).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services&consumes=pg&phase=failed').params).toEqual({ groupBy: 'domain', showing: 'all', fold: 'services', consumes: 'pg', phase: 'failed' });
  });

  it('carries declared-ownership as route state, so an aggregate finding is a link', () => {
    // "12 services have no declared owner" is only useful if it can be FOLLOWED, and a
    // followed link has to survive a copy-paste and a Back. Ownership (a state:
    // consistent / conflicting / unowned) is a different question from owner (a name),
    // so the two are separate params and compose.
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services&ownership=unowned')).toEqual({
      view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', ownership: 'unowned' },
    });
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a&ownership=conflicting')).toEqual({
      view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', owner: 'team-a', ownership: 'conflicting' },
    });
    const url = fleetServicesUrl({ text: 'pay', owner: 'team-a', ownership: 'consistent', status: 'Unknown', domain: 'core', offset: 25 });
    expect(url).toBe('#/fleet?groupBy=domain&showing=all&fold=services&text=pay&owner=team-a&ownership=consistent&status=Unknown&domain=core&soffset=25');
    expect(parseHash(url)).toEqual({
      view: 'fleet-overview',
      params: { groupBy: 'domain', showing: 'all', fold: 'services', text: 'pay', owner: 'team-a', ownership: 'consistent', status: 'Unknown', domain: 'core', soffset: '25' },
    });
  });

  it('carries the knowledge gap as route state', () => {
    expect(fleetServicesUrl({ gap: 'no-summary', ownership: 'unknown' })).toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownership=unknown&gap=no-summary');
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services&gap=not-deployed')).toEqual({ view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', gap: 'not-deployed' } });
  });

  // Owner SEARCH and owner IDENTITY are two questions, so they are two params and both
  // survive the round-trip. A canonical owner link carries `ownerKey`, which the
  // backend matches exactly: with only the free-text `owner`, a link built for owner
  // `team-a` would also select the services of `team-a-platform`.
  it('carries the exact owner and the free-text owner search as separate route state', () => {
    expect(fleetServicesUrl({ ownerKey: 'team-a', ownership: 'consistent' }))
      .toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team-a&ownership=consistent');
    expect(fleetAttentionUrl({ ownerKey: 'team:platform' }))
      .toBe('#/fleet/attention?ownerKey=team%3Aplatform');
    // They compose rather than override: a reader can narrow a search to one owner.
    const url = fleetServicesUrl({ owner: 'team', ownerKey: 'team-a' });
    expect(url).toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team&ownerKey=team-a');
    expect(parseHash(url)).toEqual({
      view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', owner: 'team', ownerKey: 'team-a' },
    });
    expect(parseHash('#/fleet/attention?ownerKey=team-a&category=stale')).toEqual({
      view: 'fleet-overview', params: { ownerKey: 'team-a', category: 'stale', rail: 'open' },
    });
  });

  it('a bare /fleet/services must NOT be shadowed by service detail (regression A3)', () => {
    // /fleet/services is the LIST; /fleet/services/:key is one service. The list must
    // never fall through to the entity route (which needs a key) or the overview.
    expect(parseHash('#/fleet?groupBy=domain&showing=all&fold=services').view).toBe('fleet-overview');
    expect(parseHash('#/fleet/services/payments').view).toBe('fleet-entity');
  });

  it('parses the bare /fleet/sources product list route, and /fleet/owners as Home grouped by team (G, #600 P23)', () => {
    expect(parseHash('#/fleet/owners')).toEqual({ view: 'fleet-overview', params: { groupBy: 'team' } });
    expect(parseHash('#/fleet/owners?hasNonCompliant=1&text=x')).toEqual({ view: 'fleet-overview', params: { groupBy: 'team', only: 'problems' } });
    expect(parseHash('#/fleet/sources')).toEqual({ view: 'fleet-sources', params: {} });
    expect(parseHash('#/fleet/sources?sourceHealth=unavailable&offset=25')).toEqual({
      view: 'fleet-sources', params: { sourceHealth: 'unavailable', offset: '25' },
    });
    // owner/source DETAIL still needs a key and stays fleet-entity.
    expect(parseHash('#/fleet/owners/team-a').view).toBe('fleet-entity');
    expect(parseHash('#/fleet/sources/kubernetes').view).toBe('fleet-entity');
  });

  it('fleetTeamsUrl / fleetSourcesUrl build Home by team and the filtered/paged source list', () => {
    expect(fleetTeamsUrl()).toBe('#/fleet?groupBy=team');
    expect(fleetTeamsUrl({ problems: true })).toBe('#/fleet?groupBy=team&only=problems');
    expect(fleetSourcesUrl({ sourceHealth: 'stale' })).toBe('#/fleet/sources?sourceHealth=stale');
  });

  it('keeps the graph node budget the Show more button writes', () => {
    expect(parseHash('#/fleet/graph/service/orders?maxNodes=150').params).toMatchObject({ kind: 'service', sel: 'orders', maxNodes: '150' });
  });

  it('every Fleet list keeps its page size and order in the URL', () => {
    expect(fleetSourcesUrl({ offset: 50, limit: 50, sort: 'name' })).toBe('#/fleet/sources?offset=50&limit=50&sort=name');
    expect(fleetServicesUrl({ limit: 100 })).toBe('#/fleet?groupBy=domain&showing=all&fold=services&slimit=100');
    expect(fleetAttentionUrl({ limit: 0, offset: 0 })).toBe('#/fleet/attention');
    expect(parseHash('#/fleet/sources?limit=50&sort=name').params).toEqual({ limit: '50', sort: 'name' });
    expect(parseHash('#/fleet/services?sort=health').params).toEqual({ groupBy: 'domain', showing: 'all', fold: 'services', ssort: 'health' });
    expect(parseHash('#/fleet/revisions?limit=100').params).toEqual({ kind: 'revision', limit: '100' });
    expect(parseHash('#/fleet/attention?limit=100').params).toEqual({ rail: 'open' });
  });

  it('parses the service-scoped change-analysis route, old spelling included', () => {
    expect(parseHash('#/fleet/changes/domain-a%2Fpayments')).toEqual({ view: 'changes', params: { svc: 'domain-a/payments' } });
    expect(parseHash('#/fleet/impact/domain-a%2Fpayments')).toEqual({ view: 'changes', params: { svc: 'domain-a/payments' } });
  });

  it('parses a focused graph route (kind/key path segment)', () => {
    expect(parseHash('#/fleet/graph/target/prod%2Fk8s%2Fapp')).toEqual({ view: 'fleet', params: { kind: 'target', sel: 'prod/k8s/app' } });
  });

  it('returns the not-found view for an unknown /fleet/* or /delivery/* route', () => {
    expect(parseHash('#/fleet/bogus/x')).toEqual({ view: 'not-found', params: { path: 'fleet/bogus/x' } });
    expect(parseHash('#/delivery/bogus')).toEqual({ view: 'not-found', params: { path: 'delivery/bogus' } });
    expect(parseHash('#/delivery/inbox').view).toBe('delivery-inbox');
    expect(parseHash('#/delivery').view).toBe('delivery-inbox');
  });
});

describe('centralized fleet navigation builders', () => {
  it('hashForHref adopts an authoritative backend href verbatim', () => {
    expect(hashForHref('/fleet/targets/prod%2Fk8s%2Fapp')).toBe('#/fleet/targets/prod%2Fk8s%2Fapp');
    expect(hashForHref('#/fleet/services/x')).toBe('#/fleet/services/x');
    expect(hashForHref('')).toBe('#/fleet');
    expect(hashForHref(undefined)).toBe('#/fleet');
  });
  it('builds product URLs from (kind, key)', () => {
    expect(fleetOverviewUrl()).toBe('#/fleet');
    expect(fleetEntityUrl('target', 'prod/k8s/app')).toBe('#/fleet/targets/prod%2Fk8s%2Fapp');
    // An environment opens at #/fleet/environments/<name> and parses back to its kind.
    expect(fleetEntityUrl('environment', 'pr-482')).toBe('#/fleet/environments/pr-482');
    expect(parseHash('#/fleet/environments/pr-482')).toEqual({ view: 'fleet-entity', params: { kind: 'environment', key: 'pr-482' } });
    expect(hashForHref('/fleet/environments/pr-482')).toBe('#/fleet/environments/pr-482');
    expect(fleetGraphFocusUrl('service', 'a/b')).toBe('#/fleet/graph/service/a%2Fb');
    expect(fleetAttentionUrl()).toBe('#/fleet/attention');
    expect(fleetAttentionUrl({ category: 'non-compliant' })).toBe('#/fleet/attention?category=non-compliant');
    expect(fleetChangesUrl('domain-a/payments')).toBe('#/fleet/changes/domain-a%2Fpayments');
  });
  // A raised node budget is part of what the reader is looking at, so a shared URL
  // that dropped it would reopen a smaller graph than the one being talked about.
  it('carries a raised node budget and omits the backend default', () => {
    expect(fleetGraphFocusUrl('service', 'a/b', { maxNodes: 150 })).toBe('#/fleet/graph/service/a%2Fb?maxNodes=150');
    expect(fleetGraphFocusUrl('service', 'a/b', { maxNodes: 40 })).toBe('#/fleet/graph/service/a%2Fb');
    expect(fleetGraphFocusUrl('service', 'a/b', { depth: 2, maxNodes: 500 }))
      .toBe('#/fleet/graph/service/a%2Fb?depth=2&maxNodes=500');
  });
  it('fleetServicesUrl carries filters and a non-zero offset, dropping page 1', () => {
    expect(fleetServicesUrl()).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(fleetServicesUrl({ offset: 0 })).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(fleetServicesUrl({ owner: 'team-a', status: 'NonCompliant', offset: 100 }))
      .toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a&status=NonCompliant&soffset=100');
  });
  it('fleetAttentionUrl carries category + offset + triage filters, dropping page 1', () => {
    expect(fleetAttentionUrl({ offset: 0 })).toBe('#/fleet/attention');
    expect(fleetAttentionUrl({ category: 'stale', offset: 50 })).toBe('#/fleet/attention?category=stale&offset=50');
    expect(fleetAttentionUrl({ owner: 'team-a', staleOnly: true })).toBe('#/fleet/attention?owner=team-a&staleOnly=1');
  });
  // A service page's posture bars drill into that service's OWN backlog, by canonical
  // ServiceKey. The scope has to survive the round-trip, or the link silently widens
  // to the whole fleet and answers a question nobody asked.
  it('round-trips a service-scoped attention deep link by canonical key', () => {
    const url = fleetAttentionUrl({ service: 'domain-a/payments', category: 'stale' });
    expect(url).toBe('#/fleet/attention?category=stale&service=domain-a%2Fpayments');
    expect(parseHash(url)).toEqual({
      view: 'fleet-overview',
      params: { service: 'domain-a/payments', category: 'stale', rail: 'open' },
    });
  });
  it('hashForHref then parseHash round-trips a backend entity href', () => {
    const href = '/fleet/revisions/' + encodeURIComponent('svc@sha256:abc');
    expect(parseHash(hashForHref(href))).toEqual({ view: 'fleet-entity', params: { kind: 'revision', key: 'svc@sha256:abc' } });
  });
});

describe('fleetChangesUrl', () => {
  it('returns the unscoped workspace URL', () => {
    expect(fleetChangesUrl()).toBe('#/fleet/changes');
  });
  it('builds a shareable deep link with both revisions and the observed toggle', () => {
    expect(fleetChangesUrl('domain-a/payments', { old: 'a', new: 'b', observed: true }))
      .toBe('#/fleet/changes/domain-a%2Fpayments?old=a&new=b&observed=1');
  });
  // A lane of the figure links to the consumers of its outcome, and the link parses back.
  it('carries the outcome a lane lists, and parses it back', () => {
    const url = fleetChangesUrl('payments', { old: 'a', new: 'b', outcome: 'unknown' });
    expect(url).toBe('#/fleet/changes/payments?old=a&new=b&outcome=unknown');
    expect(parseHash(url).params).toEqual({ svc: 'payments', old: 'a', new: 'b', outcome: 'unknown' });
  });
  // A what-if question is shareable: the event, its revision and the event form round-trip.
  it('carries an event question and its revision, and parses them back', () => {
    const url = fleetChangesUrl('redis', { event: 'regressed', rev: 'sha256:abc', outcome: 'breaks' });
    expect(url).toBe('#/fleet/changes/redis?event=regressed&rev=sha256%3Aabc&outcome=breaks');
    expect(parseHash(url).params).toEqual({ svc: 'redis', event: 'regressed', rev: 'sha256:abc', outcome: 'breaks' });
    expect(fleetChangesUrl('redis', { event: 'unavailable' })).toBe('#/fleet/changes/redis?event=unavailable');
    expect(fleetChangesUrl('redis', { mode: 'event' })).toBe('#/fleet/changes/redis?mode=event');
    expect(parseHash('#/fleet/changes/redis?mode=event').params).toEqual({ svc: 'redis', mode: 'event' });
  });
  // A service NAME is not a canonical ServiceKey, so it is carried as a resolvable hint
  // in the query -- never promoted into the path where it would look canonical.
  // An offering event names the offering, never a service key, and parses back.
  it('carries an offering event and parses it back', () => {
    const url = fleetChangesUrl('', { offering: 'postgresql', event: 'unavailable', outcome: 'breaks' });
    expect(url).toBe('#/fleet/changes?offering=postgresql&event=unavailable&outcome=breaks');
    expect(parseHash(url)).toEqual({ view: 'changes', params: { offering: 'postgresql', event: 'unavailable', outcome: 'breaks' } });
    expect(fleetChangesUrl('redis', { offering: 'postgresql' })).toBe('#/fleet/changes/redis');
  });
  // An external event names the external system's identity, never a service key, and parses back.
  it('carries an external event and parses it back', () => {
    const url = fleetChangesUrl('', { external: 'aws/rds/1/eu/db', event: 'changed', outcome: 'attention' });
    expect(url).toBe('#/fleet/changes?external=aws%2Frds%2F1%2Feu%2Fdb&event=changed&outcome=attention');
    expect(parseHash(url)).toEqual({ view: 'changes', params: { external: 'aws/rds/1/eu/db', event: 'changed', outcome: 'attention' } });
    expect(fleetChangesUrl('redis', { external: 'stripe' })).toBe('#/fleet/changes/redis');
  });
  it('carries an unresolved legacy name as a query hint, never as the path key', () => {
    expect(fleetChangesUrl('', { name: 'payments' })).toBe('#/fleet/changes?name=payments');
  });
});

describe('ownerUrl', () => {
  it('builds owner detail URL', () => {
    expect(ownerUrl('team-a')).toBe('#/owners/team-a');
  });

  it('encodes special characters', () => {
    expect(ownerUrl('team/payments')).toBe('#/owners/team%2Fpayments');
  });

  /**
   * An owner key is namespaced (`team:NAME` / `dri:NAME`) so a team and a person of the
   * same name are two owners with two pages. The separator is part of the identity, so
   * the route must carry it through unharmed however the name is spelled -- including
   * names that contain colons and slashes of their own.
   */
  it('round-trips a namespaced owner key, whatever the name contains', () => {
    for (const key of [
      'team:alice', 'dri:alice', 'team:team/payments', 'dri:a:b', 'team:acme co',
      'dri:ops@example.com', 'team:x%2Fy', 'team::', 'dri:100%',
    ]) {
      expect(parseHash(ownerUrl(key))).toEqual({ view: 'owner-detail', params: { owner: key } });
    }
  });

  // Go escapes the path with url.PathEscape, which leaves ':' alone; the browser's
  // encodeURIComponent escapes it to %3A. Both are the same URL, and both decode to
  // the same key -- so a link built by the backend and one built here agree.
  it('reads the backend spelling of the same key identically', () => {
    expect(parseHash('#/owners/team:alice')).toEqual(parseHash('#/owners/team%3Aalice'));
  });
});

describe('navigate — routing-helper semantics agree with parseHash (A5)', () => {
  beforeEach(() => { location.hash = ''; });

  // The route model names view 'fleet' the Operational GRAPH and 'fleet-overview'
  // the Overview. The generic navigate() helper must agree, so it can never send the
  // graph view to the overview (the semantic trap this regression guards).
  it('navigate("fleet") goes to the Operational Graph at /fleet/graph', () => {
    navigate('fleet');
    expect(location.hash).toBe('#/fleet/graph');
    // and the destination round-trips back to the graph view, not the overview.
    expect(parseHash(location.hash).view).toBe('fleet');
  });

  it('navigate("fleet-overview") goes to the Overview at /fleet', () => {
    navigate('fleet-overview');
    expect(location.hash).toBe('#/fleet');
    expect(parseHash(location.hash).view).toBe('fleet-overview');
  });
});

describe('backend-href / frontend-router contract (A3)', () => {
  // Every canonical fleet href CLASS the backend route builder (fleetroute.go) emits
  // MUST resolve through the frontend router to its intended destination. A backend
  // href that falls through to an unrelated route (e.g. the overview) is a blocking
  // failure. The href shapes below mirror fleetroute.go verbatim: routeEntity uses
  // url.PathEscape for keys, hrefForEntryPoint uses url.QueryEscape for the category,
  // hrefForGraph escapes both kind and key.
  const k = (s: string) => encodeURIComponent(s); // PathEscape-compatible for these keys
  const svcKey = 'payments-domain/payments';
  const revKey = 'payments@sha256:abc';
  const tgtKey = 'prod/k8s/payments';
  const cases: Array<{ cls: string; href: string; view: string; params?: Record<string, string> }> = [
    { cls: 'overview', href: '/fleet', view: 'fleet-overview', params: {} },
    { cls: 'attention', href: '/fleet/attention', view: 'fleet-overview', params: { rail: 'open' } },
    { cls: 'attention category', href: '/fleet/attention?category=non-compliant', view: 'fleet-overview', params: { category: 'non-compliant', rail: 'open' } },
    { cls: 'services list', href: '/fleet/services', view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services' } },
    { cls: 'service detail', href: `/fleet/services/${k(svcKey)}`, view: 'fleet-entity', params: { kind: 'service', key: svcKey } },
    { cls: 'revision detail', href: `/fleet/revisions/${k(revKey)}`, view: 'fleet-entity', params: { kind: 'revision', key: revKey } },
    { cls: 'target detail', href: `/fleet/targets/${k(tgtKey)}`, view: 'fleet-entity', params: { kind: 'target', key: tgtKey } },
    { cls: 'owner detail', href: `/fleet/owners/${k('team:team-a')}`, view: 'fleet-entity', params: { kind: 'owner', key: 'team:team-a' } },
    // Go's url.PathEscape leaves ':' unescaped, so this is the byte-for-byte href the
    // backend actually emits for a namespaced owner key -- not just its equivalent.
    { cls: 'owner detail as the backend spells it', href: '/fleet/owners/dri:team-a', view: 'fleet-entity', params: { kind: 'owner', key: 'dri:team-a' } },
    { cls: 'source detail', href: `/fleet/sources/${k('kubernetes')}`, view: 'fleet-entity', params: { kind: 'source', key: 'kubernetes' } },
    { cls: 'graph focus', href: `/fleet/graph/${k('target')}/${k(tgtKey)}`, view: 'fleet', params: { kind: 'target', sel: tgtKey } },
  ];

  for (const c of cases) {
    it(`resolves the ${c.cls} href to its intended destination`, () => {
      const r = parseHash(hashForHref(c.href));
      expect(r.view).toBe(c.view);
      if (c.params) expect(r.params).toEqual(c.params);
    });
  }

  it('no non-overview canonical href silently falls through to the overview', () => {
    for (const c of cases) {
      // The Services list folded into Home grouped by domain (#600 P24).
      if (c.cls === 'overview' || c.cls.startsWith('attention') || c.cls === 'services list') continue;
      expect(parseHash(hashForHref(c.href)).view).not.toBe('fleet-overview');
    }
  });
});

describe('legacyRedirectTarget (Part 1: legacy -> product canonicalization)', () => {
  it('maps static 1:1 legacy roots to their canonical product routes', () => {
    expect(legacyRedirectTarget('#/')).toBe('#/fleet');
    expect(legacyRedirectTarget('')).toBe('#/fleet');
    expect(legacyRedirectTarget('#/services')).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(legacyRedirectTarget('#/graph')).toBe('#/fleet/graph');
    expect(legacyRedirectTarget('#/owners')).toBe('#/fleet?groupBy=team');
    // The Owners list folded into Home (amendment 2026-11-25i): its old URL canonicalizes there.
    expect(legacyRedirectTarget('#/fleet/owners')).toBe('#/fleet?groupBy=team');
    expect(legacyRedirectTarget('#/fleet/owners?hasNonCompliant=1')).toBe('#/fleet?groupBy=team&only=problems');
    expect(legacyRedirectTarget('#/fleet/owners/team%3Aa')).toBeNull();
  });
  it('ignores a query string on the legacy root', () => {
    expect(legacyRedirectTarget('#/services?owner=x')).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
  });
  it('returns null for name-bearing legacy detail URLs (migrated via the Product API)', () => {
    expect(legacyRedirectTarget('#/services/payments')).toBeNull();
    expect(legacyRedirectTarget('#/services/payments/versions/1.0.0')).toBeNull();
    expect(legacyRedirectTarget('#/owners/team-a')).toBeNull();
  });
  // Readiness and Compare are no longer retained legacy islands on a Fleet host:
  // readiness is a property of a contract revision (so it canonicalizes to the revision
  // inventory, the whole assessed population) and Compare is the Change analysis
  // workspace. Neither mounts a superseded screen.
  //
  // Readiness deliberately does NOT land on the attention backlog's readiness category:
  // that list only ever holds revisions that FAIL, so an old "how ready are we" bookmark
  // arrived somewhere that structurally cannot contain a passing revision.
  it('canonicalizes the superseded Readiness and Compare screens', () => {
    expect(legacyRedirectTarget('#/readiness')).toBe('#/fleet/revisions');
    expect(legacyRedirectTarget('#/diff')).toBe('#/fleet/changes');
    expect(legacyRedirectTarget('#/diff?from_name=payments&to_name=payments')).toBe('#/fleet/changes?name=payments');
    expect(legacyRedirectTarget('#/services/payments/diff')).toBe('#/fleet/changes?name=payments');
  });
  it('canonicalizes the old impact spellings, preserving the selected revisions', () => {
    expect(legacyRedirectTarget('#/impact')).toBe('#/fleet/changes');
    expect(legacyRedirectTarget('#/impact?svc=domain-a%2Fpayments&old=a&new=b&observed=1'))
      .toBe('#/fleet/changes/domain-a%2Fpayments?old=a&new=b&observed=1');
    expect(legacyRedirectTarget('#/fleet/impact/domain-a%2Fpayments')).toBe('#/fleet/changes/domain-a%2Fpayments');
  });
  it('returns null for product routes (no redirect)', () => {
    expect(legacyRedirectTarget('#/fleet')).toBeNull();
    expect(legacyRedirectTarget('#/fleet?groupBy=domain&showing=all&fold=services')).toBeNull();
    expect(legacyRedirectTarget('#/fleet/changes')).toBeNull();
  });
});

describe('replaceHash', () => {
  beforeEach(() => { location.hash = '#/start'; });
  it('replaces the hash and notifies listeners without a no-op re-dispatch', () => {
    let fired = 0;
    const h = () => { fired++; };
    window.addEventListener('hashchange', h);
    replaceHash('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(fired).toBe(1);
    // A replace to the current hash is a no-op (no event, no history churn).
    replaceHash('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(fired).toBe(1);
    window.removeEventListener('hashchange', h);
  });
});

// The scoped inventory lists are the destination a bounded preview points at: "5 of 47
// revisions" has to lead somewhere that can actually show 47. They page the SAME
// bounded Entities endpoint, scoped by canonical ServiceKey.
describe('scoped inventory lists (/fleet/revisions, /fleet/targets)', () => {
  it('parses the bare list routes into a kind, and keeps them distinct from entity detail', () => {
    expect(parseHash('#/fleet/revisions')).toEqual({ view: 'fleet-entity-list', params: { kind: 'revision' } });
    expect(parseHash('#/fleet/targets')).toEqual({ view: 'fleet-entity-list', params: { kind: 'target' } });
    // A trailing key segment is still entity DETAIL, not a list.
    expect(parseHash('#/fleet/revisions/' + encodeURIComponent('a/b@sha256:c')))
      .toEqual({ view: 'fleet-entity', params: { kind: 'revision', key: 'a/b@sha256:c' } });
  });

  it('carries the canonical service scope and the list filters through the URL', () => {
    expect(parseHash('#/fleet/revisions?service=' + encodeURIComponent('domain-a/payments') + '&text=v2&offset=25'))
      .toEqual({ view: 'fleet-entity-list', params: { kind: 'revision', service: 'domain-a/payments', text: 'v2', offset: '25' } });
    expect(parseHash('#/fleet/targets?scope=prod&status=NonCompliant'))
      .toEqual({ view: 'fleet-entity-list', params: { kind: 'target', scope: 'prod', status: 'NonCompliant' } });
  });

  it('builds the list URL, encoding the ServiceKey and dropping page 1', () => {
    expect(fleetEntityListUrl('revision')).toBe('#/fleet/revisions');
    expect(fleetEntityListUrl('target', { offset: 0 })).toBe('#/fleet/targets');
    expect(fleetEntityListUrl('revision', { service: 'domain-a/payments', offset: 25 }))
      .toBe('#/fleet/revisions?service=domain-a%2Fpayments&offset=25');
    expect(fleetEntityListUrl('target', { service: 'domain-a/payments', status: 'Unknown', scope: 'prod', text: 'api' }))
      .toBe('#/fleet/targets?service=domain-a%2Fpayments&text=api&status=Unknown&scope=prod');
  });

  // Owners, sources and services already have list pages of their own; the builder
  // sends those kinds there rather than inventing a second inventory for them.
  it('routes a kind that already has a list page to that page', () => {
    expect(fleetEntityListUrl('owner')).toBe(fleetTeamsUrl());
    expect(fleetEntityListUrl('source')).toBe(fleetSourcesUrl());
    expect(fleetEntityListUrl('service')).toBe(fleetServicesUrl());
    expect(fleetEntityListUrl('nonsense')).toBe(fleetServicesUrl());
  });

  // Readiness is DECLARED AND ASSESSED PER CONTRACT REVISION. The Entities API rejects
  // the filter on any other kind, so a `readiness` param on /fleet/targets would be an
  // inert piece of URL that 422s the moment anyone acted on it. The route model refuses
  // to write it and refuses to read it, on both sides, rather than relying on the two
  // list pages to independently remember not to.
  it('carries readiness as route state for revisions, and for nothing else', () => {
    expect(parseHash('#/fleet/revisions?readiness=expired')).toEqual({
      view: 'fleet-entity-list', params: { kind: 'revision', readiness: 'expired' },
    });
    expect(parseHash('#/fleet/targets?readiness=expired')).toEqual({
      view: 'fleet-entity-list', params: { kind: 'target' },
    });
    expect(fleetEntityListUrl('revision', { service: 'domain-a/payments', readiness: 'below-threshold' }))
      .toBe('#/fleet/revisions?service=domain-a%2Fpayments&readiness=below-threshold');
    expect(fleetEntityListUrl('target', { readiness: 'passing' })).toBe('#/fleet/targets');
  });

  it('round-trips: what the builder writes is what the router reads back', () => {
    const ready = fleetEntityListUrl('revision', { service: 'domain-a/payments', readiness: 'passing', offset: 25 });
    expect(parseHash(ready)).toEqual({
      view: 'fleet-entity-list',
      params: { kind: 'revision', service: 'domain-a/payments', readiness: 'passing', offset: '25' },
    });
    const url = fleetEntityListUrl('revision', { service: 'domain-a/payments', text: 'v2', offset: 50 });
    expect(parseHash(url)).toEqual({
      view: 'fleet-entity-list',
      params: { kind: 'revision', service: 'domain-a/payments', text: 'v2', offset: '50' },
    });
  });
});

describe('golden paths routes', () => {
  it('parses the Golden paths list with its search, order and page', () => {
    expect(parseHash('#/fleet/golden-paths')).toEqual({ view: 'fleet-golden-paths', params: {} });
    expect(parseHash(fleetGoldenPathsUrl({ text: 'http', sort: 'health', offset: 25 }))).toEqual({
      view: 'fleet-golden-paths', params: { text: 'http', sort: 'health', offset: '25' },
    });
    expect(fleetGoldenPathsUrl()).toBe('#/fleet/golden-paths');
  });

  it('round-trips declaration, declare and signed on the Golden paths list only', () => {
    const url = fleetGoldenPathsUrl({ declaration: 'inferred', declare: 'template:default/springboot-service', signed: 'sha256:abc' });
    expect(url).toBe('#/fleet/golden-paths?declaration=inferred&declare=template%3Adefault%2Fspringboot-service&signed=sha256%3Aabc');
    expect(parseHash(url)).toEqual({ view: 'fleet-golden-paths', params: { declaration: 'inferred', declare: 'template:default/springboot-service', signed: 'sha256:abc' } });
    expect(goldenPathDeclareUrl('template:default/x', { signed: 's' })).toBe('#/fleet/golden-paths?declare=template%3Adefault%2Fx&signed=s');
    for (const list of ['sources', 'offerings']) {
      expect(parseHash(`#/fleet/${list}?declaration=inferred&declare=template:a/b&signed=s&text=a`).params).toEqual({ text: 'a' });
    }
  });

  it('keeps the services created from a golden path in the Services list URL', () => {
    const url = fleetServicesUrl({ createdFrom: 'ghcr.io/acme/http-service' });
    expect(url).toBe('#/fleet?groupBy=domain&showing=all&fold=services&createdFrom=ghcr.io%2Facme%2Fhttp-service');
    expect(parseHash(url)).toEqual({ view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', createdFrom: 'ghcr.io/acme/http-service' } });
  });
});

describe('offerings list routes', () => {
  it('parses and serialises the lifecycle, failed and sort filters of the Offerings list', () => {
    const url = fleetOfferingsUrl({ text: 'sql', lifecycle: 'deprecated', failed: true, sort: 'consumers', offset: 25 });
    expect(url).toBe('#/fleet/offerings?text=sql&lifecycle=deprecated&failed=1&offset=25&sort=consumers');
    expect(parseHash(url)).toEqual({
      view: 'fleet-offerings', params: { text: 'sql', lifecycle: 'deprecated', failed: '1', offset: '25', sort: 'consumers' },
    });
    expect(fleetOfferingsUrl({ failed: false })).toBe('#/fleet/offerings');
  });

  it('parses and serialises the inferred switch of the Offerings list', () => {
    expect(fleetOfferingsUrl({ inferred: true })).toBe('#/fleet/offerings?inferred=1');
    expect(parseHash('#/fleet/offerings?inferred=1')).toEqual({ view: 'fleet-offerings', params: { inferred: '1' } });
    expect(fleetOfferingsUrl({ inferred: false })).toBe('#/fleet/offerings');
  });

  it('fleetOfferingsUrl carries consumable', () => {
    expect(fleetOfferingsUrl({ consumable: true })).toBe('#/fleet/offerings?consumable=1');
    expect(fleetOfferingsUrl({ consumable: false })).toBe('#/fleet/offerings');
  });

  it('parses #/fleet/offerings?consumable=1 into route.params.consumable', () => {
    expect(parseHash('#/fleet/offerings?consumable=1')).toEqual({ view: 'fleet-offerings', params: { consumable: '1' } });
    expect(parseHash('#/fleet/golden-paths?consumable=1&text=a').params).toEqual({ text: 'a' });
  });

  it('keeps lifecycle, failed and inferred off the other group lists', () => {
    for (const list of ['sources', 'golden-paths']) {
      expect(parseHash(`#/fleet/${list}?lifecycle=deprecated&failed=1&inferred=1&text=a`).params).toEqual({ text: 'a' });
    }
  });
});

describe('serviceChangesUrl', () => {
  it('round-trips each Changes param through the service route', () => {
    const cases: [Parameters<typeof serviceChangesUrl>[1], Record<string, string>][] = [
      [{ changesKind: 'owner' }, { changesKind: 'owner' }],
      [{ changesOffset: 25 }, { changesOffset: '25' }],
      [{ changesLimit: 50 }, { changesLimit: '50' }],
      [{ section: 'changes' }, { section: 'changes' }],
    ];
    for (const [opts, want] of cases) {
      const url = serviceChangesUrl('storefront-web', opts);
      expect(url.split('#').length).toBe(2); // never a second # inside the hash
      expect(parseHash(url)).toEqual({ view: 'fleet-entity', params: { kind: 'service', key: 'storefront-web', ...want } });
    }
    expect(serviceChangesUrl('storefront-web')).toBe('#/fleet/services/storefront-web');
  });

  it('keeps a key with encoded special characters', () => {
    const key = 'registry.example%2Fstory/payments';
    const url = serviceChangesUrl(key, { changesKind: 'environment', section: 'changes' });
    expect(url).toBe('#/fleet/services/registry.example%252Fstory%2Fpayments?changesKind=environment&section=changes');
    expect(parseHash(url).params).toEqual({ kind: 'service', key, changesKind: 'environment', section: 'changes' });
  });

  it('drops unknown params and keeps Changes params off other entity kinds', () => {
    expect(parseHash('#/fleet/services/web?changesKind=owner&bogus=1').params).toEqual({ kind: 'service', key: 'web', changesKind: 'owner' });
    expect(parseHash('#/fleet/targets/x?changesKind=owner&section=changes').params).toEqual({ kind: 'target', key: 'x' });
  });
});

describe('settings route', () => {
  it('parses #/settings with its key search', () => {
    expect(parseHash(settingsUrl())).toEqual({ view: 'settings', params: {} });
    expect(parseHash(settingsUrl('log level'))).toEqual({ view: 'settings', params: { q: 'log level' } });
  });
});

describe('metrics route', () => {
  it('parses #/metrics/runs and round-trips its metric, bucket, environment and page', () => {
    const url = metricsRunsUrl({ window: '7d', metric: 'blocked', environment: 'prod', since: '2026-11-01T00:00:00Z', until: '2026-11-08T00:00:00Z', offset: '25', limit: '50', showing: 'team:a' });
    expect(parseHash(url)).toEqual({ view: 'metrics-runs', params: { window: '7d', metric: 'blocked', environment: 'prod', since: '2026-11-01T00:00:00Z', until: '2026-11-08T00:00:00Z', offset: '25', limit: '50', showing: 'team:a' } });
    // The records panel of Metrics opens the run records page.
    expect(legacyRedirectTarget('#/metrics?window=7d&metric=leadTime&environment=prod&offset=25'))
      .toBe('#/metrics/runs?window=7d&metric=leadTime&environment=prod&offset=25');
  });

  it('parses #/metrics and round-trips its window, lens, team filter and services page', () => {
    expect(parseHash('#/metrics')).toEqual({ view: 'metrics', params: {} });
    expect(metricsUrl()).toBe('#/metrics');
    const url = metricsUrl({ window: '7d', lens: 'cost', showing: 'team:a', servicesOffset: '100', servicesLimit: '100' });
    expect(url).toBe('#/metrics?window=7d&servicesOffset=100&servicesLimit=100&lens=cost&showing=team%3Aa');
    expect(parseHash(url)).toEqual({
      view: 'metrics', params: { window: '7d', lens: 'cost', showing: 'team:a', servicesOffset: '100', servicesLimit: '100' },
    });
    expect(parseHash('#/metrics?other=1').params).toEqual({});
  });

  it('keeps the promotion-depth filter in the URL (#597)', () => {
    const url = metricsUrl({ window: '30d', depth: '2' });
    expect(url).toBe('#/metrics?window=30d&depth=2');
    expect(parseHash(url)).toEqual({ view: 'metrics', params: { window: '30d', depth: '2' } });
  });

  it('is never redirected on a Fleet host', () => {
    expect(legacyRedirectTarget('#/metrics?window=7d')).toBeNull();
  });
});

describe('external-system routes', () => {
  it('opens the External systems fold of Home, from the builder and the old list URL', () => {
    const url = fleetExternalsUrl({ text: 'pay', class: 'vendor-api' });
    expect(url).toBe('#/fleet?showing=all&fold=externals&xq=pay&class=vendor-api');
    expect(parseHash(url)).toEqual({ view: 'fleet-overview', params: { showing: 'all', fold: 'externals', xq: 'pay', class: 'vendor-api' } });
    expect(fleetExternalsUrl()).toBe('#/fleet?showing=all&fold=externals');
    expect(parseHash(fleetExternalsUrl({ outsideContract: true })).params).toEqual({ showing: 'all', fold: 'externals', outsideContract: '1' });
    expect(fleetEntityListUrl('external')).toBe('#/fleet?showing=all&fold=externals');
    expect(parseHash('#/fleet/externals?text=pay&offset=25&sort=name')).toEqual({ view: 'fleet-overview', params: { showing: 'all', fold: 'externals', xq: 'pay', xoffset: '25', xsort: 'name' } });
    expect(legacyRedirectTarget('#/fleet/externals?text=pay&class=legacy')).toBe('#/fleet?showing=all&fold=externals&xq=pay&class=legacy');
  });

  it('canonicalizes the old Services list URL to Home grouped by domain with its filters', () => {
    expect(legacyRedirectTarget('#/fleet/services?status=NonCompliant&offset=25')).toBe(fleetServicesUrl({ status: 'NonCompliant', offset: 25 }));
    expect(legacyRedirectTarget('#/fleet/services')).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    expect(parseHash('#/fleet?groupBy=domain&services=problems&text=pay').params).toEqual({ groupBy: 'domain', services: 'problems', text: 'pay' });
  });

  it('round-trips an identity that holds slashes', () => {
    const key = 'aws/rds/123456789012/eu-west-1/orders-db';
    const url = fleetEntityUrl('external', key);
    expect(url).toBe('#/fleet/externals/aws%2Frds%2F123456789012%2Feu-west-1%2Forders-db');
    expect(parseHash(url)).toEqual({ view: 'fleet-entity', params: { kind: 'external', key } });
    // An unescaped href the backend may build parses to the same key.
    expect(parseHash(`#/fleet/externals/${key}`).params).toEqual({ kind: 'external', key });
    expect(parseHash(fleetGraphFocusUrl('external', key))).toEqual({ view: 'fleet', params: { kind: 'external', sel: key } });
  });
});

describe('repository routes (508-S9)', () => {
  it('round-trips a three-segment key as one escaped segment', () => {
    const key = 'github.com/acme/x';
    const url = fleetEntityUrl('repository', key);
    expect(url).toBe('#/fleet/repositories/github.com%2Facme%2Fx');
    expect(parseHash(url)).toEqual({ view: 'fleet-entity', params: { kind: 'repository', key } });
    expect(parseHash('#/fleet/repositories/github.com%2Facme%2Fx').params.key).toBe('github.com/acme/x');
  });

  it('opens the same page from the key written out under #/repositories', () => {
    expect(parseHash('#/repositories/github.com/acme/x')).toEqual({ view: 'fleet-entity', params: { kind: 'repository', key: 'github.com/acme/x' } });
  });
});

describe('fleetServicesUrl group (509-S3)', () => {
  it('carries the group key and parses it back', () => {
    const url = fleetServicesUrl({ declaration: 'inferred', group: 'argocd/shop/shop' });
    expect(url).toBe('#/fleet?groupBy=domain&showing=all&fold=services&declaration=inferred&group=argocd%2Fshop%2Fshop');
    expect(parseHash(url)).toEqual({ view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', declaration: 'inferred', group: 'argocd/shop/shop' } });
    expect(fleetServicesUrl({ group: '' })).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
  });
});

describe('fleetServicesUrl declaration (509-S1)', () => {
  it('carries the declaration filter and parses it back', () => {
    const url = fleetServicesUrl({ declaration: 'inferred' });
    expect(url).toBe('#/fleet?groupBy=domain&showing=all&fold=services&declaration=inferred');
    expect(parseHash(url)).toEqual({ view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', declaration: 'inferred' } });
    expect(fleetServicesUrl({ status: 'Unknown', declaration: '' })).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=Unknown');
  });
});

describe('cluster filter on the services and targets lists', () => {
  it('round-trips cluster on the Services list and keeps it across paging', () => {
    const url = fleetServicesUrl({ status: 'NonCompliant', cluster: 'uid-eu', offset: 25 });
    expect(url).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=NonCompliant&cluster=uid-eu&soffset=25');
    expect(parseHash(url)).toEqual({ view: 'fleet-overview', params: { groupBy: 'domain', showing: 'all', fold: 'services', status: 'NonCompliant', cluster: 'uid-eu', soffset: '25' } });
  });

  it('round-trips cluster on the Targets list and drops it on revisions', () => {
    const url = fleetEntityListUrl('target', { environment: 'prod', cluster: 'uid-eu', offset: 25 });
    expect(url).toBe('#/fleet/targets?environment=prod&cluster=uid-eu&offset=25');
    expect(parseHash(url)).toEqual({ view: 'fleet-entity-list', params: { kind: 'target', environment: 'prod', cluster: 'uid-eu', offset: '25' } });
    expect(fleetEntityListUrl('revision', { cluster: 'uid-eu' })).toBe('#/fleet/revisions');
    expect(parseHash('#/fleet/revisions?cluster=uid-eu').params).toEqual({ kind: 'revision' });
  });
});

describe('serviceDeclareUrl', () => {
  it('opens the Claim panel and round-trips the signed intent through the external system route', () => {
    expect(parseHash('#/fleet/externals/aws%2Fsqs?declare=1&signed=sha256%3Aabc&changesKind=x').params).toEqual({ kind: 'external', key: 'aws/sqs', declare: '1', signed: 'sha256:abc' });
  });

  it('opens the Declare panel and round-trips the signed intent through the service route', () => {
    const key = 'default/k8s:shop/Deployment/cart';
    expect(serviceDeclareUrl(key)).toBe('#/fleet/services/default%2Fk8s%3Ashop%2FDeployment%2Fcart?declare=1');
    expect(parseHash(serviceDeclareUrl(key))).toEqual({ view: 'fleet-entity', params: { kind: 'service', key, declare: '1' } });
    const signed = serviceDeclareUrl(key, { signed: 'sha256:abc' });
    expect(signed.split('#').length).toBe(2);
    expect(parseHash(signed).params).toEqual({ kind: 'service', key, declare: '1', signed: 'sha256:abc' });
    // Never an accept list: the accepted ranges ride on the signing ticket.
    expect(parseHash(`${signed}&accept=ledger`).params).not.toHaveProperty('accept');
    expect(parseHash('#/fleet/targets/x?declare=1&signed=s').params).toEqual({ kind: 'target', key: 'x' });
  });

  it('round-trips the Create service return through the golden path page', () => {
    // createReturn (515-S6): back from a signing login the panel resumes the kept inputs.
    expect(parseHash('#/fleet/services/http-service?create=1&signed=sha256%3Aabc').params).toEqual({ kind: 'service', key: 'http-service', create: '1', signed: 'sha256:abc' });
    expect(parseHash('#/fleet/externals/x?create=1').params).toEqual({ kind: 'external', key: 'x' });
  });
});

describe('the #600 frame routes (P10)', () => {
  // Every new route parses and its builder round-trips, keys with slashes and spaces too.
  it.each([
    ['#/me', { view: 'me', params: {} }],
    [fleetFeedUrl(), { view: 'fleet-feed', params: {} }],
    [fleetFeedUrl({ window: '7d', type: 'publish' }), { view: 'fleet-feed', params: { window: '7d', type: 'publish' } }],
    [glossaryUrl(), { view: 'glossary', params: {} }],
    [glossaryUrl('stage'), { view: 'glossary', params: { term: 'stage' } }],
    [buildUrl(), { view: 'build', params: {} }],
    [metricsRunsUrl(), { view: 'metrics-runs', params: {} }],
    [fleetPersonUrl('ana@acme.io'), { view: 'fleet-person', params: { id: 'ana@acme.io' } }],
    [fleetPersonUrl('oidc#a/b'), { view: 'fleet-person', params: { id: 'oidc#a/b' } }],
    [fleetClusterUrl('us west'), { view: 'fleet-cluster', params: { name: 'us west' } }],
    [deliveryStageUrl('billing', 'production'), { view: 'delivery-stage', params: { namespace: 'billing', name: 'production' } }],
    [repositoryUrl('github.com', 'acme/invoices'), { view: 'fleet-entity', params: { kind: 'repository', key: 'github.com/acme/invoices' } }],
  ])('%s', (hash, want) => {
    expect(parseHash(hash)).toEqual(want);
  });

  it('keeps the repository path readable', () => {
    expect(repositoryUrl('github.com', 'acme/my repo')).toBe('#/repositories/github.com/acme/my%20repo');
  });

  it('opens the closest existing page for a page a later phase draws', () => {
    expect(interimTarget(parseHash(fleetPersonUrl('ana')))).toBeNull();
    expect(interimTarget(parseHash(repositoryUrl('github.com', 'a/b')))).toBeNull();
    // P22 draws the cluster and Stage pages: they open in place.
    expect(interimTarget(parseHash(fleetClusterUrl('us-west')))).toBeNull();
    expect(interimTarget(parseHash(deliveryStageUrl('billing', 'production')))).toBeNull();
    for (const h of [metricsRunsUrl(), glossaryUrl(), buildUrl(), '#/me', fleetFeedUrl(), '#/fleet', '#/metrics', '#/delivery/changes/a/b']) expect(interimTarget(parseHash(h))).toBeNull();
  });

  // Amendment 26g: an empty URL and the old #/me open Home, which starts by role; a bare #/ stays Home.
  it('keeps a bare #/ on Home', () => {
    expect(legacyRedirectTarget('#/')).toBe('#/fleet');
  });
});
