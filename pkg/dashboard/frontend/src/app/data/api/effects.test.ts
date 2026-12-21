// cold test 13 C7: the Approve dialog's What will happen lists the infrastructure a promotion creates or removes
import { it, expect, vi, afterEach } from 'vitest';
import { effectsOf } from './databox.ts';
import { api } from '../../../lib/api.ts';
import { resetCore } from '../core.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); });
const rev = (items: { name: string; ref: string; values?: unknown }[]) => ({ entity: { kind: 'revision' }, revision: { configurations: { items } } });

it('names what the version adds and drops against the one it replaces, and nothing it cannot read', async () => {
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:b')
    ? rev([{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }, { name: 'tls', ref: 'oci://r/certificate:1@sha256:2' }, { name: 'web', ref: '' }])
    : rev([{ name: 'cache', ref: 'oci://r/cache:1@sha256:3' }])) as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a')).toEqual(['Creates postgresql', 'Creates tls (certificate)', 'Removes cache']);
  expect(await effectsOf('pay', 'v1.9.0')).toEqual([]);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('down'));
  expect(await effectsOf('pay2', 'sha256:x', 'sha256:y')).toEqual([]);
});

// cold test 15 C3: a route the version adds says its gateway and its address, never its configuration name or a digest
it('names a route by its gateway and address', async () => {
  const route = { name: 'http-route-edge-gateway-api', ref: 'oci://r/http-route:1@sha256:4', values: { items: [{ key: 'gateway', value: 'edge-gateway' }, { key: 'host', value: 'pay.test.apps.example.io' }] } };
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:b') ? rev([route]) : rev([])) as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a')).toEqual(['Routes pay through edge-gateway, answering at https://pay.test.apps.example.io/']);
  // in prod, the address prod's values set (the service's differences)
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'service', key: 'pay', label: 'pay' }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string, key: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { publishedRevision: { key: 'pay@sha256:b' }, placement: { differences: [{ configuration: route.name, path: 'host', values: { prod: 'pay.prod.apps.example.io' } }] } } } : key.endsWith('sha256:b') ? rev([route]) : rev([])) as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a', 'prod')).toEqual(['Routes pay through edge-gateway, answering at https://pay.prod.apps.example.io/']);
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:d') ? rev([]) : rev([route])) as never);
  expect(await effectsOf('pay3', 'sha256:d', 'sha256:c')).toEqual(['Stops routing pay3 through edge-gateway']);
});
