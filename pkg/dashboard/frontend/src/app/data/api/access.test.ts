// Access between services and a composed service's provision (#452 composable blocks), every word from data.
import { it, expect, vi, afterEach } from 'vitest';
import { api } from '../../../lib/api.ts';
import { forget } from '../core.ts';

vi.mock('./offerings.ts', () => ({
  catalog: vi.fn(async () => ({ offerings: [{ n: 'telemetry', key: 'off:telemetry', prov: 'declared', ref: 'oci://r/telemetry:1.0.0@sha256:t' }, { n: 'bucket', key: 'off:bucket', prov: 'declared', ref: 'oci://r/bucket:1.0.0@sha256:b' }, { n: 'found', key: 'off:found', prov: 'inferred' }] })),
  usersOf: vi.fn(async (k: string) => (k === 'off:telemetry' ? [{ n: 'obs-platform', st: 'ok' }, { n: 'obs-payments', st: 'ok' }] : [{ n: 'shop', st: 'ok' }])),
}));
const proposed = vi.hoisted(() => ({ calls: [] as unknown[] }));
vi.mock('../../kit/propose.ts', () => ({ propose: vi.fn(async (cs: unknown[]) => { proposed.calls.push(...cs); return ''; }) }));

const { servingServices, askForAccess, accessAsks, keyLabel } = await import('./access.ts');
const { provisionGroups } = await import('./composed.ts');

afterEach(() => { vi.restoreAllMocks(); forget(); proposed.calls = []; });

it('lists the services that serve a name: the users of each offering whose block get serves it', async () => {
  vi.spyOn(api, 'blockGet').mockImplementation(async (q) => ({ serves: q.ref.includes('telemetry') ? [{ name: 'otlp' }, { name: 'ui' }] : [] }) as never);
  expect(await servingServices('otlp')).toEqual(['obs-payments', 'obs-platform']);
  expect(await servingServices('nothing')).toEqual([]);
});

it('asks for access with the edit the refusal serves, and asks nothing for a next step that names none', async () => {
  const edit = { remove_configuration_refs: ['lgtm'], add_configuration_refs: [{ name: 'lgtm', values: { ingest: { allow: ['payments/refunds', 'payments/cart@dev'] } } }] };
  await askForAccess({ service: 'obs-platform', edit: JSON.stringify(edit) });
  expect(proposed.calls).toEqual([{ kind: 'service', name: 'obs-platform', edit }]);
  await expect(askForAccess({ service: 'obs-platform' })).rejects.toThrow(/names no allow entry/);
});

it('finds the asks for access on a service: a pending draft adding an entry for a service that sends here and is not admitted', async () => {
  const sends = [{ service: 'payments/cart', via: 'observability.backend', admitted: false }, { service: 'payments/refunds', via: 'observability.backend', admitted: true }];
  const drafts = [{ id: 'd1', kind: 'service', name: 'obs-platform', notPublishable: 'you planned it yourself' }, { id: 'd2', kind: 'service', name: 'other' }] as never;
  vi.spyOn(api, 'blockDraftPlan').mockResolvedValue({ kind: 'service', name: 'obs-platform', changes: [{ key: 'configurations.lgtm.values.ingest.allow', from: 'payments/refunds', to: 'payments/refunds, payments/cart' }] } as never);
  expect(await accessAsks('obs-platform', sends, drafts)).toEqual([{ id: 'd1', entry: 'payments/cart', notPublishable: 'you planned it yourself' }]);
  expect(await accessAsks('obs-platform', [], drafts)).toEqual([]);
  expect(keyLabel('payments/cart')).toBe('payments/cart');
});

it('groups a provision\'s changes under the head each is a part of, the shared parts apart', () => {
  const c = (configuration: string, partOf = '', sharedBy?: string[]) => ({ configuration, partOf, sharedBy });
  const g = provisionGroups([c('db', 'lgtm'), c('lgtm'), c('backups', '', ['lgtm', 'search']), c('cache'), c('route', 'lgtm')], { lgtm: 'Telemetry store' });
  expect(g.heads.map((h) => [h.head, h.title, h.changes.map((x) => x.configuration)])).toEqual([['lgtm', 'Telemetry store', ['lgtm', 'db', 'route']]]);
  expect(g.shared.map((x) => x.configuration)).toEqual(['backups']);
  expect(g.alone.map((x) => x.configuration)).toEqual(['cache']);
});
