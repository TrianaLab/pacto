// RC46: who published a version is the server's record, never this browser's memory. The person publishes through the one
// write path, the browser's storage is cleared (another tab, a private window, a cleared cache) and the page loads again:
// the builder's stale-base answer still knows the newest version is the person's own, because it reads the Audit log's
// publish record of that version, not a tag map kept in localStorage.
import { it, expect, vi, beforeEach } from 'vitest';
import { api } from '../../../lib/api.ts';

const SVC = 'payments-worker';
// the server's record of the publish: the Audit log's published event of 1.9.0, by the person who published it
const RECORD = { time: '2026-11-09T12:00:00Z', registry: 'reg', repository: `acme/${SVC}`, digest: 'sha256:9', kind: 'application/vnd.pacto.bundle.v1+tar+gzip', action: 'published', actor: 'alice', object: SVC, verdict: 'verified', tags: ['1.9.0'] };

beforeEach(() => { localStorage.clear(); sessionStorage.clear(); vi.restoreAllMocks(); });

it('publish, clear storage, reload: the person\'s own publish never reads as someone else\'s', async () => {
  vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: `oci://reg/acme/${SVC}:1.9.0@sha256:9`, kind: 'service', name: SVC } as never);
  const { write } = await import('../write.ts');
  await write('blockPublish', { kind: 'service', name: SVC } as never);
  localStorage.clear(); sessionStorage.clear();
  vi.resetModules(); // the page loads again: every module starts from nothing but the server
  vi.spyOn((await import('../../../lib/api.ts')).api, 'audit').mockResolvedValue({ events: [RECORD], total: 1 } as never);
  const { publishedVersion, staleBase } = await import('./drafts.ts');
  const served = await publishedVersion(SVC, '1.9.0');
  expect(served.by, 'the server names who published it').toBe('alice');
  expect(staleBase({ rev: '1.8.0', by: 'alice' }, served), 'the author\'s own publish').toBe('own');
  expect(staleBase({ rev: '1.8.0', by: 'bob' }, served), 'another person\'s draft of it').toBe('other');
});

it('a log that names nobody claims no one', async () => {
  vi.resetModules();
  vi.spyOn((await import('../../../lib/api.ts')).api, 'audit').mockResolvedValue({ events: [{ ...RECORD, actor: '' }], total: 1 } as never);
  const { publishedVersion, staleBase } = await import('./drafts.ts');
  expect(staleBase({ rev: '1.8.0', by: 'alice' }, await publishedVersion(SVC, '1.9.0'))).toBe('unknown');
});
