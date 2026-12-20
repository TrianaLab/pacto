import { describe, expect, it } from 'vitest';
import { prereqsOf, blocksOfRevision, answersIn, inCluster } from './prereq.ts';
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
const o = { svc: 'pay', envs: ['test', 'prod'], gateways: { 'edge-gateway': ['prod'] } };

describe('the one prerequisite rule (cold test 14 B3, C10)', () => {
  it('review, the approve dialog and the service page read the same findings', () => {
    const review = prereqsOf(prereqBlocks(canvas, 's'), o), status = prereqsOf(blocksOfRevision(revision), o);
    expect(review.map((p) => p.code).sort()).toEqual(['GatewayNotRunning', 'HostNeedsDnsRecord']);
    expect(status).toEqual(review);
    // review: each finding is a warning, so the verdict is never "found no problem" beside it
    expect(readiness(prereqChecks(review)).state).toBe('warn');
  });
  it('an in-cluster host needs no DNS record, and a certificate on a route takes its gateway\'s', () => {
    expect(inCluster('postgresql')).toBe(true);
    expect(inCluster('postgresql.pay.svc.cluster.local')).toBe(true);
    expect(inCluster('postgresql.pay.apps.example.io')).toBe(false);
    const local = revision.map((b) => (b.name === 'postgresql-certificate' ? { ...b, values: { ...b.values, host: 'postgresql' } } : b));
    expect(prereqsOf(blocksOfRevision(local), o).map((p) => p.code)).toEqual(['GatewayNotRunning']);
    const onRoute: Box[] = [{ name: 'web', values: { host: 'a.b.c', gateway: 'g' }, uses: ['tls'] }, { name: 'tls', values: { host: 'a.b.c', issuer: 'public-ca' }, uses: [] }];
    expect(prereqsOf(blocksOfRevision(onRoute), { svc: 'pay', envs: [] })).toEqual([]);
  });
  it('an address answers only where its gateway runs, and an unread gateway says nothing', () => {
    const ps = prereqsOf(blocksOfRevision(revision), o);
    expect(answersIn(ps, 'web', 'test')).toBe(false);
    expect(answersIn(ps, 'web', 'prod')).toBe(true);
    expect(prereqsOf(blocksOfRevision(revision), { svc: 'pay', envs: ['test'] }).map((p) => p.code)).toEqual(['HostNeedsDnsRecord']);
  });
});
