/**
 * Component tests for External systems, the external list folded into Home (#600 P24):
 * one disc per canonical identity grouped by class, sized by consumers and dashed with
 * the word Unclaimed when no contract claims it; the class and outside-contract filters
 * in the URL; nothing read while folded; the count of systems only hidden services
 * declare and the empty state.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entitiesFn } = vi.hoisted(() => ({ entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import ExternalSystems from './ExternalSystems.svelte';

const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 'x', asOf: '2026-11-16T10:00:00Z', completeness: 'complete', sources: [] };
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
const listResp = (entities: any[], extra: any = {}): any => ({ meta, total: entities.length, count: entities.length, offset: 0, limit: 50, truncated: false, entities, ...extra });
const LONG = 'aws/rds/123456789012/eu-west-1/orders-db';

function mountView(props: Record<string, unknown> = {}, hash = '#/fleet?showing=all&fold=externals') {
  location.hash = hash;
  window.dispatchEvent(new HashChangeEvent('hashchange'));
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(ExternalSystems, { target, props: { refreshTick: 0, fold: 'externals', ...props } });
  return { target, done: () => { unmount(component); document.body.removeChild(target); } };
}

beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

describe('ExternalSystems', () => {
  it('reads nothing while folded', () => {
    const { done } = mountView({ fold: '' }, '#/fleet');
    flushSync();
    expect(entitiesFn).not.toHaveBeenCalled();
    done();
  });

  it('draws each external system as a disc by class, sized by consumers, unclaimed dashed with its word', async () => {
    entitiesFn.mockResolvedValue(listResp([
      { kind: 'external', key: 'stripe', label: 'Stripe', secondary: 'vendor-api', consumers: 8, catalogEntry: 'stripe' },
      { kind: 'external', key: LONG, label: LONG, secondary: 'managed-cloud', consumers: 1, joinedBy: 'normalized-name', unclaimed: true },
    ]));
    const { target, done } = mountView({ klass: '', xq: 'st' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="external-system"]').length).toBe(2));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['external'], text: 'st', sort: 'consumers', limit: 50 }));
    expect(Array.from(target.querySelectorAll('.cl-head bdi')).map((h) => h.textContent)).toEqual(['Vendor API', 'Managed cloud']);
    const [stripe, rds] = Array.from(target.querySelectorAll('[data-testid="external-system"]'));
    expect(stripe.getAttribute('href')).toBe('#/fleet/externals/stripe');
    expect(stripe.querySelector('.xs-disc')?.className).toContain('disc-4');
    expect(rds.querySelector('.xs-disc')?.className).toContain('xs-unclaimed');
    expect(rds.getAttribute('title')).toBe(LONG);
    expect(rds.parentElement?.textContent).toContain('Unclaimed');
    expect(stripe.parentElement?.textContent).toContain('catalog entry stripe');
    expect(stripe.parentElement?.textContent).not.toContain('Unclaimed');
    done();
  });

  it('writes the class and outside-contract filters into Home’s URL', async () => {
    entitiesFn.mockResolvedValue(listResp([{ kind: 'external', key: 'aws/rds', label: 'Amazon RDS', secondary: 'managed-cloud', consumers: 1 }]));
    const { target, done } = mountView({ klass: 'managed-cloud', outsideContract: '1' }, '#/fleet?showing=all&fold=externals&class=managed-cloud&outsideContract=1');
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenLastCalledWith(expect.objectContaining({ class: 'managed-cloud', outsideContract: true })));
    const chips = Array.from(target.querySelectorAll('[data-testid="external-class-filter"] a[data-class]'));
    expect(chips.map((a) => a.textContent)).toEqual(['All', 'Vendor API', 'Managed cloud', 'Legacy', 'Unclassified', 'Other egress']);
    expect(chips[1].getAttribute('href')).toBe('#/fleet?showing=all&fold=externals&class=vendor-api&outsideContract=1');
    expect(chips[0].getAttribute('href')).toBe('#/fleet?showing=all&fold=externals&outsideContract=1');
    const outside = target.querySelector('[data-testid="external-outside-contract"]')!;
    expect(outside.getAttribute('aria-current')).toBe('true');
    expect(outside.getAttribute('href')).toBe('#/fleet?showing=all&fold=externals&class=managed-cloud');
    done();
  });

  it('counts the external systems only hidden services declare, never naming them', async () => {
    entitiesFn.mockResolvedValue(listResp([{ kind: 'external', key: 'stripe', label: 'Stripe', secondary: 'vendor-api', consumers: 1 }], { hidden: 3 }));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="external-hidden"]')).not.toBeNull());
    expect(target.querySelector('[data-testid="external-hidden"]')?.textContent).toBe('3 more external systems are used only by services you cannot see.');
    done();
  });

  it('says what puts a system here when no contract names one', async () => {
    entitiesFn.mockResolvedValue(listResp([]));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.textContent).toContain('No contract names an external system yet.'));
    done();
  });
});
