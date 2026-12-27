import { describe, it, expect, beforeEach, vi } from 'vitest';

const entities = vi.fn();
const detail = vi.fn();
vi.mock('../../../lib/api.ts', () => ({ api: { fleetEntities: (p: unknown) => entities(p), fleetEntityDetail: (k: string, key: string) => detail(k, key) } }));
const { readInterfaces, readCanonical, groupsOf, facetsOf, bindingEdit, confOf, providedBy, choicesOf, platformFields, bindingValues, confWords } = await import('./canonical.ts');
const { resetCore } = await import('../core.ts');

const meta = (completeness = 'complete') => ({ asOf: '2026-12-07T09:00:00Z', completeness, limitations: [] });
const list = (rows: unknown[]) => ({ meta: meta(), entities: rows, total: rows.length });
const iface = { kind: 'interface', key: 'postgresql', label: 'postgresql', category: 'database', family: 'relational', canonical: { version: '1.0.0', adapters: ['postgresql-cloudnativepg'], offerings: ['postgresql'] } };
const adapter = { kind: 'adapter', key: 'postgresql-cloudnativepg', label: 'postgresql-cloudnativepg', category: 'database', family: 'relational', canonical: { version: '1.0.0', adapter: 'cloudnativepg', interface: 'postgresql', target: 'postgresql.cnpg.io/v1/Cluster', offerings: ['postgresql'] } };
const binding = (adapter: string, environment = '', state = 'conformant') => ({ adapter, environment, at: environment ? `adapters.${environment}.ref` : 'adapter', ref: `oci://r/${adapter}@sha256:a`, conformance: { state } });
const offering = (adapters: unknown[], unread = '') => ({ meta: meta(), entity: { kind: 'offering', key: 'postgresql', label: 'postgresql', implementation: { interface: { ref: 'oci://r/postgresql', name: 'postgresql', read: true }, adapters, unread, resources: { total: 0, items: [] }, portability: { portable: 0, nonPortable: 0, items: [] } } } });

describe('interfaces and adapters', () => {
  beforeEach(() => { resetCore(); entities.mockReset(); detail.mockReset(); });

  it('lists the interfaces with their category, family, adapters and offerings, and unknown when the read fails', async () => {
    entities.mockResolvedValueOnce(list([iface]));
    expect(await readInterfaces()).toEqual([{ n: 'postgresql', key: 'postgresql', v: '1.0.0', cat: 'database', fam: 'relational', adapters: ['postgresql-cloudnativepg'], offerings: ['postgresql'] }]);
    expect(entities).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['interface'] }));
    resetCore(); entities.mockRejectedValueOnce(new Error('no'));
    expect(await readInterfaces()).toBeNull();
  });

  it('reads an adapter page with only its own bindings and their conformance, from the offerings that bind it', async () => {
    entities.mockResolvedValueOnce(list([adapter]));
    detail.mockImplementation(async (k: string) => (k === 'adapter' ? { meta: meta(), entity: adapter } : offering([binding('cloudnativepg', 'prod'), binding('aws-rds', 'staging', 'unknown')])));
    const p = (await readCanonical('adapter', 'postgresql-cloudnativepg'))!;
    expect(p).toMatchObject({ kind: 'adapter', n: 'postgresql-cloudnativepg', v: '1.0.0', cat: 'database', unread: [], partial: false });
    expect(p.bindings.map((x) => [x.offering, x.b.environment, x.b.conformance.state])).toEqual([['postgresql', 'prod', 'conformant']]);
  });

  it('opens an adapter by the adapter key an offering binding links it by', async () => {
    entities.mockResolvedValueOnce(list([adapter]));
    detail.mockImplementation(async (k: string) => (k === 'adapter' ? { meta: meta(), entity: adapter } : offering([binding('cloudnativepg')])));
    expect((await readCanonical('adapter', 'cloudnativepg'))?.n).toBe('postgresql-cloudnativepg');
  });

  it('reads an interface page with every binding, and an offering whose bindings it could not read as unknown', async () => {
    entities.mockResolvedValueOnce(list([iface]));
    detail.mockImplementation(async (k: string) => (k === 'interface' ? { meta: meta(), entity: iface } : offering([], 'producers.yaml: forbidden')));
    const p = (await readCanonical('interface', 'postgresql'))!;
    expect(p.bindings).toEqual([]);
    expect(p.unread).toEqual(['postgresql']);
    expect(p.partial).toBe(true);
    resetCore(); entities.mockResolvedValueOnce(list([]));
    expect(await readCanonical('interface', 'nope')).toBeNull();
  });

  it('groups the offerings by category and family, the ones with neither last', () => {
    const g = groupsOf([{ n: 'a' }, { n: 'b', cat: 'database', fam: 'relational' }, { n: 'c', cat: 'cache' }]);
    expect(g.map((x) => [x.label, x.items.map((o) => o.n)])).toEqual([['cache', ['c']], ['database · relational', ['b']], ['', ['a']]]);
    expect(facetsOf([{ cat: 'database', fam: 'relational' }, { cat: 'cache', fam: '' }, { cat: 'database', fam: 'relational' }] as never)).toEqual({ cats: ['cache', 'database'], fams: ['relational'] });
    expect(facetsOf(null)).toEqual({ cats: [], fams: [] });
  });

  it('edits the binding of one environment, or the default adapter, through the offering edit paths', () => {
    expect(bindingEdit('prod', ' oci://r/a@sha256:b ')).toEqual({ 'adapters.prod.ref': 'oci://r/a@sha256:b' });
    expect(bindingEdit('prod', '')).toEqual({ 'adapters.prod.ref': null });
    expect(bindingEdit('', 'oci://r/a@sha256:b')).toEqual({ adapter: 'oci://r/a@sha256:b' });
  });

  it('never reads an unjudged binding as conformant', () => {
    expect(confOf('conformant')[0]).toBe('ok');
    expect(confOf(undefined)[0]).toBe('unknown');
    expect(confOf('bogus')[0]).toBe('unknown');
  });
  it('draws one node per adapter with the environments it serves and what it writes (How it is built)', () => {
    const b = (adapter: string, environment = '', target = '') => ({ ...binding(adapter, environment), target });
    const n = providedBy({ adapters: [b('cloudnativepg', '', 'postgresql.cnpg.io/v1/Cluster'), b('aws-rds', 'prod', 'rds.aws/v1/Instance'), b('cloudnativepg', 'staging', 'postgresql.cnpg.io/v1/Cluster')] as never });
    // one row per environment override (builder round 10 C26): staging on cloudnativepg is its own row, never folded in
    expect(n.map((x) => [x.adapter, x.where, x.target])).toEqual([['cloudnativepg', 'Default, every environment except prod and staging', 'postgresql.cnpg.io/v1/Cluster'], ['aws-rds', 'Override for prod', 'rds.aws/v1/Instance'], ['cloudnativepg', 'Override for staging', 'postgresql.cnpg.io/v1/Cluster']]);
    expect(n.map((x) => x.envs), 'each row\'s Change adapter edits its own environment').toEqual([[''], ['prod'], ['staging']]);
    expect(providedBy({ adapters: [{ ...b('a'), class: 'large', at: 'adapterByClass.large' }] as never })[0]).toMatchObject({ where: 'class large, every environment', envs: [] });
    expect(providedBy({ adapters: [b('a'), b('a', '', '')] as never }), 'the same adapter twice is one node').toHaveLength(1);
  });
});

describe('choicesOf (builder round 10 C21)', () => {
  const d = (n: string) => `@sha256:${n.repeat(64)}`;
  it('lists each adapter digest once, labelled with its version, two versions apart', () => {
    expect(choicesOf([
      { name: 'cloudnativepg', ref: `oci://r/cnpg:1.1.0${d('1')}` },
      { name: 'cloudnativepg', ref: `oci://r/cnpg${d('1')}`, version: '1.1.0' },
      { name: 'cloudnativepg', ref: `oci://r/cnpg${d('2')}`, version: '1.1.1' },
      { name: 'awsRds', ref: `oci://r/rds${d('3')}` },
      { name: 'cloudnativepg', ref: `oci://r/cnpg${d('2')}`, version: '1.1.1', conf: 'notConformant' },
    ], ['1.1.1', '1.1.0'])).toEqual([
      { label: 'awsRds', ref: `oci://r/rds${d('3')}`, version: '' },
      { label: 'cloudnativepg 1.1.0', ref: `oci://r/cnpg:1.1.0${d('1')}`, version: '1.1.0' },
      { label: 'cloudnativepg 1.1.1', ref: `oci://r/cnpg${d('2')}`, version: '1.1.1', conf: 'notConformant' },
    ]);
  });
  // R15-fields: two versions of one adapter in the served semver order, oldest first, never a string order
  it('orders the versions of one adapter by the served order', () => {
    const xs = ['1.10.0', '1.9.0', 'edge'].map((v, i) => ({ name: 'cnpg', ref: `oci://r/cnpg${d(String(i + 4))}`, version: v }));
    expect(choicesOf(xs, ['1.10.0', '1.9.0']).map((c) => c.version)).toEqual(['1.9.0', '1.10.0', 'edge']);
  });
  // cold test 15 C14: an option says whether it is proven, so a non-conformant adapter is never offered as fine
  it('labels each option with its conformance', async () => {
    const { choiceWord } = await import('./canonical.ts');
    expect([choiceWord({ label: 'cnpg 1.1.1', conf: 'notConformant' }), choiceWord({ label: 'cnpg 1.1.0', conf: 'conformant' }), choiceWord({ label: 'awsRds' })])
      .toEqual(['cnpg 1.1.1 · not proven: its test failed', 'cnpg 1.1.0 · proven', 'awsRds · not proven yet']);
  });
});

describe('platformFields and bindingValues (builder round 10 B6)', () => {
  it('draws the platform-owned fields, each without a default required, and writes them at the binding paths', () => {
    const s = { type: 'object', properties: { region: { type: 'string', 'x-pacto-owner': 'platform' }, tier: { type: 'string', 'x-pacto-owner': 'platform', default: 'gold' }, instanceClass: { type: 'string' } } };
    expect(platformFields(s)).toEqual({ type: 'object', properties: { region: s.properties.region, tier: s.properties.tier }, required: ['region'] });
    expect(platformFields(null)).toEqual({ type: 'object', properties: {} });
    expect(bindingValues('prod', { region: 'eu-west-1' })).toEqual({ 'adapters.prod.values.region': 'eu-west-1' });
    expect(bindingValues('', { securityGroups: ['sg-1'] })).toEqual({ 'adapterValues.securityGroups': ['sg-1'] });
  });
});

describe('confWords (builder round 10 C26)', () => {
  it('says each conformance state in plain words', () => {
    expect(['conformant', 'notConformant', 'unknown', undefined].map(confWords)).toEqual(['Proven to provide the interface', 'Not proven: its conformance test failed', 'Not proven yet: Pacto reads no conformance proof for it', 'Not proven yet: Pacto reads no conformance proof for it']);
  });
});
