// Access between services and a composed service's fold (#452 composable blocks), every word from data.
import { it, expect, vi, afterEach } from 'vitest';
import { api } from '../../../lib/api.ts';
import { forget } from '../core.ts';

vi.mock('./offerings.ts', () => ({
  catalog: vi.fn(async () => ({ offerings: [{ n: 'telemetry', key: 'off:telemetry', prov: 'declared', ref: 'oci://r/telemetry:1.0.0@sha256:t' }, { n: 'bucket', key: 'off:bucket', prov: 'declared', ref: 'oci://r/bucket:1.0.0@sha256:b' }, { n: 'found', key: 'off:found', prov: 'inferred' }] })),
  usersOf: vi.fn(async (k: string) => (k === 'off:telemetry' ? [{ n: 'obs-platform', st: 'ok' }, { n: 'obs-payments', st: 'ok' }] : [{ n: 'shop', st: 'ok' }])),
}));
const published = vi.hoisted(() => ({ text: '' }));
vi.mock('../deltaWords.ts', async (orig) => ({ ...(await orig<typeof import('../deltaWords.ts')>()), publishedOf: vi.fn(async () => published.text) }));
const proposed = vi.hoisted(() => ({ calls: [] as unknown[] }));
vi.mock('../../kit/propose.ts', () => ({ propose: vi.fn(async (cs: unknown[]) => { proposed.calls.push(...cs); return ''; }) }));

const { servingServices, accessOf, askForAccess, accessAsks, keyLabel } = await import('./access.ts');
const { stackOf } = await import('./entity.ts');
const { provisionGroups } = await import('./composed.ts');

afterEach(() => { vi.restoreAllMocks(); forget(); proposed.calls = []; });

it('lists the services that serve a name: the users of each offering whose block get serves it', async () => {
  vi.spyOn(api, 'blockGet').mockImplementation(async (q) => ({ serves: q.ref.includes('telemetry') ? [{ name: 'otlp' }, { name: 'ui' }] : [] }) as never);
  expect(await servingServices('otlp')).toEqual(['obs-payments', 'obs-platform']);
  expect(await servingServices('nothing')).toEqual([]);
});

it('reads a UseNotAllowed next step and asks for access with the whole configuration and the entry added', async () => {
  const next = { draft: 'service/obs-platform', set: 'lgtm.ingest.allow+=payments/cart@dev' };
  expect(accessOf(next)).toEqual({ named: 'obs-platform', cfg: 'lgtm', path: 'ingest.allow', entry: 'payments/cart@dev', who: 'cart' });
  expect(accessOf({ draft: 'service/x' })).toBeNull();
  published.text = 'service:\n  name: obs-platform\nconfigurations:\n  - name: lgtm\n    ref: oci://r/lgtm:1.0.0@sha256:l\n    configuration: provisioning\n    required: true\n    values:\n      database: grafana-db\n      ingest:\n        route: ingest-route\n        allow:\n          - payments/refunds\n';
  await askForAccess(next);
  expect(proposed.calls).toEqual([{ kind: 'service', name: 'obs-platform', edit: { remove_configuration_refs: ['lgtm'], add_configuration_refs: [{ name: 'lgtm', ref: 'oci://r/lgtm:1.0.0@sha256:l', configuration: 'provisioning', required: true, values: { database: 'grafana-db', ingest: { route: 'ingest-route', allow: ['payments/refunds', 'payments/cart@dev'] } } }] } }]);
  await expect(askForAccess({ draft: 'service/obs-platform', set: 'other.allow+=payments/cart' })).rejects.toThrow(/could not read the configuration other/);
});

it('finds the asks for access on a service: a pending draft adding an entry for a service that sends here and is not admitted', async () => {
  const sends = [{ service: 'payments/cart', via: 'observability.backend', admitted: false }, { service: 'payments/refunds', via: 'observability.backend', admitted: true }];
  const drafts = [{ id: 'd1', kind: 'service', name: 'obs-platform', notPublishable: 'you planned it yourself' }, { id: 'd2', kind: 'service', name: 'other' }] as never;
  vi.spyOn(api, 'blockDraftPlan').mockResolvedValue({ kind: 'service', name: 'obs-platform', base: 'configurations:\n  - name: lgtm\n    values:\n      ingest:\n        allow:\n          - payments/refunds\n', declarations: 'configurations:\n  - name: lgtm\n    values:\n      ingest:\n        allow:\n          - payments/refunds\n          - payments/cart\n' } as never);
  expect(await accessAsks('obs-platform', sends, drafts)).toEqual([{ id: 'd1', entry: 'payments/cart', notPublishable: 'you planned it yourself' }]);
  expect(await accessAsks('obs-platform', [], drafts)).toEqual([]);
  expect(keyLabel('payments/cart')).toBe('payments/cart');
});

it('folds a service from the fleet answer: each head with its parts, titles and phases, shared parts and empty needs', () => {
  const P = (entry: string, phase: string) => ({ entry, phase, provenance: 'observed', verified: true });
  const st = stackOf({
    parts: { head: { db: 'lgtm', store: 'lgtm' }, shared: { backups: ['lgtm', 'search'] }, empty: [{ configuration: 'lgtm', path: 'storage', offering: 'bucket' }] },
    configurations: { items: [{ name: 'lgtm', ref: 'oci://r/catalog/offerings/lgtm:1.0.0@sha256:a', content: { title: 'Telemetry store', properties: [], total: 0, truncated: false }, required: true, values: { count: 0, scanned: 0, truncated: false, items: [] } }, { name: 'db', ref: 'oci://r/catalog/offerings/postgresql:17@sha256:b', required: true, values: { count: 0, scanned: 0, truncated: false, items: [] } }, { name: 'telemetry', ref: 'oci://r/catalog/offerings/bucket:1.0.0@sha256:c', required: true, values: { count: 0, scanned: 0, truncated: false, items: [] } }] },
    consumedOfferings: { items: [{ offering: 'postgresql', provisioning: [P('db', 'Ready'), P('db', 'Provisioning'), P('lgtm', 'Ready')] }] },
  } as never)!;
  expect(st.heads.map((h) => [h.name, h.title, h.phase, h.parts.map((x) => `${x.name}:${x.title}:${x.phase}`)])).toEqual([
    ['lgtm', 'Telemetry store', 'Ready', ['db:postgresql:Provisioning', 'store:store:Unknown']], ['search', 'search', 'Unknown', []]]);
  expect(st.shared).toEqual([{ name: 'backups', title: 'backups', offering: '', phase: 'Unknown', heads: ['lgtm', 'search'] }]);
  // the service's other configurations of the slot's offering are what Use <existing> offers; a postgresql never fills a bucket
  expect(st.empty).toEqual([{ configuration: 'lgtm', path: 'storage', offering: 'bucket', existing: ['telemetry'] }]);
  expect(stackOf({ parts: {}, configurations: { items: [] } } as never)).toBeNull();
});

it('groups a provision\'s changes under the head each is a part of, the shared parts apart', () => {
  const c = (configuration: string, partOf = '', sharedBy?: string[]) => ({ configuration, partOf, sharedBy });
  const g = provisionGroups([c('db', 'lgtm'), c('lgtm'), c('backups', '', ['lgtm', 'search']), c('cache'), c('route', 'lgtm')], { lgtm: 'Telemetry store' });
  expect(g.heads.map((h) => [h.head, h.title, h.changes.map((x) => x.configuration)])).toEqual([['lgtm', 'Telemetry store', ['lgtm', 'db', 'route']]]);
  expect(g.shared.map((x) => x.configuration)).toEqual(['backups']);
  expect(g.alone.map((x) => x.configuration)).toEqual(['cache']);
});
