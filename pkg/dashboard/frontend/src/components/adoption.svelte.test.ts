/**
 * The adoption surfaces (511-S9): the Delivery view's Adoption block, the service
 * page's Adoption line (also with delivery off), the operation page's Objects
 * figure and the Overview's First value card.
 */
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import AdoptionBlock from './AdoptionBlock.svelte';
// @ts-expect-error — Svelte component has no declaration file
import AdoptionLine from './AdoptionLine.svelte';
// @ts-expect-error — Svelte component has no declaration file
import ObjectsFigure from './ObjectsFigure.svelte';
// @ts-expect-error — Svelte component has no declaration file
import FirstValueCard from './FirstValueCard.svelte';

const adoptions = vi.fn();
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { ...actual.api, deliveryAdoptions: (...a: unknown[]) => adoptions(...a) } };
});

const DIGEST = `sha256:${'9f2c'.repeat(16)}`;
const oci = { object: { kind: 'Application', namespace: 'payments', name: 'payments' }, step: 'oci', stage: 'payments-staging', service: 'payments',
  operation: 'payments-staging-adopt-1', approval: 'a person approves the source switch', revert: 'remove the annotation; Pacto plans the return to the recorded source', asOf: '2026-11-24T10:00:00Z' };
const refused = { object: { kind: 'Kustomization', namespace: 'shop', name: 'cart' }, step: 'oci', revert: 'r', asOf: '',
  refusal: { code: 'NoSignedBundle', path: 'metadata.annotations[pacto.trianalab.io/delivery]', message: 'no signed bundle', cli: 'pacto block plan adoption/cart', mcp: 'pacto_block_plan' } };
const gated = { object: { kind: 'Application', namespace: 'shop', name: 'orders' }, step: 'gate', gate: 'blocked', revert: 'remove the annotation; the gate stops', asOf: '' };

let cleanup: (() => void) | null = null;
function done() { cleanup?.(); cleanup = null; }
afterEach(() => { done(); adoptions.mockReset(); });

async function render(C: unknown, props: Record<string, unknown>) {
  const target = document.createElement('div'); document.body.appendChild(target);
  const c = mount(C as never, { target, props });
  cleanup = () => { unmount(c); target.remove(); };
  for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); }
  flushSync();
  return target;
}
const page = (rows: unknown[], extra: Record<string, unknown> = {}) => ({ adoptions: rows, asOf: '2026-11-24T10:00:00Z', completeness: 'complete', total: rows.length, offset: 0, ...extra });

describe('AdoptionBlock', () => {
  it('queues a live update behind the n updates bar while open, and applies it on click', async () => {
    adoptions.mockResolvedValue(page([oci, refused]));
    const target = document.createElement('div'); document.body.appendChild(target);
    const props = $state({ refreshTick: 0 });
    const c = mount(AdoptionBlock as never, { target, props });
    cleanup = () => { unmount(c); target.remove(); };
    const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
    await settle();
    const block = target.querySelector('[data-testid="adoption-block"]') as HTMLDetailsElement;
    block.open = true; block.dispatchEvent(new Event('toggle')); flushSync();
    adoptions.mockResolvedValue(page([{ ...oci, approval: '' }, refused, { ...oci, object: { ...oci.object, name: 'ledger' } }]));
    props.refreshTick = 1;
    await settle();
    expect(target.querySelectorAll('[data-testid="adoption-figure"]')).toHaveLength(2);
    const bar = target.querySelector('[data-testid="adoption-updates"]') as HTMLButtonElement;
    expect(bar.textContent).toBe('2 updates · Apply');
    bar.click(); flushSync();
    expect(target.querySelectorAll('[data-testid="adoption-figure"]')).toHaveLength(3);
    expect(target.querySelector('[data-testid="adoption-updates"]')).toBeNull();
  });

  it('draws one figure per OCIOps application, collapsed, with the change card, the refusal and no table until asked', async () => {
    adoptions.mockResolvedValue(page([oci, refused, gated]));
    const t = await render(AdoptionBlock, {});
    const block = t.querySelector('[data-testid="adoption-block"]') as HTMLDetailsElement;
    expect(block.open).toBe(false);
    expect(t.querySelectorAll('[data-testid="adoption-figure"]')).toHaveLength(2);
    expect(t.querySelector('[aria-current="step"]')?.textContent).toBe('OCIOps');
    const card = t.querySelector('[data-testid="adoption-operation"]') as HTMLAnchorElement;
    expect(card.getAttribute('href')).toBe('#/delivery/changes/payments/payments-staging-adopt-1');
    expect(card.textContent).toContain('a person approves the source switch');
    expect(t.querySelector('[data-testid="refusal"]')?.getAttribute('data-code')).toBe('NoSignedBundle');
    expect(t.querySelector('[data-testid="adoption-gate"]')?.textContent).toContain('gate unknown');
    expect(t.querySelector('[data-testid="adoption-table"]')).toBeNull();
    (t.querySelector('[data-testid="adoption-table-toggle"]') as HTMLButtonElement).click();
    flushSync();
    expect(t.querySelectorAll('[data-testid="adoption-table"] tbody tr')).toHaveLength(2);
  });

  it('names what the reader may not list and pages at volume', async () => {
    adoptions.mockResolvedValueOnce(page([oci], { completeness: 'partial', unlisted: ['Applications in vault'], total: 51, nextOffset: 50 }))
      .mockResolvedValueOnce(page([refused], { offset: 50 }));
    const t = await render(AdoptionBlock, {});
    expect(t.querySelector('[data-testid="adoption-unlisted"]')?.textContent).toContain('Applications in vault');
    (t.querySelector('[data-testid="adoption-more"]') as HTMLButtonElement).click();
    for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); }
    flushSync();
    expect(adoptions).toHaveBeenLastCalledWith({ limit: 50, offset: 50 });
    expect(t.querySelectorAll('[data-testid="adoption-figure"]')).toHaveLength(2);
  });

  it('renders nothing when no application is on OCIOps and the list is whole', async () => {
    adoptions.mockResolvedValue(page([gated]));
    expect((await render(AdoptionBlock, {})).querySelector('[data-testid="adoption-block"]')).toBeNull();
  });
});

describe('AdoptionLine', () => {
  it('says the gate step and its verdict with delivery off, linking nowhere', async () => {
    adoptions.mockResolvedValue(page([gated]));
    const t = await render(AdoptionLine, { service: 'orders', deliveryState: 'not-installed' });
    const line = t.querySelector('[data-testid="adoption-line"]') as HTMLElement;
    expect(line.textContent).toContain('Adoption: gate · gate blocked');
    expect(line.querySelector('a')).toBeNull();
  });
  it('links to the Adoption block with delivery on, and says observe or unknown with no row', async () => {
    adoptions.mockResolvedValue(page([oci]));
    let t = await render(AdoptionLine, { service: 'payments', deliveryState: 'enabled' });
    expect(t.querySelector('[data-testid="adoption-line"] a')?.getAttribute('href')).toBe('#/delivery/environments');
    done();
    t = await render(AdoptionLine, { service: 'nobody' });
    expect(t.querySelector('[data-testid="adoption-line"]')?.textContent).toBe('Adoption: observe · nothing declared');
    done();
    adoptions.mockResolvedValue(page([], { completeness: 'partial' }));
    t = await render(AdoptionLine, { service: 'nobody' });
    expect(t.querySelector('[data-testid="adoption-line"]')?.textContent).toContain('unknown');
    done();
    adoptions.mockResolvedValue(page([], { completeness: 'unknown' }));
    t = await render(AdoptionLine, { service: 'nobody' });
    expect(t.querySelector('[data-testid="adoption-line"]')).toBeNull();
  });
});

describe('ObjectsFigure', () => {
  it('groups the objects, lists changed paths, says why unknown and copies the digest', async () => {
    const objects = { added: [{ kind: 'ConfigMap', namespace: 'p', name: 'new' }], addedCount: 1, removed: [], removedCount: 0,
      changed: [{ object: { kind: 'Deployment', namespace: 'p', name: 'payments' }, paths: ['spec.replicas'] }], changedCount: 3,
      unknown: ['templates/job.yaml: a template Pacto does not render'], unknownCount: 1, unchanged: 7, completeness: 'partial' };
    const source = { from: { kind: 'git', url: 'https://git.acme.internal/payments.git', revision: 'main', path: 'deploy/' }, to: { kind: 'oci', url: 'oci://ghcr.io/acme/payments-deploy', revision: DIGEST } };
    const t = await render(ObjectsFigure, { objects, source });
    expect(t.querySelector('[data-testid="objects-removed"]')).toBeNull();
    expect(t.querySelector('[data-testid="objects-changed"]')?.textContent).toContain('spec.replicas');
    expect(t.querySelector('[data-testid="objects-changed"]')?.textContent).toContain('and 2 more');
    expect(t.querySelector('[data-testid="objects-unknown"]')?.textContent).toContain('a template Pacto does not render');
    expect(t.querySelector('[data-testid="objects-source"]')?.textContent).toContain('oci://ghcr.io/acme/payments-deploy');
  });
  it('renders nothing without a plan', async () => {
    expect((await render(ObjectsFigure, {})).querySelector('[data-testid="objects-diff"]')).toBeNull();
  });
});

describe('FirstValueCard', () => {
  it('shows the fleet, the three risks with items or unknown, the declared gates and the next step; inferred items hide on demand', async () => {
    adoptions.mockResolvedValue(page([gated, oci]));
    const ref = (k: string, inferred = false) => ({ kind: 'service', key: k, label: k, href: `/fleet/services/${k}`, declaration: inferred ? 'inferred' : 'declared' });
    const risks = { undeclaredCalls: { count: 0, unknown: 'no trace source' }, outOfRange: { count: 0, unknown: 'no declared range' },
      unowned: { count: 4, items: [ref('cart', true), ref('orders')] } };
    const t = await render(FirstValueCard, { summary: { services: 0, inferredServices: 12, ownership: { consistent: 8 } }, risks });
    expect(t.querySelector('[data-testid="first-value-fleet"]')?.textContent).toContain('12 services, 12 inferred, 8 with an owner');
    const lines = [...t.querySelectorAll('[data-testid="first-value-risk"]')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
    expect(lines[0]).toContain('undeclared calls unknown (no trace source)');
    expect(lines[2]).toContain('4 services with no owner');
    expect(t.querySelectorAll('.fv-inferred')).toHaveLength(1);
    expect(t.querySelector('[data-testid="first-value-next"]')?.textContent).toContain('Application shop/orders: gate blocked');
    expect(t.querySelector('[data-testid="first-value-next"]')?.textContent).not.toContain('payments');
    (t.querySelector('[data-testid="first-value-hide-inferred"]') as HTMLInputElement).click();
    flushSync();
    expect(t.querySelectorAll('.fv-inferred')).toHaveLength(0);
  });
});
