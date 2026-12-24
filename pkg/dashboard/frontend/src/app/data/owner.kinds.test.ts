// R11-16 (RC02): who owns what a draft or a block change makes is one rule, the server's (pkg/dashboard/block_drafts.go
// draftOwner): every block kind but service is team platform's. This reads the block kinds from pkg/block/block.go, so a
// kind added there that the client would answer another way fails here; a draft's owner is the server's field, never guessed.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ownerOfKind, PLATFORM } from '../../lib/session.svelte.ts';
import { draftOwner } from './draftWords.ts';

const kinds = [...readFileSync(join(__dirname, '../../../../../block/block.go'), 'utf8').matchAll(/^\s*Kind\w+\s+Kind = "([a-z-]+)"/gm)].map((m) => m[1]);

it('every block kind but service is team platform\'s, as the server answers', () => {
  expect(kinds.length).toBeGreaterThan(10);
  expect(kinds).toContain('stage');
  for (const k of kinds) expect(ownerOfKind(k), k).toBe(k === 'service' ? '' : PLATFORM);
});

it('a draft\'s owner is the server\'s field, never a client guess', () => {
  expect(draftOwner({ owner: 'payments' })).toBe('payments');
  expect(draftOwner({ owner: 'platform' })).toBe('platform');
  // no owner served (a service Pacto reads no team of): nobody, so the act says Pacto has not read who owns it
  expect(draftOwner({})).toBe('');
});
