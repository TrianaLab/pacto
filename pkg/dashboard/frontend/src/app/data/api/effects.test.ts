// cold test 13 C7: the Approve dialog's What will happen lists the infrastructure a promotion creates or removes
import { it, expect, vi, afterEach } from 'vitest';
import { effectsOf, changeSummary, carriedBetween, summaryLines } from './databox.ts';
import { api } from '../../../lib/api.ts';
import { resetCore } from '../core.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); });
// the server's semver order (POST /api/versions/order) as pkg/semver answers these fixtures: newest first, a non-semver left out
const serverOrder = () => vi.spyOn(api, 'versionOrder').mockImplementation(async (vs) => ({ versions: [...new Set(vs)].filter((v) => /^\d+\.\d+\.\d+$/.test(v)).sort((a, b) => b.localeCompare(a, undefined, { numeric: true })) }));
const rev = (items: { name: string; ref: string; values?: unknown }[]) => ({ entity: { kind: 'revision' }, revision: { configurations: { items } } });

it('names what the version adds and drops against the one it replaces, and nothing it cannot read', async () => {
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:b')
    ? rev([{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }, { name: 'tls', ref: 'oci://r/certificate:1@sha256:2' }, { name: 'web', ref: '' }])
    : rev([{ name: 'cache', ref: 'oci://r/cache:1@sha256:3' }])) as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a')).toEqual(['Creates postgresql', 'Creates tls (certificate)', 'Removes cache']);
  expect(await effectsOf('pay', 'v1.9.0')).toEqual([]);
  // cold test 16 C2: a from Pacto cannot read claims nothing, never "creates" everything the version holds
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:b') ? rev([{ name: 'cache', ref: 'oci://r/cache:1@sha256:3' }]) : Promise.reject(new Error('404'))) as never);
  expect(await effectsOf('pay4', 'sha256:b', 'sha256:zz')).toEqual([]);
  expect(await effectsOf('pay4', 'sha256:b', '', 'prod', 'pay4@sha256:zz')).toEqual([]);
  // nothing runs there: everything the version holds is created
  expect(await effectsOf('pay4', 'sha256:b')).toEqual(['Creates cache']);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('down'));
  expect(await effectsOf('pay2', 'sha256:x', 'sha256:y')).toEqual([]);
});

// cold test 15 C3: a route the version adds says its gateway and its address, never its configuration name or a digest
it('names a route by its gateway and address', async () => {
  const route = { name: 'http-route-edge-gateway-api', ref: 'oci://r/http-route:1@sha256:4', values: { items: [{ key: 'gateway', value: 'edge-gateway' }, { key: 'host', value: 'pay.test.apps.example.io' }] } };
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:b') ? rev([route]) : rev([])) as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a')).toEqual(['Routes pay through edge-gateway, answering at https://pay.test.apps.example.io/']);
  // R15-fields: in prod, the address the server serves for prod (pkg/prereq RoutesOf); none said while it is unread
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'service', key: 'pay', label: 'pay' }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string, key: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { publishedRevision: { key: 'pay@sha256:b' } } } : key.endsWith('sha256:b') ? rev([route]) : rev([])) as never);
  const pre = vi.spyOn(api, 'fleetPrerequisites').mockResolvedValue({ findings: [], certificates: [], routes: [{ block: route.name, gateway: 'edge-gateway', addresses: [{ env: 'prod', host: 'pay.prod.apps.example.io', answers: true }] }] } as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a', 'prod')).toEqual(['Routes pay through edge-gateway, answering at https://pay.prod.apps.example.io/']);
  pre.mockRejectedValue(new Error('down'));
  resetCore();
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a', 'prod'), 'unread: no address said').toEqual(['Routes pay through edge-gateway']);
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:d') ? rev([]) : rev([route])) as never);
  expect(await effectsOf('pay3', 'sha256:d', 'sha256:c')).toEqual(['Stops routing pay3 through edge-gateway']);
});

// cold test 16 C2: one summary diffs what the TARGET runs now against the version promoted: what it creates there, every
// version in between that ships with it and the waiting decision it replaced
it('diffs what the target runs against the version promoted, with the versions between and what it supersedes', async () => {
  vi.spyOn(api, 'fleetHistory').mockResolvedValue({ running: [{ environment: 'prod', key: 'pay@sha256:run', version: '1.7.0' }, { environment: 'test', key: 'pay@sha256:t', version: '1.8.0' }],
    groups: [{ label: '1.x', steps: [{ version: '1.9.0' }, { version: '1.8.0' }, { version: '1.7.0' }, { version: '1.6.0' }] }] } as never);
  // the operation's own from digest is not one the fleet holds: the revision the fleet sees running in prod answers
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key === 'pay@sha256:new' ? rev([{ name: 'cache', ref: 'oci://r/cache:1@sha256:3' }]) : key === 'pay@sha256:run' ? rev([]) : key === 'pay@sha256:t' ? rev([{ name: 'cache', ref: 'oci://r/cache:1@sha256:3' }]) : Promise.reject(new Error('404'))) as never);
  serverOrder();
  const s = await changeSummary('pay', { to: 'sha256:new', toVersion: '1.9.0', from: '', fromVersion: '', env: 'prod', superseded: ['1.8.0', '1.5.0'] });
  expect(s).toEqual({ effects: ['Creates cache'], carries: ['1.8.0'], supersedes: ['1.8.0'], runs: '1.7.0' });
  expect(summaryLines(s, 'prod')).toEqual(['Creates cache in prod', 'Also ships 1.8.0: prod runs 1.7.0, so its changes come too', 'Approving it also closes the waiting 1.8.0 decision for prod']);
  // the same version into test, which runs 1.8.0, carries nothing
  expect(summaryLines(await changeSummary('pay', { to: 'sha256:new', toVersion: '1.9.0', env: 'test' }), 'test')).toEqual([]);
});
it('lists the versions strictly between the running one and the one promoted, oldest first, in the server\'s order', () => {
  // R15-fields: the order is the server's (newest first); a prerelease of the promoted version sits below it, which string
  // order got wrong
  const order = ['1.10.0', '1.10.0-rc.1', '1.9.0', '1.8.0', '1.7.0'];
  expect(carriedBetween(order, ['1.10.0', '1.8.0', '1.9.0', '1.9.0', 'x', '1.7.0', '1.10.0-rc.1'], '1.7.0', '1.10.0')).toEqual(['1.8.0', '1.9.0', '1.10.0-rc.1']);
  expect(carriedBetween(order, ['1.8.0'], '', '1.10.0'), 'an end the server does not order: none').toEqual([]);
  expect(summaryLines({ effects: [], carries: ['1.8.0', '1.9.0'], supersedes: [], runs: '1.7.0' }, 'prod')).toEqual(['Also ships 1.8.0 and 1.9.0: prod runs 1.7.0, so their changes come too']);
});
