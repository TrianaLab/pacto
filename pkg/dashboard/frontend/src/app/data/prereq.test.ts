import { describe, expect, it } from 'vitest';
import { prereqsOf, blocksOfRevision, answersIn, inCluster, resolvedBy, openSaid, envParts } from './prereq.ts';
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
    expect(openSaid([...after, ...res])).toBe('2 open to-dos');
    expect(openSaid(before)).toBe('3 open to-dos');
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
    expect(openSaid([w])).toBe('1 open to-do');
  });
  it('an address looks live only once its gateway runs there and a gateway certificate covers it', () => {
    const gw = (certs: string[]) => ({ ...o, gateways: { 'edge-gateway': { envs: ['test', 'prod'], certs } } });
    const bare = prereqsOf(blocksOfRevision(revision), gw(['bookings.apps.example.io']));
    expect(bare.find((p) => p.code === 'GatewayCertMissing')?.text).toBe('https://pay.apps.example.io/ goes through edge-gateway, and its certificates cover only bookings.apps.example.io: TLS fails for pay.apps.example.io until one covers it.');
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
