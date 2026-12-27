// R11-16 (RC02): who owns what a draft or a block change makes is one rule, the server's (pkg/dashboard/block_drafts.go
// draftOwner). The Go test TestSessionKindOwners runs the real session handler and the real drafts listing (draftView) for
// every registered block kind, with no owner, a bare team and a team- prefixed one, and writes what they answer to
// testdata/kind-owners.json (it fails when the committed file differs). This runs the client's paths on that same fixture:
// ownerOfKind over the session's kindOwners, the write path's proposal (createBlockFlow proposeTo) and a draft's owner
// field (draftOwner), so a change to either side (the prefix, a kind) fails one of the two tests.
import { it, expect, afterEach, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { session, ownerOfKind } from '../../lib/session.svelte.ts';
import { draftOwner } from './draftWords.ts';
import { createBlockFlow } from './blockFlow.svelte.ts';

const FIX = JSON.parse(readFileSync(join(__dirname, '../../../../testdata/kind-owners.json'), 'utf8')) as { kindOwners: Record<string, string>; cases: { kind: string; owner: string; want: string }[] };
afterEach(() => { session.data = null; session.loaded = false; vi.restoreAllMocks(); });

it('the fixture covers every block kind, each with and without an owner', () => {
  expect(Object.keys(FIX.kindOwners).length).toBeGreaterThan(10);
  expect(FIX.cases.length).toBe(Object.keys(FIX.kindOwners).length * 3);
});

it.each(FIX.cases)('%o: the client answers the server', async (c) => {
  session.data = { self: { agent: false, teams: ['billing'] }, mode: 'shared', signedIn: true, user: 'lena@example.com', groups: ['team-billing'], kindOwners: FIX.kindOwners } as never;
  session.loaded = true;
  expect(ownerOfKind(c.kind, c.owner), 'ownerOfKind').toBe(c.want);
  // the write path plans the change and proposes to the server's owner for a person off it (billing owns nothing here)
  const plan = { kind: c.kind, name: 'x', declarations: '', refusals: [], intentDigest: 'sha256:i' };
  vi.spyOn(api, 'blockPlan').mockResolvedValue(plan as never);
  vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue(plan as never);
  const flow = createBlockFlow(() => [{ kind: c.kind as never, name: 'x', ...(c.owner ? { owner: c.owner } : {}) }], {});
  await flow.preview();
  expect(flow.proposeTo, 'createBlockFlow proposeTo').toBe(c.want);
  // a draft's owner is the server's field as served, never a client guess
  expect(draftOwner({ owner: c.want })).toBe(c.want);
});

it('no session answer, no owner: the action answers by the no-owner rule (kit/acting)', () => {
  expect(ownerOfKind('offering')).toBe('');
});
