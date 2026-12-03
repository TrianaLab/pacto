/**
 * The service page of a golden path (its plugins, the pinned command that creates a
 * service from it, its signature and the publisher check behind it, its requirements and the services
 * created from it) and of a service created from one (its declared origin and the
 * derived creation checklist, where Unknown never reads as done).
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { detailFn, entitiesFn } = vi.hoisted(() => ({ detailFn: vi.fn(), entitiesFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { deliveryAdoptions: () => Promise.resolve({ adoptions: [], asOf: '', completeness: 'unknown', total: 0, offset: 0 }), fleetEntityDetail: (...a: unknown[]) => detailFn(...a), fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const PATH = 'ghcr.io/acme/http-service';
const preview = (items: unknown[], extra: Record<string, unknown> = {}) => ({
  total: items.length, count: items.length, truncated: false, items, ...extra,
});
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const ref = (kind: string, key: string, label?: string, extra: any = {}): any => ({ kind, key, label: label ?? key, href: `/fleet/${kind}s/${encodeURIComponent(key)}`, ...extra });

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function detail(key: string, label: string, service: Record<string, any> = {}, entity: Record<string, any> = {}): any {
  return {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-07T10:00:00Z', completeness: 'complete', sources: [{ id: 'oci', kind: 'oci', status: 'available' }] },
    entity: ref('service', key, label, entity),
    actions: [],
    service: {
      summary: { targets: 0, revisions: 1, declaredDependencies: 0 },
      ownership: { declared: false },
      capabilities: preview([]),
      sources: preview([]),
      deployments: preview([]),
      activeRevisions: preview([]),
      revisions: preview([]),
      dependencies: preview([]),
      unresolvedDependencies: preview([]),
      dependents: preview([]),
      referencedBy: preview([]),
      limitations: preview([]),
      ...service,
    },
  };
}

const CLI = `pacto init <folder> --from oci://${PATH}@sha256:${'a'.repeat(64)} --owner <team>`;
const MCP = `pacto_block_plan with kind golden-path, start golden_path: oci://${PATH}@sha256:${'a'.repeat(64)}, name and owner`;
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const template = (extra: Record<string, any> = {}) => ({
  provenance: 'declared',
  plugins: [
    { name: 'dockerfile', description: 'A Dockerfile for a Go HTTP service' },
    { name: 'github-actions', description: 'A CI workflow', options: { 'go-version': '1.27' } },
  ],
  requirements: preview([{ offering: 'postgresql', consumer: ref('service', PATH, 'http-service'), provider: ref('service', 'ghcr.io/acme/postgresql', 'postgresql'), via: 'dependency', rangeStatus: 'satisfied', compatibility: '^1.0.0' }]),
  unresolvedRequirements: preview([{ ref: 'oci://ghcr.io/acme/http-baseline', reason: 'no service matches it' }]),
  createdServices: preview([ref('service', 'ghcr.io/acme/gift-cards', 'gift-cards')]),
  hiddenCreatedServices: 2,
  signature: { status: 'verified', signer: 'platform@acme.dev', issuer: 'https://accounts.example', bundles: 1 },
  signatureNote: 'The signer was checked against a publisher rule, pin or policy; the golden path\'s own contract never decides who may sign it.',
  instantiate: { ref: `oci://${PATH}@sha256:${'a'.repeat(64)}`, cli: CLI, mcp: MCP },
  ...extra,
});

async function render(d: unknown, props: Record<string, unknown> = {}) {
  detailFn.mockResolvedValue(d);
  entitiesFn.mockResolvedValue({ entities: [], total: 0, truncated: false });
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(FleetEntityView, { target, props: { kind: 'service', entityKey: 'x', refreshTick: 0, ...props } });
  await vi.waitFor(() => expect(target.querySelector('.svc-entity')).toBeTruthy());
  flushSync();
  return { target, done: () => { unmount(component); target.remove(); } };
}

beforeEach(() => { detailFn.mockReset(); entitiesFn.mockReset(); });

describe('ServiceEntity: a golden path', () => {
  it('shows no MCP call for a golden path in a local directory', async () => {
    const local = template({ instantiate: { ref: '/srv/paths/http-service', cli: 'pacto init <name> --from /srv/paths/http-service --owner <team>', mcp: '' } });
    const { target, done } = await render(detail(PATH, 'http-service', { template: local }, { template: true }));
    const create = target.querySelector('[data-testid="golden-path-create"]')!;
    expect(create.textContent).toContain('pacto init <name> --from /srv/paths/http-service');
    expect(create.textContent).not.toContain('MCP');
    expect(create.querySelectorAll('button.copyable-btn').length).toBe(1);
    done();
  });
  it('shows the badge, the plugins, the pinned command, the signature, the requirements and the created services', async () => {
    const { target, done } = await render(detail(PATH, 'http-service', { template: template() }, { template: true, summary: 'An HTTP API on the platform runtime' }));
    const gp = target.querySelector('[data-testid="golden-path"]')!;
    expect(gp).toBeTruthy();
    expect(gp.textContent).toContain('Golden path');
    expect(gp.textContent).toContain('An HTTP API on the platform runtime');
    const plugins = Array.from(gp.querySelectorAll('[data-testid="golden-path-plugins"] li')).map((r) => r.textContent);
    expect(plugins).toHaveLength(2);
    expect(plugins[0]).toContain('dockerfile');
    expect(plugins[1]).toContain('go-version');
    expect(plugins[1]).toContain('1.27');
    const create = gp.querySelector('[data-testid="golden-path-create"]')!;
    expect(create.textContent).toContain(CLI);
    expect(create.textContent).toContain(MCP);
    expect(create.querySelectorAll('button.copyable-btn').length).toBe(2);
    const sig = gp.querySelector('[data-testid="golden-path-signature"]')!;
    expect(sig.textContent).toContain('platform@acme.dev');
    expect(sig.textContent).toContain('checked against a publisher rule, pin or policy');
    const req = gp.querySelector('[data-testid="golden-path-requirements"]')!;
    expect(req.textContent).toContain('postgresql');
    expect(req.textContent).toContain('satisfied');
    expect(req.textContent).toContain('oci://ghcr.io/acme/http-baseline');
    const created = target.querySelector('[data-testid="golden-path-created"]')!;
    expect(created.textContent).toContain('gift-cards');
    expect(created.textContent).toContain('2 services you may not see');
    expect(target.querySelector('[data-testid="golden-path-by-revision"]')).toBeNull();
    expect(Array.from(created.querySelectorAll('a')).map((a) => a.getAttribute('href')))
      .toContain('#/fleet?groupBy=domain&showing=all&fold=services&createdFrom=ghcr.io%2Facme%2Fhttp-service');
    done();
  });

  it('shows the commands expanded and no form while the host cannot create (createService false)', async () => {
    const { target, done } = await render(detail(PATH, 'http-service', { template: template() }, { template: true }));
    const create = target.querySelector('[data-testid="golden-path-create"]')!;
    expect(create.closest('details')).toBeNull();
    expect(target.querySelector('[data-testid="create-form"]')).toBeNull();
    done();
  });

  it('puts the commands under Run it yourself beside the Create service form when the host creates', async () => {
    const { target, done } = await render(detail(PATH, 'http-service', { template: template() }, { template: true }), { createService: true });
    expect(target.querySelector('[data-testid="create-form"]')?.textContent).toContain('http-service');
    expect(target.querySelector('[data-testid="create-requested"]')?.textContent).toContain('postgresql');
    const fold = target.querySelector<HTMLDetailsElement>('[data-testid="create-yourself"]')!;
    expect(fold.open).toBe(false);
    fold.open = true;
    expect(fold.querySelector('[data-testid="golden-path-create"]')?.textContent).toContain(CLI);
    done();
  });

  it('offers no form for a path with no digest-pinned reference, whatever the host', async () => {
    const t = template({ instantiate: undefined, instantiateReason: 'no digest-pinned reference' });
    const { target, done } = await render(detail(PATH, 'http-service', { template: t }, { template: true }), { createService: true });
    expect(target.querySelector('[data-testid="create-form"]')).toBeNull();
    expect(target.querySelector('[data-testid="golden-path-create"]')?.textContent).toContain('no digest-pinned reference');
    done();
  });

  it('says why there is no command when the path has no digest-pinned reference', async () => {
    const t = template({ instantiate: undefined, instantiateReason: 'no digest-pinned reference: publish the golden path to get a copyable command' });
    const { target, done } = await render(detail(PATH, 'http-service', { template: t }, { template: true }));
    const create = target.querySelector('[data-testid="golden-path-create"]')!;
    expect(create.textContent).toContain('no digest-pinned reference: publish the golden path to get a copyable command');
    expect(create.querySelectorAll('button.copyable-btn').length).toBe(0);
    done();
  });

  it('shows the ladder its services follow and the languages it offers only when it names them', async () => {
    let { target, done } = await render(detail(PATH, 'http-service', { template: template({ ladder: 'data', skeletons: [{ id: 'go', name: 'Go', ref: 'skeletons/go' }, { id: 'dotnet', ref: 'skeletons/dotnet' }] }) }, { template: true }));
    const line = target.querySelector('[data-testid="golden-path-ladder"]') as HTMLElement;
    expect(line.textContent).toContain('Ladder');
    expect(line.textContent).toContain('data');
    expect(line.textContent).toContain('Go, dotnet');
    done();
    ({ target, done } = await render(detail(PATH, 'http-service', { template: template() }, { template: true })));
    expect(target.querySelector('[data-testid="golden-path-ladder"]')).toBeNull();
    done();
  });

  it('says the golden path declares no readiness checks only when it declares none', async () => {
    let { target, done } = await render(detail(PATH, 'http-service', { template: template({ noReadiness: true }) }, { template: true }));
    const line = target.querySelector('[data-testid="golden-path-no-readiness"]') as HTMLElement;
    expect(line.textContent).toContain('No readiness checks');
    const btn = line.querySelector('.help-btn') as HTMLButtonElement;
    btn.focus(); flushSync();
    expect((line.querySelector('.prov-tip') as HTMLElement).textContent).toContain('Services created from it start without readiness checks.');
    done();
    ({ target, done } = await render(detail(PATH, 'http-service', { template: template() }, { template: true })));
    expect(target.querySelector('[data-testid="golden-path-no-readiness"]')).toBeNull();
    done();
  });

  it('says Not checked, with no signer note, when no source checks signatures', async () => {
    const { target, done } = await render(detail(PATH, 'http-service', { template: template({ signature: undefined }) }, { template: true }));
    const sig = target.querySelector('[data-testid="golden-path-signature"]')!;
    expect(sig.textContent).toContain('Not checked');
    expect(sig.textContent).not.toContain('checked against a publisher rule, pin or policy');
    done();
  });

  it('counts the requirements on services the viewer may not see', async () => {
    const t = template({ requirements: preview([]), unresolvedRequirements: preview([]), hiddenRequirements: 1 });
    const { target, done } = await render(detail(PATH, 'http-service', { template: t }, { template: true }));
    const req = target.querySelector('[data-testid="golden-path-requirements"]')!;
    expect(req.textContent).toContain('1 requirement on services you may not see.');
    expect(req.textContent).not.toContain('It consumes no offering.');
    done();
  });

  it('says a local folder command copies what the folder holds when it runs', async () => {
    const t = template({ instantiate: { ref: '/paths/http-service', cli: 'pacto init <name> --from /paths/http-service --owner <team>', mcp: 'x' } });
    const { target, done } = await render(detail(PATH, 'http-service', { template: t }, { template: true }));
    const create = target.querySelector('[data-testid="golden-path-create"]')!;
    expect(create.textContent).toContain('names a local folder');
    expect(create.textContent).not.toContain('by digest');
    done();
  });

  it('links no drift row of a golden path to an attention list it never appears in', async () => {
    const summary = { targets: 0, revisions: 1, declaredDependencies: 1, unresolvedDeclared: 1, unsatisfiedRanges: 1 };
    const { target, done } = await render(detail(PATH, 'http-service', { template: template(), summary }, { template: true }));
    const drift = target.querySelector('.se-drift')!;
    expect(drift.textContent).toContain('Unresolved declarations');
    expect(Array.from(drift.querySelectorAll('a')).map((a) => a.getAttribute('href')).filter((h) => h?.includes('attention'))).toEqual([]);
    done();
  });

  it('shows nothing of the sort on an ordinary service', async () => {
    const { target, done } = await render(detail('ghcr.io/acme/payments', 'payments'));
    expect(target.querySelector('[data-testid="golden-path"]')).toBeNull();
    expect(target.querySelector('[data-testid="service-origin"]')).toBeNull();
    expect(target.querySelector('[data-testid="creation-status"]')).toBeNull();
    done();
  });
});

describe('ServiceEntity: a golden path used by several revisions', () => {
  it('counts the services per revision they came from', async () => {
    const byRevision = [{ version: '1.2.0', services: 12 }, { version: '1.3.0', services: 3 }];
    const { target, done } = await render(detail(PATH, 'http-service', { template: template({ byRevision }) }, { template: true }));
    expect(target.querySelector('[data-testid="golden-path-by-revision"]')?.textContent).toBe('12 on 1.2.0, 3 on 1.3.0');
    done();
  });
});

describe('ServiceEntity: a service created from a golden path', () => {
  const origin = {
    ref: `oci://${PATH}:1.0.0`, digest: `sha256:${'b'.repeat(64)}`, provenance: 'declared',
    goldenPath: ref('service', PATH, 'http-service'), revision: ref('revision', `${PATH}@sha256:${'c'.repeat(64)}`, 'http-service 1.0.0'),
  };
  const creation = [
    { step: 'signature', status: 'unknown', detail: 'the golden path is unsigned' },
    { step: 'contract', status: 'done', detail: 'service.origin names the golden path' },
    { step: 'published', status: 'done', detail: 'read from a registry' },
    { step: 'deployed', status: 'unknown', detail: 'no operational target observed' },
    { step: 'provisioning', status: 'not-applicable', detail: 'consumes no offering' },
  ];

  it('shows the declared origin with a link to the golden path and the creation checklist', async () => {
    const { target, done } = await render(detail('ghcr.io/acme/gift-cards', 'gift-cards', { origin, creation }));
    const o = target.querySelector('[data-testid="service-origin"]')!;
    expect(o.textContent).toContain('Created from');
    expect(o.textContent).toContain('declared');
    expect(o.querySelector('a.entity-link')?.getAttribute('href')).toBe('#/fleet/services/ghcr.io%2Facme%2Fhttp-service');
    const rows = Array.from(target.querySelectorAll('[data-testid="creation-status"] li'));
    expect(rows.map((r) => r.getAttribute('data-step'))).toEqual(['signature', 'contract', 'published', 'deployed', 'provisioning']);
    const deployed = rows[3];
    expect(deployed.textContent).toContain('Deployed');
    expect(deployed.textContent).toContain('Unknown');
    expect(deployed.textContent).toContain('no operational target observed');
    // Unknown is styled as the Unknown knowledge state, never as done.
    expect(deployed.querySelector('.tag')?.className).not.toContain('tone-ok');
    expect(rows[1].querySelector('.tag')?.className).toContain('tone-ok');
    done();
  });

  it('marks a service behind its golden path discreetly, with the upgrade in the tooltip', async () => {
    const behind = { ...origin, behind: { version: '1.0.0', newest: '1.1.0', upgrade: 'pacto block plan golden-path/gift-cards --start upgrade-origin:ghcr.io/acme/http-service:1.1.0 --dir <checkout of gift-cards>' } };
    const { target, done } = await render(detail('ghcr.io/acme/gift-cards', 'gift-cards', { origin: behind }));
    const mark = target.querySelector('[data-testid="service-origin-behind"]')!;
    expect(mark.textContent).toBe('Behind its golden path (1.1.0 available)');
    expect(mark.getAttribute('title')).toContain('pacto block plan golden-path/gift-cards --start upgrade-origin:');
    done();
    const current = await render(detail('ghcr.io/acme/gift-cards', 'gift-cards', { origin }));
    expect(current.target.querySelector('[data-testid="service-origin-behind"]')).toBeNull();
    current.done();
  });

  it('gives the reason when the origin does not resolve', async () => {
    const unresolved = { ref: 'oci://ghcr.io/acme/gone:1.0.0', digest: `sha256:${'d'.repeat(64)}`, provenance: 'declared', reason: 'no golden path revision has this digest' };
    const { target, done } = await render(detail('ghcr.io/acme/gift-cards', 'gift-cards', { origin: unresolved }));
    const o = target.querySelector('[data-testid="service-origin"]')!;
    expect(o.textContent).toContain('oci://ghcr.io/acme/gone:1.0.0');
    expect(o.textContent).toContain('no golden path revision has this digest');
    expect(o.querySelector('a.entity-link')).toBeNull();
    done();
  });
});
