import { describe, it, expect, beforeEach, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { resetCore } from '../../data/core.ts';
import { cronWords } from '../../kit/cron.ts'; // cold test 16 C7: the schedule on the reader's clock
import { load } from 'js-yaml';
import { toYaml, serviceSchema, pickMatch, codeOf, addNode, attachTargets, targetsOf, connect, changesOf, sentencesOf, uniqName, removeNode, removeEdge, ownerOf, hintOf, startBody, loadCanvas, newDrafts, saveCanvas, paletteOf, markPublished, isNew, modelOf, scopeLayout, freeCell, groundRoute, extendMinutes, CELL, defaultsOf, changeItemsOf, runWords, otherServicesOf, versionOf, secretName, withGateways, withDependencies, routeWords, connectWarn, addressesOf, tunable, attachablesOn, svcGroupOrder, routeStatus, domainWords, templateName, paletteMatch, nameRank, youGet, certHostAsk, drawnEdges, connectionsOf, seedRevision, scopePlats, placeIn, surfaceAt, surfaceOf, moveToSurface, SURFACES, NOT_CONNECTED, attachTip, attachTag, blockCodeOf, scopeState, flowOf, factOf, rankedTargets, unconnectedOf, looseOf, titled, unconnectedWords, node, tlsOf, tlsSnippet, tlsSnippets, tlsSecret, certsOf, resourceName, attachName, boxRunWords, callRange, type Canvas, type AttachPair, type CEdge, refTag } from './canvas.ts';
import { NO_PIT } from '../../kit/vocab.ts';
import type { Off, Gp } from '../../data/api/offerings.ts';
import { scene, shapeOf, SHAPE, type INode } from '../../iso/geo.ts';

// the kernel's answer for a starter catalog: a certificate attaches to a gateway, a database or a service (usually the
// gateway); backup to a database or the environment; the database takes nothing at the edge
const PAIRS: AttachPair[] = [
  { attachable: 'certificate', target: 'gateway', input: 'tls.certificate', hint: true },
  { attachable: 'certificate', target: 'postgresql', input: 'tls.certificate', environments: ['prod'] },
  { attachable: 'certificate', target: 'service', input: '' },
  { attachable: 'backup', target: 'postgresql', input: 'backupBucket', hint: true },
  { attachable: 'backup', target: 'environment', input: 'environments.dev.offerings' },
];
const off = (n: string, fam: string, extra: Partial<Off> = {}): Off => ({
  n, key: `svc:${n}`, v: '1.0.0', prov: 'declared', pub: 'platform', src: '', xrd: true, fixed: [], tune: [{ k: 'size', kind: 'enum', vals: ['s', 'm'], def: 's', p: { path: 'size', type: 'string', tier: 'tunable' } as never }], life: '', consumers: 0, hidden: 0, requestable: true, fam,
  snippet: { yaml: '', ref: `oci://reg.io/acme/${n}:1.0.0`, digest: 'sha256:d', entries: { dependency: { name: n, ref: `oci://reg.io/acme/${n}`, compatibility: '^1.0.0', required: true }, configurations: [{ name: n, ref: `oci://reg.io/acme/${n}:1.0.0@sha256:d`, required: true, values: {} }] } as never }, ...extra,
});
const OFFS = [off('postgresql', 'relational', { cat: 'data' }), off('certificate', 'certificate', { cat: 'security' }), off('backup', 'backup'), off('gateway', 'gateway', { cat: 'networking' }), off('http-route', 'route', { cat: 'networking' }), off('grpc-route', 'route')];
const empty = (): Canvas => ({ env: 'dev', nodes: [], edges: [] });
const svc = (c: Canvas, name: string, o: Partial<Parameters<typeof addNode>[1]> = {}) => addNode(c, { kind: 'service', name, start: { k: 'existing' }, ...o });
const offering = (c: Canvas, name: string, o = name) => addNode(c, { kind: 'offering', name, offering: o, values: { size: 'm' } });
const edge = (r: CEdge | { why: string }) => { if ('why' in r) throw new Error(r.why); return r; };

describe('the canvas model (#452 Lane M)', () => {
  beforeEach(() => sessionStorage.clear());

  it('lights only what the kernel says an attachable lands on, and the environment when it pairs with one', () => {
    const c = empty();
    const shop = svc(c, 'shop'), db = offering(c, 'orders-db', 'postgresql'), cert = offering(c, 'tls', 'certificate'), gw = offering(c, 'edge', 'gateway'), bk = offering(c, 'nightly', 'backup');
    expect(attachTargets(c, cert.id, PAIRS).sort()).toEqual([shop.id, db.id, gw.id].sort());
    expect(attachTargets(c, bk.id, PAIRS)).toEqual([db.id, 'env']);
    expect(attachTargets(c, shop.id, PAIRS)).toEqual([]);
    expect(attachTargets(c, 'nope', PAIRS)).toEqual([]);
    expect(targetsOf(c, 'nothing', PAIRS)).toEqual([]);
    expect(hintOf('certificate', PAIRS)).toBe('gateway');
    expect(hintOf('postgresql', PAIRS)).toBe('');
  });

  it('nothing attaches to a database the service only depends on: it holds none of its settings', () => {
    const c = empty();
    const shop = svc(c, 'shop'), bk = offering(c, 'nightly', 'backup');
    c.nodes.push({ id: 'use:shop:db', kind: 'offering', name: 'db', offering: 'postgresql', pub: true, values: {} });
    c.edges.push({ id: 'usec:shop:db', kind: 'claim', from: shop.id, to: 'use:shop:db', pub: true });
    const dep = node(c, 'use:shop:db')!;
    expect(attachTargets(c, bk.id, PAIRS)).toEqual(['env']);
    expect(attachablesOn(c, dep, PAIRS, () => true)).toEqual([]);
    expect(connect(c, bk.id, dep.id, PAIRS)).toEqual({ why: 'nightly cannot go on db: the service only depends on it and holds none of its settings. Add a postgresql of its own to put nightly on.' });
  });

  it('a certificate on a database becomes a setting of the service that claims it; one on a service is that service\'s own', () => {
    const c = empty();
    const shop = svc(c, 'shop'), db = offering(c, 'orders-db', 'postgresql'), cert = offering(c, 'tls', 'certificate');
    expect(connect(c, cert.id, db.id, PAIRS)).toEqual({ why: 'Connect a service to orders-db first: the attachment is a setting of the service that claims it.' });
    edge(connect(c, shop.id, db.id, PAIRS));
    const a = edge(connect(c, cert.id, db.id, PAIRS));
    expect(a.kind).toBe('attach');
    expect(ownerOf(c, cert.id)).toBe(shop.id); // the attachable is claimed by the same service
    const { now } = changesOf(c, OFFS, {});
    expect(now).toHaveLength(1);
    const ed = now[0].edit as Record<string, { name?: string; attachable?: string; target?: string }[]>;
    expect(ed.add_configuration_refs.map((x) => x.name)).toEqual(['orders-db', 'tls']);
    expect(ed.attach).toEqual([{ attachable: 'tls', target: 'orders-db' }]);
    // the same certificate kind on another service is that service's mounted certificate
    const other = svc(c, 'billing'), cert2 = offering(c, 'billing-tls', 'certificate');
    edge(connect(c, cert2.id, other.id, PAIRS));
    const b = changesOf(c, OFFS, {}).now.find((x) => x.name === 'billing')!.edit as Record<string, unknown[]>;
    expect(b.attach).toEqual([{ attachable: 'billing-tls', target: '' }]);
  });

  it('refuses a pair the kernel does not answer with its code, and an attachable claimed elsewhere', () => {
    const c = empty();
    const shop = svc(c, 'shop'), pay = svc(c, 'pay'), db = offering(c, 'orders-db', 'postgresql'), bk = offering(c, 'nightly', 'backup'), q = offering(c, 'jobs', 'queue'), cert = offering(c, 'tls', 'certificate');
    const r = connect(c, bk.id, shop.id, PAIRS);
    expect('why' in r && r.why).toContain('AttachmentNotAccepted');
    expect('why' in r && r.why).toContain('it attaches to postgresql or environment, and a service accepts none of it');
    expect('why' in r && r.why).toContain('shop claims none of what it attaches to yet');
    expect(connect(c, cert.id, q.id, PAIRS)).toMatchObject({ why: expect.stringContaining('queue accepts none of it') });
    // either direction: an offering drawn onto a service is the service claiming it
    const x = addNode(c, { kind: 'offering', name: 'x', offering: 'mystery' });
    expect(connect(c, x.id, shop.id, PAIRS)).toMatchObject({ kind: 'claim', from: shop.id, to: x.id });
    expect(connect(c, shop.id, x.id, PAIRS)).toMatchObject({ why: 'They are connected already.' });
    expect(connect(c, x.id, q.id, PAIRS)).toMatchObject({ why: 'x and jobs are both offerings: connect each to the service that uses it.' });
    edge(connect(c, shop.id, db.id, PAIRS));
    edge(connect(c, cert.id, pay.id, PAIRS));
    expect(connect(c, cert.id, db.id, PAIRS)).toMatchObject({ why: 'tls is claimed by pay; attach it to a block of that service, or place another certificate.' });
    expect(connect(c, pay.id, db.id, PAIRS)).toMatchObject({ why: 'orders-db is claimed by shop.' });
    expect(connect(c, shop.id, shop.id, PAIRS)).toMatchObject({ why: 'Pick two different blocks.' });
    expect(connect(c, shop.id, db.id, PAIRS)).toMatchObject({ why: 'They are connected already.' });
    const lone = offering(c, 'free', 'certificate');
    const none = connect(c, lone.id, 'env', [{ attachable: 'certificate', target: 'gateway', input: 'x' }]);
    expect(none).toMatchObject({ why: expect.stringContaining('an environment accepts none of it') });
    expect(connect(c, lone.id, 'env', [])).toMatchObject({ why: 'free does not attach to dev: only an attachable offering, such as a backup, goes on an environment.' });
    const bare = { ...empty(), nodes: [{ id: 'z', kind: 'offering' as const, name: 'z', offering: 'certificate' }] };
    expect(connect(bare, 'z', 'env', [{ attachable: 'certificate', target: 'environment', input: '' }, { attachable: 'certificate', target: 'environment', input: '' }])).toMatchObject({ kind: 'attach' });
    expect(connect(c, bk.id, 'env', [{ attachable: 'backup', target: 'nowhere', input: '' }])).toMatchObject({ why: expect.stringContaining('an environment accepts none') });
  });

  it('puts a backup dropped on a service on that service\'s data store, or offers its data stores', () => {
    const c = empty();
    const shop = svc(c, 'shop'), db = offering(c, 'orders-db', 'postgresql'), bk = offering(c, 'nightly', 'backup');
    edge(connect(c, db.id, shop.id, PAIRS)); // drawn from the database: the service claims it
    expect(edge(connect(c, shop.id, bk.id, PAIRS))).toMatchObject({ kind: 'attach', from: bk.id, to: db.id });
    const db2 = offering(c, 'audit-db', 'postgresql'), bk2 = offering(c, 'weekly', 'backup');
    edge(connect(c, shop.id, db2.id, PAIRS));
    expect(connect(c, bk2.id, shop.id, PAIRS)).toEqual({ why: 'shop has more than one block weekly attaches to: pick one.', options: [db.id, db2.id] });
    const gw = svc(c, 'gw', { gateway: true }), gw2 = svc(c, 'gw2', { gateway: true }), api = svc(c, 'api', { ports: [{ name: 'web', port: 80, protocol: 'http' }] });
    expect(connect(c, gw.id, gw2.id, PAIRS)).toMatchObject({ why: 'gw and gw2 are both gateways: route a service through one of them.' });
    expect(connect(c, gw.id, api.id, PAIRS)).toMatchObject({ kind: 'route', from: api.id, to: gw.id, port: 'web' });
  });

  // a drawn connection is never silently dropped (R15-fields): whatever the catalog holds of its offering (a full row, a row
  // read without its snippet, no row at all), every claim, route and changed published block is in the edit, named, so
  // the kernel's plan either plans it or refuses it in words
  it('writes every drawn connection into the edit, whatever the catalog holds of its offering', () => {
    const bare = (o: Off): Off => ({ ...o, snippet: undefined, ref: undefined });
    const catalogs: [string, Off[]][] = [['full rows', OFFS], ['rows with no snippet', OFFS.map(bare)], ['no rows', []]];
    for (const [what, offs] of catalogs) {
      const c = empty();
      const api = svc(c, 'api', { ports: [{ name: 'web', port: 80, protocol: 'http' }, { name: 'rpc', port: 90, protocol: 'grpc' }] }), gw = svc(c, 'edge', { gateway: true }), gw2 = svc(c, 'inner', { gateway: true });
      edge(connect(c, api.id, gw.id, PAIRS, 'web'));
      edge(connect(c, api.id, gw2.id, PAIRS, 'rpc'));
      edge(connect(c, api.id, offering(c, 'orders-db', 'postgresql').id, PAIRS));
      c.nodes.push({ id: 'use:api:cache', kind: 'offering', name: 'cache', offering: 'redis', pub: true, changed: true, values: { size: 'm' } });
      c.edges.push({ id: 'usec:api:cache', kind: 'claim', from: api.id, to: 'use:api:cache', pub: true });
      const ed = changesOf(c, offs, {}).now.find((x) => x.name === 'api')!.edit as Record<string, { name: string; ref: string }[]>;
      expect(ed.add_configuration_refs.map((x) => x.name).sort(), what).toEqual(['cache', 'grpc-route-inner-rpc', 'http-route-edge-web', 'orders-db']);
      for (const x of ed.add_configuration_refs) expect(x.ref, `${what}: ${x.name} names what it consumes`).toBeTruthy();
    }
  });

  it('routes a service through a gateway service by one of its interfaces, as an http or grpc route', () => {
    const c = empty();
    const gw = svc(c, 'edge-gw', { gateway: true }), api = svc(c, 'api', { start: { k: 'scratch' }, ports: [{ name: 'web', port: 8080, protocol: 'http' }, { name: 'rpc', port: 9090, protocol: 'grpc' }] }), bare = svc(c, 'bare');
    expect(connect(c, bare.id, gw.id, PAIRS)).toMatchObject({ why: expect.stringContaining('bare declares no HTTP or gRPC interface') });
    // an interface with no port: the refusal names the field to add
    const noport = svc(c, 'noport', { ports: [{ name: 'api', port: 0, protocol: 'http' }] });
    expect(connect(c, noport.id, gw.id, PAIRS)).toMatchObject({ why: expect.stringContaining('Add port: <number> to interfaces.api in noport\'s pacto.yaml') });
    expect(edge(connect(c, api.id, gw.id, PAIRS)).port).toBe('web');
    expect(connect(c, api.id, gw.id, PAIRS, 'rpc')).toMatchObject({ why: 'They are connected already.' });
    const c2 = empty();
    const g2 = svc(c2, 'edge-gw', { gateway: true }), a2 = svc(c2, 'api', { ports: [{ name: 'rpc', port: 9090, protocol: 'grpc' }] });
    edge(connect(c2, a2.id, g2.id, PAIRS, 'rpc'));
    const ed = changesOf(c2, OFFS, {}).now[0].edit as Record<string, { name: string; values: Record<string, unknown> }[]>;
    expect(ed.add_configuration_refs[0]).toMatchObject({ name: 'grpc-route-edge-gw-rpc', values: { gateway: 'edge-gw', interface: 'rpc', visibility: 'public' } });
    // r5 B4: never a host with no domain; the public address is the service under the gateway's base domain
    expect(ed.add_configuration_refs[0].values.host, 'no base domain read: no host guessed').toBeUndefined();
    c2.scope = 'api';
    const at = (where: Parameters<typeof changesOf>[3]) => changesOf(c2, OFFS, {}, where).now[0].edit as Record<string, Record<string, unknown>[]>;
    // R15-fields: the addresses the server's host rule serves for api through edge-gw (GET /api/fleet/gateway-fit)
    const doms = { 'edge-gw': { owner: 'team-b', envs: ['test', 'prod'], domains: { test: 'test.apps.example.io', prod: 'apps.example.io' }, addresses: [{ env: 'test', host: 'api.test.apps.example.io' }, { env: 'prod', host: 'api.prod.apps.example.io' }], address: 'api.test.apps.example.io' } };
    // cold test 11 B2: the route's host is set once in the contract (no tier says tunable), so it is one address in every
    // environment and no environment's values file sets it: TierNotTunable made the published contract invalid
    const ed2 = at({ envs: ['test', 'prod'], declared: ['test'], gws: doms });
    expect((ed2.add_configuration_refs[0].values as Record<string, unknown>).host).toBe('api.test.apps.example.io');
    expect(ed2.set_environment_values, 'no environment sets a field the contract sets once').toBeUndefined();
    expect(ed2.add_environments).toBeUndefined();
    const same = at({ envs: ['test', 'prod'], declared: [], gws: { 'edge-gw': { ...doms['edge-gw'], domains: { test: 'apps.example.io', prod: 'apps.example.io' }, address: 'api.apps.example.io' } } });
    expect((same.add_configuration_refs[0].values as Record<string, unknown>).host, 'one host under the one base domain').toBe('api.apps.example.io');
    expect(same.set_environment_values).toBeUndefined();
    // an offering that marks host tunable gives each environment its own host (<service>.<env>.<base>, cold test 10 C16)
    const TUN = OFFS.map((o) => (o.n === 'grpc-route' ? { ...o, tune: [...o.tune.filter((t) => t.k !== 'host'), { k: 'host', kind: 'any' as const, p: { tier: 'tunable' } as never }] } : o));
    const atT = (where: Parameters<typeof changesOf>[3]) => changesOf(c2, TUN, {}, where).now[0].edit as Record<string, Record<string, unknown>[]>;
    const t2 = atT({ envs: ['test', 'prod'], declared: ['test'], gws: doms });
    expect(t2.set_environment_values, 'prod has its own address').toEqual([{ environment: 'prod', configuration: 'grpc-route-edge-gw-rpc', values: { host: 'api.prod.apps.example.io' } }]);
    expect(t2.add_environments, 'an environment the contract lacks is declared with its values file').toEqual([{ name: 'prod', file: 'environments/prod.yaml' }]);
    c2.edges[0].hosts = { prod: 'rpc.example.io' };
    expect(atT({ envs: ['test', 'prod'], declared: ['test', 'prod'], gws: doms }).set_environment_values, 'an address edited for one environment').toEqual([{ environment: 'prod', configuration: 'grpc-route-edge-gw-rpc', values: { host: 'rpc.example.io' } }]);
    expect((at({ envs: ['test', 'prod'], declared: ['test', 'prod'], gws: doms }).add_configuration_refs[0].values as Record<string, unknown>).host, 'the address a person set serves every environment').toBe('rpc.example.io');
    // a catalog with no grpc-route row still writes the route, named by the bare offering name, for the kernel to judge
    expect((changesOf(c2, OFFS.filter((o) => o.n !== 'grpc-route'), {}).now[0].edit as Record<string, Record<string, unknown>[]>).add_configuration_refs[0]).toMatchObject({ name: 'grpc-route-edge-gw-rpc', ref: 'grpc-route', values: { gateway: 'edge-gw', interface: 'rpc' } });
    expect(sentencesOf(c2)).toEqual(['api is reached through edge-gw on its rpc interface']);
  }, 10_000);

  it('plans a new service from its start now and its edges once it is published; a call waits for the callee\'s ref', () => {
    const c = empty();
    const app = svc(c, 'app', { start: { k: 'scratch' }, owner: 'payments', ports: [{ name: 'api', port: 8080, protocol: 'http' }] });
    const db = offering(c, 'app-db', 'postgresql');
    edge(connect(c, app.id, db.id, PAIRS));
    const old = svc(c, 'old'), ledger = svc(c, 'ledger');
    edge(connect(c, old.id, app.id, PAIRS));
    edge(connect(c, old.id, ledger.id, PAIRS));
    let r = changesOf(c, OFFS, { ledger: 'oci://reg.io/acme/ledger:1.0.0' });
    expect(r.now).toEqual([{ kind: 'service', name: 'app', owner: 'payments', start: { scratch: { interfaces: [{ name: 'api', port: 8080, protocol: 'http' }] } }, origin: 'canvas' }]);
    expect(r.later.map((x) => x.name)).toEqual(['app', 'old']);
    expect(sentencesOf(c)).toContain('Create service app from scratch, owned by payments');
    expect(sentencesOf(c)).toContain('old calls app and restarts when you publish');
    markPublished(c, [app.id]);
    expect(isNew(app)).toBe(false);
    r = changesOf(c, OFFS, { app: 'oci://reg.io/acme/app:0.1.0', ledger: 'oci://reg.io/acme/ledger:1.0.0' });
    expect(r.now.map((x) => x.name)).toEqual(['app']);
    expect(c.nodes.find((n) => n.id === db.id)?.pub).toBeFalsy();
    markPublished(c, []);
    expect(changesOf(c, OFFS, {}).now).toEqual([]);
    expect(c.nodes.find((n) => n.id === db.id)?.pub).toBe(true);
    expect(sentencesOf(c)).toEqual([]);
  });

  it('a claim of an offering read without its consume entries names the reference its snippet pins, with the app\'s env names', () => {
    const c = empty();
    const shop = svc(c, 'shop'), db = offering(c, 'db', 'postgresql');
    const e = edge(connect(c, shop.id, db.id, PAIRS));
    e.env = { DATABASE_URL: 'DB_URL', password: '' };
    const bare = OFFS.map((o) => ({ ...o, snippet: o.snippet ? { ...o.snippet, entries: undefined } : undefined }));
    expect((changesOf(c, bare, {}).now[0].edit as Record<string, unknown[]>).add_configuration_refs).toEqual([{ ref: 'oci://reg.io/acme/postgresql:1.0.0', required: true, values: { size: 'm' }, name: 'db', env: { DATABASE_URL: 'DB_URL' } }]);
    // with no snippet at all it is named as drawn, by the offering's name, for the kernel to judge
    expect((changesOf(c, bare.map((o) => ({ ...o, snippet: undefined })), {}).now[0].edit as Record<string, unknown[]>).add_configuration_refs).toEqual([{ ref: 'postgresql', required: true, values: { size: 'm' }, name: 'db', env: { DATABASE_URL: 'DB_URL' } }]);
    // and so does a route through a gateway
    const gw = svc(c, 'edge-gw', { gateway: true }); shop.ports = [{ name: 'api', port: 8080, protocol: 'http' }];
    edge(connect(c, shop.id, gw.id, PAIRS));
    const route = (changesOf(c, bare, {}).now[0].edit as Record<string, { name: string; ref: string }[]>).add_configuration_refs.find((x) => x.name === 'http-route-edge-gw-api');
    expect(route?.ref).toBe('oci://reg.io/acme/http-route:1.0.0');
  });

  it('writes every start as the kernel takes it', () => {
    const ports = [{ name: 'api', port: 8080, protocol: 'http' as const }];
    expect(startBody({ id: 'a', kind: 'service', name: 'a', start: { k: 'golden-path', ref: 'oci://r/gp', gp: 'gp' } })).toEqual({ golden_path: 'oci://r/gp' });
    expect(startBody({ id: 'a', kind: 'service', name: 'a', start: { k: 'workload', workload: 'shop/Deployment/a' } })).toEqual({ workload: 'shop/Deployment/a' });
    expect(startBody({ id: 'a', kind: 'service', name: 'a', start: { k: 'repo', dir: 'svc/a' } })).toEqual({ scratch: { dir: 'svc/a' } });
    expect(startBody({ id: 'a', kind: 'service', name: 'a', start: { k: 'external', identity: 'stripe' }, ports })).toEqual({ external: { identity: 'stripe', interfaces: ports } });
    expect(startBody({ id: 'a', kind: 'service', name: 'a', start: { k: 'existing' } })).toBeUndefined();
    const c = empty();
    for (const [k, s] of [['golden-path', { k: 'golden-path', ref: 'oci://r/gp', gp: 'web' }], ['workload', { k: 'workload', workload: 'w' }], ['repo', { k: 'repo', dir: 'd' }], ['external', { k: 'external', identity: 'stripe' }]] as const) svc(c, k, { start: s });
    expect(changesOf(c, OFFS, {}).now.map((x) => x.kind)).toEqual(['golden-path', 'service', 'service', 'service']);
    expect(sentencesOf(c)).toEqual(['Create service golden-path from a golden path web', 'Create service workload from a running workload', 'Create service repo from a repository folder', 'Create service external as an external system']);
  });

  it('removes a block with its edges, and names blocks once', () => {
    const c = empty();
    const a = svc(c, 'a'), b = svc(c, 'b'), db = offering(c, 'db', 'postgresql');
    const e = edge(connect(c, a.id, b.id, PAIRS));
    edge(connect(c, a.id, db.id, PAIRS));
    expect(sentencesOf(c)).toEqual(['Add a postgresql database named db for a', 'a calls b and restarts when you publish']);
    removeEdge(c, e.id);
    removeNode(c, a.id);
    expect(c.edges).toEqual([]);
    expect(sentencesOf(c)).toEqual(['db waits for a service to use it']);
    expect(uniqName(c, 'b')).toBe('b-2');
    expect(uniqName(c, 'My Service!')).toBe('my-service');
    expect(uniqName(c, '!!!')).toBe('block');
    expect(connect(c, 'gone', b.id, PAIRS)).toMatchObject({ why: 'Pick two different blocks.' });
  });

  it('keeps a draft with its newest 20 undo steps, so a reload undoes what came before it (cold test 6, C4)', () => {
    const c = empty(); svc(c, 'a');
    const steps = Array.from({ length: 25 }, (_, i) => `step-${i}`);
    saveCanvas(c, steps);
    const d = loadCanvas('dev');
    expect(d.undo).toEqual(steps.slice(-20));
    saveCanvas({ ...d, undo: undefined });
    expect(loadCanvas('dev').undo, 'a save with no steps keeps none').toBeUndefined();
    saveCanvas({ ...empty(), id: d.id });
  });

  it('keeps one draft per service in this browser, whatever environment shows it; a draft that does not parse starts over (cold test 5 B1)', () => {
    const c = empty(); svc(c, 'a');
    saveCanvas(c);
    expect(loadCanvas('dev').nodes.map((n) => n.name)).toEqual(['a']);
    // the environment read late (or picked) shows the same draft: it is no part of the key
    expect(loadCanvas('prod')).toMatchObject({ env: 'prod', id: loadCanvas('dev').id });
    expect(loadCanvas('prod').nodes.map((n) => n.name)).toEqual(['a']);
    // kept where a new tab or a browser opened again reads it, as the publishes are
    // R5-14 (RC46): in the one draft store, kind canvas, filed under its id with the service it edits as its object
    expect(sessionStorage.length).toBe(0);
    // filed under its object, source and base (item 11; R12-06): the key names kind canvas and the service it edits, never
    // the canvas id
    const k = Object.keys(localStorage).find((x) => x.startsWith('pacto.draft:') && x.includes(JSON.stringify(['canvas', 'a']).slice(0, -1)));
    expect(k).toBeTruthy();
    expect(Object.keys(localStorage).some((x) => x.includes(String(loadCanvas('dev').id))), 'no key names the canvas id').toBe(false);
    expect(JSON.parse(localStorage.getItem(k!)!).target.kind).toBe('service');
    expect(loadCanvas('dev', 'other').nodes, 'another service starts empty').toEqual([]);
    saveCanvas({ ...empty(), id: loadCanvas('dev').id });
    expect(Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:'))).toEqual([]);
    localStorage.setItem('pacto-canvas-draft', '{nope');
    expect(loadCanvas('dev').nodes).toEqual([]);
    saveCanvas(null);
  });

  it('U29: with no service named nothing is resumed on its own, and each unfinished new service is offered to continue', () => {
    localStorage.clear();
    const n = loadCanvas('dev', 'refund-notes', 'a');
    n.nodes.push({ id: 'new:refund-notes', kind: 'service', name: 'refund-notes', start: { k: 'scratch' } } as never); saveCanvas(n);
    expect(loadCanvas('dev', '', 'a').nodes, 'Build a service opens on Which service?').toEqual([]);
    expect(newDrafts('a')).toEqual(['refund-notes']);
    expect(newDrafts('b'), 'another person sees none of it').toEqual([]);
    expect(loadCanvas('dev', 'refund-notes', 'a').nodes.map((x) => x.name), 'Continue opens it').toEqual(['refund-notes']);
    localStorage.clear();
  });

  it('keeps each person\'s draft apart: another person in this browser opens their own, never the first one\'s changes (cold test 8 C3)', () => {
    localStorage.clear();
    const a = loadCanvas('dev', 'svc', 'alice@example.com'); svc(a, 'cache'); saveCanvas(a);
    expect(loadCanvas('dev', 'svc', 'alice@example.com')).toMatchObject({ id: a.id, by: 'alice@example.com' });
    const p = loadCanvas('dev', 'svc', 'pat@example.com');
    expect(p, 'pat finds nothing he did not add').toMatchObject({ by: 'pat@example.com', nodes: [], edges: [] });
    expect(p.id).not.toBe(a.id);
    svc(p, 'redis'); saveCanvas(p);
    expect(loadCanvas('dev', 'svc', 'alice@example.com').nodes.map((n) => n.name), 'and his never lands in hers').toEqual(['cache']);
    // a draft kept before drafts named their person is taken by whoever opens it
    localStorage.setItem('pacto-canvas-draft', JSON.stringify({ old: { id: 'old', env: 'dev', scope: 'svc', nodes: a.nodes, edges: [] } }));
    expect(loadCanvas('dev', 'svc', 'carol@example.com')).toMatchObject({ id: 'old', by: 'carol@example.com' });
    localStorage.clear();
  });

  it('keeps each draft apart, so a refresh, an environment switch or a rename never writes over another (cold test 1 B7)', () => {
    localStorage.clear();
    // a new service started at Build a service: its draft is filed under its own id
    const mine = loadCanvas('dev', '');
    const n = addNode(mine, { kind: 'service', name: 'svc', start: { k: 'scratch' }, owner: '' });
    mine.scope = n.name; saveCanvas(mine);
    // a seed of another service's builder saves its own draft; the same service in another environment is the same draft
    const other = loadCanvas('dev', 'payments'); svc(other, 'payments'); saveCanvas(other);
    const prod = loadCanvas('prod', 'svc'); expect(prod).toMatchObject({ id: mine.id, env: 'prod' }); saveCanvas(prod);
    expect(loadCanvas('dev', 'svc').nodes.map((x) => x.name), 'the new service is still there').toEqual(['svc']);
    // Build a service with nothing picked (the page read again, or the person came back) asks Which service? and offers the
    // unpublished new service to continue (U29), never resumes it on its own
    expect(loadCanvas('dev', '').nodes).toEqual([]);
    expect(newDrafts()).toEqual(['svc']);
    // renamed, it stays one draft under the same id
    const again = loadCanvas('dev', 'svc'); again.nodes[0].name = 'invoices'; again.scope = 'invoices'; saveCanvas(again);
    expect(loadCanvas('dev', 'svc').nodes, 'no copy under the old name').toEqual([]);
    expect(loadCanvas('dev', 'invoices').id).toBe(mine.id);
    // once published, Build a service starts empty again, and the draft is cleared (RC46, V02): the service's page
    // draws what is published, with no draft left to continue
    const pub = loadCanvas('dev', 'invoices'); markPublished(pub, []); saveCanvas(pub);
    expect(loadCanvas('dev', '').nodes).toEqual([]);
    expect(loadCanvas('dev', 'invoices').nodes).toEqual([]);
    // removed, it ends
    saveCanvas({ ...pub, nodes: [], edges: [] });
    expect(loadCanvas('dev', 'invoices').nodes).toEqual([]);
    expect(loadCanvas('dev', 'payments').nodes, 'the other draft is untouched').toHaveLength(1);
    localStorage.clear();
  });

  it('lists every catalog offering and golden path, grouped, and says which are not offered yet', () => {
    const gps: Gp[] = [{ n: 'http-service', key: 'svc:gp', v: '1', prov: 'declared', pub: 'p' }, { n: 'found', key: 'k', v: '', prov: 'inferred', pub: 'p' }];
    const p = paletteOf([...OFFS, off('redis', 'keyValue', { prov: 'inferred', cat: 'cache-things' })], gps);
    expect(p.map((x) => `${x.group}/${x.label}${x.muted ? ' (' + x.muted + ')' : ''}`)).toEqual([
      'Data/backup', 'Data/postgresql', 'Data/redis (not offered yet)', 'Golden paths/found (not accepted yet)', 'Golden paths/http-service',
      'Security/certificate', 'Traffic/gateway', 'Traffic/grpc-route', 'Traffic/http-route',
    ]);
  });

  it('shows the draft in the Code view as YAML with the CLI and MCP calls that plan and publish it', () => {
    expect(toYaml({ kind: 'service', name: 'svc', start: { scratch: { interfaces: [{ name: 'api', port: 8080, protocol: 'http' }] } }, edit: { attach: [] }, owner: '', on: 'yes', ratio: '1.5', host: 'a: b', x: null, o: {} })).toBe(
      'kind: service\nname: svc\nstart:\n  scratch:\n    interfaces:\n      - name: api\n        port: 8080\n        protocol: http\nedit:\n  attach: []\nowner: ""\non: "yes"\nratio: "1.5"\nhost: "a: b"\nx: null\no: {}');
    expect(toYaml([])).toBe('[]');
    expect(toYaml({})).toBe('{}');
    expect(toYaml(['a', 1])).toBe('- a\n- 1');
    const k = codeOf('dev', [{ kind: 'service', name: 'svc', start: { scratch: {} } }, { kind: 'service', name: 'svc', edit: { attach: [] } }] as never);
    expect(k.files.map((f) => f.name)).toEqual(['01-service-svc.yaml', '02-service-svc.yaml']);
    expect(k.cmd).toContain("pacto block plan service/svc --start '{\"scratch\":{}}' -o json > plan-1.json");
    expect(k.cmd).toContain('pacto block publish --plan plan-1.json --plan plan-2.json --change-set <id>');
    expect(k.mcp).toContain('pacto_block_publish');
    expect(codeOf('shop', []).files[0].name).toBe('changes.yaml');
  });

  it('lays one service on the ground: callers behind, what it calls to its right, what it uses in front, attachments in front of those', () => {
    const c = empty();
    const a = svc(c, 'a'), caller = svc(c, 'caller'), b = svc(c, 'b'), ext = svc(c, 'stripe', { start: { k: 'external', identity: 'stripe' } });
    const db = offering(c, 'db', 'postgresql'), bk = offering(c, 'nightly', 'backup'), lone = offering(c, 'tls', 'certificate');
    edge(connect(c, a.id, db.id, PAIRS)); edge(connect(c, caller.id, a.id, PAIRS)); edge(connect(c, a.id, b.id, PAIRS)); edge(connect(c, bk.id, db.id, PAIRS));
    expect([modelOf(a, OFFS), modelOf(ext, OFFS), modelOf(db, OFFS), modelOf(lone, OFFS)]).toEqual(['service', 'external', 'offering-database', 'offering-certificate']);
    const at = scopeLayout(c, a.id);
    // on the isometric view a level row keeps x + y, and x - y runs left to right
    const up = (id: string) => at[id].x + at[id].y, right = (id: string) => at[id].x - at[id].y;
    expect(at[a.id]).toEqual({ x: 0, y: 0 });
    expect(up(caller.id), 'a caller stands above').toBeLessThan(0);
    expect(right(b.id), 'what it calls stands to its right').toBeGreaterThan(0);
    expect(up(db.id), 'what it uses stands below').toBeGreaterThan(0);
    expect(up(bk.id), 'a backup just below its database').toBeGreaterThan(up(db.id));
    expect(right(lone.id), 'not connected yet: to its left').toBeLessThan(0);
    const pts = Object.values(at);
    expect(new Set(pts.map((p) => `${p.x},${p.y}`)).size, 'no two models share a cell').toBe(pts.length);
    expect(Object.keys(scopeLayout(c, 'none')).length, 'no scope yet: a grid').toBe(c.nodes.length);
    expect(freeCell({ x: 0.4, y: 0 }, [{ x: 0, y: 0 }])).not.toEqual({ x: 0, y: 0 });
    expect(freeCell({ x: 9, y: 9 }, [{ x: 0, y: 0 }])).toEqual({ x: 9, y: 9 });
    // a straight route that would cross the model between the ends bends around it
    expect(groundRoute({ x: 0, y: 0 }, { x: 6, y: 0 }, [{ x: 3, y: 0 }]).some((p) => p[1] !== 0), 'it bends').toBe(true);
    expect(groundRoute({ x: 0, y: 0 }, { x: 6, y: 0 }, []).every((p) => p[1] === 0)).toBe(true);
  });

  it('cold test 5 M2: each Add list entry says what it is from catalog data, so cache and redis read apart', () => {
    expect(factOf({ n: 'backup' }, PAIRS)).toMatch(/^attaches to /);
    expect(factOf({ n: 'cache', iface: 'cache', owner: 'platform' }, PAIRS)).toBe('Pick it when the service needs one of its own: the platform creates one for each service that uses it');
    // U41: beside shared gateways a gateway offering says it makes a new one, never the way to route through a shared one
    expect(factOf({ n: 'gateway', fam: 'gateway', iface: 'gateway' }, PAIRS, true)).toBe('Creates a new gateway of your own. To route through a shared one, pick it under Shared gateways');
    expect(factOf({ n: 'gateway', fam: 'gateway', iface: 'gateway' }, PAIRS)).toBe('Pick it when the service needs one of its own: the platform creates one for each service that uses it');
    expect(factOf({ n: 'redis', owner: 'infra-data' }, PAIRS)).toBe('Pick it to share the one infra-data runs with every service that uses it');
  });

  it('cold test 5 C3: every block stands by the way traffic flows: a shared gateway, routed to or named by a route, stands with what calls the service', () => {
    const c = empty();
    const a = svc(c, 'a', { ports: [{ name: 'web', port: 80, protocol: 'http' }] }), b = svc(c, 'b'), gw = svc(c, 'edge', { gateway: true }), gw2 = svc(c, 'edge2', { gateway: true });
    const route = offering(c, 'r', 'http-route'); route.values = { gateway: 'edge2' };
    edge(connect(c, a.id, gw.id, PAIRS)); edge(connect(c, a.id, b.id, PAIRS)); edge(connect(c, a.id, route.id, PAIRS));
    expect(flowOf(c.edges.find((e) => e.kind === 'route')!), 'traffic flows from the gateway into the service').toEqual([gw.id, a.id]);
    const at = scopeLayout(c, a.id), up = (id: string) => at[id].x + at[id].y, right = (id: string) => at[id].x - at[id].y;
    for (const g of [gw, gw2]) { expect(up(g.id), `${g.name} stands above, with what calls it`).toBeLessThan(0); expect(right(g.id), `${g.name} never on the side of what it calls`).toBeLessThanOrEqual(0); }
    expect(right(b.id), 'what it calls stays to its right').toBeGreaterThan(0);
  });

  it('detaches a published connection and writes a published offering again with changed values, as edits of its service', () => {
    const c = empty();
    const a = svc(c, 'a'), b = svc(c, 'b', { pub: true }), db = offering(c, 'db', 'postgresql');
    a.pub = true; db.pub = true;
    const claim = edge(connect(c, a.id, db.id, PAIRS)), call = edge(connect(c, a.id, b.id, PAIRS));
    claim.pub = true; call.pub = true;
    expect(changesOf(c, OFFS, {}).now, 'nothing changed').toEqual([]);
    db.changed = true; db.values = { size: 's' };
    const w = changesOf(c, OFFS, {}).now[0] as { edit: Record<string, unknown[]> };
    expect(w.edit.remove_configuration_refs).toEqual(['db']);
    expect((w.edit.add_configuration_refs[0] as { name: string }).name).toBe('db');
    expect(sentencesOf(c)).toContain('Changes the settings of db');
    // B5: a published connection renamed is written again with its names, and a value change keeps them
    claim.env = { uri: 'DB_URL' };
    const r = changesOf(c, OFFS, {}).now[0] as { edit: Record<string, unknown[]> };
    expect((r.edit.add_configuration_refs[0] as { env?: Record<string, string> }).env).toEqual({ uri: 'DB_URL' });
    removeEdge(c, claim.id); removeEdge(c, call.id);
    const x = changesOf(c, OFFS, {}).now[0] as { edit: Record<string, unknown[]> };
    expect(x.edit.remove_dependencies).toEqual(['b']);
    expect(sentencesOf(c)).toEqual(expect.arrayContaining(['a stops using db', 'a stops calling b']));
    markPublished(c, []);
    expect(c.gone, 'published: nothing left to detach').toEqual([]);
  });

  it('extends a preview past its current end, never to an end earlier than it has', () => {
    const now = Date.parse('2026-12-14T12:00:00Z');
    expect(extendMinutes('2026-12-14T15:30:00Z', now, 120)).toBe(330);
    expect(extendMinutes('2026-12-14T11:00:00Z', now, 120), 'already past its end: from now').toBe(120);
    expect(extendMinutes(undefined, now, 120)).toBe(120);
    // R17-31 (RC102): Extend 2 h from 17:31 ends at 19:31, never 19:32: the minutes left round, never round up
    expect(extendMinutes('2026-12-14T17:31:00Z', Date.parse('2026-12-14T15:31:40Z'), 120)).toBe(239);
  });

  // cold test 1 (2026-12-14)
  it('C5: a new block starts at its defaults with the smallest size class its enum offers', () => {
    const pg = off('postgresql', 'relational', { tune: [{ k: 'class', kind: 'enum', vals: ['large', 'medium', 'small'], def: 'large' }, { k: 'version', kind: 'enum', vals: ['16', '17'], def: '17' }, { k: 'note', kind: 'any' }] });
    expect(defaultsOf(pg)).toEqual({ class: 'small', version: '17' });
  });

  it('R15-forms: a block whose offering gives a service no configuration to name is planned as drawn, by its name, so the kernel judges it', () => {
    const env = off('environment-cloud', 'environment', { snippet: undefined, tune: [], requestable: false });
    const c = empty();
    const shop = addNode(c, { kind: 'service', name: 'shop', start: { k: 'existing' }, pub: true });
    const n = addNode(c, { kind: 'offering', name: 'environment-cloud', offering: 'environment-cloud', values: {} });
    c.edges.push({ id: 'cl-env', kind: 'claim', from: shop.id, to: n.id });
    expect(changesOf(c, [env], {}).now[0].edit).toEqual({ add_configuration_refs: [{ ref: 'environment-cloud', required: true, name: 'environment-cloud' }] });
    // by its reference when the catalog names one
    expect((changesOf(c, [{ ...env, ref: 'oci://reg.io/acme/environment-cloud:1.0.0' }], {}).now[0].edit as Record<string, { ref: string }[]>).add_configuration_refs[0].ref).toBe('oci://reg.io/acme/environment-cloud:1.0.0');
  });

  it('R15-forms: a call names the called service by its published reference, else by name (the kernel resolves or refuses it); a service drawn new waits', () => {
    const c = empty();
    const me = addNode(c, { kind: 'service', name: 'shop', start: { k: 'existing' }, pub: true });
    const them = addNode(c, { kind: 'service', name: 'ledger', start: { k: 'existing' }, pub: true });
    c.edges.push({ id: 'e1', kind: 'dep', from: me.id, to: them.id } as CEdge);
    expect(changesOf(c, [], {}).now[0].edit).toEqual({ add_dependencies: [{ name: 'ledger', required: true }] });
    expect(changesOf(c, [], { ledger: 'oci://r/ledger:2.1.0@sha256:1' }, undefined, { '2.1.0': '^2.0.0' }).now[0].edit).toEqual({ add_dependencies: [{ name: 'ledger', ref: 'oci://r/ledger:2.1.0@sha256:1', required: true, compatibility: '^2.0.0' }] });
    const fresh = addNode(c, { kind: 'service', name: 'ledger-2', start: { k: 'scratch' } });
    c.edges = [{ id: 'e2', kind: 'dep', from: me.id, to: fresh.id } as CEdge];
    const x = changesOf(c, [], {});
    expect(x.now.some((ch) => ch.name === 'shop'), 'it waits for the new service').toBe(false);
    expect(x.later.map((ch) => ch.name)).toEqual(['shop']);
  });

  it('C1, cold test 11 C17: one person action is one item in Your changes; a claim says the environments it reaches', () => {
    const c = empty();
    const a = svc(c, 'a'), db = offering(c, 'db', 'postgresql'), cert = offering(c, 'tls', 'certificate');
    edge(connect(c, a.id, db.id, PAIRS)); edge(connect(c, cert.id, db.id, PAIRS));
    const items = changeItemsOf(c, ['test', 'prod']);
    // the new block and the connection that adds it are one action, and the attachment and the claim it brings are one
    expect(items.map((i) => i.text)).toEqual(['Add a postgresql database named db for a in test and prod', 'db gets a certificate named tls']);
    expect(sentencesOf(c)).toEqual(['Add a postgresql database named db for a', 'db gets a certificate named tls']);
    // C2: the name is said once when it is the offering's own
    const c2 = empty(), s2 = svc(c2, 'payments-webhooks'), pg = offering(c2, 'postgresql');
    edge(connect(c2, s2.id, pg.id, PAIRS));
    expect(changeItemsOf(c2, ['test', 'prod']).map((i) => i.text)).toEqual(['Add a postgresql database for payments-webhooks in test and prod']);
    // a block already published that a service starts using is one step
    pg.pub = true;
    expect(changeItemsOf(c2, ['test', 'prod']).map((i) => i.text)).toEqual(['payments-webhooks gets a postgresql database in test and prod']);
  });

  it('B1: says it runs today only when a target runs it', () => {
    expect(runWords({ pub: true, running: true })).toBe('It runs today');
    expect(runWords({ pub: true, running: false })).toBe('Published, not running yet');
    expect(runWords({ pub: true, running: false, claimed: true })).toBe('Requested: it is created where its service runs');
    expect(runWords({ pub: false, running: false })).toBe('A draft: nothing runs until you publish');
    // cold test 3, C3: a block of a version published and not delivered never runs today, though its service does
    expect(runWords({ pub: true, running: true, undelivered: '1.9.0' })).toBe('Published in 1.9.0, not delivered yet');
  });

  it('C1/B6: Other services lists shared gateways first, and never a name an offering carries or a raw key', () => {
    const l = otherServicesOf(['zeta', 'certificate', 'k8s:5b0c6c3e/cache-x', 'edge-gateway', 'alpha', 'me', 'placed'], OFFS, ['edge-gateway'], 'me', ['placed']);
    expect(l).toEqual([{ n: 'edge-gateway', gw: true }, { n: 'alpha', gw: false }, { n: 'zeta', gw: false }]);
  });

  it('B6: a route\'s gateway field picks from the shared gateways', () => {
    const s = { type: 'object', properties: { host: { type: 'string' }, gateway: { type: 'string' } } };
    expect(withGateways(s, ['edge-gateway']).properties!.gateway.enum).toEqual(['edge-gateway']);
    expect(withGateways(s, []).properties!.gateway.enum).toBeUndefined();
    // cold test 3, C8: the gateway comes first in the form, since what it covers depends on it
    expect(Object.keys(withGateways(s, ['edge-gateway']).properties!)[0]).toBe('gateway');
  });

  it('C8: a field that names another configuration picks from the ones that exist, from the schema\'s dependency', () => {
    const tune = [{ k: 'auth.policy', kind: 'any' as const, p: { configuration: 'r', path: 'auth.policy', tier: 'contract' as const, dependency: 'oidc-auth' } }, { k: 'host', kind: 'any' as const }];
    const s = () => ({ type: 'object', properties: { host: { type: 'string' }, auth: { type: 'object', properties: { policy: { type: 'string' } } } } });
    const got = withDependencies(s(), tune, (d) => (d === 'oidc-auth' ? ['login'] : []));
    expect(got.properties!.auth.properties!.policy).toEqual({ type: 'string', enum: ['login'] });
    expect(got.properties!.host.enum).toBeUndefined();
    // none exists yet: no choices and no keyword written (the served slot names what it needs, and the form offers to add one)
    const none = withDependencies(s(), tune, () => []).properties!.auth.properties!.policy;
    expect(none).toEqual({ type: 'string' });
  });

  it('B3/C5: reads the version a plan publishes; C2: fills in the Secret name', () => {
    expect(versionOf('pactoVersion: "2.4"\nservice:\n  name: a\n  version: 1.9.0\n  owner: team\n')).toBe('1.9.0');
    expect(versionOf('')).toBe('');
    // cold test 16 M10: a new service's plan writes service as a flow mapping, and its publish button names the version
    expect(versionOf('pactoVersion: "2.6"\nservice: {name: zz-new, version: 0.1.0, owner: {team: payments}}\n')).toBe('0.1.0');
    expect(versionOf('service: {name: a, owner: {team: t}}\n')).toBe('');
    expect(versionOf('service:\n  owner: t\nother:\n  version: 9\n')).toBe('');
    expect(versionOf('service:\n' + '\t\t\n'.repeat(50000) + 'x')).toBe('');
    expect(secretName('{name}-app', 'orders-db')).toBe('orders-db-app');
    expect(secretName('', 'orders-db')).toBe('');
  });

  it('C10: a golden-path draft is named after its template and the team', () => {
    const c = empty();
    expect(templateName(c, 'http-service', 'payments')).toBe('payments-http-service');
    svc(c, 'payments-http-service');
    expect(templateName(c, 'http-service', 'payments')).toBe('payments-http-service-2');
    expect(templateName(c, 'shared-gateway', '')).toBe('shared-gateway');
  });

  it('C1: an attachment stands beside what it attaches to, a whole block cell away, so both name plates show', () => {
    const c = empty();
    const a = svc(c, 'a'), db = offering(c, 'db', 'postgresql'), cert = offering(c, 'tls', 'certificate');
    edge(connect(c, a.id, db.id, PAIRS)); edge(connect(c, cert.id, db.id, PAIRS));
    const at = scopeLayout(c, a.id), up = (id: string) => at[id].x + at[id].y;
    expect(up(cert.id), 'below its database').toBeGreaterThan(up(db.id));
    expect(Math.max(Math.abs(at[cert.id].x - at[db.id].x), Math.abs(at[cert.id].y - at[db.id].y)), 'a whole block cell away').toBeGreaterThanOrEqual(CELL);
  });

  it('cold test 12 C1: one attach rule ranks the targets on the drawing, the likeliest first, and a loose block blocks publishing', () => {
    const c = empty();
    const shop = svc(c, 'shop'), gw = offering(c, 'edge', 'gateway'), db = offering(c, 'orders-db', 'postgresql');
    edge(connect(c, shop.id, db.id, PAIRS));
    const cert = offering(c, 'tls', 'certificate');
    // the database before the catalog's hint (the gateway), the service last; the block a person selected comes first
    expect(rankedTargets(c, 'certificate', PAIRS, OFFS, '', cert.id)).toEqual([db.id, gw.id, shop.id]);
    expect(rankedTargets(c, 'certificate', PAIRS, OFFS, shop.id, cert.id)[0]).toBe(shop.id);
    expect(rankedTargets(c, 'backup', PAIRS, OFFS)).toEqual([db.id, 'env']);
    // only what the edited service may change: another service, and a block another service uses, are never offered
    const other = svc(c, 'billing'), theirs = offering(c, 'their-db', 'postgresql');
    edge(connect(c, other.id, theirs.id, PAIRS));
    expect(rankedTargets(c, 'certificate', PAIRS, OFFS, '', cert.id, shop.id)).toEqual([db.id, gw.id, shop.id]);
    c.nodes = c.nodes.filter((n) => n.id !== other.id && n.id !== theirs.id); c.edges = c.edges.filter((e) => e.from !== other.id);
    // the certificate goes on nothing yet: publishing is refused with one instruction naming every target it may go on
    expect(unconnectedOf(c, PAIRS).map((n) => n.name)).toEqual(['edge', 'tls']);
    expect(looseOf(c, PAIRS, OFFS)[0].text).toBe('No service uses edge yet: connect a service to it, or remove it.');
    c.scope = 'shop';
    expect(looseOf(c, PAIRS, OFFS)[0].text).toBe('No service uses edge yet: use it in shop, or remove it.');
    edge(connect(c, shop.id, gw.id, PAIRS));
    // cold test 13 C1: the instruction names the true targets on the drawing, as the Attach to picker ranks them
    expect(looseOf(c, PAIRS, OFFS)[0].text).toBe('tls goes on nothing yet: attach it to orders-db, edge or shop.');
    edge(connect(c, cert.id, db.id, PAIRS));
    expect(unconnectedOf(c, PAIRS)).toEqual([]);
    // published blocks and what a golden path brings never count
    addNode(c, { kind: 'offering', name: 'old', offering: 'certificate', pub: true });
    addNode(c, { kind: 'offering', name: 'tpl', offering: 'postgresql', tmpl: 'gp' });
    expect(unconnectedOf(c, PAIRS)).toEqual([]);
    // Find searches every target the instruction names
    const p = paletteOf(OFFS, []);
    expect(p.filter((x) => paletteMatch(x, 'gateway, postgresql or service')).map((x) => x.label).sort()).toEqual(['gateway', 'postgresql']);
  });

  it('cold test 13 C1: whether a block is attached is read from the draft, and every surface says it with one record', () => {
    const c = empty();
    c.scope = 'shop';
    const shop = svc(c, 'shop'), db = offering(c, 'postgresql', 'postgresql');
    edge(connect(c, shop.id, db.id, PAIRS));
    const bk = offering(c, 'backup', 'backup');
    // with no database on the drawing yet, the environment is offered and the catalog's other target is named too
    const lone: Canvas = { env: 'dev', scope: 'shop', nodes: [{ id: 's', kind: 'service', name: 'shop' }, { id: 'b', kind: 'offering', name: 'backup', offering: 'backup' }], edges: [] };
    expect(looseOf(lone, PAIRS, OFFS)[0].text).toBe('backup goes on nothing yet: attach it to the dev environment, or put it on a new postgresql.');
    // nothing on the drawing takes it: the one action finds what it goes on, and the sentence says to add one first
    const noEnv = PAIRS.filter((p) => p.target !== 'environment');
    expect(looseOf(lone, noEnv, OFFS)[0].text).toBe('backup goes on nothing yet, and nothing on the drawing takes it: first add postgresql.');
    expect(changeItemsOf(lone, [], {}, noEnv, OFFS).find((x) => x.act)).toEqual({ node: 'b', act: 'find', find: 'postgresql', text: 'backup goes on nothing yet, and nothing on the drawing takes it: first add postgresql.' });
    // a reload is a draft read back: the loose block and its one action come from the draft alone
    const back = JSON.parse(JSON.stringify(c)) as Canvas;
    const loose = looseOf(back, PAIRS, OFFS);
    expect(loose.map((l) => [l.node.name, l.attach, l.targets])).toEqual([['backup', true, [db.id, 'env']]]);
    expect(loose[0].text).toBe('backup goes on nothing yet: attach it to postgresql or the dev environment.');
    // Your changes lists it once, with its Attach to action, never as waiting for a service; the item selects the block
    const it = changeItemsOf(back, [], {}, PAIRS, OFFS);
    expect(it.filter((x) => x.act)).toEqual([{ node: bk.id, act: 'attach', text: loose[0].text }]);
    expect(it.some((x) => /waits for a service/.test(x.text))).toBe(false);
    // the panel's sentence and Your changes say the same words
    expect(unconnectedWords(bk, PAIRS, back, OFFS)).toBe(loose[0].text);
    // every other item names what a click selects: the block it adds, or the connection it draws
    expect(it.filter((x) => !x.act).every((x) => x.node && (node(back, x.node) || back.edges.some((e) => e.id === x.node)))).toBe(true);
    // attached, nothing is loose anymore and the item says what it goes on
    edge(connect(c, bk.id, db.id, PAIRS));
    expect(looseOf(c, PAIRS, OFFS)).toEqual([]);
    expect(changeItemsOf(c, [], {}, PAIRS, OFFS).find((x) => x.node === bk.id)?.act).toBeUndefined();
  });

  it('cold test 13 M2: one title rule drops the kind where it equals the name', () => {
    expect(titled('backup', 'backup')).toBe('backup');
    expect(titled('postgresql', 'postgresql', true)).toBe('postgresql');
    expect(titled('orders-db', 'postgresql', true)).toBe('orders-db (postgresql)');
    // cold test 14 M1: the kind is never run into the name, and dropped when the name already says it
    expect(titled('postgresql-certificate', 'certificate')).toBe('postgresql-certificate');
    expect(titled('payments-new', 'service')).toBe('payments-new · service');
    expect(titled('x')).toBe('x');
  });

  it('B5: the Add list search matches categories and synonyms, never only names', () => {
    const p = paletteOf([...OFFS, off('mysql', 'relational', { cat: 'database' }), off('redis', 'keyValue', { cat: 'cache' })], []);
    const hits = (q: string) => p.filter((x) => paletteMatch(x, q)).map((x) => x.label);
    expect(hits('database'), 'database finds the databases').toEqual(['mysql', 'postgresql']);
    expect(hits('db')).toEqual(['mysql', 'postgresql']);
    expect(hits('tls'), 'a synonym').toEqual(['certificate']);
    expect(hits('data'), 'the category').toEqual(expect.arrayContaining(['backup', 'mysql', 'postgresql', 'redis']));
    expect(hits('POSTGRES'), 'case does not matter').toEqual(['postgresql']);
    expect(hits('  '), 'an empty search shows all').toHaveLength(p.length);
    expect(hits('nothing-like-it')).toEqual([]);
  });

  it('M3: says what an offering gives by default, in words', () => {
    const pg = off('postgresql', 'relational', { tune: [
      { k: 'class', kind: 'enum', vals: ['small', 'large'], def: 'large' },
      { k: 'storageGi', kind: 'range', def: '10' },
      { k: 'version', kind: 'enum', vals: ['15', '16'], def: '16' },
      { k: 'backupRetentionDays', kind: 'range', def: '7' },
      { k: 'note', kind: 'any' },
    ] as never });
    // C7 (cold test 3): the database's own retention is said once as what it is, the write-ahead log, and what a backup adds
    // R18-45 / R18-53: lane s's one NO_PIT sentence, said as no blocker
    expect(youGet(pg)).toBe(`class small, storage 10 GiB, version 16, ${NO_PIT} (this does not stop you publishing)`);
    // cold test 11 B3: the log is promised only with the bucket it is archived in
    expect(youGet(pg, { backupBucket: 'archive' })).toBe('class small, storage 10 GiB, version 16, its changes recorded in archive for 7 days, so it can return to any moment up to 7 days back (a backup block adds scheduled copies kept elsewhere)');
    // a backup's schedule in words first, never raw cron, and its method by the label its schema gives (cold test 11 C16)
    const labels = { csiSnapshot: 'Volume snapshots', fileCopy: 'File copies', databaseNative: "The database's own backups" };
    const bk = off('backup', 'backup', { tune: [
      { k: 'method', kind: 'enum', vals: ['csiSnapshot', 'fileCopy'], def: 'csiSnapshot', p: { labels } },
      { k: 'retentionDays', kind: 'range', def: '30' },
      { k: 'schedule', kind: 'any', def: '0 2 * * *' },
    ] as never });
    expect(youGet(bk)).toBe(`a backup ${cronWords('0 2 * * *')}, method volume snapshots, retention 30 days`);
    // cold test 10 C11: the method picked speaks over the default, so the intro never says volume snapshots beside the database's own
    expect(youGet(bk, { method: 'databaseNative', extensions: {} })).toBe(`a backup ${cronWords('0 2 * * *')}, method the database's own backups, retention 30 days`);
    expect(youGet(off('x', 'y', { tune: [] }))).toBe('');
  });

  it('M15 (cold test 3): a default reads with its unit and in words, as the settings form labels it', () => {
    const cache = off('cache', 'keyValue', { tune: [
      { k: 'evictionPolicy', kind: 'enum', vals: ['allkeys-lru', 'noeviction'], def: 'allkeys-lru' },
      { k: 'memoryMiB', kind: 'range', def: '256' },
      { k: 'persistence', kind: 'any', def: 'false' },
      { k: 'cpuMillis', kind: 'range', def: '500' },
    ] as never });
    expect(youGet(cache)).toBe('eviction policy least recently used keys first, memory 256 MiB, persistence off, 0.5 CPU');
  });

  it('C11 (cold test 3): a block added to a side keeps every block already there in its place', () => {
    const c = empty(), a = svc(c, 'a');
    const was: Record<string, { x: number; y: number }> = {};
    for (let i = 0; i < 12; i++) {
      edge(connect(c, a.id, offering(c, `db-${i}`, 'postgresql').id, PAIRS));
      const at = scopeLayout(c, a.id);
      for (const [id, p] of Object.entries(was)) expect(at[id], `db-${i} added`).toEqual(p);
      for (const n of c.nodes) was[n.id] = at[n.id];
    }
  });

  it('C11 (cold test 3): a dropped block lands clear of every other model, never on its footprint', () => {
    const p = freeCell({ x: 2, y: 1 }, [{ x: 0, y: 0 }]);
    expect(Math.max(Math.abs(p.x), Math.abs(p.y)), 'three cells or more from it').toBeGreaterThanOrEqual(3);
  });

  it('M5 (cold test 3): a connection ends at the block it goes to, never short of it', () => {
    for (const [a, b] of [[{ x: 10, y: 4 }, { x: 4, y: 4 }], [{ x: 0, y: 0 }, { x: 0, y: 6 }], [{ x: 4, y: 4 }, { x: 0, y: 0 }]]) {
      const r = groundRoute(a, b, []), [x, y] = r.at(-1)!;
      expect(Math.hypot(x - b.x, y - b.y), JSON.stringify([a, b])).toBeLessThanOrEqual(0.45);
    }
  });

  it('M14 (cold test 3): a connection keeps off the name plates and the connections drawn before it when it can', () => {
    // from (0,0) to (6,6) the straight bend crosses a line drawn before at (3,3); a way round it does not
    const r = groundRoute({ x: 0, y: 0 }, { x: 6, y: 6 }, [], { paths: [[[2, 3], [4, 3]]] });
    const xs = (q: number[][]) => q.some((p, i) => i > 0 && q[i - 1][0] === p[0] && p[0] > 2 && p[0] < 4 && Math.min(q[i - 1][1], p[1]) < 3 && Math.max(q[i - 1][1], p[1]) > 3);
    expect(xs(r), `it crosses the line drawn before: ${JSON.stringify(r)}`).toBe(false);
    // a model at (2,6) holds its name plate above it on screen, over the ground around (0,4)
    const plate = groundRoute({ x: 0, y: 0 }, { x: 0, y: 8 }, [], { plates: [{ x: 2, y: 6 }] });
    expect(plate.some(([x]) => x !== 0), 'it bends around the plate').toBe(true);
  });

  it('C4, cold test 15 B1, R15-fields: a certificate keeps the host its target names, else asks the server with what it goes on', () => {
    const c = empty();
    const a = svc(c, 'payments-webhooks'), db = offering(c, 'postgresql'), route = addNode(c, { kind: 'offering', name: 'web', offering: 'http-route', values: { host: 'pay.example.com' } });
    expect(certHostAsk(route, 'payments-webhooks', []).own, 'a route: its own host').toBe('pay.example.com');
    const ask = certHostAsk(db, 'payments-webhooks', ['*.apps.example.com', 'apps.example.io'], 'internal-ca');
    expect(ask).toEqual({ own: '', q: { target: 'postgresql', service: 'payments-webhooks', onService: false, issuer: 'internal-ca', domains: ['*.apps.example.com', 'apps.example.io'], issuers: [], inCluster: false, environments: [] }, key: JSON.stringify(ask.q) });
    // R18-06 (RC05): the environments the service runs in ride with the ask, so the server answers a host for each
    expect(certHostAsk(db, 'payments-webhooks', [], 'internal-ca', [], false, ['test', 'prod']).q.environments).toEqual(['test', 'prod']);
    // cold test 3 C4: the issuers and whether the target is reached inside the cluster ride with the ask; no target, no host asked
    expect(certHostAsk(db, 'x', [], '', ['internal-ca', 'public-ca'], true).q).toMatchObject({ issuers: ['internal-ca', 'public-ca'], inCluster: true });
    expect(certHostAsk(undefined, 'x', [], '', ['corp']).q.target).toBe('');
    expect(certHostAsk(a, 'payments-webhooks', ['example.com']).q.onService, 'on the service itself').toBe(true);
    expect(certHostAsk(db, 'payments-webhooks', [], 'public-ca').key, 'each ask is its own').not.toBe(ask.key);
  });

  it('C5: an attachable is drawn under what it attaches to, never as a dependency of the service', () => {
    const c = empty();
    const a = svc(c, 'a'), db = offering(c, 'db', 'postgresql'), cert = offering(c, 'tls', 'certificate'), lone = offering(c, 'lone', 'certificate');
    edge(connect(c, a.id, db.id, PAIRS)); edge(connect(c, cert.id, db.id, PAIRS));
    // a claim on a certificate not attached to anything yet is still drawn, so it is not lost
    c.edges.push({ id: 'cl-lone', kind: 'claim', from: a.id, to: lone.id });
    const kinds = drawnEdges(c).map((e) => `${e.kind}:${c.nodes.find((n) => n.id === e.from)?.name}>${c.nodes.find((n) => n.id === e.to)?.name}`);
    expect(kinds).toEqual(['claim:a>db', 'attach:tls>db', 'claim:a>lone']);
  });

  it('C8: a block that names a shared gateway is drawn attached to it, the gateway on the entry side (cold test 5 C3)', () => {
    const c = empty();
    const a = svc(c, 'payments-webhooks'), route = offering(c, 'web', 'http-route'), gw = svc(c, 'edge-gateway', { pub: true, gateway: true });
    edge(connect(c, a.id, route.id, PAIRS));
    expect(drawnEdges(c).some((e) => e.to === gw.id), 'no gateway named: no line').toBe(false);
    route.values = { gateway: 'edge-gateway' };
    expect(drawnEdges(c).filter((e) => e.from === route.id && e.to === gw.id).map((e) => e.kind)).toEqual(['route']);
    expect(connectionsOf(c, a.id).map((x) => x.text)).toContain('web is reached through edge-gateway');
    const at = scopeLayout(c, a.id);
    expect(scopePlats(c, a.id, at).map((p) => p.label), 'never Not connected yet: the gateway sends the traffic in').toEqual(['What calls it', 'What it uses']);
  });

  it('C8: says where a route answers, the gateway it goes through and whether its owner must accept it', () => {
    const v = { host: 'webhooks.apps.example.io', path: '/in', gateway: 'edge-gateway' };
    expect(routeWords('web', v, { owner: 'platform', envs: ['prod'] }, { name: 'pay', envs: ['prod'] }))
      .toBe('web answers at https://webhooks.apps.example.io/in through edge-gateway. edge-gateway belongs to team platform, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team platform keeps the shared gateway running for every service that routes through it.');
    expect(connectWarn({ name: 'edge', envs: ['dev', 'staging'], owner: 'team-bookings' }, { name: 'pay', envs: ['test', 'prod'] })).toBe('edge runs only in dev and staging and pay in test and prod: this connection reaches nothing until they share an environment. Ask team bookings to run edge in test and prod.');
    expect(connectWarn({ name: 'edge', envs: [] }, { name: 'pay', envs: ['test'] }), 'unread: no warning').toBe('');
    // r5 B4, R15-fields: each environment's public address, as the server's host rule serves it (gateway-fit addresses); a
    // gateway with no base domain there, or one not read yet, gives none
    const gw = { name: 'edge', owner: 'team-bookings', envs: ['dev', 'test', 'prod'], addresses: [{ env: 'dev', host: 'pay.dev.example.io' }, { env: 'test', host: '' }, { env: 'prod', host: 'pay.prod.apps.example.io' }], address: 'pay.dev.example.io' };
    expect(addressesOf(gw, ['test', 'prod'])).toEqual([{ env: 'test', host: '' }, { env: 'prod', host: 'pay.prod.apps.example.io' }]);
    expect(addressesOf(undefined, ['test']), 'unread').toEqual([{ env: 'test', host: '' }]);
    expect(addressesOf(gw, ['test', 'prod'], { test: 'pay.example.io' })[0]).toEqual({ env: 'test', host: 'pay.example.io' });
    // a host set once in the contract: one address listed in every environment (cold test 11 B2)
    expect(addressesOf(gw, ['test', 'prod'], {}, false)).toEqual([{ env: 'test', host: 'pay.dev.example.io' }, { env: 'prod', host: 'pay.dev.example.io' }]);
    expect(addressesOf(gw, ['test', 'prod'], { prod: 'p.example.io' }, false).map((l) => l.host)).toEqual(['p.example.io', 'p.example.io']);
    expect(tunable({ tune: [{ k: 'host', p: { tier: 'tunable' } }] }, 'host')).toBe(true);
    expect(tunable({ tune: [{ k: 'host' }] }, 'host'), 'no tier reads contract').toBe(false);
    // r4 C11: the service page says which environments a published route serves and its public address
    const eg = { name: 'edge', owner: 'team-bookings', envs: ['dev', 'staging'], domains: { dev: 'dev.example.io', staging: '' } };
    expect(routeStatus('web', eg, ['test', 'prod'], 'pay.example.io')).toEqual({ tone: 'err', word: 'Serves nothing', what: 'routes web through it, which runs only in dev and staging: it serves none of test and prod' });
    expect(routeStatus('web', { ...eg, envs: ['dev', 'test'] }, ['test', 'prod'], 'pay.example.io')).toEqual({ tone: 'warn', word: 'Serves test only', what: 'routes web through it at https://pay.example.io/: serves test, not prod, where edge does not run' });
    expect(routeStatus('web', { ...eg, envs: ['test', 'prod'] }, ['test', 'prod'], 'pay.example.io')).toMatchObject({ tone: 'ok', word: 'Route', what: 'routes web through it at https://pay.example.io/: serves test and prod' });
    expect(routeStatus('web', undefined, ['test'], '').tone, 'unread').toBe('unknown');
    expect(routeStatus('its api interface', { ...eg, envs: ['test', 'prod'] }, ['test', 'prod'], [{ env: 'test', host: 'pay.test.example.io' }, { env: 'prod', host: 'pay.prod.example.io' }]).what, 'each environment its own address').toBe('routes its api interface through it at https://pay.test.example.io/ in test and https://pay.prod.example.io/ in prod: serves test and prod');
    expect(domainWords({ test: 'apps.example.io', prod: 'apps.example.io' })).toBe('base domain apps.example.io');
    expect(domainWords({ test: 'test.example.io', prod: 'apps.example.io', dev: '' })).toBe('base domain test.example.io in test and apps.example.io in prod, none in dev');
    expect(domainWords({ test: '' })).toBe('no base domain');
    expect(routeWords('web', { gateway: 'edge-gateway' }), 'facts not read yet').toBe('web answers at the host you set on it through edge-gateway.');
    expect(routeWords('web', {}, undefined, undefined, 'web.example.io'), 'its own gateway, the host guessed').toBe('web answers at https://web.example.io/.');
  });

  it('C6: lists the connections of the service, each in words, so a thin line never has to be hit', () => {
    const c = empty();
    const a = svc(c, 'a'), b = svc(c, 'b'), db = offering(c, 'db', 'postgresql'), cert = offering(c, 'tls', 'certificate');
    edge(connect(c, a.id, b.id, PAIRS)); edge(connect(c, a.id, db.id, PAIRS)); edge(connect(c, cert.id, db.id, PAIRS));
    expect(connectionsOf(c, a.id).map((x) => x.text)).toEqual(['a calls b', 'a uses db', 'tls is attached to db']);
  });

  it('C6: what it calls stands in a column three cells apart, so each name plate clears the model above it', () => {
    const c = empty();
    const a = svc(c, 'a'), b = svc(c, 'b'), d = svc(c, 'd');
    edge(connect(c, a.id, b.id, PAIRS)); edge(connect(c, a.id, d.id, PAIRS));
    const at = scopeLayout(c, a.id);
    expect(Math.abs(at[b.id].x - at[d.id].x)).toBeGreaterThanOrEqual(3);
  });

  it('the drawing fills its box at every size: each side of the service stands on its own platform, never a long row in a wide empty box', () => {
    // the service page's Edit at x1000 (stress.spec.ts): six callers, two services it calls and one offering inked 7% of the drawing
    for (const [callers, calls, uses] of [[0, 0, 1], [1, 1, 1], [6, 2, 1], [3, 0, 0], [12, 4, 3], [40, 5, 3]]) {
      const c = empty(), a = svc(c, 'payments-service');
      for (let i = 0; i < callers; i++) edge(connect(c, svc(c, `caller-${i}`).id, a.id, PAIRS));
      for (let i = 0; i < calls; i++) edge(connect(c, a.id, svc(c, `dep-${i}`).id, PAIRS));
      for (let i = 0; i < uses; i++) edge(connect(c, a.id, offering(c, `db-${i}`, 'postgresql').id, PAIRS));
      const at = scopeLayout(c, a.id);
      const nodes = c.nodes.map((n): INode => ({ kind: 'service', name: n.name, state: 'ok', x: at[n.id].x, y: at[n.id].y }));
      const { aspect, ink } = shapeOf(scene({ nodes, plats: scopePlats(c, a.id, at), edges: [], label: '' }));
      const what = `${callers} callers, ${calls} calls, ${uses} uses`;
      expect(ink, `${what}: ink`).toBeGreaterThanOrEqual(SHAPE.ink);
      expect(aspect, `${what}: aspect`).toBeLessThanOrEqual(SHAPE.aspect);
    }
  });

  it('a certificate on the service itself stands first among what it uses, never with what is not connected yet', () => {
    const c = empty(), a = svc(c, 'a'), cert = offering(c, 'tls', 'certificate');
    edge(connect(c, cert.id, a.id, PAIRS));
    const at = scopeLayout(c, a.id);
    expect(at[cert.id].x + at[cert.id].y, 'below the service').toBeGreaterThan(0);
    expect(scopePlats(c, a.id, at).map((p) => p.label)).toEqual(['What it uses']);
  });

  it('a platform spans the places of its side, never removed while it holds a box (maintainer blocker)', () => {
    const c = empty(), a = svc(c, 'a'), b = svc(c, 'b'), d = svc(c, 'd');
    edge(connect(c, b.id, a.id, PAIRS)); edge(connect(c, d.id, a.id, PAIRS));
    const at = scopeLayout(c, a.id);
    const [all] = scopePlats(c, a.id, at);
    expect(on(all, at[b.id]) && on(all, at[d.id]), 'both callers on one platform').toBe(true);
    expect(on(all, at[a.id]), 'the service stands off it').toBe(false);
    expect(scopePlats.length, 'no argument for where a pointer holds a model').toBe(3);
  });
});

// The surface adapts (maintainer, 2026-12-20): one containment rule for every surface. A surface grows and shrinks to hold
// its boxes, live and after the drop; a drop on another surface is a move there, a draft change confirmed first.
const on = (p: { x: number; y: number; w: number; d: number }, q: { x: number; y: number }) => q.x > p.x && q.x < p.x + p.w && q.y > p.y && q.y < p.y + p.d;
const cross = (p: { x: number; y: number; w: number; d: number }, q: { x: number; y: number; w: number; d: number }) => p.x < q.x + q.w && q.x < p.x + p.w && p.y < q.y + q.d && q.y < p.y + p.d;
describe('the surface adapts to its boxes (#452 Lane M)', () => {
  // a service with many callers, what it calls and what it uses, every name long
  const big = () => {
    const c = empty(), a = svc(c, 'payments-webhooks-ingest-and-reconciliation-service');
    const callers = Array.from({ length: 12 }, (_, i) => svc(c, `checkout-frontend-with-a-very-long-name-${i}`));
    callers.forEach((x) => edge(connect(c, x.id, a.id, PAIRS)));
    const calls = Array.from({ length: 9 }, (_, i) => svc(c, `ledger-and-settlement-backend-number-${i}`));
    calls.forEach((x) => edge(connect(c, a.id, x.id, PAIRS)));
    const db = offering(c, 'orders-database-primary-with-replicas', 'postgresql'); edge(connect(c, a.id, db.id, PAIRS));
    const lone = offering(c, 'a-cache-nobody-uses-yet-with-a-long-name', 'postgresql');
    return { c, a, callers, calls, db, lone };
  };
  const plat = (c: Canvas, sid: string, at: Record<string, { x: number; y: number }>, label: string) => scopePlats(c, sid, at).find((p) => p.label === label)!;

  it('every box stands on its surface and no two surfaces cross, however many boxes and however long their names', () => {
    const { c, a } = big(), at = scopeLayout(c, a.id), ps = scopePlats(c, a.id, at);
    for (const n of c.nodes) if (n.id !== a.id) expect(on(plat(c, a.id, at, surfaceOf(c, a.id, n.id)), at[n.id]), n.name).toBe(true);
    for (const p of ps) for (const q of ps) if (p !== q) expect(cross(p, q), `${p.label} / ${q.label}`).toBe(false);
  });

  it('a box held toward the edge grows its surface live, and the surface shrinks back when it returns', () => {
    const { c, a, callers } = big(), at = scopeLayout(c, a.id), x = callers[0], was = plat(c, a.id, at, SURFACES[0]);
    const held = { ...at, [x.id]: { x: was.x - 6, y: at[x.id].y } }, grown = plat(c, a.id, held, SURFACES[0]);
    expect(on(grown, held[x.id]), 'the box stays inside while it is held').toBe(true);
    expect(grown.w, 'it grew').toBeGreaterThan(was.w);
    expect(plat(c, a.id, at, SURFACES[0]), 'back at its place, the surface is as it was').toEqual(was);
  });

  it('a surface whose only box is dragged far away follows it and is never removed', () => {
    const c = empty(), a = svc(c, 'a'), b = svc(c, 'b'); edge(connect(c, b.id, a.id, PAIRS));
    const at = { ...scopeLayout(c, a.id), [b.id]: { x: -40, y: -40 } }, p = plat(c, a.id, at, SURFACES[0]);
    expect(p && on(p, at[b.id])).toBe(true);
  });

  it('a drop that keeps the surface lands where its surface, resized, crosses no other surface and holds no other box', () => {
    const { c, a, callers } = big(), at = scopeLayout(c, a.id), x = callers[3];
    for (const target of [{ x: 0, y: 0 }, { x: 4, y: -4 }, { x: 4, y: 4 }, { x: -4, y: 4 }, { x: -30, y: -2 }, { x: 2, y: -40 }]) {
      const q = placeIn(c, a.id, at, x.id, target), now = { ...at, [x.id]: q }, own = plat(c, a.id, now, SURFACES[0]);
      expect(on(own, q), `dropped at ${JSON.stringify(target)}: inside its surface`).toBe(true);
      for (const o of scopePlats(c, a.id, now)) if (o.label !== SURFACES[0]) expect(cross(own, o), `${JSON.stringify(target)}: off ${o.label}`).toBe(false);
      for (const n of c.nodes) if (surfaceOf(c, a.id, n.id) !== SURFACES[0] && n.id !== x.id) expect(on(own, now[n.id]), `${JSON.stringify(target)}: ${n.name} not on it`).toBe(false);
    }
  });

  it('the service itself lands off every surface', () => {
    const { c, a } = big(), at = scopeLayout(c, a.id), callers = plat(c, a.id, at, SURFACES[0]);
    const q = placeIn(c, a.id, at, a.id, { x: callers.x + 2, y: callers.y + 2 });
    for (const p of scopePlats(c, a.id, at)) expect(on(p, q), p.label).toBe(false);
  });

  it('a box held over another surface is over it; over its own or the open ground it is over none', () => {
    const { c, a, callers, lone } = big(), at = scopeLayout(c, a.id), uses = plat(c, a.id, at, SURFACES[2]);
    expect(surfaceAt(c, a.id, at, lone.id, { x: uses.x + 1, y: uses.y + 1 })).toBe(SURFACES[2]);
    expect(surfaceAt(c, a.id, at, callers[0].id, at[callers[1].id]), 'its own surface').toBe('');
    expect(surfaceAt(c, a.id, at, callers[0].id, { x: 200, y: 200 }), 'open ground').toBe('');
  });

  it('a move to another surface is the connection that puts it there, and one it cannot stand on is refused', () => {
    const { c, a, callers, lone, db } = big();
    const t = structuredClone(c);
    expect(moveToSurface(t, a.id, lone.id, SURFACES[2], PAIRS)).toBeNull();
    expect(surfaceOf(t, a.id, lone.id), 'the cache is used now').toBe(SURFACES[2]);
    expect(t.edges.some((e) => e.kind === 'claim' && e.from === a.id && e.to === lone.id)).toBe(true);
    const u = structuredClone(c);
    expect(moveToSurface(u, a.id, callers[0].id, SURFACES[1], PAIRS)).toBeNull();
    expect(u.edges.some((e) => e.from === callers[0].id && e.to === a.id), 'it no longer calls the service').toBe(false);
    expect(u.edges.some((e) => e.kind === 'dep' && e.from === a.id && e.to === callers[0].id), 'the service calls it').toBe(true);
    const v = structuredClone(c);
    expect(moveToSurface(v, a.id, db.id, NOT_CONNECTED, PAIRS)).toBeNull();
    expect(v.edges.some((e) => e.from === db.id || e.to === db.id)).toBe(false);
    expect(moveToSurface(structuredClone(c), a.id, db.id, SURFACES[0], PAIRS)?.why, 'a database calls nothing').toBeTruthy();
    expect(c.edges.length, 'the drawing itself never changed').toBe(t.edges.length - 1);
  });
});

// cold test 2, C6: reopening the builder after a publish draws each published configuration once. The blocks drawn here
// that published postgresql and its backup become the boxes the revision seeds, keyed by configuration name.
describe('seedRevision', () => {
  const pub = (): Canvas => ({ env: 'test', scope: 'svc', nodes: [
    { id: 'stage:svc', kind: 'service', name: 'svc', start: { k: 'existing' }, pub: true },
    { id: 'n1', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true },
    { id: 'n2', kind: 'offering', name: 'backup', offering: 'backup', pub: true },
  ], edges: [
    { id: 'e1', kind: 'claim', from: 'stage:svc', to: 'n1', pub: true },
    { id: 'e2', kind: 'claim', from: 'stage:svc', to: 'n2', pub: true },
    { id: 'e3', kind: 'attach', from: 'n2', to: 'n1', pub: true },
  ] });
  const cfgs = [{ name: 'postgresql', offering: 'postgresql', uses: ['backup'] }, { name: 'backup', offering: 'backup', uses: [] }];
  const deps = [{ name: 'postgresql', offering: 'postgresql' }];
  it('keeps one block per configuration, under the id the revision seeds', () => {
    const c = pub();
    seedRevision(c, c.nodes[0], cfgs, deps, () => true);
    seedRevision(c, c.nodes[0], cfgs, deps, () => true);
    expect(c.nodes.filter((n) => n.kind === 'offering').map((n) => n.id).sort()).toEqual(['box:svc:backup', 'box:svc:postgresql']);
    expect(c.edges.filter((e) => e.kind === 'attach')).toEqual([{ id: 'e3', kind: 'attach', from: 'box:svc:backup', to: 'box:svc:postgresql', pub: true }]);
    expect(c.edges.filter((e) => e.kind === 'claim').map((e) => e.to).sort()).toEqual(['box:svc:backup', 'box:svc:postgresql']);
  });
  it('draws a configuration the canvas lacks, and an offering it depends on with no configuration of it', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 'stage:svc', kind: 'service', name: 'svc', pub: true }], edges: [] };
    seedRevision(c, c.nodes[0], [{ name: 'db', offering: 'postgresql', uses: [] }, { name: 'x', offering: 'unknown', uses: [] }], [{ name: 'cache', offering: 'cache' }], (o) => o !== 'unknown');
    expect(c.nodes.map((n) => n.id)).toEqual(['stage:svc', 'box:svc:db', 'use:svc:cache']);
  });
  it('cold test 16 C6: a target and its attachment naming each other are one attachment, and the service still uses the target', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 'stage:svc', kind: 'service', name: 'svc', pub: true }], edges: [] };
    seedRevision(c, c.nodes[0], [{ name: 'postgresql', offering: 'postgresql', uses: ['postgresql-certificate'], values: { 'tls.certificate': 'postgresql-certificate' } }, { name: 'postgresql-certificate', offering: 'certificate', uses: ['postgresql'], values: { target: 'postgresql' } }], [], () => true);
    expect(c.edges.filter((e) => e.kind === 'attach').map((e) => [e.from, e.to])).toEqual([['box:svc:postgresql-certificate', 'box:svc:postgresql']]);
    expect(connectionsOf(c, 'stage:svc').map((x) => x.text)).toContain('svc uses postgresql');
  });
  it('r4 C10: a published box carries the values it was published with, a changed one keeps the draft', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 'stage:svc', kind: 'service', name: 'svc', pub: true }, { id: 'box:svc:db', kind: 'offering', name: 'db', offering: 'postgresql', pub: true, changed: true, values: { storage: '20' } }], edges: [] };
    seedRevision(c, c.nodes[0], [{ name: 'r', offering: 'http-route', uses: [], values: { gateway: 'edge', host: 'a.b' } }, { name: 'db', offering: 'postgresql', uses: [], values: { storage: '10' } }], [], () => true);
    expect(c.nodes.find((n) => n.id === 'box:svc:r')!.values).toEqual({ gateway: 'edge', host: 'a.b' });
    expect(c.nodes.find((n) => n.id === 'box:svc:db')!.values).toEqual({ storage: '20' });
  });
  it('cold test 11 C2: a certificate on a block the app uses says the workload change Review lists', async () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc', pub: true }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true },
      { id: 'crt', kind: 'offering', name: 'certificate', offering: 'certificate', values: { host: 'pg.apps.example.io' } }],
      edges: [{ id: 'e', kind: 'claim', from: 's', to: 'db', pub: true }, { id: 'a', kind: 'attach', from: 'crt', to: 'db' }] };
    // cold test 12 C2, R15-fields: the certificate as drawn, asked of the server as name:host; the snippet draws the served
    // record (pkg/prereq TLSOf), its variables and its mount, as served
    const [t] = tlsOf(c, 'db');
    expect(t).toEqual({ cert: 'certificate', host: 'pg.apps.example.io', issuer: '', app: 'svc', target: 'postgresql' });
    expect(certsOf([t])).toEqual(['certificate:pg.apps.example.io']);
    const rec = { cert: 'certificate', host: 'pg.apps.example.io', mount: '/served/mount/ca.crt', prefix: 'SERVED_', variables: [{ name: 'SERVED_VAR', value: 'served-value' }] };
    const snip = tlsSnippet(t, rec, await tlsSecret(t, 'test'));
    expect(snip).toContain('secretName: svc-certificate-test-tls');
    expect(snip).toContain('mountPath: /served/mount');
    expect(snip).toContain('  - name: SERVED_VAR\n    value: "served-value"');
    // cold test 16 B1: one snippet per environment, each with that environment's literal Secret
    const per = await tlsSnippets(t, rec, ['test', 'prod']);
    expect(per.map((x) => [x.env, x.secret])).toEqual([['test', 'svc-certificate-test-tls'], ['prod', 'svc-certificate-prod-tls']]);
    expect(per[1].text).toContain('secretName: svc-certificate-prod-tls');
    for (const x of per) expect(unexpanded(x.text), 'no $(VAR) where Kubernetes leaves it as typed').toEqual([]);
    c.nodes[2].values = {};
    expect(tlsOf(c, 'db')).toEqual([]);
    // cold test 12 C3: one naming rule for every attachable, so what the promoter names after it reads <service>-<target>-<kind>
    expect(attachName('payments-webhooks', 'postgresql', 'certificate')).toBe('postgresql-certificate');
    expect(attachName('payments-webhooks', 'payments-webhooks', 'certificate')).toBe('certificate');
  });
  it('cold test 12 m7: a block is created everywhere its service runs, never only in the environment drawn', () => {
    expect(boxRunWords({ owner: 'svc', where: ['test', 'prod'], undelivered: '', live: true, env: 'test' })).toBe('Requested by svc: the platform creates it in test and prod');
    expect(boxRunWords({ owner: 'svc', where: [], undelivered: '', live: true, env: 'test' })).toBe('Requested by svc: the platform creates it in test');
    expect(boxRunWords({ owner: 'svc', where: ['test'], undelivered: '1.2.0', live: false, env: 'test' })).toBe('Published in svc 1.2.0, not delivered yet: test still runs an earlier version');
    // where the service runs not read: unknown, never nowhere
    expect(boxRunWords({ owner: 'svc', where: null, undelivered: '1.2.0', live: false, env: 'test' })).toBe('Published in svc 1.2.0, not delivered yet: where svc runs is unknown');
    expect(boxRunWords({ owner: 'svc', where: null, undelivered: '', live: false, env: 'test' })).toBe('Published; where svc runs is unknown');
    expect(boxRunWords({ owner: 'svc', where: [], undelivered: '', live: false, env: 'test' })).toBe('Published; svc runs in no environment yet');
  });
  it('resourceName mirrors delivery.ResourceName (pkg/delivery/provision.go)', async () => {
    expect(await resourceName('', 'payments-webhooks', 'postgresql-certificate', 'test')).toBe('payments-webhooks-postgresql-certificate-test-cf4bf7ba');
    expect(await resourceName('payments', 'payments-webhooks', 'postgresql-certificate', 'prod')).toBe('payments-webhooks-postgresql-certificate-prod-a6fcea5b');
    expect(await resourceName('', 'shop', 'db', 'dev')).toBe('shop-db-dev');
    expect(await resourceName('', 'a-very-long-service-name-for-payments', 'postgresql-certificate', 'production')).toBe('a-very-long-service-name-for-payments-postgresql-certi-ae2b1754');
  });
  it('cold test 11 C5: a search puts the offering group before the services group whose best match is as good', () => {
    expect(svcGroupOrder(['postgresql-ha', 'billing'], 'postgres'), 'after the postgresql offering (rank 1)').toBe(1.5);
    expect(svcGroupOrder(['billing'], 'billing')).toBe(0.5);
    expect(svcGroupOrder(['billing'], '')).toBeNull();
    expect(svcGroupOrder([], 'x')).toBeNull();
  });
  it('cold test 11 C4: a block lists every attachable the attach pairs let go on it, offered and not on it yet', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc' }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql' }, { id: 'b', kind: 'offering', name: 'backup', offering: 'backup' }],
      edges: [{ id: 'a1', kind: 'attach', from: 'b', to: 'db' }] };
    const P = [{ attachable: 'certificate', target: 'postgresql' }, { attachable: 'backup', target: 'postgresql' }, { attachable: 'certificate', target: 'http-route' }, { attachable: 'policy', target: 'service' }, { attachable: 'secret', target: 'postgresql' }] as AttachPair[];
    expect(attachablesOn(c, c.nodes[1], P, (a) => a !== 'secret'), 'the backup is on it, the secret not offered').toEqual(['certificate']);
    expect(attachablesOn(c, c.nodes[0], P, () => true)).toEqual(['policy']);
  });
  it('cold test 11 C13: a published route is one connection to its gateway, never a block of its own beside it', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 'stage:svc', kind: 'service', name: 'svc', pub: true, ports: [{ name: 'api', port: 8080, protocol: 'http' }] },
      { id: 'box:svc:http-route-edge-api', kind: 'offering', name: 'http-route-edge-api', offering: 'http-route', pub: true }],
      edges: [{ id: 'claim:svc:http-route-edge-api', kind: 'claim', from: 'stage:svc', to: 'box:svc:http-route-edge-api', pub: true }] };
    const cfg = { name: 'http-route-edge-api', offering: 'http-route', uses: [], values: { gateway: 'edge', interface: 'api', host: 'svc.apps.example.io' } };
    seedRevision(c, c.nodes[0], [cfg], [], () => true);
    seedRevision(c, c.nodes[0], [cfg], [], () => true);
    expect(c.nodes.map((n) => n.id), 'the box an older draft drew leaves; the gateway is drawn').toEqual(['stage:svc', 'stage:edge']);
    expect(c.edges).toEqual([{ id: 'route:svc:http-route-edge-api', kind: 'route', from: 'stage:svc', to: 'stage:edge', port: 'api', pub: true, cfg: 'http-route-edge-api' }]);
    expect(connectionsOf(c, 'stage:svc').map((x) => x.text)).toEqual(['svc is reached through edge']);
    // removing it removes the configuration it is, by its own name
    removeEdge(c, 'route:svc:http-route-edge-api');
    expect(c.gone).toEqual([{ kind: 'route', from: 'stage:svc', name: 'http-route-edge-api' }]);
  });
  it('C12: a claim never shares its id with the block it claims, so selecting the box shows the box, also in a draft saved before', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 'stage:svc', kind: 'service', name: 'svc', pub: true }], edges: [] };
    seedRevision(c, c.nodes[0], [], [{ name: 'cache', offering: 'cache' }], () => true);
    const ids = new Set(c.nodes.map((n) => n.id));
    expect(c.edges.filter((e) => ids.has(e.id))).toEqual([]);
    const old: Canvas = { env: 'test', scope: 'svc', nodes: [...c.nodes], edges: [{ id: 'use:svc:cache', kind: 'claim', from: 'stage:svc', to: 'use:svc:cache', pub: true }] };
    seedRevision(old, old.nodes[0], [], [{ name: 'cache', offering: 'cache' }], () => true);
    expect(old.edges.map((e) => e.id)).toEqual(['usec:svc:cache']);
    // its box holds a values object of its own, so a value typed in its form is kept (the form writes into it)
    expect(c.nodes.filter((n) => n.kind === 'offering').every((n) => n.values && typeof n.values === 'object')).toBe(true);
  });
});

describe('the builder\'s Add list and backup mark (cold test 2 M1, backlog item 9)', () => {
  it('M1: each offering shows its summary, the same words the Offerings cards show, and a golden path its own', () => {
    const p = paletteOf([off('postgresql', 'relational', { cat: 'data', summary: 'A managed PostgreSQL database' }), off('redis', 'keyValue')], [{ n: 'http-service', key: 'k', v: '1', prov: 'declared', pub: 'p', summary: 'An HTTP service' }]);
    expect(p.map((x) => [x.label, x.sum])).toEqual([['postgresql', 'A managed PostgreSQL database'], ['redis', undefined], ['http-service', 'An HTTP service']]);
  });
  it('M1: the attaches tag says in plain words what attaching means and what it goes on', () => {
    expect(attachTip('certificate', PAIRS)).toMatch(/^It attaches: drag it onto .+, and the platform sets it up there\. No service calls it\.$/);
    expect(attachTip('postgresql', PAIRS), 'not attachable').toBe('');
    expect(attachTag('certificate', PAIRS)).toMatch(/^attaches to .+/); expect(attachTag('postgresql', PAIRS)).toBe('');
  });
  it('item 9: the canvas has no restore and no back up now; its backup mark links to the box\'s own page', () => {
    const src = import.meta.glob('./ServiceBuilder.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>;
    const s = src['./ServiceBuilder.svelte'];
    expect(s).not.toMatch(/data-cb-restore|Restore…|Back up now/);
    expect(s).toMatch(/href=\{boxHref\([^)]*\)\} data-cb-mark/);
  });
});


describe('a block\'s own code (cold test 3 C12)', () => {
  it('shows the selected box\'s definition, then the change its service makes', () => {
    const c = empty(); const a = svc(c, 'a', { pub: true }); const db = offering(c, 'orders-db', 'postgresql');
    edge(connect(c, a.id, db.id, PAIRS));
    const k = blockCodeOf(c, db, changesOf(c, OFFS, {}).now);
    expect(k.title).toBe('orders-db');
    expect(k.files[0]).toEqual({ name: 'orders-db.yaml', kind: 'draft block', text: 'name: orders-db\noffering: postgresql\nusedBy: a\nvalues:\n  size: m' });
    expect(k.files.slice(1).map((f) => f.name)).toEqual(['01-service-a.yaml']);
    expect(blockCodeOf(c, a, []).files[0].text).toBe('name: a\nuses:\n  - name: orders-db\n    offering: postgresql\ninterfaces: []');
    // cold test 8 C22: a published block the draft changes reads as the draft; one it leaves alone as published
    expect(blockCodeOf(c, a, changesOf(c, OFFS, {}).now).files[0].kind).toBe('draft: differs from the published block');
    expect(blockCodeOf(c, a, []).files[0].kind).toBe('published block');
    expect(blockCodeOf(c, db, changesOf(c, OFFS, {}).now).mcp).toMatch(/^pacto_block_plan \{\n {2}"kind": "service"/);
  });
  it('r5 M8: a service\'s code names its owner and the blocks it uses, beside its interfaces', () => {
    const c = empty(); const a = svc(c, 'a', { pub: true }); const db = offering(c, 'orders-db', 'postgresql');
    edge(connect(c, a.id, db.id, PAIRS));
    expect(blockCodeOf(c, a, [], 'payments').files[0].text).toBe('name: a\nowner: payments\nuses:\n  - name: orders-db\n    offering: postgresql\ninterfaces: []');
  });
});
// The builder's details panel for the service it edits (cold test 3 lane J): a service it had that disappears (removed from
// the drawing, or its read answers that Pacto no longer has it) is gone, never a read that waits forever.
describe('scopeState', () => {
  const none = { drawn: false, found: false };
  it('reads a service until its read answers, then draws it', () => {
    expect(scopeState('', false, 'pending', none)).toBe('pick');
    expect(scopeState('a', false, 'pending', none)).toBe('reading');
    expect(scopeState('a', false, 'found', { drawn: false, found: true })).toBe('reading');
    expect(scopeState('a', true, 'found', { drawn: true, found: true })).toBe('here');
    expect(scopeState('new', true, 'absent', { drawn: true, found: false })).toBe('here');
  });
  it('a name Pacto never had is unknown', () => { expect(scopeState('nope', false, 'absent', none)).toBe('unknown'); });
  it('a new service removed from the drawing is gone, never reading', () => {
    expect(scopeState('payments-new-service', false, 'absent', { drawn: true, found: false })).toBe('gone');
  });
  it('a published service whose read answers not found is gone, even while still drawn', () => {
    expect(scopeState('a', true, 'absent', { drawn: true, found: true })).toBe('gone');
  });
});

// cold test 5 C12 (r4 M13): a service's own fields are edited in the builder like any other block, and planned through
// the same changes as every other edit
describe('a service edits its own fields', () => {
  const pub = (): Canvas => ({ env: 'dev', scope: 'fees', nodes: [{ id: 'stage:fees', kind: 'service', name: 'fees', start: { k: 'existing' }, pub: true, owner: 'payments', domain: 'payments', ports: [{ name: 'api', port: 8080, protocol: 'http' }], base: { owner: 'payments', domain: 'payments', ports: [{ name: 'api', port: 8080, protocol: 'http' }] } }], edges: [] });
  it('plans nothing until a field changes', () => {
    expect(changesOf(pub(), OFFS, {}).now).toEqual([]);
    expect(changeItemsOf(pub())).toEqual([]);
  });
  it('plans its owner, domain and interfaces as one edit of the service, said in words', () => {
    const c = pub(), n = c.nodes[0];
    n.owner = 'billing'; n.domain = 'finance'; n.ports = [{ name: 'api', port: 8081, protocol: 'http' }, { name: 'rpc', port: 9090, protocol: 'grpc' }];
    const [ch] = changesOf(c, OFFS, {}).now;
    expect(ch).toMatchObject({ kind: 'service', name: 'fees', edit: { owner: 'billing', domain: 'finance', remove_interfaces: ['api'], add_interfaces: [{ name: 'api', type: 'openapi', port: 8081 }, { name: 'rpc', type: 'grpc', port: 9090 }] } });
    expect(changeItemsOf(c).map((x) => x.text)).toEqual(['fees is owned by billing', 'fees is in the domain finance', 'fees offers api (HTTP on port 8081, was port 8080) and rpc (gRPC on port 9090)']); // cold test 8 M7: the old value beside the new
    n.ports = [];
    expect(changeItemsOf(c).map((x) => x.text)).toContain('fees stops offering api');
  });
  it('publishing makes what it published the new starting point', () => {
    const c = pub(); c.nodes[0].owner = 'billing';
    markPublished(c, []);
    expect(changesOf(c, OFFS, {}).now).toEqual([]);
  });
  it("a new service's domain is its scratch start's, so creating it makes one version", () => {
    const c = empty(); addNode(c, { kind: 'service', name: 'n1', start: { k: 'scratch' }, owner: 'payments', domain: 'payments' });
    const { now, later } = changesOf(c, OFFS, {});
    expect(now).toEqual([expect.objectContaining({ kind: 'service', start: { scratch: { interfaces: [], domain: 'payments' } } })]);
    expect(later).toEqual([]);
    expect(changeItemsOf(c)[0].text).toBe('Create service n1 from scratch, owned by payments, in the domain payments');
  });
  it('its form is the shared schema: name only while it is new, then owner and domain', async () => {
    expect(Object.keys(serviceSchema(true).properties ?? {})).toEqual(['name', 'owner', 'domain']);
    // R7-15: a published service's owner changes through OwnerEdit alone
    expect(Object.keys(serviceSchema(false).properties ?? {})).toEqual(['domain']);
    expect(Object.keys(serviceSchema(true, false).properties ?? {}), 'a golden path start takes no domain').toEqual(['name', 'owner']);
    // R15-forms: the name's shape is the server's, served once (GET /api/field-rules), never written here: absent until it lands
    resetCore();
    const served = vi.spyOn(api, 'fieldRules').mockResolvedValue({ namePattern: '^served$', nameMax: 7, reasonMax: 1, exceptionDays: 1, rules: [], sourceFields: {} });
    expect(serviceSchema(true).properties?.name.pattern).toBeUndefined();
    await vi.waitFor(() => expect([serviceSchema(true).properties?.name.pattern, serviceSchema(true).properties?.name.maxLength]).toEqual(['^served$', 7]));
    expect(served).toHaveBeenCalledTimes(1);
    served.mockRestore(); resetCore();
    // a new service's name is required, so the form shows it first, never folded under More settings (round 9)
    expect([serviceSchema(true, false).required, serviceSchema(false).required]).toEqual([['name', 'owner'], []]);
  });
});

// r4 C16: the picker keeps a single partial match when focus leaves it
describe('pickMatch', () => {
  const N = ['chargebacks-service', 'payments', 'payments-webhooks'];
  it('takes the exact name, else the only name that contains what was typed', () => {
    expect(pickMatch('chargebacks', N)).toBe('chargebacks-service');
    expect(pickMatch(' payments ', N)).toBe('payments');
    expect(pickMatch('pay', N)).toBe('');
    expect(pickMatch('nope', N)).toBe('');
    expect(pickMatch('', N)).toBe('');
  });
});

describe('nameRank (builder round 10 C15)', () => {
  it('ranks the name itself first, then a name it starts, then one it holds, then the rest', () => {
    expect(['edge-gateway', 'gateway', 'gateway-api', 'http-route'].sort((a, b) => nameRank(a, 'gateway') - nameRank(b, 'gateway'))).toEqual(['gateway', 'gateway-api', 'edge-gateway', 'http-route']);
    expect(nameRank('edge-gateway', '  Edge-Gateway ')).toBe(0);
    expect(nameRank('x', '')).toBe(3);
  });
});

describe('cold test 14 C6: a field that names another block reads what is attached to it', () => {
  it('shows the attached block as its one choice and says so, and leaves a field with nothing attached as it was', async () => {
    const { withAttached } = await import('./canvas.ts');
    const sch = () => ({ type: 'object', properties: { backup: { type: 'string', description: 'raw' }, backupBucket: { type: 'string' } } }) as never;
    const tune = [{ k: 'backup', p: { dependency: 'backup' } }, { k: 'backupBucket', p: { dependency: 'bucket' } }] as never;
    const out = withAttached(sch(), tune, (dep) => (dep === 'backup' ? 'postgresql-backup' : '')) as { properties: Record<string, { enum?: string[]; default?: string; description?: string }> };
    expect(out.properties.backup).toMatchObject({ enum: ['postgresql-backup'], default: 'postgresql-backup', description: 'Set by postgresql-backup, which is attached to it. To change it, attach another backup or remove postgresql-backup.' });
    expect(out.properties.backupBucket).toEqual({ type: 'string' });
  });
});

describe('cold test 14 C2: the Attach question comes from the draft', () => {
  it('asks for the first unattached block with a target, skips what was set aside, and is null when nothing is left', async () => {
    const { standingPick } = await import('./canvas.ts');
    const t = (id: string) => (id === 'crt' ? ['db', 'env'] : id === 'bk' ? ['db'] : []);
    expect(standingPick(['x', 'crt', 'bk'], new Set(), t)).toEqual({ from: 'crt', ids: ['db', 'env'] });
    expect(standingPick(['crt', 'bk'], new Set(['crt']), t)).toEqual({ from: 'bk', ids: ['db'] });
    expect(standingPick(['crt'], new Set(['crt']), t)).toBeNull();
  });
});

// cold test 16 B1: Kubernetes expands $(VAR) only in an env entry's value, command and args. The paths of a generated
// workload snippet that hold one anywhere else, where the pod would read it as typed.
function unexpanded(yaml: string): string[] {
  const out: string[] = [];
  const walk = (v: unknown, path: (string | number)[]) => {
    if (typeof v === 'string') { if (v.includes('$(')) { const ok = path.includes('command') || path.includes('args') || (path.at(-1) === 'value' && path.at(-3) === 'env'); if (!ok) out.push(path.join('.')); } return; }
    if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) walk(x, [...path, Array.isArray(v) ? Number(k) : k]);
  };
  walk(load(yaml), []);
  return out;
}
describe('cold test 16 B1: every generated snippet', () => {
  it('the check finds $(VAR) outside env values, command and args', () => {
    expect(unexpanded('env:\n  - name: A\n    value: "$(B)"\ncommand: ["sh", "$(X)"]\nargs:\n  - $(Y)\n')).toEqual([]);
    expect(unexpanded('volumes:\n  - name: v\n    secret:\n      secretName: a-$(ENVIRONMENT)-tls\n')).toEqual(['volumes.0.secret.secretName']);
  });
});

// cold test 17 B2: a dependency row on a route shows one combined status, never a green check over an open finding
import { routeStatus as rs17 } from './canvas.ts';
describe('cold test 17 B2: the route row reads its open findings', () => {
  it('says the combined status with the findings, and the plain route only once none is open', () => {
    const gw = { name: 'edge-gateway', owner: 'bookings', envs: ['test', 'prod'] };
    expect(rs17('its api interface', gw, ['test'], 'a.b', 'route configured, edge-gateway not running in test yet, address does not answer')).toEqual({ tone: 'warn', word: 'Not answering yet', what: 'routes its api interface through it at https://a.b/: serves test; route configured, edge-gateway not running in test yet, address does not answer' });
    expect(rs17('its api interface', gw, ['test'], 'a.b').tone).toBe('ok');
  });
});

// RC46 (unified audit round 2 V02): a draft is keyed to the revision it edits, cleared on publish, re-based over a newer
// published version, refused in a tab another tab published it from, and never left behind by a door's untouched start
import { pendingOf, draftMoved, seqOf, rebase, waitingDraft, templateFiles } from './canvas.ts';
describe('RC46 draft keyed to its base revision (V02)', () => {
  beforeEach(() => localStorage.clear());
  it('clears the draft once publishing leaves nothing unpublished, and keeps it while something is', () => {
    const c = loadCanvas('dev', 'pay', 'a'); const s = svc(c, 'pay'); const o = offering(c, 'cache');
    c.edges.push({ id: 'e1', kind: 'claim', from: s.id, to: o.id });
    expect(pendingOf(c)).toBe(true);
    saveCanvas(c);
    // one change, as Review and publish lists it: the claim on cache (the offering it brings is the same item)
    expect(waitingDraft('pay', 'a'), 'the service page sees it').toMatchObject({ changes: 1 });
    markPublished(c, []);
    expect(pendingOf(c), 'everything published').toBe(false);
    saveCanvas(c);
    expect(Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:')), 'publishing clears the draft').toEqual([]);
    expect(waitingDraft('pay', 'a')).toBeNull();
  });
  it('a stale tab is refused: the draft another tab published or changed is never published twice', () => {
    const c = loadCanvas('dev', 'pay', 'a'); svc(c, 'pay');
    const mine = saveCanvas(c);
    expect(seqOf(c.id)).toBe(mine);
    expect(draftMoved(c, mine), 'the tab that kept it last plans it').toBe('');
    // another tab changes it
    const other = loadCanvas('dev', 'pay', 'a'); offering(other, 'redis'); saveCanvas(other);
    expect(draftMoved(c, mine)).toMatch(/changed in another tab/);
    // another tab publishes it: the stored draft is gone
    other.nodes = other.nodes.filter((n) => n.kind === 'service'); markPublished(other, []); saveCanvas(other);
    expect(draftMoved(c, mine)).toMatch(/published or discarded in another tab/);
    // a door's untouched start is kept nowhere, so its stamp is none and nothing moved it
    const door = loadCanvas('dev', 'gp', 'a'); svc(door, 'gp'); door.untouched = true;
    expect(draftMoved(door, saveCanvas(door))).toBe('');
  });
  it('a door\'s start the person never changed is no draft: a visit leaves none behind and offers none to continue', () => {
    const c = loadCanvas('dev', '', 'a'); addNode(c, { kind: 'service', name: 'payments-http-service', start: { k: 'golden-path', ref: 'oci://r/http-service', gp: 'http-service' } }); c.scope = 'payments-http-service';
    c.untouched = true; saveCanvas(c);
    expect(Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:'))).toEqual([]);
    expect(newDrafts('a')).toEqual([]);
    delete c.untouched; saveCanvas(c);
    expect(newDrafts('a'), 'the first change of the person keeps it').toEqual(['payments-http-service']);
  });
  it('re-bases on a newer published version: fields the person did not change follow it, theirs stay, nothing is invented', () => {
    const c = loadCanvas('dev', 'pay', 'a');
    const n = svc(c, 'pay', { pub: true, owner: 'team-a', domain: 'payments', ports: [], base: { owner: 'team-a', domain: 'payments', ports: [] } });
    expect(rebase(c, 'pay', '1.0.0', {}), 'the first read only records the base').toBe(false);
    expect(c.rev).toBe('1.0.0');
    n.domain = 'billing';
    expect(rebase(c, 'pay', '1.1.0', { owner: 'team-b', domain: 'checkout', ports: [{ name: 'api', port: 8080, protocol: 'http' }] }, true)).toBe(true);
    expect(n.owner, 'unchanged: follows the newest').toBe('team-b');
    expect(n.domain, 'changed by the person: stays theirs').toBe('billing');
    // a golden path's draft drew no interface: the published api is followed, never "stops offering api"
    expect(n.ports).toEqual([{ name: 'api', port: 8080, protocol: 'http' }]);
    expect(changeItemsOf(c).map((x) => x.text).join(' ')).not.toMatch(/stops offering/);
    // a preview of the draft (and its discard) is never "published since this draft started"
    expect(rebase(c, 'pay', '1.2.0-preview.fd4f3b10', {})).toBe(false);
    expect(rebase(c, 'pay', '1.2.0-preview.fd4f3b10.discarded', {})).toBe(false);
    expect(c.rev).toBe('1.1.0');
  });
  // R14-08 (RC46) class property: after the person's own publish moves the base to v, no read the server orders no newer (a
  // snapshot taken before it landed) re-bases the draft or says "published since this draft started". The order is the
  // server's (R15-fields: Served.newer), handed in; rebase compares no versions itself
  it('never moves a base backwards: every stale read after your own publish keeps the base and says nothing', () => {
    const vs = ['1.4.0', '1.5.0', '1.5.1', '1.6.0', '1.8.0', '1.9.0', '1.10.0', '2.0.0'];
    for (let i = 0; i < vs.length; i++) for (let j = 0; j < vs.length; j++) {
      const c = loadCanvas('dev', 'pay', 'a');
      svc(c, 'pay', { pub: true, owner: 'team-a', base: { owner: 'team-a' } });
      c.rev = vs[i]; // the base after the person's own publish
      const moved = rebase(c, 'pay', vs[j], {}, i === j ? null : j > i);
      expect(moved, `${vs[i]} then a read of ${vs[j]}`).toBe(j > i);
      expect(c.rev).toBe(vs[Math.max(i, j)]);
    }
  });
});

// RC08 (unified audit round 2 V14): one golden-path expansion read by the drawing and the Code view
describe('RC08 golden-path expansion (V14)', () => {
  it('the drawing and Code list the same interfaces and configurations the golden path brings', () => {
    const c = empty();
    const s = addNode(c, { kind: 'service', name: 'payments-http-service', owner: 'payments', start: { k: 'golden-path', ref: 'oci://r/http-service', gp: 'http-service' }, ports: [{ name: 'api', port: 8080, protocol: 'http' }] });
    c.nodes.push({ id: 'tmpl:db', kind: 'offering', name: 'database', offering: 'postgresql', pub: true, tmpl: 'http-service', values: { size: 'small' } });
    c.edges.push({ id: 'tmplc:db', kind: 'claim', from: s.id, to: 'tmpl:db', pub: true });
    const f = templateFiles(c);
    expect(f).toHaveLength(1);
    expect(f[0].kind).toMatch(/golden path http-service/);
    const doc = load(f[0].text) as { configurations: { name: string; offering: string }[]; interfaces: { name: string }[] };
    // every template block the drawing shows is in the generated contract, and nothing else
    expect(doc.configurations.map((x) => x.name)).toEqual(c.nodes.filter((n) => n.tmpl).map((n) => n.name));
    expect(doc.interfaces.map((x) => x.name)).toEqual(['api']);
    const k = codeOf('payments-http-service', changesOf(c, [], {}).now, f);
    expect(k.files.map((x) => x.name)).toContain('payments-http-service/pacto.yaml');
    expect(templateFiles(empty())).toEqual([]);
  });
  // audit r3 W18: the start carries the golden path's contract and its digest-pinned reference, read once; the generated
  // contract keeps the template's interfaces and policies, comes first in Code, and the change is named as the service
  it('expands the template with its pinned reference into one draft every surface reads (W18)', () => {
    const c = empty(), ref = 'oci://reg.io/acme/http-service@sha256:' + 'a'.repeat(64);
    const doc = { pactoVersion: '2.6', service: { name: 'http-service', version: '1.1.0', owner: { team: 'platform' }, summary: 'An HTTP API', template: { skeletons: [] } }, interfaces: [{ name: 'api', type: 'openapi', ref: 'interfaces/openapi.yaml' }], policies: [{ name: 'http-standards', ref: 'oci://r/platform-http-policy:1.0.1' }] };
    addNode(c, { kind: 'service', name: 'refunds-api', owner: 'payments', start: { k: 'golden-path', ref, gp: 'http-service', doc }, ports: [] });
    const f = templateFiles(c), d = load(f[0].text) as { service: Record<string, unknown>; interfaces: { name: string }[]; policies: { name: string }[] };
    expect(d.service).toMatchObject({ name: 'refunds-api', owner: { team: 'payments' }, origin: ref });
    expect(d.service.template, 'the template section stays with the golden path').toBeUndefined();
    expect(d.interfaces.map((x) => x.name), 'the HTTP interface the card promises').toEqual(['api']);
    expect(d.policies.map((x) => x.name), 'and its baseline policy').toEqual(['http-standards']);
    const cs = changesOf(c, [], {}).now, k = codeOf('refunds-api', cs, f);
    expect(cs[0].start).toEqual({ golden_path: ref });
    expect(k.files[0].name, 'the generated contract first').toBe('refunds-api/pacto.yaml');
    expect(k.files[1].name).toBe('01-service-refunds-api.yaml') // numbered as plan-1, the order the commands plan it;
    expect(k.files.some((x) => /^\d+-golden-path-/.test(x.name)), 'never a golden path named after the service').toBe(false);
  });
});

// R5-02 (RC08): the drawing shows everything the golden path brings, its baseline policy included, and the generated
// contract keeps the policy a policy, never a configuration
import { gpPolicies } from './canvas.ts';
describe('golden-path start draws its policies (R5-02)', () => {
  it('each policy of the golden path is a policy block beside the service, in the contract once', () => {
    const c = empty(), ref = 'oci://reg.io/acme/http-service:1.0.0';
    const doc = { service: { name: 'http-service' }, interfaces: [{ name: 'api' }], policies: [{ name: 'http-standards', ref: 'oci://r/platform-http-policy:1.0.1' }] };
    const s = addNode(c, { kind: 'service', name: 'payout-notify', owner: 'payments', start: { k: 'golden-path', ref, gp: 'http-service', doc }, ports: [] });
    const ps = gpPolicies(c, s.id, 'http-service', doc);
    expect(ps.map((p) => [p.name, modelOf(p, [])])).toEqual([['http-standards', 'policy']]);
    expect(ownerOf(c, ps[0].id)).toBe(s.id);
    expect(gpPolicies(c, s.id, 'http-service', doc), 'expanded once').toEqual([]);
    const d = load(templateFiles(c)[0].text) as { configurations: unknown[]; policies: { name: string }[] };
    expect(d.configurations).toEqual([]);
    expect(d.policies.map((x) => x.name)).toEqual(['http-standards']);
    expect(changesOf(c, [], {}).now.map((x) => x.kind), 'a template block is never planned here').toEqual(['golden-path']);
  });
});

// audit r3 W13 (RC25): Plan the upgrade's Change carries the package into the builder, which opens on it
import { upgradeSaid } from './canvas.ts';
describe('Plan the upgrade carries its intent (W13)', () => {
  it('names the package, the fixing version and the advisory', () => {
    expect(upgradeSaid('payments-reconciler', 'jsonkit', '1.9.4', 'CVE-2026-48213')).toBe('Plan the upgrade of jsonkit: bump jsonkit to 1.9.4 in payments-reconciler and rebuild, which fixes CVE-2026-48213; the next version you publish here carries it through the same gates.');
    const vuln = Object.values(import.meta.glob('./ViewVuln.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>)[0];
    const sb = Object.values(import.meta.glob('./ServiceBuilder.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>)[0];
    expect(vuln).toMatch(/upgrade: fix \? `\$\{pkg\}@\$\{fix\}` : pkg, cve: id/);
    expect(sb).toMatch(/qp\.get\('upgrade'\)/);
  });
});

// RC09 (audit r3 W17, B2): a declare start expands once into the one draft, and Review, Code and the drawing read it
import { expandDeclare } from './canvas.ts';
describe('RC09 the declare expansion (W17)', () => {
  const SEED = { name: 'legacy-billing', workload: 'shop/Deployment/legacy-billing', owner: 'billing-ops', deps: ['loyalty-service', 'payments-service', 'postgresql'], observed: ['prod'] };
  const isOff = (n: string) => OFFS.some((o) => o.n === n);
  it('carries the owner, the calls, the data store as an offering it uses and where it runs', () => {
    const c = empty();
    const me = expandDeclare(c, SEED, isOff, 'payments');
    expect(me.owner).toBe('billing-ops');
    expect(me.start).toEqual({ k: 'workload', workload: SEED.workload, observed: ['prod'] });
    // postgresql is a data store the service uses, never a service it calls
    expect(c.nodes.filter((n) => n.kind === 'service' && n.id !== me.id).map((n) => n.name)).toEqual(['loyalty-service', 'payments-service']);
    expect(c.nodes.find((n) => n.name === 'postgresql')).toMatchObject({ kind: 'offering', offering: 'postgresql', pub: true });
    expect(c.edges.find((e) => e.to === 'use:legacy-billing:postgresql')?.kind).toBe('claim');
    // Review: owned by the proposed owner, calls named without a restart (a declared workload restarts nothing)
    const said = sentencesOf(c);
    expect(said[0]).toBe('Create service legacy-billing from a running workload, owned by billing-ops');
    expect(said.filter((x) => /calls/.test(x))).toEqual(['legacy-billing calls loyalty-service, right after legacy-billing is created', 'legacy-billing calls payments-service, right after legacy-billing is created']);
    expect(said.join(' ')).not.toMatch(/restarts|calls postgresql/);
    // Code: the start names the workload and the owner
    const { now } = changesOf(c, OFFS, {});
    expect(now[0]).toMatchObject({ kind: 'service', name: 'legacy-billing', owner: 'billing-ops', start: { workload: SEED.workload } });
  });
  it('owns it by the team when no source proposes an owner, and reads the owner back through the canvas', () => {
    const c = empty();
    expect(expandDeclare(c, { ...SEED, owner: '' }, isOff, 'payments').owner).toBe('payments');
    expect(c.nodes[0].owner).toBe('payments');
  });
});

// R7-08 (RC03): an offering a proposal still waits to publish is on the Add list, muted with why, never left out
import { describe as d8, it as i8, expect as e8 } from 'vitest';
d8('R7-08: the Add list shows a waiting offering', () => {
  i8('a waiting proposal is a muted item with its reason; one already in the catalog is not added twice', () => {
    const items = paletteOf([{ n: 'redis', key: 'k', prov: 'declared' } as never], [], new Map([['events-queue', 'waits for team platform to review it'], ['redis', 'waits']]));
    const w = items.filter((x) => x.key.startsWith('wait:'));
    e8(w.map((x) => [x.label, x.muted])).toEqual([['events-queue', 'proposed: it waits for team platform to review it']]);
  });
});

// R7-36: the builder's messages never place its panel by layout ("on the right"): at 390 px the panel sits below the drawing
import { readFileSync as rf36 } from 'node:fs';
import { join as jn36 } from 'node:path';
i8('R7-36: no builder message names where its panel sits on screen', () => {
  // comments cut until none is left, so a comment a cut puts together is cut too
  let src = rf36(jn36(__dirname, 'ServiceBuilder.svelte'), 'utf8').replace(/\/\/.*$/gm, '');
  for (let prev = ''; prev !== src; ) { prev = src; src = src.replace(/<!--[\s\S]*?-->/g, ''); }
  e8([...src.matchAll(/[`'"][^`'"\n]*\b(on the right|on the left|on the side)\b[^`'"\n]*[`'"]/g)].map((m) => m[0].slice(0, 80))).toEqual([]);
});

// R7-13: Plan the upgrade's target says where the bump is made and what publishes it, so the builder that opens with no
// change on its drawing never answers it with a bare "Nothing to publish"; it opens where the advisory runs furthest
import { upgradeTarget } from './canvas.ts';
i8('R7-13: the package bump target', () => {
  e8(upgradeTarget('payments-reconciler', 'jsonkit', '1.9.4', 'CVE-2026-48213')).toBe("Target: bump jsonkit to 1.9.4 in payments-reconciler's code to fix CVE-2026-48213. Nothing on this drawing changes for it: the next version of payments-reconciler your CI publishes carries it through the same gates.");
  const sb = rf36(jn36(__dirname, 'ServiceBuilder.svelte'), 'utf8');
  e8(sb).toMatch(/data-cb-upgrade>\{upTarget\}/);
  e8(sb).toMatch(/qp\.get\('cve'\) \? runsIn\.at\(-1\)/);
});
// R7-14: the services to call are paged at scale, never cut at a fixed number with the rest out of reach
i8('R7-14: the Add list pages its services to call', () => {
  const sb = rf36(jn36(__dirname, 'ServiceBuilder.svelte'), 'utf8');
  e8(sb).not.toMatch(/plainSvcs\.slice\(0, \d+\)/);
  e8(sb).toMatch(/data-cb-svcpage onclick=\{\(\) => \(svcShown \+= SVC_PAGE\)\}/);
});

describe('callRange: a service the builder adds to call declares the versions it accepts', () => {
  // R15-fields: the range is the server's (POST /api/versions/order accepts, pkg/semver Widen) for the tag the ref pins
  it('writes the range the server serves for the pinned tag, and none when the ref pins none or the server answers none', () => {
    const accepts = { '2.3.1': '^2.0.0', 'v1.0.0': '^1.0.0' };
    expect(refTag('oci://localhost:5000/acme/ledger:v1.0.0@sha256:abc')).toBe('v1.0.0');
    expect(callRange('ghcr.io/acme/analytics-pipeline:2.3.1@sha256:abc', accepts)).toEqual({ compatibility: '^2.0.0' });
    expect(callRange('oci://localhost:5000/acme/ledger:v1.0.0', accepts)).toEqual({ compatibility: '^1.0.0' });
    expect(callRange('oci://localhost:5000/acme/ledger@sha256:abc', accepts)).toEqual({});
    expect(callRange('oci://localhost:5000/acme/ledger:edge', accepts), 'no range of its own').toEqual({});
  });
});

import { noBackupField } from './canvas.ts';
// R11-06 (RC64): Back up this database is a database's one backup form: the field its attach pair lands on (AttachPair.input)
// leaves the form, whatever the field or the backup offering is called (a block a person makes behaves like a starter one)
it('a database\'s form drops the field the backup attachment lands on, and from required (R11-06)', () => {
  const sc = { properties: { size: { type: 'string' }, keeper: { type: 'string' } }, required: ['size', 'keeper'] };
  expect(noBackupField(sc, 'keeper')).toEqual({ properties: { size: { type: 'string' } }, required: ['size'] });
  const nested = { properties: { size: { type: 'string' }, ops: { properties: { keeper: { type: 'string' }, w: { type: 'string' } }, required: ['keeper'] } } };
  expect(noBackupField(nested, 'ops.keeper')).toEqual({ properties: { size: { type: 'string' }, ops: { properties: { w: { type: 'string' } }, required: [] } } });
  const none = { properties: { size: { type: 'string' } } };
  expect(noBackupField(none, 'keeper')).toBe(none);
  expect(noBackupField(none, 'keeper.x')).toBe(none);
});

// R18-06 (RC05): a block with a host of its own in each environment (a certificate the builder preset per environment
// from the server's suggestion) writes the first once and the other environment's in that environment's values, so two
// environments sharing a cluster never ask for one host
describe('a block with a host per environment', () => {
  it('writes the first host once and each other environment\'s apart', () => {
    const c = empty(); c.scope = 'api';
    const api = svc(c, 'api');
    const cert = offering(c, 'postgresql-certificate', 'certificate');
    cert.values = { host: 'postgresql.test' }; cert.hosts = { test: 'postgresql.test', prod: 'postgresql.prod' };
    c.edges.push({ id: `claim:${api.id}:${cert.id}`, kind: 'claim', from: api.id, to: cert.id });
    const CERT = OFFS.map((o) => (o.n === 'certificate' ? { ...o, tune: [...o.tune, { k: 'host', kind: 'any' as const, p: { tier: 'tunable' } as never }] } : o));
    const ed = changesOf(c, CERT, {}, { envs: ['test', 'prod'], declared: ['test', 'prod'], gws: {} }).now[0].edit as Record<string, Record<string, unknown>[]>;
    expect(JSON.stringify(ed.add_configuration_refs)).toContain('postgresql.test');
    expect(ed.set_environment_values).toEqual([{ environment: 'prod', configuration: 'postgresql-certificate', values: { host: 'postgresql.prod' } }]);
  });
});
