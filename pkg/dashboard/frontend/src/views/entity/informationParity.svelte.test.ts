/**
 * Information-parity regression gate.
 *
 * The migration from the old service-detail page to the Product entity model lost
 * substantial inspectable detail once already: counts replaced content, and the
 * revision page could answer "3 Interfaces" and nothing more. These tests exist so
 * that regression cannot happen silently a second time.
 *
 * They assert SEMANTIC AVAILABILITY, never layout: for a detail payload that carries
 * a fact, the fact must be reachable in the rendered page. They deliberately do not
 * assert element structure, class names or ordering, so a redesign is free to move
 * anything — it is only forbidden to DROP information the backend already sends.
 *
 * Each capability below is annotated with the old surface it replaces, so a reader
 * can trace what the redesign had to keep.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { detailFn, docFn, entitiesFn } = vi.hoisted(() => ({ detailFn: vi.fn(), docFn: vi.fn(), entitiesFn: vi.fn(() => new Promise(() => {})) }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return {
    ...actual,
    api: {
      deliveryAdoptions: () => Promise.resolve({ adoptions: [], asOf: '', completeness: 'unknown', total: 0, offset: 0 }),
      fleetEntityDetail: (...a: unknown[]) => detailFn(...a),
      fleetRevisionDocument: (...a: unknown[]) => docFn(...a),
      fleetEntities: (...a: unknown[]) => entitiesFn(...(a as [])),
    },
  };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const meta = {
  schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 'snap-1',
  asOf: '2026-07-29T10:00:00Z', completeness: 'complete',
  sources: [{ id: 'oci', kind: 'oci', status: 'available' }],
};

const preview = (items: unknown[], extra: Record<string, unknown> = {}) => ({
  total: items.length, count: items.length, truncated: false, items, ...extra,
});

/**
 * A revision detail carrying EVERY declared dimension the Contract Inspector is
 * responsible for. Anything present here must render.
 */
function richRevision(): Record<string, any> {
  return {
    meta,
    entity: {
      kind: 'revision', key: 'domain-a/payments@sha256:abc', label: 'payments 2.1.0',
      href: '/fleet/revisions/domain-a%2Fpayments@sha256:abc', status: 'Compliant',
    },
    status: 'Compliant',
    actions: ['open-graph', 'compare', 'impact'],
    revision: {
      service: { kind: 'service', key: 'domain-a/payments', label: 'payments', href: '/fleet/services/domain-a%2Fpayments' },
      version: '2.1.0',
      pactoVersion: '2.0',
      pactoVersionCurrent: '2.5',
      valid: true,
      identity: {
        digest: 'sha256:abcdef1234567890', resolvedRef: 'ghcr.io/acme/payments@sha256:abcdef1234567890',
        requestedRef: 'ghcr.io/acme/payments:2.1.0', retrievable: true, identityClass: 'exact',
      },
      provenance: { source: 'oci', sources: preview(['oci', 'local']), fetchedAt: '2026-07-29T09:00:00Z' },
      readiness: {
        score: 80, minScore: 70, totalWeight: 100, earnedWeight: 80, partialCredit: 0.5,
        doneCount: 4, partialCount: 1, notDoneCount: 1, deferredCount: 1, expired: false, passing: true,
        checks: preview([{ id: 'runbook', status: 'done', category: 'operability', description: 'Runbook published' }]),
      },
      validation: preview([{ code: 'CONFIG_SCHEMA_LOOSE', severity: 'warning', message: 'configuration schema allows additional properties' }]),
      interfaces: preview([{
        name: 'http', type: 'openapi', ref: 'interfaces/openapi.json', visibility: 'public',
        operationsKnown: true,
        operations: preview([
          { name: 'listPayments', method: 'get', path: '/payments', summary: 'List payments', mutating: false },
          { name: 'createPayment', method: 'post', path: '/payments', summary: 'Create a payment', mutating: true },
        ]),
      }]),
      configurations: preview([{
        name: 'runtime', required: true, schema: 'configuration/schema.json',
        values: preview([{ key: 'timeoutSeconds', value: '30' }, { key: 'region', value: 'eu-west-1' }]),
      }, {
        name: 'shared-limits', required: false, ref: 'oci://acme/limits:1.0.0',
        resolution: {
          resolved: true,
          service: { kind: 'service', key: 'domain-a/limits', label: 'limits', href: '/fleet/services/domain-a%2Flimits' },
        },
        values: preview([]),
      }]),
      policies: preview([
        { name: 'pii-redaction', schema: 'policy/schema.json', target: 'data' },
        {
          name: 'retention', ref: 'oci://acme/policies/retention',
          resolution: { resolved: false, reason: 'no service in this domain publishes that contract' },
        },
      ]),
      capabilities: preview([
        { type: 'health', binding: { type: 'http', interface: 'http', path: '/healthz' } },
        { type: 'metrics' },
      ]),
      workload: 'deployment',
      state: { type: 'stateful', persistenceScope: 'cluster', persistenceDurability: 'durable', dataCriticality: 'high' },
      dependencies: preview([{
        id: 'e1', relation: 'dependency', expected: true, observed: true, provenance: 'declared+observed',
        difference: 'matched',
        from: { kind: 'service', key: 'domain-a/payments', label: 'payments', href: '#' },
        to: { kind: 'service', key: 'domain-b/ledger', label: 'ledger', href: '/fleet/services/domain-b%2Fledger' },
        declaredClaims: preview([{
          sourceRevision: 'domain-a/payments@sha256:abc', required: true, compatibility: '^1.2.0',
          requestedRef: 'ghcr.io/acme/ledger:1.2.0', lockedVersion: '1.2.3', lockedDigest: 'sha256:fedcba9876543210',
        }]),
        observationSources: preview(['otel']),
      }]),
      tools: preview([{ name: 'http_listPayments', method: 'get', path: '/payments', summary: 'List payments', mutating: false }]),
      skills: preview(['refund-workflow.md']),
      docs: preview([{ path: 'docs/operations.md', title: 'operations' }]),
      sbom: {
        format: 'spdx', packages: 42,
        licenses: [{ license: 'MIT', count: 30 }, { license: 'Apache-2.0', count: 9 }, { license: 'unspecified', count: 2 }],
        otherLicensed: 1,
      },
      metadata: preview([{ key: 'tier', value: 'gold' }, { key: 'costCenter', value: 'CC-1234' }]),
      exactTargets: preview([{ kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '/fleet/targets/prod%2Fk8s%2Fpayments' }]),
      inferredTargets: preview([]),
      previous: { kind: 'revision', key: 'domain-a/payments@sha256:old', label: 'payments 2.0.0', href: '/fleet/revisions/x' },
      next: null,
      ownership: { owner: 'team/payments', ref: { kind: 'owner', key: 'team/payments', label: 'team/payments', href: '/fleet/owners/team%2Fpayments' }, conflicts: preview([]) },
      limitations: preview([]),
    },
  };
}

/**
 * mountView resolves once the ENTITY BODY exists, not once the page has any text: the
 * page-level h1 carries the entity key while the request is still in flight, so
 * waiting for the entity's name would resolve against the loading shell.
 */
async function mountView(kind: string, key: string) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(FleetEntityView, { target, props: { kind, entityKey: key, refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.ev-body')).toBeTruthy());
  openAll(target);
  return { target, component };
}

/**
 * A closed section mounts nothing, so the parity checks open every disclosure first,
 * the way a reader looking for the information would. Nested ones appear as their
 * parents open, hence the few passes.
 */
function openAll(target: HTMLElement) {
  for (let pass = 0; pass < 4; pass++) {
    target.querySelectorAll('details:not([open])').forEach((d) => {
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event('toggle'));
    });
    target.querySelectorAll('[data-testid="preview-show-all"][aria-expanded="false"]').forEach((b) => (b as HTMLButtonElement).click());
    flushSync();
  }
}

async function renderRevision() {
  detailFn.mockResolvedValue(richRevision());
  const { target, component } = await mountView('revision', 'domain-a/payments@sha256:abc');
  await vi.waitFor(() => expect(target.textContent).toContain('payments'));
  return { target, component, text: () => target.textContent || '' };
}

describe('revision detail keeps the whole contract inspectable', () => {
  beforeEach(() => detailFn.mockReset());

  it('says the declared pactoVersion is behind this Pacto', async () => {
    const { target, component, text } = await renderRevision();
    expect(text()).toContain('behind 2.5');
    unmount(component); target.remove();
  });

  // The named regression: the page used to reduce the declared surface to four count
  // chips, so "3 Interfaces" WAS the interface experience. A count is not an answer.
  it('renders each declared operation, not a count of interfaces', async () => {
    const { target, component, text } = await renderRevision();
    for (const fragment of ['listPayments', 'createPayment', '/payments', 'List payments']) {
      expect(text()).toContain(fragment);
    }
    // Both HTTP methods survive, so the mutating operation is distinguishable.
    expect(text().toLowerCase()).toContain('post');
    unmount(component); target.remove();
  });

  // Old surface: ConfigSection — schema path plus the effective key/value table.
  it('renders configuration values, not just the scope name', async () => {
    const { target, component, text } = await renderRevision();
    for (const fragment of ['runtime', 'configuration/schema.json', 'timeoutSeconds', '30', 'region', 'eu-west-1']) {
      expect(text()).toContain(fragment);
    }
    unmount(component); target.remove();
  });

  // Old surface: PolicySection — name, local/remote kind, definition, target.
  it('renders each policy with its definition and target', async () => {
    const { target, component, text } = await renderRevision();
    for (const fragment of ['pii-redaction', 'policy/schema.json', 'data', 'retention', 'oci://acme/policies/retention']) {
      expect(text()).toContain(fragment);
    }
    unmount(component); target.remove();
  });

  it('renders each capability with its binding, and says so when there is none', async () => {
    const { target, component, text } = await renderRevision();
    expect(text()).toContain('health');
    expect(text()).toContain('/healthz');
    expect(text()).toContain('metrics');
    expect(text()).toContain('no binding declared');
    unmount(component); target.remove();
  });

  // Old surface: DependenciesSection — the "Depends on" table had Ref, Required,
  // Compatibility and the pacto.lock pin. A list of service names is not that table.
  it('renders what a dependency DECLARES: ref, required, compatibility and pin', async () => {
    const { target, component, text } = await renderRevision();
    expect(text()).toContain('ledger');
    expect(text()).toContain('ghcr.io/acme/ledger:1.2.0');
    expect(text()).toContain('Compatibility');
    expect(text()).toContain('^1.2.0');
    expect(text()).toContain('1.2.3');
    expect(text()).toContain('fedcba98'); // the locked digest, shortened but present
    unmount(component); target.remove();
  });

  // Old surface: SbomSection. The package inventory itself is deliberately not
  // retained, so the summary carries the whole burden: the exact count and the mix.
  it('renders the software inventory summary with exact counts', async () => {
    const { target, component, text } = await renderRevision();
    expect(target.querySelector('[data-testid="revision-sbom"]')).not.toBeNull();
    expect(text()).toContain('SPDX');
    expect(text()).toContain('42');
    expect(text()).toContain('MIT');
    expect(text()).toContain('30 packages');
    expect(text()).toContain('unspecified');
    // The long tail is named rather than dropped from a chart that claims coverage.
    expect(text()).toContain('Less common licenses');
    unmount(component); target.remove();
  });

  // Old surface: OverviewSection metadata card.
  it('renders free-form contract metadata verbatim', async () => {
    const { target, component, text } = await renderRevision();
    for (const fragment of ['tier', 'gold', 'costCenter', 'CC-1234']) {
      expect(text()).toContain(fragment);
    }
    unmount(component); target.remove();
  });

  // Old surface: DocsSection (titles/paths), skills list, ValidationSection.
  it('renders docs, skills, validation findings, readiness checks and provenance', async () => {
    const { target, component, text } = await renderRevision();
    for (const fragment of [
      'docs/operations.md', 'refund-workflow.md', 'configuration schema allows additional properties',
      'runbook', 'Runbook published', 'oci', '2.1.0', 'deployment', 'stateful',
    ]) {
      expect(text()).toContain(fragment);
    }
    unmount(component); target.remove();
  });

  // Old surface: ConfigSection / PolicySection made a remote contract reference
  // NAVIGABLE. The product page rendered the ref as a copyable string and stopped
  // there, which is the loss this asserts against. The destination comes from the
  // backend's own resolution -- the raw ref is never parsed to guess it.
  it('links a resolved contract reference to the referenced service, raw ref intact', async () => {
    const { target, component, text } = await renderRevision();
    expect(text()).toContain('oci://acme/limits:1.0.0'); // the authored ref survives
    const links = Array.from(target.querySelectorAll('a[href]')).map((a) => a.getAttribute('href') || '');
    expect(links.some((h) => h.includes('domain-a%2Flimits'))).toBe(true);
    unmount(component); target.remove();
  });

  it('states an unresolved reference instead of fabricating a destination', async () => {
    const { target, component, text } = await renderRevision();
    expect(text()).toContain('oci://acme/policies/retention');
    expect(text()).toContain('Unresolved');
    expect(text()).toContain('no service in this domain publishes that contract');
    unmount(component); target.remove();
  });

  // Old surface: DocsSection rendered the document BODY as Markdown. The product page
  // listed title and path only, which made the docs unreadable in the product IA.
  it('reads a bundle document on demand and renders it as formatted content', async () => {
    docFn.mockResolvedValue({
      meta,
      revision: { kind: 'revision', key: 'domain-a/payments@sha256:abc', label: 'payments 2.1.0', href: '#' },
      document: { path: 'docs/operations.md', title: 'operations', bytes: 24, content: '# Runbook\n\nRestart the pods.' },
    });
    const { target, component } = await renderRevision();

    const doc = target.querySelector('details.rd-doc') as HTMLDetailsElement;
    expect(doc).toBeTruthy();
    doc.open = true;
    doc.dispatchEvent(new Event('toggle'));

    await vi.waitFor(() => expect(target.querySelector('.markdown-body h1')).toBeTruthy());
    // Formatted content, not raw Markdown source.
    expect(target.querySelector('.markdown-body h1')?.textContent).toBe('Runbook');
    expect(target.textContent).toContain('Restart the pods.');
    // Read by CANONICAL REVISION KEY plus the exact published path -- never by name.
    expect(docFn).toHaveBeenCalledWith('domain-a/payments@sha256:abc', 'docs/operations.md');
    unmount(component); target.remove();
  });

  it('states why a document is unavailable rather than showing an empty reading pane', async () => {
    docFn.mockRejectedValue(new Error('document "docs/operations.md" is unavailable: it exceeds the 524288-byte read bound'));
    const { target, component } = await renderRevision();

    const doc = target.querySelector('details.rd-doc') as HTMLDetailsElement;
    doc.open = true;
    doc.dispatchEvent(new Event('toggle'));

    await vi.waitFor(() => expect(target.querySelector('.rd-error')).toBeTruthy());
    expect(target.querySelector('.rd-error')?.textContent).toContain('exceeds the 524288-byte read bound');
    expect(target.querySelector('.markdown-body')).toBeNull();
    unmount(component); target.remove();
  });

  it('renders the resolved identity and the revision chronology', async () => {
    const { target, component, text } = await renderRevision();
    expect(text()).toContain('sha256:abcdef1234567890');
    expect(text()).toContain('ghcr.io/acme/payments:2.1.0');
    expect(text()).toContain('payments 2.0.0');
    expect(target.querySelector('[data-testid="revision-history-link"]')).not.toBeNull();
    unmount(component); target.remove();
  });
});

/**
 * Schema content and bundle provenance: what the bundle files and the registry say
 * about this revision, including when Pacto could not read or check them.
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
async function renderRevisionWith(patch: (r: Record<string, any>) => void) {
  const d = richRevision();
  patch(d.revision);
  detailFn.mockResolvedValue(d);
  const { target, component } = await mountView('revision', 'domain-a/payments@sha256:abc');
  await vi.waitFor(() => expect(target.textContent).toContain('payments'));
  const text = () => (target.textContent || '').replace(/\s+/g, ' ');
  return { target, text, done: () => { unmount(component); target.remove(); } };
}

describe('revision detail shows schema content and bundle provenance', () => {
  beforeEach(() => detailFn.mockReset());
  const digest = `sha256:${'a1b2c3d4e5f6'.repeat(6)}`;

  it('says why a schema content is unavailable', async () => {
    const { text, done } = await renderRevisionWith((r) => {
      r.policies.items[0].content = { properties: null, total: 0, truncated: false, unavailable: 'policy/schema.json is not valid JSON Schema' };
    });
    expect(text()).toContain('Content unavailable: policy/schema.json is not valid JSON Schema');
    done();
  });

  it("renders a configuration schema's properties", async () => {
    const { text, done } = await renderRevisionWith((r) => {
      r.configurations.items[0].content = { title: 'Runtime settings', properties: [{ key: 'maxConnections', type: 'integer', value: '100' }], total: 1, truncated: false };
    });
    for (const f of ['Runtime settings', 'maxConnections', 'integer', '100']) expect(text()).toContain(f);
    done();
  });

  it('renders a verified bundle signature with its signer and referrers', async () => {
    const { target, text, done } = await renderRevisionWith((r) => {
      r.provenance.bundle = {
        source: 'oci', checkedAt: '2026-11-04T09:00:00Z',
        signature: { status: 'verified', signer: 'ci@acme.dev', issuer: 'https://token.actions.githubusercontent.com', bundles: 1 },
        referrers: preview([
          { artifactType: 'application/vnd.dev.sigstore.bundle.v0.3+json', digest, created: '2026-11-01T10:00:00Z' },
          { artifactType: 'application/vnd.pacto.evidence.record.v1+json', digest },
        ]),
      };
    });
    const sec = target.querySelector('[data-testid="bundle-provenance"]')!;
    expect(text()).toContain('Signed by ci@acme.dev');
    for (const f of ['ci@acme.dev', 'https://token.actions.githubusercontent.com', 'application/vnd.dev.sigstore.bundle.v0.3+json', 'application/vnd.pacto.evidence.record.v1+json', 'a1b2c3d4e5f6', 'Created unknown']) {
      expect(text()).toContain(f);
    }
    expect(sec.querySelector(`[title="${digest}"]`)).toBeTruthy();
    expect(sec.querySelector('.tone-ok')).toBeTruthy();
    done();
  });

  it('renders an unverified signature with its reason in an error tone', async () => {
    const { target, done } = await renderRevisionWith((r) => {
      r.provenance.bundle = { source: 'oci', checkedAt: '2026-11-04T09:00:00Z', signature: { status: 'unverified', signer: 'evil@x.dev', bundles: 1, reason: 'signed by another identity' }, referrers: preview([]) };
    });
    const reason = target.querySelector('[data-testid="bundle-reason"]')!;
    expect(reason.textContent).toContain('signed by another identity');
    expect(reason.className).toContain('tone-err');
    done();
  });

  it('renders an unknown signature with its reason in a neutral tone', async () => {
    const { target, text, done } = await renderRevisionWith((r) => {
      r.provenance.bundle = { source: 'oci', checkedAt: '2026-11-04T09:00:00Z', signature: { status: 'unknown', bundles: 0, reason: 'The registry could not list referrers' }, referrers: preview([]), referrersUnavailable: 'registry unreachable' };
    });
    const reason = target.querySelector('[data-testid="bundle-reason"]')!;
    expect(reason.textContent).toContain('The registry could not list referrers');
    expect(reason.className).toContain('tone-neutral');
    expect(text()).toContain('registry unreachable');
    expect(target.querySelector('[data-testid="bundle-provenance"] .tone-ok')).toBeNull();
    done();
  });

  it('says when no source checked the signature', async () => {
    const { text, done } = await renderRevisionWith((r) => { r.provenance.bundle = null; });
    expect(text()).toContain('Not checked. No source that read this revision checks signatures; Pacto checks them when it reads a revision from a registry. If a registry source could not reach the registry, its limitation is listed on this page.');
    done();
  });
});

/**
 * The service page replaces the old page's fleet-level framing: how much is running,
 * how certain we are about what is running, and what is wrong RIGHT NOW. Its numbers
 * come from backend-authoritative aggregates over complete populations, never from
 * counting a bounded preview, so the aggregates themselves must reach the page.
 */
function richService(): Record<string, any> {
  return {
    meta,
    entity: { kind: 'service', key: 'domain-a/payments', label: 'payments', href: '/fleet/services/domain-a%2Fpayments', status: 'NonCompliant' },
    status: 'NonCompliant',
    actions: ['open-graph', 'compare', 'impact'],
    service: {
      domain: 'domain-a',
      ownership: { owner: 'team/payments', ref: { kind: 'owner', key: 'team/payments', label: 'team/payments', href: '#' }, conflicts: preview([]) },
      summary: {
        revisions: 7, invalidRevisions: 1, revisionsInUse: 2, targets: 5,
        compliance: { compliant: 3, nonCompliant: 1, unknown: 1, invalid: 0, other: 0 },
        links: { exact: 3, inferred: 1, ambiguous: 0, unresolved: 1 },
        findings: { errors: 2, warnings: 1, infos: 0, unknown: 0 },
        evidence: {
          withEvidence: 4, withoutEvidence: 1, stale: 1, quarantined: 0,
          oldest: '2026-07-20T08:00:00Z', newest: '2026-07-29T08:00:00Z',
        },
        declaredDependencies: 2, reconciledMatched: 1, declaredNotObserved: 1,
        observedNotDeclared: 3, unresolvedDeclared: 1,
      },
      revisions: preview([{ kind: 'revision', key: 'domain-a/payments@sha256:abc', label: 'payments 2.1.0', href: '#' }], { total: 7, count: 1, truncated: true }),
      activeRevisions: preview([{ kind: 'revision', key: 'domain-a/payments@sha256:abc', label: 'payments 2.1.0', href: '#' }]),
      deployments: preview([{ kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '#' }]),
      dependencies: preview([{ kind: 'service', key: 'domain-b/ledger', label: 'ledger', href: '#' }]),
      dependents: preview([{ kind: 'service', key: 'domain-c/checkout', label: 'checkout', href: '#' }]),
      referencedBy: preview([{ kind: 'service', key: 'domain-a/billing', label: 'billing', href: '/fleet/services/domain-a%2Fbilling' }]),
      relationships: preview([]),
      findings: preview([{ finding: { code: 'SCHEMA_DRIFT', severity: 'error', message: 'response schema drifted' }, entity: { kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '#' } }]),
      evidence: preview([{ target: { kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '#' }, at: '2026-07-29T08:00:00Z' }]),
      limitations: preview([]),
    },
  };
}

describe('service detail stays an operational dashboard', () => {
  beforeEach(() => detailFn.mockReset());

  it('reports the complete populations, not the size of a bounded preview', async () => {
    detailFn.mockResolvedValue(richService());
    const { target, component } = await mountView('service', 'domain-a/payments');
    await vi.waitFor(() => expect(target.textContent).toContain('payments'));
    const text = target.textContent || '';
    // 7 revisions exist; the preview shows 1. The page must say 7.
    expect(text).toContain('7');
    // Compliance, revision-match certainty, evidence freshness and finding severity
    // are the four distributions the old status pill collapsed into one word.
    for (const fragment of ['Compliant', 'Exact', 'Inferred', 'Unresolved', 'Stale evidence', 'Errors']) {
      expect(text).toContain(fragment);
    }
    // The concrete failure, attributed to the target it affects.
    expect(text).toContain('response schema drifted');
    expect(text).toContain('ledger');
    expect(text).toContain('checkout');
    unmount(component); target.remove();
  });

  // A configuration/policy reference is not a dependency and never enters the graph,
  // so without this section the referenced service cannot see who reaches into it --
  // the reverse of the link the revision page renders forward.
  it('names the services that reference this one, navigably', async () => {
    detailFn.mockResolvedValue(richService());
    const { target, component } = await mountView('service', 'domain-a/payments');
    await vi.waitFor(() => expect(target.textContent).toContain('billing'));
    const links = Array.from(target.querySelectorAll('a[href]')).map((a) => a.getAttribute('href') || '');
    expect(links.some((h) => h.includes('domain-a%2Fbilling'))).toBe(true);
    unmount(component); target.remove();
  });
});

/**
 * A declared service that took over its inferred twin (513-S5) keeps every value the
 * backend sends about where its fields come from: each value, the signer, the proposed
 * range, the replaced workload's image and the counts of what the viewer cannot see.
 */
describe('service detail keeps where each value comes from', () => {
  beforeEach(() => detailFn.mockReset());

  function handedOver(): Record<string, any> {
    const s = richService();
    const at = '2026-07-29T09:00:00Z';
    s.service.fields = preview([
      { field: 'service.owner', value: 'team/payments', provenance: 'declared', source: 'pacto.yaml of payments@2.1.0', asOf: at },
      { field: 'dependencies[ledger].compatibility', value: '^2.3.0', provenance: 'accepted', by: 'ana@acme.example', source: 'pacto.yaml of payments@2.1.0', asOf: at },
      { field: 'service.repository', value: 'acme/payments', provenance: 'attested', source: 'CODEOWNERS' },
      { field: 'interfaces[0].port', value: '8080', provenance: 'inferred', source: 'cluster:manifest k8s:billing/Deployment/payments', asOf: at, completeness: 'complete' },
      { field: 'dependencies[audit].compatibility', value: 'unknown', provenance: 'declared', proposed: '^1.4.0', source: 'cluster:runtime k8s:billing/Deployment/payments', completeness: 'partial' },
    ]);
    s.service.replaces = [{ from: 'k8s:billing%2FDeployment%2Fpayments', to: 'domain-a/payments', link: 'inferred-from', by: 'ana@acme.example', revision: 'payments@2.1.0',
      workload: { source: 'k8s-workloads', namespace: 'billing', kind: 'Deployment', name: 'payments', image: { value: 'ghcr.io/acme/payments:2.1.0', from: 'spec.template.spec.containers[0].image' } } }];
    s.service.replacesTotal = 1;
    s.service.replacesHidden = 2;
    return s;
  }

  it('renders each value, the signer, the proposal, the replaced image and the hidden count', async () => {
    detailFn.mockResolvedValue(handedOver());
    const { target, component } = await mountView('service', 'domain-a/payments');
    await vi.waitFor(() => expect(target.querySelector('[data-testid="field-provenance-fold"]')).toBeTruthy());
    const text = target.textContent || '';
    for (const fragment of ['team/payments', '^2.3.0', 'acme/payments', '8080', 'ana@acme.example', 'Proposed ^1.4.0', 'ghcr.io/acme/payments:2.1.0',
      'Replaces 2 inferred services whose workload you cannot see', 'Declared by ana@acme.example from inferred k8s:billing/Deployment/payments (revision payments@2.1.0)']) {
      expect(text).toContain(fragment);
    }
    unmount(component); target.remove();
  });

  it('keeps contract completeness and the YAML to declare a gap reachable', async () => {
    const s = richService();
    s.service.contractCompleteness = { asOf: meta.asOf, completeness: 'complete', percentComplete: 50, sections: [
      { section: 'summary', state: 'declared', reason: 'pacto.yaml declares it' },
      { section: 'dependencies', state: 'inferred', reason: 'read from runtime calls', declare: 'dependencies:\n  - ref: ledger\n' },
    ] };
    detailFn.mockResolvedValue(s);
    const { target, component } = await mountView('service', 'domain-a/payments');
    await vi.waitFor(() => expect(target.querySelector('[data-testid="field-provenance-fold"]')).toBeTruthy());
    const text = target.textContent || '';
    for (const fragment of ['50% complete', 'Dependency ranges', 'Inferred only: read from runtime calls', 'YAML to declare it', '- ref: ledger']) expect(text).toContain(fragment);
    unmount(component); target.remove();
  });

  it('draws no fold for a service with no field provenance and no replacement', async () => {
    detailFn.mockResolvedValue(richService());
    const { target, component } = await mountView('service', 'domain-a/payments');
    await vi.waitFor(() => expect(target.textContent).toContain('payments'));
    expect(target.querySelector('[data-testid="field-provenance-fold"]')).toBeNull();
    unmount(component); target.remove();
  });
});

/**
 * The owner page replaces the old owner view, whose whole point was posture: an owner
 * opens it to find out whether THEIR estate is behaving. For a while it was four
 * bounded lists and no answer. It must ask the same three questions a service page
 * asks, one scope up, from the backend aggregate over the owner's complete
 * populations — never by counting the capped previews beside it.
 */
function richOwner(): Record<string, any> {
  return {
    meta,
    entity: { kind: 'owner', key: 'team/payments', label: 'team/payments', href: '/fleet/owners/team%2Fpayments' },
    actions: ['attention'],
    owner: {
      summary: {
        services: 4, revisions: 9, invalidRevisions: 1, targets: 6,
        compliance: { compliant: 3, nonCompliant: 2, unknown: 1, invalid: 0, other: 0 },
        links: { exact: 4, inferred: 1, ambiguous: 0, unresolved: 1 },
        findings: { errors: 1, warnings: 2, infos: 0, unknown: 0 },
        evidence: {
          withEvidence: 5, withoutEvidence: 1, stale: 2, quarantined: 0,
          oldest: '2026-07-20T08:00:00Z', newest: '2026-07-29T08:00:00Z',
        },
      },
      services: preview([{ kind: 'service', key: 'domain-a/payments', label: 'payments', href: '#' }], { total: 4, count: 1, truncated: true }),
      revisions: preview([{ kind: 'revision', key: 'domain-a/payments@sha256:abc', label: 'payments 2.1.0', href: '#' }], { total: 9, count: 1, truncated: true }),
      deployments: preview([{ kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '#' }], { total: 6, count: 1, truncated: true }),
      attention: preview([{ severity: 'error', category: 'compliance', entity: { kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '#' }, summary: 'response schema drifted' }]),
    },
  };
}

describe('owner detail answers the posture question', () => {
  beforeEach(() => detailFn.mockReset());

  it('draws compliance, revision-match and freshness from the complete estate', async () => {
    detailFn.mockResolvedValue(richOwner());
    // Service compliance is the posture figure, from the backend's tally over every
    // service the owner key selects; the targets' is in the page's answer line.
    entitiesFn.mockImplementation(() => Promise.resolve({ meta, total: 4, count: 0, limit: 1, offset: 0, entities: [],
      aggregate: { services: 4, serviceCompliance: { compliant: 3, nonCompliant: 1 } } }) as never);
    const { target, component } = await mountView('owner', 'team/payments');
    await vi.waitFor(() => expect(target.querySelector('[data-testid="posture-figure"]')).toBeTruthy());
    const text = target.textContent || '';
    expect(text).toContain('2 running targets break their contract');
    expect(Array.from(target.querySelectorAll('[data-testid="posture-figure"] a.prow-n')).map((a) => a.getAttribute('href')))
      .toEqual(expect.arrayContaining([expect.stringContaining('ownerKey=team%2Fpayments')]));
    // The estate, from the summary: the previews below it show one row each.
    expect(text).toContain('4');
    expect(text).toContain('9');
    expect(text).toContain('6');
    expect(text).toContain('1 invalid');
    // The same three orthogonal questions the service page asks, never collapsed
    // into one owner health score.
    for (const fragment of ['Compliant', 'Exact', 'Stale evidence', 'Errors']) {
      expect(text).toContain(fragment);
    }
    // And every bucket drills into THIS owner's backlog, not the fleet's.
    const drill = Array.from(target.querySelectorAll('a[href*="attention"]'))
      .map((a) => a.getAttribute('href') || '');
    expect(drill.length).toBeGreaterThan(0);
    expect(drill.every((h) => h.includes('ownerKey=team%2Fpayments'))).toBe(true);
    expect(drill.some((h) => h.includes('category=stale'))).toBe(true);
    entitiesFn.mockReset();
    entitiesFn.mockImplementation(() => new Promise(() => {}));
    unmount(component); target.remove();
  });
});

/**
 * The target page replaces ObservedRuntimeSection + SourcesPanel: what a runtime
 * source actually reported, and who reported it. It must never present service-scoped
 * context as target-scoped observation.
 */
function richTarget(): Record<string, any> {
  return {
    meta,
    entity: { kind: 'target', key: 'prod/k8s/payments', label: 'payments', href: '/fleet/targets/prod%2Fk8s%2Fpayments', status: 'NonCompliant', scope: 'prod' },
    status: 'NonCompliant',
    actions: ['open-graph', 'service'],
    target: {
      service: { kind: 'service', key: 'domain-a/payments', label: 'payments', href: '#' },
      revision: { kind: 'revision', key: 'domain-a/payments@sha256:abc', label: 'payments 2.1.0', href: '#' },
      linkState: 'exact', scope: 'prod', kind: 'Deployment', compliance: 'NonCompliant',
      coverage: { required: 10, evaluated: 7 },
      identity: { digest: 'sha256:abcdef1234567890', resolvedRef: 'ghcr.io/acme/payments@sha256:abcdef1234567890', retrievable: true, identityClass: 'exact' },
      findings: preview([{ code: 'SCHEMA_DRIFT', severity: 'error', message: 'response schema drifted' }]),
      observedRuntime: preview([{ key: 'replicas', value: '3' }, { key: 'image', value: 'ghcr.io/acme/payments@sha256:abcdef' }]),
      labels: preview([{ key: 'app.kubernetes.io/name', value: 'payments' }]),
      readiness: null,
      serviceRelationships: preview([]),
      sources: preview(['k8s', 'otel']),
      source: 'k8s',
      evidenceAt: '2026-07-29T08:00:00Z',
      reconciledAt: '2026-07-29T08:05:00Z',
      stale: false,
      ownership: { owner: 'team/payments', ref: { kind: 'owner', key: 'team/payments', label: 'team/payments', href: '#' }, conflicts: preview([]) },
      limitations: preview([]),
    },
  };
}

describe('target detail stays a runtime inspector', () => {
  beforeEach(() => detailFn.mockReset());

  it('renders the observed runtime, the labels, the coverage and every contributing source', async () => {
    detailFn.mockResolvedValue(richTarget());
    const { target, component } = await mountView('target', 'prod/k8s/payments');
    await vi.waitFor(() => expect(target.textContent).toContain('payments'));
    const text = target.textContent || '';
    for (const fragment of [
      'replicas', '3', 'app.kubernetes.io/name', 'response schema drifted',
      'k8s', 'otel', 'Deployment', 'prod',
    ]) {
      expect(text).toContain(fragment);
    }
    // Coverage is the "how much of the contract could we even check" number the old
    // page carried; a compliance verdict without it overstates what was measured.
    expect(text).toContain('7');
    expect(text).toContain('10');
    unmount(component); target.remove();
  });
});

/**
 * The offering page keeps who reports on its requests and how many declared uses
 * did not resolve: an empty consumers list must never read as "nobody".
 */
describe('offering detail keeps its adapters and unresolved uses', () => {
  beforeEach(() => detailFn.mockReset());

  it('renders every adapter fact and the unresolved count', async () => {
    const tally = { requested: 0, provisioning: 0, ready: 2, readyUnsigned: 1, failed: 0, deleting: 0, unknown: 0 };
    detailFn.mockResolvedValue({
      meta,
      entity: { kind: 'offering', key: 'postgresql', label: 'postgresql', href: '/fleet/offerings/postgresql', offering: 'postgresql' },
      actions: [],
      offering: {
        providers: preview([]), consumers: preview([]),
        adapters: { ...preview([{ provider: 'platform-db', producer: 'platform-adapter', verified: false, environments: ['eu-prod'], phases: tally,
          disagrees: 1, provenance: 'observed', lastReportedAt: '2026-07-29T09:00:00Z' }]), conflicting: 1, unattributed: 5 },
        unresolvedUses: { count: 7, reason: 'not digest-pinned', provenance: 'inferred' },
      },
    });
    const { target, component } = await mountView('offering', 'postgresql');
    await vi.waitFor(() => expect(target.textContent).toContain('platform-db'));
    const text = target.textContent || '';
    for (const fragment of ['platform-db', 'platform-adapter', 'unsigned', 'eu-prod', 'disagrees on 1', 'last reported', 'observed',
      '1 request where adapters disagree', '5 requests no adapter reports on', '7 declared uses may name a provider', 'not digest-pinned', 'inferred']) {
      expect(text).toContain(fragment);
    }
    unmount(component); target.remove();
  });
});

/**
 * The inferred service page (509-S1) keeps everything Pacto read from the workload:
 * the image, ports and probes with the path each came from (behind the collapsed
 * fold), the declared services it calls and its sources.
 */
describe('inferred service detail keeps every value it read', () => {
  beforeEach(() => detailFn.mockReset());

  it('renders the image, ports, probes, every path, the calls and the source', async () => {
    detailFn.mockResolvedValue({
      meta,
      entity: { kind: 'service', key: 'k8s:shop%2FDeployment%2Fcart', label: 'k8s:shop/Deployment/cart', declaration: 'inferred', scope: 'shop', secondary: 'Deployment' },
      actions: [],
      service: {
        workload: {
          source: 'k8s-workloads', namespace: 'shop', kind: 'Deployment', name: 'cart',
          image: { value: 'ghcr.io/acme/cart:1.4.2', from: 'spec.template.spec.containers[name=cart].image' },
          ports: [{ port: 8080, name: 'http', protocol: 'TCP', from: 'spec.template.spec.containers[name=cart].ports[0]' }],
          probes: [{ kind: 'liveness', path: '/livez', port: '8080', from: 'spec.template.spec.containers[name=cart].livenessProbe' }],
        },
        calls: preview([{ kind: 'service', key: 'payments', label: 'payments', href: '/fleet/services/payments' }]), callsObserved: true,
        sources: preview([{ kind: 'source', key: 'k8s-workloads', label: 'k8s-workloads' }]),
        limitations: preview([]),
      },
    });
    const { target, component } = await mountView('service', 'k8s:shop%2FDeployment%2Fcart');
    await vi.waitFor(() => expect(target.querySelector('[data-testid="inferred-workload"]')).toBeTruthy());
    const text = target.textContent || '';
    for (const fragment of ['ghcr.io/acme/cart:1.4.2', '8080 http TCP', 'liveness: /livez port 8080', 'payments', 'k8s-workloads',
      'spec.template.spec.containers[name=cart].image', 'spec.template.spec.containers[name=cart].ports[0]', 'spec.template.spec.containers[name=cart].livenessProbe']) {
      expect(text).toContain(fragment);
    }
    unmount(component); target.remove();
  });
});
