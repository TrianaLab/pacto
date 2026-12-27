import { describe, expect, it } from 'vitest';
import { prereqOf, prereqSaid, answersIn, resolvedBy, openSaid, envParts, routeSaid, hostsByRule, askTeam, type Served } from './prereq.ts';
import { ui } from '../ui.svelte.ts';
import { readFileSync } from 'node:fs';

// what the server answers (pkg/prereq, GET /api/fleet/prerequisites and BlockPlan.prerequisites): the rule itself is held
// by pkg/prereq's tests; the dashboard only draws it
const served = (code: Served['code'], block: string, env = '', host = '', short = `${code} of ${block}`): Served =>
  ({ id: [code, block, env, host].join(':'), code, block, ...(env ? { env } : {}), ...(host ? { host } : {}), text: `${short}.`, fix: 'Ask.', solved: `${block} no longer needs it`, short,
    team: code === 'HostNeedsDnsRecord' ? 'platform' : 'edge-gateway', teamKind: code === 'HostNeedsDnsRecord' ? 'team' : 'service', who: '', action: 'Ask', request: 'please' });
const route = 'http-route-edge-gateway-api';
const before = [served('GatewayCertMissing', route, 'test', 'pay.test.apps.example.io', 'no certificate of edge-gateway covers pay.test.apps.example.io'), served('GatewayNotRunning', route, 'test,prod', '', 'edge-gateway not running in test and prod yet'), served('HostNeedsDnsRecord', 'cert', '', 'db.example.io', 'no DNS record for db.example.io yet')].map(prereqOf);

describe('a served prerequisite (R15-fields)', () => {
  it('is open, and links the page of the team that owns its next step', () => {
    expect(before[0]).toMatchObject({ state: 'open', href: '#/services/edge-gateway' });
    expect(before[2].href).toBe('#/teams/platform');
    expect(prereqSaid(before[0])).toEqual({ open: true, tone: 'warn', word: 'Open' });
    expect(prereqSaid({ state: 'resolved' }).word).toBe('Resolved');
  });
  it('a draft that drops a finding resolves it, by the served id; the count says only what stays open', () => {
    const after = before.slice(1);
    const res = resolvedBy(before, after);
    expect(res.map((p) => [p.code, p.state])).toEqual([['GatewayCertMissing', 'resolved']]);
    expect(openSaid([...after, ...res])).toBe('open to-dos: edge-gateway not running in test and prod yet, no DNS record for db.example.io yet');
    expect(openSaid([after[0]])).toBe('open to-do: edge-gateway not running in test and prod yet');
    expect(openSaid([])).toBe('');
  });
  it('an address answers only where nothing stays open on it, and a dependency row says one combined status', () => {
    expect(answersIn(before, route, 'test')).toBe(false);
    expect(answersIn(before.slice(0, 1), route, 'prod')).toBe(true);
    expect(routeSaid(before, route)).toBe('route configured, no certificate of edge-gateway covers pay.test.apps.example.io, edge-gateway not running in test and prod yet, address does not answer');
    expect(routeSaid(before, route, 'prod')).not.toContain('pay.test');
    expect(routeSaid([], 'x')).toBe('');
  });
});

describe('envParts', () => {
  it('splits a sentence around the environment variable names it holds', () => {
    expect(envParts('reads POSTGRESQL_SSLROOTCERT and CACHE_TLS_URI now')).toEqual(['reads ', 'POSTGRESQL_SSLROOTCERT', ' and ', 'CACHE_TLS_URI', ' now']);
    expect(envParts('no names, TLS or ca.crt')).toEqual(['no names, TLS or ca.crt']);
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
it('Ask names the team and links where to reach them; no surface copies a request on its own', async () => {
  Object.assign(navigator, { clipboard: { writeText: async () => {} } });
  await askTeam({ request: 'please add a DNS record', who: 'team bookings', href: '#/teams/bookings' });
  expect(ui.toast).toContain('Reach team bookings through their page');
  expect(ui.tx.href).toBe('#/teams/bookings');
  for (const f of ['src/app/kit/Prereqs.svelte', 'src/app/views/arrives/ServiceBuilder.svelte']) expect(readFileSync(f, 'utf8'), f).not.toMatch(/send it to \$\{/);
});
