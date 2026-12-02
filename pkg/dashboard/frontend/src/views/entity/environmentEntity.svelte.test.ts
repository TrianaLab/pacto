/**
 * The environment page (515-S13): the status strip and its reason, who asked for it,
 * the provenance mark, inferred items muted and filterable, a primary click that opens
 * the service, the drill in and out, and the table view collapsed.
 */
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import EnvironmentEntity from './EnvironmentEntity.svelte';

let cleanup: (() => void) | null = null;
afterEach(() => { cleanup?.(); cleanup = null; vi.unstubAllGlobals(); });

const svc = (key: string) => ({ kind: 'service', key, label: key, href: `/fleet/services/${key}` });
const environment = (over: Record<string, unknown> = {}) => ({
  name: 'pr-482', preview: true, running: 2, hidden: 0, join: 'joined', ready: 'unknown',
  readyReason: 'some sources are partial, stale or unavailable, so readiness is unknown',
  declarations: [{ source: 'contract', provenance: 'declared', lifetime: 'temporary', expires: '2099-01-02T18:00:00Z', publisher: 'dev@acme.io',
    service: svc('checkout-web'), revision: { kind: 'revision', key: 'checkout-web@1', label: 'checkout-web 0.9.0', href: '/fleet/revisions/checkout-web%401' },
    offering: 'oci://r/environment-vcluster@sha256:ab', offeringDigest: 'sha256:abcdef0123456789' }],
  offering: { kind: 'offering', key: 'environment-vcluster', label: 'environment-vcluster', href: '/fleet/offerings/environment-vcluster' },
  provisioning: { phase: 'Ready', verified: true, provenance: 'observed', producer: 'crossplane-adapter', externalRef: 'pr-482' },
  cluster: { id: 'uid-1', name: 'pr-482', status: 'available' },
  services: { completeness: 'complete', total: 3, items: [
    { entity: svc('checkout-web'), provenance: 'declared+observed' },
    { entity: svc('catalog-service'), provenance: 'observed' },
    { entity: svc('guessed'), provenance: 'inferred' },
  ] },
  ...over,
});

function render(env = environment()) {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} }));
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(EnvironmentEntity, { target, props: { detail: { meta: { asOf: '2026-12-01T10:00:00Z', completeness: 'partial' }, entity: { kind: 'environment', key: 'pr-482' }, environment: env } } });
  flushSync();
  cleanup = () => { unmount(c); target.remove(); };
  return target;
}
const q = (t: HTMLElement, id: string) => [...t.querySelectorAll(`[data-testid="${id}"]`)] as HTMLElement[];

describe('EnvironmentEntity', () => {
  it('draws the strip in order with the worst reason and the declarer', () => {
    const t = render();
    expect(q(t, 'environment-status-part').map((p) => p.dataset.part)).toEqual(['declared', 'provisioned', 'joined', 'ready']);
    const ready = q(t, 'environment-status-part').find((p) => p.dataset.part === 'ready')!;
    expect(ready.textContent).toContain('unknown');
    // Unknown is hatched, never a pass.
    expect(ready.querySelector('svg')!.classList.contains('unk')).toBe(true);
    expect(q(t, 'environment-reason')[0].textContent).toContain('readiness is unknown');
    expect(q(t, 'environment-requested-by')[0].textContent).toContain('dev@acme.io');
    expect(q(t, 'environment-expiry')[0].textContent).toContain('Expires 2099-01-02 18:00 UTC, then retired');
  });

  it('opens a service with its primary click and keeps provenance in the mark tip', () => {
    const t = render();
    const card = q(t, 'environment-service')[0];
    expect(card.querySelector('a')!.getAttribute('href')).toBe('#/fleet/services/checkout-web');
    expect(card.textContent).not.toContain('Expected and observed');
    expect(card.querySelector('[aria-label]')!.getAttribute('aria-label')).toContain('Expected and observed');
  });

  it('mutes inferred items and filters them out', () => {
    const t = render();
    const inferred = q(t, 'environment-service').find((c) => c.dataset.provenance === 'inferred')!;
    expect(inferred.classList.contains('ee-inferred')).toBe(true);
    const box = q(t, 'environment-show-inferred')[0] as HTMLInputElement;
    box.click();
    flushSync();
    expect(q(t, 'environment-service').map((c) => c.dataset.provenance)).toEqual(['declared+observed', 'observed']);
  });

  it('keeps the table view collapsed and the declarations under More details', () => {
    const t = render();
    expect((q(t, 'environment-table')[0] as HTMLDetailsElement).open).toBe(false);
    expect(t.textContent).toContain('More details');
  });

  it('drills into the report from the composite and out to the services from attention', () => {
    const t = render();
    const composite = [...t.querySelectorAll('#fig-envorigin button')].find((b) => b.textContent?.includes('Composite')) as HTMLButtonElement;
    composite.click();
    flushSync();
    expect(q(t, 'environment-drill')[0].dataset.drill).toBe('in');
    expect(q(t, 'environment-drill')[0].textContent).toContain('Ready');
    const out = q(t, 'environment-attention-row')[0].querySelector('.ee-out') as HTMLButtonElement;
    out.click();
    flushSync();
    expect(q(t, 'environment-drill')[0].dataset.drill).toBe('out');
    expect(q(t, 'environment-drill')[0].textContent).toContain('2 targets you can see run here');
  });

  it('shows only the declaration part for an environment no offering produces', () => {
    const t = render(environment({ provisioning: undefined, join: undefined, ready: undefined, readyReason: undefined, offering: undefined }));
    expect(q(t, 'environment-status-part').map((p) => p.dataset.part)).toEqual(['declared']);
    expect(q(t, 'environment-attention')).toHaveLength(0);
  });
});
