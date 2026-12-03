/**
 * The platform-offering page: one card per provider with its owner, versions,
 * interfaces, configuration and the consume snippet, then the services that consume it.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { detailFn, versionsFn, auditFn } = vi.hoisted(() => ({ detailFn: vi.fn(), versionsFn: vi.fn(), auditFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { fleetEntityDetail: (...a: unknown[]) => detailFn(...a), fleetVersions: (...a: unknown[]) => versionsFn(...a), audit: (...a: unknown[]) => auditFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const preview = (items: unknown[], extra: Record<string, unknown> = {}) => ({ total: items.length, count: items.length, truncated: false, items, ...extra });
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const ref = (kind: string, key: string, label?: string, extra: any = {}): any => ({ kind, key, label: label ?? key, href: `/fleet/${kind}s/${encodeURIComponent(key)}`, ...extra });
const YAML = 'configurations:\n  - name: platform-app-config\n    ref: oci://ghcr.io/acme/platform-app-config\n    required: true\n';

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function provider(name: string, extra: Record<string, any> = {}) {
  const svc = ref('service', `ghcr.io/acme/${name}`, name);
  const r1 = ref('revision', `${svc.key}@sha256:1`, `${name} 1.0.0`);
  const r2 = ref('revision', `${svc.key}@sha256:2`, `${name} 1.0.1`);
  return {
    service: svc,
    ownership: { declared: true, owner: 'team:platform', ref: ref('owner', 'team:platform') },
    summary: `Shared settings from ${name}.`,
    currentRevision: r2,
    versions: { ...preview([{ revision: r2, version: '1.0.1', inUse: true }, { revision: r1, version: '1.0.0', inUse: false }]), completeness: 'fleet', note: 'Versions come from the fleet.' },
    interfaces: { ...preview([{ name: 'api', type: 'http' }]), deprecated: 0, pastSunset: 0 },
    configurations: preview([]),
    policies: preview([]),
    consume: { ref: `oci://${svc.key}`, dependency: false, configuration: true, policy: false, yaml: YAML },
    ...extra,
  };
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function detail(offering: Record<string, any>): any {
  return {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-04T10:00:00Z', completeness: 'complete', sources: [] },
    entity: ref('offering', 'shared-config', 'shared-config', { href: '/fleet/offerings/shared-config', offering: 'shared-config' }),
    actions: [],
    offering: { providers: preview([]), consumers: preview([]), ...offering },
  };
}

async function render(d: unknown) {
  detailFn.mockResolvedValue(d);
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(FleetEntityView, { target, props: { kind: 'offering', entityKey: 'shared-config', refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.offering-entity')).toBeTruthy());
  flushSync();
  return { target, done: () => { unmount(component); target.remove(); } };
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

beforeEach(() => { detailFn.mockReset(); versionsFn.mockReset(); });

describe('offering page', () => {
  it('renders a card per provider with its owner, summary, versions and interfaces', async () => {
    const { target, done } = await render(detail({ providers: preview([provider('platform-app-config'), provider('platform-worker-config')]) }));
    const cards = target.querySelectorAll('[data-testid="offering-provider"]');
    expect(cards.length).toBe(2);
    const c = cards[0] as HTMLElement;
    expect(text(c)).toContain('platform-app-config');
    expect(text(c)).toContain('Shared settings from platform-app-config.');
    expect(text(c)).toContain('in use');
    expect(text(c)).toContain('api');
    expect(c.querySelectorAll('.ov-chips li').length).toBe(2);
    expect(text(c)).not.toContain('in use: not shown');
    expect(target.querySelector('h1')?.textContent).toContain('shared-config');
    done();
  });

  it('marks a provider owner that comes from a running target', async () => {
    const p = provider('platform-app-config', { ownership: { declared: true, owner: 'team:platform', ref: ref('owner', 'team:platform'), provenance: 'declared-via-target' } });
    const { target, done } = await render(detail({ providers: preview([p, provider('platform-worker-config')]) }));
    const cards = target.querySelectorAll('[data-testid="offering-provider"]');
    expect(cards[0].querySelector('[data-testid="owner-provenance"] button')?.getAttribute('aria-label')).toBe('About owner provenance');
    expect(cards[1].querySelector('[data-testid="owner-provenance"]')).toBeNull();
    done();
  });

  it('marks deprecated and past-sunset versions, says nothing of use it cannot see and counts the rest', async () => {
    const svc = ref('service', 'ghcr.io/acme/postgresql', 'postgresql');
    const v = (version: string, extra: Record<string, unknown> = {}) => ({ revision: ref('revision', `${svc.key}@sha256:${version}`, `postgresql ${version}`), version, ...extra });
    const versions = { ...preview([
      v('16.1.0'), v('16.0.0', { lifecycle: { deprecated: '2026-01-01', sunset: '2999-01-01' } }), v('15.0.0', { lifecycle: { deprecated: '2025-01-01', sunset: '2025-06-01' }, sunsetReached: true }),
    ], { total: 5, count: 3, truncated: true }), completeness: 'fleet', note: '' };
    const { target, done } = await render(detail({ providers: preview([provider('postgresql', { service: svc, versions })]) }));
    const chips = Array.from(target.querySelectorAll('.ov-chips li')) as HTMLElement[];
    expect(chips.map(text)).toEqual(['16.1.0', '16.0.0 Deprecated', '15.0.0 Past sunset', '+2 more']);
    expect(text(target.querySelector('[data-testid="offering-provider"]'))).toContain('in use: not shown');
    done();
  });

  it('copies the exact snippet YAML and captions it', async () => {
    const { target, done } = await render(detail({ providers: preview([provider('platform-app-config')]) }));
    const c = target.querySelector('[data-testid="consume"]') as HTMLElement;
    expect(c.querySelector('pre.consume-snippet code')?.textContent).toBe(YAML);
    // It scrolls sideways, so a keyboard reader can focus it.
    expect(c.querySelector('pre.consume-snippet')?.getAttribute('tabindex')).toBe('0');
    expect(text(c)).toContain('Add this to your contract to consume shared-config from platform-app-config.');
    const btn = c.querySelector('button') as HTMLButtonElement;
    expect(btn.getAttribute('aria-label')).toMatch(/^Copy consume snippet: /);
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    btn.click();
    expect(writeText).toHaveBeenCalledWith(YAML);
    done();
  });

  it('Expose the UI swaps in the composite and shows the URL, the slots and their labels (26e)', async () => {
    const composite = YAML + '  - name: secrets-store-ui-route\n';
    const labels = { 'app.kubernetes.io/managed-by': 'pacto', 'pacto.trianalab.io/block': 'http-route' };
    const exposeUI = { configuration: 'secrets-store', url: 'https://<host>', yaml: composite, slots: [
      { slot: 'login', offering: 'oidc-auth', configuration: 'secrets-store-ui-login', adds: 'The login.', labels },
      { slot: 'route', offering: 'http-route', configuration: 'secrets-store-ui-route', ref: 'oci://r', adds: 'Routes through the Gateway API', labels },
    ] };
    const base = provider('secrets-store');
    const { target, done } = await render(detail({ providers: preview([provider('secrets-store', { consume: { ...base.consume, exposeUI } })]) }));
    const c = target.querySelector('[data-testid="consume"]') as HTMLElement;
    const box = c.querySelector('[data-testid="expose-ui"]') as HTMLInputElement;
    // Off by default: the UI stays inside the cluster and the snippet is the plain one.
    expect(box.checked).toBe(false);
    expect(c.querySelector('[data-testid="expose-ui-preview"]')).toBeNull();
    expect(c.querySelector('pre.consume-snippet code')?.textContent).toBe(YAML);
    box.click();
    flushSync();
    expect(c.querySelector('pre.consume-snippet code')?.textContent).toBe(composite);
    const preview_ = c.querySelector('[data-testid="expose-ui-preview"]') as HTMLElement;
    expect(text(preview_)).toContain('The team gets https://<host>.');
    const slots = Array.from(c.querySelectorAll('[data-testid="expose-ui-slot"]')) as HTMLElement[];
    expect(text(slots[0])).toContain('login oidc-auth as secrets-store-ui-login: The login. (no provider of oidc-auth on the platform: name one)');
    expect(text(slots[1])).toContain('route http-route as secrets-store-ui-route: Routes through the Gateway API');
    expect(text(slots[1])).not.toContain('no provider');
    expect(slots[1].querySelector('button')?.getAttribute('aria-label')).toBe('Labels of the route slot');
    done();
  });

  it('says how to get a snippet when the provider has no registry reference', async () => {
    const { target, done } = await render(detail({ providers: preview([provider('local-only', { consume: undefined })]) }));
    const c = target.querySelector('[data-testid="consume"]') as HTMLElement;
    expect(text(c)).toBe('Publish this provider to a registry to get a snippet.');
    expect(c.querySelector('pre')).toBeNull();
    done();
  });

  it('lists consumers with how they consume and their range status', async () => {
    const pa = provider('platform-app-config').service;
    const use = (consumer: string, via: string, rangeStatus?: string) => ({ offering: 'shared-config', consumer: ref('service', consumer), provider: pa, via, rangeStatus });
    const { target, done } = await render(detail({ consumers: preview([
      use('payments', 'dependency', 'satisfied'), use('orders', 'dependency', 'unsatisfied'), use('fraud', 'dependency', 'unknown'), use('cart', 'configuration_reference'),
    ]) }));
    const rows = Array.from(target.querySelectorAll('[data-testid="offering-consumer"]')) as HTMLElement[];
    expect(rows.length).toBe(4);
    expect(text(rows[0])).toContain('dependency');
    expect(rows[0].querySelector('.tone-ok')?.textContent).toBe('satisfied');
    expect(rows[1].querySelector('.tone-warn')?.textContent).toBe('unsatisfied');
    expect(rows[2].querySelector('.tone-neutral:last-of-type')?.textContent).toBe('unknown');
    expect(text(rows[3])).toContain('configuration');
    done();
  });

  it('says how many providers a truncated list leaves out', async () => {
    const { target, done } = await render(detail({ providers: preview([provider('a')], { total: 30, count: 1, truncated: true }) }));
    expect(text(target)).toContain('+29 more providers');
    expect(target.querySelector('a[href="#/fleet?groupBy=domain&showing=all&fold=services&offering=shared-config"]')).toBeTruthy();
    done();
  });

  it('says what Pacto validates and shows, and links the guide', async () => {
    const { target, done } = await render(detail({}));
    expect(text(target)).toContain("Pacto validates what consumers request and shows what providers report. Provisioning runs in your platform's tools.");
    expect(target.querySelector('.oe-foot a')?.getAttribute('href')).toBe('https://pacto.run/latest/provision-infrastructure/');
    expect(target.querySelector('[data-testid="hidden-consumers"]')).toBeNull();
    expect(text(target)).toContain('No service has a resolved declaration that consumes this offering. References that are not digest-pinned or locked cannot be resolved and are not counted.');
    done();
  });

  it('marks an observed membership and the provider lifecycle', async () => {
    const { target, done } = await render(detail({ providers: preview([
      provider('a', { offeringProvenance: 'observed', lifecycle: { deprecated: '2026-01-01', sunset: '2999-01-01' } }),
      provider('b', { offeringProvenance: 'declared' }),
    ]) }));
    const [a, b] = Array.from(target.querySelectorAll('[data-testid="offering-provider"] .oe-head')) as HTMLElement[];
    expect(text(a)).toContain('observed');
    expect(text(a)).toContain('Its targets report this offering. Its contract declares none.');
    expect(text(a)).toContain('Deprecated');
    expect(text(b)).not.toContain('observed');
    done();
  });

  it('checks a range against the server and shows the latest compatible version', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const p = provider('postgresql');
      const [r2, r1] = (p.versions.items as Array<{ revision: unknown }>).map((v) => v.revision);
      versionsFn.mockResolvedValue({ providers: [{ provider: p.service, versions: { ...preview([
        { revision: r2, version: '1.0.1', inUse: true, rangeStatus: 'unsatisfied' }, { revision: r1, version: '1.0.0', inUse: false, rangeStatus: 'satisfied' },
      ]), latestCompatible: r1, range: '~1.0.0', completeness: 'fleet', note: 'Versions come from the contract revisions this snapshot holds.' } }] });
      const { target, done } = await render(detail({ providers: preview([p]) }));
      const input = target.querySelector('input[type="text"]') as HTMLInputElement;
      expect(input.closest('label')?.textContent).toContain('Versions satisfying');
      input.value = '~1.0.0';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.value = ' ~1.0.0 ';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      expect(versionsFn).toHaveBeenCalledTimes(1);
      expect(versionsFn).toHaveBeenCalledWith({ offering: 'shared-config', provider: p.service.key, range: '~1.0.0' });
      flushSync();
      const chips = Array.from(target.querySelectorAll('.ov-chips li')) as HTMLElement[];
      expect(chips.map(text)).toEqual(['1.0.1 in use unsatisfied', '1.0.0 satisfied']);
      expect(text(target.querySelector('.ov'))).toContain('Latest compatible 1.0.0');
      expect(text(target.querySelector('.ov'))).toContain('Versions come from the contract revisions this snapshot holds.');

      versionsFn.mockResolvedValue({ providers: [{ provider: p.service, versions: { ...preview([]), completeness: 'fleet', note: '' } }] });
      input.value = '^9.0.0';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      flushSync();
      expect(text(target.querySelector('.ov'))).toContain('No version satisfies ^9.0.0');

      versionsFn.mockRejectedValue(new Error('invalid query: range "nope": not a semver range'));
      input.value = 'nope';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      flushSync();
      expect(target.querySelector('[role="alert"]')?.textContent).toBe('invalid query: range "nope": not a semver range');

      versionsFn.mockRejectedValue({});
      input.value = 'x';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      flushSync();
      expect(target.querySelector('[role="alert"]')?.textContent).toBe('The range could not be checked.');

      input.value = '';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      flushSync();
      expect(target.querySelector('[role="alert"]')).toBeNull();
      expect(target.querySelectorAll('.ov-chips li').length).toBe(2);
      expect(text(target.querySelector('.ov'))).not.toContain('Latest compatible');
      done();
    } finally {
      vi.useRealTimers();
    }
  });

  it('drops an answer a newer range replaced', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      let resolveFirst: (v: unknown) => void = () => {};
      versionsFn.mockImplementationOnce(() => new Promise((r) => { resolveFirst = r; }));
      const { target, done } = await render(detail({ providers: preview([provider('a')]) }));
      const input = target.querySelector('input[type="text"]') as HTMLInputElement;
      input.value = '^1.0.0';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      input.value = '';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      resolveFirst({ providers: [] });
      await vi.advanceTimersByTimeAsync(0);
      flushSync();
      expect(text(target.querySelector('.ov'))).not.toContain('Latest compatible');
      done();
    } finally {
      vi.useRealTimers();
    }
  });

  it('shows a provisioning badge per environment with the detail in its title, and the provider lifecycle', async () => {
    const pa = provider('postgresql').service;
    const rev = ref('revision', 'ghcr.io/acme/catalog@sha256:3', 'catalog 1.3.0');
    const use = (consumer: string, provisioning: unknown[], extra: Record<string, unknown> = {}) => ({ offering: 'shared-config', consumer: ref('service', consumer), provider: pa, via: 'configuration_reference', provisioning, ...extra });
    const { target, done } = await render(detail({ consumers: preview([
      use('catalog', [
        { environment: 'production', phase: 'Ready', reportedPhase: 'Ready', provenance: 'observed', verified: true, producer: 'platform-adapter', source: 'evidence', sourceKind: 'evidence-http', provider: 'postgresql', externalRef: 'db-catalog-production-' + 'x'.repeat(200), asOf: '2026-11-04T09:00:00Z', revision: rev },
        { environment: 'staging', phase: 'Unknown', provenance: 'observed', verified: false, conflict: ['Failed', 'Ready'] },
      ], { providerLifecycle: { deprecated: '2026-01-01', sunset: '2999-01-01' } }),
      use('orders', [{ phase: 'Unknown', provenance: 'observed', verified: false, reason: 'no provider has reported provisioning for this use' }]),
    ]) }));
    const [catalog, orders] = Array.from(target.querySelectorAll('[data-testid="offering-consumer"]')) as HTMLElement[];
    const badges = Array.from(catalog.querySelectorAll('[data-testid="provisioning-badge"] .tag')) as HTMLElement[];
    expect(badges.map((b) => b.textContent)).toEqual(['production: Ready', 'staging: Unknown']);
    expect(badges[0].classList.contains('tone-ok')).toBe(true);
    expect(badges[1].classList.contains('tone-neutral')).toBe(true);
    const title = badges[0].getAttribute('title') ?? '';
    expect(title).toMatch(/^Ready \(reported by platform-adapter through evidence, /);
    expect(title).toContain('External reference: db-catalog-production-');
    expect(title).toContain('Source: evidence-http');
    expect(title).toContain('Consumer revision: catalog 1.3.0');
    expect(badges[1].getAttribute('title')).toBe('Unknown: reporters disagree (Failed, Ready)');
    expect(text(catalog)).toContain('Deprecated');
    expect(text(orders.querySelector('[data-testid="provisioning-badge"] .tag'))).toBe('Unknown');
    expect(orders.querySelector('[data-testid="provisioning-badge"] .tag')?.getAttribute('title')).toBe('Unknown: no provider has reported provisioning for this use');
    done();
  });

  it('opens a request from the URL: who asked, what it chose, where it runs and its Audit log', async () => {
    const pa = provider('postgresql').service;
    const reported = (environment: string) => ({ environment, phase: 'Ready', reportedPhase: 'Ready', provenance: 'observed', verified: true, asOf: '2026-11-04T09:00:00Z' });
    const d = detail({ consumers: preview([
      { offering: 'shared-config', consumer: ref('service', 'refunds-worker'), provider: pa, via: 'dependency' },
      { offering: 'shared-config', consumer: ref('service', 'refunds-worker'), provider: pa, via: 'configuration_reference', provisioning: [reported('dev'), reported('staging')] },
    ]) });
    detailFn.mockImplementation((kind: string) => Promise.resolve(kind === 'service'
      ? { service: { consumedOfferings: preview([{ offering: 'shared-config', requested: [{ entry: 'db', values: preview([{ key: 'size', value: 'small' }]) }] }]) } }
      : d));
    auditFn.mockResolvedValue({ completeness: 'complete', events: [{ digest: 'sha256:q', action: 'requested', actor: 'agent:refunds-agent on behalf of alice@acme.io', object: 'refunds-worker', registry: 'r', repository: 'refunds-worker', kind: 'k', verdict: 'verified', time: '2026-11-29T09:43:00Z', tags: [] }] });
    location.hash = '#/fleet/offerings/shared-config?request=refunds-worker';
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    const target = document.createElement('div');
    document.body.appendChild(target);
    const component = mount(FleetEntityView, { target, props: { kind: 'offering', entityKey: 'shared-config', refreshTick: 0 } });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-request-values"] dl')).toBeTruthy());
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-request"] [data-testid="actor-line"]')).toBeTruthy());
    const req = target.querySelector('[data-testid="offering-request"]')!;
    expect(text(req.querySelector('h2'))).toBe('Request: shared-config for refunds-worker');
    expect(text(req.querySelector('[data-testid="actor-line"]'))).toMatch(/^Requested by an agent for alice@acme\.io at \d{2}:\d{2}\.$/);
    expect(text(req.querySelector('dl'))).toBe('sizesmall');
    expect(text(req.querySelector('[data-testid="offering-request-environments"]'))).toBe('Environments: dev and staging (observed).');
    expect(req.querySelector('[data-testid="offering-use-figure"]')).toBeTruthy();
    // The second row of the consumer is the one with a status, so its first badge is pressed.
    const rows = target.querySelectorAll('[data-testid="offering-consumer"]');
    expect(rows[1].querySelector('[data-testid="provisioning-badge"]')!.getAttribute('aria-pressed')).toBe('true');
    (rows[1].querySelector('[data-testid="provisioning-badge"]') as HTMLButtonElement).click();
    flushSync();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-request"]')).toBeNull());
    expect(location.hash).toBe('#/fleet/offerings/shared-config');
    unmount(component);
    target.remove();
    location.hash = '';
  });

  it('counts the consumers it hides and links every consumer', async () => {
    const pa = provider('a').service;
    const many = Array.from({ length: 3 }, (_, i) => ({ offering: 'shared-config', consumer: ref('service', `c${i}`), provider: pa, via: 'dependency' }));
    const { target, done } = await render(detail({ consumers: preview(many, { total: 1000, truncated: true }), hiddenConsumers: 7 }));
    expect(text(target.querySelector('[data-testid="hidden-consumers"]'))).toBe('7 consumers you may not see');
    const all = target.querySelector('a[href="#/fleet?groupBy=domain&showing=all&fold=services&consumes=shared-config"]');
    expect(all?.textContent).toBe('View all consumers');
    done();
  });

  it('counts a single hidden consumer even when none is visible', async () => {
    const { target, done } = await render(detail({ hiddenConsumers: 1 }));
    expect(text(target.querySelector('[data-testid="hidden-consumers"]'))).toBe('1 consumer you may not see');
    done();
  });
  // #464: availability, successors, consumer status and undeclared callers.
  it('shows the availability roll-up and each provider\'s, with its successor and latest supported version', async () => {
    const av = (state: string) => ({ state, asOf: '2026-11-04T10:00:00Z', total: 1, byEnvironment: [{ environment: 'production', state, provenance: 'observed', reason: 'r', reporting: 1, targets: 1 }] });
    const p = provider('postgresql');
    const succRev = ref('revision', `${p.service.key}@sha256:17`, 'postgresql 17.0.0');
    const { target, done } = await render(detail({
      availability: av('available'), hiddenProviders: 1,
      providers: preview([
        { ...p, availability: av('degraded'), successor: { provenance: 'inferred', ref: 'oci://ghcr.io/acme/postgresql:17.0.0', revision: succRev }, latestSupported: p.currentRevision },
        provider('legacy', { availability: av('unknown'), successor: { provenance: 'unknown', ref: 'oci://ghcr.io/acme/legacy:9.0.0', reason: 'no revision 9.0.0 of legacy in this snapshot' } }),
      ]),
    }));
    const roll = target.querySelector('.offering-entity > section [data-testid="availability"], .offering-entity [data-testid="availability"]');
    expect(roll?.querySelector('[data-state="available"]')).toBeTruthy();
    expect(text(target.querySelector('[data-testid="hidden-providers"]'))).toBe('1 provider you may not see');
    const [pg, legacy] = Array.from(target.querySelectorAll('[data-testid="offering-provider"]')) as HTMLElement[];
    expect(pg.querySelector('[data-testid="availability-env"]')?.getAttribute('data-state')).toBe('degraded');
    const succ = pg.querySelector('[data-testid="provider-successor"]') as HTMLElement;
    expect(succ.querySelector('a')?.getAttribute('href')).toBe(succRev.href.replace(/^/, '#'));
    expect(text(succ)).toContain('inferred');
    expect(text(pg)).toContain('Latest supported');
    const lsucc = legacy.querySelector('[data-testid="provider-successor"]') as HTMLElement;
    expect(lsucc.querySelector('a')).toBeNull();
    expect(text(lsucc)).toContain('oci://ghcr.io/acme/legacy:9.0.0');
    expect(text(lsucc)).toContain('unknown: no revision 9.0.0 of legacy in this snapshot');
    done();
  });

  it('shows each consumer\'s status and whether its range accepts the successor', async () => {
    const pa = provider('postgresql').service;
    const use = (consumer: string, successorRange?: string, supportedRange?: string) => ({ offering: 'shared-config', consumer: ref('service', consumer, consumer, { status: 'NonCompliant' }), provider: { ...pa, status: 'Compliant' }, via: 'dependency', compatibility: '^16.0.0', successorRange, supportedRange });
    const { target, done } = await render(detail({ consumers: preview([use('orders', 'satisfied', 'satisfied'), use('billing', 'unsatisfied', 'unsatisfied'), use('fraud', 'unknown', 'unsatisfied'), use('cart')]) }));
    const rows = Array.from(target.querySelectorAll('[data-testid="offering-consumer"]')) as HTMLElement[];
    const links = rows[0].querySelectorAll('a.entity-link');
    expect(text(links[0])).toContain('Not compliant');
    expect(text(links[1])).toBe('postgresql');
    const badge = (r: HTMLElement, label: string) => Array.from(r.querySelectorAll('.tag')).find((t) => t.textContent === label) as HTMLElement | undefined;
    expect(badge(rows[0], 'accepts successor')?.classList.contains('tone-ok')).toBe(true);
    expect(badge(rows[0], 'accepts successor')?.getAttribute('title')).toBe('Range ^16.0.0');
    expect(badge(rows[1], 'excludes successor')?.classList.contains('tone-warn')).toBe(true);
    expect(badge(rows[2], 'successor unknown')?.classList.contains('tone-neutral')).toBe(true);
    // An ungraded successor falls back to the latest supported revision; a graded one needs no fallback.
    expect(badge(rows[2], 'excludes latest supported')?.classList.contains('tone-warn')).toBe(true);
    expect(text(rows[0]) + text(rows[1])).not.toContain('latest supported');
    expect(text(rows[3])).not.toContain('successor');
    done();
  });

  it('titles a consumer with compatibility unknown Range not declared, never as a range it accepts', async () => {
    const pa = provider('postgresql').service;
    const use = { offering: 'shared-config', consumer: ref('service', 'invoices'), provider: pa, via: 'dependency', compatibility: 'unknown', rangeStatus: 'unknown', successorRange: 'unknown' };
    const { target, done } = await render(detail({ consumers: preview([use]) }));
    const row = target.querySelector('[data-testid="offering-consumer"]') as HTMLElement;
    const badge = (label: string) => Array.from(row.querySelectorAll('.tag')).find((t) => t.textContent === label) as HTMLElement | undefined;
    expect(badge('unknown')?.getAttribute('title')).toBe('Range not declared');
    expect(badge('successor unknown')?.getAttribute('title')).toBe('Range not declared');
    expect(row.innerHTML).not.toMatch(/Accepts unknown|Range unknown/);
    done();
  });

  it('lists undeclared callers apart, never links an uncontracted one and counts the hidden ones', async () => {
    const pa = provider('postgresql').service;
    const { target, done } = await render(detail({
      observedConsumers: preview([
        { consumer: ref('service', 'reports'), provider: pa, provenance: 'observed', lastSeen: '2026-11-04T09:00:00Z', stale: true, sources: ['otel'] },
        { caller: 'batch-job', provider: pa, provenance: 'observed', uncontracted: true },
      ], { total: 5, truncated: true }),
      hiddenObservedConsumers: 2,
    }));
    const rows = Array.from(target.querySelectorAll('[data-testid="observed-consumer"]')) as HTMLElement[];
    expect(rows.length).toBe(2);
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('#/fleet/services/reports');
    expect(text(rows[0])).toContain('stale');
    expect(text(rows[0])).toContain('last seen');
    expect(text(rows[0])).not.toContain('last seen unknown');
    expect(text(rows[1])).toContain('batch-job');
    expect(text(rows[1])).toContain('uncontracted');
    expect(text(rows[1])).toContain('last seen unknown');
    expect(text(rows[1])).not.toContain('stale');
    // The caller is text; only the provider on the arrow side is a link.
    expect(Array.from(rows[1].querySelectorAll('a')).map(text)).toEqual(['postgresql']);
    expect(text(target)).toContain('+3 more callers');
    expect(text(target.querySelector('[data-testid="hidden-observed-consumers"]'))).toBe('2 callers you may not see');
    expect(text(target)).not.toContain('No observation source saw an undeclared caller.');
    done();
  });

  it('links only an uncontracted row with an inferred service to its Declare panel', async () => {
    const pa = provider('postgresql').service;
    const ghost = ref('service', 'default/k8s:shop/Deployment/legacy-billing', 'legacy-billing', { declaration: 'inferred' });
    const declare = { verb: 'declare', cli: 'pacto block plan service --start workload:legacy-billing --namespace shop' };
    const { target, done } = await render(detail({
      observedConsumers: preview([
        { caller: 'k8s:shop/Deployment/legacy-billing', consumer: ghost, provider: pa, provenance: 'observed', uncontracted: true, nextAction: declare },
        { caller: 'k8s:shop/Deployment/batch', provider: pa, provenance: 'observed', uncontracted: true, nextAction: declare },
        { caller: 'billing-v2', provider: pa, provenance: 'observed', uncontracted: true, nextAction: { verb: 'edit-contract', cli: 'pacto ci' } },
      ]),
    }));
    const rows = Array.from(target.querySelectorAll('[data-testid="observed-consumer"]'));
    const links = rows.map((r) => r.querySelector('[data-testid="next-action-link"]'));
    expect(links[0]?.getAttribute('href')).toBe('#/fleet/services/default%2Fk8s%3Ashop%2FDeployment%2Flegacy-billing?declare=1');
    expect(links[1]).toBeNull();
    expect(links[2]).toBeNull();
    expect(text(rows[2])).not.toContain('pacto ci');
    done();
  });

  it('links an uncontracted caller to the inferred service behind it and keeps its uncontracted mark', async () => {
    const pa = provider('postgresql').service;
    const ghost = ref('service', 'default/k8s:shop/Deployment/legacy-billing', 'legacy-billing', { declaration: 'inferred' });
    const { target, done } = await render(detail({
      observedConsumers: preview([{ caller: 'k8s:shop/Deployment/legacy-billing', consumer: ghost, provider: pa, provenance: 'observed', uncontracted: true }]),
    }));
    const row = target.querySelector('[data-testid="observed-consumer"]') as HTMLElement;
    expect(Array.from(row.querySelectorAll('a')).map((a) => a.getAttribute('href'))[0]).toBe(`#${ghost.href}`);
    expect(text(row)).toContain('legacy-billing');
    expect(text(row)).toContain('uncontracted');
    done();
  });

  it('says no undeclared caller was seen only when none is visible or hidden', async () => {
    const empty = await render(detail({ observedConsumers: preview([]), hiddenObservedConsumers: 0 }));
    expect(text(empty.target)).toContain('No observation source saw an undeclared caller. A caller outside the observed sources is not seen.');
    expect(empty.target.querySelector('[data-testid="hidden-observed-consumers"]')).toBeNull();
    empty.done();
    const hidden = await render(detail({ observedConsumers: preview([]), hiddenObservedConsumers: 1 }));
    expect(text(hidden.target)).not.toContain('No observation source saw an undeclared caller.');
    expect(hidden.target.querySelectorAll('[data-testid="hidden-observed-consumers"]').length).toBe(1);
    expect(text(hidden.target.querySelector('[data-testid="hidden-observed-consumers"]'))).toBe('1 caller you may not see');
    hidden.done();
  });

  it('says whether an entered range accepts the provider\'s successor', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const p = provider('postgresql');
      const succRev = ref('revision', `${p.service.key}@sha256:17`, 'postgresql 17.0.0');
      versionsFn.mockResolvedValue({ providers: [{ provider: p.service, versions: { ...preview([]), completeness: 'fleet', note: '', range: '^16.0.0',
        successor: { provenance: 'inferred', ref: 'oci://ghcr.io/acme/postgresql:17.0.0', revision: succRev }, successorRange: 'unsatisfied' } }] });
      const { target, done } = await render(detail({ providers: preview([p]) }));
      const input = target.querySelector('input[type="text"]') as HTMLInputElement;
      input.value = '^16.0.0';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      flushSync();
      const line = target.querySelector('[data-testid="versions-successor"]') as HTMLElement;
      expect(text(line)).toContain('Successor');
      expect(line.querySelector('.tone-warn')?.textContent).toBe('excludes successor');
      expect(line.querySelector('.tone-warn')?.getAttribute('title')).toBe('Range ^16.0.0');

      versionsFn.mockResolvedValue({ providers: [{ provider: p.service, versions: { ...preview([]), completeness: 'fleet', note: '',
        successor: { provenance: 'unknown', ref: 'oci://x/y:9', reason: 'no revision' } } }] });
      input.value = '^9.0.0';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      flushSync();
      const unk = target.querySelector('[data-testid="versions-successor"]') as HTMLElement;
      expect(unk.querySelector('a')).toBeNull();
      expect(text(unk)).toContain('oci://x/y:9');
      expect(text(unk)).toContain('successor unknown');
      expect(text(unk)).toContain('unknown: no revision');
      done();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('adapters reporting', () => {
  const tally = (over = {}) => ({ requested: 0, provisioning: 0, ready: 0, readyUnsigned: 0, failed: 0, deleting: 0, unknown: 0, ...over });
  const adapter = (extra: Record<string, unknown>) => ({ provider: 'scanner', producer: 'security-adapter', verified: true, environments: ['production'],
    phases: tally({ ready: 1 }), disagrees: 0, provenance: 'observed', lastReportedAt: '2026-11-04T09:00:00Z', ...extra });

  it('lists signed, unsigned and unnamed adapters with their disagreements and the requests nobody reports on', async () => {
    const { target, done } = await render(detail({
      adapters: { total: 3, count: 3, truncated: false, conflicting: 2, unattributed: 4, items: [
        adapter({}),
        adapter({ verified: false, environments: ['default', 'staging'], phases: tally({ ready: 1, readyUnsigned: 1, unknown: 2 }), disagrees: 2 }),
        adapter({ provider: '', producer: undefined, verified: false, environments: ['default'], phases: tally({ unknown: 1 }), lastReportedAt: undefined }),
      ] },
    }));
    const items = [...target.querySelectorAll('[data-testid="offering-adapter"]')] as HTMLElement[];
    expect(items).toHaveLength(3);
    expect(text(target)).toContain('Who reports on these requests?');
    expect(text(items[0])).toContain('scanner');
    expect(text(items[0])).toContain('by security-adapter');
    expect(items[0].querySelector('.tone-ok')?.textContent).toBe('signed');
    expect(text(items[0])).toContain('production');
    expect(text(items[0])).toContain('observed');
    expect(text(items[0])).toMatch(/last reported/);
    expect(items[0].querySelector('[data-testid="adapter-last"]')?.getAttribute('title')).toBeTruthy();
    const unsigned = [...items[1].querySelectorAll('.tag')].find((t) => t.textContent === 'unsigned') as HTMLElement;
    expect(unsigned.classList.contains('tone-info')).toBe(true);
    expect(unsigned.getAttribute('title')).toBe('Reported through the unsigned target-state file');
    expect(items[1].querySelector('.tone-warn')?.textContent).toBe('disagrees on 2');
    // An unsigned Ready never reads positive on its phase badge.
    expect([...items[1].querySelectorAll('.tag.tone-ok')]).toHaveLength(0);
    expect(text(items[2])).toContain('unnamed adapter');
    expect(items[2].querySelector('bdi.oe-name:empty')).toBeNull();
    // A report with no producer leaves the producer out, as the CLI's adapter line does.
    expect(items[2].querySelector('.oe-by')).toBeNull();
    expect(items[2].querySelector('.oe-head')?.getAttribute('title')).toBe('unnamed adapter, unsigned target-state file: default');
    expect(text(target.querySelector('[data-testid="adapters-conflicting"]'))).toBe('2 requests where adapters disagree, so their status is Unknown');
    expect(text(target.querySelector('[data-testid="adapters-unattributed"]'))).toBe('4 requests no adapter reports on');
    // Every value that may be cut carries its full text.
    for (const el of items[0].querySelectorAll('bdi.oe-name, bdi.oe-env')) expect(el.getAttribute('title')).toBe(el.textContent);
    done();
  });

  it('says that provisioning is unknown when no adapter has reported', async () => {
    const { target, done } = await render(detail({ adapters: { total: 0, count: 0, truncated: false, conflicting: 0, unattributed: 0, items: [] } }));
    expect(text(target)).toContain('No adapter has reported. Provisioning status is Unknown.');
    expect(target.querySelector('[data-testid="adapters-conflicting"]')).toBeNull();
    expect(target.querySelector('[data-testid="adapters-unattributed"]')).toBeNull();
    expect(target.querySelector('[data-testid="unresolved-uses"]')).toBeNull();
    done();
  });

  it('speaks only for the visible requests when no adapter has reported and consumers are hidden', async () => {
    const { target, done } = await render(detail({ hiddenConsumers: 1, adapters: { total: 0, count: 0, truncated: false, conflicting: 0, unattributed: 0, items: [] } }));
    expect(text(target)).toContain('No adapter has reported on the requests you can see. Provisioning status is Unknown.');
    expect(text(target)).not.toContain('No adapter has reported. Provisioning');
    done();
  });

  it('counts the declared uses that did not resolve, as inferred', async () => {
    const { target, done } = await render(detail({ unresolvedUses: { count: 3, reason: 'the reference is not digest-pinned or locked', provenance: 'inferred' } }));
    const note = target.querySelector('[data-testid="unresolved-uses"]') as HTMLElement;
    expect(text(note)).toContain('3 declared uses may name a provider of this offering but did not resolve: the reference is not digest-pinned or locked');
    expect(note.querySelector('.tone-info')?.textContent).toBe('inferred');
    expect(note.querySelector('a')?.getAttribute('href')).toBe('https://pacto.run/latest/contract-reference/#consumers');
    done();
  });

  it('says once whether an accepted provider drifted from its source object, and nothing without drift', async () => {
    const drifted = provider('xbucket', { drift: { state: 'drifted', producer: 'crossplane-6f1c', acceptedDigest: 'sha256:4c1e', newestVersion: '0.0.0-inferred.4.0', asOf: '2026-11-23T10:02:00Z', reason: 'source object changed since accepted (now generation 4)' } });
    const unknown = provider('ybucket', { drift: { state: 'unknown', producer: 'crossplane-6f1c', acceptedDigest: 'sha256:5d2f', reason: 'observation is stale' } });
    const plain = provider('zbucket');
    const { target, done } = await render(detail({ providers: preview([drifted, unknown, plain]) }));
    const cards = Array.from(target.querySelectorAll('[data-testid="offering-provider"]'));
    const line = (c: Element) => c.querySelectorAll('[data-testid="provider-drift"]');
    expect(line(cards[0])).toHaveLength(1);
    expect(text(line(cards[0])[0])).toMatch(/^drifted source object changed since accepted \(now generation 4\), Nov 23, 2026/);
    // A confirmed drift carries the warn tone, an unknown one the neutral hatch.
    expect(line(cards[0])[0].querySelector('.badge-warn')?.textContent).toBe('drifted');
    expect(text(line(cards[1])[0])).toBe('drift unknown observation is stale');
    expect(line(cards[1])[0].querySelector('.badge-neutral .hatch')).not.toBeNull();
    expect(line(cards[1])[0].querySelector('.badge-warn')).toBeNull();
    expect(line(cards[2])).toHaveLength(0);
    done();
  });

  it('names who signed each provider with the publisher mark, muted unless verified', async () => {
    const signed = provider('pg', { publisher: 'acme', signature: { status: 'verified', signer: 'https://github.com/acme/pg/.github/workflows/r.yml@refs/heads/main', issuer: 'https://token.actions.githubusercontent.com', bundles: 1 } });
    const seeded = provider('pg-eu', { publisher: 'trianalab', signature: { status: 'unverified', signer: 'https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/heads/main', bundles: 1 } });
    const bare = provider('pg-old');
    const { target, done } = await render(detail({ providers: preview([signed, seeded, bare]) }));
    const cards = Array.from(target.querySelectorAll('[data-testid="offering-provider"]'));
    const line = (c: Element) => c.querySelector('[data-testid="provider-publisher"]') as HTMLElement | null;
    expect(text(line(cards[0]))).toContain('Publisher acme');
    expect(line(cards[0])!.classList.contains('oe-pub-verified')).toBe(true);
    expect(line(cards[1])!.classList.contains('oe-pub-verified')).toBe(false);
    expect(line(cards[2])).toBeNull();
    const btn = line(cards[1])!.querySelector('.help-btn') as HTMLButtonElement;
    btn.focus(); flushSync();
    const tip = text(line(cards[1])!.querySelector('.prov-tip'));
    expect(tip).toContain('Signed by https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/heads/main');
    expect(tip).toContain('Signature unverified');
    done();
  });
});
