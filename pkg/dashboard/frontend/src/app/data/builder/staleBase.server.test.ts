// RC46: who published a version is the server's record, never this browser's memory. The person publishes through the one
// write path, the browser's storage is cleared (another tab, a private window, a cleared cache) and the page loads again:
// the builder's stale-base answer still knows the newest version is the person's own, because it reads the verified
// signers the server serves on that revision and the identity the session says the person's signature names. The answers
// are the real ones: examples/demo TestOwnPublishIsSignedAsTheSession publishes through the demo engine as the tab boots
// it and writes them to testdata/own-publish.json (it fails when they drift).
import { it, expect, vi, beforeEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const FX: { service: string; version: string; session: { signsAs: string }; http: Record<string, unknown> } = JSON.parse(readFileSync(join(__dirname, 'testdata/own-publish.json'), 'utf8'));
const http = FX.http;
// answer: the server's recorded answer to the read publishedVersion makes, by its path and query
const answer = (path: string, q: Record<string, unknown>) => {
  const want = Object.entries(q).filter(([, v]) => v != null && v !== '').map(([k, v]) => [k, String(v)]);
  const hit = Object.keys(http).find((u) => { const x = new URL(u, 'http://x'); return x.pathname === path && want.every(([k, v]) => x.searchParams.get(k) === v) && [...x.searchParams.keys()].every((k) => want.some(([w]) => w === k)); });
  if (!hit) throw new Error(`the fixture holds no answer to ${path} ${JSON.stringify(q)}`);
  return http[hit];
};

beforeEach(() => { localStorage.clear(); sessionStorage.clear(); vi.restoreAllMocks(); vi.resetModules(); });

async function load() {
  const { api } = await import('../../../lib/api.ts');
  vi.spyOn(api, 'fleetEntities').mockImplementation(async (q) => answer('/api/fleet/entities', { name: q?.name, kinds: (q?.kinds ?? []).join(','), limit: q?.limit }) as never);
  vi.spyOn(api, 'fleetHistory').mockImplementation(async (q) => answer('/api/fleet/history', q as Record<string, unknown>) as never);
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (kind, key) => answer(`/api/fleet/entities/${kind}`, { key }) as never);
  return import('./drafts.ts');
}

it('publish, clear storage, reload: the person\'s own publish never reads as someone else\'s', async () => {
  const { publishedVersion, staleBase } = await load();
  const served = await publishedVersion(FX.service, FX.version);
  expect(served.state === 'read' ? served.signers : [], 'the server names who signed it').toContainEqual({ subject: FX.session.signsAs, class: 'human' });
  const base = { rev: '0.0.1' };
  expect(staleBase(base, served, FX.session.signsAs), 'the person\'s own publish').toBe('own');
  expect(staleBase(base, served, 'someone-else@example.com'), 'another person reading it').toBe('other');
  expect(staleBase({ rev: FX.version }, served, FX.session.signsAs), 'nothing moved').toBe('same');
}, 30_000); // the builder's data modules load from nothing (resetModules), slow under the full suite

it('a revision the server names no signer of claims no one', async () => {
  const { publishedVersion, staleBase } = await load();
  const served = await publishedVersion(FX.service, '');
  expect(staleBase({ rev: '0.0.1' }, { ...served, version: '9.9.9' } as typeof served, FX.session.signsAs)).toBe('unknown');
}, 30_000);
