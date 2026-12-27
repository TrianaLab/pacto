// RC46: who published a version, whose draft a draft is and whose name reads "you" are one identity comparison
// (lib/format.ts samePerson), held over the answers a live server and the browser demo serve:
//   - the person's own publish, however their login spells them (case, the oidc: prefix, spaces), reads as their own;
//   - a version only a CI or agent identity or a key signed (the installation's own signature on a person's publish, as a
//     live server makes it: internal/app blockSigner) never reads as someone else's: it names no person;
//   - a read that failed is unread, never the same answer as an unsigned bundle;
//   - Build's own drafts, Waiting's drafts asked of others, a withdrawal's words, "(you)" beside a name and "you" in a
//     sentence tell the person by the same comparison; every other comparison of a person is refused (lib/samePerson.arch.test.ts).
// The served record is made by publishedVersion from the server's answers (testdata/own-publish.json, the demo's real
// ones), its revision's signers replaced by each subject and class the server can serve (Fleet.VerifiedSigner).
import { it, expect, vi, beforeEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { components } from '../../../lib/generated/schema';

type Class = components['schemas']['Fleet.VerifiedSigner']['class'];
// every class the server serves: the compiler refuses one it does not and one left out
const CLASSES: Record<Class, true> = { human: true, agent: true, ci: true };
const FX: { service: string; version: string; session: { signsAs: string }; http: Record<string, unknown> } = JSON.parse(readFileSync(join(__dirname, 'testdata/own-publish.json'), 'utf8'));
const ME = FX.session.signsAs;
const SPELLINGS = [ME, ME.toUpperCase(), `oidc:${ME}`, ` ${ME[0].toUpperCase()}${ME.slice(1)} `];

beforeEach(() => { localStorage.clear(); sessionStorage.clear(); vi.restoreAllMocks(); vi.resetModules(); });

// load: the builder's data modules over the server's answers, the revision signed by signers, or every read failing
async function load(signers: { subject: string; class: Class }[] | 'fail') {
  vi.restoreAllMocks(); vi.resetModules(); // each served record from nothing: no read of the last one is kept
  const { api } = await import('../../../lib/api.ts');
  const answer = (path: string, q: Record<string, unknown>) => {
    if (signers === 'fail') throw new Error('the server did not answer');
    const want = Object.entries(q).filter(([, v]) => v != null && v !== '').map(([k, v]) => [k, String(v)]);
    const hit = Object.keys(FX.http).find((u) => { const x = new URL(u, 'http://x'); return x.pathname === path && want.every(([k, v]) => x.searchParams.get(k) === v); });
    if (!hit) throw new Error(`no answer to ${path}`);
    // every verified signer list the answer carries (the revision's, and the history's copy of it) names signers
    const swap = (v: unknown): unknown => (Array.isArray(v) ? v.map(swap) : v && typeof v === 'object' ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, k === 'signers' && Array.isArray(x) && x.every((y) => typeof y === 'object') ? signers.map((s) => ({ ...s, issuer: 'https://issuer' })) : swap(x)])) : v);
    return swap(FX.http[hit]);
  };
  vi.spyOn(api, 'fleetEntities').mockImplementation(async (q) => answer('/api/fleet/entities', { name: q?.name }) as never);
  vi.spyOn(api, 'fleetHistory').mockImplementation(async (q) => answer('/api/fleet/history', q as Record<string, unknown>) as never);
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (kind, key) => answer(`/api/fleet/entities/${kind}`, { key }) as never);
  const drafts = await import('./drafts.ts');
  return { ...drafts, served: await drafts.publishedVersion(FX.service, FX.version) };
}
const base = { rev: '0.0.1' };

it('the person\'s own publish is theirs however their login spells them; a CI, agent or key signature names no one', async () => {
  for (const subject of SPELLINGS) for (const cls of Object.keys(CLASSES) as Class[]) {
    const { staleBase, served } = await load([{ subject, class: cls }]);
    expect(staleBase(base, served, ME), `${subject} as ${cls}`).toBe(cls === 'human' ? 'own' : 'unknown');
  }
  for (const cls of Object.keys(CLASSES) as Class[]) {
    const { staleBase, served } = await load([{ subject: 'bob@example.com', class: cls }]);
    expect(staleBase(base, served, ME), `bob as ${cls}`).toBe(cls === 'human' ? 'other' : 'unknown');
  }
  const { staleBase, served } = await load([]);
  expect(staleBase(base, served, ME), 'signed by a key: the server lists no keyless signer').toBe('unknown');
}, 60_000);

it('a read that failed is unread, never the answer of an unsigned version', async () => {
  const { staleBase, served } = await load('fail');
  expect(staleBase(base, served, ME)).toBe('unread');
}, 30_000);

it('Build\'s own drafts, Waiting\'s drafts, a withdrawal, "(you)" and "you" tell the person by the same comparison', async () => {
  const { mineOf } = await import('./drafts.ts');
  const { withdrawnSaid } = await import('../draftWords.ts');
  const { personWord } = await import('../../kit/kit.ts');
  const { samePerson, keptFor } = await import('../../../lib/format.ts');
  const { draftAsked } = await import('../api/drafts.ts');
  const { whoSaidOf } = await import('../../../lib/session.svelte.ts');
  for (const author of SPELLINGS) {
    expect(draftAsked({ drafts: [{ id: 'd1', author, notPublishable: 'no rule lets you publish it', kind: 'offering', name: 'x' }] } as never, ME), author).toHaveLength(1);
    expect(whoSaidOf(author, ME), author).toMatch(/\(you\)$/);
    expect(keptFor(author, ME), author).toBe(true);
    expect(samePerson(author, ME), author).toBe(true);
    expect(mineOf({ drafts: [{ author }] } as never, ME), author).toHaveLength(1);
    expect(withdrawnSaid(author, ME), author).toMatch(/your own draft/);
    expect(personWord(author, ME), author).toBe('you');
  }
  expect(mineOf({ drafts: [{ author: 'bob@example.com' }] } as never, ME)).toEqual([]);
  expect(draftAsked({ drafts: [{ id: 'd1', author: 'bob@example.com', notPublishable: 'x', kind: 'offering', name: 'x' }] } as never, ME)).toEqual([]);
  expect(whoSaidOf('bob@example.com', ME)).toBe('bob@example.com');
  expect(keptFor('bob@example.com', ME)).toBe(false);
  expect(samePerson('', '')).toBe(false);
  expect(samePerson(ME, '')).toBe(false);
}, 30_000);
