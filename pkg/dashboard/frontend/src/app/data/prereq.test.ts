import { describe, expect, it } from 'vitest';
import { prereqsOf, blocksOfRevision, answersIn, inCluster, resolvedBy, openSaid, envParts, routeSaid, hostsByRule } from './prereq.ts';
import { prereqBlocks, type Canvas } from '../views/arrives/canvas.ts';
import { prereqChecks } from '../views/arrives/review.ts';
import { readiness } from '../kit/readiness.ts';

// one draft drawn in the builder and the revision it publishes: the same blocks, read by the two adapters
const canvas: Canvas = { env: 'test', scope: 'pay', nodes: [
  { id: 's', kind: 'service', name: 'pay' },
  { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', values: { version: '16' } },
  { id: 'crt', kind: 'offering', name: 'postgresql-certificate', offering: 'certificate', values: { host: 'postgresql.pay.apps.example.io', issuer: 'internal-ca' } },
  { id: 'web', kind: 'offering', name: 'web', offering: 'http-route', values: { host: 'pay.apps.example.io', visibility: 'public', gateway: 'edge-gateway' } },
], edges: [
  { id: 'c1', kind: 'claim', from: 's', to: 'db' }, { id: 'c2', kind: 'claim', from: 's', to: 'crt' }, { id: 'c3', kind: 'claim', from: 's', to: 'web' },
  { id: 'a1', kind: 'attach', from: 'crt', to: 'db' },
] };
type Box = { name: string; values: Record<string, string>; uses: string[] };
const revision: Box[] = [
  { name: 'postgresql', values: { version: '16', 'tls.certificate': 'postgresql-certificate' }, uses: ['postgresql-certificate'] },
  { name: 'postgresql-certificate', values: { host: 'postgresql.pay.apps.example.io', issuer: 'internal-ca' }, uses: [] },
  { name: 'web', values: { host: 'pay.apps.example.io', visibility: 'public', gateway: 'edge-gateway' }, uses: [] },
];
const o = { svc: 'pay', envs: ['test', 'prod'], gateways: { 'edge-gateway': { envs: ['prod'] } } };

describe('the one prerequisite rule (cold test 14 B3, C10)', () => {
  it('review, the approve dialog and the service page read the same findings', () => {
    const review = prereqsOf(prereqBlocks(canvas, 's'), o), status = prereqsOf(blocksOfRevision(revision), o);
    expect(review.map((p) => p.code).sort()).toEqual(['GatewayNotRunning', 'HostNeedsDnsRecord', 'WorkloadNeedsTls']);
    expect(status).toEqual(review);
    // review: each finding is a warning, so the verdict is never "found no problem" beside it
    expect(readiness(prereqChecks(review)).state).toBe('warn');
  });
  it('an in-cluster host needs no DNS record, and a certificate on a route takes its gateway\'s', () => {
    expect(inCluster('postgresql')).toBe(true);
    expect(inCluster('postgresql.pay.svc.cluster.local')).toBe(true);
    expect(inCluster('postgresql.pay.apps.example.io')).toBe(false);
    const local = revision.map((b) => (b.name === 'postgresql-certificate' ? { ...b, values: { ...b.values, host: 'postgresql' } } : b));
    expect(prereqsOf(blocksOfRevision(local), o).map((p) => p.code)).toEqual(['WorkloadNeedsTls', 'GatewayNotRunning']);
    const onRoute: Box[] = [{ name: 'web', values: { host: 'a.b.c', gateway: 'g' }, uses: ['tls'] }, { name: 'tls', values: { host: 'a.b.c', issuer: 'public-ca' }, uses: [] }];
    expect(prereqsOf(blocksOfRevision(onRoute), { svc: 'pay', envs: [] })).toEqual([]);
  });
  it('an address answers only where its gateway runs, and an unread gateway says nothing', () => {
    const ps = prereqsOf(blocksOfRevision(revision), o);
    expect(answersIn(ps, 'web', 'test')).toBe(false);
    expect(answersIn(ps, 'web', 'prod')).toBe(true);
    expect(prereqsOf(blocksOfRevision(revision), { svc: 'pay', envs: ['test'] }).map((p) => p.code)).toEqual(['WorkloadNeedsTls', 'HostNeedsDnsRecord']);
  });
});

// cold test 15 B1: the dashboard's host rule decides every case of the fixture pkg/validation's HostAllowedFor reads too
import fixture from '../../../../../validation/testdata/host-rule.json';
import { hostError } from './prereq.ts';
describe('the one host rule agrees with the plan (cold test 15 B1)', () => {
  for (const x of fixture.cases) it(`${x.host} signed by ${x.issuer || 'no issuer'}: ${x.ok ? 'allowed' : 'refused'}`, () => {
    expect(hostError(x.host, x.issuer, fixture.domains) === '').toBe(x.ok);
  });
  it('a fix Pacto suggests passes the rule, and none is offered once the certificate runs', () => {
    const draft = prereqsOf(blocksOfRevision(revision), o).find((p) => p.code === 'HostNeedsDnsRecord')!;
    expect(draft.use).toEqual({ block: 'postgresql-certificate', host: 'postgresql' });
    expect(hostError(draft.use!.host, 'internal-ca', fixture.domains)).toBe('');
    expect(draft.fix).toContain('or use postgresql');
    expect(draft).toMatchObject({ state: 'open', team: 'platform', action: 'Request the DNS record from platform', href: '#/teams/platform' });
    const live = prereqsOf(blocksOfRevision(revision), { ...o, delivered: true }).find((p) => p.code === 'HostNeedsDnsRecord')!;
    expect(live.use).toBeUndefined();
    expect(live.fix).not.toContain('before you deliver');
    // a public issuer is never told to use a name inside the cluster
    const pub = revision.map((b) => (b.name === 'postgresql-certificate' ? { ...b, values: { ...b.values, issuer: 'public-ca' } } : b));
    const p = prereqsOf(blocksOfRevision(pub), o).find((x) => x.code === 'HostNeedsDnsRecord')!;
    expect(p.use).toBeUndefined();
    expect(p.fix).not.toContain('inside the cluster');
  });
  it('a draft that drops a finding resolves it, and the count says only what stays open', () => {
    const before = prereqsOf(blocksOfRevision(revision), o);
    const local = revision.map((b) => (b.name === 'postgresql-certificate' ? { ...b, values: { ...b.values, host: 'postgresql' } } : b));
    const after = prereqsOf(blocksOfRevision(local), o);
    const res = resolvedBy(before, after);
    expect(res.map((p) => [p.code, p.state])).toEqual([['HostNeedsDnsRecord', 'resolved']]);
    // named, never counted (convergence round 2, item 17)
    expect(openSaid([...after, ...res])).toMatch(/^open to-dos: /);
    expect(openSaid([...after, ...res]).split(', ').length).toBeLessThan(openSaid(before).split(', ').length);
    expect(openSaid([])).toBe('');
  });
});

describe('cold test 16 C1: a manual or outside prerequisite is one finding every surface reads', () => {
  it('a certificate on a block the app connects to is an open workload to-do, owned by the service team, naming every variable', () => {
    const ps = prereqsOf(blocksOfRevision(revision), { ...o, owner: 'payments', delivered: true });
    const w = ps.find((p) => p.code === 'WorkloadNeedsTls')!;
    expect(w).toMatchObject({ state: 'open', team: 'payments', block: 'postgresql-certificate', href: '#/teams/payments' });
    expect(w.text).toContain('POSTGRESQL_SSLROOTCERT and POSTGRESQL_TLS_URI');
    expect(w.text).toContain('stays open after you deliver');
    // the builder's draft and the published revision agree, and Review shows it as a warning, never "found no problem"
    expect(prereqsOf(prereqBlocks(canvas, 's'), { ...o, owner: 'payments' }).find((p) => p.code === 'WorkloadNeedsTls')).toEqual(prereqsOf(blocksOfRevision(revision), { ...o, owner: 'payments' }).find((p) => p.code === 'WorkloadNeedsTls'));
    expect(readiness(prereqChecks([w])).state).toBe('warn');
    expect(openSaid([w])).toBe(`open to-do: ${w.short}`);
  });
  it('an address looks live only once its gateway runs there and a gateway certificate covers it', () => {
    const gw = (certs: string[]) => ({ ...o, gateways: { 'edge-gateway': { envs: ['test', 'prod'], certs } } });
    const bare = prereqsOf(blocksOfRevision(revision), gw(['bookings.apps.example.io']));
    expect(bare.find((p) => p.code === 'GatewayCertMissing')?.text).toBe('https://pay.apps.example.io/ goes through edge-gateway, and its certificates cover only bookings.apps.example.io: TLS fails for pay.apps.example.io in test and prod until one covers it.');
    expect(answersIn(bare, 'web', 'prod')).toBe(false);
    const ok = prereqsOf(blocksOfRevision(revision), gw(['*.apps.example.io']));
    expect(ok.some((p) => p.code === 'GatewayCertMissing')).toBe(false);
    expect(answersIn(ok, 'web', 'prod')).toBe(true);
    // a wildcard covers one label only
    expect(prereqsOf(blocksOfRevision(revision), gw(['*.example.io'])).some((p) => p.code === 'GatewayCertMissing')).toBe(true);
  });
});

describe('envParts', () => {
  it('splits a sentence around the environment variable names it holds', () => {
    expect(envParts('reads POSTGRESQL_SSLROOTCERT and CACHE_TLS_URI now')).toEqual(['reads ', 'POSTGRESQL_SSLROOTCERT', ' and ', 'CACHE_TLS_URI', ' now']);
    expect(envParts('no names, TLS or ca.crt')).toEqual(['no names, TLS or ca.crt']);
  });
});

describe('cold test 17 B2: an outside prerequisite is checked for every environment the change reaches, on every surface', () => {
  // payments-webhooks routed through edge-gateway by a route connection (the builder) and the http-route it publishes
  const routed: Canvas = { env: 'test', scope: 'pay', nodes: [
    { id: 's', kind: 'service', name: 'pay', ports: [{ name: 'api', protocol: 'http', port: 8080 }] } as never,
    { id: 'g', kind: 'service', name: 'edge-gateway', gateway: true, pub: true } as never,
  ], edges: [{ id: 'r', kind: 'route', from: 's', to: 'g', port: 'api', hosts: { test: 'pay.test.apps.example.io', prod: 'pay.prod.apps.example.io' } }] };
  const hosts = (x: { hosts?: Record<string, string> }) => x.hosts;
  const pub: Box[] = [{ name: 'http-route-edge-gateway-api', values: { host: 'pay.test.apps.example.io', visibility: 'public', gateway: 'edge-gateway', interface: 'api' }, uses: [] }];
  const byEnv = { 'http-route-edge-gateway-api': { test: 'pay.test.apps.example.io', prod: 'pay.prod.apps.example.io' } };
  const gw = { owner: 'bookings', envs: ['dev', 'test', 'staging', 'prod'], running: [] as string[], certs: ['bookings.apps.example.io'], domains: { test: 'test.apps.example.io', prod: 'prod.apps.example.io' } };
  const o17 = { svc: 'pay', envs: ['test', 'prod'], gateways: { 'edge-gateway': gw }, owner: 'payments' };
  const review = prereqsOf(prereqBlocks(routed, 's', hosts as never), o17), page = prereqsOf(blocksOfRevision(pub, byEnv), o17);

  it('a route connection is a block of the rule, so Review and the service page list the same findings', () => {
    expect(review).toEqual(page);
    expect(review.map((p) => [p.code, p.host ?? '', p.env])).toEqual([
      ['GatewayCertMissing', 'pay.test.apps.example.io', 'test'], ['GatewayCertMissing', 'pay.prod.apps.example.io', 'prod'], ['GatewayNotRunning', '', 'test,prod']]);
  });
  it('the certificate to-do names each environment\'s own hostname, never only the first one', () => {
    expect(review.filter((p) => p.code === 'GatewayCertMissing').map((p) => p.text).join(' ')).toContain('pay.prod.apps.example.io');
  });
  it('delivered is not running: a gateway no target reports in an environment is not running there yet, owned by its team', () => {
    const n = review.find((p) => p.code === 'GatewayNotRunning')!;
    expect(n.text).toContain('edge-gateway is delivered to test and prod, but no target reports it running there yet');
    expect(n).toMatchObject({ team: 'bookings', who: 'team bookings', action: 'Ask team bookings', href: '#/teams/bookings' });
    expect(prereqsOf(blocksOfRevision(pub, byEnv), { ...o17, gateways: { 'edge-gateway': { ...gw, running: ['test', 'prod'], certs: ['*.test.apps.example.io', '*.prod.apps.example.io'] } } })).toEqual([]);
  });
  it('a host outside the gateway\'s base domain needs a DNS record from the platform team', () => {
    const off = prereqsOf(blocksOfRevision([{ ...pub[0], values: { ...pub[0].values, host: 'pay.example.com' } }]), { ...o17, gateways: { 'edge-gateway': { ...gw, running: ['test', 'prod'], certs: ['pay.example.com'] } } });
    expect(off.map((p) => [p.code, p.env, p.team])).toEqual([['HostNeedsDnsRecord', 'test,prod', 'platform']]);
  });
  it('Review never says "found no problem" while any route, certificate or DNS finding is open', () => {
    for (const code of ['GatewayCertMissing', 'GatewayNotRunning', 'HostNeedsDnsRecord', 'WorkloadNeedsTls'] as const) {
      const all = [...review, ...prereqsOf(blocksOfRevision(revision), { ...o, owner: 'payments' })].filter((p) => p.code === code);
      expect(all.length, code).toBeGreaterThan(0);
      expect(readiness(prereqChecks(all)).text, code).not.toContain('found no problem');
    }
  });
  it('cold test 17 M3: an open finding carries its action into Review, as the page draws it', () => {
    const c = prereqChecks(review)[0];
    expect(c.act).toBe('Ask team bookings');
    expect(typeof c.run).toBe('function');
  });
  it('a dependency row says one combined status, per environment too', () => {
    expect(routeSaid(review, 'http-route-edge-gateway-api')).toBe('route configured, no certificate of edge-gateway covers pay.test.apps.example.io, no certificate of edge-gateway covers pay.prod.apps.example.io, edge-gateway not running in test and prod yet, address does not answer');
    expect(routeSaid(review, 'http-route-edge-gateway-api', 'prod')).not.toContain('pay.test');
    expect(routeSaid([], 'x')).toBe('');
  });
  it('a gateway\'s own certificate is served by the gateway, so it asks no workload change of it', () => {
    const own = prereqsOf(blocksOfRevision([{ name: 'gateway', values: { domain: '*.apps.example.io', 'tls.certificate': 'gateway-tls' }, uses: ['gateway-tls'], offering: 'gateway' } as Box, { name: 'gateway-tls', values: { host: 'bookings.apps.example.io', issuer: 'public-ca' }, uses: [] }]), { svc: 'edge-gateway', envs: ['prod'], owner: 'bookings' });
    expect(own.map((p) => p.code)).toEqual(['HostNeedsDnsRecord']);
  });
});

describe('cold test 17 B2: a route published and not delivered yet names each environment\'s own address', () => {
  it('fills the environments its values files set by the host rule, and keeps a host set apart or one that follows no rule', () => {
    const ds = { test: 'apps.example.io', prod: 'apps.example.io' };
    expect(hostsByRule('pay', 'pay.test.apps.example.io', ['test', 'prod'], ds)).toEqual({ test: 'pay.test.apps.example.io', prod: 'pay.prod.apps.example.io' });
    expect(hostsByRule('pay', 'pay.test.apps.example.io', ['test', 'prod'], ds, { prod: 'shop.example.com' })).toEqual({ test: 'pay.test.apps.example.io', prod: 'shop.example.com' });
    expect(hostsByRule('pay', 'pay.example.com', ['test', 'prod'], ds)).toEqual({});
    expect(hostsByRule('pay', 'pay.test.apps.example.io', ['test', 'prod'], undefined)).toEqual({});
  });
});

// R18-59: Ask team X never stops at a copy: it says how to reach the team and links their page, on every surface
import { askTeam } from './prereq.ts';
import { ui } from '../ui.svelte.ts';
import { readFileSync } from 'node:fs';
it('Ask names the team and links where to reach them; no surface copies a request on its own', async () => {
  Object.assign(navigator, { clipboard: { writeText: async () => {} } });
  await askTeam({ request: 'please add a DNS record', who: 'team bookings', href: '#/teams/bookings' });
  expect(ui.toast).toContain('Reach team bookings through their page');
  expect(ui.tx.href).toBe('#/teams/bookings');
  for (const f of ['src/app/kit/Prereqs.svelte', 'src/app/views/arrives/review.ts']) expect(readFileSync(f, 'utf8'), f).not.toMatch(/send it to \$\{/);
});
