import { describe, it, expect, beforeEach, vi } from 'vitest';

const entities = vi.fn();
vi.mock('../../../lib/api.ts', () => ({ api: { fleetEntities: (p: unknown) => entities(p) } }));
const { shapeOf, sigOf, catalog } = await import('./offerings.ts');
const { resetCore } = await import('../core.ts');

const meta = (completeness = 'complete') => ({ asOf: '2026-11-30T09:40:00Z', completeness, limitations: [] });
const list = (rows: unknown[], extra: Record<string, unknown> = {}) => ({ meta: meta(), entities: rows, total: rows.length, truncated: false, ...extra });
const pg = { kind: 'offering', key: 'postgresql', label: 'postgresql', owner: 'two owners', consumers: 8, hiddenConsumers: 2, lifecycle: 'deprecated' };
const param = (p: Record<string, unknown>) => ({ configuration: 'c', required: true, sensitive: false, tier: 'contract', ...p });
const provider = { service: { label: 'postgresql' }, version: '17.0.0', publisher: 'ci@acme', digest: 'sha256:ab', snippet: { yaml: 'configurations: []\n', ref: 'oci://r/postgresql' }, parameters: [param({ path: 'size', type: 'string', enum: ['small', 'large'], default: 'small' })] };

describe('the catalog read', () => {
  beforeEach(() => { resetCore(); entities.mockReset(); });

  it('turns closed parameters into what a consumer may set, never into fixed parts', () => {
    expect(shapeOf([
      param({ path: 'size', type: 'string', enum: ['small', 'large'], default: 'small' }),
      param({ path: 'ha', type: 'boolean', tier: 'tunable' }),
      param({ path: 'storageGi', type: 'integer', minimum: 10, maximum: 1000 }),
      param({ path: 'note', type: 'string' }),
    ] as never)).toEqual({ fixed: [], tune: [
      { k: 'size', kind: 'enum', vals: ['small', 'large'], def: 'small' },
      { k: 'ha', kind: 'enum', vals: ['true', 'false'], def: undefined },
      { k: 'storageGi', kind: 'range', range: [10, 1000], def: undefined },
      { k: 'note', kind: 'any', type: 'string', def: undefined },
    ] });
  });

  it('says signed only for a verified signature', () => {
    expect([sigOf('verified'), sigOf('unsigned'), sigOf('not-checked'), sigOf()]).toEqual(['signed', 'unsigned', 'signature Unknown', 'signature Unknown']);
  });

  it('merges declared, consumable and inferred offerings and the golden paths, keeping provenance apart', async () => {
    entities.mockImplementation(async (p: Record<string, unknown>) => {
      if (p.template) return list([{ kind: 'service', key: 'http-service', label: 'http-service', owner: 'platform', created: 1, signature: 'not-checked' }], {
        inferredTemplates: { completeness: 'complete', total: 1, items: [{ name: 'springboot', entity: 'template:default/springboot', from: 'Backstage (b.example)', url: 'https://b.example/t', acceptable: true, provenance: 'inferred', source: 'bs' }] },
      });
      if (p.consumable) return list([{ ...pg, consumable: { providers: [provider], providersTotal: 1, providersTruncated: false } }]);
      if (p.declaration) return list([
        { kind: 'service', key: 'k/xbucket', label: 'xbucket', inferredOffering: { offering: 'xbucket', producer: 'crossplane', from: 'CompositeResourceDefinition xbuckets.acme.io', classes: ['small'] } },
        { kind: 'service', key: 'k/objectstore', label: 'objectstore', inferredOffering: { offering: 'objectstore', producer: 'crossplane', acceptedAs: { key: 'objectstore' } } },
      ]);
      return list([pg, { kind: 'offering', key: 'redis', label: 'redis', owner: 'infra' }]);
    });
    const c = await catalog();
    expect(c.offerings.map((o) => [o.n, o.prov, o.requestable, o.pub])).toEqual([['postgresql', 'declared', true, 'ci@acme'], ['redis', 'declared', false, 'infra'], ['xbucket', 'inferred', false, 'crossplane']]);
    expect(c.offerings[0]).toMatchObject({ v: '17.0.0', src: 'provided by postgresql', consumers: 8, hidden: 2, life: 'deprecated', snippet: { yaml: 'configurations: []\n', ref: 'oci://r/postgresql', digest: 'sha256:ab' } });
    expect(c.offerings[2]).toMatchObject({ xrd: true, src: 'xbuckets.acme.io', _muted: true, tune: [{ k: 'class', kind: 'enum', vals: ['small'] }] });
    expect(c.inferredOff).toBe(1); // the accepted one is listed once, as declared
    expect(c.golden.map((g) => [g.n, g.prov, g.sig, g.created])).toEqual([['http-service', 'declared', 'signature Unknown', 1], ['springboot', 'inferred', 'signature Unknown', 0]]);
    expect(c.partial).toBe(false);
  });

  it('marks the catalog partial when a list is partial or a read fails: a missing item is then unknown', async () => {
    entities.mockImplementation(async (p: Record<string, unknown>) => {
      if (p.consumable) throw new Error('forbidden');
      return { ...list([]), meta: meta(p.template ? 'partial' : 'complete') };
    });
    expect((await catalog()).partial).toBe(true);
  });
});
