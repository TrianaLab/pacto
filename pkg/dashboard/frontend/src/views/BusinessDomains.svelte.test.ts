/**
 * Component tests for the business-domain views: the domain page, the
 * overview breakdown, the Registry and Domain filters on Services, the capability
 * filter, the domain on a service page, the environment on targets and the domain
 * filter on attention. No domain and Unknown never read as healthy.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount } from 'svelte';

const { entitiesFn, detailFn, overviewFn, attentionFn } = vi.hoisted(() => ({
  entitiesFn: vi.fn(), detailFn: vi.fn(), overviewFn: vi.fn(), attentionFn: vi.fn(),
}));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return {
    ...actual,
    api: {
      fleetEntities: (...a: unknown[]) => entitiesFn(...a) ?? new Promise(() => {}),
      fleetEntityDetail: (...a: unknown[]) => detailFn(...a),
      fleetOverview: (...a: unknown[]) => overviewFn(...a),
      // The Overview's figures and map: never answered here.
      stats: () => new Promise(() => {}), fleetMap: () => new Promise(() => {}),
      // The owner page's team card: never answered here.
      fleetTeam: () => new Promise(() => {}),
      fleetAttention: (...a: unknown[]) => attentionFn(...a) ?? new Promise(() => {}),
    },
  };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from './FleetEntityView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import FleetOverview from './FleetOverview.svelte';

const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 'x', asOf: '2026-11-04T10:00:00Z', completeness: 'complete', sources: [] };
const empty = { total: 0, count: 0, truncated: false, items: [] };
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
function listResp(entities: any[], opts: { total?: number; aggregate?: any } = {}): any {
  return { meta, total: opts.total ?? entities.length, count: entities.length, offset: 0, limit: 25, truncated: false, entities, aggregate: opts.aggregate };
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- Svelte components have no declaration files here
function mountView(Comp: any, props: Record<string, unknown> = {}) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(Comp, { target, props: { refreshTick: 0, ...props } });
  return { target, component, done: () => { unmount(component); document.body.removeChild(target); } };
}
const hrefs = (t: HTMLElement, sel: string) => Array.from(t.querySelectorAll(sel)).map((a) => a.getAttribute('href'));

beforeEach(() => {
  for (const f of [entitiesFn, detailFn, overviewFn, attentionFn]) f.mockReset();
  location.hash = '';
});

describe('the domain page', () => {
  it('renders the posture, the previews and links scoped to the domain', async () => {
    detailFn.mockResolvedValue({
      meta, entity: { kind: 'domain', key: 'commerce', label: 'commerce', businessDomain: 'commerce', href: '/fleet/domains/commerce' },
      domain: {
        summary: { services: 2, revisions: 3, targets: 1, invalidRevisions: 0, compliance: { nonCompliant: 1 }, links: { exact: 1 }, evidence: {}, findings: {} },
        ownership: { consistent: 1, conflicting: 0, unowned: 1 },
        services: { total: 2, count: 1, truncated: true, items: [{ kind: 'service', key: 'payments', label: 'payments', href: '/fleet/services/payments' }] },
        owners: { total: 1, count: 1, truncated: false, items: [{ kind: 'owner', key: 'team:pay', label: 'pay', href: '/fleet/owners/team:pay' }] },
        deployments: { total: 1, count: 1, truncated: false, items: [{ kind: 'target', key: 'prod/payments', label: 'prod/payments', href: '/fleet/targets/prod%2Fpayments' }] },
        attention: { total: 3, count: 1, truncated: true, items: [{ severity: 'info', category: 'unowned', entity: { kind: 'service', key: 'ledger', label: 'ledger', href: '/fleet/services/ledger' }, summary: 'no owner declared' }] },
        relations: {
          callers: [{ domain: 'front', label: 'front', dependencies: 4, problems: 2 }, { label: 'No domain', dependencies: 1 }],
          callees: [{ domain: 'money', label: 'money', dependencies: 3 }],
          teams: [{ owner: 'team:pay', label: 'pay', services: 1 }, { label: 'No identified owner', services: 1 }],
        },
      },
    });
    entitiesFn.mockImplementation((o: { status?: string }) => Promise.resolve(o.status === 'NonCompliant'
      ? listResp([{ kind: 'service', key: 'payments', label: 'payments', status: 'NonCompliant', version: '1.2.0', href: '/fleet/services/payments' }])
      : listResp([], { aggregate: { services: 2, serviceCompliance: { nonCompliant: 1, compliant: 1 } } })));
    const { target, done } = mountView(FleetEntityView, { kind: 'domain', entityKey: 'commerce' });
    // The posture column counts the domain's services, and each row lists exactly them.
    await vi.waitFor(() => expect(target.querySelector('[data-testid="posture-figure"]')).toBeTruthy());
    expect(entitiesFn).toHaveBeenCalledWith({ kinds: ['service'], limit: 1, businessDomain: 'commerce' });
    expect(target.querySelector('[data-testid="posture-figure"] .prow a')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=NonCompliant&businessDomain=commerce');
    await vi.waitFor(() => expect(target.querySelector('.domain-entity')).toBeTruthy());
    const text = target.textContent || '';
    expect(text).toContain('Operational summary');
    expect(text).toContain('Owners');
    expect(text).toContain('Operational targets');
    expect(text).toContain('No declared owner');
    const links = hrefs(target, 'a');
    expect(links).toContain('#/fleet/attention?businessDomain=commerce');
    expect(links).toContain('#/fleet?groupBy=domain&showing=all&fold=services&businessDomain=commerce');
    expect(links).toContain('#/fleet?groupBy=domain&showing=all&fold=services&ownership=unowned&businessDomain=commerce');
    // The breadcrumb's Domains is Home grouped by domain, where the list went.
    expect(links).toContain('#/fleet?groupBy=domain');
    expect(target.querySelector('[data-testid="entity-answer"]')).toBeTruthy();
    // Which domains it serves and relies on: a link with problems says how many, and
    // services with no domain open nothing.
    const fig = target.querySelector('[data-testid="domain-relations"]') as HTMLElement;
    expect(fig.querySelector('h2, h3')?.textContent).toBe('Which domains does commerce serve and rely on?');
    expect(hrefs(fig, '.ff-l')).toEqual(['#/fleet/domains/front', null, '#/fleet/domains/money']);
    expect(fig.textContent).toContain('✕ 2 with problems');
    expect(fig.querySelector('[title="✕ 2 with problems"]')).toBeTruthy();
    expect(fig.textContent).toContain('2 domains call into commerce; it calls 1 domain.');
    expect(links).toContain('#/fleet?groupBy=domain&showing=all&fold=services&businessDomain=commerce');
    // Services with errors, as cards on the server's page.
    await vi.waitFor(() => expect(target.querySelector('[data-testid="domain-error-list"]')).toBeTruthy());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], businessDomain: 'commerce', status: 'NonCompliant', limit: 24 }));
    expect(hrefs(target, '[data-testid="domain-error-list"] a')).toContain('#/fleet/services/payments');
    // The teams that carry it, from real owners only; services no team owns say so.
    const teams = target.querySelector('[data-testid="domain-teams"]') as HTMLElement;
    expect(hrefs(teams, 'a')).toEqual(['#/fleet/owners/team%3Apay', '#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team%3Apay&businessDomain=commerce', '#/fleet?groupBy=domain&showing=all&fold=services&ownership=unidentified&businessDomain=commerce']);
    expect(teams.textContent).toContain('No identified owner');
    done();
  });
});

describe('FleetOverview — domain breakdown', () => {
  it('breaks services down by domain with a neutral No domain row', async () => {
    overviewFn.mockResolvedValue({
      meta: { ...meta, sourceCounts: { total: 1, available: 1 } },
      summary: {
        services: 5, revisions: 5, targets: 4, servicesNeedingAttention: 0,
        byScope: [{ scope: 'prod', targets: 4, nonCompliant: 1, unknown: 0, stale: 0 }, { scope: 'dev', targets: 0, nonCompliant: 0, unknown: 0, stale: 0 }], scopes: 2,
        byDomain: [
          { domain: 'commerce', services: 3, targets: 4, nonCompliant: 1, failingHealth: 2, unknown: 0, stale: 0, notDeployed: 1, withGaps: 2, unowned: 1, ownerUnknown: 1 },
          { domain: '', domainUnknown: true, services: 1, targets: 0, nonCompliant: 0, unknown: 0, stale: 0, unowned: 0 },
          { domain: '', services: 2, targets: 0, nonCompliant: 0, unknown: 0, stale: 0, unowned: 2 },
        ],
        domains: 1,
      },
      attention: empty, recentEvidence: empty, entryPoints: [],
    });
    const { target, done } = mountView(FleetOverview, { params: { more: '1' } });
    // The domain table is the fine search behind the table view.
    await vi.waitFor(() => expect(target.querySelector('[data-testid="overview-table"] button')).toBeTruthy());
    (target.querySelector('[data-testid="overview-table"] button') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="overview-by-domain"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="overview-by-scope"] thead th')?.textContent).toBe('Scope');
    const table = target.querySelector('[data-testid="overview-by-domain"]') as HTMLElement;
    // Target counts sit under a Targets group; Services and No owner count services.
    const [groups, units] = Array.from(table.querySelectorAll('thead tr'));
    expect(Array.from(groups.querySelectorAll('th')).map((th) => [th.textContent, th.getAttribute('scope'), th.getAttribute('colspan')]))
      .toEqual([['Domain', 'col', null], ['Services', 'col', null], ['Targets', 'colgroup', '5'], ['No owner', 'col', null]]);
    expect(Array.from(units.querySelectorAll('th')).map((th) => th.textContent))
      .toEqual(['Targets', 'Not compliant', 'Failing', 'Unknown', 'Stale']);
    expect(table.querySelector('colgroup')?.innerHTML).not.toMatch(/width: \d+%/);
    // Eight columns take the 56rem card threshold, never the 80ch + 23rem one that is wider
    // than the overview's capped content column, so the table form shows on a desktop.
    const frame = table.closest('.data-scroll');
    expect(frame?.classList.contains('cq-cards')).toBe(true);
    expect(frame?.classList.contains('cq-cards-xl')).toBe(false);
    expect(table.querySelectorAll('colgroup col')).toHaveLength(8);
    // The narrow form reads each cell's group and unit from its data-label.
    expect(Array.from(table.querySelectorAll('tbody tr:first-child td')).map((td) => td.getAttribute('data-label'))).toEqual([
      'Services', 'Targets: all', 'Targets: not compliant', 'Targets: failing', 'Targets: unknown', 'Targets: stale', 'Services: no owner',
    ]);
    // A non-zero count opens the list it counts, scoped to the domain.
    const cellLinks = Array.from(table.querySelectorAll('tbody tr:first-child td a')).map((a) => a.getAttribute('href'));
    expect(cellLinks).toEqual([
      '#/fleet?groupBy=domain&showing=all&fold=services&businessDomain=commerce',
      '#/fleet/attention?category=non-compliant&businessDomain=commerce',
      '#/fleet/attention?category=health&businessDomain=commerce',
      '#/fleet?groupBy=domain&showing=all&fold=services&ownership=unowned&businessDomain=commerce',
    ]);
    const rows = table.querySelectorAll('tbody tr');
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('#/fleet/domains/commerce');
    const unknown = rows[1] as HTMLElement;
    expect(unknown.textContent).toContain('Domain unknown');
    expect(unknown.querySelector('a')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&businessDomain=%28unknown%29');
    const none = rows[2] as HTMLElement;
    expect(none.textContent).toContain('No domain');
    expect(none.querySelector('a')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&businessDomain=%28none%29');
    expect(none.innerHTML).not.toMatch(/tone-ok|ov-ok/);
    expect(hrefs(target, 'a')).toContain('#/fleet?groupBy=domain');
    done();
  });
});

describe('owner and domain pages: health, knowledge and the facts line', () => {
  const summary = {
    services: 6, revisions: 6, targets: 4, invalidRevisions: 0, compliance: { compliant: 2, staleCompliant: 1 }, links: {}, evidence: {}, findings: {},
    health: { available: 2, unavailable: 1, unknown: 1, notObserved: 0 },
    knowledge: { services: 6, described: 2, withGaps: 3, unknown: 1, gaps: { noSummary: 2, noDomain: 0, noInterfaceDocs: 1, noReadiness: 0, notDeployed: 1, unverifiedCapability: 0 } },
    notDeployed: 1, placementUnknown: 1, readiness: { passing: 3, belowThreshold: 1, expired: 0, notDeclared: 2 }, unresolvedDependencies: 2, undeclaredDependencies: 1,
  };
  const previews = { services: empty, owners: empty, deployments: empty, revisions: empty, attention: empty };

  it('the domain page draws health and knowledge and links each gap to its scoped list', async () => {
    detailFn.mockResolvedValue({ meta, entity: { kind: 'domain', key: 'commerce', label: 'commerce', href: '/fleet/domains/commerce' }, domain: { summary, ownership: {}, ...previews } });
    entitiesFn.mockResolvedValue(listResp([], { aggregate: { services: 6, serviceCompliance: {} } }));
    const { target, done } = mountView(FleetEntityView, { kind: 'domain', entityKey: 'commerce' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="scope-health"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="scope-health"]')?.textContent).toContain('Failing');
    expect(target.querySelector('[data-testid="scope-knowledge"]')?.textContent).toContain('With gaps');
    const gaps = hrefs(target, '[data-testid="scope-gaps"] a');
    expect(gaps).toEqual(['#/fleet?groupBy=domain&showing=all&fold=services&gap=no-summary&businessDomain=commerce', '#/fleet?groupBy=domain&showing=all&fold=services&gap=no-interface-docs&businessDomain=commerce', '#/fleet?groupBy=domain&showing=all&fold=services&gap=not-deployed&businessDomain=commerce']);
    const facts = target.querySelector('[data-testid="scope-facts"]') as HTMLElement;
    expect(facts.textContent?.replace(/\s+/g, ' ').trim()).toBe(
      '1 runs nowhere · placement unknown for 1 · readiness 3 passing, 1 below, 0 expired, 2 not declared · 2 unresolved and 1 undeclared dependencies');
    expect(hrefs(facts, 'a')).toEqual(['#/fleet?groupBy=domain&showing=all&fold=services&gap=not-deployed&businessDomain=commerce']);
    // A server that sends no relations leaves them unknown, never empty.
    expect(target.querySelector('[data-testid="domain-relations"]')?.textContent).toContain('so it is unknown');
    expect(target.querySelector('[data-testid="domain-teams"]')?.textContent).toContain('so they are unknown');
    done();
  });

  it('the owner page scopes the same links to the owner key and never says runs nowhere for unknown placement', async () => {
    const s = { ...summary, notDeployed: 0, knowledge: { ...summary.knowledge, gaps: { ...summary.knowledge.gaps, notDeployed: 0 } } };
    detailFn.mockResolvedValue({ meta, entity: { kind: 'owner', key: 'team:pay', label: 'pay', href: '/fleet/owners/team:pay' }, owner: { summary: s, ...previews } });
    entitiesFn.mockResolvedValue(listResp([], { aggregate: { services: 6, serviceCompliance: {} } }));
    const { target, done } = mountView(FleetEntityView, { kind: 'owner', entityKey: 'team:pay' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="scope-facts"]')).toBeTruthy());
    const facts = target.querySelector('[data-testid="scope-facts"]') as HTMLElement;
    expect(facts.textContent).toContain('0 run nowhere');
    expect(facts.textContent).toContain('placement unknown for 1');
    expect(hrefs(target, '[data-testid="scope-gaps"] a')[0]).toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team%3Apay&gap=no-summary');
    expect(hrefs(facts, 'a')).toEqual([]);
    done();
  });
});
