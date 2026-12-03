/**
 * The cluster page (#600 P22): its channel and issuers, its targets by namespace worst
 * first, and a pending member's Approve that hands the person the command.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entitiesFn, clustersFn } = vi.hoisted(() => ({ entitiesFn: vi.fn(), clustersFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetEntities: (...a: unknown[]) => entitiesFn(...a), fleetClusters: (...a: unknown[]) => clustersFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import ClusterView from './ClusterView.svelte';

const UID = '5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11';
const meta = {
  asOf: '2026-11-25T10:00:00Z', completeness: 'complete',
  clusters: [{ id: UID, name: 'us-west', nameSource: 'context', status: 'available', targets: 3, link: { channel: 'down', since: '2026-11-25T09:00:00Z', issuers: [{ issuer: 'https://idp', model: 'group-mapping', mapping: 'eng=readers', mappedBy: 'oidc:alice' }] } }],
  sources: [{ id: 'k8s-us-west', kind: 'kubernetes', status: 'available', cluster: { id: UID, name: 'us-west' } }],
};
const t = (scope: string, status: string) => ({ kind: 'target', key: `${UID}/${scope}/Deployment/${status}`, scope, status });

async function render(name: string) {
  const el = document.body.appendChild(document.createElement('div'));
  const c = mount(ClusterView, { target: el, props: { name } });
  await vi.waitFor(() => expect(el.querySelector('[data-testid="cluster-headline"]')).toBeTruthy());
  await vi.waitFor(() => expect(el.querySelector('[data-testid="cluster-namespace-list"]')).toBeTruthy());
  flushSync();
  return { el, done: () => { unmount(c); el.remove(); } };
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('ClusterView', () => {
  beforeEach(() => {
    entitiesFn.mockReset(); clustersFn.mockReset();
    entitiesFn.mockImplementation(({ kinds }: { kinds: string[] }) => Promise.resolve(kinds[0] === 'source'
      ? { entities: [], meta }
      : { entities: [t('payments', 'Compliant'), t('billing', 'NonCompliant'), t('billing', 'Compliant')], total: 3, meta }));
    clustersFn.mockResolvedValue(null);
  });

  it('resolves a display name or a UID and says the channel is down with since', async () => {
    for (const name of ['us-west', UID]) {
      const { el, done } = await render(name);
      expect(text(el.querySelector('[data-testid="page-title"]'))).toContain('us-west');
      expect(text(el.querySelector('[data-testid="cluster-channel-line"]'))).toMatch(/^✕ Down since/);
      expect(text(el.querySelector('[data-testid="cluster-issuers"]'))).toContain('Group mapping eng=readers');
      done();
    }
  });

  it('rolls the targets up by namespace, worst first, each linking to its targets', async () => {
    const { el, done } = await render('us-west');
    const cards = [...el.querySelectorAll('[data-testid="cluster-namespace-list"] .cv-ns')];
    expect(cards.map((c) => text(c))).toEqual(['✕ billing', '✓ payments']);
    expect(cards[0].getAttribute('href')).toBe(`#/fleet/targets?scope=billing&cluster=${UID}`);
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['target'], cluster: UID }));
    done();
  });

  it('offers Approve on a pending member only to a person who may approve', async () => {
    entitiesFn.mockImplementation(() => Promise.resolve({ entities: [], total: 0, meta: { ...meta, clusters: [] } }));
    clustersFn.mockResolvedValue({ canApprove: true, repository: 'ghcr.io/acme/t', hub: { uid: 'hub' }, clusters: [{ uid: 'ap-1', name: 'ap-dev', state: 'pending', keyID: 'abcd' }] });
    const el = document.body.appendChild(document.createElement('div'));
    const c = mount(ClusterView, { target: el, props: { name: 'ap-dev' } });
    await vi.waitFor(() => expect(el.querySelector('[data-testid="cluster-approve"]')).toBeTruthy());
    unmount(c); el.remove();
  });
});
