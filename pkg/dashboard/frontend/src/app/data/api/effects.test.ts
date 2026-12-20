// cold test 13 C7: the Approve dialog's What will happen lists the infrastructure a promotion creates or removes
import { it, expect, vi, afterEach } from 'vitest';
import { effectsOf } from './databox.ts';
import { api } from '../../../lib/api.ts';
import { resetCore } from '../core.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); });
const rev = (items: { name: string; ref: string }[]) => ({ entity: { kind: 'revision' }, revision: { configurations: { items } } });

it('names what the version adds and drops against the one it replaces, and nothing it cannot read', async () => {
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => (key.endsWith('sha256:b')
    ? rev([{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }, { name: 'tls', ref: 'oci://r/certificate:1@sha256:2' }, { name: 'web', ref: '' }])
    : rev([{ name: 'cache', ref: 'oci://r/cache:1@sha256:3' }])) as never);
  expect(await effectsOf('pay', 'sha256:b', 'sha256:a')).toEqual(['Creates postgresql', 'Creates tls (certificate)', 'Removes cache']);
  expect(await effectsOf('pay', 'v1.9.0')).toEqual([]);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('down'));
  expect(await effectsOf('pay2', 'sha256:x', 'sha256:y')).toEqual([]);
});
