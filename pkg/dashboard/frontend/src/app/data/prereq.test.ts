import { describe, expect, it, vi } from 'vitest';
import { prereqOf, prereqSaid, openSaid, envParts, askTeam, type Served } from './prereq.ts';
import { readPrereqs, type ServedRoute } from './api/databox.ts';
import { api } from '../../lib/api.ts';
import { ui } from '../ui.svelte.ts';
import { readFileSync } from 'node:fs';

// what the server answers (pkg/prereq, GET /api/fleet/prerequisites and BlockPlan.prerequisites): the rule itself is held
// by pkg/prereq's tests; the dashboard only draws it
const served = (code: Served['code'], block: string, env = '', host = '', short = `${code} of ${block}`): Served =>
  ({ id: [code, block, env, host].join(':'), code, block, ...(env ? { envs: env.split(',') } : {}), ...(host ? { host } : {}), text: `${short}.`, fix: 'Ask.', solved: `${block} no longer needs it`, short,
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
  it('a finding the plan resolves (served plan.resolves) is resolved; the count says only what stays open', () => {
    const after = before.slice(1);
    const res = before.slice(0, 1).map((p) => ({ ...p, state: 'resolved' as const }));
    expect(res.map((p) => [p.code, p.state])).toEqual([['GatewayCertMissing', 'resolved']]);
    expect(openSaid([...after, ...res])).toBe('open to-dos: edge-gateway not running in test and prod yet, no DNS record for db.example.io yet');
    expect(openSaid([after[0]])).toBe('open to-do: edge-gateway not running in test and prod yet');
    expect(openSaid([])).toBe('');
  });
  // cold test 16 C1 and 17 B2, R15-fields: whether an address answers, what it waits on and a route's one combined status are
  // served (pkg/prereq RoutesOf); the loader hands them on as served, the findings beside them
  it('whether an address answers and a route\'s combined status are read as served, never worked out here', async () => {
    const routes: ServedRoute[] = [{ block: route, gateway: 'edge-gateway', said: 'served: route waits', addresses: [{ env: 'test', host: 'pay.test.apps.example.io', answers: false, waitsOn: [before[0].id], said: 'served: does not answer yet' }, { env: 'prod', host: 'pay.prod.apps.example.io', answers: true }] }];
    const spy = vi.spyOn(api, 'fleetPrerequisites').mockResolvedValue({ service: 'pay', revision: 'sha256:x', environments: ['test', 'prod'], findings: before, routes } as never);
    const got = await readPrereqs('pay', { envs: ['test', 'prod'], delivered: true });
    expect(spy).toHaveBeenCalledWith('pay', { environments: ['test', 'prod'], delivered: true });
    expect(got.routes).toEqual(routes);
    expect(got.findings.map((p) => [p.id, p.state])).toEqual(before.map((p) => [p.id, 'open']));
    expect(await readPrereqs('pay', { to: 'v1', envs: [] })).toEqual({ findings: [], routes: [], certificates: [] });
    spy.mockRejectedValue(new Error('down'));
    expect(await readPrereqs('pay', { envs: [] }), 'unread: nothing is said').toEqual({ findings: [], routes: [], certificates: [] });
    spy.mockRestore();
  });
});

describe('envParts', () => {
  it('splits a sentence around the environment variable names it holds', () => {
    expect(envParts('reads POSTGRESQL_SSLROOTCERT and CACHE_TLS_URI now')).toEqual(['reads ', 'POSTGRESQL_SSLROOTCERT', ' and ', 'CACHE_TLS_URI', ' now']);
    expect(envParts('no names, TLS or ca.crt')).toEqual(['no names, TLS or ca.crt']);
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
